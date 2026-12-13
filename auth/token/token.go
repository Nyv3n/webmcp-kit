package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Kind names what a credential grants. The kit defines five kinds every app must register; apps add
// their own kinds (deploy tokens, upload links, ...).
type Kind string

// Kit kinds. An app supplies a prefix for each of them.
const (
	KindSession      Kind = "session"
	KindOAuthAccess  Kind = "oauth_access"
	KindOAuthRefresh Kind = "oauth_refresh"
	KindOAuthCode    Kind = "oauth_code"
	KindDeviceCode   Kind = "device_code"
)

// kitKinds must all be present in a registry.
var kitKinds = []Kind{KindSession, KindOAuthAccess, KindOAuthRefresh, KindOAuthCode, KindDeviceCode}

const (
	prefixLen = 4
	bodyBytes = 32
	bodyLen   = 43 // base64url without padding of 32 bytes
	plainLen  = prefixLen + bodyLen
)

// ErrMalformed is returned for a value that cannot be a credential of a registered kind: wrong
// length, alphabet or prefix.
var ErrMalformed = errors.New("token: malformed credential")

// ErrWrongKind is returned when a well-formed credential of another kind is presented.
var ErrWrongKind = errors.New("token: credential of the wrong kind")

var prefixRe = regexp.MustCompile(`^[a-z]{3}_$`)

// Registry maps credential kinds to their prefixes. It is immutable after NewRegistry.
type Registry struct {
	byKind   map[Kind]string
	byPrefix map[string]Kind
	redact   *regexp.Regexp
}

// NewRegistry checks and freezes the prefixes: every kit kind must be present, each prefix must be
// three lower-case ASCII letters followed by "_", and no prefix may be used twice.
func NewRegistry(prefixes map[Kind]string) (*Registry, error) {
	var errs []error
	for _, k := range kitKinds {
		if _, ok := prefixes[k]; !ok {
			errs = append(errs, fmt.Errorf("token: kit kind %q needs a prefix", k))
		}
	}
	r := &Registry{byKind: map[Kind]string{}, byPrefix: map[string]Kind{}}
	kinds := make([]Kind, 0, len(prefixes))
	for k := range prefixes {
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)
	for _, k := range kinds {
		p := prefixes[k]
		switch {
		case k == "":
			errs = append(errs, errors.New("token: empty kind name"))
		case !prefixRe.MatchString(p):
			errs = append(errs, fmt.Errorf("token: prefix %q of kind %q must be three lower-case letters and \"_\", e.g. \"abc_\"", p, k))
		case r.byPrefix[p] != "":
			errs = append(errs, fmt.Errorf("token: prefix %q is used by kinds %q and %q", p, r.byPrefix[p], k))
		default:
			r.byKind[k] = p
			r.byPrefix[p] = k
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	stems := make([]string, 0, len(r.byPrefix))
	for p := range r.byPrefix {
		stems = append(stems, regexp.QuoteMeta(strings.TrimSuffix(p, "_")))
	}
	slices.Sort(stems)
	r.redact = regexp.MustCompile(`\b(?:` + strings.Join(stems, "|") + `)_[A-Za-z0-9_-]{43}`)
	return r, nil
}

// New returns a fresh credential of kind k (256 random bits) and its SHA-256 hash. Only the hash is
// stored; the plain value is shown once.
func (r *Registry) New(k Kind) (plain string, hash [32]byte, err error) {
	p, ok := r.byKind[k]
	if !ok {
		return "", hash, fmt.Errorf("token: kind %q is not registered", k)
	}
	var raw [bodyBytes]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", hash, err
	}
	plain = p + base64.RawURLEncoding.EncodeToString(raw[:])
	return plain, Hash(plain), nil
}

// Parse checks the shape of plain and returns its kind and hash. It does not check that the
// credential exists; callers look the hash up.
func (r *Registry) Parse(plain string) (Kind, [32]byte, error) {
	if len(plain) != plainLen {
		return "", [32]byte{}, ErrMalformed
	}
	k, ok := r.byPrefix[plain[:prefixLen]]
	if !ok {
		return "", [32]byte{}, ErrMalformed
	}
	for i := prefixLen; i < plainLen; i++ {
		if !isBase64URL(plain[i]) {
			return "", [32]byte{}, ErrMalformed
		}
	}
	return k, Hash(plain), nil
}

// Require parses plain and checks that it is of one of the accepted kinds.
func (r *Registry) Require(plain string, accept ...Kind) ([32]byte, error) {
	k, h, err := r.Parse(plain)
	if err != nil {
		return h, err
	}
	if !slices.Contains(accept, k) {
		return [32]byte{}, ErrWrongKind
	}
	return h, nil
}

// Prefixes returns a copy of the kind-to-prefix map.
func (r *Registry) Prefixes() map[Kind]string {
	out := make(map[Kind]string, len(r.byKind))
	for k, p := range r.byKind {
		out[k] = p
	}
	return out
}

// RedactPattern matches every credential of a registered prefix, for log redaction.
func (r *Registry) RedactPattern() *regexp.Regexp { return r.redact }

// Hash returns the storage hash of a credential.
func Hash(plain string) [32]byte { return sha256.Sum256([]byte(plain)) }

// Hint returns the last four characters of a credential for display, or "" for shorter values.
func Hint(plain string) string {
	if len(plain) < 4 {
		return ""
	}
	return plain[len(plain)-4:]
}

func isBase64URL(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}
