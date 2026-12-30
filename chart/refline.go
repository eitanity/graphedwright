package chart

// RefLine is a line across a plot at a value of one of its axes: a
// limit, a budget, a mean. It lies at a value of Y, or with OnX at one
// of X, and its Label is written along it.
type RefLine struct {
	OnX   bool
	At    float64
	Label string
}

// A reference line's label is tried at a number of places along the
// line, on either side of it.
const refPlaces = 9

// refAt is where reference line l is drawn on its axis, and whether it
// is: inside the range, and on a log axis above 0.
func (f *plotFrame) refAt(l *RefLine) (float64, bool) {
	if l.OnX {
		return f.x.at(l.At), f.x.holds(l.At)
	}
	return f.y.at(l.At), f.y.holds(l.At)
}

// refEnds is the line at place c, across the area or up it.
func (f *plotFrame) refEnds(l *RefLine, c float64) box {
	if l.OnX {
		return box{c, f.top, c, f.bottom}
	}
	return box{f.x.a, c, f.x.b, c}
}

// refLines writes the reference lines, each titled with its label and
// its value.
func (r *Renderer) refLines(p *Plot, f *plotFrame) {
	if len(p.RefLines) == 0 {
		return
	}
	o := r.o
	o.Str(`<g class="refs">`)
	for i := range p.RefLines {
		l := &p.RefLines[i]
		c, ok := f.refAt(l)
		if !ok {
			continue
		}
		format := p.Y.Format
		if l.OnX {
			format = p.X.Format
			o.Str(`<line class="ref x"`)
		} else {
			o.Str(`<line class="ref y"`)
		}
		e := f.refEnds(l, c)
		o.NumAttr("x1", e.x0)
		o.NumAttr("y1", e.y0)
		o.NumAttr("x2", e.x1)
		o.NumAttr("y2", e.y1)
		o.Byte('>')
		r.titleOpen()
		if l.Label != "" {
			o.Text(l.Label)
			o.Str(": ")
		}
		r.value(l.At, format)
		r.titleClose()
		o.Str("</line>")
	}
	o.Str("</g>")
}

// refLabels writes the reference lines' labels.
func (r *Renderer) refLabels(p *Plot, f *plotFrame) {
	if len(p.RefLines) == 0 {
		return
	}
	r.o.Str(`<g class="ref-labels">`)
	for i := range p.RefLines {
		l := &p.RefLines[i]
		c, ok := f.refAt(l)
		if !ok || l.Label == "" {
			continue
		}
		at := r.placeRef(p, f, l, c)
		r.label(at.dx, at.dy, at.anchor(), "ref-label", l.Label, markChars)
		r.taken(labelBox(at.dx, at.dy, at.end, min(runes(l.Label), markChars)))
	}
	r.o.Str("</g>")
}

// placeRef is where the label of reference line l, drawn at c, goes: the
// first of its places that is clear, else the first inside the area.
func (r *Renderer) placeRef(p *Plot, f *plotFrame, l *RefLine, c float64) spot {
	n := min(runes(l.Label), markChars)
	first, found := f.refSpot(l, c, n, 0), false
	// bound: the places along the line, on both sides
	for i := range 2 * refPlaces {
		s := f.refSpot(l, c, n, i)
		b := labelBox(s.dx, s.dy, s.end, n)
		if r.clear(p, f, b) {
			return s
		}
		if !found && f.surrounds(b) {
			first, found = s, true
		}
	}
	return first
}

// refSpot is place i for a label of n characters on reference line l at
// c: above a line across, from its right end, and beside a line up, from
// its top; and by turns on the other side.
func (f *plotFrame) refSpot(l *RefLine, c float64, n, i int) spot {
	t := float64(i/2) / (refPlaces - 1)
	if l.OnX {
		y := f.top + labelAscent + 2 + float64(t*(f.bottom-f.top-labelAscent-labelDescent-4))
		if i%2 == 0 {
			return spot{c + 5, y, false}
		}
		return spot{c - 5, y, true}
	}
	x := f.x.b - 4 - float64(t*(f.x.span()-width(n)-10))
	if i%2 == 0 {
		return spot{x, c - 4, true}
	}
	return spot{x, c + labelAscent + 3, true}
}

// surrounds reports whether box b lies inside the plot's area.
func (f *plotFrame) surrounds(b box) bool {
	return b.x0 >= f.x.a && b.x1 <= f.x.b && b.y0 >= f.top && b.y1 <= f.bottom
}

// refCrosses reports whether a reference line crosses box b.
func refCrosses(p *Plot, f *plotFrame, b box) bool {
	for i := range p.RefLines {
		c, ok := f.refAt(&p.RefLines[i])
		if !ok {
			continue
		}
		if e := f.refEnds(&p.RefLines[i], c); crosses(e.x0, e.y0, e.x1, e.y1, b) {
			return true
		}
	}
	return false
}
