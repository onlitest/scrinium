package apitest

// US-42: initiatives from a platform template, on creation, reading and
// update (docs/specs/modelli-iniziativa.md §3, §4, §4.1, §8).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const (
	googleID     = "google-workspace"
	googleSuffix = "@ia.scuola.example"
)

// Templated is what an initiative of the API says about its template.
type Templated struct {
	ID         string          `json:"id"`
	TemplateID *string         `json:"template_id"`
	Params     json.RawMessage `json:"template_params"`
}

// googleParams returns valid parameters without the optional one.
func googleParams() map[string]any {
	return map[string]any{
		"services":      []any{"gemini"},
		"org_unit":      "/IA/Studenti",
		"account_label": "Laboratorio di scrittura",
	}
}

// savedParams is googleParams as the server returns it.
func savedParams() map[string]any {
	p := googleParams()
	p["recovery_email"] = ""
	return p
}

func paramsWith(key string, v any) map[string]any {
	p := googleParams()
	p[key] = v
	return p
}

func paramsWithout(key string) map[string]any {
	p := googleParams()
	delete(p, key)
	return p
}

// fromGoogle turns the default body into a valid one with the template.
func fromGoogle(params map[string]any) func(map[string]any) {
	return func(b map[string]any) {
		b["template_id"], b["template_params"] = googleID, params
		b["id_format"], b["id_suffix"] = "syllables", googleSuffix
	}
}

// createWith posts a creation with the default body changed by mods.
func (f *Fixture) createWith(mods ...func(map[string]any)) *Response {
	f.t.Helper()
	body, _ := f.newInitiativeBody()
	for _, m := range mods {
		m(body)
	}
	return f.C.Post(initiativesPath, body)
}

// wantOnlyField checks a 400 invalid_request about field and nothing else.
func wantOnlyField(t *testing.T, r *Response, field string) {
	t.Helper()
	e := wantError(t, r, http.StatusBadRequest, "invalid_request")
	if _, ok := e.Error.Fields[field]; !ok || len(e.Error.Fields) != 1 {
		t.Fatalf("fields = %v, want only %q", e.Error.Fields, field)
	}
}

// wantTemplate checks both template fields; the parameters must be exactly
// those given.
func wantTemplate(t *testing.T, got Templated, id string, params map[string]any) {
	t.Helper()
	if got.TemplateID == nil || *got.TemplateID != id {
		t.Errorf("template_id = %v, want %q", got.TemplateID, id)
	}
	var have, want any
	if err := json.Unmarshal(got.Params, &have); err != nil {
		t.Fatalf("template_params = %q: %v", got.Params, err)
	}
	if err := json.Unmarshal(mustJSON(t, params), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(have, want) {
		t.Errorf("template_params = %s, want %s", got.Params, mustJSON(t, params))
	}
}

func decodeTemplated(t *testing.T, r *Response, status int) Templated {
	t.Helper()
	wantStatus(t, r, status)
	var out Templated
	r.JSON(t, &out)
	return out
}

// wantTemplateRead checks what c reads in the detail and in the list.
func (f *Fixture) wantTemplateRead(c *Client, iniID, templateID string, params map[string]any) {
	f.t.Helper()
	wantTemplate(f.t, decodeTemplated(f.t, c.Get(iniPath(iniID)), http.StatusOK), templateID, params)
	r := c.Get(initiativesPath + "?school_year_id=" + f.Year.ID)
	wantStatus(f.t, r, http.StatusOK)
	for _, i := range decodeItems[Templated](f.t, r) {
		if i.ID == iniID {
			wantTemplate(f.t, i, templateID, params)
			return
		}
	}
	f.t.Errorf("initiative %s not listed", iniID)
}

func TestUS42_CreateWithGoogleWorkspace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := f.createWith(fromGoogle(googleParams()))
	created := decodeTemplated(t, r, http.StatusCreated)
	wantTemplate(t, created, googleID, savedParams())
	f.wantTemplateRead(f.C, created.ID, googleID, savedParams())
	if got := f.getInitiative(created.ID); got.IDFormat != "syllables" || got.IDPrefix != "" || got.IDSuffix != googleSuffix ||
		!got.RequiresInitialPassword || got.Status != "active" {
		t.Errorf("initiative = %+v", got)
	}
}

