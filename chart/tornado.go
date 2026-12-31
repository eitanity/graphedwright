package chart

import (
	"io"
	"unicode/utf8"
)

// TornadoRow is one input's row of a tornado: the outcome at its low
// setting and at its high, and what the settings were.
type TornadoRow struct {
	Label     string
	Low, High float64
	LowSet    string
	HighSet   string
}

// Tornado is a row for each input: a bar from the base to its outcome
// at the low setting and one to its outcome at the high, the rows
// sorted by how far apart the two are, the widest at the top, with a
// line at the base. A row's label is drawn whole: the labels' column is
// as wide as the longest, up to 35% of the chart's width; where one is
// longer it is widened until each takes two lines at most, leaving the
// bars tornadoLeast, and one that takes more even then has them. LowName and HighName name the two in the legend and
// head their columns in the table, Header the rows'.
type Tornado struct {
	Title, Desc string
	Header      string
	Base        float64
	BaseLabel   string
	LowName     string
	HighName    string
	Format      Format
	Rows        []TornadoRow
}

// A tornado's rows: a bar's height, the gap between rows, the height of
// each line of a label of several, and the least width the bars keep
// when the labels' column is widened.
const (
	tornadoBar   = 14.0
	tornadoGap   = 8.0
	tornadoLine  = 13.0
	tornadoLeast = 120.0
)

// tornadoFrame is where a tornado is drawn.
type tornadoFrame struct {
	top, left float64 // the first row's top; the labels' right edge
	labelN    int     // the characters of a line of a label
	rows      float64 // the rows' height together
	x         scale
}

// Tornado draws tornado t to w.
func (r *Renderer) Tornado(w io.Writer, t Tornado) error {
	f, err := r.tornadoFrame(&t)
	if err != nil {
		return err
	}
	n := len(t.Rows)
	height := f.top + f.rows + 4
	r.begin(w, "tornado", height, t.Title, t.Desc)
	o := r.o
	if t.LowName != "" || t.HighName != "" {
		o.Str(`<g class="legend">`)
		x := r.swatch(f.left, 15, -1, "low", t.LowName)
		r.swatch(x, 15, -1, "high", t.HighName)
		o.Str("</g>")
	}
	base := f.x.at(t.Base)
	o.Str(`<g class="axes">`)
	r.line("base", base, f.top-4, base, height-2)
	if t.BaseLabel != "" {
		r.label(base, f.top-8, "middle", "base-label", t.BaseLabel, 40)
	}
	o.Str("</g>")
	y := f.top
	for i := range n {
		y += r.tornadoRow(&t, &f, i, base, y)
	}
	return r.end()
}

// checkTornado refuses a tornado past the capacities, of no rows, or of
// values that are not finite.
func (r *Renderer) checkTornado(t *Tornado) error {
	if len(t.Rows) > r.caps.Rows {
		return capErr("rows", len(t.Rows), r.caps.Rows)
	}
	if len(t.Rows) == 0 {
		return ErrEmpty
	}
	if err := checkValue("base", -1, t.Base); err != nil {
		return err
	}
	var x text
	x.add(t.Title)
	x.add(t.Desc)
	x.add(t.Header)
	x.add(t.BaseLabel)
	x.add(t.LowName)
	x.add(t.HighName)
	x.add(t.Format.Prefix)
	x.add(t.Format.Suffix)
	for i := range t.Rows {
		row := &t.Rows[i]
		if checkValue("row", i, row.Low) != nil || checkValue("row", i, row.High) != nil {
			return refuse("row", i, "not a finite value within 1e30")
		}
		x.add(row.Label)
		x.add(row.LowSet)
		x.add(row.HighSet)
	}
	return r.checkText(x)
}

// tornadoFrame checks t, sorts its rows and finds its frame.
func (r *Renderer) tornadoFrame(t *Tornado) (tornadoFrame, error) {
	if err := r.checkTornado(t); err != nil {
		return tornadoFrame{}, err
	}
	lo, hi, longest, wide := t.Base, t.Base, 0, 0
	for i := range t.Rows {
		row := &t.Rows[i]
		r.order[i], r.keys[i] = int32(i), abs(row.High-row.Low) //nolint:gosec // bounded by the capacity
		lo, hi = min(lo, row.Low, row.High), max(hi, row.Low, row.High)
		longest = max(longest, runes(row.Label))
		wide = max(wide, r.valueWidth(row.Low, t.Format), r.valueWidth(row.High, t.Format))
	}
	r.sortRows(len(t.Rows))
	f := tornadoFrame{top: 24}
	if t.LowName != "" || t.HighName != "" {
		f.top += legendRoom
	}
	room := float64(width(wide) + 6)
	f.left, f.labelN = width(longest)+12, longest
	if f.left > Width*0.35 {
		f.left, f.labelN = Width*0.35, chars(Width*0.35-12)
		f.widen(t, Width-2*room-tornadoLeast)
	}
	for i := range t.Rows {
		f.rows += rowHeight(lines(t.Rows[i].Label, f.labelN))
	}
	if hi <= lo {
		hi = lo + 1
	}
	f.x = scale{lo: lo, hi: hi, a: f.left + room, b: Width - room}
	return f, nil
}

