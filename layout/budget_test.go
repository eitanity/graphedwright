package layout_test

import (
	"runtime"
	"strconv"
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/layout"
)

// TestBudgetOption: a layouter made with a budget of dummy vertices lays
// out a document whose long edge fits it, and refuses one that needs
// more, naming the budget; a budget out of range takes the default.
func TestBudgetOption(t *testing.T) {
	d, err := makeDoc(schema(true), gw.Caps{Vertices: 16, Edges: 1})
	if err != nil {
		t.Fatal(err)
	}
	var last gw.VertexIndex = gw.None
	// bound: twelve vertices
	for i := range 12 {
		c, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: kNode, ID: gw.ID("n" + strconv.Itoa(i))})
		if err != nil {
			t.Fatal(err)
		}
		last = c.Vertices[0]
		if _, err := d.Apply(gw.Command{Op: gw.Move, Vertex: last, Pos: gw.Point{X: float64(i) * 160}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Apply(gw.Command{Op: gw.AddEdge, Kind: 0, From: 0, To: last, FromPort: gw.None, ToPort: gw.None}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		perEdge int
		want    string
	}{
		{16, ""},
		{layout.MaxDummiesPerEdge, ""},
		{4, "over the budget of 4"},
		{0, "over the budget of 8"},
		{layout.MaxDummiesPerEdge + 1, "over the budget of 8"},
	} {
		_, err := layout.NewBudget(d.Caps(), c.perEdge).Run(d, layout.Options{})
		switch {
		case c.want == "" && err != nil:
			t.Errorf("budget %d: %v", c.perEdge, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("budget %d: got %v, want %q", c.perEdge, err, c.want)
		}
	}
}

// made is what making a layouter allocates.
func made(caps gw.Caps, perEdge int) uint64 {
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	l := layout.NewBudget(caps, perEdge)
	runtime.ReadMemStats(&m1)
	runtime.KeepAlive(l)
	return m1.TotalAlloc - m0.TotalAlloc
}

// What a layouter at 128 vertices and 512 edges allocates at most with
// the default budget, and what each dummy vertex of budget per edge adds
// to it: a node's arrays, 100 bytes, and a segment's, 20, per edge.
const (
	layouterBytes = 1_460_000
	perDummy      = 120
	footEdges     = 512
)

// TestLayouterFootprint: at 128 vertices and 512 edges, a layouter is
// within its stated size, and lowering the budget of dummy vertices
// lowers it in proportion, give or take the allocator's size classes.
func TestLayouterFootprint(t *testing.T) {
	caps := gw.Caps{Vertices: 128, Edges: footEdges}
	if b := made(caps, layout.DummiesPerEdge); b > layouterBytes {
		t.Errorf("a layouter allocates %d bytes, over %d", b, layouterBytes)
	}
	low, high := made(caps, 1), made(caps, 16)
	unit := (high - low) / 15
	want := uint64(perDummy * footEdges)
	if unit < want || unit > want*5/4 {
		t.Errorf("each dummy per edge adds %d bytes (%d at 1, %d at 16), want %d to %d", unit, low, high, want, want*5/4)
	}
}
