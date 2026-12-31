package svg

import (
	"math"

	gw "code.eitanity.com/graphedwright"
)

// A vertex's position is its centre; its shape is drawn around it. The
// geometry here is shared by the renderer and the hit test, so that a
// point names the element that was drawn there.

// portRadius is the radius of a port's circle and of its hit region.
const portRadius = 4

// edgeTolerance is how far from an edge's path a point still hits it.
const edgeTolerance = 4

// outlineBand is how far either side of the outline of a vertex without
// ports a point starts an edge rather than a drag.
const outlineBand = 6

// edgeSamples is the number of segments an edge's path is sampled into
// for the hit test.
const edgeSamples = 16

// portAt is the absolute position of port p of vertex v: ports on a side
// are spaced evenly along it, the side turned with a turned vertex.
func portAt(v gw.VertexView, p gw.PortIndex, turned bool) gw.Point {
	ports, pos := v.Ports(), v.Pos()
	side := ports.At(int(p)).Side
	n, k := 0, 0
	for i := range ports.Len() {
		if ports.At(i).Side == side {
			if gw.PortIndex(i) == p { //nolint:gosec // bounded by the ports per vertex
				k = n
			}
			n++
		}
	}
	return sidePoint(pos, v.Size(), turnSide(side, turned), k, n)
}

// turnSide is the side a port is drawn on: its own, or for a turned
// vertex, left as top and right as bottom, and back.
func turnSide(s gw.Side, turned bool) gw.Side {
	if !turned {
		return s
	}
	switch s {
	case gw.Left:
		return gw.Top
	case gw.Top:
		return gw.Left
	case gw.Right:
		return gw.Bottom
	case gw.Bottom:
		return gw.Right
	}
	return s
}

// sidePoint is where the kth of n ports on a side of a vertex at pos of
// the size is: the side divided evenly among them.
func sidePoint(pos gw.Point, size gw.Size, side gw.Side, k, n int) gw.Point {
	t := float64(k+1) / float64(n+1)
	w, h := size.W, size.H
	switch side {
	case gw.Left:
		return gw.Point{X: pos.X - float64(w/2), Y: pos.Y - float64(h/2) + float64(h*t)}
	case gw.Right:
		return gw.Point{X: pos.X + float64(w/2), Y: pos.Y - float64(h/2) + float64(h*t)}
	case gw.Top:
		return gw.Point{X: pos.X - float64(w/2) + float64(w*t), Y: pos.Y - float64(h/2)}
	case gw.Bottom:
		return gw.Point{X: pos.X - float64(w/2) + float64(w*t), Y: pos.Y + float64(h/2)}
	}
	return pos
}

// ends are the points an edge leaves from and arrives at: its ports, or
// without them, for a straight edge, where the line towards the other
// end, or towards the nearest of the points it passes through, leaves
// each shape, clear of the texts beside it (besideExit), and for a curve
// or an elbow the right and left edge centres, or the bottom and top in
// a top-to-bottom flow, the way the layers run; for a backward edge, the
// left and right, or the top and bottom. Where more than one edge is
// drawn to one side, each end is moved along it by its offset
// (gw.Document.EndOffset) and in to the shape's outline.
func ends(d *gw.Document, i gw.EdgeIndex, through gw.PointList) (a, b gw.Point) {
	e := shownEdge(d, i)
	from, to := d.Vertex(e.From()), d.Vertex(e.To())
	if d.Route(i) == gw.Straight && e.From() != e.To() {
		a, b = from.Pos(), to.Pos()
		if e.FromPort() != gw.None {
			a = portOn(d, e.From(), e.FromPort())
		}
		if e.ToPort() != gw.None {
			b = portOn(d, e.To(), e.ToPort())
		}
		ta, tb := b, a
		if n := through.Len(); n > 0 {
			ta, tb = through.At(0), through.At(n-1)
		}
		ca, cb := a, b
		if e.FromPort() == gw.None {
			ca = besideExit(d, e, e.From(), ta)
		}
		if e.ToPort() == gw.None {
			cb = besideExit(d, e, e.To(), tb)
		}
		return ca, cb
	}
	down := d.Flow() == gw.TopToBottom
	fromH, fromW, toH, toW := float64(from.Size().H/2), float64(from.Size().W/2), float64(to.Size().H/2), float64(to.Size().W/2)
	if backward(d, e) {
		fromH, fromW, toH, toW = -fromH, -fromW, -toH, -toW
	}
	switch {
	case e.FromPort() != gw.None:
		a = portOn(d, e.From(), e.FromPort())
	case down:
		a = spread(d, from, gw.Point{X: from.Pos().X + d.EndOffset(i, false), Y: from.Pos().Y + fromH}, down)
	default:
		a = spread(d, from, gw.Point{X: from.Pos().X + fromW, Y: from.Pos().Y + d.EndOffset(i, false)}, down)
	}
	switch {
	case e.ToPort() != gw.None:
		b = portOn(d, e.To(), e.ToPort())
	case down:
		b = spread(d, to, gw.Point{X: to.Pos().X + d.EndOffset(i, true), Y: to.Pos().Y - toH}, down)
	default:
		b = spread(d, to, gw.Point{X: to.Pos().X - toW, Y: to.Pos().Y + d.EndOffset(i, true)}, down)
	}
	return enclosedEnds(d, e, through, a, b, down)
}