// widen makes the labels' column as wide as gives each label two lines
// at most, or most where none does, and no narrower than it is.
func (f *tornadoFrame) widen(t *Tornado, most float64) {
	// bound: the characters across the chart
	for !twoLines(t, f.labelN) && width(f.labelN+1)+12 <= most {
		f.labelN++
		f.left = width(f.labelN) + 12
	}
}

// twoLines reports whether every row's label takes two lines of n
// characters at most.
func twoLines(t *Tornado, n int) bool {
	for i := range t.Rows {
		if lines(t.Rows[i].Label, n) > 2 {
			return false
		}
	}
	return true
}

// lines is how many lines of n characters s takes, one at least.
func lines(s string, n int) int {
	k := 1
	// bound: the characters of s
	for _, s = firstLine(s, n); s != ""; _, s = firstLine(s, n) {
		k++
	}
	return k
}

// firstLine is the first line of s wrapped at spaces to n characters,
// a word longer than a line broken, and the rest of s after it.
func firstLine(s string, n int) (line, rest string) {
	i, k, space := 0, 0, -1
	// bound: the bytes of s
	for i < len(s) && k < max(n, 1) {
		if s[i] == ' ' {
			space = i
		}
		_, w := utf8.DecodeRuneInString(s[i:])
		i += w
		k++
	}
	switch {
	case i == len(s):
		return s, ""
	case s[i] == ' ':
		space = i
	case space <= 0:
		return s[:i], s[i:]
	}
	return s[:space], s[space+1:]
}

// rowHeight is the height of a row whose label has k lines, with the gap
// after it.
func rowHeight(k int) float64 {
	return max(tornadoBar, float64(float64(k)*tornadoLine)) + tornadoGap
}

// labelLines writes a row's label right-aligned at x, its k lines, more
// than one, centred on the row's middle y.
func (r *Renderer) labelLines(x, y float64, s string, n, k int) {
	r.textOpen(x, y, "end", "row-label")
	at := y + 4 - float64(float64(k-1)*tornadoLine/2)
	// bound: k lines
	for range k {
		var line string
		line, s = firstLine(s, n)
		r.o.Str("<tspan")
		r.o.NumAttr("x", x)
		r.o.NumAttr("y", at)
		r.o.Byte('>')
		r.o.Text(line)
		r.o.Str("</tspan>")
		at += tornadoLine
	}
	r.textClose()
}

// tornadoRow writes drawn row i with its top at y: its label, its two
// bars and their values at their ends, in the row's middle. It returns
// the row's height.
func (r *Renderer) tornadoRow(t *Tornado, f *tornadoFrame, i int, base, y float64) float64 {
	o := r.o
	row := &t.Rows[r.order[i]]
	k := lines(row.Label, f.labelN)
	high := rowHeight(k)
	y += float64((high - tornadoGap - tornadoBar) / 2)
	o.Str(`<g class="row" data-i="`)
	o.Int(int(r.order[i]))
	o.Str(`">`)
	if k > 1 {
		r.labelLines(f.left-8, y+tornadoBar/2, row.Label, f.labelN, k)
	} else {
		r.label(f.left-8, y+tornadoBar/2+4, "end", "row-label", row.Label, f.labelN)
	}
	r.tornadoBar(t, f, row.Label, "low", "value low", row.Low, row.LowSet, base, y)
	r.tornadoBar(t, f, row.Label, "high", "value high", row.High, row.HighSet, base, y)
	o.Str("</g>")
	return high
}

// tornadoBar writes one end's bar from the base to v, of the class
// given, and its value of valueClass, titled with the row, the setting and the value, and the value
// at its end.
func (r *Renderer) tornadoBar(t *Tornado, f *tornadoFrame, label, class, valueClass string, v float64, set string, base, y float64) {
	o := r.o
	x := f.x.at(v)
	o.Str(`<rect class="bar `)
	o.Str(class)
	r.rectRest(min(base, x), y, abs(x-base), tornadoBar, true)
	o.Text(label)
	if set != "" {
		o.Str(", ")
		o.Text(set)
	}
	o.Str(": ")
	r.value(v, t.Format)
	r.rectClose()
	if v < t.Base {
		r.textOpen(x-3, y+tornadoBar-3, "end", valueClass)
	} else {
		r.textOpen(x+3, y+tornadoBar-3, "start", valueClass)
	}
	r.value(v, t.Format)
	r.textClose()
}
