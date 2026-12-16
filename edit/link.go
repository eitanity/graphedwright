package edit

import (
	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit/gesture"
)

// A connection by key: Ctrl+Enter on one selected vertex starts an edge
// from it, at its first port when it has ports, to the first end it can
// join after it in index order: a vertex without ports, or a port of
// one with them. Tab chooses the next end and Shift+Tab the one before,
// an arrow the port the edge starts at, and Enter or Ctrl+Enter adds
// the edge, refused as a drag's is; Escape drops it.

// link carries out an action of a connection by key.
func (e *Editor) link(a gesture.Actions, in input) error {
	if a == gesture.ActEndLink {
		return e.endLink()
	}
	if a == gesture.ActBeginLink {
		e.beginLink()
		return nil
	}
	if a == gesture.ActLinkNext {
		e.linkNext(in.ev.Modifiers&Shift != 0)
		return nil
	}
	e.linkPortKey(in.ev.Key)
	return nil
}

// linkable reports whether the selected vertex can start a connection
// by key: it is alone selected and some end can be joined to it. One
// that is alone but can join none is refused with ErrNoEdgeKind.
func (e *Editor) linkable() (bool, error) {
	v, ok := e.onlyVertex()
	if !ok || e.g.State() != Idle {
		return ok, nil
	}
	e.connFrom, e.connKind = v, e.edgeKind
	to, _ := e.nextEnd(v, gw.None, false)
	e.connFrom, e.connKind = gw.None, gw.None
	if to == gw.None {
		return false, ErrNoEdgeKind
	}
	return true, nil
}

// beginLink starts the connection from the one selected vertex, at its
// first port, in the edge kind chosen from the palette, to the first end
// it can join.
func (e *Editor) beginLink() {
	v, ok := e.onlyVertex()
	if !ok {
		return
	}
	e.connFrom, e.connPort, e.connKind = v, gw.None, e.edgeKind
	if e.d.Vertex(v).Ports().Len() > 0 {
		e.connPort = 0
	}
	e.linkTo, e.linkPort = e.nextEnd(v, gw.None, false)
}

// linkNext chooses the next end the edge can join, or the one before.
func (e *Editor) linkNext(back bool) {
	if e.linkTo == gw.None {
		return
	}
	e.linkTo, e.linkPort = e.nextEnd(e.linkTo, e.linkPort, back)
}

// linkPortKey chooses the next port of the vertex the edge starts at,
// by Right or Down, or the one before, by Left or Up, wrapping.
func (e *Editor) linkPortKey(key string) {
	n := e.d.Vertex(e.connFrom).Ports().Len()
	if n == 0 || e.connPort == gw.None {
		return
	}
	step := 1
	if key == keyLeft || key == keyUp {
		step = n - 1
	}
	e.connPort = gw.PortIndex((int(e.connPort) + step) % n) //nolint:gosec // bounded by the ports
}

// endLink adds the edge from where the connection by key starts to the
// end chosen.
func (e *Editor) endLink() error {
	if e.connFrom == gw.None || e.linkTo == gw.None {
		return nil
	}
	return e.connect(e.connFrom, e.connPort, e.linkTo, e.linkPort, e.connKind)
}

// nextEnd is the end after vertex v's port p, or before it when back:
// the next port of v, or else the first port, or the last when back, of
// the next vertex in index order the edge can join, or that vertex when
// it has no ports, wrapping; None when there is none. A vertex can be
// joined when it is live, not where the edge starts, drawn, and of a
// kind an edge of the connection's kind joins the start's to.
func (e *Editor) nextEnd(v gw.VertexIndex, p gw.PortIndex, back bool) (gw.VertexIndex, gw.PortIndex) {
	if p != gw.None {
		if q := int(p) + step(back); q >= 0 && q < e.d.Vertex(v).Ports().Len() {
			return v, gw.PortIndex(q) //nolint:gosec // bounded by the ports
		}
	}
	n := e.d.VertexSlots()
	// bound: the vertex slots
	for k := 1; k <= n; k++ {
		i := gw.VertexIndex(((int(v)+k*step(back))%n + n) % n) //nolint:gosec // bounded by the capacity
		if !e.canEnd(i) {
			continue
		}
		ports := e.d.Vertex(i).Ports().Len()
		switch {
		case ports == 0:
			return i, gw.None
		case back:
			return i, gw.PortIndex(ports - 1) //nolint:gosec // bounded by the ports
		default:
			return i, 0
		}
	}
	return gw.None, gw.None
}

// step is a step through the ends: one on, or one back.
func step(back bool) int {
	if back {
		return -1
	}
	return 1
}

// canEnd reports whether the connection under way can end at vertex i.
func (e *Editor) canEnd(i gw.VertexIndex) bool {
	return i != e.connFrom && e.d.Vertex(i).Live() && !e.d.Hidden(i) &&
		(!e.focusHide || e.InFocus(i)) && e.joins(e.connFrom, i)
}

// Link is the connection by key under way: the vertex and the port, or
// None, it starts at, and the end chosen; ok is false when none is.
func (e *Editor) Link() (from gw.VertexIndex, fromPort gw.PortIndex, to gw.VertexIndex, toPort gw.PortIndex, ok bool) {
	if e.g.Activity() != Linking {
		return gw.None, gw.None, gw.None, gw.None, false
	}
	return e.connFrom, e.connPort, e.linkTo, e.linkPort, true
}
