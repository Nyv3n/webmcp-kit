package egress

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// ErrRefused marks a request the policy does not allow. Messages name the host and the rule, never
// credentials or full URLs.
var ErrRefused = errors.New("egress: refused")

// Policy decides where outgoing requests may go. Allow says whether a host may be contacted at all and
// whether it is internal (then private addresses are allowed for it). Plain http needs AllowHTTP.
type Policy struct {
	Allow                func(host string) (allowed, internal bool)
	AllowHTTP            bool
	DialTimeout, Timeout time.Duration
	// MaxBody is the default for Limit callers (informational; Limit takes the bound explicitly).
	MaxBody int64
}

// lookup resolves host names; tests replace it.
var lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

func refused(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrRefused}, a...)...)
}

// checkURL applies the scheme, credential and host rules.
func checkURL(p Policy, u *url.URL) (host string, internal bool, err error) {
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && p.AllowHTTP:
	default:
		return "", false, refused("scheme %q is not allowed (rule https-only)", u.Scheme)
	}
	if u.User != nil {
		return "", false, refused("host %s: credentials in URLs are not allowed (rule no-userinfo)", u.Hostname())
	}
	host = u.Hostname()
	if host == "" {
		return "", false, refused("the URL has no host (rule host-required)")
	}
	allowed, internal := false, false
	if p.Allow != nil {
		allowed, internal = p.Allow(host)
	}
	if !allowed {
		return "", false, refused("host %s is not on the allow-list (rule host-allowed)", host)
	}
	return host, internal, nil
}

// Check validates rawURL early (e.g. when a setting is saved): scheme, credentials, allowed host and,
// for non-internal hosts, that every resolved address is public. Client checks again at connect time.
func Check(ctx context.Context, p Policy, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return refused("the URL cannot be parsed (rule url-format)")
	}
	host, internal, err := checkURL(p, u)
	if err != nil || internal {
		return err
	}
	addrs := []netip.Addr{}
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = append(addrs, a)
	} else if addrs, err = lookup(ctx, host); err != nil {
		return fmt.Errorf("egress: host %s cannot be resolved: %w", host, err)
	}
	for _, a := range addrs {
		if !IsPublic(a) {
			return refused("host %s resolves to non-public address %s (rule public-address)", host, a.Unmap())
		}
	}
	return nil
}

type guard struct {
	p    Policy
	next http.RoundTripper
}

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if _, _, err := checkURL(g.p, r.URL); err != nil {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, err
	}
	return g.next.RoundTrip(r)
}

// Client returns an HTTP client that applies p on every request and checks the address it actually
// connects to (so DNS rebinding cannot reach private addresses), follows no redirects, ignores proxy
// environment variables and times out (defaults: dial 10 s, whole request 30 s).
func Client(p Policy) *http.Client {
	if p.DialTimeout <= 0 {
		p.DialTimeout = 10 * time.Second
	}
	if p.Timeout <= 0 {
		p.Timeout = 30 * time.Second
	}
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		allowed, internal := false, false
		if p.Allow != nil {
			allowed, internal = p.Allow(host)
		}
		if !allowed {
			return nil, refused("host %s is not on the allow-list (rule host-allowed)", host)
		}
		d := &net.Dialer{Timeout: p.DialTimeout, Control: func(_, address string, _ syscall.RawConn) error {
			if internal {
				return nil
			}
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !IsPublic(ap.Addr()) {
				return refused("host %s connects to non-public address %s (rule public-address)", host, ap.Addr().Unmap())
			}
			return nil
		}}
		return d.DialContext(ctx, network, addr)
	}
	tr := &http.Transport{
		Proxy: nil, DialContext: dial, ForceAttemptHTTP2: true, MaxIdleConns: 16, IdleConnTimeout: 90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: p.Timeout,
	}
	return &http.Client{
		Transport:     guard{p: p, next: tr},
		Timeout:       p.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// ErrTooLarge is returned by a Limit reader when the body exceeds its bound.
var ErrTooLarge = errors.New("egress: response body too large")

type limited struct {
	r    io.ReadCloser
	left int64
}

func (l *limited) Read(p []byte) (int, error) {
	if l.left <= 0 {
		var one [1]byte
		if n, _ := l.r.Read(one[:]); n > 0 {
			return 0, ErrTooLarge
		}
		return 0, io.EOF
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	return n, err
}

func (l *limited) Close() error { return l.r.Close() }

// Limit returns the response body bounded to max bytes; reading past it fails with ErrTooLarge.
func Limit(r *http.Response, max int64) io.ReadCloser { return &limited{r: r.Body, left: max} }
