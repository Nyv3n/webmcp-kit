package design

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Rule names reported in findings.
const (
	RuleColourLiteral  = "colour-literal"
	RuleIconUnsafe     = "icon-unsafe"
	RuleIconUnknown    = "icon-unknown"
	RuleExceptionStale = "exception-stale"
	// RuleExceptionFormat reports an exceptions line in the old "<path>:<line> <literal>" form.
	RuleExceptionFormat = "exception-format"
)

// Config names the files the checker reads. Paths are slash-separated and relative to Root.
type Config struct {
	// Root is the directory the other paths are relative to (the directory of design.config.json).
	Root string
	// TokenFile is the one file that defines colour values (the kit's tokens.css).
	TokenFile string
	// ColourFiles are app files that may also hold colour literals (for example extra badge tones).
	ColourFiles []string
	// ExceptionsFile lists accepted literals, one per line: "<path> <literal>  # <reason>". An entry
	// accepts every occurrence of that exact literal in that file, so edits elsewhere never make it stale;
	// it is stale when the file no longer contains the literal or the reason is missing.
	ExceptionsFile string
	// IconFile is the icon set (icons.json): name -> [[tag, {attr: value}], ...].
	IconFile string
	// Sources are glob patterns (*, **, ?, {a,b}) of the files to check.
	Sources []string
}

// Finding is one rule violation at a file and line.
type Finding struct {
	File    string
	Line    int
	Literal string
	Rule    string
	// Fix, when set, is how to resolve the finding.
	Fix string
}

func (f Finding) String() string {
	s := fmt.Sprintf("%s:%d: %s %s", f.File, f.Line, f.Rule, f.Literal)
	if f.Fix != "" {
		s += " (fix: " + f.Fix + ")"
	}
	return s
}

// fileConfig is design.config.json; unknown keys are refused.
type fileConfig struct {
	TokenFile   string   `json:"tokenFile"`
	ColourFiles []string `json:"colourFiles"`
	Exceptions  string   `json:"exceptions"`
	Sources     []string `json:"sources"`
	Icons       string   `json:"icons"`
}

// LoadConfig reads design.config.json. Keys other than tokenFile, colourFiles, exceptions, sources and
// icons are refused; tokenFile, sources and icons are required. Root is the file's directory.
func LoadConfig(file string) (Config, error) {
	data, err := os.ReadFile(file) //nolint:gosec // the path is the operator's own config file
	if err != nil {
		return Config{}, fmt.Errorf("design config: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var fc fileConfig
	if err := dec.Decode(&fc); err != nil {
		return Config{}, fmt.Errorf("design config %s: %w (allowed keys: tokenFile, colourFiles, exceptions, sources, icons)", file, err)
	}
	var missing []string
	if fc.TokenFile == "" {
		missing = append(missing, "tokenFile")
	}
	if len(fc.Sources) == 0 {
		missing = append(missing, "sources")
	}
	if fc.Icons == "" {
		missing = append(missing, "icons")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("design config %s: missing %s", file, strings.Join(missing, ", "))
	}
	return Config{
		Root:           filepath.Dir(file),
		TokenFile:      fc.TokenFile,
		ColourFiles:    fc.ColourFiles,
		ExceptionsFile: fc.Exceptions,
		IconFile:       fc.Icons,
		Sources:        fc.Sources,
	}, nil
}

// Check runs every rule and returns the findings sorted by file, line and literal.
func Check(cfg Config) ([]Finding, error) {
	root := cfg.Root
	if root == "" {
		root = "."
	}
	return check(os.DirFS(root), cfg)
}

func check(fsys fs.FS, cfg Config) ([]Finding, error) {
	names, err := iconNames(fsys, cfg.IconFile)
	if err != nil {
		return nil, err
	}
	findings := names.findings

	sources, err := expandSources(fsys, cfg.Sources)
	if err != nil {
		return nil, err
	}
	colourOK := map[string]bool{clean(cfg.TokenFile): true}
	for _, f := range cfg.ColourFiles {
		colourOK[clean(f)] = true
	}
	for _, src := range sources {
		data, err := fs.ReadFile(fsys, src)
		if err != nil {
			return nil, fmt.Errorf("design check: %w", err)
		}
		findings = append(findings, checkSource(src, data, !colourOK[src], names.set)...)
	}

	if cfg.ExceptionsFile != "" {
		findings, err = applyExceptions(fsys, clean(cfg.ExceptionsFile), findings)
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Literal < b.Literal
	})
	return findings, nil
}

func clean(p string) string { return path.Clean(filepath.ToSlash(p)) }

// ---------- icons ----------

var (
	allowedTags  = map[string]bool{"path": true, "circle": true, "rect": true, "line": true, "polyline": true, "polygon": true, "ellipse": true}
	allowedAttrs = map[string]bool{"d": true, "cx": true, "cy": true, "r": true, "rx": true, "ry": true, "x": true, "y": true, "x1": true, "y1": true, "x2": true, "y2": true, "width": true, "height": true, "points": true}
)

type iconSet struct {
	set      map[string]bool
	findings []Finding
}

func iconNames(fsys fs.FS, file string) (iconSet, error) {
	file = clean(file)
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return iconSet{}, fmt.Errorf("design check: icons: %w", err)
	}
	var icons map[string][][]json.RawMessage
	if err := json.Unmarshal(data, &icons); err != nil {
		return iconSet{}, fmt.Errorf("design check: icons %s: %w", file, err)
	}
	out := iconSet{set: map[string]bool{}}
	lines := strings.Split(string(data), "\n")
	lineOf := func(name string) int {
		needle := strconv.Quote(name) + ":"
		for i, l := range lines {
			if strings.Contains(strings.ReplaceAll(l, `": `, `":`), needle) {
				return i + 1
			}
		}
		return 1
	}
	for name, shapes := range icons {
		out.set[name] = true
		for _, shape := range shapes {
			var tag string
			attrs := map[string]string{}
			if len(shape) != 2 || json.Unmarshal(shape[0], &tag) != nil || json.Unmarshal(shape[1], &attrs) != nil {
				out.findings = append(out.findings, Finding{file, lineOf(name), name, RuleIconUnsafe, ""})
				continue
			}
			if !allowedTags[tag] {
				out.findings = append(out.findings, Finding{file, lineOf(name), tag, RuleIconUnsafe, ""})
			}
			for a := range attrs {
				if !allowedAttrs[a] { // covers on* handlers, href and style
					out.findings = append(out.findings, Finding{file, lineOf(name), a, RuleIconUnsafe, ""})
				}
			}
		}
	}
	return out, nil
}

