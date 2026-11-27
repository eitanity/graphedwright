package graphedwright

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// poolHolds checks the pool's accounting: every slot handed out is in
// exactly one chain or on the free list, each chain's length and last
// slot are as it says, and the count in use is the chains' total.
func poolHolds(t *testing.T, d *Document, step int) {
	t.Helper()
	seen := make([]bool, d.attrTop)
	used := 0
	walk := func(ch attrChain, what string) {
		i, last := ch.head, int32(noSlot)
		for range int(ch.n) {
			if i < 0 || i >= d.attrTop || seen[i] {
				t.Fatalf("step %d: %s reaches slot %d again or out of range", step, what, i)
			}
			seen[i], last = true, i
			i = d.attrPool[i].next
		}
		if ch.n > 0 && last != ch.tail {
			t.Fatalf("step %d: %s ends at %d, says %d", step, what, last, ch.tail)
		}
		used += int(ch.n)
	}
	for i := range d.vertices {
		walk(d.vertices[i].attrs, "vertex "+strconv.Itoa(i))
	}
	for i := range d.edges {
		walk(d.edges[i].attrs, "edge "+strconv.Itoa(i))
	}
	for i := d.attrFree; i != noSlot; i = d.attrPool[i].next {
		if seen[i] {
			t.Fatalf("step %d: free slot %d is in a chain or freed twice", step, i)
		}
		seen[i] = true
	}
	for i, s := range seen {
		if !s {
			t.Fatalf("step %d: slot %d is in no chain and not free", step, i)
		}
	}
	if used != d.attrUsed {
		t.Fatalf("step %d: %d in chains, %d counted", step, used, d.attrUsed)
	}
}

// attrsShown is every live element's attributes, in order.
func attrsShown(d *Document) string {
	var b strings.Builder
	for i := range d.vertices {
		if v := d.Vertex(VertexIndex(i)); v.Live() { //nolint:gosec // bounded by the capacity
			b.WriteString("v" + string(v.ID()))
			for k := range v.Attrs().Len() {
				b.WriteString(" " + v.Attrs().At(k).Key + "=" + v.Attrs().At(k).Value)
			}
			b.WriteByte('\n')
		}
	}
	for i := range d.edges {
		if e := d.Edge(EdgeIndex(i)); e.Live() { //nolint:gosec // bounded by the capacity
			b.WriteString("e" + string(e.ID()))
			for k := range e.Attrs().Len() {
				b.WriteString(" " + e.Attrs().At(k).Key + "=" + e.Attrs().At(k).Value)
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// TestAttrPoolRandom: under random attributes set and removed, vertices
// and edges added and deleted, undo, redo and Compact, on a pool too
// small for every element's share, the pool's accounting holds after
// every step, and undo brings back each state the document was in.
func TestAttrPoolRandom(t *testing.T) {
	s := Schema{
		VertexKinds: []VertexKind{
			{Name: "node", Shape: RoundRect, Size: Size{W: 120, H: 36},
				Attrs: []AttrSpec{{Key: "p", Kind: Number, Default: "0.5"}, {Key: "mode", Default: "a"}}},
			{Name: "leaf", Shape: Rect, Size: Size{W: 120, H: 36}},
		},
		EdgeKinds: []EdgeKind{{Name: "link", Attrs: []AttrSpec{{Key: "w", Default: "1"}}}},
	}
	k, err := Compile(s)
	if err != nil {
		t.Fatal(err)
	}
	keys := [...]string{"p", "mode", "a", "b", "c", "d"}
	full, undone := 0, 0
	for seed := range uint64(20) {
		d, err := New(k, Caps{Vertices: 24, Edges: 24, AttrsPerElement: 6, Attrs: 30, UndoDepth: 64})
		if err != nil {
			t.Fatal(err)
		}
		r := rand.New(rand.NewPCG(seed, 1))                                                //nolint:gosec // a test's sequence
		var states []string                                                                // the state before each command the log holds
		pick := func() VertexIndex { return VertexIndex(r.IntN(max(len(d.vertices), 1))) } //nolint:gosec // within the capacity
		for step := range 600 {
			before := attrsShown(d)
			var c Command
			switch op := r.IntN(10); {
			case op < 4 && len(d.vertices) > 0:
				v := Command{Op: SetAttr, Vertex: pick(), Key: keys[r.IntN(len(keys))]}
				if r.IntN(3) > 0 {
					v.Value = "x" + strconv.Itoa(step)
				}
				c = v
			case op < 5 && len(d.edges) > 0:
				c = Command{Op: SetAttr, Vertex: None, Edge: EdgeIndex(r.IntN(len(d.edges))), Key: keys[r.IntN(len(keys))], Value: "y"} //nolint:gosec // within the capacity
			case op < 6:
				c = Command{Op: AddVertex, Kind: KindIndex(r.IntN(2))} //nolint:gosec // one of two kinds
			case op < 7 && len(d.vertices) > 1:
				c = Command{Op: AddEdge, From: pick(), To: pick(), FromPort: None, ToPort: None}
			case op < 8 && len(d.vertices) > 0:
				c = Command{Op: DeleteVertex, Vertex: pick()}
			case op < 9 && len(states) > 0:
				if _, ok := d.Undo(); ok {
					want := states[len(states)-1]
					states = states[:len(states)-1]
					undone++
					if got := attrsShown(d); got != want {
						t.Fatalf("seed %d step %d: undone to\n%s\nwant\n%s", seed, step, got, want)
					}
				}
				poolHolds(t, d, step)
				continue
			default:
				if r.IntN(8) == 0 {
					d.Compact()
					states = states[:0]
				} else if _, ok := d.Redo(); ok {
					states = append(states, before)
				}
				poolHolds(t, d, step)
				continue
			}
			if _, err := d.Apply(c); err == nil {
				states = append(states, before)
				if len(states) > 64 {
					states = states[1:]
				}
			} else if got := attrsShown(d); got != before {
				t.Fatalf("seed %d step %d: refused %v changed the attributes", seed, step, err)
			} else if strings.Contains(err.Error(), "are all in use") {
				full++
			}
			poolHolds(t, d, step)
		}
	}
	if full == 0 || undone == 0 {
		t.Fatalf("the pool was full %d times and %d commands undone: the sequence tests nothing", full, undone)
	}
	t.Logf("the pool was full %d times; %d commands undone", full, undone)
}
