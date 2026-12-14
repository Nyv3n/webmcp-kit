//go:build !webmcpkit_production

package conformance

import (
	"context"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpProtocols are the MCP protocol versions an agent may speak: the stateless 2026-07-28 protocol and
// the older ones that open with the initialize handshake.
var mcpProtocols = []string{"2026-07-28", "2025-11-25", "2025-06-18", "2025-03-26"}

// mcpSession connects an MCP client speaking version to the resource path with bearer, lists the tools
// and closes the session.
func (h *harness) mcpSession(t *testing.T, path, bearer, version string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	c := mcp.NewClient(&mcp.Implementation{Name: "conformance", Version: version}, nil)
	ct := &mcp.StreamableClientTransport{Endpoint: h.base + path, HTTPClient: h.bearerClient(bearer), MaxRetries: -1}
	cs, err := c.Connect(ctx, ct, &mcp.ClientSessionOptions{ProtocolVersion: version})
	if err != nil {
		t.Fatalf("MCP %s: connect: %v", version, err)
	}
	defer func() { _ = cs.Close() }()
	if _, err := cs.ListTools(ctx, nil); err != nil {
		t.Fatalf("MCP %s: tools/list: %v", version, err)
	}
}
