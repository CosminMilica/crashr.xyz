// Package cvimport reads an uploaded CV (PDF or DOCX) into text and checks what the model sorted out of it against
// that text (docs/plans/2026-12-17-cv-import.md).
package cvimport

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

// Limits of an upload.
const (
	MaxFile  = 5 << 20
	MaxPages = 10
	MaxChars = 30_000
	// minLetters is the least a CV with text has; a scanned one reads as almost nothing.
	minLetters     = 200
	maxDocumentXML = 8 << 20
	// maxWidths is the most glyph widths read from one font.
	maxWidths = 1 << 16
	// maxSteps and maxDuration bound the work of reading a PDF: content operators and glyph widths.
	maxSteps    = 5_000_000
	maxDuration = 10 * time.Second
)

// TooLarge is the message for a file over MaxFile.
const TooLarge = "The CV must be at most 5 MB"

var (
	ErrUnsupported = errors.New("the file is not a PDF or a Word document")
	ErrNoText      = errors.New("the file has no text to read")
	ErrTooComplex  = errors.New("the file takes too long to read")
)

// Text is the CV's text, a line per line of the document, cut at MaxChars. The type is read from the bytes.
func Text(data []byte) (string, error) {
	var text string
	var err error
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		text, err = pdfText(data)
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		text, err = docxText(data)
	default:
		return "", ErrUnsupported
	}
	if err != nil {
		return "", err
	}
	letters := 0
	for _, r := range text {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	if letters < minLetters {
		return "", ErrNoText
	}
	if runes := []rune(text); len(runes) > MaxChars {
		text = string(runes[:MaxChars])
	}
	return text, nil
}

func docxText(data []byte) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", ErrUnsupported
	}
	for _, f := range archive.File {
		if f.Name == "word/document.xml" {
			part, err := f.Open()
			if err != nil {
				return "", ErrUnsupported
			}
			defer part.Close()
			return documentText(io.LimitReader(part, maxDocumentXML))
		}
	}
	return "", ErrUnsupported
}

// documentText reads the runs' text (w:t), tabs as spaces, and breaks and paragraph ends as new lines.
func documentText(r io.Reader) (string, error) {
	decoder := xml.NewDecoder(r)
	var text strings.Builder
	inRun := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", ErrUnsupported
		}
		switch t := token.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inRun = true
			case "tab":
				text.WriteByte(' ')
			case "br", "cr":
				text.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inRun = false
			case "p":
				text.WriteByte('\n')
			}
		case xml.CharData:
			if inRun {
				text.Write(t)
			}
		}
	}
	return tidy(text.String()), nil
}

func tidy(text string) string {
	lines := []string{}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// pdfText reads the text of the first MaxPages pages in drawing order, through each font's map to Unicode.
func pdfText(data []byte) (text string, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			text, err = "", ErrUnsupported
			if caught == errBudget {
				err = ErrTooComplex
			}
		}
	}()
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", ErrUnsupported
	}
	work := &budget{steps: maxSteps, deadline: time.Now().Add(maxDuration)}
	var out strings.Builder
	for i := 1; i <= min(reader.NumPage(), MaxPages); i++ {
		if page := reader.Page(i); !page.V.IsNull() && page.V.Key("Contents").Kind() != pdf.Null {
			out.WriteString(pageText(page, work))
			out.WriteByte('\n')
		}
	}
	return tidy(out.String()), nil
}

var errBudget = errors.New("cvimport: reading budget spent")

// budget is the work left to read a PDF; spend panics with errBudget once it is spent or its deadline passed.
type budget struct {
	steps    int
	deadline time.Time
}

func (b *budget) spend() {
	b.steps--
	if b.steps < 0 || (b.steps%4096 == 0 && time.Now().After(b.deadline)) {
		panic(errBudget)
	}
}

// Gaps on a line, in font sizes: a wider one is a space (a PDF from LaTeX draws no space characters, it moves the next
// word right), and a much wider one " | ", which keeps the columns of a two-column CV apart.
const (
	spaceGap  = 0.15
	columnGap = 3.0
)

// metrics are a font's glyph widths, in thousandths of the font size, by code; a composite font's codes are two bytes.
type metrics struct {
	wide     bool
	widths   map[int]float64
	fallback float64
}

// fontMetrics reads at most maxWidths widths of the font.
func fontMetrics(font pdf.Font, work *budget) metrics {
	m := metrics{widths: map[int]float64{}, fallback: 500}
	left := maxWidths
	set := func(code int, width float64) bool {
		if left == 0 {
			return false
		}
		work.spend()
		left--
		m.widths[code] = width
		return true
	}
	if font.V.Key("Subtype").Name() == "Type0" {
		m.wide = true
		cid := font.V.Key("DescendantFonts").Index(0)
		if dw := cid.Key("DW"); dw.Kind() != pdf.Null {
			m.fallback = dw.Float64()
		} else {
			m.fallback = 1000
		}
		w := cid.Key("W")
		for i := 0; i+1 < w.Len() && left > 0; {
			first, next := int(w.Index(i).Int64()), w.Index(i+1)
			if next.Kind() == pdf.Array {
				for j := 0; j < next.Len() && set(first+j, next.Index(j).Float64()); j++ {
				}
				i += 2
				continue
			}
			if i+2 >= w.Len() {
				break
			}
			width := w.Index(i + 2).Float64()
			for c, last := first, min(int(next.Int64()), first+0xFFFF); c <= last && set(c, width); c++ {
			}
			i += 3
		}
		return m
	}
	first, widths := int(font.V.Key("FirstChar").Int64()), font.V.Key("Widths")
	for i := 0; i < widths.Len() && set(first+i, widths.Index(i).Float64()); i++ {
	}
	return m
}

