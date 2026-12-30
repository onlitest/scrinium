package docs

import (
	"strconv"
	"strings"
	"time"
)

// Labels of the codes of a consultation, the same as in the interface. A code
// without a label is written as it is.
var (
	operationLabels = map[string]string{
		"export": "Export", "print": "Stampa", "password": "Nuova password",
		"read": "Recupero dello pseudonimo", "reidentify": "Ricerca da pseudonimo",
	}
	reasonLabels = map[string]string{
		"platform_provisioning": "Creazione delle utenze sulla piattaforma IA",
		"credential_delivery":   "Consegna delle credenziali",
		"teaching_support":      "Supporto didattico",
		"security":              "Sicurezza",
		"audit":                 "Verifica (audit)",
		"platform_withdrawal":   "Sospensione delle utenze sulla piattaforma IA",
	}
	outcomeLabels = map[string]string{"allowed": "Consentita", "denied": "Negata", "not_found": "Non trovata"}
	causeLabels   = map[string]string{
		"missing_reason": "Causale mancante", "not_authorized": "Non abilitato", "step_up_expired": "Conferma dell'identità scaduta",
	}
	roleLabels = map[string]string{"principal": "Dirigente", "teacher": "Docente"}
)

func label(labels map[string]string, code string) string {
	if l, ok := labels[code]; ok {
		return l
	}
	return code
}

// ConsultationRow is a row of the register. Codes are those of the API.
type ConsultationRow struct {
	OccurredAt  time.Time
	User        string
	Role        string
	Initiative  string
	Operation   string
	Reason      string
	Outcome     string
	DenialCause string
	Credentials int
	Device      string
	HasNote     bool
	Note        string // empty unless the notes were asked for
}

// Consultations is the content of the register of the consultations.
type Consultations struct {
	School   School
	Year     string
	From, To string // YYYY-MM-DD, empty without a limit
	User     string // filters, empty when not used
	Initiative,
	Operation, Outcome, Reason string
	CreatedAt    time.Time
	CreatedBy    string
	IncludeNotes bool
	Rows         []ConsultationRow // oldest first
	Audit        AuditRow
}

func (c Consultations) period() string {
	switch {
	case c.From != "" && c.To != "":
		return "Dal " + date(c.From) + " al " + date(c.To)
	case c.From != "":
		return "Dal " + date(c.From)
	case c.To != "":
		return "Fino al " + date(c.To)
	}
	return "Tutto l'anno scolastico"
}

func (c Consultations) filters() string {
	var out []string
	for _, f := range []struct{ name, value string }{
		{"Utente", c.User},
		{"Iniziativa", c.Initiative},
		{"Operazione", label(operationLabels, c.Operation)},
		{"Causale", label(reasonLabels, c.Reason)},
		{"Esito", label(outcomeLabels, c.Outcome)},
	} {
		if f.value != "" {
			out = append(out, f.name+": "+f.value)
		}
	}
	if len(out) == 0 {
		return "Nessuno"
	}
	return strings.Join(out, "; ")
}

// consultationColumns fill the long side of the sheet.
var consultationColumns = []column{
	{"Data e ora", 30}, {"Utente", 36}, {"Ruolo", 18}, {"Iniziativa", 41}, {"Operazione", 34},
	{"Causale", 38}, {"Esito", 24}, {"Credenziali coinvolte", 21}, {"Dispositivo", 25},
}

func (r ConsultationRow) table(notes bool) tableRow {
	outcome := label(outcomeLabels, r.Outcome)
	if r.DenialCause != "" {
		outcome += "\n" + label(causeLabels, r.DenialCause)
	}
	device := r.Device
	if device == "" {
		device = "Non registrato"
	}
	out := tableRow{cells: []string{
		dateTime(r.OccurredAt), r.User, label(roleLabels, r.Role), r.Initiative, label(operationLabels, r.Operation),
		label(reasonLabels, r.Reason), outcome, strconv.Itoa(r.Credentials), device,
	}}
	switch {
	case r.HasNote && notes:
		out.note = "Nota: " + r.Note
	case r.HasNote:
		out.note = "Nota presente"
	}
	return out
}

// RenderConsultations renders the register of the consultations (US-29).
func RenderConsultations(c Consultations) ([]byte, error) {
	d := newWideDocument("Registro delle consultazioni", c.School, c.CreatedAt, &c.Audit)
	d.row("Istituzione scolastica", institution(c.School)...)
	d.row("Anno scolastico", text(c.Year))
	d.row("Periodo", text(c.period()))
	d.row("Filtri", text(c.filters()))
	d.row("Generato il", text(dateTime(c.CreatedAt)))
	d.row("Generato da", text(c.CreatedBy))
	d.row("Righe", text(strconv.Itoa(len(c.Rows))))
	if c.IncludeNotes {
		d.row("Avvertenza", styled("Contiene le note scritte dagli utenti durante le consultazioni: possono contenere dati personali.", strong))
	}
	if len(c.Rows) == 0 {
		d.row("Consultazioni", text("Nessuna consultazione con questi filtri."))
		return d.bytes()
	}
	rows := make([]tableRow, len(c.Rows))
	for i, r := range c.Rows {
		rows[i] = r.table(c.IncludeNotes)
	}
	d.table(consultationColumns, rows)
	return d.bytes()
}
