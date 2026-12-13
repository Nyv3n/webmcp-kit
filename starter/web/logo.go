// Package web holds the app's Svelte web package and embeds its build output and the logo.
package web

import (
	_ "embed"
	"encoding/json"

	"github.com/Nyv3n/webmcp-kit/webassets"
)

//go:embed logo.json
var logoJSON []byte

// Logo is the app's logo in the kit's icon format, shared with the web app (logo.json).
func Logo() webassets.Icon {
	var icon webassets.Icon
	if err := json.Unmarshal(logoJSON, &icon); err != nil {
		panic("web/logo.json: " + err.Error())
	}
	return icon
}
