package layout

import (
	"math"
	"unicode/utf8"

	gw "code.eitanity.com/graphedwright"
)

// Top to bottom, text lies across the flow, where a layer stands its
// nodes a gap apart: a label is drawn beside its edge's line, and the
// name of a shape that has it below is drawn beside the shape
// (gw.Document.LabelBeside), out of the way of the edges that leave it.
// Neither is a node's own size, so each node has the room past its
// side, after it in its layer, that the node after it stays clear of
// (flank).
//
// A name beside its shape always has its room (flankNames). A label has
// the room only where it has no clear place without it, so that a
// drawing whose labels are clear stays as it is: once the level has its
// coordinates, the labels across each gap are placed in a sketch as the
// renderer's placer (svg.PlaceLabels) places them, in the order of
// their edges, each at its middle or the nearest place along its line,
// on either side, where it is over no node, name, line or label placed
// before it (flankClear). Where one has no such place, as the labels of
// edges that fan out of one vertex to boxes side by side have none when
// they are wider than the boxes, every labelled straight edge across
// that gap is given a run straight along the flow at one of its ends, as long as
// its label is high, through a pair of bends there (flankRun), and that
// end's node the room past its side for the label, which is drawn level
// beside the run; the gap is made long enough for the runs and the
// lines from them to the far ends (flankRuns), and the level is given
// its coordinates again. The run is at the end in the later layer, or
// in the earlier one where several labelled edges meet at the later
// end and this is the only one at the earlier: where the edges beside
// it are furthest from it.

const (
	// flankMax is the most segments across a gap that its labels are
	// placed among; a gap with more is left as it is.
	flankMax = 48
	// flankOff is how far from its line the renderer draws a label, and
	// flankSlack what a label's box is taken to be larger by on every
	// side: a vertex is sketched as its box, and an end at its middle.
	flankOff   = 2
	flankSlack = 3
	// flankSteps, flankStep and flankEnds are the places the placer
	// tries a label at: so many either side of its middle, each this
	// part of its route further, and none nearer either end than this.
	flankSteps = 38
	flankStep  = 0.025
	flankEnds  = 0.02
	// flankSlant is the room along the flow a gap keeps for the lines
	// from the runs beside its labels to their far ends.
	flankSlant = 24
	// flankHigh is the height of a label's box, a line and room either
	// side, as the renderer has it.
	flankHigh = labelLine + 4
)

// flankNames gives each vertex of the level whose name is drawn beside
// it the room past its side for it, and clears what the last level
// left: the other rooms and the runs beside labels.
func (l *Layouter) flankNames(d *gw.Document) {
	clear(l.flank[:l.realN])
	clear(l.fRun[:l.edges])
	if !l.down {
		return
	}
	for i := range l.realN {
		if l.liveReal[i] {
			l.flank[i] = flankName(d, gw.VertexIndex(i)) //nolint:gosec // bounded by the capacity
		}
	}
}

// flankName is the room past the side of vertex v that its name beside
// it takes, with its keyword: none for a vertex with neither, or whose
// name is not drawn beside it.
func flankName(d *gw.Document, v gw.VertexIndex) float64 {
	if !d.LabelBeside(v) {
		return 0
	}
	chars := max(d.VertexLabelRunes(v), utf8.RuneCountInString(d.Kinds().Vertex(d.Vertex(v).Kind()).Keyword()))
	if chars == 0 {
		return 0
	}
	return gw.LabelBesideGap + float64(float64(chars)*labelChar)
}

// flankNameHeight is the height the name beside vertex v takes with
// its keyword: a line each, and one for each line of the name after
// its first.
func flankNameHeight(d *gw.Document, v gw.VertexIndex) float64 {
	h := labelLine + gw.MoreLines(d.VertexLabelLines(v))
	if d.Kinds().Vertex(d.Vertex(v).Kind()).Keyword() != "" {
		h += labelLine
	}
	return h
}

