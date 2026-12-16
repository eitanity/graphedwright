package svg

import gw "code.eitanity.com/graphedwright"

// An edge's label may hold icons: a token at the start of a value its
// format draws, or of a line within one (gw.IconAt). SVG draws no image
// within a text, nor can the renderer measure one, so a label with any
// icon is written from its left: each line from the label's left, its
// estimated widest line placed by the anchor, an icon where its line's
// characters before it end by the estimate, and the text after an icon
// in a tspan of its own its room on, so that an icon lies one space
// from the text it goes before, whatever the font.

// The runs of a label: text, an icon, a line break, the end.
const (
	runEnd = iota
	runText
	runIcon
	runBreak
)

// The pieces of a label format's part an iconRuns walks, in order, and
// the step to the next part.
const (
	pieceBefore = iota
	pieceValue
	pieceAfter
	pieceNext
)

// iconRuns walks the runs of the label a format draws: the text of a
// part up to a break or an icon, as a string from the format or as T
// from the label or a value.
type iconRuns[T gw.Chars] struct {
	format        string
	label         T
	attrs         gw.AttrList
	before, after string
	value         T
	piece, at     int // the part's piece being walked, and where in it
	more, cr      bool
}

func newIconRuns[T gw.Chars](format string, label T, attrs gw.AttrList) iconRuns[T] {
	return iconRuns[T]{format: format, label: label, attrs: attrs, piece: pieceNext, more: true}
}

// next is the next run: its kind, and its text, from the format's own
// text in s or from a value in v, or its icon's name in v.
func (w *iconRuns[T]) next() (kind int, s string, v T) {
	// bound: the format's parts and their pieces, a run returned from each
	for {
		switch w.piece {
		case pieceNext:
			if !w.more {
				return runEnd, "", v
			}
			w.before, w.value, w.after, w.format = gw.NextLabelPart(w.format, w.label, w.attrs)
			w.more, w.piece, w.at = w.format != "", pieceBefore, 0
			continue
		case pieceValue:
			kind, v = w.valueRun()
		default:
			kind, s = w.textRun()
		}
		if kind != runEnd {
			return kind, s, v
		}
	}
}

// valueRun is the next run of the part's value, runEnd when there is
// none here: its end, which steps to the format's text after it, or the
// line feed of a CRLF.
func (w *iconRuns[T]) valueRun() (int, T) {
	if w.at >= len(w.value) {
		w.piece, w.at = pieceAfter, 0
		return runEnd, w.value[:0]
	}
	if name, n := gw.IconAt(w.value, w.at); n > 0 {
		w.at, w.cr = w.at+n, false
		return runIcon, name
	}
	from := w.at
	var kind int
	kind, w.at, w.cr = stepRun(w.value, w.at, w.cr)
	return kind, w.value[from:w.at]
}

// textRun is the next run of the format's own text before or after the
// part's value, runEnd when there is none here.
func (w *iconRuns[T]) textRun() (int, string) {
	s := w.before
	if w.piece == pieceAfter {
		s = w.after
	}
	if w.at >= len(s) {
		w.piece, w.at = w.piece+1, 0
		return runEnd, ""
	}
	from := w.at
	var kind int
	kind, w.at, w.cr = stepRun(s, w.at, w.cr)
	return kind, s[from:w.at]
}

// stepRun steps over the run of s at i: a line break, the line feed of a
// CRLF whose return was the break (runEnd, nothing to return), or text
// up to the next break; cr is whether the byte before was a return.
func stepRun[S gw.Chars](s S, i int, cr bool) (kind, end int, wasCR bool) {
	switch c := s[i]; {
	case c == '\n' && cr:
		return runEnd, i + 1, false
	case c == '\n' || c == '\r':
		return runBreak, i + 1, c == '\r'
	}
	// bound: the rest of s
	for end = i; end < len(s) && s[end] != '\n' && s[end] != '\r'; end++ {
	}
	return runText, end, false
}

