// Package docs renders the documents of the school as PDF files
// (docs/specs/fetta-5.md §4, §6). It is pure: no database, no HTTP, one
// function per document. The texts are in Italian, like the documents.
//
// The PDFs are A4 and follow the design system (docs/13-stile.md): the logo and
// the school on top, Titillium Web for the text, Josefin Sans for the title,
// JetBrains Mono for the hashes. The fonts are embedded, so that accented
// letters are drawn everywhere and the text can be extracted.
package docs

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/text/unicode/norm"

	"github.com/onlitest/scrinium/internal/clock"
)

// Fonts and logo of the design system. Titillium Web merges the Latin and the
// extended Latin subsets, for the names of people.
var (
	//go:embed assets/TitilliumWeb-Regular.ttf
	sansRegular []byte
	//go:embed assets/TitilliumWeb-SemiBold.ttf
	sansBold []byte
	//go:embed assets/JosefinSans-SemiBold.ttf
	displayBold []byte
	//go:embed assets/JetBrainsMono-Regular.ttf
	monoRegular []byte
	//go:embed assets/lockup.png
	lockup []byte
)

// Font families of a document.
const (
	sans    = "Titillium"
	display = "Josefin"
	mono    = "JetBrainsMono"
)

// colour is an RGB colour of the light theme.
type colour [3]int

var (
	ink     = colour{0x14, 0x20, 0x2e}
	inkSoft = colour{0x5a, 0x62, 0x70}
	hair    = colour{0xd9, 0xd2, 0xc3} // between rows
	control = colour{0x8a, 0x81, 0x70} // lines to write on
)

// Page layout, in millimetres.
const (
	shortSide   = 210.0 // of an A4 sheet
	longSide    = 297.0
	margin      = 15.0
	marginTop   = 15.0
	footerSpace = 25.0
	labelWidth  = 64.0
	columnGap   = 4.0
	valueX      = margin + labelWidth + columnGap
	rowPadding  = 1.9
	blankHeight = 6.8 // of a line to fill in by hand
	logoWidth   = 42.0
	logoHeight  = logoWidth * 50 / 269.8
)

// style is the look of a block of text.
type style struct {
	family string  // sans when empty
	size   float64 // points
	bold   bool
	soft   bool
	height float64 // of a line, in millimetres
}

var (
	normal  = style{size: 11, height: 5.2}
	strong  = style{size: 11, height: 5.2, bold: true}
	caption = style{size: 9, height: 4.6, soft: true}
	digest  = style{family: mono, size: 7.5, height: 5} // the 64 digits of a hash fit in one line
)

// block is a paragraph of a row or, with blank > 0, lines to fill in by hand.
type block struct {
	text  string
	style style
	blank int
}

func text(s string) block             { return block{text: s, style: normal} }
func styled(s string, st style) block { return block{text: s, style: st} }

// orBlank is a text, or n lines to fill in when it is empty: an empty field
// never becomes a statement.
func orBlank(s string, n int) block {
	if strings.TrimSpace(s) == "" {
		return block{blank: n}
	}
	return text(s)
}

// document is a PDF being written.
type document struct {
	pdf    *fpdf.Fpdf
	width  float64 // of the page
	height float64
}

// right is the right margin, bottom where the footer starts.
func (d *document) right() float64  { return d.width - margin }
func (d *document) bottom() float64 { return d.height - footerSpace }

// newDocument starts an upright document; see start.
func newDocument(title string, school School, created time.Time, audit *AuditRow) *document {
	return start(&document{pdf: fpdf.New("P", "mm", "A4", ""), width: shortSide, height: longSide}, title, school, created, audit)
}

// newWideDocument starts a document on its long side, for wide tables.
func newWideDocument(title string, school School, created time.Time, audit *AuditRow) *document {
	return start(&document{pdf: fpdf.New("L", "mm", "A4", ""), width: longSide, height: shortSide}, title, school, created, audit)
}