// besideExit is where a straight edge between vertex i and p is drawn
// from: where the line from its middle leaves its shape, or where that
// line would pass through the texts beside the shape, the middle of its
// foot or its top (gw.Document.LabelBesideExit). An edge between a
// container and what it holds comes in from the container's side, not
// from its middle, and keeps to the outline.
func besideExit(d *gw.Document, e shown, i gw.VertexIndex, p gw.Point) gw.Point {
	v := d.Vertex(i)
	c := v.Pos()
	side := d.LabelBesideExit(i, p.X-c.X, p.Y-c.Y)
	if side == 0 || d.Enclosing(e.From(), e.To()) != 0 {
		return vertexClip(d, v, p)
	}
	return spread(d, v, gw.Point{X: c.X, Y: c.Y + float64(float64(side)*v.Size().H/2)}, true)
}

// enclosedEnds is the ends a and b of edge e through its bends, with the
// container's moved, for one between a container and what it holds
// (gw.Document.Enclosing), to the container's side facing back, for one
// in, or on, for one out, level with the bend next to it, or with no
// bends the other end.
func enclosedEnds(d *gw.Document, e shown, through gw.PointList, a, b gw.Point, down bool) (gw.Point, gw.Point) {
	n := through.Len()
	switch d.Enclosing(e.From(), e.To()) {
	case 1:
		next := b
		if n > 0 {
			next = through.At(0)
		}
		a = onSide(d.Vertex(e.From()), next, -1, down)
	case -1:
		prev := a
		if n > 0 {
			prev = through.At(n - 1)
		}
		b = onSide(d.Vertex(e.To()), prev, 1, down)
	}
	return a, b
}

// onSide is the point on the side of vertex v facing back along the
// flow, way -1, or on, 1, level with p.
func onSide(v gw.VertexView, p gw.Point, way float64, down bool) gw.Point {
	if down {
		return gw.Point{X: p.X, Y: v.Pos().Y + float64(way*float64(v.Size().H/2))}
	}
	return gw.Point{X: v.Pos().X + float64(way*float64(v.Size().W/2)), Y: p.Y}
}

// spread is an end at q on a side of vertex v, moved off the side's
// middle across the flow by its offset, brought in along the flow to
// the shape's outline.
func spread(d *gw.Document, v gw.VertexView, q gw.Point, down bool) gw.Point {
	in := gw.Point{X: v.Pos().X, Y: q.Y}
	if down {
		in = gw.Point{X: q.X, Y: v.Pos().Y}
	}
	return toOutline(d, v, q, in)
}

// toOutline is where the line from q, on the vertex's box, in to the
// point in meets the shape's outline, by bisection: q itself when it is
// on or inside the outline, or when in is outside it, as where the line
// misses the shape.
func toOutline(d *gw.Document, v gw.VertexView, q, in gw.Point) gw.Point {
	if vertexOutlineDistance(d, v, q) <= 0 || vertexOutlineDistance(d, v, in) > 0 {
		return q
	}
	out := q
	// bound: outlineSteps
	for range outlineSteps {
		mid := gw.Point{X: (out.X + in.X) / 2, Y: (out.Y + in.Y) / 2}
		if vertexOutlineDistance(d, v, mid) > 0 {
			out = mid
		} else {
			in = mid
		}
	}
	return in
}

// backward reports whether an edge runs against the layers, to a vertex
// earlier in the flow than the one it leaves. It leaves the near side of
// its vertex and arrives at the far side, and its legs pull the way it
// runs, so that it passes back through its bends with no hook at each;
// beside an edge the other way between the same two vertices, its lane
// keeps it apart. An edge with a port keeps the side its port is on,
// and one between a container and what it holds runs with the flow.
func backward(d *gw.Document, e shown) bool {
	if e.FromPort() != gw.None || e.ToPort() != gw.None || d.Enclosing(e.From(), e.To()) != 0 {
		return false
	}
	from, to := d.Vertex(e.From()).Pos(), d.Vertex(e.To()).Pos()
	if d.Flow() == gw.TopToBottom {
		return to.Y < from.Y
	}
	return to.X < from.X
}

// frame is the axes an edge's route is worked out in: the routes below
// are written for layers that run left to right, and a top-to-bottom
// flow swaps x and y on the way in and on the way out, so that a curve
// leaves and arrives vertically and an elbow turns at the middle in y.
// back is whether the edge is backward, so that its curves pull the
// other way.
type frame struct{ down, back bool }

