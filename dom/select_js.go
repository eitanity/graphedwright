package dom

import gw "code.eitanity.com/graphedwright"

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
