package docs

import (
	"fmt"
	"time"
)

// Integrity is the content of the integrity report of the audit log.
type Integrity struct {
	School     School
	OccurredAt time.Time
	Actor      string
	OK         bool

	RowsChecked    int64
	FirstBrokenSeq *int64

	ConsultationsChecked int64
	Mismatches           int64

	Anchors           int64
	FirstBrokenAnchor *int64
	Confirmed         int64
	Verified          int64
	Latest            *IntegrityAnchor

	DataHash  []byte
	Signature []byte
	PublicKey []byte
}

// IntegrityAnchor is the newest confirmed proof.
type IntegrityAnchor struct {
	Seq       int64
	Block     int64
	BlockTime time.Time // zero when the block was not checked
}

func (i Integrity) anchorBlocks() []block {
	out := []block{
		text(fmt.Sprintf("Prove controllate: %d", i.Anchors)),
		text(fmt.Sprintf("Confermate: %d, di cui %d controllate su Bitcoin", i.Confirmed, i.Verified)),
	}
	if i.FirstBrokenAnchor != nil {
		out = append(out, styled(fmt.Sprintf("Prova non valida per la riga n. %d", *i.FirstBrokenAnchor), strong))
	}
	if i.Latest != nil {
		s := fmt.Sprintf("Ultima conferma: blocco Bitcoin n. %d", i.Latest.Block)
		if !i.Latest.BlockTime.IsZero() {
			s += " del " + dateTime(i.Latest.BlockTime)
		}
		out = append(out, text(fmt.Sprintf("%s. Copre il registro fino alla riga n. %d.", s, i.Latest.Seq)))
	}
	if i.Confirmed > 0 && i.Verified == 0 {
		out = append(out, text("Le conferme su Bitcoin non sono state controllate."))
	}
	return out
}

// RenderIntegrity renders the integrity report (US-30).
func RenderIntegrity(i Integrity) ([]byte, error) {
	d := newDocument("Report di integrità del registro", i.School, i.OccurredAt, nil)
	d.row("Istituzione scolastica", institution(i.School)...)
	d.row("Data e ora", text(dateTime(i.OccurredAt)))
	d.row("Richiesto da", text(i.Actor))
	outcome := "Alterazione rilevata"
	if i.OK {
		outcome = "Nessuna alterazione rilevata"
	}
	d.row("Esito", styled(outcome, strong))
	log := []block{text(fmt.Sprintf("Righe controllate: %d", i.RowsChecked))}
	if i.FirstBrokenSeq != nil {
		log = append(log, styled(fmt.Sprintf("Primo punto di rottura: riga n. %d", *i.FirstBrokenSeq), strong))
	}
	d.row("Registro delle operazioni", log...)
	d.row("Registro delle consultazioni",
		text(fmt.Sprintf("Righe controllate: %d", i.ConsultationsChecked)), text(fmt.Sprintf("Differenze: %d", i.Mismatches)))
	d.row("Prove OpenTimestamps", i.anchorBlocks()...)
	d.row("Limiti", text("La verifica rileva le alterazioni, non le impedisce."))
	d.row("Impronta dei dati", styled(fmt.Sprintf("%x", i.DataHash), digest))
	d.row("Firma dell'applicazione", styled(fmt.Sprintf("%x", i.Signature), digest))
	d.row("Chiave pubblica", styled(fmt.Sprintf("%x", i.PublicKey), digest))
	return d.bytes()
}
