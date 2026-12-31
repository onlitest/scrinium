package docs

import "time"

// TechnicalSheet is the content of the technical sheet of the school.
type TechnicalSheet struct {
	School       School
	CreatedAt    time.Time
	CreatedBy    string
	Version      string
	Installation string

	Technical   []Check     // annex §15.4
	Declaration []Statement // annex §13
	Limits      []Statement

	Audit AuditRow
}

const (
	sheetUsage = "Vale per tutte le iniziative della scuola. Le risposte «Sì» e «No» sono di Scrinium e riguardano " +
		"solo questa installazione. Dove si legge «Sì / No» la risposta va cerchiata a mano, con l'evidenza."
	declarationDraft = "Bozza: vale solo se firmata. La rilascia il partner tecnologico della scuola, se c'è. Se la " +
		"scuola ha installato Scrinium in autonomia, il decreto non specifica chi la firma: da decidere con l'RPD."
	// declarationClosing is the closing formula of annex §13.
	declarationClosing = "Il partner tecnologico della scuola dichiara che le misure tecniche e organizzative " +
		"implementate per la gestione delle utenze pseudonimizzate e della tabella di transcodifica, inclusa la " +
		"separazione strutturale tra il dominio del registro elettronico (Dominio A) e il dominio del Sistema di IA " +
		"(Dominio B), sono conformi al presente Allegato, alle istruzioni documentate dell'Istituzione Scolastica e " +
		"agli obblighi applicabili in qualità di responsabile del trattamento ai sensi dell'articolo 28 del " +
		"Regolamento (UE) 2016/679."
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

	d.heading("2. Dichiarazione del partner tecnologico della scuola (All. §13)")
	d.paragraph(declarationDraft, normal)
	d.statements("Oggetto", "Impegno minimo", c.Declaration)
	d.paragraph(declarationClosing, cell)
	d.pdf.SetY(d.pdf.GetY() + 4)
	d.signature("Dichiarazione", "Per il partner tecnologico della scuola")

	d.heading("3. Limiti dichiarati")
	d.statements("Limite", "Che cosa significa", c.Limits)
	return d.bytes()
}
