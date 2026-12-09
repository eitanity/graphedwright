package graphedwright

import "math"

// Opening a folded container makes room for it, and folding it gives the
// room back. A folded container keeps its top left corner, so opened it
// grows right and down from where it stands, over what was beside it.
// Unfold first brings what it holds to where the container is, in case
// the container was placed without them (Place, as a layout or a loader
// does, does not carry them as Move does). Then, at its level, the
// vertices that lie past it along the flow, and those past it across
// the flow, each move on together, keeping their order, as far as the
// nearest of them that the opened container would come within RoomGap
// of must; and so on up, for each container holding it that grows, up
// to roomDepth levels. Each container keeps the room it made (Room),
// and Fold takes it back: what lies past the container moves back by
// that much, or as far as it can without coming within RoomGap of the
// folded container. The moves are Move commands, and the room kept is
// logged, in the Fold's or Unfold's undo step.

// RoomGap is how far apart opening a container keeps it from what it
// moves aside: the layout's own gap between vertices.
const RoomGap = 24

// roomDepth is how many levels opening a container makes room at: its
// own and the containers holding it.
const roomDepth = 8

// rect is a box: its sides along x and y.
type rect struct{ x0, y0, x1, y1 float64 }

// rectOf is vertex v's box, its axes swapped when the flow runs top to
// bottom, so that x runs along the flow.
func (d *Document) rectOf(v VertexIndex) rect {
	p, s := d.vertices[v].Pos, d.vertices[v].Size
	r := rect{p.X - float64(s.W/2), p.Y - float64(s.H/2), p.X + float64(s.W/2), p.Y + float64(s.H/2)}
	if d.flow == TopToBottom {
		r = rect{r.y0, r.x0, r.y1, r.x1}
	}
	return r
}

// level is a container and its box before a Fold or an Unfold.
type level struct {
	v   VertexIndex
	was rect
}

// levels writes c and the containers holding it, up to roomDepth, with
// their boxes, into ls, and returns how many.
func (d *Document) levels(c VertexIndex, ls *[roomDepth]level) int {
	n := 0
	// bound: roomDepth levels
	for v := c; v != None && n < roomDepth; v = d.vertices[v].Parent {
		ls[n] = level{v: v, was: d.rectOf(v)}
		n++
	}
	return n
}

// bringMembers moves what container c holds by the offset that puts the
// top left of the box it opens to at the top left of was, the box it
// had folded, each member a Move.
func (d *Document) bringMembers(c VertexIndex, was rect) {
	d.fit()
	now := d.rectOf(c)
	dx, dy := was.x0-now.x0, was.y0-now.y0
	if d.flow == TopToBottom {
		dx, dy = dy, dx
	}
	if dx == 0 && dy == 0 {
		return
	}
	for i := range d.vertices {
		if v := VertexIndex(i); d.vertices[i].Live && d.vertices[i].Parent == c { //nolint:gosec // bounded by the capacity
			d.moveBy(v, dx, dy)
		}
	}
}

// moveBy moves vertex v by dx and dy in the document's axes, as a Move,
// unless that would take it out of range.
func (d *Document) moveBy(v VertexIndex, dx, dy float64) {
	p := d.vertices[v].Pos
	_ = d.move(Command{Op: Move, Vertex: v, Pos: Point{X: p.X + dx, Y: p.Y + dy}}) // discarded: refused only out of range, where the vertex stays
}

// makeRoom moves aside, at each level ls holds, what the container
// there, grown, would come within RoomGap of, and adds the room made to
// the container's.
func (d *Document) makeRoom(op Op, ls []level) {
	for _, l := range ls {
		d.fit()
		now := d.rectOf(l.v)
		along := d.need(l.v, l.was, now, true)
		across := d.need(l.v, l.was, now, false)
		d.shove(l.v, l.was, along, true)
		d.shove(l.v, l.was, across, false)
		d.addRoom(op, l.v, along, across)
	}
}

