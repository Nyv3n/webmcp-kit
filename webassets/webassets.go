package webassets

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:generate go run gen.go -src ../web/dist/kit -dst kit

//go:embed kit/tokens.css kit/base.css kit/components.css kit/theme.js kit/icons.json
var embedded embed.FS

// Prefix is the URL path the Handler serves.
const Prefix = "/_kit/"

var contentTypes = map[string]string{
	".css":  "text/css; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".json": "application/json",
}

type asset struct {
	name string
	data []byte
}

var (
	kitFS  fs.FS
	byName = map[string]string{} // plain name -> hashed URL path
	byPath = map[string]asset{}  // hashed URL path -> asset
)

func init() {
	sub, err := fs.Sub(embedded, "kit")
	if err != nil {
		panic(err)
	}
	kitFS = sub
	entries, err := fs.ReadDir(sub, ".")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		data, err := fs.ReadFile(sub, e.Name())
		if err != nil {
			panic(err)
		}
		sum := sha256.Sum256(data)
		ext := path.Ext(e.Name())
		p := Prefix + strings.TrimSuffix(e.Name(), ext) + "." + hex.EncodeToString(sum[:6]) + ext
		byName[e.Name()] = p
		byPath[p] = asset{name: e.Name(), data: data}
	}
}

// FS holds the kit files under their plain names: tokens.css, base.css, components.css, theme.js and
// icons.json.
func FS() fs.FS { return kitFS }

// Path is the content-hashed URL of a kit file, for example "/_kit/tokens.3f2a9c1b0d4e.css", or "" for
// an unknown name. The hash changes only when the file does, so pages can cache it forever.
func Path(name string) string { return byName[name] }

// Handler serves the kit files under their hashed paths (mount it at Prefix) with immutable caching.
// Plain names and unknown paths answer 404; methods other than GET and HEAD answer 405.
func Handler() http.Handler {
	modTime := time.Time{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := byPath[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("Content-Type", contentTypes[path.Ext(a.name)])
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
		h.Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, a.name, modTime, bytes.NewReader(a.data))
	})
}

// Icon is one icon: the shapes of an icons.json entry (also the shape of an app logo).
type Icon struct{ Shapes []Shape }

// Shape is one child element of a 24 x 24 outline icon, such as a path with its d attribute.
type Shape struct {
	Tag   string
	Attrs map[string]string
}

// UnmarshalJSON reads an icons.json entry: [["path", {"d": "…"}], …].
func (i *Icon) UnmarshalJSON(data []byte) error {
	var raw [][]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	shapes := make([]Shape, 0, len(raw))
	for n, r := range raw {
		if len(r) != 2 {
			return fmt.Errorf("icon shape %d: want [tag, attributes]", n)
		}
		var s Shape
		if err := json.Unmarshal(r[0], &s.Tag); err != nil {
			return fmt.Errorf("icon shape %d tag: %w", n, err)
		}
		if err := json.Unmarshal(r[1], &s.Attrs); err != nil {
			return fmt.Errorf("icon shape %d attributes: %w", n, err)
		}
		if s.Tag == "" {
			return errors.New("icon shape without tag")
		}
		shapes = append(shapes, s)
	}
	i.Shapes = shapes
	return nil
}

// MarshalJSON writes the icons.json form.
func (i Icon) MarshalJSON() ([]byte, error) {
	out := make([][2]any, 0, len(i.Shapes))
	for _, s := range i.Shapes {
		out = append(out, [2]any{s.Tag, s.Attrs})
	}
	return json.Marshal(out)
}