// flankOf is the room past node v's side: a vertex's, and none for a
// dummy.
func (l *Layouter) flankOf(v int32) float64 {
	if int(v) >= l.realN {
		return 0
	}
	return l.flank[v]
}

// flankAcross is the room past vertex i's side in the document's axes:
// down it for y, as left to right, or right of it, as top to bottom.
func (l *Layouter) flankAcross(i int, y bool) float64 {
	if l.down == y {
		return 0
	}
	return l.flank[i]
}

// flankRoom gives the labelled edges across each gap in which a label
// has no clear place a run beside it and the room for it (flankRuns),
// and reports whether it gave any: the level then needs its coordinates
// again. A level with a placed vertex, whose layers lie where those
// are, is left as it is.
func (l *Layouter) flankRoom(d *gw.Document, opts Options) bool {
	if l.anyPinned() {
		return false
	}
	l.sorted = true // no vertex is placed, as bends finds again
	given := false
	// bound: the layers
	for k := int32(1); int(k) < l.layers; k++ {
		n, ok := l.flankGather(d, k, opts.Grid)
		if ok && !l.flankClear(d, k, n, opts.Grid) {
			l.flankRuns(d, k, n, opts)
			given = true
		}
	}
	return given
}

// flankGather sketches the segments across the gap before layer k, each
// through the bends its ends would be given (rawRoute), with the label
// of each that has one beside its line where the renderer first draws
// it, and returns how many there are; ok is false where none has a
// label, or there are more than flankMax, or than the scratch the
// sketches are kept in, bary, which nothing else uses between two
// placings, has room for.
func (l *Layouter) flankGather(d *gw.Document, k int32, g float64) (n int, ok bool) {
	var raw [crowdRaw]gw.Point
	var pts [crowdPts]gw.Point
	for o := range l.s {
		if !l.across(o, k) {
			continue
		}
		if n == flankMax || 2*crowdPts*(n+1) > len(l.bary) {
			return 0, false
		}
		i := int(l.segE[o])
		m := l.rawRoute(d, o, k, g, &raw)
		l.fSeg[n], l.fBox[n] = int32(o), gw.Viewport{}                   //nolint:gosec // bounded by the segments
		l.fN[n] = int32(sketch(d.Route(gw.EdgeIndex(i)), &raw, m, &pts)) //nolint:gosec // bounded by crowdPts and the capacity
		// bound: crowdPts points
		for j := 0; j < int(l.fN[n]); j++ {
			l.bary[2*(n*crowdPts+j)], l.bary[2*(n*crowdPts+j)+1] = pts[j].X, pts[j].Y
		}
		if l.flankLabelled(d, o) {
			l.clipped(i, &raw, m)
			l.fBox[n], ok = l.flankBox(d, i, flankAt(&raw, m, flankMiddle(m)), 1), true
		}
		n++
	}
	return n, ok
}

// flankLabelled reports whether segment o is a straight edge between
// adjacent layers with a label or its kind's stereotype drawn beside its
// line, which the placer may move: not one at a port, nor one run on
// into a container to what it holds, nor one of several between the
// same two vertices, each in a lane with its label at its
// lane's point. A curved or orthogonal edge that climbs has a label run
// (labelrun.go), along which its label is turned.
func (l *Layouter) flankLabelled(d *gw.Document, o int) bool {
	i := int(l.segE[o])
	e := gw.EdgeIndex(i) //nolint:gosec // bounded by the capacity
	x := d.Edge(e)
	if l.dN[i] != 0 || d.Route(e) != gw.Straight || x.FromPort() != gw.None || x.ToPort() != gw.None {
		return false
	}
	if l.eFrom[i] != int32(x.From()) || l.eTo[i] != int32(x.To()) {
		return false
	}
	if _, lanes := d.Parallel(e); lanes > 1 {
		return false
	}
	return d.EdgeLabelRunes(e) > 0 || d.Kinds().Edge(x.Kind()).Stereotype() != ""
}

