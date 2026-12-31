package layout

import (
	"math"

	gw "code.eitanity.com/graphedwright"
)

// An edge into or out of a container is laid out at the level it
// crosses, between the nodes there that hold its ends, so its route
// reaches the container and no further. Inside, a straight run to the
// member that holds its end would cross the members laid out before it.
// So once the layout is fitted, the run inside each container the edge
// crosses goes round them instead: along the free band above or below
// what the container holds, across to the gap before the member's
// layer, along that gap to the member's height, and in. The four points
// keep the bends in pairs and in the edge's own direction. A run is
// left straight where going round would break either, or where the leg
// into the band would itself cross a vertex.

// maxCross is how many containers on each side of an edge are routed
// inside; one nested deeper keeps the straight run inside it.
const maxCross = 2

// insidePts is the most points an edge's inside runs take, both sides.
const insidePts = 2 * maxCross * 4

// crossed counts the containers, up to maxCross, that hold v below the
// level of container c, the ones an edge at that level from or to v
// enters.
func crossed(d *gw.Document, v, c gw.VertexIndex) int {
	n := 0
	// bound: the parent chain is acyclic, so at most the vertex count
	for p, k := d.Vertex(v).Parent(), 0; p != gw.None && p != c && n < maxCross && k <= d.VertexSlots(); p, k = d.Vertex(p).Parent(), k+1 {
		n++
	}
	return n
}

// frameBox is a vertex's box in the frame's axes: layers along x.
type frameBox struct{ x0, x1, y0, y1, cy float64 }

func (l *Layouter) frame(v gw.VertexView) frameBox {
	x, y := l.swap(v.Pos().X, v.Pos().Y)
	w, h := l.swap(v.Size().W, v.Size().H)
	return frameBox{x0: x - float64(w/2), x1: x + float64(w/2), y0: y - float64(h/2), y1: y + float64(h/2), cy: y}
}

// run is one inside run being found: the edge, and the frame point it
// comes from outside the container.
type run struct {
	e      gw.EdgeIndex
	fx, fy float64
	up     bool // the run must go to a lower x, as for an edge reversed at its level
}

// inside writes into buf the run inside container c to its member m. It
// returns how many points it wrote: none when the far point is not beyond
// the side of c the run's direction enters from, when no member stands
// between that side and m, or when no band, gap and entry leg are clear.
func (l *Layouter) inside(d *gw.Document, c, m gw.VertexIndex, r run, buf []gw.Point) int {
	if len(buf) < gapPts {
		return 0
	}
	mb, cb := l.frame(d.Vertex(m)), l.frame(d.Vertex(c))
	low := !r.up // entered from the low side, going to higher x
	if (low && r.fx >= cb.x0) || (!low && r.fx <= cb.x1) {
		return 0
	}
	sp := l.span(d, c, m, mb, low)
	near, top, bottom, col0, col1 := sp.near, sp.top, sp.bottom, sp.col0, sp.col1
	g := float64(gw.ContainerPad) / 2
	if math.IsInf(near, 0) {
		// m is first on that side, so only the members of its own layer
		// can be in the way: come in level at m's height, from just outside.
		return l.alongPad(d, m, r, cb, mb, low, g, buf)
	}
	// The run along the gap keeps five eighths of the way from m's layer
	// to the members before it, off the middle, so that one along the
	// same gap from the other side, to the layer beyond, keeps as far off
	// it the other way rather than lying on it.
	in, gx, last := cb.x0+g, float64(near*5/8)+float64(col0*3/8), float64((near+col0)/4)+float64(mb.x0/2)
	if !low {
		in, gx, last = cb.x1-g, float64(near*5/8)+float64(col1*3/8), float64((near+col1)/4)+float64(mb.x1/2)
	}
	col := col0
	if !low {
		col = col1
	}
	// The bands run half the padding off what c holds, and c's side
	// stands out by gw.BandRoom beyond the padding, so that a band, or one
	// from the far side further out (gapSide), keeps a padding off it.
	gr := gapRun{in: in, ways: [2]bandWay{
		l.gapSide(m, low, col, cb, bandWay{by: top - g, gx: gx, last: last}, -1),
		l.gapSide(m, low, col, cb, bandWay{by: bottom + g, gx: gx, last: last}, 1),
	}}
	gr.ways[1].gx = l.gapPast(m, low, mb, gr.ways[1].gx)
	bands := [2]float64{top - g, bottom + g}
	if math.Abs(r.fy-bands[1]) < math.Abs(r.fy-bands[0]) {
		bands[0], bands[1] = bands[1], bands[0] // the band on the far point's side first
		gr.ways[0], gr.ways[1] = gr.ways[1], gr.ways[0]
	}
	gr.straight = l.straightTo(d, r.e, m)
	if gr.straight {
		if n := l.beside(d, c, m, r, in, bands, mb, buf); n > 0 {
			return n
		}
	}
	return l.alongGap(d, c, m, r, gr, mb, buf)
}

