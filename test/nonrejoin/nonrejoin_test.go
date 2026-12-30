// Package nonrejoin contains the negative non-rejoining test required by the
// Technical Annex (§4 point 3, §10, checklist §15.4).
//
// It checks that the routes exposed by the fully wired application match the
// approved allowlist, both ways. With the complete data model it will be
// extended: no API response may contain both a student identifier and a
// clear-text pseudonym, and no export towards Domain B may contain columns
// other than id_ia and the initial password.
package nonrejoin

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/app"
	"github.com/onlitest/scrinium/internal/config"
)

func TestRoutesMatchAllowlist(t *testing.T) {
	allowed := readAllowlist(t, "../../api/allowed_routes.txt")

	dir := t.TempDir()
	a, err := app.New(context.Background(), config.Config{
		Mode:      config.ModeServer,
		Addr:      "127.0.0.1:0",
		DBDriver:  "sqlite",
		DBDSN:     filepath.Join(dir, "scrinium.db"),
		DataDir:   dir,
		PublicURL: "http://scrinium.test",
		Keystore:  config.KeystoreMemory,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r, ok := a.Handler.(chi.Routes)
	if !ok {
		t.Fatalf("app handler is %T, not a chi router", a.Handler)
	}

	var got []string
	err = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route == "/*" {
			method = "*" // the SPA answers any method routed by chi
		}
		got = append(got, method+" "+route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for _, g := range got {
		seen[g] = true
		if !allowed[g] {
			t.Errorf("unapproved route exposed: %q (update allowed_routes.txt after review)", g)
		}
	}
	var missing []string
	for a := range allowed {
		if !seen[a] {
			missing = append(missing, a)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("route in the allowlist but no longer exposed: %q", m)
	}
}

func readAllowlist(t *testing.T, name string) map[string]bool {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out[line] = true
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
