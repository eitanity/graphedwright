package layout

import (
	"math"
	"unicode/utf8"

	gw "code.eitanity.com/graphedwright"
)

// Top to bottom, a provided shape that has its label below has it drawn
// beside it, from its right side, its keyword over it and its annotation
// under it (gw.Document.LabelBeside), and an edge to the right that
// leaves the shape or arrives at it goes past those texts. A straight
// one that would pass through them is drawn from the middle of the
// shape's foot or top instead (gw.Document.LabelBesideExit), as the
// others are always. Where the texts are higher than the shape, as with
// a keyword or a label of several lines, a route that leaves shallowly
// can pass through them from there too: that end is given a pair of
// bends, a run straight along the flow past the texts (clearance).
//
// The document does not hold the annotations, which are a render's, so
// the caller says how long each is (Options.VertexNotes); the routes
// keep clear of the line an annotation takes whether or not there is
// one.

// besideTexts is what the layout knows of the texts beside a vertex:
// half the height kept for them and half the vertex's own along the
// flow, and how far off its middle across it they start. All are 0 for
// a vertex with none.
type besideTexts struct{ high, half, off float64 }

// findBeside notes the texts beside each vertex of the document.
func (l *Layouter) findBeside(d *gw.Document) {
	for i := range l.realN {
		v := gw.VertexIndex(i) //nolint:gosec // bounded by the capacity
		l.texts[i] = besideTexts{}
		if high := d.LabelBesideHeight(v); high > 0 {
			size := d.Vertex(v).Size()
			l.texts[i] = besideTexts{high: high / 2, half: size.H / 2, off: float64(size.W/2) + gw.LabelBesideGap}
		}
	}
}

// uprightAt reports whether edge i's end end, its source for 0 and its
// target for 1, has an upright (shallow.go), which it leaves or arrives
// at straight along the flow, past the texts beside it; an edge without
// dummies has one for both ends.
func (l *Layouter) uprightAt(i, end int) bool {
	return !math.IsNaN(l.zAt[2*i+end]) || l.dN[i] == 0 && !math.IsNaN(l.zAt[2*i+1])
}

// besideOf is what the layout knows of the texts beside node v: nothing
// for a dummy.
func (l *Layouter) besideOf(v int32) besideTexts {
	if int(v) >= l.realN {
		return besideTexts{}
	}
	return l.texts[v]
}

// noted is how many characters the annotation of vertex v has.
func (l *Layouter) noted(v gw.VertexIndex) int {
	if int(v) >= len(l.notesV) {
		return 0
	}
	return l.notesV[v]
}

// besideRoom is the room past the side of vertex v that the texts beside
// it take, the longest of its label, its keyword and its annotation:
// none for a vertex with none, or whose texts are not drawn beside it.
func (l *Layouter) besideRoom(d *gw.Document, v gw.VertexIndex) float64 {
	if !d.LabelBeside(v) {
		return 0
	}
	chars := max(d.VertexLabelRunes(v), utf8.RuneCountInString(d.Kinds().Vertex(d.Vertex(v).Kind()).Keyword()), l.noted(v))
	if chars == 0 {
		return 0
	}
	return gw.LabelBesideGap + float64(float64(chars)*labelChar)
}

// besideHeight is the height the texts beside vertex v take, a line
// each: its label's lines, its keyword, and its annotation; 0 for none.
func (l *Layouter) besideHeight(d *gw.Document, v gw.VertexIndex) float64 {
	h := 0.0
	if d.VertexLabelRunes(v) > 0 {
		h = labelLine + gw.MoreLines(d.VertexLabelLines(v))
	}
	if d.Kinds().Vertex(d.Vertex(v).Kind()).Keyword() != "" {
		h += labelLine
	}
	if l.noted(v) > 0 {
		h += labelLine
	}
	return h
}

// leaves is where a straight edge between node v and the point p, in the
// frame, is drawn from: v's middle, toward which its line runs, or the
// middle of its foot or its top (gw.Document.LabelBesideExit).
func (l *Layouter) leaves(d *gw.Document, v int32, p gw.Point) (at gw.Point, moved bool) {
	at = gw.Point{X: l.x[v], Y: l.y[v]}
	b := l.besideOf(v)
	if b.high == 0 {
		return at, false
	}
	side := d.LabelBesideExit(gw.VertexIndex(v), p.Y-at.Y, p.X-at.X)
	at.X += float64(float64(side) * b.half)
	return at, side != 0
}

