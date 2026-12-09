package edit_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
)

// TestSharedEdgeItem: edge kinds of one title share a palette item;
// chosen, it draws each edge as the first of them the schema allows
// between its ends, as one undo step: here "outcome" from a node to a
// node and "finish" from a node to a leaf, both "Sequence flow".
func TestSharedEdgeItem(t *testing.T) {
	s := schema()
	s.EdgeKinds[eOutcome].To = []gw.KindIndex{kNode}
	s.EdgeKinds[eOutcome].Title = "Sequence flow"
	s.EdgeKinds = append(s.EdgeKinds, gw.EdgeKind{Name: "finish", Title: "Sequence flow", From: []gw.KindIndex{kNode}, To: []gw.KindIndex{kLeaf}})
	finish := gw.KindIndex(len(s.EdgeKinds) - 1) //nolint:gosec // a few kinds
	d, err := makeDoc(s, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		kind gw.KindIndex
		id   string
		x    float64
	}{{kSource, "s", 60}, {kNode, "a", 220}, {kNode, "b", 420}, {kLeaf, "c", 620}} {
		ch := add(t, d, gw.Command{Op: gw.AddVertex, Kind: v.kind, ID: gw.ID(v.id), Text: v.id})
		add(t, d, gw.Command{Op: gw.Move, Vertex: ch.Vertices[0], Pos: pt(v.x, 100)})
	}
	d.SetView(gw.Viewport{X: 0, Y: 0, W: 800, H: 200})
	d.ClearUndo()
	e := edit.New(d, edit.Edit, 8)
	send(t, e, edit.Event{Kind: edit.PaletteStart, Item: eOutcome, IsEdge: true})
	if e.EdgeKind() != eOutcome {
		t.Fatalf("chosen %d", e.EdgeKind())
	}
	send(t, e, down(280, 100, 0), up(360, 100))
	send(t, e, down(480, 100, 0), up(620, 100))
	if d.LiveEdges() != 2 || d.Edge(0).Kind() != eOutcome || d.Edge(1).Kind() != finish || d.Edge(1).To() != 3 {
		t.Fatalf("%d edges: kinds %d and %d", d.LiveEdges(), d.Edge(0).Kind(), d.Edge(1).Kind())
	}
	d.Undo()
	if d.LiveEdges() != 1 || d.Edge(1).Live() {
		t.Errorf("one undo left %d edges", d.LiveEdges())
	}
}
