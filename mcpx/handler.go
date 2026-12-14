package mcpx

import (
	"context"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// DefaultMaxBody bounds an MCP request body when Options.MaxBody is 0.
const DefaultMaxBody = 4 << 20

// Options configure the MCP endpoint.
type Options struct {
	// ResourcePath is where the handler is mounted, e.g. "/mcp".
	//
	// Deprecated: Handler never read it; the mount point is the app's route and the resource comes from
	// oauthas.Options (Resources or ResourceFor). Leave it unset; it is removed in 1.0.0.
	ResourcePath string
	// ResourceMetadataURL goes into the WWW-Authenticate challenge of 401 answers.
	ResourceMetadataURL string
	// Verify turns the bearer credential into the principal passed to newServer; any error answers 401.
	Verify func(ctx context.Context, bearer string) (any, error)
	// MaxBody bounds the request body in bytes (default 4 MiB).
	MaxBody int64
}

const principalKey = "principal"

// Handler serves a stateless streamable-HTTP MCP endpoint with JSON answers. Every request needs a
// bearer credential that Verify accepts; newServer builds the server for that request's principal, so
// tools see exactly the caller's rights.
func Handler(newServer func(r *http.Request, principal any) *mcp.Server, o Options) http.Handler {
	if o.MaxBody <= 0 {
		o.MaxBody = DefaultMaxBody
	}
	verify := func(ctx context.Context, bearer string, _ *http.Request) (*auth.TokenInfo, error) {
		p, err := o.Verify(ctx, bearer)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", auth.ErrInvalidToken, err)
		}
		return &auth.TokenInfo{Extra: map[string]any{principalKey: p}}, nil
	}
	streamable := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		var p any
		if ti := auth.TokenInfoFromContext(r.Context()); ti != nil {
			p = ti.Extra[principalKey]
		}
		return newServer(r, p)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: o.MaxBody})
	protected := auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: o.ResourceMetadataURL, AllowMissingExpiration: true,
	})(streamable)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > o.MaxBody {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, o.MaxBody)
		}
		protected.ServeHTTP(w, r)
	})
}
