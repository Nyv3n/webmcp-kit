package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// GoogleIssuer is the default OpenID Connect issuer.
const GoogleIssuer = "https://accounts.google.com"

// Kit holds the settings every app on the kit reads (the table in docs/config.md).
type Kit struct {
	PublicURL          *url.URL
	Hosted             bool
	ListenAddr         string
	DataDir            string
	SecretKeyFile      string
	OIDC               OIDC
	AdminEmails        []string
	AdminToken         string
	AdminTokenDisabled bool
	SessionIdle        time.Duration
	SessionMax         time.Duration
	TrustedProxies     []netip.Prefix
	RateLimit          int
	RateBurst          int
	RateStrict         int
	AuditRetentionDays int
	LogLevel           slog.Level
	LogEmails          bool

	prefix        string
	keyFileExists bool
}

// OIDC is the identity provider client.
type OIDC struct {
	Issuer, ClientID, ClientSecret string
	// SwitchPrompt is the prompt that asks for the account chooser (oidc.Config.SwitchPrompt).
	SwitchPrompt string
}

// Setting is one effective setting for check-config output.
type Setting struct{ Name, Value string }

// LoadKit reads every kit setting through l. Problems are recorded in l; call l.Finish afterwards
// (after reading the app's own settings).
func LoadKit(l *Loader) Kit {
	k := Kit{prefix: l.prefix}
	pub := l.RequiredMsg("PUBLIC_URL", fmt.Sprintf("set %s to the address people open, e.g. https://app.example.com", l.Name("PUBLIC_URL")), URLOrigin(true))
	if u, err := url.Parse(pub); pub != "" && err == nil && u.Host != "" {
		u.Path, u.RawPath = "", ""
		k.PublicURL = u
		k.Hosted = !IsLoopbackHost(u.Hostname())
	}
	k.ListenAddr = l.String("LISTEN_ADDR", "0.0.0.0:8080", hostPort)
	k.DataDir = l.String("DATA_DIR", "/data", dataDir)
	k.OIDC.Issuer = strings.TrimSuffix(l.String("OIDC_ISSUER", GoogleIssuer, issuerRule(k)), "/")
	redirect := "<PUBLIC_URL>/auth/callback"
	if k.PublicURL != nil {
		redirect = k.PublicURL.String() + "/auth/callback"
	}
	k.OIDC.ClientID = l.RequiredMsg("OIDC_CLIENT_ID", fmt.Sprintf(
		"%s is required: register a client at the identity provider with the redirect URI %s", l.Name("OIDC_CLIENT_ID"), redirect))
	k.OIDC.ClientSecret = l.Secret("OIDC_CLIENT_SECRET", true, 0)
	switch p := l.String("OIDC_SWITCH_PROMPT", "select_account"); p {
	case "select_account", "login":
		k.OIDC.SwitchPrompt = p
	default:
		l.problem("%s=%q must be select_account or login (the prompt that shows the provider's account chooser)", l.Name("OIDC_SWITCH_PROMPT"), p)
	}
	if v := l.RequiredMsg("ADMIN_EMAILS", fmt.Sprintf("%s is required: at least one full email address of an admin", l.Name("ADMIN_EMAILS")), Emails()); v != "" {
		for _, e := range strings.Split(v, ",") {
			if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
				k.AdminEmails = append(k.AdminEmails, e)
			}
		}
	}
	k.SecretKeyFile = l.String("SECRET_KEY_FILE", "")
	if k.SecretKeyFile == "" {
		k.SecretKeyFile = filepath.Join(k.DataDir, "secret.key")
		_, err := os.Stat(k.SecretKeyFile)
		k.keyFileExists = err == nil
	} else {
		k.keyFileExists = true
		if err := checkKeyFile(k.SecretKeyFile); err != nil {
			l.problem("%s: %v", l.Name("SECRET_KEY_FILE"), err)
		}
	}
	k.AdminToken = l.Secret("ADMIN_TOKEN", false, 32)
	k.AdminTokenDisabled = l.Bool("ADMIN_TOKEN_DISABLED", false)
	k.SessionIdle = l.Duration("SESSION_IDLE", 8*time.Hour, time.Minute)
	k.SessionMax = l.Duration("SESSION_MAX", 7*24*time.Hour, time.Minute)
	if k.SessionMax < k.SessionIdle {
		l.problem("%s (%s) must be at least %s (%s)", l.Name("SESSION_MAX"), k.SessionMax, l.Name("SESSION_IDLE"), k.SessionIdle)
	}
	if k.SessionMax > 90*24*time.Hour {
		l.problem("%s (%s) must be at most 90d", l.Name("SESSION_MAX"), k.SessionMax)
	}
	k.TrustedProxies = proxies(l)
	if k.Hosted && len(k.TrustedProxies) == 0 {
		l.problem("%s is required when %s is not a loopback address: list the address or CIDR of the TLS proxy, e.g. 172.18.0.2", l.Name("TRUSTED_PROXIES"), l.Name("PUBLIC_URL"))
	}
	k.RateLimit = l.Int("RATE_LIMIT", 20, 1, 10000)
	k.RateBurst = l.Int("RATE_LIMIT_BURST", 40, 1, 100000)
	if k.RateBurst < k.RateLimit {
		l.problem("%s (%d) must be at least %s (%d)", l.Name("RATE_LIMIT_BURST"), k.RateBurst, l.Name("RATE_LIMIT"), k.RateLimit)
	}
	k.RateStrict = l.Int("RATE_LIMIT_STRICT", 10, 1, 10000)
	k.AuditRetentionDays = l.Int("AUDIT_RETENTION_DAYS", 365, 1, 3650)
	switch lv := l.String("LOG_LEVEL", "info"); lv {
	case "debug":
		k.LogLevel = slog.LevelDebug
	case "info":
		k.LogLevel = slog.LevelInfo
	case "warn":
		k.LogLevel = slog.LevelWarn
	case "error":
		k.LogLevel = slog.LevelError
	default:
		l.problem("%s=%q must be debug, info, warn or error", l.Name("LOG_LEVEL"), lv)
	}
	k.LogEmails = l.Bool("LOG_EMAILS", true)
	return k
}

