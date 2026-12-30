package docs

// Answer is the answer to an entry of a checklist.
type Answer int

// Answers of a checklist. The zero value leaves the entry to the school, so
// that a forgotten answer never becomes a statement.
const (
	ToFill Answer = iota // to circle by hand, with a line for the evidence
	Yes
	No
)

// AnswerOf turns the outcome of a check into an answer.
func AnswerOf(ok bool) Answer {
	if ok {
		return Yes
	}
	return No
}

func (a Answer) text() string {
	switch a {
	case Yes:
		return "Sì"
	case No:
		return "No"
	}
	return "Sì / No"
}

// Check is an entry of a checklist.
type Check struct {
	Text     string
	Answer   Answer
	Evidence string
}

// Statement is a labelled text.
type Statement struct{ Label, Text string }

// checklist writes the entries with their answers. An entry left to the school
// has a line to write the evidence on.
func (d *document) checklist(entry, answer, evidence string, checks []Check) {
	d.checks([]column{{entry, 72}, {answer, 20}, {evidence, 88}}, checks)
}

func (d *document) checks(columns []column, checks []Check) {
	rows := make([]tableRow, len(checks))
	for i, c := range checks {
		rows[i] = tableRow{cells: []string{c.Text, c.Answer.text(), c.Evidence}, blank: c.Answer == ToFill}
	}
	d.table(columns, rows)
}

// statements writes labelled texts as a table, with the type of the checklists.
func (d *document) statements(label, content string, items []Statement) {
	rows := make([]tableRow, len(items))
	for i, s := range items {
		rows[i] = tableRow{cells: []string{s.Label, s.Text}}
	}
	d.table([]column{{label, 44}, {content, 136}}, rows)
}
