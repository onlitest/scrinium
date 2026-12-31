package apitest

// US-43: newer versions and notices (docs/specs/aggiornamenti.md §1–5). No
// request ever leaves 127.0.0.1: the website is fake.

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/config"
)

const (
	updatesPath      = "/api/v1/updates"
	updatesCheckPath = updatesPath + "/check"
	updatesFile      = "/updates.json"
)

type obj = map[string]any

type updateChange struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
}

type updateVersion struct {
	Version string         `json:"version"`
	Date    string         `json:"date"`
	Changes []updateChange `json:"changes"`
}

type updateNotice struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Text     string `json:"text"`
}

type updatesState struct {
	Available   bool            `json:"available"`
	Enabled     bool            `json:"enabled"`
	Current     string          `json:"current"`
	CheckedAt   *time.Time      `json:"checked_at"`
	LastErrorAt *time.Time      `json:"last_error_at"`
	Outdated    bool            `json:"outdated"`
	Versions    []updateVersion `json:"versions"`
	Notices     []updateNotice  `json:"notices"`
}

func (u updatesState) versions() []string {
	out := []string{}
	for _, v := range u.Versions {
		out = append(out, v.Version)
	}
	return out
}

func (u updatesState) notices() []string {
	out := []string{}
	for _, n := range u.Notices {
		out = append(out, n.ID)
	}
	return out
}

func decodeUpdates(t *testing.T, r *Response) updatesState {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	var fields map[string]json.RawMessage
	r.JSON(t, &fields)
	for _, name := range []string{"available", "enabled", "current", "checked_at", "last_error_at", "outdated", "versions", "notices"} {
		if _, ok := fields[name]; !ok {
			t.Fatalf("no %s in %s", name, r.Body)
		}
	}
	var out updatesState
	r.JSON(t, &out)
	if out.Versions == nil || out.Notices == nil {
		t.Fatalf("versions or notices is not an array: %s", r.Body)
	}
	if out.Outdated != (len(out.Versions) > 0) {
		t.Errorf("outdated = %t with versions %v", out.Outdated, out.versions())
	}
	return out
}

func (c *Client) updates() updatesState {
	c.t.Helper()
	return decodeUpdates(c.t, c.Get(updatesPath))
}

func (c *Client) checkUpdates() updatesState {
	c.t.Helper()
	return decodeUpdates(c.t, c.Post(updatesCheckPath, nil))
}

func (c *Client) setUpdates(on bool) updatesState {
	c.t.Helper()
	return decodeUpdates(c.t, c.Put(updatesPath, obj{"enabled": on}))
}

// fakeSite serves updates.json. Modes: "offline" answers 503,
// "404" and "500" send the file with that status, "redirect" sends to a valid
// file at another path.
type fakeSite struct {
	fakeServer
	body []byte
}

func newFakeSite(t *testing.T) *fakeSite {
	s := &fakeSite{body: feedOf(t, nil, nil)}
	s.start(t, func(w http.ResponseWriter, r seenRequest) {
		w.Header().Set("Content-Type", "application/json")
		http.SetCookie(w, &http.Cookie{Name: "visita", Value: "1", Path: "/"})
		switch s.mode {
		case "offline":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "500":
			w.WriteHeader(http.StatusInternalServerError)
			w.Write(s.body)
		case "404":
			w.WriteHeader(http.StatusNotFound)
			w.Write(s.body)
		case "redirect":
			if r.Path == updatesFile {
				w.Header().Set("Location", "/altrove.json")
				w.WriteHeader(http.StatusFound)
				return
			}
			w.Write(s.body)
		default:
			w.Write(s.body)
		}
	})
	return s
}

func (s *fakeSite) url() string { return s.srv.URL + updatesFile }

func (s *fakeSite) publish(body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.body = body
}

func (s *fakeSite) count() int { return len(s.requests("")) }

func feedOf(t *testing.T, versions, notices []obj) []byte {
	t.Helper()
	return mustJSON(t, obj{"schema": 1, "versions": orEmpty(versions), "notices": orEmpty(notices)})
}

