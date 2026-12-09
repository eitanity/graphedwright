package edit

import (
	"errors"

	gw "code.eitanity.com/graphedwright"
)

// errNotVertexKind refuses a placement or an outline of a kind that is
// not one of the schema's vertex kinds.
var errNotVertexKind = errors.New("edit: not a vertex kind of the schema")

// Place adds a vertex of the kind at the point, in document units, as a
// drop from the palette does: centred on the point snapped to the grid,
// kept within the viewport, placed, put in the container there that
// takes it, and selected alone, as one step for Undo. It is for a host
// with a palette of its own, and takes any vertex kind, one the palette
// leaves out (NoPalette) included. It is refused, changing nothing, in view
// mode, while held, while a gesture is under way, and for a kind that is
// not a vertex kind; a refusal of the document's is returned as Handle
// returns it. It clears the outline ShowPlacing drew.
func (e *Editor) Place(kind gw.KindIndex, p gw.Point) (gw.Change, error) {
	e.resetChange()
	e.placingKind = gw.None
	switch {
	case e.g.View():
		return gw.Change{}, ErrView
	case e.g.Held():
		return gw.Change{}, ErrHeld
	case !e.idle():
		return gw.Change{}, errBusy
	case kind < 0 || int(kind) >= e.d.Kinds().VertexKinds():
		return gw.Change{}, errNotVertexKind
	}
	e.d.Group()
	e.item = kind
	err := e.place(p)
	e.d.EndGroup()
	return gw.Change{Vertices: e.changeV, Edges: e.changeE, Layout: e.layout}, err
}

// ShowPlacing has the overlay outline a vertex of the kind where Place
// would add it for the point, in document units, so that a drag from a
// host's own palette is seen as one from the palette is; gw.None clears
// it. It changes nothing in the document, and is refused for a kind that
// is not a vertex kind, leaving the outline as it was. The overlay draws
// it in edit mode alone.
func (e *Editor) ShowPlacing(kind gw.KindIndex, p gw.Point) error {
	if kind == gw.None {
		e.placingKind = gw.None
		return nil
	}
	if kind < 0 || int(kind) >= e.d.Kinds().VertexKinds() {
		return errNotVertexKind
	}
	e.placingKind, e.placingAt = kind, e.inView(e.snap(p), kind)
	return nil
}

// Placing is the vertex kind the overlay outlines, and where; ok is
// false when it outlines none. It is ShowPlacing's, or else, while a
// palette item is carried over the drawing, the item where a release
// would add it: the kind's shape at its size follows the pointer.
func (e *Editor) Placing() (kind gw.KindIndex, at gw.Point, ok bool) {
	if e.placingKind != gw.None {
		return e.placingKind, e.placingAt, true
	}
	if e.g.Activity() == Placing && e.overDrawing && e.item >= 0 && int(e.item) < e.d.Kinds().VertexKinds() {
		return e.item, e.inView(e.snap(e.last), e.item), true
	}
	return gw.None, gw.Point{}, false
}
