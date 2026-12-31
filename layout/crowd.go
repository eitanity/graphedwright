package layout

import (
	"math"

	gw "code.eitanity.com/graphedwright"
)

// Left to right, a label is drawn level at the middle of its edge, in
// the gap between two layers, which the label room (labelRoom) makes as
// wide as the label. Another edge that climbs across that gap at the
// label's height, as the others of a fan do beside the vertex they
// share, passes through it there. The renderer's placer
// (svg.PlaceLabels) moves such a label along its edge, or to the other
// side of its line, to where it is clear; so the gap needs only the room
// at which there is such a place. That room is found here from a sketch
// of what crosses the gap: the two layers stood as far apart as the room
// would put them, each segment across the gap drawn through the bends
// its ends would be given there (runPairs, clearance), as the line,
// curve or elbow its route draws, and the label's box tried at places
// along its edge on either side. The room tried runs from the label's
// own up to twice it, which is what the gap is given where no place is
// found, and where the sketch does not know the edge: an orthogonal
// one, whose label may be on its last leg, a curved one that climbs
// without a label run, one in a level with a placed vertex, whose layers
// lie where those are, or one with more than crowdMax segments beside
// it.

const (
	// crowdMax is the most segments beside a label that its room is
	// found among.
	crowdMax = 16
	// crowdSteps is how many rooms are tried, each a part of the
	// label's own wider than the last.
	crowdSteps = 16
	// crowdPlaces is how many places along its edge a label is tried
	// at, on each side of its line.
	crowdPlaces = 5
	// crowdRaw is the most points of a route across one gap, its ends
	// and a pair of bends at each; crowdCurve how many lines a curved
	// leg is sketched in; and crowdPts the most points of a sketch.
	crowdRaw   = 6
	crowdCurve = 6
	crowdPts   = 1 + (crowdRaw-1)*crowdCurve
	// crowdReach is how far across the flow from a labelled edge a
	// segment is taken to be beside its label: the label over its
	// line, a stereotype over that, and the spread of an end.
	crowdReach = 3 * labelLine
	// labelOver is how far a label's box stands off its line on its own
	// side, and labelUnder how far across it, each with room to spare.
	labelOver  = labelLine + 8
	labelUnder = 4
)

// crowdRoom gives a gap the room in which the label of an edge across
// it has a place clear of another edge that climbs across the gap at
// the label's height (clearRoom), left to right (top to bottom no edge
// has textW): an edge from a dummy beside one layer to a vertex well
// above or below it in the next, say.
func (l *Layouter) crowdRoom(d *gw.Document, opts Options) {
	l.layerWidths()
	for s := range l.s {
		e := l.segE[s]
		if l.textW[e] == 0 {
			continue
		}
		k := max(l.layer[l.segF[s]], l.layer[l.segT[s]])
		mid := float64((l.y[l.segF[s]] + l.y[l.segT[s]]) / 2)
		if l.climbedPast(s, k, mid) {
			l.lg[k] = math.Max(l.lg[k], l.clearRoom(d, s, k, opts))
		}
	}
}

// climbedPast reports whether a segment other than s's edge's, across
// the gap before layer k, climbs more than a line of text through the
// band a line of text either side of mid.
func (l *Layouter) climbedPast(s int, k int32, mid float64) bool {
	// bound: the level's segments
	for o := range l.s {
		if l.segE[o] == l.segE[s] || !l.across(o, k) {
			continue
		}
		y0, y1 := l.y[l.segF[o]], l.y[l.segT[o]]
		if math.Abs(y1-y0) > labelLine && math.Min(y0, y1) < mid+labelLine && math.Max(y0, y1) > mid-labelLine {
			return true
		}
	}
	return false
}

// across reports whether segment o crosses the gap before layer k, from
// the layer before it or to it.
func (l *Layouter) across(o int, k int32) bool {
	a, b := l.layer[l.segF[o]], l.layer[l.segT[o]]
	return max(a, b) == k && (a-b == 1 || b-a == 1)
}

