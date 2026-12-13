package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// clientIP returns the peer address or, when the peer is a trusted proxy, the nearest address in
// X-Forwarded-For that is not a trusted proxy (walking right to left; entries further left can be forged
// by the client). A malformed header falls back to the proxy itself.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peer = peer.Unmap()
	isTrusted := func(a netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	if len(trusted) == 0 || !isTrusted(peer) {
		return peer.String()
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	cur := peer
	for i := len(hops) - 1; i >= 0; i-- {
		h := strings.TrimSpace(hops[i])
		if h == "" {
			continue
		}
		a, err := netip.ParseAddr(h)
		if err != nil {
			return peer.String()
		}
		a = a.Unmap()
		if !isTrusted(a) {
			return a.String()
		}
		cur = a
	}
	return cur.String()
}
