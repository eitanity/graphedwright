package chart

// A plot's series are named by a legend, whose keys show each as it is
// drawn, or beside the ends of their lines.

// nameGap is the room between a line's end and its name.
const nameGap = 6

// legend writes the plot's legend: a key and a name for each series.
func (r *Renderer) legend(p *Plot, f *plotFrame) {
	r.o.Str(`<g class="legend">`)
	x := f.x.a
	for k := range p.Series {
		x = r.key(x, 14, k, &p.Series[k])
	}
	r.o.Str("</g>")
}

// key writes a legend's entry for series k at x, y: a line, a dot or
// both, as the series is drawn, and its name, and returns where the next
// goes.
func (r *Renderer) key(x, y float64, k int, s *Series) float64 {
	o := r.o
	w := 24.0
	if s.Draw == Points {
		w = 10
	}
	o.Str(`<g class="key `)
	r.seriesClass(k)
	o.Str(`">`)
	if s.Draw != Points {
		r.line("line", x, y-4, x+w, y-4)
	}
	if s.Draw != Line {
		o.Str(`<circle class="point"`)
		o.NumAttr("cx", x+float64(w/2))
		o.NumAttr("cy", y-4)
		o.Str(` r="`)
		o.Int(pointR)
		o.Str(`"/>`)
	}
	o.Str("</g>")
	r.label(x+w+4, y, "start", "legend-label", s.Name, markChars)
	return x + w + 4 + width(min(runes(s.Name), markChars)) + 16
}

// endRoom is the room the series's names take past the area's right.
func endRoom(p *Plot) float64 {
	n := 0
	for k := range p.Series {
		n = max(n, min(runes(p.Series[k].Name), markChars))
	}
	return nameGap + float64(width(n)) + 2
}

// endName is where series s's name starts beside its last point, the
// box it takes, and whether that point is in the area.
func (f *plotFrame) endName(p *Plot, s *Series) (point, box, bool) {
	// bound: the series's points
	for i := len(s.X) - 1; i >= 0; i-- {
		if !kept(p, s, i) {
			continue
		}
		q := f.where(s.X[i], s.Y[i])
		at := point{q.x + nameGap, q.y + 4}
		return at, labelBox(at.x, at.y, false, min(runes(s.Name), markChars)), f.area().holds(q.x, q.y)
	}
	return point{}, box{}, false
}

// endsClear reports whether every series's name can go beside its end:
// on the chart, and crossing no line, dot, reference line or other name.
func (r *Renderer) endsClear(p *Plot, f *plotFrame) bool {
	r.boxes = r.boxes[:0]
	for k := range p.Series {
		_, b, ok := f.endName(p, &p.Series[k])
		if !ok || b.x1 > Width || refCrosses(p, f, b) {
			return false
		}
		for _, q := range r.boxes {
			if overlaps(b, q) {
				return false
			}
		}
		for j := range p.Series {
			if seriesCrosses(p, f, &p.Series[j], b) {
				return false
			}
		}
		r.taken(b)
	}
	return true
}

// endNames writes each series's name beside its end.
func (r *Renderer) endNames(p *Plot, f *plotFrame) {
	r.o.Str(`<g class="names">`)
	for k := range p.Series {
		s := &p.Series[k]
		at, b, _ := f.endName(p, s)
		r.label(at.x, at.y, "start", "series-name", s.Name, markChars)
		r.taken(b)
	}
	r.o.Str("</g>")
}

// taken keeps box b as one a later label must not cross. The series, the
// marks and the reference lines are together within the capacity the
// boxes were made for (checkPlot).
func (r *Renderer) taken(b box) {
	n := len(r.boxes)
	r.boxes = r.boxes[:n+1]
	r.boxes[n] = b
}
