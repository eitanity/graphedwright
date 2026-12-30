package chart

import (
	"io"
	"strconv"
)

// Draw is how a plot's series is drawn.
type Draw uint8

// The ways a series is drawn.
const (
	Line       Draw = iota // a line through its points, hit by a strip at each
	Points                 // a dot at each point
	LinePoints             // a line, and a dot at each point
)

// Series is one of a plot's series: a point for each X and Y, and when
// Lo and Hi are given, as long, a band from Lo to Hi at each X drawn
// under it.
type Series struct {
	Name string
	X, Y []float64
	Lo   []float64
	Hi   []float64
	Draw Draw
}

// Mark is a point labelled on a plot: a level, a threshold.
type Mark struct {
	X, Y  float64
	Label string
}

// Plot is series of points on two axes, with marks. It draws an
// exceedance curve (both axes Log, the band the host's error), a
// scatter (Points) or a line of two figures, and a fan over periods (a
// Line with its band, and Points for the exact points). LoLabel and
// HiLabel head the band's columns in its table. RefLines are drawn
// across it. More than one series are named by a legend, or with
// EndNames beside the ends of their lines, unless the names would
// overlap or cross a line there. With a range fixed inside the values,
// what is drawn is cut at its edge, and the table still lists them all.
type Plot struct {
	Title, Desc      string
	X, Y             Axis
	Series           []Series
	Marks            []Mark
	LoLabel, HiLabel string
	RefLines         []RefLine
	EndNames         bool
}

// The plot's frame: its height and the room kept around the area the
// points are drawn in.
const (
	plotHeight = 260
	plotTop    = 12
	plotBottom = 36
	plotRight  = 16
	legendRoom = 20
	tickDrop   = 17 // an x tick's baseline below the area, clear of the least y tick's text
	pointR     = 4
)

// plotFrame is where a plot is drawn: its scales, the formats of their
// ticks and the area's edges.
type plotFrame struct {
	x, y        scale
	xf, yf      Format
	top, bottom float64 // the area's top and bottom
	named       bool    // the series are named beside their ends
}

// Plot draws plot p to w.
func (r *Renderer) Plot(w io.Writer, p Plot) error {
	f, err := r.plotFrame(&p)
	if err != nil {
		return err
	}
	r.begin(w, "plot", plotHeight, p.Title, p.Desc)
	r.axes(&p.X, &p.Y, &f)
	r.refLines(&p, &f)
	for k := range p.Series {
		r.plotSeries(&p, &f, k)
	}
	r.boxes = r.boxes[:0]
	if f.named {
		r.endNames(&p, &f)
	}
	r.refLabels(&p, &f)
	r.plotMarks(&p, &f)
	if len(p.Series) > 1 && !f.named {
		r.legend(&p, &f)
	}
	r.plotHits(&p, &f)
	return r.end()
}

// checkPlot refuses a plot past the capacities, of lengths that do not
// match or of values that are not finite.
func (r *Renderer) checkPlot(p *Plot) error {
	if n := len(p.Series) + len(p.Marks) + len(p.RefLines); n > r.caps.Series {
		return capErr("series, marks and reference lines", n, r.caps.Series)
	}
	var t text
	t.add(p.Title)
	t.add(p.Desc)
	t.add(p.X.Label)
	t.add(p.Y.Label)
	t.add(p.LoLabel)
	t.add(p.HiLabel)
	t.add(p.X.Format.Prefix)
	t.add(p.X.Format.Suffix)
	t.add(p.Y.Format.Prefix)
	t.add(p.Y.Format.Suffix)
	points := 0
	for k := range p.Series {
		s := &p.Series[k]
		if err := checkSeries(k, s); err != nil {
			return err
		}
		points += len(s.X)
		t.add(s.Name)
	}
	if points > r.caps.Points {
		return capErr("points", points, r.caps.Points)
	}
	for i := range p.Marks {
		m := &p.Marks[i]
		if checkValue("mark", i, m.X) != nil || checkValue("mark", i, m.Y) != nil {
			return refuse("mark", i, "not a finite value within 1e30")
		}
		t.add(m.Label)
	}
	for i := range p.RefLines {
		if checkValue("reference line", i, p.RefLines[i].At) != nil {
			return refuse("reference line", i, "not a finite value within 1e30")
		}
		t.add(p.RefLines[i].Label)
	}
	if err := checkAxis("x axis", &p.X); err != nil {
		return err
	}
	if err := checkAxis("y axis", &p.Y); err != nil {
		return err
	}
	return r.checkText(t)
}

