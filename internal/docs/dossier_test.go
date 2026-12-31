package docs_test

// The dossier of an initiative (docs/specs/fetta-8.md §2.3 and §2.4) with more
// text than test/api can easily produce, and the helpers for its PDF, shared
// with the technical sheet.

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ledongthuc/pdf"

	"github.com/onlitest/scrinium/internal/docs"
)

// tight removes spaces, because cells wrap, and unifies the apostrophes.
func tight(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), ""), "’", "'")
}

// glyph is a piece of text as drawn, with its size in points.
type glyph struct {
	text string
	size float64
}

// rendered is a PDF as text: Pages and All are tight.
type rendered struct {
	t      *testing.T
	Pages  []string
	All    string
	glyphs []glyph
}

func open(t *testing.T, data []byte, err error) *rendered {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	rd, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a readable PDF: %v", err)
	}
	out := &rendered{t: t}
	for i := 1; i <= rd.NumPage(); i++ {
		s, err := rd.Page(i).GetPlainText(nil)
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		out.Pages = append(out.Pages, tight(s))
		for _, g := range rd.Page(i).Content().Text {
			if s := tight(g.S); s != "" {
				out.glyphs = append(out.glyphs, glyph{s, g.FontSize})
			}
		}
	}
	out.All = strings.Join(out.Pages, "")
	return out
}

// wantOnce checks that each text is there exactly once.
func (r *rendered) wantOnce(texts ...string) {
	r.t.Helper()
	for _, s := range texts {
		if n := strings.Count(r.All, tight(s)); n != 1 {
			r.t.Errorf("%q appears %d times, want 1", s, n)
		}
	}
}

// wantInOrder checks that the texts follow one another.
func (r *rendered) wantInOrder(texts ...string) {
	r.t.Helper()
	rest := r.All
	for _, s := range texts {
		_, after, ok := strings.Cut(rest, tight(s))
		if !ok {
			r.t.Fatalf("%q is missing or out of order; text: %s", s, rest)
		}
		rest = after
	}
}

// wantNone checks that no text is there, whatever the case.
func (r *rendered) wantNone(texts ...string) {
	r.t.Helper()
	all := strings.ToLower(r.All)
	for _, s := range texts {
		if strings.Contains(all, strings.ToLower(tight(s))) {
			r.t.Errorf("the PDF contains %q", s)
		}
	}
}

// sizes returns the font sizes of the first appearance of a text.
func (r *rendered) sizes(text string) map[string]bool {
	r.t.Helper()
	var all strings.Builder
	starts := make([]int, len(r.glyphs))
	for i, g := range r.glyphs {
		starts[i] = all.Len()
		all.WriteString(g.text)
	}
	from := strings.Index(all.String(), tight(text))
	if from < 0 {
		r.t.Fatalf("%q is not in the content streams", text)
	}
	out := map[string]bool{}
	for i, g := range r.glyphs {
		if starts[i]+len(g.text) > from && starts[i] < from+len(tight(text)) {
			out[fmt.Sprintf("%.2f", math.Abs(g.size))] = true
		}
	}
	return out
}

// wantOneSize checks that all these texts of tables have the same size.
func (r *rendered) wantOneSize(texts ...string) {
	r.t.Helper()
	found := map[string]string{}
	for _, text := range texts {
		for size := range r.sizes(text) {
			found[size] = text
		}
	}
	if len(found) != 1 {
		r.t.Errorf("font sizes in the tables = %v, want one", found)
	}
}

// words is a long text of n different words.
func words(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%03dx", prefix, i)
	}
	return out
}

var (
	issuedAt = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	school   = docs.School{Code: "RMIC81500X", Name: "Istituto Comprensivo Sintetico di Prova"}
	lastRow  = docs.AuditRow{Seq: 7, Hash: bytes.Repeat([]byte{0xab}, 32)}
)

const (
	supplierHeading = "Modulo per il fornitore. Checklist tecnica per il partner tecnologico IA (All. §15.5)"
	referencesRow   = "Riferimenti All. = Allegato tecnico al DM 215/2026; § indica il paragrafo."
)