// start starts a document with its letterhead and title. audit is the
// last row of the log to repeat in the footer, nil without one.
func start(d *document, title string, school School, created time.Time, audit *AuditRow) *document {
	pdf := d.pdf
	pdf.SetMargins(margin, marginTop, margin)
	pdf.SetCellMargin(0)
	pdf.SetAutoPageBreak(false, 0) // pages break between lines, see space
	pdf.AliasNbPages("")
	pdf.SetTitle(title, true)
	pdf.SetCreator("Scrinium", true)
	pdf.SetLang("it")
	pdf.SetCreationDate(created)
	pdf.SetModificationDate(created)
	pdf.AddUTF8FontFromBytes(sans, "", sansRegular)
	pdf.AddUTF8FontFromBytes(sans, "B", sansBold)
	pdf.AddUTF8FontFromBytes(display, "B", displayBold)
	pdf.AddUTF8FontFromBytes(mono, "", monoRegular)
	pdf.SetFooterFunc(func() { d.footer(title, created, audit) })
	pdf.AddPage()
	d.letterhead(school)
	d.use(style{family: display, size: 17, bold: true})
	for _, line := range d.lines(strings.ToUpper(title), d.width-2*margin) {
		pdf.SetX(margin)
		pdf.CellFormat(0, 8.5, line, "", 1, "L", false, 0, "")
	}
	pdf.SetY(pdf.GetY() + 3)
	return d
}

// letterhead writes the logo on the left and the school on the right.
func (d *document) letterhead(school School) {
	png := fpdf.ImageOptions{ImageType: "PNG"}
	d.pdf.RegisterImageOptionsReader("lockup", png, bytes.NewReader(lockup))
	d.pdf.ImageOptions("lockup", margin, marginTop, logoWidth, logoHeight, false, png, 0, "")
	d.use(caption)
	x := margin + logoWidth + 10
	width := d.right() - x
	lines := d.lines(school.Name, width)
	d.pdf.SetY(marginTop + max(0, (logoHeight-float64(len(lines))*caption.height)/2))
	for _, line := range lines {
		d.pdf.SetX(x)
		d.pdf.CellFormat(width, caption.height, line, "", 1, "R", false, 0, "")
	}
	d.pdf.SetY(max(d.pdf.GetY(), marginTop+logoHeight) + 7)
}

func (d *document) footer(title string, created time.Time, audit *AuditRow) {
	y := d.height - 19.0
	d.use(caption)
	d.pdf.SetXY(margin, y)
	d.pdf.CellFormat(120, caption.height, title, "", 0, "L", false, 0, "")
	// {nb} becomes the number of pages at the end: leave room for its
	// digits, not for the placeholder.
	page := fmt.Sprintf("Pagina %d di ", d.pdf.PageNo())
	d.pdf.SetXY(d.right()-d.pdf.GetStringWidth(page+"00"), y)
	d.pdf.CellFormat(0, caption.height, page+"{nb}", "", 0, "L", false, 0, "")
	d.pdf.SetXY(margin, y+caption.height)
	d.pdf.CellFormat(0, caption.height, "Generato con Scrinium · un progetto di Onlitest APS · "+
		clock.InRome(created).Format("02/01/2006"), "", 0, "L", false, 0, "")
	if audit != nil {
		d.use(style{family: mono, size: 6.5, soft: true})
		d.pdf.SetXY(margin, y+2*caption.height)
		d.pdf.CellFormat(0, 4, fmt.Sprintf("SHA-256 %x", audit.Hash), "", 0, "L", false, 0, "")
	}
}

func (d *document) use(s style) {
	weight, family, c := "", s.family, ink
	if s.bold {
		weight = "B"
	}
	if family == "" {
		family = sans
	}
	if s.soft {
		c = inkSoft
	}
	d.pdf.SetFont(family, weight, s.size)
	d.pdf.SetTextColor(c[0], c[1], c[2])
}