func orEmpty(list []obj) []obj {
	if list == nil {
		return []obj{}
	}
	return list
}

func release(version, date string) obj {
	return obj{"version": version, "date": date, "changes": []obj{{"title": "Aggiunto", "items": []string{"Novità della " + version + "."}}}}
}

func notice(id, severity string, affected obj) obj {
	n := obj{"id": id, "severity": severity, "title": "Titolo di " + id, "text": "Testo di " + id + "."}
	if affected != nil {
		n["affected"] = affected
	}
	return n
}

// edited returns a copy of m with a value changed, or removed when it is nil.
func edited(m obj, key string, value any) obj {
	out := maps.Clone(m)
	if value == nil {
		delete(out, key)
	} else {
		out[key] = value
	}
	return out
}

// updatesFixture is a school whose app has an address to check from its next
// start: until then no check can run.
type updatesFixture struct {
	*KeyFixture
	Site *fakeSite
}

func newIdleUpdatesFixture(t *testing.T, version string) *updatesFixture {
	t.Helper()
	f := &updatesFixture{KeyFixture: newKeyFixture(t, noBackupDir), Site: newFakeSite(t)}
	f.E.Cfg.UpdatesURL, f.E.Cfg.Version = f.Site.url(), version
	return f
}

// newUpdatesFixture is an app that has just made its first check, of a file
// without versions: the next one by itself is due in 24 hours.
func newUpdatesFixture(t *testing.T, version string) *updatesFixture {
	t.Helper()
	f := newIdleUpdatesFixture(t, version)
	f.E.Restart()
	waitFor(t, "the first check", func() bool { return f.C.updates().CheckedAt != nil })
	if n := f.Site.count(); n != 1 {
		t.Fatalf("requests at startup = %d, want 1", n)
	}
	return f
}

// gatedSite is a site that keeps every request waiting until letGo.
func gatedSite(t *testing.T, body []byte) (url string, arrived func(), letGo func()) {
	seen, answer := make(chan struct{}, 8), make(chan struct{})
	letGo = sync.OnceFunc(func() { close(answer) })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		seen <- struct{}{}
		<-answer
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(letGo)
	return srv.URL, func() {
		t.Helper()
		select {
		case <-seen:
		case <-time.After(20 * time.Second):
			t.Fatal("no request")
		}
	}, letGo
}

func (f *updatesFixture) wantNow(what string, at *time.Time) {
	f.t.Helper()
	if at == nil || absDur(at.Sub(f.E.Now())) > time.Second {
		f.t.Errorf("%s = %v, want now, %s", what, at, f.E.Now())
	}
}

// restartWith restarts the app as another version.
func (f *updatesFixture) restartWith(version string) {
	f.t.Helper()
	f.E.Stop()
	f.E.Cfg.Version = version
	f.E.Start()
}

// wantQuiet checks that no request has left since there were n.
func (f *updatesFixture) wantQuiet(n int, when string) {
	f.t.Helper()
	settle()
	if got := f.Site.count(); got != n {
		f.t.Errorf("%d requests %s, want none", got-n, when)
	}
}

