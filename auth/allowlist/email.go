package allowlist

import (
	"net/mail"
	"strings"
)

// NormalizeEmail trims and lower-cases s and checks it is one plain address (3–254 characters, one "@",
// a dot in the domain, no display name or spaces). It returns ErrEmailFormat otherwise.
func NormalizeEmail(s string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(s))
	if len(e) < 3 || len(e) > 254 || strings.Count(e, "@") != 1 || strings.ContainsAny(e, " \t\r\n<>\"") {
		return "", ErrEmailFormat
	}
	local, domain, _ := strings.Cut(e, "@")
	if local == "" || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", ErrEmailFormat
	}
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || a.Name != "" {
		return "", ErrEmailFormat
	}
	return e, nil
}
