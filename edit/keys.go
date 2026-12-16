package edit

import (
	"unicode/utf8"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit/gesture"
	"code.eitanity.com/graphedwright/svg"
)

// key handles a key press: Delete, the arrows, undo and redo, Enter or
// F2 and a printable character to edit a label, Ctrl+Enter to connect
// by key (link.go), Escape and Tab, and with Ctrl, = or + to zoom in, -
// to zoom out and 0 to fit the drawing. The zoom keys act in any state;
// the gesture machine decides the rest.
func (e *Editor) key(ev Event) error {
	if ev.Modifiers&Ctrl != 0 {
		switch ev.Key {
		case "=", "+":
			e.zoomBy(keyZoom)
			return nil
		case "-", "_":
			e.zoomBy(1 / keyZoom)
			return nil
		case "0":
			e.fit()
			return nil
		case "[", "]":
			if e.idle() {
				op := gw.Fold
				if ev.Key == "]" {
					op = gw.Unfold
				}
				return e.foldKey(op)
			}
		}
	}
	if ev.Key == "Escape" && e.focused && len(e.selV) == 0 && len(e.selE) == 0 {
		e.Unfocus()
		e.layout = true
	}
	kind := keyKind(ev)
	if kind == gesture.EvLink {
		one, err := e.linkable()
		if err != nil {
			return err
		}
		return e.fire(gesture.Event{Kind: kind, One: one}, input{ev: ev})
	}
	v, x, one := e.one()
	return e.fire(gesture.Event{Kind: kind, One: one, NoText: one && e.noText(v, x)}, input{ev: ev})
}

// The names of keys the editor reads in more than one place.
const (
	keyEnter = "Enter"
	keyLeft  = "ArrowLeft"
	keyUp    = "ArrowUp"
)

// keyKind is the gesture machine's name for a key press.
func keyKind(ev Event) gesture.EventKind {
	ctrl := ev.Modifiers&Ctrl != 0
	switch ev.Key {
	case "Escape":
		return gesture.EvEscape
	case "Tab":
		return gesture.EvTab
	case "Delete", "Backspace":
		return gesture.EvDelete
	case keyLeft, "ArrowRight", keyUp, "ArrowDown":
		return gesture.EvNudge
	case "z", "Z":
		if ctrl && ev.Modifiers&Shift != 0 {
			return gesture.EvRedo
		}
		if ctrl {
			return gesture.EvUndo
		}
	case "y", "Y":
		if ctrl {
			return gesture.EvRedo
		}
	case keyEnter, "F2":
		if ev.Key == keyEnter && ctrl {
			return gesture.EvLink
		}
		return gesture.EvStartText
	}
	if printable(ev.Key) && !ctrl {
		return gesture.EvType
	}
	return gesture.EvOtherKey
}

// printable reports whether a key names one character that types
// something, as against a key such as "Shift" or "ArrowLeft": one rune,
// not a control character.
func printable(key string) bool {
	r, n := utf8.DecodeRuneInString(key)
	return n == len(key) && n > 0 && r != utf8.RuneError && r >= ' ' && (r < 0x7f || r >= 0xa0)
}

// doubleClick edits the label of the vertex or edge at the point,
// selecting it alone.
func (e *Editor) doubleClick(ev Event) error {
	p := e.toDoc(ev.Point)
	hit := e.hitAt(p)
	if hit.Kind == svg.VertexHit && e.d.Vertex(hit.Vertex).Folded() && e.idle() {
		// A fold opens where a vertex's label would be edited.
		if e.g.Held() {
			return ErrHeld
		}
		if err := e.apply(gw.Command{Op: gw.Unfold, Vertex: hit.Vertex}); err != nil {
			return err
		}
		e.clearSelection()
		e.selV = push(e.selV, hit.Vertex)
		return nil
	}
	noText := false
	switch hit.Kind {
	case svg.VertexHit, svg.OutlineHit, svg.PortHit:
		noText = e.noText(hit.Vertex, gw.None)
	case svg.EdgeHit:
		noText = e.noText(gw.None, hit.Edge)
	case svg.Background:
	}
	return e.fire(gesture.Event{Kind: gesture.EvDoubleClick, Hit: hitOf(hit), NoText: noText}, input{p: p, hit: hit, ev: ev})
}

// deleteSelection removes the selected edges, then the vertices with
// their edges, as one step to undo.
func (e *Editor) deleteSelection() error {
	e.d.Group()
	defer e.d.EndGroup()
	for _, x := range e.selE {
		if e.d.Edge(x).Live() {
			if err := e.apply(gw.Command{Op: gw.DeleteEdge, Edge: x}); err != nil {
				return err
			}
		}
	}
	for _, v := range e.selV {
		if e.d.Vertex(v).Live() {
			if err := e.apply(gw.Command{Op: gw.DeleteVertex, Vertex: v}); err != nil {
				return err
			}
		}
	}
	e.clearSelection()
	return nil
}