// lines wraps a text to a width with the current font.
func (d *document) lines(s string, width float64) []string {
	var out []string
	for _, paragraph := range strings.Split(printable(s), "\n") {
		if paragraph = strings.TrimRight(paragraph, " "); paragraph == "" {
			out = append(out, "")
			continue
		}
		for _, l := range d.pdf.SplitText(paragraph, width) {
			out = append(out, strings.TrimRight(l, " "))
		}
	}
	return out
}

// space starts a new page unless h millimetres are left on this one.
func (d *document) space(h float64) {
	if d.pdf.GetY()+h > d.bottom() {
		d.newPage()
	}
}

func (d *document) newPage() {
	d.pdf.AddPage()
	d.pdf.SetY(marginTop)
}

func (d *document) rule(x1, x2, y float64, c colour) {
	d.pdf.SetDrawColor(c[0], c[1], c[2])
	d.pdf.SetLineWidth(0.2)
	d.pdf.Line(x1, y, x2, y)
}

// row writes a labelled row. It may continue on the next pages, but its first
// lines stay with the label.
func (d *document) row(label string, blocks ...block) {
	d.space(rowPadding + 2*normal.height + blankHeight)
	d.rule(margin, d.right(), d.pdf.GetY(), hair)
	top := d.pdf.GetY() + rowPadding
	d.use(strong)
	d.pdf.SetXY(margin, top)
	d.pdf.CellFormat(labelWidth, strong.height, label, "", 0, "L", false, 0, "")
	d.pdf.SetY(top)
	for _, b := range blocks {
		d.block(b)
	}
	d.pdf.SetY(d.pdf.GetY() + rowPadding)
}

func (d *document) block(b block) {
	for range b.blank {
		d.space(blankHeight)
		y := d.pdf.GetY() + blankHeight
		d.rule(valueX, d.right(), y-1.5, control)
		d.pdf.SetY(y)
	}
	if b.blank > 0 {
		return
	}
	d.use(b.style)
	for _, line := range d.lines(b.text, d.right()-valueX) {
		if d.pdf.GetY()+b.style.height > d.bottom() {
			d.space(b.style.height)
			d.use(b.style) // the footer changed it
		}
		d.pdf.SetX(valueX)
		d.pdf.CellFormat(d.right()-valueX, b.style.height, line, "", 1, "L", false, 0, "")
	}
}

// heading starts a section; it stays on the page of what follows.
func (d *document) heading(s string) {
	const height = 6.0
	d.space(45)
	d.pdf.SetY(d.pdf.GetY() + 7)
	d.use(style{size: 13, bold: true})
	for _, line := range d.lines(s, d.right()-margin) {
		d.pdf.SetX(margin)
		d.pdf.CellFormat(0, height, line, "", 1, "L", false, 0, "")
	}
	d.pdf.SetY(d.pdf.GetY() + 1.5)
}

// paragraph writes a text as wide as the page.
func (d *document) paragraph(s string, st style) {
	d.pdf.SetY(d.pdf.GetY() + rowPadding)
	d.use(st)
	for _, line := range d.lines(s, d.right()-margin) {
		if d.pdf.GetY()+st.height > d.bottom() {
			d.space(st.height)
			d.use(st) // the footer changed it
		}
		d.pdf.SetX(margin)
		d.pdf.CellFormat(0, st.height, line, "", 1, "L", false, 0, "")
	}
}

// signature writes the space for the date and the signature of who signs, never
// split between two pages.
func (d *document) signature(label, who string) {
	d.space(d.signatureHeight(who))
	d.row(label, text(who))
	y := d.pdf.GetY() + 11
	d.rule(valueX, valueX+32, y, control)
	d.rule(valueX+38, d.right(), y, control)
	d.use(caption)
	d.pdf.SetXY(valueX, y+1)
	d.pdf.CellFormat(32, caption.height, "Data", "", 0, "L", false, 0, "")
	d.pdf.SetXY(valueX+38, y+1)
	d.pdf.CellFormat(40, caption.height, "Firma", "", 0, "L", false, 0, "")
	d.pdf.SetY(y + 8)
}

