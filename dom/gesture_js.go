package dom

import "code.eitanity.com/graphedwright/edit"

// gesture tells the host that the editor's gesture began or ended: it
// calls Host.Gesture when whether the editor is idle differs from what
// the host was last told.
func (h *Handle) gesture() {
	if active := h.ed.State() != edit.Idle; active != h.gesturing {
		h.tellGesture(active)
	}
}

// endGesture tells the host that the gesture it was told of has ended,
// for Destroy, whose editor is not asked.
func (h *Handle) endGesture() {
	if h.gesturing {
		h.tellGesture(false)
	}
}

// tellGesture calls the host's Gesture.
func (h *Handle) tellGesture(active bool) {
	h.gesturing = active
	h.enter()
	h.host.Gesture(active)
	h.leave()
}