// frameOf is the frame of an edge in the document's flow.
func frameOf(d *gw.Document, e shown) frame {
	return frame{down: d.Flow() == gw.TopToBottom, back: backward(d, e)}
}

// t takes a point into the frame or back out of it.
func (f frame) t(p gw.Point) gw.Point {
	if f.down {
		return gw.Point{X: p.Y, Y: p.X}
	}
	return p
}

// controls are the two control points of a curved edge: horizontal
// tangents, each pulled half the horizontal distance from its end the
// way the edge runs, so that a curve between layers bends smoothly and
// never turns back, however short. A curve whose end is not ahead the
// way it runs, as between two vertices in one layer, is pulled out by
// minPull at least and loops.
func (f frame) controls(a, b gw.Point) (c1, c2 gw.Point) {
	run := b.X - a.X
	if f.back {
		run = -run
	}
	pull := math.Abs(run) / 2
	if run <= 0 {
		pull = math.Max(pull, minPull)
	}
	if f.back {
		pull = -pull
	}
	return gw.Point{X: a.X + pull, Y: a.Y}, gw.Point{X: b.X - pull, Y: b.Y}
}

// minPull is the least pull of a curve that loops.
const minPull = 24

// at is the point of a route at parameter t in [0, 1].
func (f frame) at(route gw.Route, a, b gw.Point, t float64) gw.Point {
	switch route {
	case gw.Straight:
		return gw.Point{X: a.X + float64((b.X-a.X)*t), Y: a.Y + float64((b.Y-a.Y)*t)}
	case gw.Curve:
		c1, c2 := f.controls(a, b)
		u := 1 - t
		return gw.Point{
			X: float64(u*u*u*a.X) + float64(3*u*u*t*c1.X) + float64(3*u*t*t*c2.X) + float64(t*t*t*b.X),
			Y: float64(u*u*u*a.Y) + float64(3*u*u*t*c1.Y) + float64(3*u*t*t*c2.Y) + float64(t*t*t*b.Y),
		}
	case gw.Orthogonal:
		// Three legs: across to the middle, down, across to the end.
		mid := float64((a.X + b.X) / 2)
		switch {
		case t < 1.0/3:
			return gw.Point{X: a.X + float64((mid-a.X)*t*3), Y: a.Y}
		case t < 2.0/3:
			return gw.Point{X: mid, Y: a.Y + float64((b.Y-a.Y)*(t-1.0/3)*3)}
		default:
			return gw.Point{X: mid + float64((b.X-mid)*(t-2.0/3)*3), Y: b.Y}
		}
	}
	return a
}

// way is the route an edge is drawn along: its frame, its ends, and the
// points it passes through, which are its bends, or for one of several
// edges between the same two vertices (gw.Document.Parallel), a lane:
// a point midway, a lane's height from the next, so that each runs and
// is labelled apart from the others and an edge back beside one forward
// does not lie on it. k and n are its lane and how many there are.
type way struct {
	f        frame
	a, b     gw.Point
	through  gw.PointList
	k, n     int
	ownLeg   bool     // its label goes on its last leg: an orthogonal edge whose turn another shares
	away     float64  // the way across the flow, -1 or 1, from the other ends spread along a side with its own; 0 for none
	at       float64  // where along the route its label goes, a layout's choice (gw.Document.SetLabelAt); 0 for the middle
	flip     bool     // its texts go on the other side of its line, a layout's choice
	enclosed bool     // it joins a container and what it holds (gw.Document.Enclosing)
	route    gw.Route // how it is drawn (gw.Document.Route): its kind's, straight for an anchor
}

// laneGap is how far apart lanes run: a label's height, so that the
// labels above them stack.
const laneGap = labelHeight

// wayOf is the way of edge i, a lane's point held in it.
func wayOf(d *gw.Document, i gw.EdgeIndex) way {
	e := shownEdge(d, i)
	w := way{f: frameOf(d, e), through: e.Bends(), n: 1, enclosed: d.Enclosing(e.From(), e.To()) != 0, route: d.Route(i)}
	w.a, w.b = ends(d, i, e.Bends())
	k, n := d.Parallel(i)
	if n < 2 {
		w.ownLeg = sharesTurn(d, i, w)
		w.away = endAway(d, i)
		w.at, w.flip = math.Abs(e.LabelAt()), e.LabelAt() < 0
		return w
	}
	p, q := w.f.t(w.a), w.f.t(w.b)
	run := q.X - p.X
	if w.f.back {
		run = -run
	}
	if run <= 0 {
		return w // it loops, and its lane would only add a turn
	}
	if w.route == gw.Straight {
		p, q = w.f.t(d.Vertex(e.From()).Pos()), w.f.t(d.Vertex(e.To()).Pos())
	}
	off := float64((float64(k) - float64(float64(n-1)/2)) * laneGap)
	lane := w.f.t(gw.Point{X: float64((p.X + q.X) / 2), Y: float64((p.Y+q.Y)/2) + off})
	w.through, w.k, w.n = gw.PointOf(lane), k, n
	w.a, w.b = ends(d, i, w.through)
	return w
}

