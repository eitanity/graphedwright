package layout_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/layout"
)

// flankFan lays out a box with a straight line to each of n boxes in
// the next layer, each labelled text, in the flow; with the first of
// the n placed where it falls, and the rest laid out again around it,
// when placed.
func flankFan(t *testing.T, f gw.Flow, n int, text string, placed bool) *gw.Document {
	t.Helper()
	d, err := makeDoc(gw.Schema{
		Shapes: []gw.ShapeDef{{Name: "disc", Box: gw.Size{W: 36, H: 36}, Outline: gw.OutlineEllipse, Label: gw.LabelBelow,
			Paths: []gw.ShapePath{{D: "M 0 18 A 18 18 0 0 1 36 18 A 18 18 0 0 1 0 18 Z"}}}},
		VertexKinds: []gw.VertexKind{{Name: "box", Shape: gw.Rect, Size: gw.Size{W: 120, H: 40}}, {Name: "event", Shape: gw.Provided, Size: gw.Size{W: 36, H: 36}}},
		EdgeKinds:   []gw.EdgeKind{{Name: "line", Route: gw.Straight}},
	}, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for k := 0; k <= n; k++ {
		if _, err := d.Apply(gw.Command{Op: gw.AddVertex}); err != nil {
			t.Fatal(err)
		}
		if k > 0 {
			if _, err := d.Apply(gw.Command{Op: gw.AddEdge, From: 0, To: gw.VertexIndex(k), FromPort: gw.None, ToPort: gw.None, Text: text}); err != nil { //nolint:gosec // a few
				t.Fatal(err)
			}
		}
	}
	d.SetFlow(f)
	l := layout.New(d.Caps())
	if _, err := l.Run(d, layout.Options{All: true}); err != nil {
		t.Fatal(err)
	}
	if placed {
		if _, err := d.Apply(gw.Command{Op: gw.Move, Vertex: 1, Pos: d.Vertex(1).Pos()}); err != nil {
			t.Fatal(err)
		}
		if _, err := l.Run(d, layout.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

// bent is how many of a document's edges have bends.
func bent(d *gw.Document) int {
	n := 0
	for i := range d.EdgeSlots() {
		if d.Edge(gw.EdgeIndex(i)).Bends().Len() > 0 { //nolint:gosec // bounded by the capacity
			n++
		}
	}
	return n
}

// TestFlankRuns: top to bottom, a fan of straight lines whose labels
// are wider than the boxes they run to has a run into each box but the
// one straight down, and the gap is longer by the runs; left to right,
// where a label is over its line in the gap's own room, no line has
// one; nor, in a level with a placed vertex, has any that it has not
// without labels.
func TestFlankRuns(t *testing.T) {
	const text = "a label wider than the box it runs to"
	d := flankFan(t, gw.TopToBottom, 3, text, false)
	plain := flankFan(t, gw.TopToBottom, 3, "", false)
	if n := bent(d); n != 2 {
		t.Errorf("top to bottom: %d lines have bends, want 2", n)
	}
	if got, was := d.Vertex(1).Pos().Y-d.Vertex(0).Pos().Y, plain.Vertex(1).Pos().Y-plain.Vertex(0).Pos().Y; got <= was || got > was+48 {
		t.Errorf("top to bottom: the layers are %v apart, without labels %v", got, was)
	}
	if n := bent(flankFan(t, gw.LeftToRight, 3, text, false)); n != 0 {
		t.Errorf("left to right: %d lines have bends", n)
	}
	if n, was := bent(flankFan(t, gw.TopToBottom, 3, text, true)), bent(flankFan(t, gw.TopToBottom, 3, "", true)); n != was {
		t.Errorf("with a placed vertex: %d lines have bends, without labels %d", n, was)
	}
}

// TestFlankNameRoom: top to bottom, vertices side by side whose names
// are drawn beside them stand as far apart as a name and the gap, and
// are as high in the layout as their own boxes; left to right they
// stand a gap apart down the layer, a line above and below each for its
// keyword and its name.
func TestFlankNameRoom(t *testing.T) {
	const name = "an event's long name"
	for _, f := range []gw.Flow{gw.TopToBottom, gw.LeftToRight} {
		d := eventPair(t, f, name)
		a, b := d.Vertex(1).Pos(), d.Vertex(2).Pos()
		wide := float64(len(name)) * 7
		if f == gw.LeftToRight {
			if got := b.Y - a.Y; got < 36+2*16+24 || a.X != b.X {
				t.Errorf("left to right: the events are at %v and %v, want a name's line and the gap apart", a, b)
			}
			continue
		}
		if got := b.X - a.X; got < 36+6+wide+24-8 || got > 36+6+wide+24+8 || a.Y != b.Y {
			t.Errorf("top to bottom: the events are at %v and %v, want a name %v and the gap apart", a, b, wide)
		}
		if got := a.Y - d.Vertex(0).Pos().Y; got != 96 {
			t.Errorf("top to bottom: the layers are %v apart, want the pitch", got)
		}
	}
}

// eventPair lays out, in the flow, an event with a line to each of two
// events named name.
func eventPair(t *testing.T, f gw.Flow, name string) *gw.Document {
	t.Helper()
	d, err := makeDoc(gw.Schema{
		Shapes: []gw.ShapeDef{{Name: "disc", Box: gw.Size{W: 36, H: 36}, Outline: gw.OutlineEllipse, Label: gw.LabelBelow,
			Paths: []gw.ShapePath{{D: "M 0 18 A 18 18 0 0 1 36 18 A 18 18 0 0 1 0 18 Z"}}}},
		VertexKinds: []gw.VertexKind{{Name: "event", Shape: gw.Provided, Size: gw.Size{W: 36, H: 36}}},
		EdgeKinds:   []gw.EdgeKind{{Name: "line", Route: gw.Straight}},
	}, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for k := range 3 {
		if _, err := d.Apply(gw.Command{Op: gw.AddVertex, Text: name}); err != nil {
			t.Fatal(err)
		}
		if k > 0 {
			if _, err := d.Apply(gw.Command{Op: gw.AddEdge, From: 0, To: gw.VertexIndex(k), FromPort: gw.None, ToPort: gw.None}); err != nil { //nolint:gosec // a few
				t.Fatal(err)
			}
		}
	}
	d.SetFlow(f)
	if _, err := layout.New(d.Caps()).Run(d, layout.Options{All: true}); err != nil {
		t.Fatal(err)
	}
	return d
}