// checkSeries refuses series k with lengths that do not match or
// values that are not finite.
func checkSeries(k int, s *Series) error {
	if len(s.Y) != len(s.X) {
		return refuse("series", k, "X and Y differ in length")
	}
	if (s.Lo == nil) != (s.Hi == nil) || s.Lo != nil && (len(s.Lo) != len(s.X) || len(s.Hi) != len(s.X)) {
		return refuse("series", k, "Lo and Hi are not both given as long as X")
	}
	if s.Draw > LinePoints {
		return refuse("series", k, "no such Draw")
	}
	for _, vs := range [...][]float64{s.X, s.Y, s.Lo, s.Hi} {
		for i, v := range vs {
			if checkValue("series", k, v) != nil {
				return refuse("series", k, "point "+strconv.Itoa(i)+" is not a finite value within 1e30")
			}
		}
	}
	return nil
}

// checkAxis refuses an axis of no such scale, a symmetric log one with
// no threshold, ticks it cannot have, or a range that is not finite,
// runs backwards, or on a log scale is not above 0.
func checkAxis(what string, a *Axis) error {
	if a.Scale > SymLog {
		return refuse(what, -1, "no such Scale")
	}
	if err := checkThreshold(what, a); err != nil {
		return err
	}
	if err := checkTicks(what, a); err != nil {
		return err
	}
	if checkValue(what, -1, a.Min) != nil || checkValue(what, -1, a.Max) != nil {
		return refuse(what, -1, "its range is not finite within 1e30")
	}
	if fixed(a) && (a.Max <= a.Min || a.Scale == Log && a.Min <= 0) {
		return refuse(what, -1, "its range does not run up from Min to Max, above 0 on a log scale")
	}
	return nil
}

// fixed reports whether the host fixed the axis's range.
func fixed(a *Axis) bool { return a.Min != 0 || a.Max != 0 }

// kept reports whether point i of series s is drawn: on a log axis, a
// value of 0 or less is not.
func kept(p *Plot, s *Series, i int) bool {
	return (p.X.Scale != Log || s.X[i] > 0) && (p.Y.Scale != Log || s.Y[i] > 0)
}

// valueRange is the least and the greatest of the values drawn on an
// axis, and whether there are any.
type valueRange struct {
	lo, hi float64
	any    bool
}

func (v *valueRange) add(x float64, log bool) {
	if log && x <= 0 {
		return
	}
	if !v.any {
		v.lo, v.hi, v.any = x, x, true
		return
	}
	v.lo, v.hi = min(v.lo, x), max(v.hi, x)
}

// plotFrame checks p and finds its scales, and whether its series are
// named beside their ends.
func (r *Renderer) plotFrame(p *Plot) (plotFrame, error) {
	if err := r.checkPlot(p); err != nil {
		return plotFrame{}, err
	}
	xs, ys := plotRanges(p)
	if !xs.any {
		return plotFrame{}, ErrEmpty
	}
	for i := range p.RefLines {
		if l := &p.RefLines[i]; l.OnX {
			xs.add(l.At, p.X.Scale == Log)
		} else {
			ys.add(l.At, p.Y.Scale == Log)
		}
	}
	if p.EndNames && len(p.Series) > 1 {
		f, err := r.frame(&p.X, &p.Y, xs, ys, false, endRoom(p))
		if err != nil {
			return f, err
		}
		if f.named = r.endsClear(p, &f); f.named {
			return f, nil
		}
	}
	return r.frame(&p.X, &p.Y, xs, ys, len(p.Series) > 1, 0)
}

// plotRanges is what the series, their bands and the marks span on each
// axis.
func plotRanges(p *Plot) (xs, ys valueRange) {
	xlog, ylog := p.X.Scale == Log, p.Y.Scale == Log
	for k := range p.Series {
		s := &p.Series[k]
		for i := range s.X {
			if !kept(p, s, i) {
				continue
			}
			xs.add(s.X[i], xlog)
			ys.add(s.Y[i], ylog)
			if s.Lo != nil {
				ys.add(s.Lo[i], ylog)
				ys.add(s.Hi[i], ylog)
			}
		}
	}
	for i := range p.Marks {
		if m := &p.Marks[i]; markKept(p, m) {
			xs.add(m.X, xlog)
			ys.add(m.Y, ylog)
		}
	}
	return xs, ys
}

