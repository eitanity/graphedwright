package svg

import (
	"math"

	gw "code.eitanity.com/graphedwright"
)

// A vertex's annotation is drawn under its label: on one line cut at
// the label's width, or, for a kind that keeps more lines for it
// (gw.VertexKindView.NoteLines), wrapped at spaces to that width and
// cut at the end of its last line. The icon it names follows the
// label's last line, the two centred together.

// flagClass is the class of the icon an annotation names, after the
// icon's own.
const flagClass = "flag"

// wrapNote copies a vertex's annotation into the wrapped buffer, each
// line broken at its last space before it passes the characters width
// holds, when the vertex's kind keeps more than one line for it; it is
// the lines the annotation is drawn on, at most the kind's, or 0 for an
// annotation drawn as it is.
func (r *Renderer) wrapNote(kind gw.VertexKindView, text string, width float64, opts Options) int {
	keep := kind.NoteLines()
	if keep < 2 || text == "" || width <= 0 {
		return 0
	}
	r.noteRoom(len(text))
	r.wrapped = r.wrapped[:len(text)]
	copy(r.wrapped, text)
	// A width of more characters than the annotation has bytes holds
	// every line as it is; one of none breaks none.
	if n := width / opts.CharWidth; n >= 1 && n < float64(len(text)) {
		wrap(r.wrapped, int(n))
	}
	_, lines := gw.LabelLines("", r.wrapped, gw.AttrList{})
	return min(lines, keep)
}

// wrap breaks each line of b at its last space before it passes fit
// characters, in place; a line with no such space is left whole.
func wrap(b []byte, fit int) {
	count, after, space := 0, 0, -1
	// bound: the annotation's bytes
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '\n' || c == '\r':
			count, space = 0, -1
			continue
		case c&0xC0 == 0x80:
			continue
		}
		count++
		after++
		if c == ' ' {
			space, after = i, 0
		}
		if count > fit && space >= 0 && space < i {
			b[space] = '\n'
			count, space = after, -1
		}
	}
}

// noteText writes a vertex's annotation anchored at (x, y), its first
// line's baseline: as wrapped (wrapNote) on at most its kind's lines
// when lines is not 0, else as it is, cut at width.
func (r *Renderer) noteText(kind gw.VertexKindView, text string, x, y, width float64, lines int, anchor string, opts Options) {
	if lines == 0 {
		r.labelAt("annotation", text, x, y, width, anchor, opts)
		return
	}
	r.lines = kind.NoteLines()
	formatted(r, "annotation", "", r.wrapped, gw.AttrList{}, x, y, width, anchor, opts)
	r.lines = 0
}

// annotation writes a vertex's annotation under its label, its first
// line's baseline at y (noteText), anchored as the label is. Under a shape without a label, the
// icon it names starts its first line, the two centred together, or is
// centred alone on the label's baseline ly when it has no text.
func (r *Renderer) annotation(d *gw.Document, kind gw.VertexKindView, note Annotation, x, y, ly, width float64, lines int, none bool, anchor string, opts Options) {
	if !none || iconIndex(d.Kinds(), note.Icon) < 0 {
		if note.Text != "" {
			r.noteText(kind, note.Text, x, y, width, lines, anchor, opts)
		}
		return
	}
	if note.Text == "" {
		r.flag(d.Kinds(), note.Icon, x-IconSize/2, ly, opts)
		return
	}
	room := float64(gw.IconRunes * opts.CharWidth)
	first := float64(float64(writeLine(r, "", note.Text, gw.AttrList{}, 0, 0, false)) * opts.CharWidth)
	r.flag(d.Kinds(), note.Icon, x-float64((room+first)/2), y, opts)
	r.noteText(kind, note.Text, x+float64(room/2), y, width, lines, anchor, opts)
}

// markedLabel writes a vertex's label as its kind's format draws it at
// (x, y), with the anchor, cut at width when that is positive; and
// after its last line the icon its annotation names, if the schema
// declares it, which takes gw.IconRunes characters of the width, a
// centred label centred with it.
func (r *Renderer) markedLabel(d *gw.Document, v gw.VertexView, kind gw.VertexKindView, note Annotation, x, y, width float64, anchor string, opts Options) {
	format, label := kind.LabelFormat(), r.vertexLabel(v)
	if note.Icon == "" || iconIndex(d.Kinds(), note.Icon) < 0 {
		formatted(r, "label", format, label, v.Attrs(), x, y, width, anchor, opts)
		return
	}
	room := float64(gw.IconRunes * opts.CharWidth)
	if width > 0 {
		width = math.Max(width-room, 1)
	}
	if anchor == anchorMiddle {
		x -= float64(room / 2)
	}
	formatted(r, "label", format, label, v.Attrs(), x, y, width, anchor, opts)
	// The icon goes where the last line ends, as drawn: cut to the
	// width, by the estimate.
	_, lines := gw.LabelLines(format, label, v.Attrs())
	n := float64(writeLine(r, format, label, v.Attrs(), lines-1, 0, false))
	if fit := math.Floor(width / opts.CharWidth); width > 0 && n > fit {
		n = fit
	}
	end := x + float64(n*opts.CharWidth)
	if anchor == anchorMiddle {
		end = x + float64(float64(n*opts.CharWidth)/2)
	}
	r.flag(d.Kinds(), note.Icon, end+room-IconSize, y+gw.MoreLines(lines), opts)
}

// flag writes the icon an annotation names at x on the baseline y, but
// in the overlay, which draws only cut texts.
func (r *Renderer) flag(kinds *gw.Kinds, name string, x, y float64, opts Options) {
	if !r.expand {
		icon(r, kinds, name, flagClass, x, y, x, y, opts.IDPrefix)
	}
}