// An edge with bends is drawn through them in legs, from a to the first
// bend, between bends, and from the last to b, each leg drawn as the
// route draws a whole edge: a line, a curve leaving and arriving level,
// or an elbow at its middle.

// leg is the k-th of the bends.Len()+1 legs from a through the bends to b.
func leg(a gw.Point, bends gw.PointList, b gw.Point, k int) (p, q gw.Point) {
	p, q = a, b
	if k > 0 {
		p = bends.At(k - 1)
	}
	if k < bends.Len() {
		q = bends.At(k)
	}
	return p, q
}

// legRoute is how a leg, in the frame, is drawn: as the edge's route,
// except a level leg of a bent edge, which is a line, so that a run past
// a layer stays level however short it is, and a leg straight across
// the flow, which is a line too: a curve, leaving and arriving level,
// would double back on itself to go nowhere along the flow.
func legRoute(route gw.Route, bent bool, p, q gw.Point) gw.Route {
	if bent && (p.Y == q.Y || p.X == q.X) {
		return gw.Straight
	}
	return route
}

// along is the point at parameter t in [0, 1] of the route from a
// through the bends to b, each leg an equal share of t.
func along(f frame, route gw.Route, a gw.Point, bends gw.PointList, b gw.Point, t float64) gw.Point {
	n := bends.Len() + 1
	s := float64(t * float64(n))
	k := min(int(s), n-1)
	p, q := leg(a, bends, b, k)
	p, q = f.t(p), f.t(q)
	return f.t(f.at(legRoute(route, bends.Len() > 0, p, q), p, q, s-float64(k)))
}

// endAway is the way across the flow from the other ends spread along
// the side that edge i's target is drawn to, or failing that its
// source's (gw.Document.EndSlot): -1 for an end before the middle, 1
// for one after it, and 0 for one alone or at the middle.
func endAway(d *gw.Document, i gw.EdgeIndex) float64 {
	k, n := d.EndSlot(i, true)
	if n < 2 {
		k, n = d.EndSlot(i, false)
	}
	switch off := 2*k - (n - 1); {
	case off < 0:
		return -1
	case off > 0:
		return 1
	}
	return 0
}

// side is the side of its lane an edge's texts go on: away from the
// lanes beside it, so that they cross none of them, or for a lone edge
// whose end is spread along a side with others, away from those, which
// may turn across the flow just past its texts. 1 is the usual side,
// above the stroke left to right and to its right top to bottom; -1 is
// the other. A lone edge alone at its sides, and the middle one of an
// odd number, keep the usual side; and a lone edge whose label a layout
// put on the other side, clear of what this one crosses, has it there.
func (w *way) side() float64 {
	if w.flip {
		return -w.ownSide()
	}
	return w.ownSide()
}

// ownSide is the side of its line an edge's texts go on (side), as the
// renderer chooses it.
func (w *way) ownSide() float64 {
	if w.away != 0 { // set only for an edge not in a lane
		if w.f.down {
			return w.away
		}
		return -w.away
	}
	off := 2*w.k - (w.n - 1) // the lane's offset from the middle, in half gaps
	if w.f.down {
		if off < 0 {
			return -1
		}
		return 1
	}
	if off > 0 {
		return -1
	}
	return 1
}

// middle is where an edge's label goes: where a layout placed it along
// its route (PlaceLabels), or the middle of its route, or
// with bends the middle of the leg ending at bend len/2 rounded up to
// odd, which for the pairs a layout gives is the run past the middle
// layer the edge crosses, level and clear of its vertices. In a lane it
// is the lane's point; in a top-to-bottom flow, whose labels are beside
// their lanes, moved along it by a label's height a lane, so that they
// stack.
func (w *way) middle(route gw.Route) gw.Point {
	if w.n > 1 {
		p := w.f.t(w.through.At(0))
		if w.f.down {
			p.X += float64((float64(w.k) - float64(float64(w.n-1)/2)) * labelHeight)
		}
		return w.f.t(p)
	}
	if w.at > 0 {
		return along(w.f, route, w.a, w.through, w.b, w.at)
	}
	if w.ownLeg {
		p, q := w.f.t(w.a), w.f.t(w.b)
		return w.f.t(gw.Point{X: float64((turnAt(p, q) + q.X) / 2), Y: q.Y})
	}
	return middle(w.f, route, w.a, w.through, w.b)
}