// supplierRequirements are the requirements of All. §15.5, as in the spec.
var supplierRequirements = []string{
	"Provisioning delle utenze con il solo ID pseudonimo e gli attributi tecnici/didattici minimi privi di elementi che consentano l'identificazione diretta o indiretta del soggetto interessato (elenco dei campi ricevuti)",
	"Assenza di raccolta o richiesta di elementi identificativi in fase di attivazione, autenticazione, erogazione e assistenza",
	"Assenza di API, integrazioni o funzioni di ricongiungimento verso il Dominio A (test negativo documentato)",
	"Esclusione dell'addestramento, affinamento o miglioramento del Sistema di IA con informazioni conferite, prompt e output",
	"Nessun utilizzo di informazioni conferite, prompt e output al di fuori del perimetro del servizio affidato",
	"Adozione di adeguate misure di sicurezza e procedure di gestione degli incidenti",
	"Log con contenuti minimizzati, protetti da alterazioni e accessi non autorizzati; accessi tracciati e report disponibili per le verifiche",
	"Politica di conservazione documentata per prompt, output, file e log; restituzione ove richiesta e cancellazione irreversibile a fine anno scolastico, con report",
	"Elenco aggiornato di componenti di terze parti e subfornitori, con obblighi equivalenti e comunicazione preventiva delle variazioni",
	"Infrastrutture di erogazione e conservazione localizzate nell'UE/SEE; qualificazioni per i servizi cloud della PA ove applicabili",
	"Procedure di gestione degli incidenti con segnalazione tempestiva all'Istituzione Scolastica, inclusi gli eventi che interessino la separazione dei domini",
	"Informazione agli utenti dell'interazione con il Sistema di IA",
	"Valutazione del Sistema di IA ai sensi dell'AI Act e relativa dichiarazione [anche ai sensi dell'art. 6 (4) AI Act ove ne ricorrano i presupposti]",
	"Documentazione tecnica e funzionale disponibile e aggiornata; dichiarazione di conformità sottoscritta",
}

func sampleDossier() docs.Dossier {
	return docs.Dossier{
		School: school, Initiative: "Tutor di matematica", Purpose: "Autonomia nello studio",
		AISystem: "Assistente Sintetico", AIPartner: "Fornitore Fittizio Srl",
		StartsOn: "2026-12-20", EndsOn: "2027-06-30", CreatedAt: issuedAt, CreatedBy: "Quintilla Vercellottiz",
		Documents: []docs.Check{{Text: "Documento di prova", Evidence: "Origine di prova"}},
		Principal: []docs.Check{{Text: "Controllo di prova", Answer: docs.Yes, Evidence: "Evidenza di prova"}},
		Supplier:  []docs.Check{{Text: "Requisito di prova"}},
		Teachers: []docs.AuthorizedTeacher{{Teacher: "Bianchini Adalgisa", StartsOn: "2026-12-21", EndsOn: "2027-05-28",
			AuthorizedBy: "Contini Carla", ReviewedOn: "2027-01-15"}},
		Audit: lastRow,
	}
}

func renderDossier(t *testing.T, d docs.Dossier) *rendered {
	t.Helper()
	data, err := docs.RenderDossier(d)
	return open(t, data, err)
}

// supplierPage returns the page where the supplier form starts.
func (r *rendered) supplierPage() int {
	r.t.Helper()
	for i, p := range r.Pages {
		if strings.Contains(p, tight(supplierHeading)) {
			return i
		}
	}
	r.t.Fatal("the PDF lacks the supplier form")
	return 0
}

// wantOwnPages checks that what is for the school and what is for the supplier
// share no page, and that only the header precedes the supplier form.
func (r *rendered) wantOwnPages(forSchool, forSupplier []string) {
	r.t.Helper()
	first := r.supplierPage()
	if first == 0 {
		r.t.Fatal("the supplier form is on the first page")
	}
	head, _, _ := strings.Cut(r.Pages[first], tight(supplierHeading))
	if !strings.HasPrefix(r.Pages[first-1], head) {
		r.t.Errorf("before the supplier form, on its page: %q", head)
	}
	before, after := strings.Join(r.Pages[:first], ""), strings.Join(r.Pages[first:], "")
	for _, s := range forSchool {
		if !strings.Contains(before, tight(s)) || strings.Contains(after, tight(s)) {
			r.t.Errorf("%q is not only before the supplier form", s)
		}
	}
	for _, s := range forSupplier {
		if strings.Contains(before, tight(s)) || !strings.Contains(after, tight(s)) {
			r.t.Errorf("%q is not only in the supplier form", s)
		}
	}
}

