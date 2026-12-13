package logx

import (
	"regexp"
	"strings"
)

var (
	bearerRe = regexp.MustCompile(`(?i)\bbearer\s+[^\s"',;]+`)
	emailRe  = regexp.MustCompile(`([A-Za-z0-9._%+-])[A-Za-z0-9._%+-]*@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)`)
)

// Redactor removes credentials and secrets from log text: values matching the registry's credential
// pattern, Bearer values, configured secret values and, if enabled, the local part of email addresses.
type Redactor struct {
	tokens     *regexp.Regexp
	secrets    []string
	maskEmails bool
}

// NewRedactor builds a redactor. tokens is token.Registry.RedactPattern (may be nil); secrets are the
// configured secret values (empty values are ignored).
func NewRedactor(tokens *regexp.Regexp, secrets []string, maskEmails bool) *Redactor {
	r := &Redactor{tokens: tokens, maskEmails: maskEmails}
	for _, s := range secrets {
		if s != "" {
			r.secrets = append(r.secrets, s)
		}
	}
	return r
}

// String returns s with every sensitive value replaced by REDACTED.
func (r *Redactor) String(s string) string {
	if r == nil || s == "" {
		return s
	}
	for _, sec := range r.secrets {
		s = strings.ReplaceAll(s, sec, "REDACTED")
	}
	if r.tokens != nil {
		s = r.tokens.ReplaceAllString(s, "REDACTED")
	}
	s = bearerRe.ReplaceAllString(s, "Bearer REDACTED")
	if r.maskEmails {
		s = emailRe.ReplaceAllString(s, "$1***@$2")
	}
	return s
}
