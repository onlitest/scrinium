// Package api embeds the approved list of the HTTP routes and compares it with
// a router, so that the running application can prove which routes it exposes
// (docs/specs/fetta-8.md §2.6). The contract of the routes is openapi.yaml.
package api

import (
	_ "embed"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
)

//go:embed allowed_routes.txt
var allowedRoutes string

// spaRoute is the catch-all that serves the SPA, whatever the method.
const spaRoute = "/*"

// AllowedRoutes returns the approved routes as "METHOD /path", in the order of
// the file.
func AllowedRoutes() []string {
	var out []string
	for line := range strings.Lines(allowedRoutes) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

// ExposedRoutes returns every route of a router as "METHOD /path", sorted by
// path and method. The catch-all of the SPA counts once, as "* /*".
func ExposedRoutes(r chi.Routes) ([]string, error) {
	type route struct{ method, path string }
	var routes []route
	err := chi.Walk(r, func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if path == spaRoute {
			method = "*"
		}
		routes = append(routes, route{method, path})
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(routes, func(a, b route) int {
		if c := strings.Compare(a.path, b.path); c != 0 {
			return c
		}
		return strings.Compare(a.method, b.method)
	})
	out := make([]string, 0, len(routes))
	for _, x := range slices.Compact(routes) {
		out = append(out, x.method+" "+x.path)
	}
	return out, nil
}

// Unapproved returns the exposed routes that are not in the approved list.
func Unapproved(exposed []string) []string {
	allowed := AllowedRoutes()
	var out []string
	for _, r := range exposed {
		if !slices.Contains(allowed, r) {
			out = append(out, r)
		}
	}
	return out
}