// ---------- sources ----------

// skipDirs are never walked: installed packages and build output.
var skipDirs = map[string]bool{"node_modules": true, "dist": true, ".git": true}

func expandSources(fsys fs.FS, patterns []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, p := range patterns {
		p = clean(p)
		re, err := globRegexp(p)
		if err != nil {
			return nil, err
		}
		base := staticPrefix(p)
		if _, err := fs.Stat(fsys, base); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err = fs.WalkDir(fsys, base, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if name != base && skipDirs[d.Name()] {
					return fs.SkipDir
				}
				return nil
			}
			if re.MatchString(name) && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("design check: %s: %w", p, err)
		}
	}
	sort.Strings(out)
	return out, nil
}

// staticPrefix is the directory part of a pattern before its first wildcard.
func staticPrefix(p string) string {
	i := strings.IndexAny(p, "*?{[")
	if i < 0 {
		return path.Dir(p)
	}
	d := path.Dir(p[:i] + "x")
	return d
}

// globRegexp turns a glob with *, **, ? and {a,b} into an anchored regular expression.
func globRegexp(p string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("^")
	depth := 0
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '*' && strings.HasPrefix(p[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case c == '*' && strings.HasPrefix(p[i:], "**"):
			b.WriteString(".*")
			i++
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		case c == '{':
			b.WriteString("(?:")
			depth++
		case c == '}' && depth > 0:
			b.WriteString(")")
			depth--
		case c == ',' && depth > 0:
			b.WriteString("|")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

var (
	// Functional colour notations, anywhere in a source file.
	reFunc = regexp.MustCompile(`\b(?:rgba?|hsla?|oklch|oklab|lab|lch|color)\(`)
	// A declaration of a colour-bearing property (CSS, inline style objects) or an SVG paint attribute.
	reDecl = regexp.MustCompile(`(?i)(?:^|[\s;{(,'"])(--[\w-]+|color|background(?:-color)?|border(?:-[a-z-]+)?|outline(?:-color)?|fill|stroke|box-shadow|text-shadow|caret-color|accent-color|column-rule(?:-color)?|text-decoration(?:-color)?|stop-color|flood-color|lighting-color|scrollbar-color)\s*(?::|=)\s*["']?([^;}"']*)`)
	reHex  = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`)
	reWord = regexp.MustCompile(`[A-Za-z]+`)
	// Icon names used in markup: <Icon name="x"> and icon="x" on any component.
	reIconName = regexp.MustCompile(`<Icon\b[^>]*?\bname="([^"{}]+)"`)
	reIconProp = regexp.MustCompile(`<[A-Z]\w*\b[^>]*?\bicon="([^"{}]+)"`)
	reComment  = regexp.MustCompile(`/\*.*?\*/`)
)

func checkSource(file string, data []byte, colours bool, icons map[string]bool) []Finding {
	var out []Finding
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := reComment.ReplaceAllString(sc.Text(), "")
		if colours {
			for _, lit := range colourLiterals(line) {
				out = append(out, Finding{file, n, lit, RuleColourLiteral, ""})
			}
		}
		for _, re := range []*regexp.Regexp{reIconName, reIconProp} {
			for _, m := range re.FindAllStringSubmatch(line, -1) {
				if !icons[m[1]] {
					out = append(out, Finding{file, n, m[1], RuleIconUnknown, ""})
				}
			}
		}
	}
	return out
}