func TestUS42_ParamsAreNormalised(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := f.createWith(fromGoogle(map[string]any{
		"services":       []any{"gemini-notebook", "gemini"},
		"org_unit":       "  /IA/Studenti del biennio \t",
		"account_label":  " \tLaboratorio di scrittura  ",
		"recovery_email": "Recupero.IA@Scuola.Example",
	}), withField("id_format", "hex"), withField("id_prefix", "st-"))
	want := map[string]any{
		"services":       []any{"gemini", "gemini-notebook"},
		"org_unit":       "/IA/Studenti del biennio",
		"account_label":  "Laboratorio di scrittura",
		"recovery_email": "recupero.ia@scuola.example",
	}
	created := decodeTemplated(t, r, http.StatusCreated)
	wantTemplate(t, created, googleID, want)
	f.wantTemplateRead(f.C, created.ID, googleID, want)
}

func TestUS42_TeacherReadsTheTemplate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	params := paramsWith("recovery_email", "recupero@scuola.example")
	ini, k := f.createInitiative(fromGoogle(params))
	plain, kp := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)
	f.grantAll(plain, kp, tc)
	f.wantTemplateRead(tc.C, ini.ID, googleID, params)
	f.wantTemplateRead(tc.C, plain.ID, "", map[string]any{})
}

// sampleAiID returns a well-formed pseudonym.
func sampleAiID(t *testing.T, format, prefix, suffix string) string {
	return formatAiID(randBytes(t, 16), format, prefix) + suffix
}

// emailOf returns an address of n characters, with labels of a legal length.
func emailOf(n int) string {
	const start, end = "recupero@", ".example"
	var b strings.Builder
	for left := n - len(start) - len(end); left > 0; left-- {
		// A dot after 50 letters, never next to another one or at the end.
		if b.Len()%51 == 50 && left > 1 {
			b.WriteByte('.')
		} else {
			b.WriteByte('a')
		}
	}
	return start + b.String() + end
}

type paramCase struct {
	name   string
	field  string // under template_params
	params map[string]any
}

