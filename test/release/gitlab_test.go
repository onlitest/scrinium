package release_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	projectPath  = "acme/tools/demo"
	projectID    = "4242"
	privateToken = "glpat-SECRET-private-0001"
	jobToken     = "SECRET-job-token-0002"
	pipelineURL  = "https://gitlab.invalid/acme/tools/demo/-/pipelines/"

	dmgName     = "scrinium-macos-universal.dmg"
	windowsName = "scrinium-windows-setup.exe"
)

type pipeline struct{ ref, sha, status, url string }

type request struct {
	method, path string // path is relative to the project ("" is the project itself)
	private, job string // authentication headers
	afterSuccess bool   // the tag pipeline had already been reported as successful
}

func (r request) anonymous() bool { return r.private == "" && r.job == "" }

// fakeGitLab serves the four APIs of section 4 for a private project, plus the
// download page. Fields
// in the first block are set by the tests, between runs.
type fakeGitLab struct {
	mainPipelines []pipeline // most recent first
	tagStatuses   []string   // one per poll once the tag is on origin; the last repeats; "" is "no pipeline yet"
	olderTag      []string   // statuses of older pipelines of the same tag
	pipelineAfter time.Duration
	failPut       string // name of a file whose upload fails
	noRelease     bool
	badVersion    bool   // release.json is of another version
	badSHA        string // "windows" or "macos": wrong SHA-256 in release.json
	missingFile   string // file named by release.json but not in the registry
	siteStale     int    // page requests still answered with the old page
	siteAfter     time.Duration
	siteNever     bool
	siteBadSHA    string // "windows" or "macos": the page shows another SHA-256

	mu        sync.Mutex
	e         *env
	files     map[string][]byte // "<version>/<file>"
	requests  []request
	siteHits  []request
	polls     int
	tagSeen   time.Time
	published time.Time
	release   string // tag of the existing release
	sitePage  string
	srv       *httptest.Server
}

func newFakeGitLab(t *testing.T, e *env) *fakeGitLab {
	g := &fakeGitLab{
		tagStatuses: []string{"", "created", "running", "success"},
		e:           e,
		files:       map[string][]byte{},
		sitePage:    page("1.1.0", strings.Repeat("a", 64), strings.Repeat("b", 64)),
	}
	g.srv = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *fakeGitLab) api() string  { return g.srv.URL + "/api/v4" }
func (g *fakeGitLab) site() string { return g.srv.URL + "/scarica/" }

