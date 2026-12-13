// Command devidp is a development OpenID provider for running an app locally without a real identity
// provider. Its picker page lets anyone sign in as one of the fixed test people (alice, bob and carol
// with verified emails, mallory without), so it only ever listens on loopback: never expose it or use
// it in production.
//
//	go run github.com/Nyv3n/webmcp-kit/cmd/devidp -prefix MYAPP -client myapp:dev-secret:http://127.0.0.1:8080/auth/callback
//
// then start the app with the variables it prints. In a container the provider shares the app's
// network namespace and must bind all interfaces (-allow-any-address); publish its port on the host's
// loopback only.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Nyv3n/webmcp-kit/internal/devidp"
)

type options struct {
	addr, issuer, prefix string
	clients              []string
	anyAddress           bool
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, " ") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	var o options
	var clients multi
	flag.StringVar(&o.addr, "addr", "127.0.0.1:8495", "listen address (loopback unless -allow-any-address)")
	flag.StringVar(&o.issuer, "issuer", "", "issuer URL as the browser and the app reach it (default http://<addr>)")
	flag.StringVar(&o.prefix, "prefix", "APP", "environment prefix of the app, used in the printed settings")
	flag.Var(&clients, "client", "accepted client as id:secret:redirect[,redirect] (repeatable; loopback redirects only)")
	flag.BoolVar(&o.anyAddress, "allow-any-address", false, "bind a non-loopback address (containers sharing the app's network namespace only)")
	flag.Parse()
	o.clients = clients

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, o, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "devidp:", err)
		os.Exit(1)
	}
}

// parseClients reads id:secret:redirect[,redirect]; every redirect must be a plain-http loopback URL.
func parseClients(specs []string) ([]devidp.Client, error) {
	var out []devidp.Client
	for _, s := range specs {
		id, rest, ok1 := strings.Cut(s, ":")
		secret, redirects, ok2 := strings.Cut(rest, ":")
		if !ok1 || !ok2 || id == "" || secret == "" || redirects == "" {
			return nil, fmt.Errorf("-client %q: want id:secret:redirect[,redirect]", s)
		}
		c := devidp.Client{ID: id, Secret: secret}
		for _, r := range strings.Split(redirects, ",") {
			r = strings.TrimSpace(r)
			if err := loopbackURL(r); err != nil {
				return nil, fmt.Errorf("-client %q: %w", id, err)
			}
			c.Redirects = append(c.Redirects, r)
		}
		out = append(out, c)
	}
	return out, nil
}

// check validates the options: loopback listen address (unless allowed), plain-http loopback issuer
// and at least one client with loopback redirects, so the provider can never sign anyone in to a
// public service.
func (o options) check() (string, []devidp.Client, error) {
	host, _, err := net.SplitHostPort(o.addr)
	if err != nil {
		return "", nil, fmt.Errorf("-addr %q: %w", o.addr, err)
	}
	if !o.anyAddress && !loopback(host) {
		return "", nil, fmt.Errorf("-addr %q is not a loopback address; anyone reaching it could sign in as a test person", o.addr)
	}
	issuer := strings.TrimRight(o.issuer, "/")
	if issuer != "" {
		if err := loopbackURL(issuer); err != nil {
			return "", nil, fmt.Errorf("-issuer: %w", err)
		}
	}
	if len(o.clients) == 0 {
		return "", nil, errors.New("-client: at least one client is needed, e.g. -client myapp:dev-secret:http://127.0.0.1:8080/auth/callback")
	}
	cs, err := parseClients(o.clients)
	return issuer, cs, err
}

func run(ctx context.Context, o options, out io.Writer) error {
	issuer, clients, err := o.check()
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", o.addr)
	if err != nil {
		return err
	}
	if issuer == "" {
		issuer = "http://" + ln.Addr().String()
	}
	people := devidp.DefaultPeople()
	idp, err := devidp.New(devidp.Options{Issuer: issuer, Clients: clients, People: people})
	if err != nil {
		_ = ln.Close()
		return err
	}
	srv := &http.Server{Handler: idp.Handler(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	names := make([]string, len(people))
	for i, p := range people {
		names[i] = p.Email
		if p.Unverified {
			names[i] += " (email not verified)"
		}
	}
	_, _ = fmt.Fprintf(out, "Development identity provider at %s, loopback only: never expose it.\nTest people: %s\nStart the app with:\n",
		issuer, strings.Join(names, ", "))
	for _, c := range clients {
		_, _ = fmt.Fprintf(out, "  %[1]s_OIDC_ISSUER=%[2]s\n  %[1]s_OIDC_CLIENT_ID=%[3]s\n  %[1]s_OIDC_CLIENT_SECRET=%[4]s\n  %[1]s_ADMIN_EMAILS=%[5]s\n",
			o.prefix, issuer, c.ID, c.Secret, people[0].Email)
	}

	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown) //nolint:contextcheck // the run context is already done
	case err := <-errc:
		return err
	}
}

func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func loopbackURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Host == "" || !loopback(u.Hostname()) {
		return fmt.Errorf("%q must be a plain-http loopback URL such as http://127.0.0.1:8495", raw)
	}
	return nil
}
