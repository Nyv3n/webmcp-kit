package oidc

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"time"

	"github.com/Nyv3n/webmcp-kit/auth/secretbox"
)

// StateContext is the secretbox context of the login cookie.
const StateContext = "webmcp-kit/login"

// StateMaxAge is how long a sign-in may take (also the login cookie's Max-Age).
const StateMaxAge = 600 * time.Second

// SealState encrypts st for the login cookie.
func SealState(b *secretbox.Box, st LoginState) (string, error) {
	raw, err := json.Marshal(st)
	if err != nil {
		return "", err
	}
	sealed, err := b.Seal(raw, StateContext)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// OpenState decrypts a login cookie: ErrInvalid for tampered or foreign values, ErrExpired when older
// than maxAge.
func OpenState(b *secretbox.Box, v string, maxAge time.Duration) (LoginState, error) {
	var st LoginState
	raw, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil {
		return st, ErrInvalid
	}
	plain, err := b.Open(raw, StateContext)
	if err != nil {
		return st, ErrInvalid
	}
	if err := json.Unmarshal(plain, &st); err != nil || st.State == "" {
		return LoginState{}, ErrInvalid
	}
	if age := time.Since(st.Created); age > maxAge || age < -time.Minute {
		return LoginState{}, ErrExpired
	}
	return st, nil
}

// SafeReturnPath returns p if it is a same-origin path, else "/": it must start with "/", its second
// character must not be "/" or "\", it must hold no control characters, be at most 500 bytes, and its
// percent-decoded form must not start with "//" or "/\" or hold control characters.
func SafeReturnPath(p string) string {
	if !safePath(p) {
		return "/"
	}
	dec, err := url.PathUnescape(p)
	if err != nil || !safePath(dec) {
		return "/"
	}
	return p
}

func safePath(p string) bool {
	if p == "" || len(p) > 500 || p[0] != '/' || len(p) > 1 && (p[1] == '/' || p[1] == '\\') {
		return false
	}
	for i := 0; i < len(p); i++ {
		if c := p[i]; c < 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}
