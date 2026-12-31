package dom

import (
	"slices"
	"strings"
	"syscall/js"
	"unicode/utf8"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
	"code.eitanity.com/graphedwright/svg"
)

// An element pressed and then taken out of the page before its release
// gets no click, and a name clicked twice no double-click. So a call the
// host may make at any moment, between a press and its release or
// between two clicks, changes the page's elements in place: Annotate
// those whose annotation changed, with only the parts of each that are
// drawn otherwise, and SetMode what the mode draws.

// noted shows the annotations the handle has, changing in the page only
// what they draw otherwise than those drawn last. An edge's label or
// annotation that they are drawn over is moved clear along its edge
// first (place).
func (h *Handle) noted() {
	// bound: PlaceEdges, past which none is moved
	for i := range min(h.d.EdgeSlots(), svg.PlaceEdges) {
		h.wereAt[i] = h.d.Edge(gw.EdgeIndex(i)).LabelAt() //nolint:gosec // bounded by the capacity
	}
	h.place()
	if !h.patch || h.d.View() != h.shown {
		h.renderAll()
		return
	}
	h.opts.VertexNotes, h.opts.EdgeNotes = h.notesV, h.notesE
	weighed := h.weighed()
	// bound: the document's vertices
	for i := range h.d.VertexSlots() {
		v := gw.VertexIndex(i) //nolint:gosec // bounded by the capacity
		if h.notesV[i] != h.drawnV[i] && h.d.Vertex(v).Live() {
			h.patchOne(v, gw.None, true)
		}
	}
	// bound: the document's edges
	for i := range h.d.EdgeSlots() {
		e := gw.EdgeIndex(i) //nolint:gosec // bounded by the capacity
		x := h.d.Edge(e)
		moved := i < svg.PlaceEdges && x.LabelAt() != h.wereAt[i]
		if x.Live() && (moved || h.notesE[i] != h.drawnE[i] || weighed && h.d.Kinds().Edge(x.Kind()).Weighted()) {
			h.patchOne(gw.None, e, true)
		}
	}
	h.keepNotes()
	h.renderOverlay()
}

// place moves the texts of edges that the annotations are drawn over
// clear of them, where it can (svg.PlaceLabelsWith), each annotation
// taken at the longest it has been: a figure that counts up and down
// moves nothing, and takes no time, but when it is longer than ever.
// While a gesture is under way, which may move what a label is placed
// by, it waits for its end (after).
func (h *Handle) place() {
	longer := h.lengthen()
	h.unplaced = h.unplaced || longer
	if h.unplaced && h.ed.State() == edit.Idle {
		h.unplaced = false
		svg.PlaceLabelsWith(h.d, svg.Options{VertexNotes: h.longV, EdgeNotes: h.longE})
	}
}

// lengthen keeps each annotation longer than its longest so far as the
// longest, and reports whether there was one of an edge, or of a vertex
// whose name, and so its annotation, is drawn outside its shape.
func (h *Handle) lengthen() bool {
	found := false
	// bound: the document's edges
	for i := range h.d.EdgeSlots() {
		if utf8.RuneCountInString(h.notesE[i].Text) > utf8.RuneCountInString(h.longE[i].Text) {
			h.longE[i], found = h.notesE[i], true
		}
	}
	// bound: the document's vertices
	for i := range h.d.VertexSlots() {
		if utf8.RuneCountInString(h.notesV[i].Text) > utf8.RuneCountInString(h.longV[i].Text) {
			h.longV[i] = h.notesV[i]
			found = found || h.d.Kinds().LabelBelow(h.d.Vertex(gw.VertexIndex(i)).Kind()) //nolint:gosec // bounded by the capacity
		}
	}
	return found
}

// placed notes the annotations as those the labels are placed with, by a
// layout or by a document's loading, which has none.
func (h *Handle) placed() {
	copy(h.longV, h.notesV)
	copy(h.longE, h.notesE)
	h.unplaced = false
}

// weighed reports whether an edge's annotation has another weight than
// it was drawn with: the strokes are scaled by the largest, so every
// weighted edge may then be drawn wider or narrower.
func (h *Handle) weighed() bool {
	// bound: the document's edges
	for i := range h.d.EdgeSlots() {
		if h.notesE[i].Weight != h.drawnE[i].Weight {
			return true
		}
	}
	return false
}

// keepNotes notes the annotations as those drawn.
func (h *Handle) keepNotes() {
	copy(h.drawnV, h.notesV)
	copy(h.drawnE, h.notesE)
}