// clipped brings the ends of straight edge i's route, the n points raw,
// from the middles of its vertices, where rawRoute has them, to their
// boxes' sides, where the renderer starts and ends it.
func (l *Layouter) clipped(i int, raw *[crowdRaw]gw.Point, n int) {
	raw[0] = l.boxExit(l.eFrom[i], raw[1])
	raw[n-1] = l.boxExit(l.eTo[i], raw[n-2])
}

// boxExit is where the line from the middle of node v to p leaves v's
// box, or p where it does not.
func (l *Layouter) boxExit(v int32, p gw.Point) gw.Point {
	c := gw.Point{X: l.x[v], Y: l.y[v]}
	t := 1.0
	if dx := math.Abs(p.X - c.X); dx > 0 {
		t = math.Min(t, float64(l.w[v]/2)/dx)
	}
	if dy := math.Abs(p.Y - c.Y); dy > 0 {
		t = math.Min(t, float64(l.h[v]/2)/dy)
	}
	return between(c, p, t)
}

// flankAt is the point the part t of the way along the route through
// the n points raw, each leg an equal share and taken as a line, as the
// renderer has a label's place.
func flankAt(raw *[crowdRaw]gw.Point, n int, t float64) gw.Point {
	s := float64(t * float64(n-1))
	k := min(int(s), n-2)
	return between(raw[k], raw[k+1], s-float64(k))
}

// flankMiddle is where along a route of n points the renderer first
// draws its label: its middle, or with a pair of bends or more the
// middle of its middle pair.
func flankMiddle(n int) float64 {
	bends := n - 2
	if bends < 2 {
		return 0.5
	}
	return float64(float64(bends/2|1)+0.5) / float64(bends+1)
}

// flankBox is the box, in the frame, of the texts of edge i drawn level
// beside its line at c: after it across the flow for side 1 and before
// it for -1, as wide as the longer of its label and its kind's
// stereotype, as high as the label's lines, and a line more for the
// stereotype over them; with flankSlack to spare.
func (l *Layouter) flankBox(d *gw.Document, i int, c gw.Point, side int) gw.Viewport {
	e := gw.EdgeIndex(i) //nolint:gosec // bounded by the capacity
	w, high := flankWide(d, e), flankHigh+gw.MoreLines(d.EdgeLabelLines(e))
	box := gw.Viewport{X: c.X - float64(high/2) - flankSlack, Y: c.Y + flankOff - flankSlack, W: high + 2*flankSlack, H: w + 2*flankSlack}
	if d.Kinds().Edge(d.Edge(e).Kind()).Stereotype() != "" {
		box.X, box.W = box.X-labelLine, box.W+labelLine
	}
	if side < 0 {
		box.Y = c.Y - flankOff - w - flankSlack
	}
	return box
}

// flankWide is the width of edge e's texts as drawn.
func flankWide(d *gw.Document, e gw.EdgeIndex) float64 {
	chars := max(d.EdgeLabelRunes(e), utf8.RuneCountInString(d.Kinds().Edge(d.Edge(e).Kind()).Stereotype()))
	return float64(float64(chars)*labelChar) + labelPad
}

// flankClear reports whether every label among the n segments gathered
// across the gap before layer k has a clear place: where it is, or
// where the placer would move it (flankMove).
func (l *Layouter) flankClear(d *gw.Document, k int32, n int, g float64) bool {
	for c := range n {
		if l.fBox[c].W == 0 {
			continue
		}
		if l.flankCrossed(d, k, n, c, l.fBox[c], g) && !l.flankMove(d, k, n, c, g) {
			return false
		}
	}
	return true
}