// gapRun is the run along the gap before a member's layer: in at in,
// along a band to the gap, along it, and in to the member; ways are
// the two to try, the better first.
type gapRun struct {
	in       float64
	ways     [2]bandWay
	straight bool // the edge is straight and ends at the member
}

// bandWay is the way along one band, at by, to the gap at gx, and in to
// the member from last.
type bandWay struct{ by, gx, last float64 }

// alongGap writes the run g to member m of container c along the first
// band whose way is clear, and returns gapPts, or 0 when neither is. It
// runs along the gap to the level of m's end, which is off the side's
// middle where other edges are drawn to that side too
// (gw.Document.EndOffset). The band is not chosen by that level: the
// ends at a side are ordered by where their routes head, which for this
// one is the band, so that its end falls on the band's side and the run
// crosses no end beside it, and the level is brought to where the end
// falls once every route is found (levelEnds). A straight edge, drawn
// toward m's centre, keeps off the middle, on its band's side, where the
// edge from the layer before would run on it.
func (l *Layouter) alongGap(d *gw.Document, c, m gw.VertexIndex, r run, g gapRun, mb frameBox, buf []gw.Point) int {
	off := l.endOffset(d, r.e, m)
	for _, w := range g.ways {
		by := w.by
		if !l.clearRun(d, c, m, w.gx, by, mb.cy) || !l.clearLeg(d, r.e, r.fx, r.fy, g.in, by) {
			continue
		}
		y := mb.cy + off
		if g.straight {
			y += math.Copysign(math.Min(gw.EndGap, (mb.y1-mb.y0)/4), by-mb.cy)
		}
		pts := [gapPts][2]float64{{g.in, by}, {w.gx, by}, {w.gx, y}, {w.last, y}}
		for k, p := range pts {
			x, y := l.swap(p[0], p[1])
			buf[k] = gw.Point{X: x, Y: y}
		}
		return gapPts
	}
	return 0
}

// gapPts is how many points a run along a gap has (alongGap).
const gapPts = 4

// runLevel is how many of the last points of a run in to a member are
// level with its end: two along a gap or the padding (alongPad), and
// both of a straight edge's from the side (beside), whose end is not
// spread.
const runLevel = 2

// endOffset is how far edge e's end at m is drawn off the middle of its
// side (gw.Document.EndOffset); none when m is not an end of e, but a
// container holding it.
func (l *Layouter) endOffset(d *gw.Document, e gw.EdgeIndex, m gw.VertexIndex) float64 {
	switch m {
	case d.Edge(e).To():
		return d.EndOffset(e, true)
	case d.Edge(e).From():
		return d.EndOffset(e, false)
	}
	return 0
}

// straightTo reports whether edge e is drawn straight and ends at m,
// so that its last leg may come into m from any side: the renderer
// draws it toward m's centre, cut at m's outline.
func (l *Layouter) straightTo(d *gw.Document, e gw.EdgeIndex, m gw.VertexIndex) bool {
	ed := d.Edge(e)
	return d.Kinds().Edge(ed.Kind()).Route() == gw.Straight && (ed.From() == m || ed.To() == m)
}

// beside is the run of a straight edge to its end m from the side: in
// at in, along the band to m's middle, and straight into m across the
// flow, off the gap before m's layer, which the edges from the layer
// before and their labels use. It writes two points and returns 2, or
// 0 when no band has a clear way across to m, off the texts beside it,
// and a clear leg in.
func (l *Layouter) beside(d *gw.Document, c, m gw.VertexIndex, r run, in float64, bands [2]float64, mb frameBox, buf []gw.Point) int {
	mx := (mb.x0 + mb.x1) / 2
	for _, by := range bands {
		if by > mb.cy && l.besideOf(int32(m)).high > 0 {
			continue // through the texts beside m
		}
		if !l.clearRun(d, c, m, mx, by, mb.cy) || !l.clearLeg(d, r.e, r.fx, r.fy, in, by) {
			continue
		}
		for k, p := range [2][2]float64{{in, by}, {mx, by}} {
			x, y := l.swap(p[0], p[1])
			buf[k] = gw.Point{X: x, Y: y}
		}
		return 2
	}
	return 0
}

