//go:build ignore

// gen copies the built kit files (pnpm --dir web build writes them to web/dist/kit) into webassets/kit,
// where they are embedded. Run it with `go generate ./webassets` after building the web package.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

var names = []string{"tokens.css", "base.css", "components.css", "theme.js", "icons.json"}

func main() {
	src := flag.String("src", "../web/dist/kit", "directory of the built kit files")
	dst := flag.String("dst", "kit", "directory the files are embedded from")
	flag.Parse()
	if err := os.MkdirAll(*dst, 0o755); err != nil {
		fail(err)
	}
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(*src, n))
		if err != nil {
			fail(fmt.Errorf("%w (build the web package first: pnpm --dir web build)", err))
		}
		if err := os.WriteFile(filepath.Join(*dst, n), data, 0o644); err != nil { //nolint:gosec // build output, not secret
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "webassets gen:", err)
	os.Exit(1)
}
