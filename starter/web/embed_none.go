//go:build !embedweb

package web

import "io/fs"

// Dist returns nil: this binary was built without the web app (tests, go vet, lint). Build it with the
// task runner's build target, which compiles with -tags embedweb after building the web package.
func Dist() fs.FS { return nil }