// turnedAt is where along a top-to-bottom flow a label of length need
// at mid is centred when it is turned to read along its run: mid moved
// along the run as little as keeps the label within it. The run is the
// stretch of the route through its bends, straight along the flow, that
// mid is on, or, for an edge between a container and what it holds,
// its line straight along the flow from end to end; ok is false where
// the flow is left to right, the edge is in a lane or has no bends and
// holds nothing, mid is on no such stretch, or the stretch is shorter
// than need.
func (w *way) turnedAt(mid gw.Point, need float64) (c float64, ok bool) {
	n := w.through.Len()
	if !w.f.down || w.n > 1 || n == 0 && !w.enclosed {
		return 0, false
	}
	// bound: the legs, at most the bends per edge and one
	for k := range n + 1 {
		p, q := leg(w.a, w.through, w.b, k)
		if p.X != q.X || math.Abs(mid.X-p.X) > 0.5 || mid.Y < min(p.Y, q.Y) || mid.Y > max(p.Y, q.Y) {
			continue
		}
		lo, hi := w.runAlong(k, p.X)
		if hi-lo < need {
			return 0, false
		}
		return min(max(mid.Y, lo+float64(need/2)), hi-float64(need/2)), true
	}
	return 0, false
}

// runAlong is the stretch along a top-to-bottom flow, top and bottom,
// of the legs next to leg k, it included, that run straight down at x.
func (w *way) runAlong(k int, x float64) (lo, hi float64) {
	p, q := leg(w.a, w.through, w.b, k)
	lo, hi = min(p.Y, q.Y), max(p.Y, q.Y)
	// bound: the legs before k
	for j := k - 1; j >= 0; j-- {
		p, q := leg(w.a, w.through, w.b, j)
		if p.X != x || q.X != x {
			break
		}
		lo, hi = min(lo, p.Y, q.Y), max(hi, p.Y, q.Y)
	}
	// bound: the legs after k
	for j := k + 1; j <= w.through.Len(); j++ {
		p, q := leg(w.a, w.through, w.b, j)
		if p.X != x || q.X != x {
			break
		}
		lo, hi = min(lo, p.Y, q.Y), max(hi, p.Y, q.Y)
	}
	return lo, hi
}

// turnAt is where an orthogonal edge from p to q, in the frame, turns:
// halfway along.
func turnAt(p, q gw.Point) float64 { return float64((p.X + q.X) / 2) }

// sharesTurn reports whether orthogonal edge i, without bends or a lane,
// turns where another such edge out of the same vertex does: edges that
// leave one vertex for one layer share their first leg and their turn,
// and a label at the turn would name none of them, so its label goes on
// its last leg, the one into its target, which is its own. A lone edge
// keeps its label at the turn, clear of any edge that its last leg runs
// beside into the same target.
func sharesTurn(d *gw.Document, i gw.EdgeIndex, w way) bool {
	e := shownEdge(d, i)
	if w.route != gw.Orthogonal || w.through.Len() > 0 {
		return false
	}
	turn := turnAt(w.f.t(w.a), w.f.t(w.b))
	// bound: the out list visits each edge of the vertex once
	for o := d.FirstOut(e.From()); o != gw.None; o = d.NextOut(o) {
		x := d.Edge(o)
		if o == i || d.Route(o) != gw.Orthogonal || x.Bends().Len() > 0 {
			continue
		}
		if _, n := d.Parallel(o); n > 1 {
			continue
		}
		a, b := ends(d, o, gw.PointList{})
		if math.Abs(turnAt(w.f.t(a), w.f.t(b))-turn) < 0.5 {
			return true
		}
	}
	return false
}

// middle is the middle of a route for its label, as way.middle says.
func middle(f frame, route gw.Route, a gw.Point, bends gw.PointList, b gw.Point) gw.Point {
	if bends.Len() < 2 {
		return along(f, route, a, bends, b, 0.5)
	}
	k := bends.Len()/2 | 1
	p, q := f.t(bends.At(k-1)), f.t(bends.At(k))
	if p.X == q.X && p.Y != q.Y {
		// An upright, straight across the flow, which a layout gives a
		// leg at one end only: the run past it, toward the middle.
		if k >= 3 {
			k -= 2
		} else if k+2 < bends.Len() {
			k += 2
		}
		p, q = f.t(bends.At(k-1)), f.t(bends.At(k))
	}
	return f.t(f.at(legRoute(route, true, p, q), p, q, 0.5))
}

// lastFrom is where an edge's last leg starts: its last bend, or a.
func lastFrom(a gw.Point, bends gw.PointList) gw.Point {
	if n := bends.Len(); n > 0 {
		return bends.At(n - 1)
	}
	return a
}

// headLength is how far an arrowhead reaches back from an edge's end.
const headLength = 9

// tailLength is how far along the edge a tail reaches from the source.
func tailLength(t gw.Tail) float64 {
	if t == gw.CircledPlus {
		return 10
	}
	return 12
}