// invalidParams lists parameters refused both on creation and on update, for
// an initiative with syllables, no prefix and googleSuffix.
func invalidParams(t *testing.T) []paramCase {
	var out []paramCase
	add := func(field, name string, v any) {
		out = append(out, paramCase{field + " " + name, field, paramsWith(field, v)})
	}
	for _, field := range []string{"services", "org_unit", "account_label"} {
		out = append(out, paramCase{field + " missing", field, paramsWithout(field)})
	}

	add("services", "empty", []any{})
	add("services", "unknown", []any{"gemini", "drive"})
	add("services", "wrong case", []any{"Gemini"})
	add("services", "empty string", []any{""})
	add("services", "repeated", []any{"gemini", "gemini"})
	add("services", "three with a repetition", []any{"gemini", "gemini-notebook", "gemini"})
	add("services", "not a list", "gemini")

	add("org_unit", "empty", "")
	add("org_unit", "blank", "   ")
	add("org_unit", "without slash", "IA/Studenti")
	add("org_unit", "201 characters", "/"+repeatStr("a", 200))
	add("org_unit", "comma", "/IA,Studenti")
	add("org_unit", "quote", `/IA/"Studenti"`)
	add("org_unit", "tab", "/IA/Stu\tdenti")
	add("org_unit", "newline", "/IA/Stu\r\ndenti")
	add("org_unit", "NUL", "/IA/Stu\x00denti")
	add("org_unit", "DEL", "/IA/Stu\x7fdenti")
	add("org_unit", "not a string", 5)

	add("account_label", "empty", "")
	add("account_label", "blank", " \t ")
	add("account_label", "61 characters", repeatStr("a", 61))
	add("account_label", "61 accented characters", repeatStr("è", 61))
	for _, bad := range []string{"<", ">", `"`, ",", "\t", "\n", "\x00", "\x7f"} {
		add("account_label", fmt.Sprintf("with %q", bad), "Laboratorio"+bad+"IA")
	}
	for _, lead := range []string{"=", "+", "-", "@"} {
		add("account_label", "leading "+lead, lead+"Laboratorio")
		add("account_label", "leading blank and "+lead, " "+lead+"Laboratorio")
	}

	for name, v := range map[string]any{
		"no at":               "recupero.scuola.example",
		"two ats":             "recupero@ia@scuola.example",
		"no local part":       "@scuola.example",
		"no domain":           "recupero@",
		"no dot in domain":    "recu.pero@scuola",
		"255 characters":      emailOf(255),
		"comma":               "recu,pero@scuola.example",
		"two addresses":       "uno@scuola.example,due@scuola.example",
		"quote":               `"recupero"@scuola.example`,
		"space":               "recu pero@scuola.example",
		"space in the domain": "recupero@scuola .example",
		"newline":             "recupero@scuola.example\nx",
		"accent":              "ricuperò@scuola.example",
		"accent in domain":    "recupero@scuòla.example",
		"display name":        "Recupero <recupero@scuola.example>",
		"leading =":           "=recupero@scuola.example",
		"leading +":           "+recupero@scuola.example",
		"leading -":           "-recupero@scuola.example",
		"not a string":        true,
		"pseudonym":           sampleAiID(t, "syllables", "", googleSuffix),
		"uppercase pseudonym": strings.ToUpper(sampleAiID(t, "syllables", "", googleSuffix)),
	} {
		add("recovery_email", name, v)
	}

	// Names are exact: another case is another name.
	add("domain", "unknown", "scuola.example")
	add("Org_Unit", "unknown", "/IA")
	return out
}

func TestUS42_CreateRejectsInvalidParams(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, c := range invalidParams(t) {
		t.Run(c.name, func(t *testing.T) {
			wantOnlyField(t, f.createWith(fromGoogle(c.params)), "template_params."+c.field)
		})
	}
	// The pseudonym is recognised with the format and prefix of the initiative.
	t.Run("hex pseudonym with prefix", func(t *testing.T) {
		email := sampleAiID(t, "hex", "st-", googleSuffix)
		wantOnlyField(t, f.createWith(fromGoogle(paramsWith("recovery_email", email)),
			withField("id_format", "hex"), withField("id_prefix", "st-")), "template_params.recovery_email")
	})
	if n := len(f.listInitiatives(f.Year.ID)); n != 0 {
		t.Errorf("initiatives = %d after refused creations, want 0", n)
	}
}