// frame is the frame of a chart on axes x and y over the values given,
// with room for a legend above, and the room given or more at the right.
func (r *Renderer) frame(xa, ya *Axis, xs, ys valueRange, legend bool, right float64) (plotFrame, error) {
	f := plotFrame{top: plotTop, bottom: plotHeight - plotBottom}
	var err error
	if f.x, err = r.axisScale("x axis", xa, xs, false); err != nil {
		return f, err
	}
	if f.y, err = r.axisScale("y axis", ya, ys, false); err != nil {
		return f, err
	}
	if legend {
		f.top += legendRoom
	}
	f.xf, f.yf = r.tickFormat(xa, &f.x), r.tickFormat(ya, &f.y)
	left := float64(width(r.tickChars(f.yf, &f.y)) + 10)
	if ya.Label != "" {
		left += 16
	}
	// The last tick's label is centred on the right edge, so as much
	// room is kept past it as half its width.
	last := 0.0
	if n := f.x.ticks(); n > 0 {
		last = float64(width(r.valueWidth(f.x.tick(n-1), f.xf))/2) + 2
	}
	f.x.a, f.x.b = left, Width-max(plotRight, last, right)
	f.y.a, f.y.b = f.bottom, f.top
	return f, nil
}

// axisScale is the scale of axis a over the values drawn on it; with
// exact, a linear one ends at them too.
func (r *Renderer) axisScale(what string, a *Axis, v valueRange, exact bool) (scale, error) {
	lo, hi := v.lo, v.hi
	if fixed(a) {
		lo, hi = a.Min, a.Max
	}
	var s scale
	switch a.Scale {
	case Linear:
		var err error
		if s, err = r.linearAxis(what, a, lo, hi, exact || fixed(a)); err != nil {
			return s, err
		}
	case Log:
		s = logScale(lo, hi)
	case SymLog:
		s = symLogScale(lo, hi, a.Threshold)
	}
	if len(a.Ticks) > 0 {
		s.setTicks(a.Ticks)
	}
	return s, nil
}

// tickChars is the widest of an axis's tick labels, in characters.
func (r *Renderer) tickChars(f Format, s *scale) int {
	n := 0
	for k := range s.ticks() {
		n = max(n, r.valueWidth(s.tick(k), f))
	}
	return n
}

// axes writes the grid, the axes, their ticks and their labels.
func (r *Renderer) axes(xa, ya *Axis, f *plotFrame) {
	o := r.o
	o.Str(`<g class="grid">`)
	for k := range f.x.ticks() {
		x := f.x.at(f.x.tick(k))
		r.line("grid x", x, f.top, x, f.bottom)
	}
	for k := range f.y.ticks() {
		y := f.y.at(f.y.tick(k))
		r.line("grid y", f.x.a, y, f.x.b, y)
	}
	o.Str(`</g><g class="axes">`)
	r.line("axis x", f.x.a, f.bottom, f.x.b, f.bottom)
	r.line("axis y", f.x.a, f.top, f.x.a, f.bottom)
	r.minorTicks(xa, ya, f)
	for k := range f.x.ticks() {
		r.textOpen(f.x.at(f.x.tick(k)), f.bottom+tickDrop, "middle", "tick x")
		r.value(f.x.tick(k), f.xf)
		r.textClose()
	}
	for k := range f.y.ticks() {
		r.textOpen(f.x.a-6, f.y.at(f.y.tick(k))+4, "end", "tick y")
		r.value(f.y.tick(k), f.yf)
		r.textClose()
	}
	if xa.Label != "" {
		r.label((f.x.a+f.x.b)/2, plotHeight-4, "middle", "axis-label x", xa.Label, chars(f.x.span()))
	}
	if ya.Label != "" {
		cy := (f.top + f.bottom) / 2
		o.Str(`<g transform="rotate(-90 12 `)
		o.Num(cy)
		o.Str(`)">`)
		r.label(12, cy, "middle", "axis-label y", ya.Label, chars(f.bottom-f.top))
		o.Str("</g>")
	}
	o.Str("</g>")
}

// plotSeries writes series k: its band, its line and its points.
func (r *Renderer) plotSeries(p *Plot, f *plotFrame, k int) {
	o := r.o
	s := &p.Series[k]
	o.Str(`<g class="series `)
	r.seriesClass(k)
	o.Str(`" data-name="`)
	o.Attr(s.Name)
	o.Str(`">`)
	if s.Lo != nil {
		r.band(p, f, s)
	}
	if s.Draw != Points {
		r.path(p, f, s)
	}
	if s.Draw != Line {
		for i := range s.X {
			if kept(p, s, i) && f.area().holds(f.x.at(s.X[i]), f.y.at(s.Y[i])) {
				r.point(p, f, s, i, "point")
			}
		}
	}
	o.Str("</g>")
}

