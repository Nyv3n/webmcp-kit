package config

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Loader reads <PREFIX>_* settings from the environment. It never stops at the first problem: every
// method records problems and returns a usable zero or default value, and Finish reports them all,
// together with any <PREFIX>_* variable nobody declared.
type Loader struct {
	prefix   string
	env      func(string) (string, bool)
	environ  []string
	declared map[string]bool
	renamed  map[string]string
	defaults map[string]string
	secrets  map[string]bool
	problems []string
	warnings []string
}

// Rule validates a value; name is the full variable name for the message.
type Rule func(name, value string) error

// NewLoader returns a loader for variables named prefix + "_" + name. env looks a variable up (use
// os.LookupEnv); environ lists all variables (os.Environ()) for the unknown-name check.
func NewLoader(prefix string, env func(string) (string, bool), environ []string) *Loader {
	return &Loader{prefix: strings.TrimSuffix(prefix, "_") + "_", env: env, environ: environ,
		declared: map[string]bool{}, renamed: map[string]string{}, defaults: map[string]string{}, secrets: map[string]bool{}}
}

// Name returns the full variable name of a setting.
func (l *Loader) Name(name string) string { return l.prefix + name }

// SetDefault replaces the default of a kit setting read later (e.g. LISTEN_ADDR with the app's port).
func (l *Loader) SetDefault(name, value string) { l.defaults[name] = value }

func (l *Loader) def(name, def string) string {
	if v, ok := l.defaults[name]; ok {
		return v
	}
	return def
}

func (l *Loader) lookup(name string) (string, bool) {
	full := l.Name(name)
	l.declared[full] = true
	v, ok := l.env(full)
	if ok && strings.TrimSpace(v) == "" {
		return "", false
	}
	return strings.TrimSpace(v), ok
}

func (l *Loader) problem(format string, args ...any) {
	l.problems = append(l.problems, fmt.Sprintf(format, args...))
}

func (l *Loader) check(full, v string, rules []Rule) bool {
	ok := true
	for _, r := range rules {
		if err := r(full, v); err != nil {
			l.problems = append(l.problems, err.Error())
			ok = false
		}
	}
	return ok
}

// String reads an optional setting; on a rule failure the default is returned.
func (l *Loader) String(name, def string, rules ...Rule) string {
	def = l.def(name, def)
	v, ok := l.lookup(name)
	if !ok {
		return def
	}
	if !l.check(l.Name(name), v, rules) {
		return def
	}
	return v
}

// Required reads a setting that must be set.
func (l *Loader) Required(name string, rules ...Rule) string {
	v, ok := l.lookup(name)
	if !ok {
		l.problem("%s is required", l.Name(name))
		return ""
	}
	l.check(l.Name(name), v, rules)
	return v
}

// RequiredMsg reads a setting that must be set, with a custom message when it is missing.
func (l *Loader) RequiredMsg(name, missing string, rules ...Rule) string {
	v, ok := l.lookup(name)
	if !ok {
		l.problems = append(l.problems, missing)
		return ""
	}
	l.check(l.Name(name), v, rules)
	return v
}

// Secret reads a secret from name or from the file named by name_FILE. If both are set the file wins
// and a warning names the inline variable. An empty or unreadable file is a problem. minLen > 0
// requires at least that many characters.
func (l *Loader) Secret(name string, required bool, minLen int) string {
	full := l.Name(name)
	l.secrets[full] = true
	inline, hasInline := l.lookup(name)
	file, hasFile := l.lookup(name + "_FILE")
	v := inline
	if hasFile {
		if hasInline {
			l.warnings = append(l.warnings, fmt.Sprintf("%s is ignored because %s_FILE is set", full, full))
		}
		b, err := os.ReadFile(file) //nolint:gosec // G304: the operator names the secret file
		switch {
		case err != nil:
			l.problem("%s_FILE: cannot read %s: %v", full, file, errors.Unwrap(err))
			return ""
		case len(strings.TrimRight(string(b), "\r\n")) == 0:
			l.problem("%s_FILE: the file %s is empty", full, file)
			return ""
		}
		v = strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	} else if !hasInline {
		if required {
			l.problem("%s (or %s_FILE) is required", full, full)
		}
		return ""
	}
	if minLen > 0 && len(v) < minLen {
		l.problem("%s must be at least %d characters", full, minLen)
		return ""
	}
	return v
}

