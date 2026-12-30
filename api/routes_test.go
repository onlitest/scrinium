// Spec: docs/specs/fetta-8.md §2.3 (section 6) and §2.4: the program carries
// the approved route list and compares its own router with it.
package api_test

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/api"
)

func noop(http.ResponseWriter, *http.Request) {}

// approvedFromFile reads the list straight from disk, in file order.
func approvedFromFile(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("allowed_routes.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func TestAllowedRoutesMatchTheFile(t *testing.T) {
	want := approvedFromFile(t)
	if len(want) == 0 {
		t.Fatal("allowed_routes.txt lists no route")
	}
	if got := api.AllowedRoutes(); !slices.Equal(got, want) {
		t.Errorf("AllowedRoutes() = %q\nwant %q", got, want)
	}
}

func TestAllowedRoutesAreMethodAndPath(t *testing.T) {
	seen := map[string]bool{}
	for _, route := range api.AllowedRoutes() {
		method, path, ok := strings.Cut(route, " ")
		if !ok || method == "" || method != strings.ToUpper(method) ||
			!strings.HasPrefix(path, "/") || strings.ContainsAny(path, " \t\r") {
			t.Errorf("%q is not \"METHOD /path\"", route)
		}
		if seen[route] {
			t.Errorf("%q is listed twice", route)
		}
		seen[route] = true
	}
	if !seen["* /*"] {
		t.Error(`the catch-all of the SPA must be listed as "* /*"`)
	}
}

func TestAllowedRoutesCannotBeChangedByACaller(t *testing.T) {
	want := approvedFromFile(t)
	if got := api.AllowedRoutes(); len(got) > 0 {
		got[0] = "GET /tampered"
	}
	if got := api.AllowedRoutes(); !slices.Equal(got, want) {
		t.Error("changing the returned slice changed the approved list")
	}
}

func TestExposedRoutes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		build func(chi.Router)
		want  []string
	}{
		{"empty router", func(chi.Router) {}, nil},
		{
			"sorted by path, then method",
			func(r chi.Router) {
				r.Post("/b", noop)
				r.Put("/a", noop)
				r.Get("/b", noop)
				r.Delete("/a", noop)
				r.Get("/c", noop)
			},
			[]string{"DELETE /a", "PUT /a", "GET /b", "POST /b", "GET /c"},
		},
		{
			"nested routers, groups and parameters",
			func(r chi.Router) {
				r.Route("/api/v1", func(r chi.Router) {
					r.Get("/health", noop)
					r.Group(func(r chi.Router) {
						r.Use(func(next http.Handler) http.Handler { return next })
						r.Delete("/users/{user_id}", noop)
					})
				})
				sub := chi.NewRouter()
				sub.Get("/keys", noop)
				r.Mount("/oidc", sub)
			},
			[]string{
				"GET /api/v1/health",
				"DELETE /api/v1/users/{user_id}",
				"GET /oidc/keys",
			},
		},
		{
			"catch-all for every method, once",
			func(r chi.Router) {
				r.Handle("/*", http.HandlerFunc(noop))
				r.Get("/z", noop)
			},
			[]string{"* /*", "GET /z"},
		},
		{
			"catch-all for one method",
			func(r chi.Router) { r.Get("/*", noop) },
			[]string{"* /*"},
		},
		{
			"a wildcard below a path is an ordinary route",
			func(r chi.Router) { r.Get("/files/*", noop) },
			[]string{"GET /files/*"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := chi.NewRouter()
			tc.build(r)
			got, err := api.ExposedRoutes(r)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("ExposedRoutes() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExposedRoutesHasNoDuplicates(t *testing.T) {
	r := chi.NewRouter()
	r.Handle("/any", http.HandlerFunc(noop)) // every method
	r.Get("/any", noop)                      // registered again
	r.Handle("/*", http.HandlerFunc(noop))
	got, err := api.ExposedRoutes(r)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, route := range got {
		if seen[route] {
			t.Errorf("%q appears twice", route)
		}
		seen[route] = true
	}
	for _, want := range []string{"* /*", "GET /any", "POST /any"} {
		if !seen[want] {
			t.Errorf("%q is missing from %q", want, got)
		}
	}
}

func TestUnapproved(t *testing.T) {
	approved := approvedFromFile(t)
	method, path, _ := strings.Cut(approved[0], " ")
	otherMethod := "TRACE " + path

	for _, tc := range []struct {
		name    string
		exposed []string
		want    []string
	}{
		{"nothing exposed", nil, nil},
		{"the whole list", approved, nil},
		// §2.4: a listed route that is not exposed is not an error.
		{"only part of the list", approved[:1], nil},
		{"catch-all of the SPA", []string{"* /*"}, nil},
		{
			"extra routes keep their order",
			[]string{"POST /zeta", approved[0], "GET /alpha", "* /*"},
			[]string{"POST /zeta", "GET /alpha"},
		},
		{"known path, other method", []string{otherMethod}, []string{otherMethod}},
		{
			"longer than an approved path",
			[]string{method + " " + path + "/extra"},
			[]string{method + " " + path + "/extra"},
		},
		// The catch-all approves itself, not every path.
		{"other wildcard", []string{"GET /ai/*"}, []string{"GET /ai/*"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := api.Unapproved(tc.exposed); !slices.Equal(got, tc.want) {
				t.Errorf("Unapproved() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnapprovedRouteFoundOnARouter(t *testing.T) {
	r := chi.NewRouter()
	r.Handle("/*", http.HandlerFunc(noop))
	r.Get("/api/v1/health", noop)
	r.Get("/api/v1/ai/rejoin", noop)
	exposed, err := api.ExposedRoutes(r)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"GET /api/v1/ai/rejoin"}
	if got := api.Unapproved(exposed); !slices.Equal(got, want) {
		t.Errorf("Unapproved() = %q, want %q", got, want)
	}
}