func TestUS42_CreateRejectsIncompatibleFields(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	google := fromGoogle(googleParams())
	for _, c := range []struct {
		name, field string
		mods        []func(map[string]any)
	}{
		{"unknown template", "template_id", []func(map[string]any){withField("template_id", "altra-piattaforma")}},
		{"template in another case", "template_id", []func(map[string]any){withField("template_id", "Google-Workspace")}},
		{"parameters without template", "template_params", []func(map[string]any){withField("template_params", googleParams())}},
		{"parameters with empty template", "template_params", []func(map[string]any){google, withField("template_id", "")}},
		{"no initial password", "requires_initial_password", []func(map[string]any){google, withoutPassword()}},
		{"base32", "id_format", []func(map[string]any){google, withField("id_format", "base32")}},
		{"uppercase prefix", "id_prefix", []func(map[string]any){google, withField("id_prefix", "Lab-")}},
		{"dot in prefix", "id_prefix", []func(map[string]any){google, withField("id_prefix", "lab.")}},
		{"prefix of 17 characters", "id_prefix", []func(map[string]any){google, withField("id_prefix", repeatStr("a", 17))}},
		{"no suffix", "id_suffix", []func(map[string]any){google, func(b map[string]any) { delete(b, "id_suffix") }}},
		{"empty suffix", "id_suffix", []func(map[string]any){google, withField("id_suffix", "")}},
		{"suffix without at", "id_suffix", []func(map[string]any){google, withField("id_suffix", "ia.scuola.example")}},
		{"text before the at", "id_suffix", []func(map[string]any){google, withField("id_suffix", "-ia@scuola.example")}},
		{"uppercase suffix", "id_suffix", []func(map[string]any){google, withField("id_suffix", "@IA.scuola.example")}},
		{"suffix without dot", "id_suffix", []func(map[string]any){google, withField("id_suffix", "@scuola")}},
		{"domain of 64 characters", "id_suffix", []func(map[string]any){google, withField("id_suffix", "@"+repeatStr("a", 56)+".example")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantOnlyField(t, f.createWith(c.mods...), c.field)
		})
	}
	// Without any parameter, the required ones are reported.
	t.Run("template without parameters", func(t *testing.T) {
		wantFieldPrefix(t, f.createWith(google, func(b map[string]any) { delete(b, "template_params") }), "template_params")
		wantFieldPrefix(t, f.createWith(fromGoogle(map[string]any{})), "template_params.")
	})
	if n := len(f.listInitiatives(f.Year.ID)); n != 0 {
		t.Errorf("initiatives = %d after refused creations, want 0", n)
	}
}

func TestUS42_BoundaryValuesAreAccepted(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if n := len(emailOf(254)); n != 254 {
		t.Fatalf("emailOf(254) has %d characters: the test is wrong", n)
	}
	for _, c := range []struct {
		name, field string
		value       any
		mods        []func(map[string]any)
	}{
		{"label of 60 accented characters", "account_label", repeatStr("è", 60), nil},
		{"label of 1 character", "account_label", "L", nil},
		{"label with inner signs", "account_label", "Laboratorio = 1 + 1 - @ 'IA' (prova)", nil},
		{"unit of 200 characters", "org_unit", "/" + repeatStr("a", 199), nil},
		{"unit of 200 accented characters", "org_unit", "/" + repeatStr("è", 199), nil},
		{"root unit", "org_unit", "/", nil},
		{"only the notebook", "services", []any{"gemini-notebook"}, nil},
		{"empty email", "recovery_email", "", nil},
		{"email of 254 characters", "recovery_email", emailOf(254), nil},
		{"mailbox in the domain of the accounts", "recovery_email", "recupero" + googleSuffix, nil},
		{"pseudonym of another domain", "recovery_email", sampleAiID(t, "syllables", "", "@altra.example"), nil},
		{"pseudonym of another format", "recovery_email", sampleAiID(t, "hex", "", googleSuffix), nil},
		{"pseudonym without the prefix", "recovery_email", sampleAiID(t, "syllables", "", googleSuffix),
			[]func(map[string]any){withField("id_prefix", "st-")}},
		{"prefix of 16 characters", "org_unit", "/IA", []func(map[string]any){withField("id_prefix", "abc_def-01234567")}},
		{"domain of 63 characters", "org_unit", "/IA", []func(map[string]any){withField("id_suffix", "@"+repeatStr("a", 55)+".example")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			mods := append([]func(map[string]any){fromGoogle(paramsWith(c.field, c.value))}, c.mods...)
			want := savedParams()
			want[c.field] = c.value
			wantTemplate(t, decodeTemplated(t, f.createWith(mods...), http.StatusCreated), googleID, want)
		})
	}
}