func TestUS43_BeforeAndAfterTheFirstCheck(t *testing.T) {
	t.Parallel()
	f := newIdleUpdatesFixture(t, "0.1.0")
	url, arrived, letGo := gatedSite(t, feedOf(t, nil, nil))
	siteURL := f.E.Cfg.UpdatesURL
	f.E.Cfg.UpdatesURL = url
	f.E.Restart()
	arrived() // the first check is waiting for its answer
	s := f.C.updates()
	if !s.Available || !s.Enabled || s.Current != "0.1.0" || s.CheckedAt != nil || s.LastErrorAt != nil ||
		len(s.Versions)+len(s.Notices) != 0 {
		t.Errorf("updates before any check = %+v", s)
	}
	letGo()
	waitFor(t, "the first check", func() bool { return f.C.updates().CheckedAt != nil })
	f.E.Cfg.UpdatesURL = siteURL
	f.E.Restart()

	changes := []obj{
		{"title": "Aggiunto", "items": []string{"Una novità.", "<b>Un'altra</b> & altro."}},
		{"title": "", "items": []string{"Senza titolo."}},
	}
	f.Site.publish(feedOf(t,
		[]obj{{"version": "0.2.0", "date": "2027-02-01", "changes": changes}},
		[]obj{notice("2027-02-chiavi", "critical", obj{"from": "0.1.0", "before": "0.1.1"})}))
	seq := f.E.lastSeq()
	s = f.C.checkUpdates()
	f.wantNow("checked_at", s.CheckedAt)
	if s.LastErrorAt != nil || !s.Outdated || !slices.Equal(s.versions(), []string{"0.2.0"}) {
		t.Fatalf("updates = %+v, want 0.2.0", s)
	}
	v := s.Versions[0]
	if v.Date != "2027-02-01" || len(v.Changes) != 2 ||
		v.Changes[0].Title != "Aggiunto" || !slices.Equal(v.Changes[0].Items, []string{"Una novità.", "<b>Un'altra</b> & altro."}) ||
		v.Changes[1].Title != "" || !slices.Equal(v.Changes[1].Items, []string{"Senza titolo."}) {
		t.Errorf("version = %+v, want it as published", v)
	}
	want := updateNotice{ID: "2027-02-chiavi", Severity: "critical", Title: "Titolo di 2027-02-chiavi", Text: "Testo di 2027-02-chiavi."}
	if len(s.Notices) != 1 || s.Notices[0] != want {
		t.Errorf("notices = %+v, want %+v", s.Notices, want)
	}
	if got := f.E.lastSeq(); got != seq {
		t.Errorf("a check wrote %d audit rows", got-seq)
	}

	// The answer of GET is the same, without another request.
	if again := f.C.updates(); !slices.Equal(again.versions(), s.versions()) || !slices.Equal(again.notices(), s.notices()) || again.CheckedAt == nil {
		t.Errorf("updates = %+v, want %+v", again, s)
	}
	if n := f.Site.count(); n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}
}

// Nothing in the request tells one installation from another.
func TestUS43_TheRequestSaysNothing(t *testing.T) {
	t.Parallel()
	f := newUpdatesFixture(t, "v0.1.7-rc.42")
	f.restartWith("3.21.9")
	f.C.checkUpdates() // the first answer set a cookie
	seen := f.Site.requests("")
	if len(seen) != 2 {
		t.Fatalf("requests = %d, want 2", len(seen))
	}
	for _, r := range seen {
		if r.Method != http.MethodGet || r.Path != updatesFile || len(r.Body) != 0 {
			t.Errorf("request = %s %s with %d bytes, want GET %s without a body", r.Method, r.Path, len(r.Body), updatesFile)
		}
		if ua := r.Header.Values("User-Agent"); !slices.Equal(ua, []string{"Scrinium"}) {
			t.Errorf("User-Agent = %q, want Scrinium", ua)
		}
		for _, name := range []string{"Cookie", "Referer", "Authorization", "If-None-Match", "If-Modified-Since"} {
			if v := r.Header.Values(name); len(v) != 0 {
				t.Errorf("%s = %q, want none", name, v)
			}
		}
		for name, values := range r.Header {
			line := strings.ToLower(name + ": " + strings.Join(values, ", "))
			for _, secret := range []string{"0.1.7", "rc.42", "3.21.9", strings.ToLower(schoolCode)} {
				if strings.Contains(line, secret) {
					t.Errorf("%q contains %q", line, secret)
				}
			}
		}
	}
	if !maps.EqualFunc(seen[0].Header, seen[1].Header, slices.Equal) {
		t.Errorf("two versions send different headers: %v and %v", seen[0].Header, seen[1].Header)
	}
}

