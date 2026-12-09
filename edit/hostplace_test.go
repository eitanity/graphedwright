package edit_test

import (
	"errors"
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
	"code.eitanity.com/graphedwright/svg"
)

// TestPlace: Place adds a vertex of the kind at the snapped point,
// placed and selected alone, in the container there that takes it, as
// one step for Undo, as a drop from the palette does.
func TestPlace(t *testing.T) {
	d, e := fixture(t, gw.Caps{})
	ch, err := e.Place(kLeaf, pt(301, 153))
	if err != nil {
		t.Fatal(err)
	}
	v := gw.VertexIndex(d.VertexSlots() - 1) //nolint:gosec // the vertex just added, within the capacity
	x := d.Vertex(v)
	if !x.Live() || x.Kind() != kLeaf || x.Pos() != pt(304, 152) || !x.Placed() || x.Parent() != gw.None {
		t.Errorf("placed: live %v, kind %v at %v, placed %v, parent %v", x.Live(), x.Kind(), x.Pos(), x.Placed(), x.Parent())
	}
	if sv, se := selected(e); len(sv) != 1 || sv[0] != v || len(se) != 0 {
		t.Errorf("selection %v %v, want %v alone", sv, se, v)
	}
	if len(ch.Vertices) == 0 || ch.Vertices[0] != v {
		t.Errorf("change %+v does not name %v", ch, v)
	}

	// Into a container: the add and the SetParent are one step.
	if _, err := e.Place(kGroup, pt(700, 160)); err != nil {
		t.Fatal(err)
	}
	g := gw.VertexIndex(d.VertexSlots() - 1) //nolint:gosec // the vertex just added, within the capacity
	if _, err := e.Place(kSource, d.Vertex(g).Pos()); err != nil {
		t.Fatal(err)
	}
	in := gw.VertexIndex(d.VertexSlots() - 1) //nolint:gosec // the vertex just added, within the capacity
	if d.Vertex(in).Parent() != g {
		t.Errorf("placed in the group: parent %v, want %v", d.Vertex(in).Parent(), g)
	}
	d.Undo()
	if d.Vertex(in).Live() || !d.Vertex(g).Live() {
		t.Errorf("one undo: the placed vertex live %v, the group live %v", d.Vertex(in).Live(), d.Vertex(g).Live())
	}
	d.Undo()
	d.Undo()
	if d.LiveVertices() != 4 || d.CanUndo() {
		t.Errorf("three undos left %d vertices, more to undo %v", d.LiveVertices(), d.CanUndo())
	}
}

// TestPlaceRefused: Place changes nothing in view mode, while held,
// during a gesture, and for a kind that is not a vertex kind.
func TestPlaceRefused(t *testing.T) {
	d, e := fixture(t, gw.Caps{})
	before := snapshot(d)
	try := func(what string, kind gw.KindIndex, want error) {
		t.Helper()
		ch, err := e.Place(kind, pt(300, 150))
		if err == nil || want != nil && !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
		if snapshot(d) != before || d.CanUndo() || len(ch.Vertices) != 0 {
			t.Errorf("%s changed the document: %s", what, snapshot(d))
		}
	}
	try("a kind out of range", gw.KindIndex(99), nil)
	try("no kind", gw.None, nil)
	e.SetMode(edit.View)
	try("view mode", kLeaf, edit.ErrView)
	e.SetMode(edit.Edit)
	e.Hold()
	try("held", kLeaf, edit.ErrHeld)
	e.Release()
	send(t, e, down(220, 100, 0), move(260, 100))
	before = snapshot(d) // the drag moves the vertex as it goes
	try("during a drag", kLeaf, nil)
	send(t, e, up(260, 100))
}