// started is where an edge's stroke starts when its kind has a tail:
// the tail's length on from the start along the first leg, as it is
// drawn, so that the tail sits between the stroke and the source. A leg
// shorter than the tail is left as it is.
func (w *way) started(kind gw.EdgeKindView) gw.Point {
	if kind.Tail() == gw.NoTail {
		return w.a
	}
	f := w.f
	next := w.b
	if w.through.Len() > 0 {
		next = w.through.At(0)
	}
	a, b := f.t(w.a), f.t(next)
	var dx, dy float64
	switch legRoute(w.route, w.through.Len() > 0, a, b) {
	case gw.Straight:
		dx, dy = b.X-a.X, b.Y-a.Y
	case gw.Curve:
		c1, _ := f.controls(a, b)
		dx, dy = c1.X-a.X, c1.Y-a.Y
	case gw.Orthogonal:
		dx, dy = float64((a.X+b.X)/2)-a.X, 0
	}
	tl := tailLength(kind.Tail())
	l := math.Sqrt(float64(dx*dx) + float64(dy*dy))
	if l <= tl {
		return w.a
	}
	return f.t(gw.Point{X: a.X + float64(dx/l*tl), Y: a.Y + float64(dy/l*tl)})
}

// shortened is where an edge's stroke ends when its kind has a closed
// arrowhead: the head's length back from the end, as it is drawn, so
// that the head is drawn outside the target and a thick stroke never
// shows past its tip. An open head is two strokes the edge runs up to.
// The length is measured back along the straight legs that run in line
// at the end, past any bends nearer the end than the head's length, and
// drop is how many of those bends are left undrawn. When that run is
// shorter than the head but follows a turn, the stroke ends a step into
// it (headStep), so the head points along it with as little of it as
// can be hidden; when the edge has no straight leg at its end, the last
// leg is shortened as a whole leg is (shortenedLeg).
func (w *way) shortened(kind gw.EdgeKindView) (end gw.Point, drop int) {
	if !kind.Arrow() || kind.Head() == gw.OpenHead {
		return w.b, 0
	}
	f := w.f
	n := w.through.Len()
	b := f.t(w.b)
	q := b
	var ux, uy, run float64
	// bound: the legs, from the last back
	for j := n; j >= 0; j-- {
		p := f.t(w.a)
		if j > 0 {
			p = f.t(w.through.At(j - 1))
		}
		l := math.Hypot(q.X-p.X, q.Y-p.Y)
		if l == 0 {
			continue // a bend on the next, which the stroke goes through
		}
		if legRoute(w.route, n > 0, p, q) != gw.Straight {
			break
		}
		vx, vy := (q.X-p.X)/l, (q.Y-p.Y)/l
		if run > 0 && float64(vx*ux)+float64(vy*uy) < 1-inLine {
			// A turn: the run is shorter than the head.
			step := math.Min(headStep, run)
			return f.t(gw.Point{X: q.X + float64(ux*step), Y: q.Y + float64(uy*step)}), n - j - 1
		}
		ux, uy = vx, vy
		if run+l > headLength {
			back := headLength - run
			return f.t(gw.Point{X: q.X - float64(ux*back), Y: q.Y - float64(uy*back)}), n - j
		}
		run += l
		q = p
	}
	return w.shortenedLeg(), 0
}

// inLine is how far below 1 the product of two legs' unit directions
// may be and the legs still be in line.
const inLine = 1e-9

// headStep is how far a stroke runs on past a turn into a run at its
// end shorter than the head, so that the head points along the run.
const headStep = 1

// drawn is the bends the stroke is drawn through: all but the last drop
// of them, which the stroke ends before (shortened).
func (w *way) drawn(drop int) gw.PointList {
	return w.through.Prefix(w.through.Len() - drop)
}

// shortenedLeg is the head's length back from the end along the last
// leg, or the end when the leg is no longer than the head.
func (w *way) shortenedLeg() gw.Point {
	f := w.f
	a, b := f.t(lastFrom(w.a, w.through)), f.t(w.b)
	var dx, dy float64
	switch legRoute(w.route, w.through.Len() > 0, a, b) {
	case gw.Straight:
		dx, dy = b.X-a.X, b.Y-a.Y
	case gw.Curve:
		_, c2 := f.controls(a, b)
		dx, dy = b.X-c2.X, b.Y-c2.Y
	case gw.Orthogonal:
		dx, dy = b.X-float64((a.X+b.X)/2), 0
	}
	l := math.Sqrt(float64(dx*dx) + float64(dy*dy))
	if l <= headLength {
		return f.t(b)
	}
	return f.t(gw.Point{X: b.X - float64(dx/l*headLength), Y: b.Y - float64(dy/l*headLength)})
}

// band is the vertex's outline band: outlineBand, or a quarter of its
// smaller side when that is less, so a small vertex keeps an inside to
// drag it by.
func band(v gw.VertexView) float64 {
	return math.Min(outlineBand, math.Min(v.Size().W, v.Size().H)/4)
}