func TestUS43_OrderOfTheVersions(t *testing.T) {
	t.Parallel()
	f := newUpdatesFixture(t, "0.1.0")
	f.Site.publish(feedOf(t, []obj{
		release("0.9.0", "2027-03-01"), release("0.10.0", "2027-04-01"), release("0.2.0", "2027-02-01"), release("0.10.1", "2027-04-02"),
	}, nil))
	all := []string{"0.10.1", "0.10.0", "0.9.0", "0.2.0"}
	if s := f.C.checkUpdates(); !slices.Equal(s.versions(), all) {
		t.Fatalf("versions = %v, want %v", s.versions(), all)
	}
	n := f.Site.count()
	// The comparison is made again at every start, with the same file.
	for _, c := range []struct {
		version, current string
		newer            int // how many of all, from the first
	}{
		{"0.2.0", "0.2.0", 3},
		{"0.9.0", "0.9.0", 2},
		{"0.10.0", "0.10.0", 1},
		{"0.10.1", "0.10.1", 0},
		{"0.10.2", "0.10.2", 0},
		{"0.11.0-rc.1", "0.11.0-rc.1", 0},
		{"1.0.0", "1.0.0", 0},
		{"0.2.0-rc.1", "0.2.0-rc.1", 4},
		{"0.10.1-rc.2", "0.10.1-rc.2", 1},
		{"v0.9.0", "0.9.0", 2},
		{"v0.9.0-3-gabc1234", "0.9.0", 2},
		{"v0.9.0-dirty", "0.9.0", 2},
		{"v0.10.1-12-gabc1234-dirty", "0.10.1", 0},
		{"v0.2.0-rc.1", "0.2.0-rc.1", 4},
		{"v0.2.0-rc.1-3-gabc1234", "0.2.0-rc.1", 4},
		{"v0.2.0-rc.1-3-gabc1234-dirty", "0.2.0-rc.1", 4},
		{"v0.2.0-rc.1-dirty", "0.2.0-rc.1", 4},
		{"dev", "dev", 4},
		{"abc1234", "abc1234", 4},
		{"abc1234-dirty", "abc1234-dirty", 4},
	} {
		f.restartWith(c.version)
		if s := f.C.updates(); s.Current != c.current || !slices.Equal(s.versions(), all[:c.newer]) {
			t.Errorf("%s: current = %q, versions = %v; want %q, %v", c.version, s.Current, s.versions(), c.current, all[:c.newer])
		}
	}
	f.wantQuiet(n, "after the restarts")
}

func TestUS43_Notices(t *testing.T) {
	t.Parallel()
	f := newUpdatesFixture(t, "0.1.0")
	noSeverity := edited(notice("nessuna", "", nil), "severity", nil)
	f.Site.publish(feedOf(t, nil, []obj{
		notice("info", "info", obj{"from": "0.1.0", "before": "0.3.0"}),
		notice("ignota", "catastrophic", obj{"from": "0.1.0", "before": "0.3.0"}),
		notice("tutte", "warning", nil),
		notice("critica", "critical", obj{"from": "0.2.0-rc.2", "before": "0.2.1"}),
		notice("da", "warning", obj{"from": "0.2.0"}),
		notice("fino-a", "critical", obj{"before": "0.2.0"}),
		noSeverity,
	}))
	s := f.C.checkUpdates()
	for _, n := range s.Notices {
		want := map[string]string{"tutte": "warning", "fino-a": "critical"}[n.ID]
		if want == "" {
			want = "info"
		}
		if n.Severity != want {
			t.Errorf("severity of %s = %q, want %q", n.ID, n.Severity, want)
		}
	}
	if s.Outdated {
		t.Error("outdated without a new version")
	}
	for _, c := range []struct {
		version string
		want    []string
	}{
		{"0.0.9", []string{"fino-a", "tutte", "nessuna"}},
		{"0.1.0", []string{"fino-a", "tutte", "info", "ignota", "nessuna"}}, // from is included
		{"0.2.0-rc.1", []string{"fino-a", "tutte", "info", "ignota", "nessuna"}},
		{"0.2.0-rc.2", []string{"critica", "fino-a", "tutte", "info", "ignota", "nessuna"}},
		{"0.2.0-rc.10", []string{"critica", "fino-a", "tutte", "info", "ignota", "nessuna"}},
		{"0.2.0", []string{"critica", "tutte", "da", "info", "ignota", "nessuna"}}, // before is not
		{"v0.2.0-4-gabc1234", []string{"critica", "tutte", "da", "info", "ignota", "nessuna"}},
		{"0.2.1", []string{"tutte", "da", "info", "ignota", "nessuna"}},
		{"0.10.0", []string{"tutte", "da", "nessuna"}},
		{"dev", []string{"fino-a", "tutte", "nessuna"}}, // before every version
	} {
		f.restartWith(c.version)
		if s := f.C.updates(); !slices.Equal(s.notices(), c.want) {
			t.Errorf("%s: notices = %v, want %v", c.version, s.notices(), c.want)
		}
	}
}

