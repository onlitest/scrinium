package apitest

// US-16 and US-22: the instructions for the student printed on the slip
// (fetta-2 §3 and §4.3), and their copy at the renewal (fetta-5 §3).

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const (
	instructionsField = "student_instructions"
	twoInstructions   = "Accedi dal sito indicato dal docente\nCambia la password al primo accesso"
)

// wantInstructions checks that a JSON initiative has the key, as a string,
// with this value.
func wantInstructions(t *testing.T, where string, body []byte, want string) {
	t.Helper()
	raw, ok := jsonKeys(t, body)[instructionsField]
	if !ok {
		t.Errorf("%s: no %s key: %s", where, instructionsField, body)
		return
	}
	var got *string
	if err := json.Unmarshal(raw, &got); err != nil || got == nil {
		t.Errorf("%s: %s = %s, want a string", where, instructionsField, raw)
		return
	}
	if *got != want {
		t.Errorf("%s: %s = %q, want %q", where, instructionsField, *got, want)
	}
}

// wantInstructionsRead checks what c reads from get and list.
func wantInstructionsRead(t *testing.T, c *Client, yearID, id, want string) {
	t.Helper()
	r := c.Get(iniPath(id))
	wantStatus(t, r, http.StatusOK)
	wantInstructions(t, "get", r.Body, want)
	r = c.Get(initiativesPath + "?school_year_id=" + yearID)
	wantStatus(t, r, http.StatusOK)
	for _, item := range decodeItems[json.RawMessage](t, r) {
		var ini Initiative
		if err := json.Unmarshal(item, &ini); err != nil {
			t.Fatal(err)
		}
		if ini.ID == id {
			wantInstructions(t, "list", item, want)
			return
		}
	}
	t.Errorf("list without the initiative %s", id)
}

// createWithInstructions posts an initiative with the given value and checks
// the answer.
func (f *Fixture) createWithInstructions(value, want string) (Initiative, *InitKeys) {
	f.t.Helper()
	body, k := f.newInitiativeBody()
	body[instructionsField] = value
	r := f.C.Post(initiativesPath, body)
	wantStatus(f.t, r, http.StatusCreated)
	wantInstructions(f.t, "create", r.Body, want)
	return decodeInitiative(f.t, r), k
}

// putInstructions updates ini with the given value and checks the answer.
func (f *Fixture) putInstructions(ini Initiative, value, want string) {
	f.t.Helper()
	body := updateBody(ini)
	body[instructionsField] = value
	r := f.C.Put(iniPath(ini.ID), body)
	wantStatus(f.t, r, http.StatusOK)
	wantInstructions(f.t, "put", r.Body, want)
}

func TestInstructions_AbsentOnCreateIsEmpty(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	body, _ := f.newInitiativeBody()
	delete(body, instructionsField)
	r := f.C.Post(initiativesPath, body)
	wantStatus(t, r, http.StatusCreated)
	wantInstructions(t, "create", r.Body, "")
	wantInstructionsRead(t, f.C, f.Year.ID, decodeInitiative(t, r).ID, "")
}

func TestInstructions_StoredAndReturned(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createWithInstructions(twoInstructions, twoInstructions)
	other, _ := f.createInitiative(withField("name", "Altra iniziativa"))
	wantInstructionsRead(t, f.C, f.Year.ID, ini.ID, twoInstructions)

	const changed = "Chiedi aiuto al docente"
	f.putInstructions(ini, changed, changed)
	wantInstructionsRead(t, f.C, f.Year.ID, ini.ID, changed)
	wantInstructionsRead(t, f.C, f.Year.ID, other.ID, "")

	// A suspended initiative can be edited too.
	f.suspend(ini.ID)
	f.putInstructions(ini, twoInstructions, twoInstructions)
	wantInstructionsRead(t, f.C, f.Year.ID, ini.ID, twoInstructions)
}

func TestInstructions_PutWithoutTheFieldEmptiesIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createWithInstructions(twoInstructions, twoInstructions)
	body := updateBody(ini)
	delete(body, instructionsField)
	r := f.C.Put(iniPath(ini.ID), body)
	wantStatus(t, r, http.StatusOK)
	wantInstructions(t, "put", r.Body, "")
	wantInstructionsRead(t, f.C, f.Year.ID, ini.ID, "")
}