// throughTexts reports whether the route from the middle of node end's
// foot, or its top for side -1, to the point tx, ty in the frame passes
// through the texts beside end. A curved or an orthogonal one, which
// turns before its end, is taken to end no further along the flow than
// near, the near edge of the next layer's band; and so is any to a dummy,
// whose first bend is there.
func (l *Layouter) throughTexts(end, toward int32, tx, ty, near, side, g float64, route gw.Route) bool {
	if int(toward) >= l.realN {
		near -= float64(side * g) // its bend, which is out to the grid
	}
	if (route != gw.Straight || int(toward) >= l.realN) && math.Abs(near-l.x[end]) < math.Abs(tx-l.x[end]) {
		tx = near
	}
	from := gw.Point{X: l.x[end], Y: l.y[end]}
	if route != gw.Straight && int(end) < l.realN {
		from.Y += l.sideSpread(end, side)
	}
	return l.besideOf(end).meets(from, gw.Point{X: tx, Y: ty}, l.y[end], side, route)
}

// sideSpread is how far off the middle of vertex v's side, the one
// facing on for side 1 or back for -1, the furthest of the ends spread
// along it is drawn (gw.Document.EndOffset).
func (l *Layouter) sideSpread(v int32, side float64) float64 {
	n := float64(l.sideN[2*v+int32(side+1)/2])
	return math.Max(0, float64((n-1)/2)*math.Min(gw.EndGap, l.h[v]/(n+1)))
}

// meets reports whether the route from the middle of a vertex's foot, or
// its top for side -1, to the point to passes through the texts b beside
// it. at is the vertex's middle along the flow, and across it where the
// route ends, which may be off the vertex's own middle there, mid.
func (b besideTexts) meets(at, to gw.Point, mid, side float64, route gw.Route) bool {
	if b.high <= b.half || to.Y <= mid+b.off {
		return false
	}
	raw := [crowdRaw]gw.Point{{X: at.X + float64(side*b.half), Y: at.Y}, to}
	var pts [crowdPts]gw.Point
	n := sketch(route, &raw, 2, &pts)
	high, from := b.high, mid+b.off
	if route != gw.Straight {
		// A curve is sketched in a few lines, inside of it.
		high, from = high+flankSlack, from-flankSlack
	}
	return sketchMeets(&pts, n, gw.Viewport{X: at.X - high, Y: from, W: 2 * high, H: to.Y - from})
}

// pastTexts is edge, where a run from node end stops along the flow, or
// where that is within the texts beside end, the first step of grid g
// past them.
func (l *Layouter) pastTexts(end int32, side, edge, g float64) float64 {
	past := l.x[end] + float64(side*l.besideOf(end).high)
	if side < 0 {
		return math.Min(edge, math.Floor(past/g)*g)
	}
	return math.Max(edge, math.Ceil(past/g)*g)
}

// farClear is the pair of bends at end end of edge i, its source for 0
// and its target for 1, that keeps it off the texts beside that vertex
// where the edge now runs to out, the outer bend of the run at its other
// end (runPairs), rather than to that end's middle.
func (l *Layouter) farClear(i, end int, out gw.Point, g float64, route gw.Route) (inner, outer gw.Point, ok bool) {
	node, toward := l.eFrom[i], l.eTo[i]
	if end == 1 {
		node, toward = toward, node
	}
	x, y := l.frameOf(out)
	if b := l.besideOf(node); b.high <= b.half || l.uprightAt(i, end) || y <= l.y[node] {
		return inner, outer, false
	}
	inner, outer, ok = l.clearance(node, toward, x, y, g, route, true)
	l.textPair[end] = l.viaTexts
	return inner, outer, ok
}

// endBends are the pairs of bends at edge i's ends: those runPairs gives
// it, or between two vertices of one layer, flatPairs.
func (l *Layouter) endBends(d *gw.Document, i int, opts Options, route gw.Route) (sIn, sOut gw.Point, sOK bool, tIn, tOut gw.Point, tOK bool) {
	if l.layer[l.eFrom[i]] == l.layer[l.eTo[i]] && l.flatThrough(d, i) {
		l.lRun[i] = -1
		return l.flatPairs(i, opts, route)
	}
	sIn, sOut, sOK, tIn, tOut, tOK = l.runPairs(d, i, opts.Grid, route)
	l.levelPast(i)
	return sIn, sOut, sOK, tIn, tOut, tOK
}

// levelPast has the pairs of bends at edge i's ends that go past the
// texts beside them (textPair) brought level with where the ends are
// drawn (levelEnds), as a label run's are.
func (l *Layouter) levelPast(i int) {
	run := l.lRun[i]
	src := run == 0 || run >= 2 || l.textPair[0]
	dst := run >= 1 || l.textPair[1]
	switch {
	case src && dst:
		l.lRun[i] = 2
	case src:
		l.lRun[i] = 0
	case dst:
		l.lRun[i] = 1
	}
}

