package docs

import (
	"fmt"
	"strconv"
	"time"

	"github.com/onlitest/scrinium/internal/clock"
)

// Choices for an initiative that lasts beyond the end of its year.
const (
	ActionClose   = "close"
	ActionExtend  = "extend"
	ActionReplace = "replace"
)

// BeyondEnd is what the principal decided about such an initiative.
type BeyondEnd struct {
	Name   string
	Action string
	Reason string
	// TargetYear is the label of the year it continues in, "" with
	// ActionClose.
	TargetYear string
}

// YearClosing is the content of the deletion report of a school year.
type YearClosing struct {
	School      School
	Year        string // label
	OccurredAt  time.Time
	Actor       string
	Credentials int
	Initiatives int
	BeyondEnd   []BeyondEnd
	// Shredded: the epoch key was destroyed too.
	Shredded bool
	// SheetDestroyedAt is zero until the principal confirms it.
	SheetDestroyedAt time.Time
	Audit            AuditRow
	Timestamp        Timestamp
}

// States of the external proof of the audit log.
const (
	TimestampOff       = "" // no proof, and none will come
	TimestampPending   = "pending"
	TimestampSubmitted = "submitted"
	TimestampConfirmed = "confirmed"
)

// Timestamp is the OpenTimestamps proof that covers a row of the audit log.
type Timestamp struct {
	State       string
	Seq         int64 // the proof covers the log up to this row
	SubmittedAt time.Time
	Block       int64
}

func (t Timestamp) text() string {
	covers := fmt.Sprintf("Copre il registro fino alla riga n. %d.", t.Seq)
	switch t.State {
	case TimestampConfirmed:
		return fmt.Sprintf("Confermata nel blocco Bitcoin n. %d. %s", t.Block, covers)
	case TimestampSubmitted:
		return "Inviata il " + Date(t.SubmittedAt) + ", in attesa di conferma. " + covers
	case TimestampPending:
		return "In attesa: Scrinium invia l'impronta del registro una volta al giorno. Scarica di nuovo il verbale tra qualche giorno."
	}
	return "Non disponibile: l'ancoraggio è disattivato."
}

func (b BeyondEnd) blocks() []block {
	out := []block{styled(b.Name, strong)}
	switch b.Action {
	case ActionExtend:
		out = append(out,
			text("Scelta: prorogata nell'anno "+b.TargetYear+" con le stesse credenziali."),
			text("Gli pseudonimi restano in uso nel nuovo anno scolastico."))
	case ActionReplace:
		out = append(out, text("Scelta: prorogata nell'anno "+b.TargetYear+" con credenziali nuove."))
	default:
		out = append(out, text("Scelta: chiusa in anticipo."))
	}
	return append(out, text("Motivazione: "+b.Reason))
}

// RenderYearClosing renders the deletion report of a school year (US-36).
func RenderYearClosing(c YearClosing) ([]byte, error) {
	d := newDocument("Verbale di cancellazione", c.School, c.OccurredAt, &c.Audit)
	d.row("Istituzione scolastica", institution(c.School)...)
	d.row("Anno scolastico", text(c.Year))
	d.row("Data e ora", text(dateTime(c.OccurredAt)))
	d.row("Eseguita da", text(c.Actor))
	d.row("Oggetto della cancellazione",
		text("Credenziali degli studenti: pseudonimi e password iniziali"),
		text("Chiavi delle iniziative"),
		text("Chiave dell'anno"),
		text("Chiave dei backup"),
		text("Chiavi di recupero"))
	d.row("Credenziali distrutte", text(strconv.Itoa(c.Credentials)))
	d.row("Iniziative chiuse", text(strconv.Itoa(c.Initiatives)))
	if len(c.BeyondEnd) > 0 {
		var blocks []block
		for i, b := range c.BeyondEnd {
			if i > 0 {
				blocks = append(blocks, text(""))
			}
			blocks = append(blocks, b.blocks()...)
		}
		d.row("Iniziative oltre il termine dell'anno", blocks...)
	}
	outcome := "Dati cancellati; distruzione della chiave dei backup in corso"
	if c.Shredded {
		outcome = "Completata"
	}
	d.row("Esito", text(outcome))
	sheet := "Distruzione da confermare"
	if !c.SheetDestroyedAt.IsZero() {
		sheet = "Distrutto il " + clock.InRome(c.SheetDestroyedAt).Format("02/01/2006")
	}
	d.row("Foglio di recupero", text(sheet))
	d.row("Impronta del registro", c.Audit.blocks()...)
	d.row("Prova OpenTimestamps", text(c.Timestamp.text()))
	d.signature("Data e firma", "Il Dirigente Scolastico")
	return d.bytes()
}

// StudentCleanup is the content of the report of a removal of students.
type StudentCleanup struct {
	School      School
	OccurredAt  time.Time
	Actor       string
	Students    int
	Credentials int // of ended initiatives, deleted with them
	Audit       AuditRow
}

// RenderStudentCleanup renders the report of a removal of students (US-15).
func RenderStudentCleanup(c StudentCleanup) ([]byte, error) {
	d := newDocument("Verbale di pulizia degli studenti", c.School, c.OccurredAt, &c.Audit)
	d.row("Istituzione scolastica", institution(c.School)...)
	d.row("Data e ora", text(dateTime(c.OccurredAt)))
	d.row("Eseguita da", text(c.Actor))
	d.row("Oggetto della cancellazione",
		text("Studenti non associati a iniziative in corso: dati anagrafici, iscrizioni alle classi e credenziali di iniziative terminate."))
	d.row("Studenti cancellati", text(strconv.Itoa(c.Students)))
	d.row("Credenziali scadute cancellate con loro", text(strconv.Itoa(c.Credentials)))
	d.row("Backup precedenti",
		text("I backup precedenti a questa pulizia contengono ancora i dati cancellati, finché non vengono cancellati anch'essi, comprese le copie su altri supporti."))
	d.row("Impronta del registro", c.Audit.blocks()...)
	d.signature("Data e firma", "Il Dirigente Scolastico")
	return d.bytes()
}
