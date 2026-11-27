package dom

import (
	"syscall/js"

	"code.eitanity.com/graphedwright/edit"
)

// listen starts the page's events reaching a handle just mounted,
// unless its host gives them (Options.HostEvents).
func (h *Handle) listen() {
	if !h.hostEvents {
		listeners.add(h)
	}
}

// unlisten stops them, for a handle being destroyed.
func (h *Handle) unlisten() {
	if !h.hostEvents {
		listeners.remove(h)
	}
}

// The kinds of event Event takes, by their DOM names, in typeNames.
const (
	hostNone = iota
	hostMove
	hostLeave
	hostUp
	hostCancel
	hostDown
	hostWheel
	hostDoubleClick
	hostContextMenu
	hostKeyDown
	hostInput
	hostBlur
	hostFocusOut
	hostClick
	hostKinds
)

// hostTypeName is the DOM's name for a kind Event takes, as the
// listeners name it.
func hostTypeName(k int) string {
	switch k {
	case hostMove:
		return windowEventName(evPointerMove)
	case hostLeave:
		return hoverEventName(evHoverLeave)
	case hostUp:
		return windowEventName(evPointerUp)
	case hostCancel:
		return windowEventName(evPointerCancel)
	case hostFocusOut:
		return "focusout"
	}
	return elementEventName(elementKind(k))
}

// elementKind is the element listener's event a kind is, for one that
// happened in the handle's element.
func elementKind(k int) int {
	switch k {
	case hostDown:
		return evPointerDown
	case hostWheel:
		return evWheel
	case hostDoubleClick:
		return evDoubleClick
	case hostContextMenu:
		return evContextMenu
	case hostKeyDown:
		return evKeyDown
	case hostInput:
		return evInput
	case hostBlur, hostFocusOut:
		return evBlur
	}
	return evClick
}

// hostKind is the kind of the event's type, compared with the names
// made once as the page's strings, or hostNone.
func hostKind(typ js.Value) int {
	l := &listeners
	if !l.typesMade {
		l.typesMade = true
		for k := hostNone + 1; k < hostKinds; k++ {
			l.types[k] = js.ValueOf(hostTypeName(k))
		}
	}
	for k := hostNone + 1; k < hostKinds; k++ {
		if typ.Equal(l.types[k]) {
			return k
		}
	}
	return hostNone
}

// Event gives the handle one of the page's events, for a host that
// handles them itself (Options.HostEvents), and reports whether the
// handle took it. A move with no pointer down is a hover, as is a
// pointer's leaving; with one down, a move, a release or a cancel goes
// on with the gesture wherever it happened. Any other event is taken
// when it happened in the handle's element. Nothing is taken from a
// handle that listens for itself, or while a Host method runs.
func (h *Handle) Event(ev js.Value) bool {
	if !h.hostEvents || h.destroyed || h.inHost || ev.Type() != js.TypeObject {
		return false
	}
	k := hostKind(ev.Get("type"))
	switch k {
	case hostNone:
		return false
	case hostMove, hostLeave:
		h.pointer(edit.PointerMove, ev)
		return true
	case hostUp:
		if !h.ptr.down {
			return false
		}
		h.pointer(edit.PointerUp, ev)
		return true
	case hostCancel:
		if !h.ptr.down {
			return false
		}
		h.pointerCancel(ev)
		return true
	}
	if !h.el.Call("contains", ev.Get("target")).Bool() {
		return false
	}
	(&elementEvent{ev: elementKind(k)}).route(h, ev)
	return true
}

// Holding reports whether a pointer is down in the handle: until it is
// released or cancelled, a host that gives the handle its events should
// give it the pointer's moves and its release wherever they happen.
func (h *Handle) Holding() bool { return h.ptr.down }