// flankCrossed reports whether box, for the label of the c-th of the n
// segments gathered across the gap before layer k, lies over a node of
// either layer or a name beside one, is crossed by another segment's
// line, or lies over another's label where that now is.
func (l *Layouter) flankCrossed(d *gw.Document, k int32, n, c int, box gw.Viewport, g float64) bool {
	if l.flankMeets(d, k-1, g, box) || l.flankMeets(d, k, g, box) {
		return true
	}
	for j := range n {
		if j == c {
			continue
		}
		if l.flankLine(j, box) || l.fBox[j].W != 0 && boxesMeet(box, l.fBox[j]) {
			return true
		}
	}
	return false
}

// flankLine reports whether the sketch of the j-th segment gathered
// passes through the inside of box.
func (l *Layouter) flankLine(j int, box gw.Viewport) bool {
	at := 2 * j * crowdPts
	// bound: crowdPts points
	for p := 1; p < int(l.fN[j]); p++ {
		if segmentMeets(gw.Point{X: l.bary[at+2*p-2], Y: l.bary[at+2*p-1]}, gw.Point{X: l.bary[at+2*p], Y: l.bary[at+2*p+1]}, box) {
			return true
		}
	}
	return false
}

// flankMeets reports whether box lies over a node of the layer
// (layerMeets), or over the name drawn beside one of its vertices.
func (l *Layouter) flankMeets(d *gw.Document, layer int32, g float64, box gw.Viewport) bool {
	if l.layerMeets(layer, g, box) {
		return true
	}
	// bound: the nodes of one layer
	for p := l.keys[layer]; p < l.keys[layer+1]; p++ {
		v := l.order[p]
		if int(v) >= l.realN {
			continue
		}
		if room := flankName(d, gw.VertexIndex(v)); room > 0 && boxesMeet(box, gw.Viewport{X: l.x[v] - float64(l.w[v]/2), Y: l.y[v] + float64(l.h[v]/2), W: l.w[v], H: room}) {
			return true
		}
	}
	return false
}

// flankMove moves the label of the c-th of the n segments gathered
// across the gap before layer k to the first place the placer would
// try, out from its middle and toward its target first, on its own side
// and then the other, where it is clear (flankCrossed), and reports
// whether there is one.
func (l *Layouter) flankMove(d *gw.Document, k int32, n, c int, g float64) bool {
	o := int(l.fSeg[c])
	i := int(l.segE[o])
	var raw [crowdRaw]gw.Point
	m := l.rawRoute(d, o, k, g, &raw)
	l.clipped(i, &raw, m)
	t0 := flankMiddle(m)
	// bound: flankSteps places either side of the middle
	for step := 0; step <= flankSteps; step++ {
		for _, sign := range [2]float64{1, -1} {
			t := t0 + float64(sign*float64(step)*flankStep)
			if t < flankEnds || t > 1-flankEnds {
				continue
			}
			at := flankAt(&raw, m, t)
			for _, side := range [2]int{1, -1} {
				if box := l.flankBox(d, i, at, side); !l.flankCrossed(d, k, n, c, box, g) {
					l.fBox[c] = box
					return true
				}
			}
		}
	}
	return false
}

// flankRuns gives each labelled edge among the n segments gathered
// across the gap before layer k a run beside its label, at the end
// flankEnd chooses, that end's node the room past its side that the
// label takes there, less the gap the next node keeps anyway and what
// the label may reach over it (flankInto), and the gap the room along
// the flow for the longest of the runs, a grid step off its node, and
// the lines on from them.
func (l *Layouter) flankRuns(d *gw.Document, k int32, n int, opts Options) {
	for c := range n {
		if l.fBox[c].W == 0 {
			continue
		}
		i := int(l.segE[l.fSeg[c]])
		node := l.flankEnd(k, n, c)
		e := gw.EdgeIndex(i) //nolint:gosec // bounded by the capacity
		room := flankOff + flankWide(d, e) + labelPad - float64(l.h[node]/2) - opts.Gap - l.flankInto(node, opts.Grid)
		l.flank[node] = math.Max(l.flank[node], room)
		l.fRun[i] = 2
		if node == l.eFrom[i] {
			l.fRun[i] = 1
		}
		l.lg[k] = math.Max(l.lg[k], opts.Grid+flankLength(d, e, opts.Grid)+flankSlant)
	}
}