// Int reads an integer in [min, max].
func (l *Loader) Int(name string, def, minV, maxV int) int {
	if d, ok := l.defaults[name]; ok {
		if n, err := strconv.Atoi(d); err == nil {
			def = n
		}
	}
	v, ok := l.lookup(name)
	if !ok {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minV || n > maxV {
		l.problem("%s=%q must be a whole number from %d to %d", l.Name(name), v, minV, maxV)
		return def
	}
	return n
}

// Bool reads true/false (also 1/0, yes/no).
func (l *Loader) Bool(name string, def bool) bool {
	v, ok := l.lookup(name)
	if !ok {
		return def
	}
	switch strings.ToLower(v) {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	}
	l.problem("%s=%q must be true or false", l.Name(name), v)
	return def
}

var daysRe = regexp.MustCompile(`^(\d{1,5})d$`)

// ParseDuration reads Go durations ("90m", "8h") and whole days ("7d").
func ParseDuration(v string) (time.Duration, error) {
	if m := daysRe.FindStringSubmatch(v); m != nil {
		n, _ := strconv.Atoi(m[1])
		return time.Duration(n) * 24 * time.Hour, nil
	}
	return time.ParseDuration(v)
}

// Duration reads a duration of at least min.
func (l *Loader) Duration(name string, def, minV time.Duration) time.Duration {
	if d, ok := l.defaults[name]; ok {
		if p, err := ParseDuration(d); err == nil {
			def = p
		}
	}
	v, ok := l.lookup(name)
	if !ok {
		return def
	}
	d, err := ParseDuration(v)
	if err != nil {
		l.problem("%s=%q must be a duration such as 90m, 8h or 7d", l.Name(name), v)
		return def
	}
	if d < minV {
		l.problem("%s=%q must be at least %s", l.Name(name), v, minV)
		return def
	}
	return d
}

// List reads a comma-separated list; items are trimmed and empty items dropped.
func (l *Loader) List(name string, def []string) []string {
	v, ok := l.lookup(name)
	if !ok {
		return def
	}
	var out []string
	for p := range strings.SplitSeq(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Renamed registers an old setting name (without prefix): if it is set, start fails with
// "<old> is no longer read; <hint>".
func (l *Loader) Renamed(old, hint string) {
	l.renamed[l.Name(old)] = hint
}

// Errorf records an app-level problem (cross-setting checks).
func (l *Loader) Errorf(format string, args ...any) { l.problem(format, args...) }

// Warnings returns the non-fatal notes (e.g. an inline secret ignored in favour of its file).
func (l *Loader) Warnings() []string { return slices.Clone(l.warnings) }

// Finish returns every problem, one per line, including <PREFIX>_* variables that neither the kit nor
// the app declared; nil when the configuration is usable.
func (l *Loader) Finish() error {
	problems := slices.Clone(l.problems)
	var unknown []string
	for _, kv := range l.environ {
		k, _, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(k, l.prefix) || l.declared[k] {
			continue
		}
		if hint, ok := l.renamed[k]; ok {
			unknown = append(unknown, fmt.Sprintf("%s is no longer read; %s", k, hint))
			continue
		}
		unknown = append(unknown, fmt.Sprintf("%s is not a known setting; remove it or check its spelling", k))
	}
	slices.Sort(unknown)
	problems = append(problems, unknown...)
	if len(problems) == 0 {
		return nil
	}
	errs := make([]error, len(problems))
	for i, p := range problems {
		errs[i] = errors.New(p)
	}
	return errors.Join(errs...)
}

// URLOrigin accepts an absolute http(s) origin without path, query or fragment; with
// requireHTTPSUnlessLoopback, plain http only for a loopback host.
func URLOrigin(requireHTTPSUnlessLoopback bool) Rule {
	return func(name, value string) error {
		u, err := url.Parse(value)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("%s=%q must be an origin such as https://app.example.com (no path, query or fragment)", name, value)
		}
		if requireHTTPSUnlessLoopback && u.Scheme == "http" && !IsLoopbackHost(u.Hostname()) {
			return fmt.Errorf("%s=%q must use https; plain http is allowed only on a loopback address for development", name, value)
		}
		return nil
	}
}

// Emails accepts a comma-separated list of full email addresses.
func Emails() Rule {
	return func(name, value string) error {
		for p := range strings.SplitSeq(value, ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			a, err := mail.ParseAddress(p)
			if err != nil || a.Address != p || strings.Count(p, "@") != 1 {
				return fmt.Errorf("%s: %q is not a full email address such as ada@example.com", name, p)
			}
		}
		return nil
	}
}

// IsLoopbackHost reports whether h is localhost or a loopback IP address.
func IsLoopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	return ip != nil && ip.IsLoopback()
}