// flatThrough reports whether edge i, between two vertices of one layer,
// would pass through texts, drawn as the line between them: those beside
// the one before the other across the flow. It is false for an edge at a
// port, and for one with an end in a container of the level, whose way
// in is its own.
func (l *Layouter) flatThrough(d *gw.Document, i int) bool {
	from, to := l.eFrom[i], l.eTo[i]
	x := d.Edge(gw.EdgeIndex(i)) //nolint:gosec // bounded by the capacity
	if from != int32(x.From()) || to != int32(x.To()) || x.FromPort() != gw.None || x.ToPort() != gw.None {
		return false
	}
	first := from
	if l.y[to] < l.y[from] {
		first = to
	}
	return l.besideOf(first).high > 0
}

// flatPairs are the bends of edge i between two vertices of one layer
// that goes round the texts beside the first of them. A straight one
// goes from the foot of the one, past the layer's band, and into the
// foot of the other. A curved or an orthogonal one, drawn from the foot
// of its source to the top of its target, or for a target placed higher
// from its top to the target's foot, goes past the band on the one side,
// crosses it just before the later of the two, where they stand a gap
// apart, and comes back past the other side.
func (l *Layouter) flatPairs(i int, opts Options, route gw.Route) (sIn, sOut gw.Point, sOK bool, tIn, tOut gw.Point, tOK bool) {
	from, to := l.eFrom[i], l.eTo[i]
	g, side := opts.Grid, 1.0
	if route != gw.Straight && l.x[to] < l.x[from] {
		side = -1
	}
	out := l.bandPast(from, to, side, g)
	sIn = l.flowPoint(l.y[from], out)
	if route == gw.Straight {
		return sIn, l.flowPoint(l.y[to], out), true, tIn, tOut, false
	}
	last := from
	if l.y[to] > l.y[from] {
		last = to
	}
	mid := l.y[last] - float64(l.h[last]/2) - float64(opts.Gap/2)
	in := l.bandPast(from, to, -side, g)
	return sIn, l.flowPoint(mid, out), true, l.flowPoint(l.y[to], in), l.flowPoint(mid, in), true
}

// bandPast is the first step of grid g past the band of the layer of
// nodes a and b, on side, and past the two themselves, where either was
// placed off the layer's middle, with the texts beside them.
func (l *Layouter) bandPast(a, b int32, side, g float64) float64 {
	k := l.layer[a]
	far := float64(side*l.lx[k]) + float64(l.lw[k]/2)
	for _, v := range [2]int32{a, b} {
		far = math.Max(far, float64(side*l.x[v])+math.Max(float64(l.w[v]/2), l.besideOf(v).high))
	}
	return float64(side * math.Ceil((far+float64(g/2))/g) * g)
}

// gapPast is gx, where a run along the gap before member m's layer, or
// after it when not low, comes across the flow to m, whose box is mb,
// from the side that the texts beside it are on: past those texts.
func (l *Layouter) gapPast(m gw.VertexIndex, low bool, mb frameBox, gx float64) float64 {
	c, high := float64((mb.x0+mb.x1)/2), l.besideOf(int32(m)).high
	switch {
	case high == 0:
		return gx
	case low:
		return math.Min(gx, c-high)
	}
	return math.Max(gx, c+high)
}

// textObstacles adds the texts beside each end of edge ed that the
// detour of m corners just found passes through to what it goes round,
// with room for as many, and reports whether it added any.
func (l *Layouter) textObstacles(d *gw.Document, ed gw.EdgeView, m int) bool {
	dt := l.dt
	added := false
	for _, v := range [2]gw.VertexIndex{ed.From(), ed.To()} {
		b, room := l.besideOf(int32(v)), l.besideRoom(d, v)
		if room == 0 {
			continue
		}
		c := l.frame(d.Vertex(v))
		mid := float64((c.x0 + c.x1) / 2)
		box := frameBox{x0: mid - b.high, x1: mid + b.high, y0: c.cy + b.off, y1: c.y1 + room}
		// bound: the detour's corners
		for k := 1; k < m && dt.nObs < detourObs; k++ {
			if meets(dt.path[k-1].X, dt.path[k-1].Y, dt.path[k].X, dt.path[k].Y, box) {
				dt.obs[dt.nObs], added = box, true
				dt.nObs++
				break
			}
		}
	}
	return added
}
