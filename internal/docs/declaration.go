package docs

// Partner is the school's technology partner, as it signs its declaration.
type Partner struct {
	Name           string
	TaxCode        string
	Address        string
	Representative string
	Email          string
}

const (
	// technicalAnnex replaces «presente Allegato» in the formulas of the annex,
	// which only make sense inside it.
	technicalAnnex = "Allegato tecnico al decreto del Ministro dell'istruzione e del merito 6 novembre 2026, n. 215"

	partnerDraft = "Bozza: vale solo se firmata dal partner tecnologico della scuola. Riguarda solo Scrinium, non il " +
		"registro elettronico né il Sistema di IA. Per il registro delle operazioni valgono i limiti della sezione 3."
	// partnerClosing follows the name of the partner: the formula of annex §13.
	partnerClosing = ", in qualità di partner tecnologico della scuola, dichiara che le misure tecniche e " +
		"organizzative implementate per la gestione delle utenze pseudonimizzate e della tabella di transcodifica, " +
		"inclusa la separazione strutturale tra il dominio del registro elettronico (Dominio A) e il dominio del " +
		"Sistema di IA (Dominio B), sono conformi all'" + technicalAnnex + ", alle istruzioni documentate " +
		"dell'Istituzione Scolastica e agli obblighi applicabili in qualità di responsabile del trattamento ai sensi " +
		"dell'articolo 28 del Regolamento (UE) 2016/679."

	attestationDraft = "Bozza: vale solo se firmata, acquisito il parere dell'RPD. L'Allegato (§13) chiede una " +
		"dichiarazione al partner tecnologico della scuola e non disciplina il caso in cui la scuola gestisce il " +
		"programma direttamente: qui è la scuola ad attestare le misure adottate. Riguarda solo Scrinium, non il " +
		"registro elettronico né il Sistema di IA."
	attestationClosing = "L'Istituzione scolastica attesta che le misure tecniche e organizzative implementate per la " +
		"gestione delle utenze pseudonimizzate e della tabella di transcodifica in Scrinium, inclusa la separazione " +
		"strutturale tra il Dominio A e il dominio del Sistema di IA (Dominio B), sono conformi all'" + technicalAnnex +
		", e agli obblighi applicabili in qualità di titolare del trattamento ai sensi degli articoli 24 e 32 del " +
		"Regolamento (UE) 2016/679."
)

// partnerDeclaration is the declaration of annex §13.
func (d *document) partnerDeclaration(p Partner, commitments []Statement) {
	d.heading("2. Dichiarazione del partner tecnologico della scuola (All. §13)")
	d.row("Partner tecnologico", text(p.Name))
	d.row("Codice fiscale o partita IVA", text(p.TaxCode))
	d.row("Sede", text(p.Address))
	d.row("Rappresentante", text(p.Representative))
	d.row("Email o PEC", text(p.Email))
	d.paragraph(partnerDraft, normal)
	d.statements("Oggetto", "Impegno minimo", commitments)
	d.closing(p.Name+partnerClosing, "Dichiarazione", "Per il partner tecnologico della scuola: "+p.Representative)
}

// selfAttestation takes its place when the school manages Scrinium itself.
func (d *document) selfAttestation(statements []Statement) {
	d.heading("2. Auto-attestazione dell'Istituzione scolastica")
	d.paragraph(attestationDraft, normal)
	d.statements("Oggetto", "Che cosa attesta la scuola", statements)
	d.closing(attestationClosing, "Attestazione", "Il Dirigente Scolastico")
}
