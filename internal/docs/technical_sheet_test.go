package docs_test

// The technical sheet of the school (docs/specs/fetta-8.md §2.3 and §2.5); the
// helpers are in dossier_test.go.

import (
	"strings"
	"testing"

	"github.com/onlitest/scrinium/internal/docs"
)

func sampleSheet() docs.TechnicalSheet {
	return docs.TechnicalSheet{
		School: school, CreatedAt: issuedAt, CreatedBy: "Quintilla Vercellottiz", Version: "1.2.3", Installation: "Server d'istituto",
		Technical:   []docs.Check{{Text: "Requisito di prova", Answer: docs.No, Evidence: "Rotte fuori dall'elenco approvato: 2 (GET /a, POST /b)."}},
		Declaration: []docs.Statement{{Label: "Oggetto di prova", Text: "Impegno di prova"}},
		Limits:      []docs.Statement{{Label: "Limite di prova", Text: "Significato di prova"}},
		Audit:       lastRow,
	}
}

func samplePartner() *docs.Partner {
	return &docs.Partner{Name: "Assistenza Fittizia Srl", TaxCode: "IT00000000000", Address: "Via Inventata 1, 00100 Roma",
		Representative: "Ildefonso Perlotti", Email: "pec@assistenza.example"}
}

func renderSheet(t *testing.T, s docs.TechnicalSheet) *rendered {
	t.Helper()
	data, err := docs.RenderTechnicalSheet(s)
	return open(t, data, err)
}

func TestRenderTechnicalSheet_OneSizeInTheTables(t *testing.T) {
	r := renderSheet(t, sampleSheet())
	cells := []string{"Requisito di prova", "Rotte fuori dall'elenco approvato: 2 (GET /a, POST /b).", "Oggetto di prova",
		"Impegno di prova", "Limite di prova", "Significato di prova"}
	r.wantOnce(cells...)
	r.wantOneSize(cells...)
}

// Section 2 without a partner: the school attests and the principal signs. The
// whole texts of both variants are checked in test/api.
func TestRenderTechnicalSheet_SchoolAttestation(t *testing.T) {
	r := renderSheet(t, sampleSheet())
	r.wantInOrder("2. Auto-attestazione dell'Istituzione scolastica", "L'Istituzione Scolastica gestisce Scrinium direttamente.",
		"Oggetto Che cosa attesta la scuola", "Oggetto di prova Impegno di prova", "L'Istituzione scolastica attesta che",
		"Attestazione", "Il Dirigente Scolastico", "3. Limiti dichiarati")
	r.wantNone("2. Dichiarazione del partner", "Impegno minimo", "Codice fiscale o partita IVA", "Per il partner tecnologico della scuola:")
}

// Section 2 with a partner: its details, its name in the closing sentence and
// the signature of its representative.
func TestRenderTechnicalSheet_PartnerDeclaration(t *testing.T) {
	s := sampleSheet()
	s.Partner = samplePartner()
	r := renderSheet(t, s)
	r.wantInOrder("2. Dichiarazione del partner tecnologico della scuola (All. §13)",
		"Partner tecnologico Assistenza Fittizia Srl", "Codice fiscale o partita IVA IT00000000000", "Sede Via Inventata 1, 00100 Roma",
		"Rappresentante Ildefonso Perlotti", "Email o PEC pec@assistenza.example",
		"La presente dichiarazione è efficace solo se firmata dal partner tecnologico della scuola.", "Oggetto Impegno minimo", "Oggetto di prova Impegno di prova",
		"Assistenza Fittizia Srl, in qualità di partner tecnologico della scuola, dichiara che", "Dichiarazione",
		"Per il partner tecnologico della scuola: Ildefonso Perlotti", "3. Limiti dichiarati")
	r.wantNone("Auto-attestazione", "Che cosa attesta la scuola", "Il Dirigente Scolastico")
}

// Details about as long as the API accepts are written whole.
func TestRenderTechnicalSheet_LongPartner(t *testing.T) {
	address := words("strada", 27)
	p := docs.Partner{Name: strings.Join(words("ditta", 20), " "), TaxCode: "ABCDEFGH12345678", Address: strings.Join(address, " "),
		Representative: strings.Join(words("persona", 16), " "), Email: strings.Repeat("a", 240) + "@prova.example"}
	s := sampleSheet()
	s.Partner = &p
	r := renderSheet(t, s)
	r.wantOnce(address...)
	r.wantOnce("Partner tecnologico "+p.Name, p.Name+", in qualità di partner", p.TaxCode, p.Email,
		"Rappresentante "+p.Representative, "Per il partner tecnologico della scuola: "+p.Representative)
}

// The sheet explains «All.» and «§» after «Come si usa».
func TestRenderTechnicalSheet_References(t *testing.T) {
	r := renderSheet(t, sampleSheet())
	r.wantOnce(referencesRow)
	data, _, _ := strings.Cut(r.All, tight("1. Checklist tecnica"))
	if _, after, _ := strings.Cut(data, tight("Come si usa")); !strings.HasSuffix(after, tight(referencesRow)) {
		t.Errorf("data = %q, want %q after «Come si usa», at the end", data, referencesRow)
	}
}

// Texts longer than a page in every table: nothing is lost or repeated.
func TestRenderTechnicalSheet_ManyPages(t *testing.T) {
	s := sampleSheet()
	evidence, declaration, limit := words("prova", 150), words("impegno", 150), words("limite", 150)
	s.Technical = append(s.Technical, docs.Check{Text: "Voce lunga", Evidence: strings.Join(evidence, " ")})
	s.Declaration = append(s.Declaration, docs.Statement{Label: "Oggetto lungo", Text: strings.Join(declaration, " ")})
	s.Limits = append(s.Limits, docs.Statement{Label: "Limite lungo", Text: strings.Join(limit, " ")},
		docs.Statement{Label: "Ultima voce", Text: "Fine di prova"})
	r := renderSheet(t, s)
	if len(r.Pages) < 3 {
		t.Errorf("pages = %d, want several", len(r.Pages))
	}
	for _, list := range [][]string{evidence, declaration, limit, {"Ultima voce", "Fine di prova"}} {
		r.wantOnce(list...)
	}
	r.wantOneSize(evidence[0], evidence[149], declaration[149], limit[149], "Fine di prova")
}