// span is what the members of a container other than m leave round it:
// near, the facing edge of those between the side the run enters from
// and m, infinite when there are none; top and bottom, the extent of
// them all and m; and col0 and col1, the extent of m's layer.
type span struct{ near, top, bottom, col0, col1 float64 }

func (l *Layouter) span(d *gw.Document, c, m gw.VertexIndex, mb frameBox, low bool) span {
	sp := span{near: math.Inf(-1), top: mb.y0, bottom: mb.y1, col0: mb.x0, col1: mb.x1}
	if !low {
		sp.near = math.Inf(1)
	}
	for i := range d.VertexSlots() {
		o := d.Vertex(gw.VertexIndex(i))                            //nolint:gosec // bounded by the capacity
		if !o.Live() || o.Parent() != c || gw.VertexIndex(i) == m { //nolint:gosec // bounded by the capacity
			continue
		}
		ob := l.frame(o)
		sp.top, sp.bottom = math.Min(sp.top, ob.y0), math.Max(sp.bottom, ob.y1)
		switch {
		case ob.x1 <= mb.x0 && low:
			sp.near = math.Max(sp.near, ob.x1)
		case ob.x0 >= mb.x1 && !low:
			sp.near = math.Min(sp.near, ob.x0)
		case ob.x1 > mb.x0 && ob.x0 < mb.x1: // in m's layer
			sp.col0, sp.col1 = math.Min(sp.col0, ob.x0), math.Max(sp.col1, ob.x1)
		}
	}
	return sp
}

// alongPad is the run to a member first on its side of its container,
// at the member's height: two points, half the padding outside the
// container and on its side, when the straight leg to the member would
// cross a vertex, or the texts beside the member, and the leg to the
// first point crosses none. The last leg, across the padding, is long
// enough for an arrowhead.
func (l *Layouter) alongPad(d *gw.Document, m gw.VertexIndex, r run, cb, mb frameBox, low bool, g float64, buf []gw.Point) int {
	side, out, way := cb.x0, cb.x0-g, -1.0
	if !low {
		side, out, way = cb.x1, cb.x1+g, 1
	}
	c := gw.Point{X: float64((mb.x0 + mb.x1) / 2), Y: mb.cy}
	texts := l.besideOf(int32(m)).meets(c, gw.Point{X: r.fx, Y: r.fy}, c.Y, way, d.Route(r.e))
	// The edge is drawn toward the member's centre.
	if !texts && l.clearLeg(d, r.e, r.fx, r.fy, c.X, c.Y) || !l.clearLeg(d, r.e, r.fx, r.fy, out, mb.cy) {
		return 0
	}
	for k, x := range [2]float64{out, side} {
		px, py := l.swap(x, mb.cy)
		buf[k] = gw.Point{X: px, Y: py}
	}
	return 2
}

// clearRun reports whether the run along x = gx from y0 to y1, in the
// frame, misses every member of c but m.
func (l *Layouter) clearRun(d *gw.Document, c, m gw.VertexIndex, gx, y0, y1 float64) bool {
	lo, hi := math.Min(y0, y1), math.Max(y0, y1)
	for i := range d.VertexSlots() {
		o := d.Vertex(gw.VertexIndex(i))                            //nolint:gosec // bounded by the capacity
		if !o.Live() || o.Parent() != c || gw.VertexIndex(i) == m { //nolint:gosec // bounded by the capacity
			continue
		}
		if ob := l.frame(o); ob.x0 < gx && gx < ob.x1 && ob.y0 < hi && lo < ob.y1 {
			return false
		}
	}
	return true
}

// clearLeg reports whether the leg from (x0, y0) to (x1, y1), in the
// frame, misses every vertex that holds neither end of edge e.
func (l *Layouter) clearLeg(d *gw.Document, e gw.EdgeIndex, x0, y0, x1, y1 float64) bool {
	ed := d.Edge(e)
	for i := range d.VertexSlots() {
		v := d.Vertex(gw.VertexIndex(i)) //nolint:gosec // bounded by the capacity
		u := gw.VertexIndex(i)           //nolint:gosec // bounded by the capacity
		if !v.Live() || d.Within(ed.From(), u) || d.Within(ed.To(), u) {
			continue
		}
		if meets(x0, y0, x1, y1, l.frame(v)) {
			return false
		}
	}
	return true
}