func TestRenderDossier_OneSizeInTheTables(t *testing.T) {
	r := renderDossier(t, sampleDossier())
	r.wantOneSize("Documento di prova", "Origine di prova", "Controllo di prova", "Evidenza di prova", "Requisito di prova",
		"Bianchini Adalgisa", "21/12/2026", "28/05/2027", "Contini Carla", "15/01/2027")
	r.wantOwnPages([]string{"Quintilla Vercellottiz", "Attestazione", "Bianchini Adalgisa"}, []string{"Requisito di prova"})
}

// The dossier explains «All.» and «§» after «Come si usa», and again in the
// supplier form, which travels alone.
func TestRenderDossier_References(t *testing.T) {
	d := sampleDossier()
	r := renderDossier(t, d)
	first := r.supplierPage()
	data, _, _ := strings.Cut(strings.Join(r.Pages[:first], ""), tight("1. Documenti da conservare"))
	if _, after, _ := strings.Cut(data, tight("Come si usa")); !strings.HasSuffix(after, tight(referencesRow)) {
		t.Errorf("data = %q, want %q after «Come si usa», at the end", data, referencesRow)
	}
	if want := tight("Partner tecnologico IA" + d.AIPartner + referencesRow); !strings.Contains(r.Pages[first], want) {
		t.Errorf("supplier form = %q, want %q", r.Pages[first], want)
	}
}

// The supplier form is one sheet to detach and send: with the real
// requirements it holds the signature too.
func TestRenderDossier_SupplierFormOnOnePage(t *testing.T) {
	d := sampleDossier()
	d.Supplier = nil
	for _, s := range supplierRequirements {
		d.Supplier = append(d.Supplier, docs.Check{Text: s})
	}
	r := renderDossier(t, d)
	first := r.supplierPage()
	if n := len(r.Pages) - first; n != 1 {
		t.Errorf("the supplier form has %d pages, want 1", n)
	}
	page := r.Pages[first]
	for _, s := range supplierRequirements {
		if !strings.Contains(page, tight(s)) {
			t.Errorf("the page lacks the requirement %q", s)
		}
	}
	_, end, ok := strings.Cut(page, tight("Per il partner tecnologico IA"))
	if low := strings.ToLower(end); !ok || !strings.Contains(low, "data") || !strings.Contains(low, "firma") {
		t.Errorf("the page lacks the signature: %q", page)
	}
}

func TestRenderDossier_NoTeachers(t *testing.T) {
	d := sampleDossier()
	d.Teachers = nil
	r := renderDossier(t, d)
	r.wantOnce("Nessun docente autorizzato.")
	if strings.Contains(r.All, tight("Ultimo riesame")) {
		t.Error("there is a table without teachers")
	}
}

// Sixty teachers and texts longer than a page: nothing is lost or repeated.
func TestRenderDossier_ManyPages(t *testing.T) {
	d := sampleDossier()
	d.Teachers = nil
	var names []string
	for i := range 60 {
		name := fmt.Sprintf("Cognome%02dx Nome%02dx", i, i)
		names = append(names, name)
		d.Teachers = append(d.Teachers, docs.AuthorizedTeacher{Teacher: name, StartsOn: "2026-12-20", EndsOn: "2027-06-30", AuthorizedBy: "Contini Carla"})
	}
	purpose, evidence, requirement := words("scopo", 300), words("prova", 150), words("requisito", 150)
	d.Purpose = strings.Join(purpose, " ")
	d.Principal = append(d.Principal, docs.Check{Text: "Voce lunga", Evidence: strings.Join(evidence, " ")})
	d.Principal = append(d.Principal, docs.Check{Text: "Voce dopo la lunga", Answer: docs.No, Evidence: "Fine"})
	d.Supplier = append(d.Supplier, docs.Check{Text: strings.Join(requirement, " ")})
	r := renderDossier(t, d)
	if len(r.Pages) < 4 {
		t.Errorf("pages = %d, want several", len(r.Pages))
	}
	for _, list := range [][]string{names, purpose, evidence, requirement} {
		r.wantOnce(list...)
	}
	r.wantOnce("Voce dopo la lunga")
	r.wantOwnPages(append(names, evidence...), requirement)
	r.wantOneSize("Voce lunga", evidence[0], evidence[149], names[0], names[59], requirement[149])
}
