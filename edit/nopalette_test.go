package edit_test

import (
	"errors"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
)

// hostOnly is a schema with a vertex kind and an edge kind only the host
// makes, the edge kind first, so that it would be taken by an edge drawn
// with no kind chosen were it not left out, and a kind of each the user
// makes.
func hostOnly(t *testing.T) (*gw.Document, *edit.Editor) {
	t.Helper()
	d, err := makeDoc(gw.Schema{
		VertexKinds: []gw.VertexKind{
			{Name: "step", Size: gw.Size{W: 80, H: 40}},
			{Name: "copy", Size: gw.Size{W: 80, H: 40}, NoPalette: true},
		},
		EdgeKinds: []gw.EdgeKind{
			{Name: "joins", Arrow: true, NoPalette: true},
			{Name: "next", Arrow: true},
		},
	}, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []float64{100, 300} {
		if _, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: 0, Pos: pt(x, 100)}); err != nil {
			t.Fatal(err)
		}
	}
	d.SetView(gw.Viewport{W: 800, H: 200})
	d.ClearUndo()
	return d, edit.New(d, edit.Edit, 8)
}

// TestNoPaletteRefused: a palette press on a kind only the host makes is
// refused, for a vertex kind and an edge kind, and begins nothing; a
// release after it adds nothing. Control: the user's kinds are taken.
func TestNoPaletteRefused(t *testing.T) {
	d, e := hostOnly(t)
	for _, isEdge := range []bool{false, true} {
		_, err := e.Handle(edit.Event{Kind: edit.PaletteStart, Item: 1 - boolKind(isEdge), IsEdge: isEdge})
		if !errors.Is(err, edit.ErrNotInPalette) || e.State() != edit.Idle || e.EdgeKind() != gw.None {
			t.Errorf("edge %v: %v, state %v, edge kind %v", isEdge, err, e.State(), e.EdgeKind())
		}
	}
	send(t, e, move(500, 150), up(500, 150))
	if d.LiveVertices() != 2 || d.CanUndo() {
		t.Errorf("a release after the refusal added %d vertices", d.LiveVertices()-2)
	}
	// Control: the user's kinds.
	send(t, e, edit.Event{Kind: edit.PaletteStart, Item: 0}, move(500, 150), up(500, 150))
	send(t, e, edit.Event{Kind: edit.PaletteStart, Item: 1, IsEdge: true})
	if d.LiveVertices() != 3 || e.EdgeKind() != 1 {
		t.Errorf("the user's kinds: %d vertices, edge kind %v", d.LiveVertices(), e.EdgeKind())
	}
}

// boolKind is 1 for true: the edge kind only the host makes is 0 and the
// vertex kind 1.
func boolKind(b bool) gw.KindIndex {
	if b {
		return 1
	}
	return 0
}

// TestNoPaletteEdgeKind: an edge drawn from a vertex's outline with no
// kind chosen takes the first kind that joins its ends and is not one
// only the host makes. With only such a kind joining them, none is drawn.
func TestNoPaletteEdgeKind(t *testing.T) {
	d, e := hostOnly(t)
	// From a's outline band, inside its right side, to b.
	send(t, e, down(138, 100, 0), move(220, 100), move(300, 100), up(300, 100))
	if d.LiveEdges() != 1 || d.Edge(0).Kind() != 1 {
		t.Fatalf("edges %d, the first of kind %v, want one of kind 1", d.LiveEdges(), d.Edge(0).Kind())
	}

	d2, err := makeDoc(gw.Schema{
		VertexKinds: []gw.VertexKind{{Name: "step", Size: gw.Size{W: 80, H: 40}}},
		EdgeKinds:   []gw.EdgeKind{{Name: "joins", Arrow: true, NoPalette: true}},
	}, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []float64{100, 300} {
		if _, err := d2.Apply(gw.Command{Op: gw.AddVertex, Kind: 0, Pos: pt(x, 100)}); err != nil {
			t.Fatal(err)
		}
	}
	d2.SetView(gw.Viewport{W: 800, H: 200})
	e2 := edit.New(d2, edit.Edit, 8)
	for _, ev := range []edit.Event{down(138, 100, 0), move(220, 100), move(300, 100), up(300, 100)} {
		_, _ = e2.Handle(ev) // discarded: the release is refused, checked below
	}
	if d2.LiveEdges() != 0 {
		t.Errorf("an edge of a kind only the host makes was drawn: %d", d2.LiveEdges())
	}
}

// TestNoPaletteHost: the host makes elements of the kinds the palette
// leaves out: by command, and by Place, its own palette's call.
func TestNoPaletteHost(t *testing.T) {
	d, e := hostOnly(t)
	if _, err := d.Apply(gw.Command{Op: gw.AddEdge, Kind: 0, From: 0, To: 1, FromPort: gw.None, ToPort: gw.None}); err != nil {
		t.Errorf("AddEdge of a host's kind: %v", err)
	}
	if _, err := e.Place(1, pt(500, 100)); err != nil || d.Vertex(gw.VertexIndex(d.VertexSlots()-1)).Kind() != 1 { //nolint:gosec // within the capacity
		t.Errorf("Place of a host's kind: %v", err)
	}
}