func TestUS42_WithoutTemplateNothingChanges(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	none := map[string]any{}
	for name, mods := range map[string][]func(map[string]any){
		"absent":           nil,
		"empty template":   {withField("template_id", "")},
		"empty parameters": {withField("template_params", none)},
		"both empty":       {withField("template_id", ""), withField("template_params", none)},
		"values refused by the template": {withField("id_format", "base32"), withField("id_prefix", "Lab-3.A"),
			withField("id_suffix", "@SCUOLA"), withoutPassword()},
	} {
		t.Run(name, func(t *testing.T) {
			created := decodeTemplated(t, f.createWith(mods...), http.StatusCreated)
			wantTemplate(t, created, "", none)
			f.wantTemplateRead(f.C, created.ID, "", none)
		})
	}
}

func TestUS42_UpdateParams(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	first := paramsWith("recovery_email", "recupero@scuola.example")
	ini, _ := f.createInitiative(fromGoogle(first))
	put := func(mods ...func(map[string]any)) *Response {
		body := updateBody(ini)
		for _, m := range mods {
			m(body)
		}
		return f.C.Put(iniPath(ini.ID), body)
	}

	// Absent: unchanged.
	wantTemplate(t, decodeTemplated(t, put(withField("name", "Nome nuovo")), http.StatusOK), googleID, first)
	f.wantTemplateRead(f.C, ini.ID, googleID, first)

	// New values replace all the old ones, with the same normalisation; a
	// missing recovery_email is saved empty.
	second := map[string]any{"services": []any{"gemini-notebook", "gemini"}, "org_unit": " /IA/Nuova ", "account_label": " Altro "}
	want := map[string]any{"services": []any{"gemini", "gemini-notebook"}, "org_unit": "/IA/Nuova", "account_label": "Altro", "recovery_email": ""}
	wantTemplate(t, decodeTemplated(t, put(withField("template_params", second)), http.StatusOK), googleID, want)
	f.wantTemplateRead(f.C, ini.ID, googleID, want)

	// template_id is ignored, whatever it says.
	for _, id := range []string{"", "altra-piattaforma"} {
		wantTemplate(t, decodeTemplated(t, put(withField("template_id", id)), http.StatusOK), googleID, want)
	}
	wantTemplate(t, decodeTemplated(t, put(withField("template_id", ""), withField("template_params", first)), http.StatusOK), googleID, first)

	// A suspended initiative can be changed too.
	f.suspend(ini.ID)
	wantTemplate(t, decodeTemplated(t, put(withField("template_params", second)), http.StatusOK), googleID, want)
	f.wantTemplateRead(f.C, ini.ID, googleID, want)
}

func TestUS42_UpdateRejectsInvalidParams(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative(fromGoogle(googleParams()))
	body := updateBody(ini)
	body["name"] = "Nome che non si deve salvare"
	for _, c := range invalidParams(t) {
		t.Run(c.name, func(t *testing.T) {
			body["template_params"] = c.params
			wantOnlyField(t, f.C.Put(iniPath(ini.ID), body), "template_params."+c.field)
		})
	}
	t.Run("empty", func(t *testing.T) {
		body["template_params"] = map[string]any{}
		wantFieldPrefix(t, f.C.Put(iniPath(ini.ID), body), "template_params.")
	})
	f.wantTemplateRead(f.C, ini.ID, googleID, savedParams())
	if got := f.getInitiative(ini.ID); got.Name != ini.Name {
		t.Errorf("name = %q after refused updates", got.Name)
	}
}

func TestUS42_UpdateWithoutTemplate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative()
	none := map[string]any{}
	body := updateBody(ini)
	body["template_params"] = googleParams()
	wantOnlyField(t, f.C.Put(iniPath(ini.ID), body), "template_params")
	// template_id cannot add a template.
	body["template_id"] = googleID
	wantOnlyField(t, f.C.Put(iniPath(ini.ID), body), "template_params")
	body["template_params"] = none
	wantTemplate(t, decodeTemplated(t, f.C.Put(iniPath(ini.ID), body), http.StatusOK), "", none)
	delete(body, "template_params")
	wantTemplate(t, decodeTemplated(t, f.C.Put(iniPath(ini.ID), body), http.StatusOK), "", none)
	f.wantTemplateRead(f.C, ini.ID, "", none)
}
