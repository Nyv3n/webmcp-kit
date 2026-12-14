package app

import (
	"bytes"
	"io/fs"
	"net/http"

	"github.com/Nyv3n/webmcp-kit/webassets"
)

// notBuilt is the page of a binary built without the web app (go run, tests).
const notBuilt = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>App Name</title></head>
<body><main><h1>App Name</h1><p>This binary was built without the web app. Build it with the task runner:
<code>scripts/dev.ps1 build</code> or <code>sh scripts/dev.sh build</code>.</p></main></body></html>`

// webApp serves the built web app: index.html at / (with the content-hashed path of the kit's theme
// script) and its hashed files under /assets/. dist is nil when the binary was built without it.
func webApp(dist fs.FS) (shell, assets http.Handler) {
	if dist == nil {
		page := []byte(notBuilt)
		shell = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(page)
		})
		return shell, http.NotFoundHandler()
	}
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		panic("web app without index.html: " + err.Error())
	}
	index = bytes.ReplaceAll(index, []byte("/_kit/theme.js"), []byte(webassets.Path("theme.js")))
	shell = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	})
	return shell, http.FileServerFS(dist)
}
