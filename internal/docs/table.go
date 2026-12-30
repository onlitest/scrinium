package docs

import "strings"

// Look of the tables.
var (
	cell       = style{size: 8.5, height: 4.1}
	cellHeader = style{size: 8.5, height: 4.1, bold: true}
	cellNote   = style{size: 8.5, height: 4.1, soft: true}
)

const (
	cellGap     = 2.0 // between columns
	cellPadding = 1.2 // above and below a row
)

// column is a column of a table; the widths include the gap.
type column struct {
	title string
	width float64
}

// tableRow has one text per column and an optional note below them. With blank,
// the last column ends with a line to fill in by hand.
type tableRow struct {
	cells []string
	note  string
	blank bool
}

// table writes a table as wide as the page, with the header repeated on every
// page. A row is never split.
func (d *document) table(columns []column, rows []tableRow) {
	d.pdf.SetY(d.pdf.GetY() + 4)
	d.space(30)
	d.tableHeader(columns)
	for _, r := range rows {
		wrapped, height := d.wrapCells(columns, r.cells, cell)
		if r.blank {
			height = max(height, blankCellHeight(wrapped))
		}
		d.use(cellNote)
		var note []string
		if r.note != "" {
			note = d.lines(r.note, d.right()-margin)
			height += float64(len(note)) * cellNote.height
		}
		if d.pdf.GetY()+height+2*cellPadding > d.bottom() {
			d.space(d.height) // always a new page
			d.tableHeader(columns)
		}
		top := d.pdf.GetY() + cellPadding
		y := d.writeCells(columns, wrapped, cell)
		if r.blank {
			line := top + blankCellHeight(wrapped)
			d.rule(d.right()-columns[len(columns)-1].width, d.right(), line-1.5, control)
			y = max(y, line)
		}
		d.use(cellNote)
		for _, line := range note {
			d.pdf.SetXY(margin, y)
			d.pdf.CellFormat(d.right()-margin, cellNote.height, line, "", 0, "L", false, 0, "")
			y += cellNote.height
		}
		d.pdf.SetY(y + cellPadding)
		d.rule(margin, d.right(), d.pdf.GetY(), hair)
	}
}

// blankCellHeight is the height of the last cell of a row with its line to
// fill in.
func blankCellHeight(wrapped [][]string) float64 {
	last := strings.Join(wrapped[len(wrapped)-1], "")
	if last == "" {
		return blankHeight
	}
	return float64(len(wrapped[len(wrapped)-1]))*cell.height + blankHeight
}

func (d *document) tableHeader(columns []column) {
	titles := make([]string, len(columns))
	for i, c := range columns {
		titles[i] = c.title
	}
	wrapped, _ := d.wrapCells(columns, titles, cellHeader)
	d.pdf.SetY(d.writeCells(columns, wrapped, cellHeader) + cellPadding)
	d.rule(margin, d.right(), d.pdf.GetY(), control)
}

// wrapCells wraps the texts to their columns and returns the height of the
// tallest.
func (d *document) wrapCells(columns []column, texts []string, st style) (wrapped [][]string, height float64) {
	d.use(st)
	for i, c := range columns {
		lines := d.lines(strings.TrimSpace(texts[i]), c.width-cellGap)
		wrapped = append(wrapped, lines)
		height = max(height, float64(len(lines))*st.height)
	}
	return wrapped, height
}

// writeCells draws wrapped texts side by side and returns where they end.
func (d *document) writeCells(columns []column, wrapped [][]string, st style) float64 {
	d.use(st)
	top := d.pdf.GetY() + cellPadding
	x, end := margin, top
	for i, c := range columns {
		y := top
		for _, line := range wrapped[i] {
			d.pdf.SetXY(x, y)
			d.pdf.CellFormat(c.width-cellGap, st.height, line, "", 0, "L", false, 0, "")
			y += st.height
		}
		x, end = x+c.width, max(end, y)
	}
	return end
}
