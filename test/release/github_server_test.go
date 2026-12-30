package release_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	githubToken = "github_pat_SECRET_0003"
	githubPage  = "/acme/demo"
	githubAPI   = "/repos/acme/demo"
)

var githubBasic = base64.StdEncoding.EncodeToString([]byte("x-access-token:" + githubToken))

type ghRelease struct {
	id                int
	tag, name, body   string
	draft, prerelease bool
	assets            map[string]string
}

type ghRequest struct {
	host, method, path string // path is relative to the repository
	auth, accept       string
}

// fakeGitHub serves section 4.1 on one port per host: "api", "up" (upload_url),
// "web" (public pages and Git) and "cdn", where downloads are redirected. The
// cdn also has another host name, which is what HTTP clients look at to decide
// whether to forward credentials. Fields in the first block are set by the tests.
type fakeGitHub struct {
	private    bool
	repoStatus int    // answer to GET on the repository, with "private": true
	missing    string // public file not found
	altered    string // public file with another content
	failOn     string // "<host> <method>" answered with 500
	failUpload string // name of a file whose upload fails
	redirect   string // "<host> <method>" redirected to the cdn
	releases   []*ghRelease

	mu       sync.Mutex
	e        *env
	requests []ghRequest
	nextID   int
	servers  map[string]*httptest.Server
}

func newFakeGitHub(t *testing.T, e *env) *fakeGitHub {
	g := &fakeGitHub{e: e, nextID: 7000, servers: map[string]*httptest.Server{}}
	for host, serve := range map[string]func(http.ResponseWriter, *http.Request, ghRequest){
		"api": g.serveAPI, "up": g.serveUpload, "web": g.serveWeb, "cdn": g.serveCDN,
	} {
		srv := httptest.NewServer(g.handler(host, serve))
		t.Cleanup(srv.Close)
		g.servers[host] = srv
	}
	return g
}

func (g *fakeGitHub) page() string { return g.servers["web"].URL + githubPage }
func (g *fakeGitHub) api() string  { return g.servers["api"].URL + githubAPI }
func (g *fakeGitHub) cdn() string {
	return strings.Replace(g.servers["cdn"].URL, "127.0.0.1", "localhost", 1)
}

func (g *fakeGitHub) handler(host string, serve func(http.ResponseWriter, *http.Request, ghRequest)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if host == "web" && strings.HasPrefix(r.URL.Path, githubPage+".git/") {
			g.serveGit(w, r)
			return
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		path := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, githubAPI), githubPage)
		req := ghRequest{host, r.Method, strings.Trim(path, "/"), r.Header.Get("Authorization"), r.Header.Get("Accept")}
		g.requests = append(g.requests, req)
		g.e.logEvent("github", host, r.Method, r.URL.String())

		if r.Header.Get("PRIVATE-TOKEN") != "" || r.Header.Get("JOB-TOKEN") != "" {
			g.e.t.Errorf("a GitLab token was sent to GitHub: %s %s", r.Method, r.URL)
		}
		if (host == "web" || host == "cdn") && req.auth != "" {
			g.e.t.Errorf("the GitHub token was sent to %s: %s %s", host, r.Method, r.URL)
		}
		switch host + " " + r.Method {
		case g.redirect:
			http.Redirect(w, r, g.cdn()+"/elsewhere", http.StatusTemporaryRedirect)
		case g.failOn:
			http.Error(w, `{"message":"Server Error"}`, http.StatusInternalServerError)
		default:
			serve(w, r, req)
		}
	}
}