// hasIcon reports whether the label a format draws holds an icon.
func hasIcon[T gw.Chars](format string, label T, attrs gw.AttrList) bool {
	w := newIconRuns(format, label, attrs)
	// bound: the label's runs
	for {
		switch kind, _, _ := w.next(); kind {
		case runIcon:
			return true
		case runEnd:
			return false
		}
	}
}

// textRunes writes s as text when o is given, but for the characters the
// document refuses, and is its number of characters.
func textRunes[S gw.Chars](o *out, s S) int {
	n := 0
	// bound: the run
	for i := 0; i < len(s); i++ {
		c := s[i]
		if nonchar(s, i) {
			n++
			i += 2
			continue
		}
		if c&0xC0 != 0x80 {
			n++
		}
		if o != nil {
			o.TextByte(c)
		}
	}
	return n
}

// iconLabel writes the label a format draws, holding icons, with its
// text at (x, y) by the anchor, turned about that point when the
// renderer turns texts: its text, each line LabelLine below the one
// before and each run after an icon a tspan of its own, then its icons.
func iconLabel[T gw.Chars](r *Renderer, kinds *gw.Kinds, class, format string, label T, attrs gw.AttrList, x, y float64, anchor string, opts Options) {
	if r.expand {
		return
	}
	o := r.o
	widest, _, _ := gw.IconLabelLines(format, label, attrs)
	left := x
	switch anchor {
	case anchorMiddle:
		left = x - float64(float64(widest)*opts.CharWidth/2)
	case anchorEnd:
		left = x - float64(float64(widest)*opts.CharWidth)
	}
	o.Str(`<text class="`)
	o.Str(class)
	o.Byte('"')
	o.NumAttr("x", left)
	o.NumAttr("y", y)
	o.Str(` text-anchor="start"`)
	r.turnAbout(x, y)
	o.Byte('>')
	iconSpans(o, newIconRuns(format, label, attrs), left, y, opts.CharWidth)
	o.Str(`</text>`)
	w := newIconRuns(format, label, attrs)
	line, col := 0, 0
	// bound: the label's runs
	for kind, s, v := w.next(); kind != runEnd; kind, s, v = w.next() {
		switch kind {
		case runBreak:
			line, col = line+1, 0
		case runIcon:
			icon(r, kinds, v, "", left+float64(float64(col)*opts.CharWidth), y+float64(float64(line)*gw.LabelLine), x, y, opts.IDPrefix)
			col += gw.IconRunes
		default:
			col += textRunes(nil, s) + textRunes(nil, v)
		}
	}
}

// iconSpans writes the text of a label holding icons as tspans from
// (left, y): one for each run of text on a line between its start, its
// icons and its end, at the column it starts at, cw apart.
func iconSpans[T gw.Chars](o *out, w iconRuns[T], left, y, cw float64) {
	line, col, open := 0, 0, false
	// bound: the label's runs
	for kind, s, v := w.next(); kind != runEnd; kind, s, v = w.next() {
		if kind != runText {
			if open {
				o.Str(`</tspan>`)
				open = false
			}
			if kind == runBreak {
				line, col = line+1, 0
			} else {
				col += gw.IconRunes
			}
			continue
		}
		if !open {
			o.Str(`<tspan`)
			o.NumAttr("x", left+float64(float64(col)*cw))
			o.NumAttr("y", y+float64(float64(line)*gw.LabelLine))
			o.Byte('>')
			open = true
		}
		col += textRunes(o, s) + textRunes(o, v)
	}
	if open {
		o.Str(`</tspan>`)
	}
}

// turnAbout writes the transform that turns a text, or an icon, about
// the point, when the renderer turns texts.
func (r *Renderer) turnAbout(x, y float64) {
	if !r.turn {
		return
	}
	r.o.Str(` transform="rotate(-90 `)
	r.o.Point(x, y)
	r.o.Str(`)"`)
}
