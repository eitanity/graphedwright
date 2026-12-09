package layout_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/layout"
)

// placedFair is a drawing with every vertex placed where a layout put
// it, as a host that keeps its users' places has it: a threat, the loss
// and the outcome it may be resisted as, a split of the loss, and its
// two outcomes, with labelled edges, two of which span layers. The
// vertex sizes and places are those of a FAIR example's first graph,
// across the flow given.
func placedFair(t *testing.T, f gw.Flow) *gw.Document {
	t.Helper()
	sizes := []gw.Size{{W: 36, H: 36}, {W: 44, H: 44}, {W: 191, H: 88}, {W: 170, H: 44}, {W: 44, H: 44}, {W: 254, H: 88}, {W: 170, H: 44}}
	at := []gw.Point{{X: 0, Y: 128}, {X: 360, Y: 128}, {X: 720, Y: 80}, {X: 720, Y: 168}, {X: 880, Y: 80}, {X: 1352, Y: 32}, {X: 1352, Y: 128}}
	if f == gw.TopToBottom {
		for i := range at {
			at[i] = gw.Point{X: at[i].Y, Y: at[i].X}
			sizes[i] = gw.Size{W: sizes[i].H, H: sizes[i].W}
		}
	}
	s := gw.Schema{EdgeKinds: []gw.EdgeKind{{Name: "to", Arrow: true}}}
	for i, z := range sizes {
		s.VertexKinds = append(s.VertexKinds, gw.VertexKind{Name: "k" + string(rune('a'+i)), Size: z})
	}
	d, err := makeDoc(s, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	d.SetFlow(f)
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

// along is a point's and a size's part along the flow.
func along(f gw.Flow, p gw.Point, s gw.Size) (at, w float64) {
	if f == gw.TopToBottom {
		return p.Y, s.H
	}
	return p.X, s.W
}

// routedBetween checks that every edge of d is routed between its ends:
// each bend past the source's box along the flow, short of the target's,
// and on from the one before it. It returns how many edges span layers,
// with more than a pair of bends.
func routedBetween(t *testing.T, name string, d *gw.Document) int {
	t.Helper()
	long := 0
	for x := range d.EdgeSlots() {
		e := d.Edge(gw.EdgeIndex(x)) //nolint:gosec // bounded by the slots
		if !e.Live() {
			continue
		}
		f, to := d.Vertex(e.From()), d.Vertex(e.To())
		fa, fw := along(d.Flow(), f.Pos(), f.Size())
		ta, tw := along(d.Flow(), to.Pos(), to.Size())
		prev, end := fa+float64(fw/2), ta-float64(tw/2)
		if e.Bends().Len() > 2 {
			long++
		}
		for k := range e.Bends().Len() {
			b, _ := along(d.Flow(), e.Bends().At(k), gw.Size{})
			if b < prev || b > end {
				t.Errorf("%s: edge %d: bend %d at %v along the flow, not between %v and %v (all %v)", name, x, k, b, prev, end, bends(e))
				break
			}
			prev = b
		}
	}
	return long
}

// TestAllPlacedRoutes: with every vertex placed, a run keeps them where
// they are and routes every edge between its ends, in either flow.
func TestAllPlacedRoutes(t *testing.T) {
	for _, f := range []gw.Flow{gw.LeftToRight, gw.TopToBottom} {
		d := placedFair(t, f)
		want := make([]gw.Point, d.VertexSlots())
		for v := range want {
			want[v] = d.Vertex(gw.VertexIndex(v)).Pos() //nolint:gosec // bounded by the slots
		}
		if _, err := layout.New(d.Caps()).Run(d, layout.Options{}); err != nil {
			t.Fatal(err)
		}
		for v, p := range want {
			if got := d.Vertex(gw.VertexIndex(v)).Pos(); got != p { //nolint:gosec // bounded by the slots
				t.Errorf("flow %d: vertex %d moved from %v to %v", f, v, p, got)
			}
		}
		if routedBetween(t, "all placed", d) == 0 {
			t.Errorf("flow %d: no edge spans layers, so the test proves nothing", f)
		}
	}
}

// TestSomePlacedRoutes: with one outcome of the split let go, the run
// lays it out between the split and the placed outcome beside it, and
// routes every edge between its ends, the one to the placed outcome
// included, in either flow.
func TestSomePlacedRoutes(t *testing.T) {
	for _, f := range []gw.Flow{gw.LeftToRight, gw.TopToBottom} {
		d := placedFair(t, f)
		d.Place(6, d.Vertex(6).Pos(), false)
		if _, err := layout.New(d.Caps()).Run(d, layout.Options{}); err != nil {
			t.Fatal(err)
		}
		split, _ := along(f, d.Vertex(4).Pos(), gw.Size{})
		placed, _ := along(f, d.Vertex(5).Pos(), gw.Size{})
		if free, _ := along(f, d.Vertex(6).Pos(), gw.Size{}); free <= split || free >= placed {
			t.Errorf("flow %d: the outcome let go is at %v along the flow, not between the split at %v and the placed one at %v", f, free, split, placed)
		}
		if routedBetween(t, "some placed", d) == 0 {
			t.Errorf("flow %d: no edge spans layers, so the test proves nothing", f)
		}
	}
}

func bends(e gw.EdgeView) []gw.Point {
	out := make([]gw.Point, 0, e.Bends().Len())
	for k := range e.Bends().Len() {
		out = append(out, e.Bends().At(k))
	}
	return out
}
