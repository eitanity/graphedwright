package graphedwright

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// shown is everything a host reads of the document's text, in order.
func shown(d *Document) string {
	var b strings.Builder
	for i := range d.vertices {
		v := d.Vertex(VertexIndex(i)) //nolint:gosec // bounded by the capacity
		if !v.Live() {
			continue
		}
		b.WriteString("v " + string(v.ID()) + " " + strconv.Quote(v.Label()))
		for k := range v.Ports().Len() {
			b.WriteString(" port " + v.Ports().At(k).Name)
		}
		for k := range v.Attrs().Len() {
			b.WriteString(" " + v.Attrs().At(k).Key + "=" + v.Attrs().At(k).Value)
		}
		b.WriteByte('\n')
	}
	for i := range d.edges {
		if e := d.Edge(EdgeIndex(i)); e.Live() { //nolint:gosec // bounded by the capacity
			b.WriteString("e " + string(e.ID()) + " " + strconv.Quote(e.Label()) + "\n")
		}
	}
	return b.String()
}

// TestTextPoolRandom: under random labels, attributes, ports, IDs,
// undo and redo on a text pool too small to hold what a run writes, the
// pool is compacted again and again; every text the document names
// reads as it was written, every undo brings back the text it took
// away, and a refusal changes nothing.
func TestTextPoolRandom(t *testing.T) {
	s := Schema{
		VertexKinds: []VertexKind{{Name: "node", Shape: RoundRect, Size: Size{W: 120, H: 36},
			Attrs: []AttrSpec{{Key: "p", Kind: Number, Default: "0.5"}}}},
		EdgeKinds: []EdgeKind{{Name: "link"}},
	}
	k, err := Compile(s)
	if err != nil {
		t.Fatal(err)
	}
	compactions, full, undone := 0, 0, 0
	for seed := range uint64(20) {
		d, err := New(k, Caps{Vertices: 16, Edges: 16, PortsPerVertex: 4, AttrsPerElement: 4, Attrs: 64, LabelBytes: 64, TextBytes: 600, UndoDepth: 48})
		if err != nil {
			t.Fatal(err)
		}
		r := rand.New(rand.NewPCG(seed, 2)) //nolint:gosec // a test's sequence
		var states []string
		word := func(n int) string {
			b := make([]byte, 1+r.IntN(n))
			for i := range b {
				b[i] = "abcdefghijklmnopqrstuvwxyz"[r.IntN(26)]
			}
			return string(b)
		}
		pick := func() VertexIndex { return VertexIndex(r.IntN(max(len(d.vertices), 1))) } //nolint:gosec // within the capacity
		for step := range 800 {
			before, pool := shown(d), &d.textPool[0]
			var c Command
			switch op := r.IntN(12); {
			case op < 3 && len(d.vertices) > 0:
				c = Command{Op: Relabel, Vertex: pick(), Edge: None, Text: word(40)}
			case op < 5 && len(d.vertices) > 0:
				c = Command{Op: SetAttr, Vertex: pick(), Key: word(3), Value: word(30)}
				if r.IntN(4) == 0 {
					c.Value = ""
				}
			case op < 6:
				c = Command{Op: AddVertex, Text: word(20)}
				if r.IntN(2) == 0 {
					c.ID = ID(word(8))
				}
			case op < 7 && len(d.vertices) > 1:
				c = Command{Op: AddEdge, From: pick(), To: pick(), FromPort: None, ToPort: None, Text: word(10)}
			case op < 8 && len(d.vertices) > 0:
				c = Command{Op: AddPort, Vertex: pick(), Port: Port{Name: word(6), Side: Side(r.IntN(4))}} //nolint:gosec // one of four sides
			case op < 9 && len(d.vertices) > 0:
				v := pick()
				c = Command{Op: DeletePort, Vertex: v}
				if n := d.Vertex(v).Ports().Len(); n > 0 {
					c.Text = d.Vertex(v).Ports().At(r.IntN(n)).Name
				}
			case op < 10 && len(states) > 0:
				if _, ok := d.Undo(); ok {
					want := states[len(states)-1]
					states = states[:len(states)-1]
					undone++
					if got := shown(d); got != want {
						t.Fatalf("seed %d step %d: undone to\n%s\nwant\n%s", seed, step, got, want)
					}
				}
				continue
			default:
				if _, ok := d.Redo(); ok {
					states = append(states, before)
				}
				continue
			}
			if _, err := d.Apply(c); err == nil {
				states = append(states, before)
				if len(states) > 48 {
					states = states[1:]
				}
			} else {
				if got := shown(d); got != before {
					t.Fatalf("seed %d step %d: refused %v changed the text", seed, step, err)
				}
				if strings.Contains(err.Error(), "bytes of text") {
					full++
				}
			}
			if &d.textPool[0] != pool {
				compactions++
			}
		}
	}
	if compactions == 0 || full == 0 || undone == 0 {
		t.Fatalf("%d compactions, %d refusals for room, %d undone: the sequence tests nothing", compactions, full, undone)
	}
	t.Logf("%d compactions, %d refusals for room, %d commands undone", compactions, full, undone)
}

// TestTextTooLong: a command whose text does not fit the pool, even
// compacted, is refused naming the pool, and the document is unchanged.
func TestTextTooLong(t *testing.T) {
	s := Schema{VertexKinds: []VertexKind{{Name: "node", Shape: RoundRect, Size: Size{W: 120, H: 36}}}}
	k, err := Compile(s)
	if err != nil {
		t.Fatal(err)
	}
	d, err := New(k, Caps{Vertices: 4, Edges: 4, LabelBytes: 64, TextBytes: 80})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Apply(Command{Op: AddVertex, ID: "a", Text: strings.Repeat("x", 60)}); err != nil {
		t.Fatal(err)
	}
	before := shown(d)
	_, err = d.Apply(Command{Op: Relabel, Vertex: 0, Edge: None, Text: strings.Repeat("y", 30)})
	if err == nil || !strings.Contains(err.Error(), `label of vertex "a" does not fit the document's 80 bytes of text`) {
		t.Fatalf("got %v", err)
	}
	if shown(d) != before {
		t.Fatal("the refusal changed the document")
	}
	// Room freed by a relabel the log no longer holds is reused.
	d.ClearUndo()
	if _, err := d.Apply(Command{Op: Relabel, Vertex: 0, Edge: None, Text: "short"}); err != nil {
		t.Fatal(err)
	}
	d.ClearUndo()
	if _, err := d.Apply(Command{Op: Relabel, Vertex: 0, Edge: None, Text: strings.Repeat("z", 60)}); err != nil {
		t.Fatalf("a label that fits once the pool is compacted: %v", err)
	}
	if got := d.Vertex(0).Label(); got != strings.Repeat("z", 60) {
		t.Fatalf("label %q", got)
	}
}