// makeNotes makes the annotations' arrays for a document of the
// capacities, none given.
func (h *Handle) makeNotes(c gw.Caps) {
	h.notesV, h.notesE = make([]svg.Annotation, c.Vertices), make([]svg.Annotation, c.Edges)
	h.drawnV, h.drawnE = make([]svg.Annotation, c.Vertices), make([]svg.Annotation, c.Edges)
	h.longV, h.longE = make([]svg.Annotation, c.Vertices), make([]svg.Annotation, c.Edges)
}

// redrawn makes the page's element el as the one just written to buf is.
func (h *Handle) redrawn(el js.Value) {
	if !h.morph.holder.Truthy() {
		h.morph.holder = js.Global().Get("document").Call("createElementNS", "http://www.w3.org/2000/svg", "g")
	}
	h.morph.holder.Set("innerHTML", h.buf.String())
	h.morph.into(el, h.morph.holder.Get("firstChild"))
}

// morpher makes one element of the page as another is, keeping each node
// that has a counterpart.
type morpher struct {
	holder js.Value  // an element out of the page, which fragments are read into
	todo   []morphed // the pairs still to be made alike
}

// morphed is a node of the page and the one it is to be like.
type morphed struct{ old, like js.Value }

// into makes the node old, and all in it, as like is, which it takes
// apart. A part drawn as before is not touched.
func (m *morpher) into(old, like js.Value) {
	m.todo = append(m.todo[:0], morphed{old, like})
	// bound: the nodes of like, each paired at most once
	for len(m.todo) > 0 {
		p := m.todo[len(m.todo)-1]
		m.todo = m.todo[:len(m.todo)-1]
		if p.old.Call("isEqualNode", p.like).Bool() {
			continue
		}
		if p.like.Get("nodeType").Int() != elementNode {
			p.old.Set("nodeValue", p.like.Get("nodeValue"))
			continue
		}
		sameAttrs(p.old, p.like)
		m.children(p.old, p.like)
	}
}

// elementNode is the DOM's nodeType of an element.
const elementNode = 1

// children gives old the children like has, in order: each that has a
// counterpart among old's (counterpart) is paired with it, to be made
// alike in its turn, each without is moved in, and old's others go.
func (m *morpher) children(old, like js.Value) {
	at := old.Get("firstChild")
	n := like.Get("firstChild")
	// bound: like's children
	for !n.IsNull() {
		next := n.Get("nextSibling") // before n is moved
		if !at.IsNull() && at.Call("isEqualNode", n).Bool() {
			at, n = at.Get("nextSibling"), next // most are as they were
			continue
		}
		c := counterpart(at, n)
		if c.IsNull() {
			old.Call("insertBefore", n, at)
			n = next
			continue
		}
		// bound: old's children before the counterpart
		for !at.Equal(c) {
			at = removed(at)
		}
		m.todo = append(m.todo, morphed{c, n})
		at, n = c.Get("nextSibling"), next
	}
	// bound: old's children left
	for !at.IsNull() {
		at = removed(at)
	}
}

// removed takes a node out of the page, and is the one after it.
func removed(n js.Value) js.Value {
	next := n.Get("nextSibling")
	n.Call("remove")
	return next
}

// counterpart is the first node from at on, among its siblings, that n
// is drawn again as: of n's name and first class, as a label is whether
// it is cut or not; or null.
func counterpart(at, n js.Value) js.Value {
	name, class := n.Get("nodeName").String(), firstClass(n)
	// bound: the siblings
	for !at.IsNull() && (at.Get("nodeName").String() != name || firstClass(at) != class) {
		at = at.Get("nextSibling")
	}
	return at
}

// firstClass is a node's first class, or "" for one with none.
func firstClass(n js.Value) string {
	if n.Get("nodeType").Int() != elementNode {
		return ""
	}
	c := n.Call("getAttribute", "class")
	if c.IsNull() {
		return ""
	}
	first, _, _ := strings.Cut(c.String(), " ")
	return first
}

// sameAttrs gives old the attributes like has, and no others. Most have
// the same, which one comparison without their children tells.
func sameAttrs(old, like js.Value) {
	if old.Call("cloneNode", false).Call("isEqualNode", like.Call("cloneNode", false)).Bool() {
		return
	}
	names := like.Call("getAttributeNames")
	keep := make([]string, names.Length())
	// bound: like's attributes
	for i := range keep {
		keep[i] = names.Index(i).String()
		if x := like.Call("getAttribute", keep[i]); !old.Call("getAttribute", keep[i]).Equal(x) {
			old.Call("setAttribute", keep[i], x)
		}
	}
	names = old.Call("getAttributeNames")
	// bound: old's attributes
	for i := range names.Length() {
		if name := names.Index(i).String(); !slices.Contains(keep, name) {
			old.Call("removeAttribute", name)
		}
	}
}