// clearRoom is the least room, of those tried, for the gap before layer
// k in which the label of segment s's edge has a clear place (clearAt):
// from the label's own, or the gap's if that is more, by parts of the
// label's, and twice the label's where none has one or the sketch does
// not know the edge. The two layers are left standing where the last
// room tried put them, until placeLayers places them all.
func (l *Layouter) clearRoom(d *gw.Document, s int, k int32, opts Options) float64 {
	w := l.textW[l.segE[s]]
	n, ok := l.crowders(s, k)
	if !ok || l.anyPinned() {
		return 2 * w
	}
	l.sorted = true // no vertex is placed, as bends finds again
	base := math.Max(w, l.lg[k])
	// bound: crowdSteps
	for j := 0; j < crowdSteps && base+float64(float64(j)*w/crowdSteps) < 2*w; j++ {
		room := base + float64(float64(j)*w/crowdSteps)
		apart := l.standApart(k, room, opts)
		if l.clearAt(d, s, k, n, apart, opts.Grid) {
			return room
		}
	}
	return 2 * w
}

// standApart stands layer k as far from the layer before it as
// placeLayers would with the room in the gap between them, the earlier
// one's middle at x 0, each node of the two at its layer's; and returns
// how far apart their middles are.
func (l *Layouter) standApart(k int32, room float64, opts Options) float64 {
	step := math.Max(opts.Pitch, float64((l.lw[k-1]+l.lw[k])/2)+math.Max(columnGap, room)) + l.rg[k]
	l.lx[k-1], l.lx[k] = 0, float64(math.Ceil(step/opts.Grid)*opts.Grid)
	// bound: the nodes of two layers
	for p := l.keys[k-1]; p < l.keys[k+1]; p++ {
		l.x[l.order[p]] = l.lx[l.layer[l.order[p]]]
	}
	return l.lx[k]
}

// crowders gathers in crowd the segments of other edges across the gap
// before layer k that pass within crowdReach of segment s across the
// flow, and returns how many; ok is false for more than crowdMax.
func (l *Layouter) crowders(s int, k int32) (n int, ok bool) {
	lo := math.Min(l.y[l.segF[s]], l.y[l.segT[s]]) - crowdReach
	hi := math.Max(l.y[l.segF[s]], l.y[l.segT[s]]) + crowdReach
	// bound: the level's segments
	for o := range l.s {
		if l.segE[o] == l.segE[s] || !l.across(o, k) {
			continue
		}
		if math.Max(l.y[l.segF[o]], l.y[l.segT[o]]) < lo || math.Min(l.y[l.segF[o]], l.y[l.segT[o]]) > hi {
			continue
		}
		if n == crowdMax {
			return 0, false
		}
		l.crowd[n] = int32(o) //nolint:gosec // bounded by the segments
		n++
	}
	return n, true
}

// clearAt reports whether the label of segment s's edge has a place
// clear of the n segments gathered beside it (crowders), where the
// layers either side of the gap before layer k stand, apart from middle
// to middle (standApart): at one of crowdPlaces places along the
// stretch of its edge it is drawn on (labelLeg), on one side of its
// line or the other, its box over no node of either layer, and crossed
// by the sketch of none of the segments, nor over the label of one,
// taken to be at its middle, where the placer finds it unless it has
// moved it.
func (l *Layouter) clearAt(d *gw.Document, s int, k int32, n int, apart, g float64) bool {
	e := int(l.segE[s])
	a, b, ok := l.labelLeg(d, s, k, apart, g)
	if !ok {
		return false
	}
	var boxes [2 * crowdPlaces]gw.Viewport
	clear := uint(0)
	for p := range crowdPlaces {
		c := between(a, b, float64(p)/(crowdPlaces-1))
		for side := range 2 {
			box := l.labelBox(d, e, c, side)
			if !l.layerMeets(k-1, g, box) && !l.layerMeets(k, g, box) {
				boxes[2*p+side] = box
				clear |= 1 << (2*p + side)
			}
		}
	}
	own := l.endSpread(e, s)
	var raw [crowdRaw]gw.Point
	var pts [crowdPts]gw.Point
	// bound: crowdMax segments
	for c := 0; c < n && clear != 0; c++ {
		o := int(l.crowd[c])
		route := d.Route(gw.EdgeIndex(l.segE[o])) //nolint:gosec // bounded by the capacity
		m := l.rawRoute(d, o, k, g, &raw)
		text, labelled := l.middleBox(d, o, k, &raw, m)
		m = sketch(route, &raw, m, &pts)
		off := own + l.endSpread(int(l.segE[o]), o)
		for p, box := range boxes {
			box.Y, box.H = box.Y-off, box.H+float64(2*off)
			if clear&(1<<p) != 0 && (sketchMeets(&pts, m, box) || labelled && boxesMeet(box, text)) {
				clear &^= 1 << p
			}
		}
	}
	return clear != 0
}