// outlineDistance is how far p lies from the outline of the shape drawn
// for the vertex, negative inside: to the box for the rectangles, to
// the side in p's quadrant for a diamond, along the radius scaled to
// the smaller semi-axis for an ellipse.
func outlineDistance(shape gw.Shape, v gw.VertexView, p gw.Point) float64 {
	dx, dy := math.Abs(p.X-v.Pos().X), math.Abs(p.Y-v.Pos().Y)
	a, b := float64(v.Size().W/2), float64(v.Size().H/2)
	if a > 0 && b > 0 {
		switch shape {
		case gw.Diamond:
			return (dx/a + dy/b - 1) / math.Sqrt(1/(a*a)+1/(b*b))
		case gw.Circle:
			return (math.Sqrt(dx*dx/(a*a)+dy*dy/(b*b)) - 1) * math.Min(a, b)
		case gw.Rect, gw.RoundRect, gw.Pill, gw.Actor, gw.DataStore, gw.Provided:
		}
	}
	return math.Max(dx-a, dy-b)
}

// clip is where the line from the vertex's centre towards p leaves the
// shape drawn for it; the centre itself when p is the centre.
func clip(shape gw.Shape, v gw.VertexView, p gw.Point) gw.Point {
	dx, dy := p.X-v.Pos().X, p.Y-v.Pos().Y
	a, b := v.Size().W/2, v.Size().H/2
	if dx == 0 && dy == 0 || !(a > 0) || !(b > 0) {
		return v.Pos()
	}
	var t float64
	switch shape {
	case gw.Diamond:
		t = 1 / (math.Abs(dx)/a + math.Abs(dy)/b)
	case gw.Circle:
		t = 1 / math.Sqrt(dx*dx/(a*a)+dy*dy/(b*b))
	case gw.Rect, gw.RoundRect, gw.Pill, gw.Actor, gw.DataStore, gw.Provided:
		t = math.Min(a/math.Abs(dx), b/math.Abs(dy))
	}
	return gw.Point{X: v.Pos().X + float64(dx*t), Y: v.Pos().Y + float64(dy*t)}
}

// inBox reports whether p lies within the vertex's box.
func inBox(v gw.VertexView, p gw.Point) bool {
	return math.Abs(p.X-v.Pos().X) <= v.Size().W/2 && math.Abs(p.Y-v.Pos().Y) <= v.Size().H/2
}

// segmentDistance is the distance from p to the segment ab.
func segmentDistance(p, a, b gw.Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	l2 := float64(dx*dx) + float64(dy*dy)
	t := 0.0
	if l2 > 0 {
		t = (float64((p.X-a.X)*dx) + float64((p.Y-a.Y)*dy)) / l2
		t = math.Max(0, math.Min(1, t))
	}
	qx, qy := a.X+float64(dx*t)-p.X, a.Y+float64(dy*t)-p.Y
	return math.Sqrt(float64(qx*qx) + float64(qy*qy))
}

// nearEdge reports whether p is within the tolerance of the edge's
// path: each leg sampled into edgeSamples segments, or one when it is a
// line.
func nearEdge(d *gw.Document, i gw.EdgeIndex, p gw.Point) bool {
	wy := wayOf(d, i)
	kind := d.Kinds().Edge(d.Edge(i).Kind())
	route := wy.route
	f := wy.f
	// A tail lies between the source and the stroke's start, along the
	// first leg as it leaves.
	start := wy.started(kind)
	if start != wy.a && segmentDistance(f.t(p), f.t(wy.a), f.t(start)) <= edgeTolerance {
		return true
	}
	p = f.t(p)
	for k := range wy.through.Len() + 1 {
		u, w := leg(start, wy.through, wy.b, k)
		u, w = f.t(u), f.t(w)
		r := legRoute(route, wy.through.Len() > 0, u, w)
		n := edgeSamples
		if r == gw.Straight {
			n = 1
		}
		prev := u
		// bound: edgeSamples
		for i := 1; i <= n; i++ {
			next := f.at(r, u, w, float64(i)/float64(n))
			if segmentDistance(p, prev, next) <= edgeTolerance {
				return true
			}
			prev = next
		}
	}
	return false
}

// Margin is the space Bounds leaves around the vertices.
const Margin = 24

// Bounds is the box around every live vertex drawn, and the edges drawn, with a margin, which a
// viewport the host left empty takes; an empty document gets a unit box.
func Bounds(d *gw.Document) gw.Viewport { return bounds(d) }

// FitView is the view that shows the whole drawing in an element of w
// by h CSS pixels, never scaled past one unit to a pixel: its bounds,
// or, when they fit the element whole, a view the element's size
// centred on them, so that a small drawing is shown at its size. A size
// not positive, or past gw.MaxCoord, is unknown and gives the bounds.
func FitView(d *gw.Document, w, h float64) gw.Viewport {
	b := bounds(d)
	if !(w > 0 && w <= gw.MaxCoord && h > 0 && h <= gw.MaxCoord) || b.W > w || b.H > h {
		return b
	}
	// The halves are rounded before they are taken away, so that no
	// target fuses the two into a multiply-add.
	return gw.Viewport{X: b.X - float64((w-b.W)/2), Y: b.Y - float64((h-b.H)/2), W: w, H: h}
}

