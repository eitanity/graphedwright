package dom

import (
	"strconv"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
)

// The status line is a live region a screen reader reads out when it
// changes: what is selected, by the name the drawing gives it (its
// aria-label, svg.Options.Symbols), or how many; and while connecting by
// key, where the edge starts and the end chosen.

// statusKey is what the status line says, as numbers: it is written
// again only when they change.
type statusKey struct {
	state            edit.State
	n                int
	v                gw.VertexIndex
	e                gw.EdgeIndex
	from, to         gw.VertexIndex
	fromPort, toPort gw.PortIndex
}

// statusLine makes the status line, hidden but from a screen reader by
// the stylesheet.
func (h *Handle) statusLine(doc js.Value) {
	h.statusEl = doc.Call("createElement", "div")
	h.statusEl.Set("className", "graphedwright-status")
	h.statusEl.Call("setAttribute", "role", "status")
	h.el.Call("appendChild", h.statusEl)
	h.said = statusKey{v: gw.None, e: gw.None, from: gw.None, to: gw.None, fromPort: gw.None, toPort: gw.None}
}

// status writes the status line again when what it says has changed:
// the selection, sv and se, or the connection by key under way. It
// reads the names from the drawing, so it follows a redraw.
func (h *Handle) status(sv []gw.VertexIndex, se []gw.EdgeIndex) {
	k := statusKey{state: h.ed.State(), n: len(sv) + len(se), v: gw.None, e: gw.None}
	if len(sv) > 0 {
		k.v = sv[0]
	} else if len(se) > 0 {
		k.e = se[0]
	}
	k.from, k.fromPort, k.to, k.toPort, _ = h.ed.Link()
	if k == h.said {
		return
	}
	h.said = k
	say := ""
	switch {
	case k.from != gw.None && k.to != gw.None:
		say = "connect " + h.end(k.from, k.fromPort) + " to " + h.end(k.to, k.toPort)
	case k.n == 1:
		say = h.named(k.v, k.e)
	case k.n > 1:
		say = strconv.Itoa(k.n) + " selected"
	}
	h.statusEl.Set("textContent", say)
}

// end is a vertex's name, and its port's when p is one.
func (h *Handle) end(v gw.VertexIndex, p gw.PortIndex) string {
	if p == gw.None {
		return h.named(v, gw.None)
	}
	return h.named(v, gw.None) + ", port " + h.d.Vertex(v).Ports().At(int(p)).Name
}

// named is the name the drawing gives vertex v, or edge e when v is
// None, or "" when it is not drawn.
func (h *Handle) named(v gw.VertexIndex, e gw.EdgeIndex) string {
	if el := h.element(v, e); el.Truthy() {
		if name := el.Call("getAttribute", "aria-label"); name.Type() == js.TypeString {
			return name.String()
		}
	}
	return ""
}