// band writes series s's band: along Hi and back along Lo.
func (r *Renderer) band(p *Plot, f *plotFrame, s *Series) {
	o := r.o
	o.Str(`<path class="band" d="`)
	if f.leaves(p, s) {
		r.cutBand(p, f, s)
		o.Str(`"/>`)
		return
	}
	cmd := byte('M')
	for i := range s.X {
		if kept(p, s, i) {
			o.Byte(cmd)
			o.Point(f.x.at(s.X[i]), f.y.at(s.Hi[i]))
			cmd = 'L'
		}
	}
	// bound: the series's points, back
	for i := len(s.X) - 1; i >= 0; i-- {
		if kept(p, s, i) {
			o.Byte('L')
			o.Point(f.x.at(s.X[i]), f.y.at(s.Lo[i]))
		}
	}
	o.Str(`Z"/>`)
}

// path writes series s's line through its points kept.
func (r *Renderer) path(p *Plot, f *plotFrame, s *Series) {
	o := r.o
	o.Str(`<path class="line" d="`)
	if f.leaves(p, s) {
		r.cutLine(p, f, s)
		o.Str(`"/>`)
		return
	}
	cmd := byte('M')
	for i := range s.X {
		if kept(p, s, i) {
			o.Byte(cmd)
			o.Point(f.x.at(s.X[i]), f.y.at(s.Y[i]))
			cmd = 'L'
		}
	}
	o.Str(`"/>`)
}

// point writes point i of series s as a dot of the class given, with
// its title.
func (r *Renderer) point(p *Plot, f *plotFrame, s *Series, i int, class string) {
	o := r.o
	o.Str(`<circle class="`)
	o.Str(class)
	o.Str(`" data-i="`)
	o.Int(i)
	o.Byte('"')
	o.NumAttr("cx", f.x.at(s.X[i]))
	o.NumAttr("cy", f.y.at(s.Y[i]))
	o.Str(` r="`)
	o.Int(pointR)
	o.Str(`">`)
	r.titleOpen()
	r.pointTitle(p, s, i)
	r.titleClose()
	o.Str("</circle>")
}

// pointTitle writes point i's title's text: its series, its values and
// its band.
func (r *Renderer) pointTitle(p *Plot, s *Series, i int) {
	o := r.o
	if s.Name != "" {
		o.Text(s.Name)
		o.Str(": ")
	}
	r.value(s.X[i], p.X.Format)
	o.Str(", ")
	r.value(s.Y[i], p.Y.Format)
	if s.Lo != nil {
		o.Str(" (")
		r.value(s.Lo[i], p.Y.Format)
		o.Str(" – ")
		r.value(s.Hi[i], p.Y.Format)
		o.Byte(')')
	}
}

// plotMarks writes the marks: a dot, its label beside it, clear of the
// series and the other labels where it can be (placeLabel), and its
// title.
func (r *Renderer) plotMarks(p *Plot, f *plotFrame) {
	if len(p.Marks) == 0 {
		return
	}
	o := r.o
	o.Str(`<g class="marks">`)
	for i := range p.Marks {
		m := &p.Marks[i]
		if !markDrawn(p, f, m) {
			continue
		}
		cx, cy := f.x.at(m.X), f.y.at(m.Y)
		at, b, leader := r.placeLabel(p, f, cx, cy, min(runes(m.Label), markChars))
		if leader {
			r.line("mark-leader", cx, cy, min(max(cx, b.x0), b.x1), min(max(cy, b.y0), b.y1))
		}
		o.Str(`<circle class="mark"`)
		o.NumAttr("cx", cx)
		o.NumAttr("cy", cy)
		o.Str(` r="4">`)
		r.titleOpen()
		o.Text(m.Label)
		o.Str(": ")
		r.value(m.X, p.X.Format)
		o.Str(", ")
		r.value(m.Y, p.Y.Format)
		r.titleClose()
		o.Str("</circle>")
		r.label(float64(cx+at.dx), float64(cy+at.dy), at.anchor(), "mark-label", m.Label, markChars)
		r.taken(b)
	}
	o.Str("</g>")
}

// plotHits writes a strip for each point of a series drawn as a line
// alone, which has no dots to hover, across the plot's height; a point
// above or below the area has one too, so that its value can be read.
func (r *Renderer) plotHits(p *Plot, f *plotFrame) {
	o := r.o
	o.Str(`<g class="hits">`)
	for k := range p.Series {
		s := &p.Series[k]
		if s.Draw != Line {
			continue
		}
		for i := range s.X {
			if !kept(p, s, i) || !f.area().holds(f.x.at(s.X[i]), f.top) {
				continue
			}
			o.Str(`<rect class="hit `)
			r.seriesClass(k)
			o.Str(`" data-i="`)
			o.Int(i)
			r.rectRest(f.x.at(s.X[i])-4, f.top, 8, f.bottom-f.top, true)
			r.pointTitle(p, s, i)
			r.rectClose()
		}
	}
	o.Str("</g>")
}
