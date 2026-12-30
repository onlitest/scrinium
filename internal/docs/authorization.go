package docs

import "time"

// Teacher is a teacher authorized for an initiative, with the period
// (YYYY-MM-DD).
type Teacher struct {
	FirstName string
	LastName  string
	StartsOn  string
	EndsOn    string
}

// Authorization is the content of the authorization report of an initiative.
// Every text from TrainingInfo on is optional.
type Authorization struct {
	School    School
	Name      string
	Purpose   string
	AISystem  string
	AIPartner string
	Cohorts   string
	Teachers  []Teacher
	StartsOn  string // YYYY-MM-DD
	EndsOn    string

	TrainingInfo  string // of the school
	TrainingNotes string // of the initiative
	DPO           string
	DPOOpinion    string
	ReviewOn      string // YYYY-MM-DD

	CreatedAt time.Time
}

// measures is the text of the official form (annex to DM 215/2026, §15.1).
const measures = "Pseudonimizzazione, separazione dei domini A/B, assenza API di ricongiungimento, logging, cancellazione fine anno."

// RenderAuthorization renders the authorization report (annex §15.1; US-17).
// An empty field becomes ruled lines to fill in by hand.
func RenderAuthorization(a Authorization) ([]byte, error) {
	d := newDocument("Verbale di autorizzazione dell'iniziativa IA", a.School, a.CreatedAt, nil)
	d.row("Istituzione Scolastica", institution(a.School)...)
	d.row("Iniziativa IA", orBlank(a.Name, 1))
	d.row("Finalità didattica", orBlank(a.Purpose, 3))
	d.row("Sistema di IA utilizzato", orBlank(a.AISystem, 1),
		styled("Partner tecnologico IA", caption), orBlank(a.AIPartner, 1))
	d.row("Coorti coinvolte", orBlank(a.Cohorts, 2))
	teachers := []block{{blank: 3}}
	if len(a.Teachers) > 0 {
		teachers = nil
		for _, t := range a.Teachers {
			teachers = append(teachers, text(t.LastName+" "+t.FirstName+", "+period(t.StartsOn, t.EndsOn)))
		}
	}
	d.row("Docenti interessati", teachers...)
	d.row("Periodo", text(period(a.StartsOn, a.EndsOn)))
	d.row("Misure adottate", text(measures))
	d.row("Informativa e formazione",
		styled("Modalità di informazione a docenti e studenti", caption), orBlank(a.TrainingInfo, 2),
		styled("Date e note", caption), orBlank(a.TrainingNotes, 2))
	d.row("RPD/DPO",
		styled("Nome e contatti", caption), orBlank(a.DPO, 1),
		styled("Coinvolgimento e parere, ove necessario DPIA", caption), orBlank(a.DPOOpinion, 2))
	d.row("Data di riesame", orBlank(date(a.ReviewOn), 1))
	d.signature("Autorizzazione", "Il Dirigente Scolastico")
	return d.bytes()
}

func period(from, to string) string { return "dal " + date(from) + " al " + date(to) }