// advance is how far raw moves the pen, in thousandths of the font size, and how many glyphs it has.
func (m metrics) advance(raw string) (float64, int) {
	step := 1
	if m.wide {
		step = 2
	}
	total, glyphs := 0.0, 0
	for i := 0; i+step <= len(raw); i += step {
		code := int(raw[i])
		if m.wide {
			code = code<<8 | int(raw[i+1])
		}
		w, ok := m.widths[code]
		if !ok {
			w = m.fallback
		}
		total += w
		glyphs++
	}
	return total, glyphs
}

// pageText follows the pen across the page: text drawn at another height starts a line, and on the same height a gap
// between where the last glyph ended and where the next one starts is a space or a column break. T*, ' and " start a
// line too. Rotated text is read as if it were not.
func pageText(page pdf.Page, work *budget) string {
	type font struct {
		enc     pdf.TextEncoding
		metrics metrics
	}
	plain := metrics{widths: map[int]float64{}, fallback: 500}
	fonts := map[string]font{}
	for _, name := range page.Fonts() {
		f := page.Font(name)
		fonts[name] = font{f.Encoder(), fontMetrics(f, work)}
	}
	var out strings.Builder
	last := '\n'
	write := func(text string) {
		if text != "" {
			out.WriteString(text)
			last, _ = utf8.DecodeLastRuneInString(text)
		}
	}
	line := func() {
		if last != '\n' {
			write("\n")
		}
	}
	current := font{metrics: plain}
	size, charSpace, wordSpace, leading := 1.0, 0.0, 0.0, 0.0
	// The text matrix: its origin on the page and its scales; the line's start and the pen in text space from it.
	originX, originY, scaleX, scaleY := 0.0, 0.0, 1.0, 1.0
	lineX, lineY, penX := 0.0, 0.0, 0.0
	// Where the last glyph ended on the page.
	endX, endY := 0.0, math.NaN()
	show := func(raw string) {
		x, y := originX+penX*scaleX, originY+lineY*scaleY
		unit := math.Abs(scaleX) * size
		switch gap := (x - endX) / unit; {
		case math.IsNaN(endY):
		case math.Abs(y-endY) > 0.5*math.Abs(scaleY)*size:
			line()
		case gap > columnGap && last != '\n':
			write(" | ")
		case gap > spaceGap && last != ' ' && last != '\n':
			write(" ")
		}
		text := raw
		if current.enc != nil {
			text = current.enc.Decode(raw)
		}
		width, glyphs := current.metrics.advance(raw)
		penX += width/1000*size + charSpace*float64(glyphs) + wordSpace*float64(strings.Count(raw, " "))
		endX, endY = originX+penX*scaleX, y
		write(text)
	}
	nextLine := func() {
		line()
		lineY -= leading
		penX = lineX
	}
	pdf.Interpret(page.V.Key("Contents"), func(stk *pdf.Stack, op string) {
		work.spend()
		args := make([]pdf.Value, stk.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		switch {
		case op == "BT":
			originX, originY, scaleX, scaleY, lineX, lineY, penX = 0, 0, 1, 1, 0, 0, 0
		case op == "T*":
			nextLine()
		case op == "Tf" && len(args) == 2:
			current = fonts[args[0].Name()]
			if current.metrics.widths == nil {
				current.metrics = plain
			}
			size = math.Max(math.Abs(args[1].Float64()), 1)
		case op == "Tc" && len(args) == 1:
			charSpace = args[0].Float64()
		case op == "Tw" && len(args) == 1:
			wordSpace = args[0].Float64()
		case op == "TL" && len(args) == 1:
			leading = args[0].Float64()
		case (op == "Td" || op == "TD") && len(args) == 2:
			if op == "TD" {
				leading = -args[1].Float64()
			}
			lineX += args[0].Float64()
			lineY += args[1].Float64()
			penX = lineX
		case op == "Tm" && len(args) == 6:
			scaleX, scaleY = cmp.Or(args[0].Float64(), 1), cmp.Or(args[3].Float64(), 1)
			originX, originY, lineX, lineY, penX = args[4].Float64(), args[5].Float64(), 0, 0, 0
		case op == "Tj" && len(args) == 1:
			show(args[0].RawString())
		case (op == "'" || op == "\"") && len(args) >= 1:
			if op == "\"" && len(args) == 3 {
				wordSpace, charSpace = args[0].Float64(), args[1].Float64()
			}
			nextLine()
			show(args[len(args)-1].RawString())
		case op == "TJ" && len(args) == 1:
			for i := 0; i < args[0].Len(); i++ {
				switch item := args[0].Index(i); item.Kind() {
				case pdf.String:
					show(item.RawString())
				case pdf.Integer, pdf.Real:
					penX -= item.Float64() / 1000 * size
				}
			}
		}
	})
	return out.String()
}

// Describe is the message the person reads for an error of Text.
func Describe(err error) string {
	switch {
	case errors.Is(err, ErrNoText):
		return "The file has no text crashr can read, as with a scanned CV: upload a PDF exported from an editor, or a DOCX"
	}
	return "Upload the CV as a PDF or a DOCX"
}