func page(version, windows, macos string) string {
	return fmt.Sprintf("<html><body><h1>Scarica</h1><p>Versione %s</p><code>%s</code><code>%s</code></body></html>", version, windows, macos)
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (g *fakeGitLab) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	req := request{
		method: r.Method, private: r.Header.Get("PRIVATE-TOKEN"), job: r.Header.Get("JOB-TOKEN"),
		afterSuccess: !g.published.IsZero(),
	}
	if r.URL.Path == "/scarica/" {
		req.path = r.URL.Path
		g.siteHits = append(g.siteHits, req)
		g.serveSite(w)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), "/api/v4/projects/")
	if !ok {
		g.unexpected(w, r)
		return
	}
	id, sub, _ := strings.Cut(rest, "/")
	req.path = sub
	g.requests = append(g.requests, req)
	g.e.logEvent("http", r.Method, sub)

	if (req.private != "" && req.private != privateToken) || (req.job != "" && req.job != jobToken) || r.Header.Get("Authorization") != "" {
		http.Error(w, `{"message":"401 Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	if name, _ := url.PathUnescape(id); (name != projectPath && id != projectID) || req.anonymous() {
		http.Error(w, `{"message":"404 Project Not Found"}`, http.StatusNotFound)
		return
	}
	switch {
	case sub == "" && r.Method == http.MethodGet:
		writeJSON(w, map[string]any{"id": 4242, "path_with_namespace": projectPath, "visibility": "private"})
	case sub == "pipelines" && r.Method == http.MethodGet:
		g.servePipelines(w, r.URL.Query())
	case strings.HasPrefix(sub, "packages/generic/scrinium/"):
		g.serveFile(w, r, req, strings.TrimPrefix(sub, "packages/generic/scrinium/"))
	case strings.HasPrefix(sub, "releases/") && r.Method == http.MethodGet:
		if tag := strings.TrimPrefix(sub, "releases/"); g.release != "" && tag == g.release {
			writeJSON(w, map[string]any{"tag_name": tag, "name": tag})
			return
		}
		http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
	default:
		g.unexpected(w, r)
	}
}

// unexpected flags a request outside section 4 of the specification.
func (g *fakeGitLab) unexpected(w http.ResponseWriter, r *http.Request) {
	g.e.t.Errorf("request outside the specification: %s %s", r.Method, r.URL)
	http.Error(w, "unexpected", http.StatusNotFound)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (g *fakeGitLab) servePipelines(w http.ResponseWriter, q url.Values) {
	all := append([]pipeline{}, g.mainPipelines...)
	if tag := q.Get("ref"); strings.HasPrefix(tag, "v") {
		all = append(all, g.tagPipelines(tag, q)...)
	}
	list := []map[string]any{}
	for i, p := range all {
		if (q.Has("ref") && q.Get("ref") != p.ref) || (q.Has("sha") && q.Get("sha") != p.sha) ||
			(q.Has("status") && q.Get("status") != p.status) {
			continue
		}
		list = append(list, map[string]any{
			"id": 1000 - i, "ref": p.ref, "sha": p.sha, "status": p.status, "web_url": p.url,
		})
	}
	writeJSON(w, list)
}

// tagPipelines simulates the tag pipeline, which exists only once the tag has
// reached origin, and publishes its results when it reports success.
func (g *fakeGitLab) tagPipelines(tag string, q url.Values) []pipeline {
	sha := g.e.originRef("refs/tags/" + tag)
	if sha == "" || (q.Has("sha") && q.Get("sha") != sha) {
		return nil
	}
	if g.tagSeen.IsZero() {
		g.tagSeen = time.Now()
	}
	status := g.tagStatuses[min(g.polls, len(g.tagStatuses)-1)]
	g.polls++
	if status == "success" && time.Since(g.tagSeen) < g.pipelineAfter {
		status = "running"
	}
	var list []pipeline
	if status != "" {
		list = append(list, pipeline{tag, sha, status, pipelineURL + "900"})
	}
	for i, s := range g.olderTag {
		list = append(list, pipeline{tag, sha, s, fmt.Sprint(pipelineURL, 800-i)})
	}
	if status == "success" && g.published.IsZero() {
		g.publish(tag)
	}
	return list
}

// publish does what the tag pipeline does: Windows file, release.json, releases, site.
func (g *fakeGitLab) publish(tag string) {
	g.published = time.Now()
	version := strings.TrimPrefix(tag, "v")
	g.files[tag+"/"+windowsName] = []byte("windows installer " + tag)
	base := g.e.gh.page() + "/releases/download/" + tag + "/"
	shas := map[string]string{}
	pkg := func(os, name string) map[string]any {
		data := g.files[tag+"/"+name]
		shas[os] = sum(data)
		declared := shas[os]
		if g.badSHA == os {
			declared = strings.Repeat("0", 64)
			shas[os] = declared
		}
		return map[string]any{"url": base + name, "size": len(data), "sha256": declared}
	}
	named := version
	if g.badVersion {
		named = "1.1.0"
	}
	manifest, _ := json.Marshal(map[string]any{
		"version": named, "date": today(),
		"packages": map[string]any{
			"windows": pkg("windows", windowsName),
			"macos":   pkg("macos", dmgName),
			"server":  map[string]any{"url": nil, "size": nil, "sha256": nil},
		},
	})
	g.files[tag+"/release.json"] = manifest
	g.e.gh.release(tag, map[string][]byte{
		"release.json": manifest, windowsName: g.files[tag+"/"+windowsName], dmgName: g.files[tag+"/"+dmgName],
	})
	if g.missingFile != "" {
		delete(g.files, tag+"/"+g.missingFile)
	}
	if !g.noRelease {
		g.release = tag
	}
	if g.siteBadSHA != "" {
		shas[g.siteBadSHA] = strings.Repeat("c", 64)
	}
	if !g.siteNever {
		g.sitePage = page(version, shas["windows"], shas["macos"])
	}
}

func (g *fakeGitLab) serveSite(w http.ResponseWriter) {
	body := g.sitePage
	if len(g.siteHits) <= g.siteStale || (!g.published.IsZero() && time.Since(g.published) < g.siteAfter) {
		body = page("1.1.0", strings.Repeat("a", 64), strings.Repeat("b", 64))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, body)
}

func (g *fakeGitLab) serveFile(w http.ResponseWriter, r *http.Request, req request, name string) {
	switch r.Method {
	case http.MethodPut:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return
		}
		if req.private == "" {
			http.Error(w, `{"message":"401 Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if g.failPut != "" && strings.HasSuffix(name, "/"+g.failPut) {
			http.Error(w, `{"message":"500 Internal Server Error"}`, http.StatusInternalServerError)
			return
		}
		g.files[name] = body
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"message":"201 Created"}`)
	case http.MethodGet:
		data, ok := g.files[name]
		if !ok {
			http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	default:
		g.unexpected(w, r)
	}
}

// sync orders the tests' direct use of the fields with the server's goroutines.
func (g *fakeGitLab) sync() {
	g.mu.Lock()
	defer g.mu.Unlock()
}

// file returns a stored package file.
func (g *fakeGitLab) file(name string) ([]byte, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	b, ok := g.files[name]
	return b, ok
}

// seedDMG stores the three DMG files as if uploaded for the given commit.
func (g *fakeGitLab) seedDMG(tag, commit string) []byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	dmg := []byte("dmg already uploaded for " + tag)
	g.files[tag+"/"+dmgName] = dmg
	g.files[tag+"/"+dmgName+".sha256"] = []byte(sum(dmg) + "  " + dmgName + "\n")
	g.files[tag+"/"+dmgName+".commit"] = []byte(commit + "\n")
	return dmg
}

// seen returns the requests so far that match the filter.
func (g *fakeGitLab) seen(match func(request) bool) []request {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []request
	for _, r := range g.requests {
		if match(r) {
			out = append(out, r)
		}
	}
	return out
}

// uploads returns the paths, "<version>/<file>", of the PUT requests in order.
func (g *fakeGitLab) uploads() []string {
	var out []string
	for _, r := range g.seen(func(r request) bool { return r.method == http.MethodPut }) {
		out = append(out, strings.TrimPrefix(r.path, "packages/generic/scrinium/"))
	}
	return out
}

func (g *fakeGitLab) siteRequests() []request {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]request{}, g.siteHits...)
}