// serveGit is Git's own HTTP server on the bare repository, behind the token.
func (g *fakeGitHub) serveGit(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Basic "+githubBasic {
		w.Header().Set("WWW-Authenticate", `Basic realm="GitHub"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	(&cgi.Handler{
		Path: realGit, Args: []string{"http-backend"}, Root: githubPage + ".git",
		Env: []string{
			"GIT_PROJECT_ROOT=" + g.e.github, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=x-access-token",
			"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		},
	}).ServeHTTP(w, r)
}

func (g *fakeGitHub) unexpected(w http.ResponseWriter, r *http.Request) {
	g.e.t.Errorf("GitHub request outside the specification: %s %s", r.Method, r.URL)
	notFound(w)
}

func notFound(w http.ResponseWriter) {
	http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
}

func (g *fakeGitHub) authorized(w http.ResponseWriter, req ghRequest) bool {
	if req.auth == "Bearer "+githubToken || (req.auth == "" && req.method == http.MethodGet) {
		return true
	}
	http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
	return false
}

func (g *fakeGitHub) serveAPI(w http.ResponseWriter, r *http.Request, req ghRequest) {
	if !strings.HasPrefix(r.URL.Path, githubAPI) {
		g.unexpected(w, r)
		return
	}
	if !g.authorized(w, req) {
		return
	}
	if req.path == "" && g.repoStatus != 0 {
		w.WriteHeader(g.repoStatus)
		_, _ = io.WriteString(w, `{"private": true}`)
		return
	}
	if req.auth == "" && g.private {
		notFound(w)
		return
	}
	id := strings.TrimPrefix(req.path, "releases/")
	index := slices.IndexFunc(g.releases, func(rel *ghRelease) bool { return strconv.Itoa(rel.id) == id })
	switch route := r.Method + " " + req.path; {
	case route == "GET ":
		writeJSON(w, map[string]any{"full_name": "acme/demo", "private": g.private})
	case route == "GET releases":
		limit, err := strconv.Atoi(r.URL.Query().Get("per_page"))
		if err != nil {
			limit = 30
		}
		list := []map[string]any{}
		for _, rel := range g.releases[:min(limit, len(g.releases))] {
			if !rel.draft || req.auth != "" {
				list = append(list, g.describe(rel))
			}
		}
		writeJSON(w, list)
	case route == "POST releases":
		rel := &ghRelease{assets: map[string]string{}}
		if !g.decode(w, r, rel) {
			return
		}
		if bareRef(g.e.github, "refs/tags/"+rel.tag) == "" {
			g.e.t.Errorf("release of %q created before its tag was pushed", rel.tag)
		}
		if !rel.draft && slices.ContainsFunc(g.releases, func(o *ghRelease) bool { return o.tag == rel.tag && !o.draft }) {
			http.Error(w, `{"message":"already_exists"}`, http.StatusUnprocessableEntity)
			return
		}
		g.add(rel)
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, g.describe(rel))
	case r.Method == http.MethodDelete && index >= 0:
		g.releases = slices.Delete(g.releases, index, index+1)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPatch && index >= 0:
		if g.decode(w, r, g.releases[index]) {
			writeJSON(w, g.describe(g.releases[index]))
		}
	default:
		g.unexpected(w, r)
	}
}

// decode applies the fields present in the request to the release.
func (g *fakeGitHub) decode(w http.ResponseWriter, r *http.Request, rel *ghRelease) bool {
	err := json.NewDecoder(r.Body).Decode(&struct {
		Tag        *string `json:"tag_name"`
		Name       *string `json:"name"`
		Body       *string `json:"body"`
		Draft      *bool   `json:"draft"`
		Prerelease *bool   `json:"prerelease"`
	}{&rel.tag, &rel.name, &rel.body, &rel.draft, &rel.prerelease})
	if err != nil {
		http.Error(w, `{"message":"Problems parsing JSON"}`, http.StatusBadRequest)
	}
	return err == nil
}

// describe is the API's view: a draft has a provisional address, as on GitHub.
func (g *fakeGitHub) describe(rel *ghRelease) map[string]any {
	address := rel.tag
	if rel.draft {
		address = fmt.Sprint("untagged-", rel.id)
	}
	return map[string]any{
		"id": rel.id, "tag_name": rel.tag, "name": rel.name, "body": rel.body, "draft": rel.draft, "prerelease": rel.prerelease,
		"html_url":   g.page() + "/releases/tag/" + address,
		"upload_url": fmt.Sprintf("%s%s/releases/%d/assets{?name,label}", g.servers["up"].URL, githubAPI, rel.id),
	}
}

func (g *fakeGitHub) serveUpload(w http.ResponseWriter, r *http.Request, req ghRequest) {
	index := slices.IndexFunc(g.releases, func(rel *ghRelease) bool { return req.path == fmt.Sprintf("releases/%d/assets", rel.id) })
	if r.Method != http.MethodPost || index < 0 {
		g.unexpected(w, r)
		return
	}
	if !g.authorized(w, req) {
		return
	}
	rel, name := g.releases[index], r.URL.Query().Get("name")
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	if !rel.draft {
		g.e.t.Errorf("%s uploaded after the publication", name)
	}
	if ct := r.Header.Get("Content-Type"); ct != "application/octet-stream" || r.ContentLength != int64(len(body)) {
		g.e.t.Errorf("%s uploaded with type %q and length %d, want %d", name, ct, r.ContentLength, len(body))
	}
	if _, twice := rel.assets[name]; twice || name == "" {
		http.Error(w, `{"message":"Validation Failed"}`, http.StatusUnprocessableEntity)
		return
	}
	if name == g.failUpload {
		http.Error(w, `{"message":"Server Error"}`, http.StatusInternalServerError)
		return
	}
	rel.assets[name] = string(body)
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, map[string]any{"id": 1, "name": name, "size": len(body), "state": "uploaded"})
}

func (g *fakeGitHub) serveWeb(w http.ResponseWriter, r *http.Request, req ghRequest) {
	tag, name, _ := strings.Cut(strings.TrimPrefix(req.path, "releases/download/"), "/")
	if latest, ok := strings.CutPrefix(req.path, "releases/latest/download/"); ok {
		tag, name = "", latest
	}
	if r.Method != http.MethodGet || name == "" {
		g.unexpected(w, r)
		return
	}
	for _, rel := range g.releases {
		if g.private || rel.draft || (tag == "" && rel.prerelease) || (tag != "" && rel.tag != tag) {
			continue
		}
		if _, ok := rel.assets[name]; ok && name != g.missing {
			http.Redirect(w, r, g.cdn()+"/"+rel.tag+"/"+name, http.StatusFound)
			return
		}
		break
	}
	notFound(w)
}

func (g *fakeGitHub) serveCDN(w http.ResponseWriter, _ *http.Request, req ghRequest) {
	tag, name, _ := strings.Cut(req.path, "/")
	for _, rel := range g.releases {
		if data, ok := rel.assets[name]; ok && rel.tag == tag {
			if name == g.altered {
				data = "altered"
			}
			_, _ = io.WriteString(w, data)
			return
		}
	}
	notFound(w)
}

// add puts a release first, as the most recent.
func (g *fakeGitHub) add(rel *ghRelease) *ghRelease {
	g.nextID++
	rel.id = g.nextID
	g.releases = slices.Insert(g.releases, 0, rel)
	return rel
}

// release is the outcome of the pipeline seen from publish.
func (g *fakeGitHub) release(tag string, files map[string][]byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	rel := g.add(&ghRelease{tag: tag, name: tag, prerelease: strings.Contains(tag, "-"), assets: map[string]string{}})
	for name, data := range files {
		rel.assets[name] = string(data)
	}
}

func (g *fakeGitHub) sync() {
	g.mu.Lock()
	defer g.mu.Unlock()
}

func (g *fakeGitHub) seen(match func(ghRequest) bool) []ghRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []ghRequest
	for _, r := range g.requests {
		if match(r) {
			out = append(out, r)
		}
	}
	return out
}

func (g *fakeGitHub) writes() []ghRequest {
	return g.seen(func(r ghRequest) bool { return r.method != http.MethodGet })
}

// downloads returns the public files requested, relative to <page>/releases/.
func (g *fakeGitHub) downloads() []string {
	var out []string
	for _, r := range g.seen(func(r ghRequest) bool { return r.host == "web" }) {
		out = append(out, strings.TrimPrefix(r.path, "releases/"))
	}
	return out
}

// snapshot describes every release, most recent first.
func (g *fakeGitHub) snapshot() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for _, rel := range g.releases {
		out = append(out, fmt.Sprintf("%+v %q", *rel, slices.Sorted(maps.Keys(rel.assets))))
	}
	return out
}
