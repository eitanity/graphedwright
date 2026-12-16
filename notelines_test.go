package graphedwright_test

import (
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
)

// TestNoteLines: a kind without compartments is taller than its size
// by the lines it keeps for its annotation, and so are its new
// vertices; one with compartments keeps them under its label in place
// of Annotated's one, and a kind that keeps none is its size.
func TestNoteLines(t *testing.T) {
	part := gw.VertexKind{Name: "part", Shape: gw.Rect, Size: gw.Size{W: 120, H: 40}, Attrs: []gw.AttrSpec{{Key: "values"}}, Compartments: []string{"values"}}
	box := gw.VertexKind{Name: "box", Shape: gw.Rect, Size: gw.Size{W: 120, H: 40}, NoteLines: 3}
	plain := box
	plain.Name, plain.NoteLines, plain.Annotated = "plain", 0, true
	kept, annotated := part, part
	kept.Name, kept.NoteLines = "kept", 2
	annotated.Name, annotated.Annotated = "annotated", true
	k, err := gw.Compile(gw.Schema{VertexKinds: []gw.VertexKind{box, plain, kept, annotated, part}})
	if err != nil {
		t.Fatal(err)
	}
	if h := k.Vertex(0).Size().H; h != 40+3*gw.LabelLine || k.Vertex(0).NoteLines() != 3 {
		t.Errorf("box: %v high, %d lines", h, k.Vertex(0).NoteLines())
	}
	// An annotated box, and parts, which grow to their content.
	for i := gw.KindIndex(1); i < 5; i++ {
		if h := k.Vertex(i).Size().H; h != 40 {
			t.Errorf("kind %d: %v high", i, h)
		}
	}
	for i, want := range []float64{0, 0, 2 * gw.CompartmentLine, gw.CompartmentLine, 0} {
		if got := gw.NoteRoom(k.Vertex(gw.KindIndex(i))); got != want {
			t.Errorf("kind %d: note room %v, want %v", i, got, want)
		}
	}
	d, err := gw.New(k, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	if s := d.NewSize(0); s != (gw.Size{W: 120, H: 40 + 3*gw.LabelLine}) {
		t.Errorf("new box %v", s)
	}
}

// TestNoteLinesRefused: a kind keeps 0 to MaxNoteLines lines, and keeps
// any only with its label in a shape that stays level.
func TestNoteLinesRefused(t *testing.T) {
	below := gw.ShapeDef{Name: "below", Box: gw.Size{W: 10, H: 10}, Paths: []gw.ShapePath{{D: "M 0 0 H 10 V 10 Z"}}, Label: gw.LabelBelow}
	none, turns, inside := below, below, below
	none.Name, none.Label = "none", gw.LabelNone
	turns.Name, turns.Label, turns.Turns = "turns", gw.LabelInside, true
	inside.Name, inside.Label = "inside", gw.LabelInside
	shapes := []gw.ShapeDef{below, none, turns, inside}
	kind := func(change func(*gw.VertexKind)) gw.VertexKind {
		k := gw.VertexKind{Name: "k", Shape: gw.Rect, Size: gw.Size{W: 40, H: 40}, NoteLines: 2}
		change(&k)
		return k
	}
	for _, c := range []struct {
		name string
		kind gw.VertexKind
		want string
	}{
		{"negative", kind(func(k *gw.VertexKind) { k.NoteLines = -1 }), "note lines must be 0 to 4"},
		{"too many", kind(func(k *gw.VertexKind) { k.NoteLines = gw.MaxNoteLines + 1 }), "note lines must be 0 to 4"},
		{"container", kind(func(k *gw.VertexKind) { k.Container = true }), "its label is not in a shape that stays level"},
		{"actor", kind(func(k *gw.VertexKind) { k.Shape = gw.Actor }), "its label is not in"},
		{"below", kind(func(k *gw.VertexKind) { k.Shape = gw.Provided }), "its label is not in"},
		{"none", kind(func(k *gw.VertexKind) { k.Shape = gw.Provided + 1 }), "its label is not in"},
		{"turns", kind(func(k *gw.VertexKind) { k.Shape = gw.Provided + 2 }), "its label is not in"},
		{"inside", kind(func(k *gw.VertexKind) { k.Shape = gw.Provided + 3 }), ""},
		{"most", kind(func(k *gw.VertexKind) { k.NoteLines = gw.MaxNoteLines }), ""},
	} {
		_, err := gw.Compile(gw.Schema{VertexKinds: []gw.VertexKind{c.kind}, Shapes: shapes})
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), `vertex kind "k"`) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}
