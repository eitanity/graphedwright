package edit

import (
	"errors"

	gw "code.eitanity.com/graphedwright"
)

// errHidden refuses a selection of an element a folded container hides,
// which is not drawn to be seen selected; Reveal shows a vertex.
var errHidden = errors.New("edit: the element is hidden in a folded container")

// Select makes the vertices and edges given the selection, in their
// order, each once, for a host that keeps what was selected across a
// load of its document; the view is left where it is, as Reveal does
// not. It is refused, leaving the selection as it was, for an element
// that is not live or that a folded container hides, and while a
// gesture is under way. An edge drawn as one with others between the
// same folded containers selects them with it, as a click on it does.
func (e *Editor) Select(vertices []gw.VertexIndex, edges []gw.EdgeIndex) error {
	if !e.idle() {
		return errBusy
	}
	for _, v := range vertices {
		switch {
		case !e.d.Vertex(v).Live():
			return errNotLive
		case e.d.Hidden(v):
			return errHidden
		}
	}
	for _, x := range edges {
		switch {
		case !e.d.Edge(x).Live():
			return errNotLive
		case e.d.EdgeHidden(x):
			return errHidden
		}
	}
	e.clearSelection()
	for _, v := range vertices {
		if !e.isSelectedV(v) {
			e.selV = push(e.selV, v)
		}
	}
	for _, x := range edges {
		if !e.isSelectedE(x) {
			e.selE = push(e.selE, x)
			e.selectMerged(x)
		}
	}
	return nil
}
