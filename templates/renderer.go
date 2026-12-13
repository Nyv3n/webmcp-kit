package templates

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Nyv3n/webmcp-kit/webassets"
)

//go:embed *.html
var files embed.FS

// Brand is the app's name, logo (an icon of 24 x 24 outline shapes) and one sentence on what it is for.
type Brand struct {
	Name string
	Logo webassets.Icon
	Lead string
}

// Person is one entry of the development sign-in picker.
type Person struct {
	Name, Email string
	// Note is shown next to the person (e.g. "email not verified").
	Note string
}

// Renderer renders the kit's server-side pages: the shared stylesheets and theme.js from webassets, no
// inline style or script, Cache-Control: no-store.
type Renderer struct {
	brand  Brand
	logo   template.HTML
	assets assets
	pages  map[string]*template.Template
}

type assets struct{ Theme, Tokens, Base, Components string }

type view struct {
	Brand   Brand
	Logo    template.HTML
	Assets  assets
	Status  int
	Title   string
	Message string
	Retry   string
	People  []personLink
}

type personLink struct {
	Person
	Link string
}

// New parses the pages for brand.
func New(b Brand) (*Renderer, error) {
	if strings.TrimSpace(b.Name) == "" {
		return nil, errors.New("templates: the brand needs a name")
	}
	logo, err := svg(b.Logo)
	if err != nil {
		return nil, err
	}
	r := &Renderer{brand: b, logo: logo, pages: map[string]*template.Template{},
		assets: assets{Theme: webassets.Path("theme.js"), Tokens: webassets.Path("tokens.css"),
			Base: webassets.Path("base.css"), Components: webassets.Path("components.css")}}
	for _, name := range []string{"signin-result", "device-result", "error", "devidp-picker"} {
		t, err := template.ParseFS(files, "layout.html", name+".html")
		if err != nil {
			return nil, err
		}
		r.pages[name] = t
	}
	return r, nil
}

var shapeAttrs = map[string][]string{
	"path": {"d"}, "circle": {"cx", "cy", "r"}, "rect": {"x", "y", "width", "height", "rx", "ry"},
	"line": {"x1", "y1", "x2", "y2"}, "polyline": {"points"}, "polygon": {"points"}, "ellipse": {"cx", "cy", "rx", "ry"},
}

// svg renders an icon with only the known shape tags and attributes, every value escaped.
func svg(i webassets.Icon) (template.HTML, error) {
	var b strings.Builder
	b.WriteString(`<svg class="icon" viewBox="0 0 24 24" width="28" height="28" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">`)
	for _, s := range i.Shapes {
		allowed, ok := shapeAttrs[s.Tag]
		if !ok {
			return "", errors.New("templates: unsupported logo shape " + s.Tag)
		}
		b.WriteString("<" + s.Tag)
		keys := make([]string, 0, len(s.Attrs))
		for k := range s.Attrs {
			if !slices.Contains(allowed, k) {
				return "", errors.New("templates: unsupported attribute " + k + " on " + s.Tag)
			}
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			b.WriteString(" " + k + `="` + template.HTMLEscapeString(s.Attrs[k]) + `"`)
		}
		b.WriteString("/>")
	}
	b.WriteString("</svg>")
	return template.HTML(b.String()), nil //nolint:gosec // G203: built from allow-listed tags and escaped values
}

func (r *Renderer) render(w http.ResponseWriter, page string, status int, v view) {
	v.Brand, v.Logo, v.Assets, v.Status = r.brand, r.logo, r.assets, status
	var buf bytes.Buffer
	if err := r.pages[page].ExecuteTemplate(&buf, "layout", v); err != nil {
		http.Error(w, "page could not be rendered", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// safeLink accepts only same-origin paths.
func safeLink(s string) string {
	if len(s) < 1 || s[0] != '/' || len(s) > 1 && (s[1] == '/' || s[1] == '\\') {
		return ""
	}
	return s
}

// SignInResult renders a sign-in outcome; retry (a same-origin path, "" for none) becomes a link.
func (r *Renderer) SignInResult(w http.ResponseWriter, status int, title, message, retry string) {
	r.render(w, "signin-result", status, view{Title: title, Message: message, Retry: safeLink(retry)})
}

// DeviceResult renders the outcome of opening a device link.
func (r *Renderer) DeviceResult(w http.ResponseWriter, status int, title, message string) {
	r.render(w, "device-result", status, view{Title: title, Message: message})
}

// Error renders a generic error page.
func (r *Renderer) Error(w http.ResponseWriter, status int, title, message string) {
	r.render(w, "error", status, view{Title: title, Message: message})
}

// DevIDPPicker renders the development provider's person picker; each link is action + "&person=<email>".
func (r *Renderer) DevIDPPicker(w http.ResponseWriter, people []Person, action string) {
	links := make([]personLink, len(people))
	for i, p := range people {
		links[i] = personLink{Person: p, Link: safeLink(action) + "&person=" + url.QueryEscape(p.Email)}
	}
	r.render(w, "devidp-picker", http.StatusOK, view{Title: "Development sign-in", People: links})
}
