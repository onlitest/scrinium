package docs

import "time"

// TechnicalSheet is the content of the technical sheet of the school.
type TechnicalSheet struct {
	School       School
	CreatedAt    time.Time
	CreatedBy    string
	Version      string
	Installation string

	Technical []Check // annex §15.4

	// Partner declares its measures (annex §13); without one the school manages
	// Scrinium itself and attests them.
	Partner     *Partner
	Declaration []Statement
	Limits      []Statement

	Audit AuditRow
}

const (
	sheetUsage = "Vale per tutte le iniziative della scuola. Le risposte «Sì» e «No» sono di Scrinium e riguardano " +
		"solo questa installazione. Dove si legge «Sì / No» la risposta va cerchiata a mano, con l'evidenza."
)

// RenderTechnicalSheet renders the technical sheet of the school (US-40;
// docs/specs/fetta-8.md §2.5).
func RenderTechnicalSheet(c TechnicalSheet) ([]byte, error) {
	d := newDocument("Scheda tecnica della scuola", c.School, c.CreatedAt, &c.Audit)
	d.row("Istituzione scolastica", institution(c.School)...)
	d.row("Data e ora", text(dateTime(c.CreatedAt)))
	d.row("Generato da", text(c.CreatedBy))
	d.row("Versione di Scrinium", text(c.Version))
	d.row("Installazione", text(c.Installation))
	d.row("Come si usa", text(sheetUsage))
	d.references()

	d.heading("1. Checklist tecnica per il partner tecnologico della scuola (All. §15.4)")
	d.checklist("Requisito", "Attuato", "Evidenza tecnica", c.Technical)

	if c.Partner != nil {
		d.partnerDeclaration(*c.Partner, c.Declaration)
	} else {
		d.selfAttestation(c.Declaration)
	}

	d.heading("3. Limiti dichiarati")
	d.statements("Limite", "Che cosa significa", c.Limits)
	return d.bytes()
}