// meets reports whether the segment from (x0, y0) to (x1, y1) passes
// through the inside of box b, by clipping it to b.
func meets(x0, y0, x1, y1 float64, b frameBox) bool {
	lo, hi := 0.0, 1.0
	dx, dy := x1-x0, y1-y0
	for _, c := range [4][2]float64{{-dx, x0 - b.x0}, {dx, b.x1 - x0}, {-dy, y0 - b.y0}, {dy, b.y1 - y0}} {
		den, num := c[0], c[1]
		if den == 0 {
			if num <= 0 {
				return false
			}
			continue
		}
		t := num / den
		if den < 0 {
			lo = math.Max(lo, t)
		} else {
			hi = math.Min(hi, t)
		}
		if lo >= hi {
			return false
		}
	}
	return true
}

// insideRuns writes the inside runs of edge e to its end v, coming from
// far outside, into buf from the outermost container in, and returns the
// count, and whether the last runLevel points come in to v level with
// its end, as the run to v itself does, along the gap before its layer
// (alongGap) or along the padding (alongPad). up says the runs go to
// lower x.
func (l *Layouter) insideRuns(d *gw.Document, e gw.EdgeIndex, v gw.VertexIndex, far gw.Point, up bool, buf []gw.Point) (int, bool) {
	level := eLevelOf(d, e)
	var chain [maxCross]gw.VertexIndex // the members on the way in, innermost first
	var box [maxCross]gw.VertexIndex   // the containers holding them
	n := 0
	m := v
	// bound: the parent chain, at most maxCross containers
	for p := d.Vertex(v).Parent(); p != gw.None && p != level && n < maxCross; p = d.Vertex(p).Parent() {
		chain[n], box[n] = m, p
		n++
		m = p
	}
	r := run{e: e, up: up}
	r.fx, r.fy = l.swap(far.X, far.Y)
	w, got := 0, 0
	for k := n - 1; k >= 0; k-- {
		if got = l.inside(d, box[k], chain[k], r, buf[w:]); got > 0 {
			w += got
			r.fx, r.fy = l.swap(buf[w-1].X, buf[w-1].Y) // the next container in is entered from here
		}
	}
	return w, got > 0 // the last found is the run to v itself
}

// markCrossing marks each vertex that an edge from outside its container
// runs to, or into, as the document does when it fits the containers:
// those on the way from each end of an edge up to the level it is laid
// out at, but for an edge between a container and what it holds.
func (l *Layouter) markCrossing(d *gw.Document) {
	clear(l.crossing)
	for i := range d.EdgeSlots() {
		e := d.Edge(gw.EdgeIndex(i))                                                                            //nolint:gosec // bounded by the capacity
		if !e.Live() || e.From() == e.To() || d.Enclosing(e.From(), e.To()) != 0 || d.Anchor(gw.EdgeIndex(i)) { //nolint:gosec // bounded by the capacity
			continue
		}
		level := eLevelOf(d, gw.EdgeIndex(i)) //nolint:gosec // bounded by the capacity
		for _, v := range [2]gw.VertexIndex{e.From(), e.To()} {
			// bound: the parent chain is acyclic, so at most the vertex count
			for n := 0; v != gw.None && d.Vertex(v).Parent() != level && n <= d.VertexSlots(); n++ {
				l.crossing[v] = true
				v = d.Vertex(v).Parent()
			}
		}
	}
}

// bandSpan gathers what decides whether a container stands out by
// gw.BandRoom, as the document does: the least far end along the flow
// of its members and the greatest near end, and the greatest near end
// and least far end of those an edge from outside runs to (crossing).
func bandSpan(b *[4]float64, lo, hi float64, crossed bool) {
	b[0], b[1] = math.Min(b[0], hi), math.Max(b[1], lo)
	if crossed {
		b[2], b[3] = math.Max(b[2], lo), math.Min(b[3], hi)
	}
}

// eLevelOf is the container whose level an edge is laid out at: the
// innermost holding both its ends, or None at the top.
func eLevelOf(d *gw.Document, e gw.EdgeIndex) gw.VertexIndex {
	ed := d.Edge(e)
	// bound: the parent chain is acyclic, so at most the vertex count
	for c, k := d.Vertex(ed.From()).Parent(), 0; c != gw.None && k <= d.VertexSlots(); c, k = d.Vertex(c).Parent(), k+1 {
		if d.Within(ed.To(), c) {
			return c
		}
	}
	return gw.None
}