// flankInto is how far over the node after node v in its layer a label
// beside a run at v may reach: half the narrowest node of the layer
// across the flow, a dummy's nothing, since the run into the next node
// is at its middle; but nothing where v is shorter along the flow than
// its layer's band by more than the grid step g, as a node beside it may
// then stand out along the flow as far as the label.
func (l *Layouter) flankInto(v int32, g float64) float64 {
	k := l.layer[v]
	if l.w[v] < l.lw[k]-g {
		return 0
	}
	least := math.Inf(1)
	// bound: the nodes of one layer
	for p := l.keys[k]; p < l.keys[k+1]; p++ {
		least = math.Min(least, float64(l.h[l.order[p]]/2))
	}
	return least
}

// flankEnd is the node at which the label of the c-th of the n segments
// gathered across the gap before layer k has its run: the one in layer
// k, or the one in the layer before where another labelled segment
// shares the later node and none the earlier.
func (l *Layouter) flankEnd(k int32, n, c int) int32 {
	before, after := l.gapEnds(int(l.fSeg[c]), k)
	sharedBefore, sharedAfter := false, false
	for j := range n {
		if j == c || l.fBox[j].W == 0 {
			continue
		}
		b, a := l.gapEnds(int(l.fSeg[j]), k)
		sharedBefore, sharedAfter = sharedBefore || b == before, sharedAfter || a == after
	}
	if sharedAfter && !sharedBefore {
		return before
	}
	return after
}

// flankLength is how long the run beside edge e's label is, between its
// pair of bends: the height of its texts and a little room; but with
// the grid step g from its node, shorter than its label is long, a run
// as long as which the renderer turns the label along.
func flankLength(d *gw.Document, e gw.EdgeIndex, g float64) float64 {
	high := flankHigh + gw.MoreLines(d.EdgeLabelLines(e)) + labelPad
	if d.Kinds().Edge(d.Edge(e).Kind()).Stereotype() != "" {
		high += labelLine
	}
	turned := float64(float64(d.EdgeLabelRunes(e))*labelChar) + 2*labelPad
	return math.Max(g, math.Min(high, turned-1-g))
}

// flankRun is the pair of bends of the run beside edge i's label, at
// its source for end 0 or its target for end 1: the inner a grid step
// out of that end's node and the outer flankLength further, or at the
// edge of the node's band if that is further, where a route clears the
// layer's other nodes (clearance); both at the end's height. ok is
// false where the two ends are in line, within half a grid step: the
// edge is then straight along the flow as it is.
func (l *Layouter) flankRun(d *gw.Document, i int, g float64) (end int, inner, outer gw.Point, ok bool) {
	end = int(l.fRun[i]) - 1
	node, toward := l.eFrom[i], l.eTo[i]
	if end == 1 {
		node, toward = toward, node
	}
	if math.Abs(l.y[node]-l.y[toward]) < g/2 {
		return end, inner, outer, false
	}
	dir := 1.0
	if l.layer[toward] < l.layer[node] {
		dir = -1
	}
	exit := l.x[node] + float64(dir*float64(l.w[node]/2))
	far := exit + float64(dir*(g+flankLength(d, gw.EdgeIndex(i), g))) //nolint:gosec // bounded by the capacity
	k := l.layer[node]
	edge := l.lx[k] + float64(dir*(float64(l.lw[k]/2)+float64(g/2)))
	if dir > 0 {
		far = math.Max(far, math.Ceil(edge/g)*g)
	} else {
		far = math.Min(far, math.Floor(edge/g)*g)
	}
	x, y := l.swap(exit+float64(dir*g), l.y[node])
	inner = gw.Point{X: x, Y: y}
	x, y = l.swap(far, l.y[node])
	return end, inner, gw.Point{X: x, Y: y}, true
}
