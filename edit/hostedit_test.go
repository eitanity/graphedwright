package edit_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
)

// TestHostEditLabel: a host opens the label input on a vertex as Enter
// on it does, the vertex selected alone; the text done relabels it, one
// step for Undo. A vertex not live, hidden in a fold or of a kind not
// edited in place, and a call in view mode or during a gesture, are
// refused, nothing opened and the selection kept.
func TestHostEditLabel(t *testing.T) {
	s := schema()
	s.VertexKinds[kLeaf].NoText = true
	d, err := makeDoc(s, gw.Caps{Vertices: 16, Edges: 16})
	if err != nil {
		t.Fatal(err)
	}
	var ids [4]gw.VertexIndex
	for i, c := range []struct {
		kind gw.KindIndex
		id   string
		x    float64
	}{{kNode, "a", 220}, {kNode, "b", 420}, {kLeaf, "c", 620}, {kGroup, "g", 220}} {
		ids[i] = add(t, d, gw.Command{Op: gw.AddVertex, Kind: c.kind, ID: gw.ID(c.id), Text: c.id}).Vertices[0]
		add(t, d, gw.Command{Op: gw.Move, Vertex: ids[i], Pos: pt(c.x, 100)})
	}
	a, b, c, g := ids[0], ids[1], ids[2], ids[3]
	d.SetView(gw.Viewport{X: 0, Y: 0, W: 800, H: 200})
	d.ClearUndo()
	e := edit.New(d, edit.Edit, 8)
	opened := func(step string, v gw.VertexIndex, text string) {
		t.Helper()
		ev, ex := e.Editing()
		sv, se := selected(e)
		if e.State() != edit.EditingText || ev != v || ex != gw.None || e.EditText() != text || len(sv) != 1 || sv[0] != v || len(se) != 0 {
			t.Errorf("%s: state %d editing %d,%d text %q selected %v %v", step, e.State(), ev, ex, e.EditText(), sv, se)
		}
	}
	// The control: Enter on a selected vertex opens the same input.
	send(t, e, down(420, 100, 0), up(420, 100), key("Enter", 0))
	opened("Enter", b, "b")
	send(t, e, edit.Event{Kind: edit.TextCancel})

	if err := e.EditLabel(a); err != nil {
		t.Fatal(err)
	}
	opened("EditLabel", a, "a")
	send(t, e, edit.Event{Kind: edit.TextDone, Text: "Pump"})
	if d.Vertex(a).Label() != "Pump" || e.State() != edit.Idle {
		t.Fatalf("label %q, state %d", d.Vertex(a).Label(), e.State())
	}
	d.Undo()
	if d.Vertex(a).Label() != "a" || d.CanUndo() {
		t.Errorf("one undo: label %q, more to undo %v", d.Vertex(a).Label(), d.CanUndo())
	}

	refused := func(what string, v gw.VertexIndex) {
		t.Helper()
		if err := e.EditLabel(v); err == nil {
			t.Errorf("%s opened", what)
		}
		if sv, _ := selected(e); e.State() == edit.EditingText || len(sv) != 1 || sv[0] != a {
			t.Errorf("%s: state %d, selected %v", what, e.State(), sv)
		}
	}
	refused("a vertex out of range", 99)
	add(t, d, gw.Command{Op: gw.DeleteVertex, Vertex: b})
	refused("a deleted vertex", b)
	refused("a kind not edited in place", c)
	add(t, d, gw.Command{Op: gw.SetParent, Vertex: a, To: g})
	add(t, d, gw.Command{Op: gw.Fold, Vertex: g})
	refused("a vertex in a fold", a)
	add(t, d, gw.Command{Op: gw.Unfold, Vertex: g})
	e.SetMode(edit.View)
	refused("in view mode", g)
	e.SetMode(edit.Edit)
	send(t, e, down(220, 100, 0), move(240, 120))
	refused("during a drag", g)
}
