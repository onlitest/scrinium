// Package contract checks that api/openapi.yaml can be read and describes
// the routes of the application.
package contract

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	openAPIFile = "../../api/openapi.yaml"
	routesFile  = "../../api/allowed_routes.txt"
)

// undocumented lists the approved routes that are not part of the JSON API:
// the SPA and the standard OpenID Connect endpoints.
var undocumented = map[string]bool{
	"* /*":                  true,
	"GET /oidc/end_session": true,
	"GET /oidc/keys":        true,
	"POST /oidc/token":      true,
}

var httpMethods = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true, "delete": true,
}

var pathParameter = regexp.MustCompile(`\{[^}]*\}`)

// TestOpenAPIMatchesRoutes fails when the file is not valid YAML, when a
// local $ref points nowhere, or when an operation and the approved routes
// differ. test/nonrejoin compares the same routes with the running server.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	raw, err := os.ReadFile(openAPIFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("api/openapi.yaml is not valid YAML: %v", err)
	}
	checkRefs(t, doc, doc)

	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatal("api/openapi.yaml has no paths")
	}
	documented := map[string]bool{}
	for path, item := range paths {
		operations, ok := item.(map[string]any)
		if !ok {
			t.Errorf("path %s is not a mapping", path)
			continue
		}
		for method := range operations {
			if httpMethods[method] {
				documented[routeKey(strings.ToUpper(method)+" "+path)] = true
			}
		}
	}

	approved := readRoutes(t)
	for route := range approved {
		if !documented[route] {
			t.Errorf("route missing from api/openapi.yaml: %s", route)
		}
	}
	for route := range documented {
		if !approved[route] {
			t.Errorf("api/openapi.yaml documents an unknown route: %s", route)
		}
	}
}

// checkRefs reports the local references that do not resolve in doc.
func checkRefs(t *testing.T, doc map[string]any, node any) {
	t.Helper()
	switch n := node.(type) {
	case map[string]any:
		if ref, ok := n["$ref"].(string); ok && !resolves(doc, ref) {
			t.Errorf("unresolved $ref %q", ref)
		}
		for _, child := range n {
			checkRefs(t, doc, child)
		}
	case []any:
		for _, child := range n {
			checkRefs(t, doc, child)
		}
	}
}

func resolves(doc map[string]any, ref string) bool {
	pointer, ok := strings.CutPrefix(ref, "#/")
	if !ok {
		return false
	}
	var node any = doc
	for _, key := range strings.Split(pointer, "/") {
		m, ok := node.(map[string]any)
		if !ok {
			return false
		}
		if node, ok = m[key]; !ok {
			return false
		}
	}
	return true
}

func readRoutes(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(routesFile)
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || undocumented[line] {
			continue
		}
		routes[routeKey(line)] = true
	}
	return routes
}

// routeKey drops the names of the path parameters, which may differ.
func routeKey(route string) string {
	return pathParameter.ReplaceAllString(route, "{}")
}