func TestUS43_AnInvalidFileKeepsTheGoodOne(t *testing.T) {
	t.Parallel()
	f := newUpdatesFixture(t, "0.1.0")
	good := feedOf(t, []obj{release("0.2.0", "2027-02-01")}, []obj{notice("buono", "warning", nil)})
	f.Site.publish(good)
	first := f.C.checkUpdates()
	checkedAt := *first.CheckedAt

	wantRefused := func(name string) {
		t.Helper()
		f.E.Advance(3 * time.Second)
		wantError(t, f.C.Post(updatesCheckPath, nil), http.StatusBadGateway, "updates_unreachable")
		s := f.C.updates()
		if !slices.Equal(s.versions(), []string{"0.2.0"}) || !slices.Equal(s.notices(), []string{"buono"}) ||
			s.CheckedAt == nil || !s.CheckedAt.Equal(checkedAt) {
			t.Errorf("%s: updates = %+v, want the file of before", name, s)
		}
		f.wantNow(name+": last_error_at", s.LastErrorAt)
	}

	// A newer version in every wrong file: it must not be shown.
	newer, note := release("0.3.0", "2027-03-01"), notice("nuovo", "info", nil)
	withVersion := func(key string, value any) []byte { return feedOf(t, []obj{newer, edited(newer, key, value)}, nil) }
	withNotice := func(key string, value any) []byte {
		return feedOf(t, []obj{newer}, []obj{note, edited(note, key, value)})
	}
	valid := feedOf(t, []obj{newer}, nil)
	withSchema := func(value any) []byte {
		var m obj
		if err := json.Unmarshal(valid, &m); err != nil {
			t.Fatal(err)
		}
		return mustJSON(t, edited(m, "schema", value))
	}
	padded := func(size int) []byte {
		return append(slices.Clone(valid), []byte(strings.Repeat(" ", size-len(valid)))...)
	}
	for _, c := range []struct {
		name string
		body []byte
	}{
		{"empty", []byte{}},
		{"a web page", []byte("<!DOCTYPE html><title>Accesso alla rete</title>")},
		{"cut", valid[:len(valid)-2]},
		{"text after the JSON", append(slices.Clone(valid), "x"...)},
		{"a list", []byte("[]")},
		{"over 1 MiB", padded(1<<20 + 1)},
		{"schema 2", withSchema(2)},
		{"no schema", withSchema(nil)},
		{"version of two numbers", withVersion("version", "0.4")},
		{"version with v", withVersion("version", "v0.4.0")},
		{"pre-release", withVersion("version", "0.4.0-rc.1")},
		{"version in words", withVersion("version", "ultima")},
		{"no version", withVersion("version", nil)},
		{"Italian date", withVersion("date", "01/03/2027")},
		{"short date", withVersion("date", "2027-3-1")},
		{"date and time", withVersion("date", "2027-03-01T10:00:00Z")},
		{"no date", withVersion("date", nil)},
		{"notice without id", withNotice("id", nil)},
		{"notice with an empty id", withNotice("id", "")},
		{"notice without title", withNotice("title", nil)},
		{"notice without text", withNotice("text", nil)},
		{"bad from", withNotice("affected", obj{"from": "prima"})},
		{"bad before", withNotice("affected", obj{"from": "0.1.0", "before": "0.2"})},
	} {
		f.Site.publish(c.body)
		wantRefused(c.name)
	}

	f.Site.publish(valid)
	for _, mode := range []string{"404", "500", "offline", "redirect"} {
		f.Site.set(mode)
		wantRefused(mode)
	}
	if slices.ContainsFunc(f.Site.requests(""), func(r seenRequest) bool { return r.Path != updatesFile }) {
		t.Error("the redirect was followed")
	}

	// Exactly 1 MiB is fine, and a good file clears the error.
	f.Site.set("")
	f.Site.publish(padded(1 << 20))
	s := f.C.checkUpdates()
	if !slices.Equal(s.versions(), []string{"0.3.0"}) || len(s.Notices) != 0 || s.LastErrorAt != nil {
		t.Errorf("updates = %+v, want 0.3.0 and no error", s)
	}
	f.wantNow("checked_at", s.CheckedAt)

	// No answer at all.
	f.Site.srv.Close()
	wantError(t, f.C.Post(updatesCheckPath, nil), http.StatusBadGateway, "updates_unreachable")
	if s := f.C.updates(); !slices.Equal(s.versions(), []string{"0.3.0"}) || s.LastErrorAt == nil {
		t.Errorf("updates without the site = %+v, want 0.3.0 and an error", s)
	}
}