// between is the point the part t of the way from a to b.
func between(a, b gw.Point, t float64) gw.Point {
	return gw.Point{X: a.X + float64((b.X-a.X)*t), Y: a.Y + float64((b.Y-a.Y)*t)}
}

// labelBox is the box the label of edge i takes with its middle at c on
// its line: over the line for side 0, under it for 1, or both for 2,
// with room to spare, a line more for its kind's stereotype, and for
// each line of the label after its first.
func (l *Layouter) labelBox(d *gw.Document, i int, c gw.Point, side int) gw.Viewport {
	e := gw.EdgeIndex(i) //nolint:gosec // bounded by the capacity
	over := labelOver + gw.MoreLines(d.EdgeLabelLines(e))
	if d.Kinds().Edge(d.Edge(e).Kind()).Stereotype() != "" {
		over += labelLine
	}
	box := gw.Viewport{X: c.X - float64(l.textW[i]/2), Y: c.Y - over, W: l.textW[i], H: over + labelUnder}
	switch side {
	case 1:
		box.Y = c.Y - labelUnder
	case 2:
		box.H = 2 * over
	}
	return box
}

// middleBox is the box of the label of segment o's edge where the
// renderer draws it unless the placer has moved it, on either side of
// its line: at the middle of the route with the n points raw between
// its ends' sides, or with bends the middle of its middle pair. ok is
// false for an edge without a label in the gap.
func (l *Layouter) middleBox(d *gw.Document, o int, k int32, raw *[crowdRaw]gw.Point, n int) (box gw.Viewport, ok bool) {
	i := int(l.segE[o])
	if l.textW[i] == 0 {
		return box, false
	}
	a, b := raw[0], raw[1]
	if n > 3 {
		a, b = raw[(n-2)/2|1], raw[(n-2)/2|1+1]
	} else if a.X != b.X {
		u, v := l.gapEnds(o, k)
		from, to := l.x[u]+float64(l.w[u]/2), l.x[v]-float64(l.w[v]/2)
		if a.X > b.X {
			from, to = to, from
		}
		a, b = between(a, b, float64((from-a.X)/(b.X-a.X))), between(a, b, float64((to-a.X)/(b.X-a.X)))
	}
	return l.labelBox(d, i, between(a, b, 0.5), 2), true
}

// boxesMeet reports whether two boxes share an inside.
func boxesMeet(a, b gw.Viewport) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// layerMeets reports whether box lies over a node of the layer, where
// it stands: a vertex, or the band a dummy's route runs level across,
// half a grid step out either side.
func (l *Layouter) layerMeets(layer int32, g float64, box gw.Viewport) bool {
	// bound: the nodes of one layer
	for p := l.keys[layer]; p < l.keys[layer+1]; p++ {
		n := l.order[p]
		w, h := l.w[n], l.h[n]
		if int(n) >= l.realN {
			w, h = l.lw[layer]+g, math.Max(h, labelUnder)
		}
		if boxesMeet(box, gw.Viewport{X: l.x[n] - float64(w/2), Y: l.y[n] - float64(h/2), W: w, H: h}) {
			return true
		}
	}
	return false
}

// endSpread is how far off the middle of a side an end of edge i at a
// node of its segment o may be drawn (endSpreads): the further of the
// two, and nothing at a dummy. Where among the others at its side an end
// is drawn is found from the routes, which the sketch is made before; so
// a label's box is taken to be as much nearer each segment beside it,
// either way, as its own edge's ends and the segment's spread.
func (l *Layouter) endSpread(i, o int) float64 {
	sp := 0.0
	for _, n := range [2]int32{l.segF[o], l.segT[o]} {
		switch n {
		case l.eFrom[i]:
			sp = math.Max(sp, l.spread[2*i])
		case l.eTo[i]:
			sp = math.Max(sp, l.spread[2*i+1])
		}
	}
	return sp
}

