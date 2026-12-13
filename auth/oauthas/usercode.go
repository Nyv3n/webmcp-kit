package oauthas

import (
	"crypto/rand"
	"math/big"
	"strings"
)

// userCodeAlphabet has no vowels (no words) and no 0, 1 (confused with O, I, L).
const userCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ23456789"

// newUserCode returns XXXX-XXXX from userCodeAlphabet (28^8 ≈ 3.8e11 codes).
func newUserCode() (string, error) {
	var b strings.Builder
	n := big.NewInt(int64(len(userCodeAlphabet)))
	for i := range 8 {
		if i == 4 {
			b.WriteByte('-')
		}
		x, err := rand.Int(rand.Reader, n)
		if err != nil {
			return "", err
		}
		b.WriteByte(userCodeAlphabet[x.Int64()])
	}
	return b.String(), nil
}

// normalizeUserCode upper-cases, drops separators and re-inserts the dash; "" when it cannot be a code.
func normalizeUserCode(s string) string {
	var b strings.Builder
	for _, c := range strings.ToUpper(s) {
		switch {
		case c == '-' || c == ' ':
			continue
		case strings.ContainsRune(userCodeAlphabet, c):
			b.WriteRune(c)
		default:
			return ""
		}
	}
	if b.Len() != 8 {
		return ""
	}
	v := b.String()
	return v[:4] + "-" + v[4:]
}