// TestShowPlacing: ShowPlacing has the overlay outline a vertex kind
// where Place would add it, snapped and kept in the view, in edit mode
// alone; gw.None clears it, a kind out of range is refused and leaves
// it, Place clears it; it allocates nothing.
func TestShowPlacing(t *testing.T) {
	d, e := fixture(t, gw.Caps{})
	if _, _, ok := e.Placing(); ok {
		t.Fatal("an outline before any is shown")
	}
	if err := e.ShowPlacing(kNode, pt(301, 99)); err != nil {
		t.Fatal(err)
	}
	if k, at, ok := e.Placing(); !ok || k != kNode || at != pt(304, 96) {
		t.Errorf("outline %v at %v (%v)", k, at, ok)
	}
	// Kept in the view, as Place keeps the vertex.
	if err := e.ShowPlacing(kNode, pt(797, 199)); err != nil {
		t.Fatal(err)
	}
	if _, at, _ := e.Placing(); at != pt(740, 182) {
		t.Errorf("outline at the view's corner at %v, want (740, 182)", at)
	}
	if err := e.ShowPlacing(gw.KindIndex(99), pt(0, 0)); err == nil {
		t.Error("a kind out of range was outlined")
	}
	if k, _, ok := e.Placing(); !ok || k != kNode {
		t.Errorf("a refused kind changed the outline: %v %v", k, ok)
	}

	var opts svg.Options
	e.Overlay(&opts)
	var b strings.Builder
	if err := svg.New().RenderOverlay(d, opts, &b); err != nil {
		t.Fatal(err)
	}
	if want := `<g class="placing" transform="translate(740 182)"><rect class="ghost" x="-60" y="-18" width="120" height="36" rx="6"/></g>`; !strings.Contains(b.String(), want) {
		t.Errorf("overlay %s\nwant %s", b.String(), want)
	}
	e.SetMode(edit.View)
	e.Overlay(&opts)
	b.Reset()
	if err := svg.New().RenderOverlay(d, opts, &b); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "placing") {
		t.Errorf("outlined in view mode: %s", b.String())
	}
	e.SetMode(edit.Edit)

	if err := e.ShowPlacing(gw.None, pt(0, 0)); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := e.Placing(); ok {
		t.Error("gw.None left the outline")
	}
	if err := e.ShowPlacing(kLeaf, pt(300, 150)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Place(kLeaf, pt(300, 150)); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := e.Placing(); ok {
		t.Error("Place left the outline")
	}

	if n := testing.AllocsPerRun(100, func() {
		_ = e.ShowPlacing(kNode, pt(301, 99)) // discarded: a kind in range
		_, _, _ = e.Placing()
	}); n != 0 {
		t.Errorf("ShowPlacing allocates %v", n)
	}
}

// TestPaletteOutline: while a palette item is carried over the drawing,
// the overlay outlines its kind where a release would add it; a move
// off the drawing (Off) takes the outline away, and a release there adds
// nothing; a release over it adds the vertex where the outline was. A
// host that never sets Off has a release add the vertex wherever it is.
func TestPaletteOutline(t *testing.T) {
	d, e := fixture(t, gw.Caps{})
	palette := edit.Event{Kind: edit.PaletteStart, Item: kLeaf}
	send(t, e, palette)
	if _, _, ok := e.Placing(); ok {
		t.Error("an outline before the pointer moved over the drawing")
	}
	send(t, e, move(301, 153))
	k, at, ok := e.Placing()
	if !ok || k != kLeaf || at != pt(304, 152) {
		t.Errorf("outline %v at %v (%v), want the leaf at (304, 152)", k, at, ok)
	}
	off := edit.Event{Kind: edit.PointerMove, Point: pt(301, -40), Off: true}
	send(t, e, off)
	if _, _, ok := e.Placing(); ok {
		t.Error("outlined off the drawing")
	}
	send(t, e, edit.Event{Kind: edit.PointerUp, Point: pt(301, -40), Off: true})
	if d.LiveVertices() != 4 || d.CanUndo() || e.State() != edit.Idle {
		t.Errorf("a release off the drawing: %d vertices, state %v", d.LiveVertices(), e.State())
	}
	if _, _, ok := e.Placing(); ok {
		t.Error("an outline after the release")
	}

	send(t, e, palette, move(301, 153), up(301, 153))
	v := gw.VertexIndex(d.VertexSlots() - 1) //nolint:gosec // the vertex just added, within the capacity
	if d.LiveVertices() != 5 || d.Vertex(v).Pos() != at {
		t.Errorf("a release over the drawing: %d vertices, at %v, want %v", d.LiveVertices(), d.Vertex(v).Pos(), at)
	}
	if _, _, ok := e.Placing(); ok {
		t.Error("an outline after the drop")
	}

	// Control: with no Off, a press and a release add the vertex.
	send(t, e, palette, up(900, -40))
	if d.LiveVertices() != 6 {
		t.Errorf("a release with no Off added nothing: %d vertices", d.LiveVertices())
	}

	if n := testing.AllocsPerRun(100, func() {
		_, _, _ = e.Placing()
	}); n != 0 {
		t.Errorf("Placing allocates %v", n)
	}
}