// colourLiterals returns the colour literals of one line: functional notations anywhere, hex values and
// named colours in the value of a colour-bearing property.
func colourLiterals(line string) []string {
	var out []string
	for _, loc := range reFunc.FindAllStringIndex(line, -1) {
		out = append(out, line[loc[0]:closeParen(line, loc[1]-1)])
	}
	for _, m := range reDecl.FindAllStringSubmatch(line, -1) {
		value := reFunc.ReplaceAllString(m[2], "(") // functional values are reported above
		out = append(out, reHex.FindAllString(value, -1)...)
		for _, loc := range reWord.FindAllStringIndex(value, -1) {
			w := value[loc[0]:loc[1]]
			if !namedColours[strings.ToLower(w)] {
				continue
			}
			if loc[0] > 0 && strings.ContainsRune("-_.$#", rune(value[loc[0]-1])) {
				continue // part of a name such as var(--danger-text)
			}
			if loc[1] < len(value) && strings.ContainsRune("-_(", rune(value[loc[1]])) {
				continue
			}
			out = append(out, w)
		}
	}
	return out
}

// closeParen returns the index after the parenthesis matching the one at open (or the line end).
func closeParen(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

// ---------- exceptions ----------

var (
	// reException is one line of the exceptions file: "<path> <literal>  # <reason>".
	reException = regexp.MustCompile(`^(\S+)\s+(.+?)(?:\s+#\s*(.*))?$`)
	// reOldException is the former "<path>:<line> <literal>" form, refused with a fix.
	reOldException = regexp.MustCompile(`^(\S+):(\d+)\s+(.+)$`)
)

func applyExceptions(fsys fs.FS, file string, findings []Finding) ([]Finding, error) {
	data, err := fs.ReadFile(fsys, file)
	if errors.Is(err, fs.ErrNotExist) {
		return findings, nil
	}
	if err != nil {
		return nil, fmt.Errorf("design check: exceptions: %w", err)
	}
	type exc struct {
		file, literal string
		line          int
		ok            bool // has a reason
	}
	var excs []exc
	for i, raw := range strings.Split(string(data), "\n") {
		l := strings.TrimSpace(raw)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if m := reOldException.FindStringSubmatch(l); m != nil {
			findings = append(findings, Finding{file, i + 1, m[1] + ":" + m[2], RuleExceptionFormat,
				"line numbers are no longer part of an exception; write " + strconv.Quote(m[1]+" "+m[3])})
			continue
		}
		m := reException.FindStringSubmatch(l)
		if m == nil {
			findings = append(findings, Finding{file, i + 1, l, RuleExceptionStale, `write "<path> <literal>  # <reason>"`})
			continue
		}
		excs = append(excs, exc{clean(m[1]), strings.TrimSpace(m[2]), i + 1, strings.TrimSpace(m[3]) != ""})
	}
	used := make([]bool, len(excs))
	kept := findings[:0:0]
	for _, f := range findings {
		suppressed := false
		for i, e := range excs {
			if e.ok && f.File != file && e.file == f.File && e.literal == f.Literal {
				used[i], suppressed = true, true
			}
		}
		if !suppressed {
			kept = append(kept, f)
		}
	}
	for i, e := range excs {
		switch {
		case !e.ok:
			kept = append(kept, Finding{file, e.line, e.literal, RuleExceptionStale, `add the reason after "  # "`})
		case !used[i]:
			kept = append(kept, Finding{file, e.line, e.literal, RuleExceptionStale, "the literal no longer occurs in " + e.file + "; remove the line"})
		}
	}
	return kept, nil
}

// namedColours are the CSS named colours (CSS Color Module Level 4), lower case.
var namedColours = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue
	blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue
	darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid
	darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink
	deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold
	goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush
	lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey
	lightpink lightsalmon lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime
	limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen
	mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin
	navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise
	palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red rosybrown royalblue
	saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue slategray slategrey snow
	springgreen steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen`) {
		m[n] = true
	}
	return m
}()
