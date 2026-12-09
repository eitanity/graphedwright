package dom

import (
	"errors"

	gw "code.eitanity.com/graphedwright"
)

// errOutside refuses a placement at a point outside the drawing.
var errOutside = errors.New("the point is outside the drawing")

// Place adds a vertex of the kind under the client point, as a drop from
// the palette does (edit.Editor.Place): at the snapped document point,
// placed, in the container there that takes it, and selected, as one
// step for Undo, drawn and reported to Changed and Selected. It is for a
// host with a palette of its own, which mounts with NoPalette. It is
// refused, changing nothing, for a point outside the drawing, in view
// mode, while held, during a gesture, and for a kind that is not a vertex
// kind; a follow-up that cannot be completed takes it back, as for
// Apply. It clears the outline Ghost drew.
func (h *Handle) Place(kind gw.KindIndex, clientX, clientY float64) error {
	if err := h.refuse(); err != nil {
		return err
	}
	if !h.inDrawing(clientX, clientY) {
		return errOutside
	}
	h.d.Group()
	ch, err := h.ed.Place(kind, h.toDoc(clientX, clientY))
	if back := h.after(ch, nil); err == nil {
		err = back
	}
	return err
}

// Ghost outlines a vertex of the kind where Place would add it for the
// client point, in edit mode, so that a drag from the host's own palette
// is seen as one from the palette is: the kind's shape at its size, on
// the grid. gw.None, or a point outside the drawing, clears it. It
// changes nothing in the document and reports nothing; a kind that is
// not a vertex kind is refused. The overlay is drawn again only when the
// outline moves or goes.
func (h *Handle) Ghost(kind gw.KindIndex, clientX, clientY float64) error {
	if err := h.refuse(); err != nil {
		return err
	}
	if kind != gw.None && !h.inDrawing(clientX, clientY) {
		kind = gw.None
	}
	k0, at0, on0 := h.ed.Placing()
	if err := h.ed.ShowPlacing(kind, h.toDoc(clientX, clientY)); err != nil {
		return err
	}
	if k, at, on := h.ed.Placing(); on != on0 || on && (k != k0 || at != at0) {
		h.renderOverlay()
	}
	return nil
}

// inDrawing reports whether the client point is over the drawing.
func (h *Handle) inDrawing(x, y float64) bool {
	r := h.drawing().Call("getBoundingClientRect")
	return x >= r.Get("left").Float() && x <= r.Get("right").Float() && y >= r.Get("top").Float() && y <= r.Get("bottom").Float()
}