func TestUS43_UnknownFieldsAndNoVersions(t *testing.T) {
	t.Parallel()
	f := newUpdatesFixture(t, "0.1.0")
	version, note := release("0.2.0", "2027-02-01"), notice("avviso", "info", obj{"from": "0.1.0", "zona": "x"})
	version["firma"] = obj{"a": 1}
	version["changes"] = []obj{{"title": "Corretto", "items": []string{"Un errore."}, "icona": "x"}}
	note["link"] = "https://example.org/"
	f.Site.publish(mustJSON(t, obj{"schema": 1, "versions": []obj{version}, "notices": []obj{note}, "generato": true}))
	if s := f.C.checkUpdates(); !slices.Equal(s.versions(), []string{"0.2.0"}) || !slices.Equal(s.notices(), []string{"avviso"}) ||
		len(s.Versions[0].Changes) != 1 || s.Versions[0].Changes[0].Title != "Corretto" {
		t.Errorf("updates = %+v, want the known fields", s)
	}

	f.Site.publish(feedOf(t, nil, nil))
	if s := f.C.checkUpdates(); s.Outdated || len(s.Notices) != 0 || s.CheckedAt == nil || s.LastErrorAt != nil {
		t.Errorf("updates = %+v, want nothing new and a successful check", s)
	}
}

func TestUS43_SwitchOffAndOn(t *testing.T) {
	t.Parallel()
	f := newUpdatesFixture(t, "0.1.0")
	f.Site.publish(feedOf(t, []obj{release("0.2.0", "2027-02-01")}, []obj{notice("avviso", "critical", nil)}))
	f.C.checkUpdates()
	f.Site.set("offline")
	wantStatus(t, f.C.Post(updatesCheckPath, nil), http.StatusBadGateway)
	f.Site.set("")
	n := f.Site.count()

	wantOff := func(s updatesState) {
		t.Helper()
		if !s.Available || s.Enabled || s.Current != "0.1.0" || s.CheckedAt != nil || s.LastErrorAt != nil ||
			len(s.Versions)+len(s.Notices) != 0 {
			t.Errorf("updates = %+v, want off and empty", s)
		}
	}
	wantOff(f.C.setUpdates(false))
	wantOff(f.C.updates())
	if row := f.E.query("SELECT checked_at, last_error_at, feed FROM update_state"); len(row) != 1 ||
		row[0][0] != nil || row[0][1] != nil || row[0][2] != nil {
		t.Errorf("update_state = %v, want one row with nothing saved", row)
	}
	f.C.setUpdates(false) // no change, no audit row
	wantActor(t, f.oneAudit("updates", "disabled"), f.UserID, "principal")

	wantError(t, f.C.Post(updatesCheckPath, nil), http.StatusConflict, "updates_disabled")
	f.relogin(f.E.Now().Add(25 * time.Hour))
	f.E.Restart()
	f.wantQuiet(n, "while the check is off")
	wantOff(f.C.updates())

	// Turning it on starts a check at once, in the background.
	if s := f.C.setUpdates(true); !s.Enabled {
		t.Errorf("updates = %+v, want on", s)
	}
	waitFor(t, "the check", func() bool { return f.C.updates().CheckedAt != nil })
	if s := f.C.updates(); !slices.Equal(s.versions(), []string{"0.2.0"}) || !slices.Equal(s.notices(), []string{"avviso"}) {
		t.Errorf("updates = %+v, want what the site says", s)
	}
	f.C.setUpdates(true)
	wantActor(t, f.oneAudit("updates", "enabled"), f.UserID, "principal")
	for name, body := range map[string]any{"empty": obj{}, "text": obj{"enabled": "no"}, "not JSON": []byte("{")} {
		if r := f.C.Put(updatesPath, body); r.Status != http.StatusBadRequest || r.Err().Error.Code != "invalid_request" {
			t.Errorf("%s: %d %s, want 400 invalid_request", name, r.Status, r.Body)
		}
	}
	if !f.C.updates().Enabled {
		t.Error("a refused request turned the check off")
	}
	f.wantAuditOK()
}

