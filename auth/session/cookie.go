package session

import "net/http"

// CookieNames returns the session and login-state cookie names: "__Host-<name>_session" and
// "__Host-<name>_login" on https (pinned to the origin), "<name>_session" and "<name>_login" on
// loopback http, where the __Host- prefix is not allowed.
func CookieNames(name string, secure bool) (session, login string) {
	if secure {
		return "__Host-" + name + "_session", "__Host-" + name + "_login"
	}
	return name + "_session", name + "_login"
}

// SetCookie writes an HttpOnly, SameSite=Lax cookie on path "/"; maxAge < 0 expires it.
func (m *Manager) SetCookie(w http.ResponseWriter, name, value string, maxAge int) {
	m.set(w, name, value, maxAge)
}

func (m *Manager) set(w http.ResponseWriter, name, value string, maxAge int) {
	//nolint:gosec // G124: Secure is set whenever the public URL is https; plain http only on loopback
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true,
		Secure: m.o.Secure, SameSite: http.SameSiteLaxMode})
}
