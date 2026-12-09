package dom

import (
	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
)

// Select makes the vertices and edges given the selection and redraws
// it, leaving the view where it is, and reports it to the host's
// Selected as a click does; a host that loads its document again after
// an undo keeps what was selected so (edit.Editor.Select). An element
// not live, or hidden in a folded container, is refused, reported to
// the host's Refused, and the selection is left as it was.
func (h *Handle) Select(vertices []gw.VertexIndex, edges []gw.EdgeIndex) error {
	if err := h.refuse(); err != nil {
		return err
	}
	h.d.Group()
	err := h.ed.Select(vertices, edges)
	if back := h.after(gw.Change{}, err); err == nil {
		err = back
	}
	return err
}

// Reload is Load keeping the view last drawn, so that a host that builds
// its document again, after an undo for one, shows it where the user
// was looking rather than fitted. The document's own view is replaced.
func (h *Handle) Reload(d *gw.Document) error { return h.load(d, true) }

// EditLabel selects vertex v alone and opens the label input over it,
// holding its label selected, as Enter on it does (edit.Editor.EditLabel),
// so that a host that names a vertex itself, one it adds on a drop for
// one, offers the name to be typed over at once. The selection is
// reported to Selected and the input to EditingLabel. A vertex not live,
// hidden in a folded container or of a kind not edited in place is
// refused, as is a call in view mode, held or during a gesture: the
// refusal is reported to Refused and nothing opens.
func (h *Handle) EditLabel(v gw.VertexIndex) error {
	if err := h.refuse(); err != nil {
		return err
	}
	h.d.Group()
	err := h.ed.EditLabel(v)
	if back := h.after(gw.Change{}, err); err == nil {
		err = back
	}
	if err == nil && h.ed.State() == edit.EditingText {
		h.showInput()
	}
	return err
}