// takeRoom gives back, at each level ls holds, the room the container
// there made, as far as what lies past it can come back without coming
// within RoomGap of the container, folded or shrunk.
func (d *Document) takeRoom(op Op, ls []level) {
	for _, l := range ls {
		d.fit()
		room := d.roomOf(l.v)
		if room == (Point{}) {
			continue
		}
		now := d.rectOf(l.v)
		along := -min(room.X, d.slack(l.v, now, true))
		across := -min(room.Y, d.slack(l.v, now, false))
		d.shove(l.v, now, along, true)
		d.shove(l.v, now, across, false)
		d.addRoom(op, l.v, along, across)
	}
}

// past reports whether box s lies past box b, along the flow or, for one
// not past it along the flow, across it.
func past(s, b rect, along bool) bool {
	if along {
		return s.x0 >= b.x1
	}
	return s.x0 < b.x1 && s.y0 >= b.y1
}

// facing reports whether box s, past box b along the flow or across it,
// overlaps it, within RoomGap, the other way.
func facing(s, b rect, along bool) bool {
	if along {
		return s.y0 < b.y1+RoomGap && s.y1 > b.y0-RoomGap
	}
	return s.x0 < b.x1+RoomGap && s.x1 > b.x0-RoomGap
}

// gapTo is how far box s, past box b, lies from it.
func gapTo(s, b rect, along bool) float64 {
	if along {
		return s.x0 - b.x1
	}
	return s.y0 - b.y1
}

// need is how far what lay past container c's box was must move on for
// the nearest of it facing the box now to lie RoomGap from it; 0 when
// none comes that close.
func (d *Document) need(c VertexIndex, was, now rect, along bool) float64 {
	n := 0.0
	for i := range d.vertices {
		if s, ok := d.sibling(c, VertexIndex(i)); ok && past(s, was, along) && facing(s, now, along) { //nolint:gosec // bounded by the capacity
			n = max(n, RoomGap-gapTo(s, now, along))
		}
	}
	return n
}

// slack is how far what lies past container c's box now can move back
// before the nearest of it facing the box comes within RoomGap of it.
func (d *Document) slack(c VertexIndex, now rect, along bool) float64 {
	n := math.Inf(1)
	for i := range d.vertices {
		if s, ok := d.sibling(c, VertexIndex(i)); ok && past(s, now, along) && facing(s, now, along) { //nolint:gosec // bounded by the capacity
			n = min(n, gapTo(s, now, along)-RoomGap)
		}
	}
	return max(0, n)
}

// shove moves what lies past container c's box b by by, along the flow
// or across it.
func (d *Document) shove(c VertexIndex, b rect, by float64, along bool) {
	if by == 0 {
		return
	}
	dx, dy := by, 0.0
	if !along {
		dx, dy = 0, by
	}
	if d.flow == TopToBottom {
		dx, dy = dy, dx
	}
	for i := range d.vertices {
		if s, ok := d.sibling(c, VertexIndex(i)); ok && past(s, b, along) { //nolint:gosec // bounded by the capacity
			d.moveBy(VertexIndex(i), dx, dy) //nolint:gosec // bounded by the capacity
		}
	}
}

// sibling is the box of vertex v when it is live and in the same
// container as c, at the top level for one at the top level, and not c.
func (d *Document) sibling(c, v VertexIndex) (rect, bool) {
	if v == c || !d.vertices[v].Live || d.vertices[v].Parent != d.vertices[c].Parent {
		return rect{}, false
	}
	return d.rectOf(v), true
}

// roomOf is the room container c made, in the frame: along the flow,
// then across it.
func (d *Document) roomOf(c VertexIndex) Point {
	r := d.vertices[c].room
	if d.flow == TopToBottom {
		r = Point{X: r.Y, Y: r.X}
	}
	return r
}

// addRoom adds the room given, in the frame, to container c's, logging
// the change in the Fold's or Unfold's undo step.
func (d *Document) addRoom(op Op, c VertexIndex, along, across float64) {
	if along == 0 && across == 0 {
		return
	}
	if d.flow == TopToBottom {
		along, across = across, along
	}
	was := d.vertices[c].room
	now := Point{X: was.X + along, Y: was.Y + across}
	d.seq++
	d.record(entry{cmd: logged{Op: op, Pos: now}, seq: d.seq, vertex: c, prev: logged{Pos: was}, room: true})
	d.vertices[c].room = now
}