// bounds is the box around every live vertex and every bend, with a
// margin, for a viewport the host left empty; an empty document gets a
// unit box. An actor's label, which is not cut, counts at the default
// character width.
// usable reports whether a viewport can be drawn: its corner within
// gw.MaxCoord of the origin, its width and height positive and at most
// gw.MaxCoord. Any other, the empty one included, gives way to the
// drawing's bounds.
func usable(v gw.Viewport) bool {
	return inCoord(v.X) && inCoord(v.Y) && v.W > 0 && v.W <= gw.MaxCoord && v.H > 0 && v.H <= gw.MaxCoord
}

// inCoord reports whether x is within gw.MaxCoord of the origin.
func inCoord(x float64) bool { return x >= -gw.MaxCoord && x <= gw.MaxCoord }

// drawnVertex reports whether vertex v is live and not hidden in a fold.
func drawnVertex(d *gw.Document, v gw.VertexIndex) bool {
	return d.Vertex(v).Live() && !d.Hidden(v)
}

// footRoom is half the width vertex i takes in the bounds, its own or
// that of a label at its foot or under it if wider, and the room under
// its box for the lines after the first of a label under it.
func footRoom(d *gw.Document, i gw.VertexIndex) (half, foot float64) {
	v := d.Vertex(i)
	half = v.Size().W / 2
	if !labelBelow(d, v) || d.LabelBeside(i) {
		return half, 0
	}
	half = math.Max(half, float64(d.VertexLabelRunes(i))*defaultCharWidth/2)
	if d.Kinds().Vertex(v.Kind()).Shape() >= gw.Provided {
		foot = gw.MoreLines(d.VertexLabelLines(i))
	}
	return half, foot
}

func bounds(d *gw.Document) gw.Viewport {
	const margin, labelPad = Margin, 4
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	lx0, ly0, lx1, ly1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1) // the edges' labels
	for i := range d.VertexSlots() {
		v := d.Vertex(gw.VertexIndex(i))        //nolint:gosec // bounded by the capacity
		if !drawnVertex(d, gw.VertexIndex(i)) { //nolint:gosec // bounded by the capacity
			continue
		}
		half, foot := footRoom(d, gw.VertexIndex(i))                                               //nolint:gosec // bounded by the capacity
		if b, ok := nameBox(d, gw.VertexIndex(i), false); ok && d.LabelBeside(gw.VertexIndex(i)) { //nolint:gosec // bounded by the capacity
			// A name beside its shape.
			x1, y0, y1 = math.Max(x1, b.X+b.W), math.Min(y0, b.Y), math.Max(y1, b.Y+b.H)
		}
		x0 = math.Min(x0, v.Pos().X-half)
		y0 = math.Min(y0, v.Pos().Y-float64(v.Size().H/2))
		x1 = math.Max(x1, v.Pos().X+half)
		y1 = math.Max(y1, v.Pos().Y+float64(v.Size().H/2)+foot)
		// bound: the vertex's own ports, at most the ports per vertex
		for p := d.Kinds().Vertex(v.Kind()).Ports().Len(); p < v.Ports().Len(); p++ {
			_, _, _, b := portLabel(d, gw.VertexIndex(i), gw.PortIndex(p)) //nolint:gosec // bounded by the capacities
			x0, y0, x1, y1 = math.Min(x0, b.X), math.Min(y0, b.Y), math.Max(x1, b.X+b.W), math.Max(y1, b.Y+b.H)
		}
	}
	for i := range d.EdgeSlots() {
		if e := d.Edge(gw.EdgeIndex(i)); EdgeDrawn(d, gw.EdgeIndex(i)) { //nolint:gosec // bounded by the capacity
			for at := range e.Bends().Len() {
				p := e.Bends().At(at)
				x0, y0, x1, y1 = math.Min(x0, p.X), math.Min(y0, p.Y), math.Max(x1, p.X), math.Max(y1, p.Y)
			}
			// A label's lines, which the margin may not hold.
			if d.EdgeLabelRunes(gw.EdgeIndex(i)) > 0 { //nolint:gosec // bounded by the capacity
				b, side, turned := edgeLabelBox(d, gw.EdgeIndex(i)) //nolint:gosec // bounded by the capacity
				b = drawnBox(d, gw.EdgeIndex(i), b, side, turned)   //nolint:gosec // bounded by the capacity
				lx0, ly0, lx1, ly1 = math.Min(lx0, b.X), math.Min(ly0, b.Y), math.Max(lx1, b.X+b.W), math.Max(ly1, b.Y+b.H)
			}
		}
	}
	if x0 > x1 {
		return gw.Viewport{W: 1, H: 1}
	}
	// The labels a little room off the edge, the rest the margin.
	x0, y0 = math.Min(x0-margin, lx0-labelPad), math.Min(y0-margin, ly0-labelPad)
	x1, y1 = math.Max(x1+margin, lx1+labelPad), math.Max(y1+margin, ly1+labelPad)
	return gw.Viewport{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}