// Accepted values, with what is stored: the limits count after the
// normalization, in characters and not in bytes.
func TestInstructions_NormalizedAndAccepted(t *testing.T) {
	t.Parallel()
	ascii, accents, emoji := repeatStr("a", 60), repeatStr("è", 60), repeatStr("😀", 60)
	cases := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"only whitespace", " \t \r\n\r\n   \n", ""},
		{"CRLF", "Uno\r\nDue\r\nTre", "Uno\nDue\nTre"},
		{"trimmed lines", "  Uno \n\tDue  tre\t", "Uno\nDue  tre"},
		{"blank lines", "\n\nUno\n\n   \nDue\n\n", "Uno\nDue"},
		{"all together", "\r\n  Uno  \r\n \r\n\tDue\r\n", "Uno\nDue"},
		{"four lines", "1\n2\n3\n4", "1\n2\n3\n4"},
		{"four lines among blank ones", "\n1\n\n2\r\n \r\n3\n\n\n4\n", "1\n2\n3\n4"},
		{"60 characters", ascii, ascii},
		{"60 characters after the trim", "     " + ascii + "     \r\n", ascii},
		{"60 accented letters", accents, accents},
		{"60 emoji", emoji, emoji},
		{"four full lines", strings.Join([]string{ascii, accents, emoji, ascii}, "\r\n"), strings.Join([]string{ascii, accents, emoji, ascii}, "\n")},
	}
	f := newFixture(t)
	edited, _ := f.createInitiative()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := *f
			g.t = t
			ini, _ := g.createWithInstructions(tc.in, tc.want)
			wantInstructionsRead(t, f.C, f.Year.ID, ini.ID, tc.want)
			// Something else first, so that the PUT has to write.
			g.putInstructions(edited, "Testo precedente", "Testo precedente")
			g.putInstructions(edited, tc.in, tc.want)
			wantInstructionsRead(t, f.C, f.Year.ID, edited.ID, tc.want)
		})
	}
}

func TestInstructions_OverTheLimits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createWithInstructions(twoInstructions, twoInstructions)
	for _, tc := range []struct{ name, in string }{
		{"five lines", "1\n2\n3\n4\n5"},
		{"five lines with CRLF and blanks", "1\r\n\r\n2\r\n3\r\n4\r\n \r\n5"},
		{"61 characters", repeatStr("a", 61)},
		{"61 accented letters", repeatStr("è", 61)},
		{"61 emoji", repeatStr("😀", 61)},
		{"61 characters with inner spaces", "a" + repeatStr(" ", 59) + "a"},
		{"long last line", "1\n2\n3\n" + repeatStr("a", 61)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := f.newInitiativeBody()
			body[instructionsField] = tc.in
			wantFieldError(t, f.C.Post(initiativesPath, body), instructionsField)

			body = updateBody(ini)
			body["name"], body[instructionsField] = "Nome rifiutato", tc.in
			wantFieldError(t, f.C.Put(iniPath(ini.ID), body), instructionsField)
		})
	}

	// Valid instructions are not saved when another field is rejected.
	body := updateBody(ini)
	body["name"], body[instructionsField] = "", "Testo nuovo"
	wantFieldError(t, f.C.Put(iniPath(ini.ID), body), "name")

	wantInstructionsRead(t, f.C, f.Year.ID, ini.ID, twoInstructions)
	if got := f.getInitiative(ini.ID); got.Name != ini.Name {
		t.Errorf("name after rejected PUTs = %q, want %q", got.Name, ini.Name)
	}
	if n := len(f.listInitiatives(f.Year.ID)); n != 1 {
		t.Errorf("initiatives after rejected POSTs = %d, want 1", n)
	}
	if n := countAudit(f.E.auditRows(), "initiative", "updated"); n != 0 {
		t.Errorf("initiative/updated rows = %d after rejected PUTs, want 0", n)
	}
}

// The teacher prints the slips, so needs the text.
func TestInstructions_ReadByAGrantedTeacher(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createWithInstructions(twoInstructions, twoInstructions)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)
	wantInstructionsRead(t, tc.C, f.Year.ID, ini.ID, twoInstructions)
}

func TestInstructions_CopiedByTheRenewal(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	students := f.addStudents("Rossini")
	const replacedText = "Usa solo il nome utente del tagliando"
	extend := f.inYear(f.First, "Tutor di matematica", "2027-10-31", students, withField(instructionsField, twoInstructions))
	replace := f.inYear(f.First, "Laboratorio di lingue", "2027-10-31", students, withField(instructionsField, replacedText))
	empty := f.inYear(f.First, "Giornalino", "2027-10-31", students)
	second := f.openSecond()
	out := f.closeYear(f.First, second,
		decide(extend, "extend", reasonExtend), decide(replace, "replace", reasonReplace), decide(empty, "extend", reasonExtend))
	want := map[string]string{extend.ID: twoInstructions, replace.ID: replacedText, empty.ID: ""}
	if len(out.Renewed) != len(want) {
		t.Fatalf("renewed = %+v, want %d", out.Renewed, len(want))
	}
	for _, r := range out.Renewed {
		text, ok := want[r.FromID]
		if !ok {
			t.Errorf("unexpected renewal %+v", r)
			continue
		}
		wantInstructionsRead(t, f.C, second.Year.ID, r.ID, text)
	}
}
