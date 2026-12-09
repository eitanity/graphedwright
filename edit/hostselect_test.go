package edit_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
)

// TestHostSelect: a host's selection of vertices and edges is taken in
// their order, each once, the view left where it was, where Reveal pans
// to its vertex; an element not live, hidden in a fold, or given during
// a gesture is refused, the selection left as it was. An edge drawn as
// one with others between the same fold selects them with it.
func TestHostSelect(t *testing.T) {
	d, e, g := grouped(t)
	inside := add(t, d, gw.Command{Op: gw.AddEdge, Kind: eOutcome, From: 1, To: 2, FromPort: 1, ToPort: 0}).Edges[0]
	d.ClearUndo()
	d.SetView(gw.Viewport{X: 0, Y: 0, W: 300, H: 200})
	view := d.View()
	if err := e.Select([]gw.VertexIndex{3, 0, 3}, []gw.EdgeIndex{0}); err != nil {
		t.Fatal(err)
	}
	sv, se := selected(e)
	if len(sv) != 2 || sv[0] != 3 || sv[1] != 0 || len(se) != 1 || se[0] != 0 {
		t.Errorf("selected %v %v", sv, se)
	}
	if d.View() != view {
		t.Errorf("the view moved: %+v, was %+v", d.View(), view)
	}
	// The control: Reveal pans to its vertex.
	if _, err := e.Reveal(3); err != nil || d.View() == view {
		t.Errorf("reveal: %v, view %+v", err, d.View())
	}
	d.SetView(view)
	want := func(what string, vs []gw.VertexIndex, es []gw.EdgeIndex) {
		t.Helper()
		if err := e.Select(vs, es); err == nil {
			t.Errorf("%s selected", what)
		}
		if sv, se := selected(e); len(sv) != 1 || sv[0] != 3 || len(se) != 0 {
			t.Errorf("%s: the selection is %v %v", what, sv, se)
		}
	}
	want("a vertex out of range", []gw.VertexIndex{3, 99}, nil)
	want("an edge out of range", nil, []gw.EdgeIndex{-1})
	add(t, d, gw.Command{Op: gw.DeleteEdge, Edge: 0})
	want("a deleted edge", []gw.VertexIndex{0}, []gw.EdgeIndex{0})
	add(t, d, gw.Command{Op: gw.Fold, Vertex: g})
	want("a vertex in a fold", []gw.VertexIndex{1}, nil)
	want("an edge in a fold", nil, []gw.EdgeIndex{inside})
	// b→c and a→c are drawn as one from the fold.
	if err := e.Select(nil, []gw.EdgeIndex{1}); err != nil {
		t.Fatal(err)
	}
	if _, se := selected(e); len(se) != 2 {
		t.Errorf("a merged edge selected %v", se)
	}
	if err := e.Select([]gw.VertexIndex{3}, nil); err != nil {
		t.Fatal(err)
	}
	e.SetMode(edit.Edit)
	send(t, e, down(620, 100, 0), move(640, 120))
	want("during a drag", []gw.VertexIndex{0}, nil)
	if d.View() != view {
		t.Errorf("the view moved: %+v", d.View())
	}
}