// A file that arrives after the check was turned off is not kept.
func TestUS43_SwitchOffDuringACheck(t *testing.T) {
	t.Parallel()
	f := newIdleUpdatesFixture(t, "0.1.0")
	url, arrived, letGo := gatedSite(t, feedOf(t, []obj{release("0.2.0", "2027-02-01")}, nil))
	f.E.Cfg.UpdatesURL = url
	f.E.Restart()
	arrived()
	off := make(chan *Response, 1)
	other := f.E.newClient()
	other.Token = f.C.Token
	go func() { off <- other.Put(updatesPath, obj{"enabled": false}) }()
	settle() // the answer may have to wait for the check
	letGo()
	wantStatus(t, <-off, http.StatusOK)
	settle()
	if s := f.C.updates(); s.Enabled || s.CheckedAt != nil || len(s.Versions) != 0 {
		t.Errorf("updates = %+v, want off and empty", s)
	}
	if row := f.E.query("SELECT feed FROM update_state"); len(row) != 1 || row[0][0] != nil {
		t.Errorf("feed = %v, want none", row)
	}
}

func TestUS43_NotAvailable(t *testing.T) {
	t.Parallel()
	f := newUpdatesFixture(t, "0.1.0")
	f.Site.publish(feedOf(t, []obj{release("0.2.0", "2027-02-01")}, []obj{notice("avviso", "info", nil)}))
	f.C.checkUpdates()
	n := f.Site.count()
	f.E.Stop()
	f.E.Cfg.UpdatesURL = ""
	f.E.Start()
	if s := f.C.updates(); s.Available || s.Outdated || s.Current != "0.1.0" || len(s.Versions)+len(s.Notices) != 0 {
		t.Errorf("updates = %+v, want not available and empty", s)
	}
	for _, on := range []bool{true, false} {
		wantError(t, f.C.Put(updatesPath, obj{"enabled": on}), http.StatusConflict, "updates_unavailable")
	}
	wantError(t, f.C.Post(updatesCheckPath, nil), http.StatusConflict, "updates_unavailable")
	f.wantQuiet(n, "without an address")
	if rows := f.E.auditRows(); countAudit(rows, "updates", "enabled")+countAudit(rows, "updates", "disabled") != 0 {
		t.Error("a refused change was audited")
	}
}

func TestUS43_NoRequestBeforeTheSchoolExists(t *testing.T) {
	t.Parallel()
	site := newFakeSite(t)
	e := newEnvWith(t, func(c *config.Config) { c.UpdatesURL, c.Version = site.url(), "0.1.0" })
	settle()
	e.Advance(48 * time.Hour)
	e.Restart()
	settle()
	if n := site.count(); n != 0 {
		t.Fatalf("%d requests before the school exists", n)
	}
	e.newClient().doSetup()
	e.Restart()
	waitFor(t, "the first check", func() bool { return site.count() > 0 })
}

