package layout_test

import (
	"fmt"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/layout"
)

// placedFair is a drawing with every vertex placed where a layout put
// it, as a host that keeps its users' places has it: a threat, the loss
// and the outcome it may be resisted as, a split of the loss, and its
// two outcomes, with labelled edges, two of which span layers. The
// vertex sizes and places are those of a FAIR example's first graph.
func placedFair(t *testing.T) *gw.Document {
	t.Helper()
	sizes := []gw.Size{{W: 36, H: 36}, {W: 44, H: 44}, {W: 191, H: 88}, {W: 170, H: 44}, {W: 44, H: 44}, {W: 254, H: 88}, {W: 170, H: 44}}
	at := []gw.Point{{X: 0, Y: 128}, {X: 360, Y: 128}, {X: 720, Y: 80}, {X: 720, Y: 168}, {X: 880, Y: 80}, {X: 1352, Y: 32}, {X: 1352, Y: 128}}
	s := gw.Schema{EdgeKinds: []gw.EdgeKind{{Name: "to", Arrow: true}}}
	for i, z := range sizes {
		s.VertexKinds = append(s.VertexKinds, gw.VertexKind{Name: "k" + string(rune('a'+i)), Size: z})
	}
	d, err := makeDoc(s, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range at {
		if _, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: gw.KindIndex(i), Pos: p}); err != nil { //nolint:gosec // seven
			t.Fatal(err)
		}
		d.Place(gw.VertexIndex(i), p, true) //nolint:gosec // seven
	}
	for _, e := range [][2]gw.VertexIndex{{0, 1}, {1, 2}, {1, 3}, {2, 4}, {4, 5}, {4, 6}} {
		if _, err := d.Apply(gw.Command{Op: gw.AddEdge, Kind: 0, From: e[0], To: e[1], FromPort: gw.None, ToPort: gw.None, Text: "a frequency of 0.35 a year"}); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

// TestAllPlacedRoutes: with every vertex placed, a run keeps them where
// they are and routes every edge between its ends: each bend past the
// source's box, short of the target's, and on from the one before it.
func TestAllPlacedRoutes(t *testing.T) {
	d := placedFair(t)
	want := make([]gw.Point, d.VertexSlots())
	for v := range want {
		want[v] = d.Vertex(gw.VertexIndex(v)).Pos() //nolint:gosec // bounded by the slots
	}
	if _, err := layout.New(d.Caps()).Run(d, layout.Options{}); err != nil {
		t.Fatal(err)
	}
	for v, p := range want {
		if got := d.Vertex(gw.VertexIndex(v)).Pos(); got != p { //nolint:gosec // bounded by the slots
			t.Errorf("vertex %d moved from %v to %v", v, p, got)
		}
	}
	long := 0
	for x := range d.EdgeSlots() {
		e := d.Edge(gw.EdgeIndex(x)) //nolint:gosec // bounded by the slots
		if !e.Live() {
			continue
		}
		f, to := d.Vertex(e.From()), d.Vertex(e.To())
		prev, end := f.Pos().X+float64(f.Size().W/2), to.Pos().X-float64(to.Size().W/2)
		if e.Bends().Len() > 2 {
			long++
		}
		for k := range e.Bends().Len() {
			b := e.Bends().At(k)
			if b.X < prev || b.X > end {
				t.Errorf("edge %d: bend %d at x %v, not between %v and %v (all %v)", x, k, b.X, prev, end, bends(e))
				break
			}
			prev = b.X
		}
	}
	if long == 0 {
		t.Error("no edge spans layers, so the test proves nothing")
	}
}

// TestSomePlacedUnchanged: a document with an unplaced vertex is laid
// out as it was, its layers spaced for its nodes and labels: here the
// same drawing with its last vertex let go, compared with the layout
// recorded before every-placed levels were laid out where they lie.
func TestSomePlacedUnchanged(t *testing.T) {
	d := placedFair(t)
	d.Place(6, d.Vertex(6).Pos(), false)
	if _, err := layout.New(d.Caps()).Run(d, layout.Options{}); err != nil {
		t.Fatal(err)
	}
	if got := routes(d); got != somePlacedRoutes {
		t.Errorf("routes changed:\n%s\nwant\n%s", got, somePlacedRoutes)
	}
}

func bends(e gw.EdgeView) []gw.Point {
	out := make([]gw.Point, 0, e.Bends().Len())
	for k := range e.Bends().Len() {
		out = append(out, e.Bends().At(k))
	}
	return out
}

func routes(d *gw.Document) string {
	s := positions(d)
	for x := range d.EdgeSlots() {
		if e := d.Edge(gw.EdgeIndex(x)); e.Live() { //nolint:gosec // bounded by the slots
			s += fmt.Sprintln(x, bends(e))
		}
	}
	return s
}

const somePlacedRoutes = `v1@0,128 v2@360,128 v3@720,80 v4@720,168 v5@880,80 v6@1352,32 v7@1816,80 0 [{56 128} {264 128}]
1 [{392 80} {600 80} {632 80} {840 80}]
2 [{392 168} {600 168} {632 168} {840 168}]
3 []
4 [{1712 128} {1920 128}]
5 []
`
