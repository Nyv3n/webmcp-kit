package httpx

import (
	"net"
	"strings"
)

func allowedHosts(o Options) map[string]bool {
	m := map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}
	if o.PublicURL != nil {
		m[strings.ToLower(o.PublicURL.Hostname())] = true
	}
	for _, h := range o.AllowedHosts {
		m[strings.ToLower(strings.Trim(h, "[]"))] = true
	}
	return m
}

// hostAllowed checks the Host header (DNS-rebinding protection): the public URL's host, loopback
// names and the configured extra hosts.
func (c *chain) hostAllowed(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if c.hosts[host] {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