func (d *document) signatureHeight(who string) float64 {
	d.use(normal)
	return 34 + float64(len(d.lines(who, d.right()-valueX))-1)*normal.height
}

// closing writes the final formula of a declaration and its signature, on the
// same page: nobody signs a text left on the previous one.
func (d *document) closing(formula, label, who string) {
	const gap = 4.0
	d.use(cell)
	height := rowPadding + float64(len(d.lines(formula, d.right()-margin)))*cell.height
	d.space(height + gap + d.signatureHeight(who))
	d.paragraph(formula, cell)
	d.pdf.SetY(d.pdf.GetY() + gap)
	d.signature(label, who)
}

func (d *document) bytes() ([]byte, error) {
	var b bytes.Buffer
	if err := d.pdf.Output(&b); err != nil {
		return nil, fmt.Errorf("docs: render: %w", err)
	}
	return b.Bytes(), nil
}

// glyphs tells which characters both weights of the text can draw.
var glyphs = sync.OnceValue(func() func(rune) bool {
	regular, err := sfnt.Parse(sansRegular)
	if err != nil {
		panic("docs: regular font: " + err.Error())
	}
	bold, err := sfnt.Parse(sansBold)
	if err != nil {
		panic("docs: bold font: " + err.Error())
	}
	return func(r rune) bool {
		if r > 0xFFFF { // fpdf only handles the basic plane
			return false
		}
		var buf sfnt.Buffer
		a, errA := regular.GlyphIndex(&buf, r)
		b, errB := bold.GlyphIndex(&buf, r)
		return errA == nil && errB == nil && a != 0 && b != 0
	}
})

// printable prepares a text for the fonts: a letter they lack loses its
// accents, any other missing character becomes "?".
func printable(s string) string {
	has := glyphs()
	var b strings.Builder
	for _, r := range norm.NFC.String(s) {
		switch {
		case r == '\n':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), unicode.Is(unicode.Mn, r):
			// Nothing to draw.
		case has(r):
			b.WriteRune(r)
		default:
			base := []rune(norm.NFD.String(string(r)))[0]
			if !has(base) {
				base = '?'
			}
			b.WriteRune(base)
		}
	}
	return b.String()
}

// date turns YYYY-MM-DD into DD/MM/YYYY.
func date(iso string) string {
	t, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return iso
	}
	return t.Format("02/01/2006")
}

// Date is a day in Europe/Rome as it is written in the documents.
func Date(t time.Time) string { return clock.InRome(t).Format("02/01/2006") }

func dateTime(t time.Time) string { return clock.InRome(t).Format("02/01/2006, 15:04") }

func institution(s School) []block {
	return []block{text(s.Name), text("Codice meccanografico: " + s.Code)}
}

// School is the institution that issues a document.
type School struct {
	Code string
	Name string
}

// AuditRow is the last row of the audit log when a document was issued.
type AuditRow struct {
	Seq  int64
	Hash []byte
}

func (a AuditRow) blocks() []block {
	return []block{
		text(fmt.Sprintf("Riga n. %d del registro, SHA-256:", a.Seq)),
		styled(fmt.Sprintf("%x", a.Hash), digest),
	}
}

// FileName is the name of a downloaded document: prefix, then name reduced to
// lower-case ASCII letters, digits and hyphens.
func FileName(prefix, name string) string {
	var b strings.Builder
	b.WriteString(prefix)
	hyphen := true
	for _, r := range norm.NFD.String(strings.ToLower(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if hyphen {
				b.WriteByte('-')
				hyphen = false
			}
			b.WriteRune(r)
		case !unicode.Is(unicode.Mn, r):
			hyphen = true
		}
	}
	return b.String() + ".pdf"
}
