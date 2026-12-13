package breakglass

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
)

// MinLength is the minimum length of the break-glass token.
const MinLength = 32

// Token is the optional operator token (<APP>_ADMIN_TOKEN): it acts as admin on /api/v1 and MCP paths
// when nobody can sign in. Only its SHA-256 hash is kept; it is never generated, stored or shown.
type Token struct {
	hash [32]byte
	set  bool
}

// New keeps the hash of plain. An empty plain or disabled gives a token that matches nothing; a
// non-empty plain shorter than MinLength is an error.
func New(plain string, disabled bool) (*Token, error) {
	if plain == "" || disabled {
		return &Token{}, nil
	}
	if len(plain) < MinLength {
		return nil, errors.New("breakglass: the admin token must be at least 32 characters")
	}
	return &Token{hash: sha256.Sum256([]byte(plain)), set: true}, nil
}

// Enabled reports whether a token is configured and not disabled.
func (t *Token) Enabled() bool { return t != nil && t.set }

// Match compares plain with the token in constant time.
func (t *Token) Match(plain string) bool {
	if !t.Enabled() {
		return false
	}
	h := sha256.Sum256([]byte(plain))
	return subtle.ConstantTimeCompare(h[:], t.hash[:]) == 1
}
