package webassets

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"html/template"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// shapeAttrs are the shape tags of the icon format and the attributes each may carry.
var shapeAttrs = map[string][]string{
	"path": {"d"}, "circle": {"cx", "cy", "r"}, "rect": {"x", "y", "width", "height", "rx", "ry"},
	"line": {"x1", "y1", "x2", "y2"}, "polyline": {"points"}, "polygon": {"points"}, "ellipse": {"cx", "cy", "rx", "ry"},
}

// Markup renders the icon's shapes as SVG elements: only the icon format's tags and attributes, attributes
// sorted, every value escaped. It refuses an icon without shapes and any other tag or attribute.
func (i Icon) Markup() (string, error) {
	if len(i.Shapes) == 0 {
		return "", errors.New("webassets: the icon has no shapes")
	}
	var b strings.Builder
	for _, s := range i.Shapes {
		allowed, ok := shapeAttrs[s.Tag]
		if !ok {
			return "", errors.New("webassets: unsupported icon shape " + s.Tag)
		}
		b.WriteString("<" + s.Tag)
		keys := make([]string, 0, len(s.Attrs))
		for k := range s.Attrs {
			if !slices.Contains(allowed, k) {
				return "", errors.New("webassets: unsupported attribute " + k + " on " + s.Tag)
			}
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			b.WriteString(" " + k + `="` + template.HTMLEscapeString(s.Attrs[k]) + `"`)
		}
		b.WriteString("/>")
	}
	return b.String(), nil
}

var accentPair = regexp.MustCompile(`--accent-text:\s*light-dark\((oklch\([^)]*\)),\s*(oklch\([^)]*\))\)`)

// faviconStyle is the SVG's style block: the stroke in the kit's accent colour (--accent-text), the light
// value and the dark one under prefers-color-scheme: dark.
func faviconStyle() (string, error) {
	tokens, err := fs.ReadFile(kitFS, "tokens.css")
	if err != nil {
		return "", err
	}
	m := accentPair.FindSubmatch(tokens)
	if m == nil {
		return "", errors.New("webassets: tokens.css has no --accent-text light-dark pair")
	}
	return "svg{stroke:" + string(m[1]) + "}@media (prefers-color-scheme: dark){svg{stroke:" + string(m[2]) + "}}", nil
}

// Favicon draws an app's logo (the icon format) as its browser-tab icon: an SVG of the logo's outline
// shapes stroked in the kit's accent colour, light and dark.
func Favicon(logo Icon) ([]byte, error) {
	shapes, err := logo.Markup()
	if err != nil {
		return nil, err
	}
	style, err := faviconStyle()
	if err != nil {
		return nil, err
	}
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke-width="1.75" ` +
		`stroke-linecap="round" stroke-linejoin="round"><style>` + style + `</style>` + shapes + `</svg>`), nil
}

// Favicon paths: both are on the kit's public list (httpx.KitPublic), so the sign-in pages and a signed-out
// browser's own request for /favicon.ico get the icon too.
const (
	FaviconPath    = "/favicon.svg"
	FaviconICOPath = "/favicon.ico"
)

// FaviconHandler serves Favicon(logo) at FaviconPath and FaviconICOPath (mount it on both, GET), cached for
// a day with an ETag. Its Content-Security-Policy allows only the icon's own style block (by hash). It
// refuses a logo Favicon cannot draw, so a broken logo stops the app at start.
func FaviconHandler(logo Icon) (http.Handler, error) {
	svg, err := Favicon(logo)
	if err != nil {
		return nil, err
	}
	style, _ := faviconStyle()
	styleSum := sha256.Sum256([]byte(style))
	csp := "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(styleSum[:]) + "'; frame-ancestors 'none'"
	sum := sha256.Sum256(svg)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != FaviconPath && r.URL.Path != FaviconICOPath {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "image/svg+xml")
		h.Set("Cache-Control", "public, max-age=86400")
		h.Set("ETag", etag)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", csp)
		http.ServeContent(w, r, "favicon.svg", time.Time{}, bytes.NewReader(svg))
	}), nil
}
