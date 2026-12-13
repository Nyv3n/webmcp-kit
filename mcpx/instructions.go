package mcpx

import "strings"

// Instructions joins the non-empty, trimmed sections with blank lines (the server instructions an
// MCP client shows the model).
func Instructions(sections ...string) string {
	var out []string
	for _, s := range sections {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, "\n\n")
}