func TestUS43_OnceADay(t *testing.T) {
	t.Parallel()
	f := newIdleUpdatesFixture(t, "0.1.0")
	f.Site.publish(feedOf(t, []obj{release("0.2.0", "2027-02-01")}, nil))
	f.E.Restart()
	waitFor(t, "the first check", func() bool { return f.C.updates().CheckedAt != nil })
	first := f.E.Now()
	f.wantNow("checked_at", f.C.updates().CheckedAt)
	f.E.Restart()
	f.E.SetTime(first.Add(24*time.Hour - time.Minute))
	f.E.Restart()
	f.wantQuiet(1, "within 24 hours")

	f.Site.publish(feedOf(t, []obj{release("0.3.0", "2027-03-01")}, nil))
	f.E.SetTime(first.Add(24*time.Hour + time.Second))
	f.E.Restart()
	waitFor(t, "the check of the next day", func() bool { return f.Site.count() == 2 })
	f.C.login(f.P, "/")
	waitFor(t, "the new file", func() bool { return slices.Equal(f.C.updates().versions(), []string{"0.3.0"}) })
	f.E.Restart()
	f.wantQuiet(2, "after the second check")
}

// Only a successful check counts for the 24 hours.
func TestUS43_AFailedCheckIsTriedAgain(t *testing.T) {
	t.Parallel()
	f := newIdleUpdatesFixture(t, "0.1.0")
	f.Site.set("offline")
	f.E.Restart()
	waitFor(t, "a failed check", func() bool { return f.C.updates().LastErrorAt != nil })
	if s := f.C.updates(); s.CheckedAt != nil || !s.Enabled {
		t.Errorf("updates = %+v, want no successful check", s)
	}
	f.wantQuiet(1, "right after a failure")

	f.Site.publish(feedOf(t, []obj{release("0.2.0", "2027-02-01")}, nil))
	f.Site.set("")
	f.E.Advance(10 * time.Minute)
	f.E.Restart()
	waitFor(t, "a successful check", func() bool { return f.C.updates().CheckedAt != nil })
	if s := f.C.updates(); s.LastErrorAt != nil || !s.Outdated {
		t.Errorf("updates = %+v, want 0.2.0 and no error", s)
	}
}

func TestUS43_AfterAnUpdateOfTheApp(t *testing.T) {
	t.Parallel()
	f := newUpdatesFixture(t, "0.1.0")
	f.Site.publish(feedOf(t, []obj{release("0.2.0", "2027-02-01")}, []obj{notice("vecchia", "critical", obj{"before": "0.2.0"})}))
	if s := f.C.checkUpdates(); !s.Outdated || len(s.Notices) != 1 {
		t.Fatalf("updates = %+v, want 0.2.0 and a notice", s)
	}
	n := f.Site.count()
	f.restartWith("0.2.0")
	if s := f.C.updates(); s.Outdated || len(s.Notices) != 0 || s.Current != "0.2.0" || s.CheckedAt == nil {
		t.Errorf("updates = %+v, want up to date", s)
	}
	f.wantQuiet(n, "after the update")
}

func TestUS43_AWrongAddressIsRefusedAtStartup(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.Stop()
	for _, address := range []string{"ftp://127.0.0.1/updates.json", "file:///tmp/updates.json", "127.0.0.1/updates.json", "/updates.json", "aggiornamenti", "http://"} {
		e.Cfg.UpdatesURL = address
		if err := e.startErr(); err == nil {
			t.Errorf("the app started with the address %q", address)
		}
	}
	e.Cfg.UpdatesURL = ""
	if err := e.startErr(); err != nil {
		t.Errorf("without an address: %v", err)
	}
}

func TestUS43_OnlyForPrincipals(t *testing.T) {
	t.Parallel()
	f := newUpdatesFixture(t, "0.1.0")
	before := f.Site.count()
	f.wantPrincipalOnly(f.newTeacher("Adalgisa", "Bianchini"),
		apiCall{"GET", updatesPath, nil}, apiCall{"PUT", updatesPath, obj{"enabled": false}}, apiCall{"POST", updatesCheckPath, nil})
	if n := f.Site.count(); n != before {
		t.Errorf("refused requests made %d requests to the site", n-before)
	}
	if !f.C.updates().Enabled {
		t.Error("a refused request turned the check off")
	}
	// No step-up on these routes.
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute))
	f.C.checkUpdates()
	f.C.setUpdates(false)
}
