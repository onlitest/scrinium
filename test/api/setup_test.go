package apitest

import (
	"net/http"
	"strings"
	"testing"
)

type setupStatus struct {
	Configured      bool `json:"configured"`
	PrincipalActive bool `json:"principal_active"`
	SchoolYearOpen  bool `json:"school_year_open"`
}

func getSetupStatus(t *testing.T, c *Client) setupStatus {
	t.Helper()
	r := c.Get("/api/v1/setup/status")
	wantStatus(t, r, http.StatusOK)
	var s setupStatus
	r.JSON(t, &s)
	return s
}

func TestHealth_OKWithNoStore(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.newClient().Get("/api/v1/health")
	wantStatus(t, r, http.StatusOK)
	var out struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	r.JSON(t, &out)
	if out.Status != "ok" {
		t.Errorf("status = %q, want ok", out.Status)
	}
	if !strings.Contains(r.Header.Get("Cache-Control"), "no-store") {
		t.Errorf("Cache-Control = %q, want no-store", r.Header.Get("Cache-Control"))
	}
}

func TestUS02_SetupStatusTransitions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()

	if s := getSetupStatus(t, c); s != (setupStatus{}) {
		t.Fatalf("fresh status = %+v, want all false", s)
	}
	code := c.doSetup()
	if s := getSetupStatus(t, c); s != (setupStatus{Configured: true}) {
		t.Fatalf("after setup status = %+v, want only configured", s)
	}
	p := c.activate(code)
	if s := getSetupStatus(t, c); s != (setupStatus{Configured: true, PrincipalActive: true}) {
		t.Fatalf("after activation status = %+v", s)
	}
	c.login(p, "/")
	c.openYear("2026/2027", true)
	// Status needs no session.
	if s := getSetupStatus(t, e.newClient()); s != (setupStatus{true, true, true}) {
		t.Fatalf("after year open status = %+v, want all true", s)
	}
}

func TestUS02_SetupCreatesSchoolAndReturnsActivationCode(t *testing.T) {
	t.Parallel()
	e, c, p := bootstrap(t)
	_ = e
	s := c.session()
	if s.School.Code != schoolCode || s.School.Name != schoolName {
		t.Errorf("school = %+v, want %s / %s", s.School, schoolCode, schoolName)
	}
	if s.User.FirstName != principalFirst || s.User.LastName != principalLast {
		t.Errorf("user = %+v", s.User)
	}
	if s.User.Role != "principal" {
		t.Errorf("role = %q, want principal", s.User.Role)
	}
	if p.FirstName != principalFirst || p.LastName != principalLast {
		t.Errorf("activation/start user = %s %s", p.FirstName, p.LastName)
	}
}

func TestUS02_SetupOnlyOnce(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	c.doSetup()
	r := c.Post("/api/v1/setup", setupBody())
	wantError(t, r, http.StatusConflict, "already_configured")
}

func TestUS02_SetupSchoolCodeIsNormalized(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	body := setupBody()
	body["school"].(map[string]any)["code"] = "  rmic81500x "
	r := c.Post("/api/v1/setup", body)
	wantStatus(t, r, http.StatusCreated)
	var out struct {
		ActivationCode string `json:"activation_code"`
	}
	r.JSON(t, &out)
	p := c.activate(out.ActivationCode)
	c.login(p, "/")
	if got := c.session().School.Code; got != schoolCode {
		t.Fatalf("school code = %q, want %q", got, schoolCode)
	}
}

func TestUS02_SetupRejectsInvalidSchoolCode(t *testing.T) {
	t.Parallel()
	for _, code := range []string{"RM123", "RMIC81500XX", "1MIC81500X", "RMIC8150-X", ""} {
		e := newEnv(t)
		c := e.newClient()
		body := setupBody()
		body["school"].(map[string]any)["code"] = code
		r := c.Post("/api/v1/setup", body)
		wantFieldError(t, r, "school.code")
		if s := getSetupStatus(t, c); s.Configured {
			t.Fatalf("code %q: school created despite 400", code)
		}
	}
}

func TestUS02_SetupValidatesRequiredFields(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		edit  func(b map[string]any)
		field string
	}{
		{"missing school name", func(b map[string]any) { delete(b["school"].(map[string]any), "name") }, "school.name"},
		{"empty school name", func(b map[string]any) { b["school"].(map[string]any)["name"] = "" }, "school.name"},
		{"long school name", func(b map[string]any) { b["school"].(map[string]any)["name"] = strings.Repeat("x", 201) }, "school.name"},
		{"missing first name", func(b map[string]any) { delete(b["principal"].(map[string]any), "first_name") }, "principal.first_name"},
		{"empty last name", func(b map[string]any) { b["principal"].(map[string]any)["last_name"] = "" }, "principal.last_name"},
		{"long last name", func(b map[string]any) { b["principal"].(map[string]any)["last_name"] = strings.Repeat("x", 101) }, "principal.last_name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			c := e.newClient()
			b := setupBody()
			tc.edit(b)
			wantFieldError(t, c.Post("/api/v1/setup", b), tc.field)
		})
	}
}

func TestUS03_SetupRequiresNoticeAcknowledged(t *testing.T) {
	t.Parallel()
	for _, v := range []any{false, nil} {
		e := newEnv(t)
		c := e.newClient()
		b := setupBody()
		if v == nil {
			delete(b, "notice_acknowledged")
		} else {
			b["notice_acknowledged"] = v
		}
		wantFieldError(t, c.Post("/api/v1/setup", b), "notice_acknowledged")
		if s := getSetupStatus(t, c); s.Configured {
			t.Fatal("school created without notice acknowledgement")
		}
		if n := len(e.auditRows()); n != 0 {
			t.Fatalf("audit rows after rejected setup = %d, want 0", n)
		}
	}
}

func TestSetup_MalformedJSON(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	wantError(t, c.Post("/api/v1/setup", []byte(`{"notice_acknowledged": tru`)), http.StatusBadRequest, "invalid_request")
}

func TestUS03_SetupWritesAuditRows(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	c.doSetup()
	rows := e.auditRows()
	if len(rows) != 3 {
		t.Fatalf("audit rows = %d, want 3", len(rows))
	}
	notice := wantAudit(t, rows, "setup", "notice_acknowledged")
	school := wantAudit(t, rows, "school", "created")
	invited := wantAudit(t, rows, "user", "invited")
	for _, r := range []*AuditRow{notice, school, invited} {
		if r.ActorID != nil || r.ActorRole != nil {
			t.Errorf("%s/%s actor = %v/%v, want NULL (anonymous)", r.Entity, r.Action, r.ActorID, r.ActorRole)
		}
		if r.OccurredAt != "2026-12-20T10:00:00.000Z" {
			t.Errorf("%s/%s occurred_at = %q, want fake clock time in RFC 3339 UTC with ms", r.Entity, r.Action, r.OccurredAt)
		}
	}
	if school.SchoolID == nil || *school.SchoolID == "" {
		t.Errorf("school/created without school_id")
	}
}