// nudgeKey moves the selected vertices by one grid unit in the arrow's
// direction.
func (e *Editor) nudgeKey(key string) error {
	switch key {
	case keyLeft:
		return e.nudge(-e.grid, 0)
	case "ArrowRight":
		return e.nudge(e.grid, 0)
	case keyUp:
		return e.nudge(0, -e.grid)
	case "ArrowDown":
		return e.nudge(0, e.grid)
	}
	return nil
}

// nudge moves the selected vertices by dx and dy, as one step to undo.
func (e *Editor) nudge(dx, dy float64) error {
	e.d.Group()
	defer e.d.EndGroup()
	for _, v := range e.selV {
		pos := e.d.Vertex(v).Pos()
		if err := e.apply(gw.Command{Op: gw.Move, Vertex: v, Pos: gw.Point{X: pos.X + dx, Y: pos.Y + dy}}); err != nil {
			return err
		}
	}
	return nil
}

func (e *Editor) undo() {
	if ch, ok := e.d.Undo(); ok {
		e.record(ch)
		e.dropDead()
	}
}

func (e *Editor) redo() {
	if ch, ok := e.d.Redo(); ok {
		e.record(ch)
		e.dropDead()
	}
}

// tab moves the selection to the next live vertex in index order,
// wrapping; from nothing, to the first.
func (e *Editor) tab() {
	start := -1
	if len(e.selV) > 0 {
		start = int(e.selV[len(e.selV)-1])
	}
	n := e.d.VertexSlots()
	// bound: the vertex slots
	for k := 1; k <= n; k++ {
		i := (start + k) % n
		if e.d.Vertex(gw.VertexIndex(i)).Live() { //nolint:gosec // bounded by the capacity
			e.selectVertex(gw.VertexIndex(i), false) //nolint:gosec // bounded by the capacity
			return
		}
	}
}

// startText begins editing the label of the one selected element, with
// the key typed to begin it when the event was a printable key.
func (e *Editor) startText(k gesture.EventKind, key string) {
	v, x, ok := e.one()
	if !ok {
		return
	}
	typed := ""
	if k == gesture.EvType {
		typed = key
	}
	e.editV, e.editE, e.typed = v, x, typed
}

// commitText sets the label of the element being edited to the host's
// final text, or the attribute its kind edits in place of the label,
// each line given back the icon its source started it with.
func (e *Editor) commitText(text string) error {
	out, icons, err := e.commitSource(text)
	if err != nil {
		return err
	}
	if icons {
		text = commandText(out)
	}
	if key := e.editAttr(); key != "" {
		return e.apply(gw.Command{Op: gw.SetAttr, Vertex: e.editV, Edge: e.editE, Key: key, Value: text})
	}
	return e.apply(gw.Command{Op: gw.Relabel, Vertex: e.editV, Edge: e.editE, Text: text})
}

// editAttr is the attribute the kind of the element being edited edits
// in place of its label, or "".
func (e *Editor) editAttr() string {
	if e.editV != gw.None {
		return e.d.Kinds().Vertex(e.d.Vertex(e.editV).Kind()).EditAttr()
	}
	if e.editE != gw.None {
		return e.d.Kinds().Edge(e.d.Edge(e.editE).Kind()).EditAttr()
	}
	return ""
}

// paletteStart begins placing a vertex kind from the palette, or for an
// edge kind chooses it for the edges drawn from now on. A kind only the
// host makes (NoPalette) is refused, and nothing begins.
func (e *Editor) paletteStart(ev Event) error {
	k := gesture.EvPaletteVertex
	if ev.IsEdge {
		k = gesture.EvPaletteEdge
	}
	if e.notInPalette(ev.Item, ev.IsEdge) {
		return ErrNotInPalette
	}
	return e.fire(gesture.Event{Kind: k}, input{ev: ev})
}

// notInPalette reports whether the kind is one only the host makes.
func (e *Editor) notInPalette(item gw.KindIndex, isEdge bool) bool {
	if isEdge {
		return e.d.Kinds().Edge(item).NoPalette()
	}
	return e.d.Kinds().Vertex(item).NoPalette()
}

// chooseEdge chooses an edge kind for new edges, or unchooses it when it
// was chosen, as a tool palette does.
func (e *Editor) chooseEdge(item gw.KindIndex) {
	k := gw.KindIndex(gw.None)
	if item != e.edgeKind && item >= 0 && int(item) < e.d.Kinds().EdgeKinds() {
		k = item
	}
	e.edgeKind = k
}
