package httpx

import (
	"net/http"
	"strings"
	"sync"
)

var (
	routesMu sync.Mutex
	routes   = map[*http.ServeMux][]Route{}
)

// Handle registers h on mux and records the route for Routes. Kit packages register through it; apps
// register their own routes through it too, so the conformance suite can check every one.
func Handle(mux *http.ServeMux, pattern string, h http.Handler) {
	mux.Handle(pattern, h)
	method, path, ok := strings.Cut(pattern, " ")
	if !ok {
		method, path = "", pattern
	}
	routesMu.Lock()
	routes[mux] = append(routes[mux], Route{Method: method, Pattern: strings.TrimSpace(path)})
	routesMu.Unlock()
}

// HandleFunc is Handle for a function.
func HandleFunc(mux *http.ServeMux, pattern string, f func(http.ResponseWriter, *http.Request)) {
	Handle(mux, pattern, http.HandlerFunc(f))
}

// Routes lists the routes registered on mux through Handle and HandleFunc, in registration order.
func Routes(mux *http.ServeMux) []Route {
	routesMu.Lock()
	defer routesMu.Unlock()
	return append([]Route(nil), routes[mux]...)
}