func hostPort(name, v string) error {
	if _, port, err := net.SplitHostPort(v); err != nil || port == "" {
		return fmt.Errorf("%s=%q must be host:port, e.g. 0.0.0.0:8080", name, v)
	}
	return nil
}

func dataDir(name, v string) error {
	st, err := os.Stat(v)
	switch {
	case err == nil && !st.IsDir():
		return fmt.Errorf("%s=%q is a file, not a directory", name, v)
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		if _, perr := os.Stat(filepath.Dir(filepath.Clean(v))); perr != nil {
			return fmt.Errorf("%s=%q does not exist and its parent directory is missing", name, v)
		}
		return nil
	}
	return fmt.Errorf("%s=%q: %w", name, v, err)
}

func issuerRule(k Kit) Rule {
	return func(name, v string) error {
		u, err := url.Parse(v)
		if err == nil && u.Host != "" && u.RawQuery == "" && u.Fragment == "" {
			if u.Scheme == "https" {
				return nil
			}
			// Plain http only for a development provider: on loopback, or while the app itself runs on loopback.
			if u.Scheme == "http" && (IsLoopbackHost(u.Hostname()) || k.PublicURL != nil && !k.Hosted) {
				return nil
			}
		}
		return fmt.Errorf("%s=%q must be an https URL of an OpenID Connect issuer (http only for a loopback development issuer)", name, v)
	}
}

func checkKeyFile(path string) error {
	b, err := os.ReadFile(path) //nolint:gosec // G304: operator-named key file
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", path, errors.Unwrap(err))
	}
	if len(b) == 32 {
		return nil
	}
	if d, err := hex.DecodeString(strings.TrimRight(string(b), "\r\n")); err == nil && len(d) == 32 {
		return nil
	}
	return fmt.Errorf("%s must hold exactly 32 bytes or 64 hex characters", path)
}

func proxies(l *Loader) []netip.Prefix {
	var out []netip.Prefix
	for _, p := range l.List("TRUSTED_PROXIES", nil) {
		var pre netip.Prefix
		if a, err := netip.ParseAddr(p); err == nil {
			pre = netip.PrefixFrom(a, a.BitLen())
		} else if pp, err := netip.ParsePrefix(p); err == nil {
			pre = pp.Masked()
		} else {
			l.problem("%s: %q is not an IP address or CIDR range", l.Name("TRUSTED_PROXIES"), p)
			continue
		}
		if pre.Bits() == 0 {
			l.problem("%s: %q would trust every address; list only the proxy's address or range", l.Name("TRUSTED_PROXIES"), p)
			continue
		}
		out = append(out, pre)
	}
	for _, p := range l.List("TRUSTED_PROXIES", nil) {
		if p == "*" {
			l.problem("%s: \"*\" would trust every address; list only the proxy's address or range", l.Name("TRUSTED_PROXIES"))
		}
	}
	return out
}

// Effective lists the non-secret settings; secrets appear as "(set)" or "(unset)".
func (k Kit) Effective() []Setting {
	n := func(s string) string { return k.prefix + s }
	secret := func(v string) string {
		if v == "" {
			return "(unset)"
		}
		return "(set)"
	}
	pub := ""
	if k.PublicURL != nil {
		pub = k.PublicURL.String()
	}
	key := k.SecretKeyFile
	if !k.keyFileExists {
		key += " (will be created on first start)"
	}
	proxies := make([]string, len(k.TrustedProxies))
	for i, p := range k.TrustedProxies {
		proxies[i] = p.String()
	}
	return []Setting{
		{n("PUBLIC_URL"), pub},
		{n("LISTEN_ADDR"), k.ListenAddr},
		{n("DATA_DIR"), k.DataDir},
		{n("SECRET_KEY_FILE"), key},
		{n("OIDC_ISSUER"), k.OIDC.Issuer},
		{n("OIDC_CLIENT_ID"), k.OIDC.ClientID},
		{n("OIDC_CLIENT_SECRET"), secret(k.OIDC.ClientSecret)},
		{n("OIDC_SWITCH_PROMPT"), k.OIDC.SwitchPrompt},
		{n("ADMIN_EMAILS"), strings.Join(k.AdminEmails, ",")},
		{n("ADMIN_TOKEN"), secret(k.AdminToken)},
		{n("ADMIN_TOKEN_DISABLED"), strconv.FormatBool(k.AdminTokenDisabled)},
		{n("SESSION_IDLE"), k.SessionIdle.String()},
		{n("SESSION_MAX"), k.SessionMax.String()},
		{n("TRUSTED_PROXIES"), strings.Join(proxies, ",")},
		{n("RATE_LIMIT"), strconv.Itoa(k.RateLimit)},
		{n("RATE_LIMIT_BURST"), strconv.Itoa(k.RateBurst)},
		{n("RATE_LIMIT_STRICT"), strconv.Itoa(k.RateStrict)},
		{n("AUDIT_RETENTION_DAYS"), strconv.Itoa(k.AuditRetentionDays)},
		{n("LOG_LEVEL"), strings.ToLower(k.LogLevel.String())},
		{n("LOG_EMAILS"), strconv.FormatBool(k.LogEmails)},
	}
}