// sketchMeets reports whether the line through the first n points of
// pts passes through the inside of box.
func sketchMeets(pts *[crowdPts]gw.Point, n int, box gw.Viewport) bool {
	// bound: crowdPts points
	for i := 1; i < n; i++ {
		if segmentMeets(pts[i-1], pts[i], box) {
			return true
		}
	}
	return false
}

// segmentMeets reports whether the segment from p to q passes through
// the inside of box, by clipping it to the box.
func segmentMeets(p, q gw.Point, box gw.Viewport) bool {
	lo, hi := 0.0, 1.0
	dx, dy := q.X-p.X, q.Y-p.Y
	for _, c := range [4][2]float64{{-dx, p.X - box.X}, {dx, box.X + box.W - p.X}, {-dy, p.Y - box.Y}, {dy, box.Y + box.H - p.Y}} {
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

// labelLeg is the stretch along which the middle of the label of
// segment s's edge may lie, from a to b: the longest leg of its route
// across the gap before layer k that is a line, as every leg of a
// straight edge is, and one of a curved edge whose ends are within a
// line of text of level; between its ends' sides, less half the label at
// either end. ok is false for an orthogonal edge, and one with no such
// stretch as long as its label.
func (l *Layouter) labelLeg(d *gw.Document, s int, k int32, apart, g float64) (a, b gw.Point, ok bool) {
	i := int(l.segE[s])
	route := d.Route(gw.EdgeIndex(i)) //nolint:gosec // bounded by the capacity
	if route == gw.Orthogonal {
		return a, b, false
	}
	var raw [crowdRaw]gw.Point
	n := l.rawRoute(d, s, k, g, &raw)
	// bound: crowdRaw points
	for j := 1; j < n; j++ {
		p, q := raw[j-1], raw[j]
		if p.X > q.X {
			p, q = q, p
		}
		if (route == gw.Straight || math.Abs(p.Y-q.Y) <= labelLine) && q.X-p.X > b.X-a.X {
			a, b = p, q
		}
	}
	if a.X == b.X {
		return a, b, false
	}
	u, v := l.gapEnds(s, k)
	half := float64(l.textW[i] / 2)
	from, to := math.Max(a.X, float64(l.w[u]/2))+half, math.Min(b.X, apart-float64(l.w[v]/2))-half
	a, b = between(a, b, float64((from-a.X)/(b.X-a.X))), between(a, b, float64((to-a.X)/(b.X-a.X)))
	return a, b, from <= to
}

// gapEnds are the nodes of segment o in the layer before the gap before
// layer k and in layer k, whichever way the segment runs.
func (l *Layouter) gapEnds(o int, k int32) (before, after int32) {
	if l.layer[l.segF[o]] == k {
		return l.segT[o], l.segF[o]
	}
	return l.segF[o], l.segT[o]
}

// rawRoute puts in raw the points of the route of segment o across the
// gap before layer k, where the two layers stand (standApart), and
// returns how many: for an edge between the two, its ends and the pair
// of bends each is given, a label run or one that clears its band
// (runPairs); for a segment of a long edge, from one end to the other,
// a dummy's bend at its band's side, and a vertex with the pair that
// clears its band, if it needs one; all in the frame.
func (l *Layouter) rawRoute(d *gw.Document, o int, k int32, g float64, raw *[crowdRaw]gw.Point) int {
	i := int(l.segE[o])
	route := d.Kinds().Edge(d.Edge(gw.EdgeIndex(i)).Kind()).Route() //nolint:gosec // bounded by the capacity
	if l.dN[i] != 0 {
		u, v := l.gapEnds(o, k)
		return l.rawEnd(v, u, g, route, raw, l.rawEnd(u, v, g, route, raw, 0, false), true)
	}
	run := l.lRun[i] // runPairs records the run, which bends finds again
	sIn, sOut, sOK, tIn, tOut, tOK := l.runPairs(d, i, g, route)
	l.lRun[i] = run
	raw[0] = l.endAt(l.eFrom[i], l.eTo[i], route)
	n := 1
	if sOK {
		raw[n], raw[n+1] = l.framed(sIn), l.framed(sOut)
		n += 2
	}
	if tOK {
		raw[n], raw[n+1] = l.framed(tOut), l.framed(tIn)
		n += 2
	}
	raw[n] = l.endAt(l.eTo[i], l.eFrom[i], route)
	if route == gw.Straight {
		raw[0], _ = l.leaves(d, l.eFrom[i], raw[1])
		raw[n], _ = l.leaves(d, l.eTo[i], raw[n-1])
	}
	return n + 1
}

// rawEnd adds to raw from n the points of a long edge's route at node
// end of a segment toward its other node: a dummy's bend at the side of
// its band, as dummyBends puts it, or a vertex's end and the pair of
// bends that clears its band (clearance), if any; last, for the end the
// points run to, in that order. It returns how many points there then
// are.
func (l *Layouter) rawEnd(end, toward int32, g float64, route gw.Route, raw *[crowdRaw]gw.Point, n int, last bool) int {
	if int(end) >= l.realN {
		k := l.layer[end]
		x := math.Ceil((l.lx[k]+float64(l.lw[k]/2)+float64(g/2))/g) * g
		if l.layer[toward] < k {
			x = math.Floor((l.lx[k]-float64(l.lw[k]/2)-float64(g/2))/g) * g
		}
		raw[n] = gw.Point{X: x, Y: math.Round(l.y[end]/g) * g}
		return n + 1
	}
	in, out, ok := l.clearance(end, toward, l.x[toward], l.y[toward], g, route, true)
	at := l.endAt(end, toward, route)
	switch {
	case !ok:
		raw[n] = at
		return n + 1
	case last:
		raw[n], raw[n+1], raw[n+2] = l.framed(out), l.framed(in), at
	default:
		raw[n], raw[n+1], raw[n+2] = at, l.framed(in), l.framed(out)
	}
	return n + 3
}

// framed is a point of the level's axes, as a pair of bends is given,
// in the frame.
func (l *Layouter) framed(p gw.Point) gw.Point {
	x, y := l.swap(p.X, p.Y)
	return gw.Point{X: x, Y: y}
}

// endAt is where a route leaves vertex end toward node toward: its
// middle for a straight one, which is drawn from there, and the middle
// of its side for another.
func (l *Layouter) endAt(end, toward int32, route gw.Route) gw.Point {
	if route == gw.Straight {
		return gw.Point{X: l.x[end], Y: l.y[end]}
	}
	if l.layer[toward] < l.layer[end] {
		return gw.Point{X: l.x[end] - float64(l.w[end]/2), Y: l.y[end]}
	}
	return gw.Point{X: l.x[end] + float64(l.w[end]/2), Y: l.y[end]}
}

// sketch draws the route through the n points raw into pts, each leg as
// the renderer draws it, and returns how many points it has.
func sketch(route gw.Route, raw *[crowdRaw]gw.Point, n int, pts *[crowdPts]gw.Point) int {
	pts[0] = raw[0]
	m := 1
	// bound: crowdRaw points
	for j := 1; j < n; j++ {
		m = sketchLeg(route, raw[j-1], raw[j], pts, m)
	}
	return m
}

// sketchLeg adds to pts from n the points after p of a leg drawn from p
// to q by the route, as the renderer draws it: a line, an elbow turning
// halfway, or a curve with level tangents in crowdCurve lines; and
// returns how many points there then are.
func sketchLeg(route gw.Route, p, q gw.Point, pts *[crowdPts]gw.Point, n int) int {
	mid := float64((p.X + q.X) / 2)
	switch {
	case p.X == q.X || p.Y == q.Y:
	case route == gw.Orthogonal:
		pts[n], pts[n+1] = gw.Point{X: mid, Y: p.Y}, gw.Point{X: mid, Y: q.Y}
		n += 2
	case route == gw.Curve:
		// Both controls lie at the middle, each level with its end.
		for j := 1; j < crowdCurve; j++ {
			t := float64(j) / crowdCurve
			u := 1 - t
			pts[n] = gw.Point{
				X: float64(u*u*u*p.X) + float64(3*u*t*mid) + float64(t*t*t*q.X),
				Y: float64(u*u*float64(u+float64(3*t))*p.Y) + float64(t*t*float64(t+float64(3*u))*q.Y),
			}
			n++
		}
	}
	pts[n] = q
	return n + 1
}
