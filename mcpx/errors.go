package mcpx

import (
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ToolError is a tool failure the model can correct: the rule broken, the field and bad value, a
// suggestion and a sentence. Never put secrets or server paths in it.
type ToolError struct{ Rule, Field, Value, Suggestion, Detail string }

func (e *ToolError) Error() string {
	var b strings.Builder
	b.WriteString(e.Detail)
	if e.Rule != "" {
		b.WriteString(" (rule " + e.Rule)
		if e.Field != "" {
			b.WriteString(", field " + e.Field)
		}
		if e.Value != "" {
			b.WriteString(", value " + e.Value)
		}
		b.WriteString(")")
	}
	if e.Suggestion != "" {
		b.WriteString(" Try: " + e.Suggestion)
	}
	if b.Len() == 0 {
		return "tool error"
	}
	return strings.TrimSpace(b.String())
}

// Result turns err into an error result: a *ToolError becomes text plus structured content with rule,
// field, value, suggestion and detail; any other error becomes a generic message, so internal details
// (paths, queries) never reach the model.
func Result(err error) *mcp.CallToolResult {
	var te *ToolError
	if !errors.As(err, &te) {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{
			Text: "The tool failed for an internal reason; try again later. If it keeps failing, report the time of the call."}}}
	}
	sc := map[string]string{"rule": te.Rule, "detail": te.Detail}
	for k, v := range map[string]string{"field": te.Field, "value": te.Value, "suggestion": te.Suggestion} {
		if v != "" {
			sc[k] = v
		}
	}
	return &mcp.CallToolResult{IsError: true, StructuredContent: sc, Content: []mcp.Content{&mcp.TextContent{Text: te.Error()}}}
}
