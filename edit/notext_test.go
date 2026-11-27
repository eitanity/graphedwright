package edit_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
)

// TestNoText: an element of a kind not edited in place, double-clicked
// or typed at with it selected, is selected alone and opened for the
// host, with no input and no command; a kind without it edits its label
// as before; in view mode a double-click opens nothing.
func TestNoText(t *testing.T) {
	s := schema()
	s.EdgeKinds[1].NoText = true
	d, err := makeDoc(s, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []float64{220, 420} {
		ch, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: kNode, Text: "n"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Apply(gw.Command{Op: gw.Move, Vertex: ch.Vertices[0], Pos: pt(x, 100)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Apply(gw.Command{Op: gw.AddEdge, Kind: 1, From: 0, To: 1, FromPort: 1, ToPort: 0}); err != nil {
		t.Fatal(err)
	}
	d.SetView(gw.Viewport{X: 0, Y: 0, W: 800, H: 200})
	d.ClearUndo()
	e := edit.New(d, edit.Edit, 8)
	onEdge := edit.Event{Kind: edit.DoubleClick, Point: pt(320, 100)}
	opened := func(step string, v gw.VertexIndex, x gw.EdgeIndex) {
		t.Helper()
		ov, ox, ok := e.Opened()
		sv, se := e.Selected(make([]gw.VertexIndex, 0, 4), make([]gw.EdgeIndex, 0, 4))
		one := len(sv)+len(se) == 1 && (v != gw.None && len(sv) == 1 && sv[0] == v || x != gw.None && len(se) == 1 && se[0] == x)
		if !ok || ov != v || ox != x || e.State() != edit.Idle || d.CanUndo() || !one {
			t.Errorf("%s: opened %v %d %d, want %d %d; state %d, something to undo %v, selected %v %v", step, ok, ov, ox, v, x, e.State(), d.CanUndo(), sv, se)
		}
	}

	send(t, e, onEdge)
	opened("a double-click on the edge", gw.None, 0)
	for _, k := range []string{"x", "Enter", "F2"} {
		send(t, e, key(k, 0))
		opened("the key "+k+" with the edge selected", gw.None, 0)
	}
	if send(t, e, key("Escape", 0)); d.Edge(0).Label() != "" {
		t.Errorf("the edge's label became %q", d.Edge(0).Label())
	}

	// The control: the vertex's kind is edited in place.
	send(t, e, edit.Event{Kind: edit.DoubleClick, Point: pt(220, 100)})
	if _, _, ok := e.Opened(); ok || e.State() != edit.EditingText {
		t.Errorf("a double-click on the vertex: opened %v, state %d", ok, e.State())
	}
	send(t, e, edit.Event{Kind: edit.TextCancel})

	// The opening is the last event's alone.
	send(t, e, onEdge, edit.Event{Kind: edit.PointerMove, Point: pt(10, 10)})
	if _, _, ok := e.Opened(); ok {
		t.Error("still opened after a move")
	}

	// In view mode a double-click on the edge opens nothing.
	e.SetMode(edit.View)
	_, _ = e.Handle(onEdge)
	if _, _, ok := e.Opened(); ok {
		t.Error("opened in view mode")
	}
}
