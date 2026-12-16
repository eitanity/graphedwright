package edit

import (
	"errors"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit/gesture"
)

// errNotInPlace refuses to open the label input on a vertex whose kind's
// label is not edited in place (NoText).
var errNotInPlace = errors.New("edit: the vertex's kind is not edited in place")

// EditLabel selects vertex v alone and begins editing its label, or the
// attribute its kind edits in its place, as Enter on it does: the state
// is EditingText, and the host shows its input over the label holding
// EditText, then sends TextDone or TextCancel. For a host that names a
// vertex itself, such as one it adds on a drop, and offers the name to
// be typed over at once. It is refused, changing nothing, for a vertex
// that is not live, that a folded container hides, or whose kind is not
// edited in place (NoText); in view mode or held (ErrView, ErrHeld); and
// while a gesture is under way.
func (e *Editor) EditLabel(v gw.VertexIndex) error {
	switch {
	case !e.idle():
		return errBusy
	case !e.d.Vertex(v).Live():
		return errNotLive
	case e.d.Hidden(v):
		return errHidden
	case e.noText(v, gw.None):
		return errNotInPlace
	case e.g.Held():
		return ErrHeld
	case e.Mode() != Edit:
		return ErrView
	}
	e.clearSelection()
	e.selV = push(e.selV, v)
	return e.fire(gesture.Event{Kind: gesture.EvStartText, One: true}, input{ev: Event{Kind: Key, Key: keyEnter}})
}
