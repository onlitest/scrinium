package docs

import "time"

// AuthorizedTeacher is an authorisation of a teacher for an initiative (annex
// §6).
type AuthorizedTeacher struct {
	Teacher      string
	StartsOn     string // YYYY-MM-DD
	EndsOn       string
	AuthorizedBy string
	ReviewedOn   string // YYYY-MM-DD, empty without a review
}

// Dossier is the content of the dossier of an initiative.
type Dossier struct {
	School     School
	Initiative string
	Purpose    string
	AISystem   string
	AIPartner  string
	StartsOn   string // YYYY-MM-DD
	EndsOn     string
	CreatedAt  time.Time
	CreatedBy  string

	Documents []Check // annex §6
	Principal []Check // annex §15.3
	Teachers  []AuthorizedTeacher
	Supplier  []Check // annex §15.5

	Audit AuditRow
}

const (
	dossierUsage = "L'Allegato tecnico (§6) chiede questo fascicolo prima dell'avvio dell'iniziativa. " +
		"Le risposte «Sì» e «No» sono di Scrinium. Dove si legge «Sì / No» la risposta spetta alla scuola: " +
		"cerchiala e scrivi l'evidenza. Il fascicolo non sostituisce il parere dell'RPD."
	teachersText = "Ogni docente in elenco può consultare la tabella di transcodifica solo per questa iniziativa e " +
		"solo nel periodo indicato."
	supplierText = "Da compilare e firmare a cura del partner tecnologico IA, insieme alla dichiarazione di " +
		"conformità (All. §14)."
)

// RenderDossier renders the dossier of an initiative (US-39;
// docs/specs/fetta-8.md §2.4).
func RenderDossier(c Dossier) ([]byte, error) {
	d := newDocument("Fascicolo dell'iniziativa IA", c.School, c.CreatedAt, &c.Audit)
	d.row("Istituzione scolastica", institution(c.School)...)
	d.row("Iniziativa IA", text(c.Initiative))
	d.row("Finalità didattica", text(c.Purpose))
	d.row("Sistema di IA", text(c.AISystem))
	d.row("Partner tecnologico IA", text(c.AIPartner))
	d.row("Periodo", text(period(c.StartsOn, c.EndsOn)))
	d.row("Data e ora", text(dateTime(c.CreatedAt)))
	d.row("Generato da", text(c.CreatedBy))
	d.row("Come si usa", text(dossierUsage))
	d.references()

	d.heading("1. Documenti da conservare (All. §6)")
	d.checklist("Documento", "Presente", "Chi lo prepara e dove si trova", c.Documents)
	d.heading("2. Checklist finale per il Dirigente Scolastico (All. §15.3)")
	d.checklist("Controllo", "Sì / No", "Evidenza", c.Principal)
	d.heading("3. Docenti autorizzati (All. §6)")
	d.teachers(c.Teachers)
	d.pdf.SetY(d.pdf.GetY() + 6)
	d.signature("Attestazione", "Il Dirigente Scolastico")

	// Alone on its pages, to detach and send: no name of the staff here.
	d.newPage()
	d.heading("Modulo per il fornitore. Checklist tecnica per il partner tecnologico IA (All. §15.5)")
	d.row("Istituzione scolastica", text(c.School.Name))
	d.row("Sistema di IA", text(c.AISystem))
	d.row("Partner tecnologico IA", text(c.AIPartner))
	d.references()
	d.paragraph(supplierText, normal)
	// Wide entries, so that the signature stays on the same page.
	d.checks([]column{{"Requisito", 112}, {"Attuato", 16}, {"Evidenza tecnica", 52}}, c.Supplier)
	d.pdf.SetY(d.pdf.GetY() + 3)
	d.signature("Dichiarazione", "Per il partner tecnologico IA")
	return d.bytes()
}

// references explains how the documents cite the annex of the decree.
func (d *document) references() {
	d.row("Riferimenti", text("All. = Allegato tecnico al DM 215/2026; § indica il paragrafo."))
}

func (d *document) teachers(teachers []AuthorizedTeacher) {
	if len(teachers) == 0 {
		d.paragraph("Nessun docente autorizzato.", normal)
		return
	}
	d.paragraph(teachersText, normal)
	rows := make([]tableRow, len(teachers))
	for i, t := range teachers {
		reviewed := "—"
		if t.ReviewedOn != "" {
			reviewed = date(t.ReviewedOn)
		}
		rows[i] = tableRow{cells: []string{t.Teacher, period(t.StartsOn, t.EndsOn), t.AuthorizedBy, reviewed}}
	}
	d.table([]column{{"Docente", 58}, {"Periodo", 50}, {"Autorizzato da", 46}, {"Ultimo riesame", 26}}, rows)
}
