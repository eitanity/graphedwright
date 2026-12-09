package graphedwright_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
)

const full = "the document's 8 attributes are all in use"

// poolDoc is a document whose 8 attributes are all in use: three nodes,
// each with its two defaults, and two more on the first.
func poolDoc(t *testing.T) (*gw.Document, [3]gw.VertexIndex) {
	t.Helper()
	d := newDoc(t, gw.Caps{Vertices: 8, Edges: 4, AttrsPerElement: 6, Attrs: 8})
	var n [3]gw.VertexIndex
	for i := range n {
		n[i] = addVertex(t, d, kNode, "n"+string(rune('0'+i)))
	}
	apply(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[0], Key: "note", Value: "x"})
	apply(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[0], Key: "a", Value: "y"})
	return d, n
}

// TestAttrPoolShared: the attributes come from one pool for the whole
// document. An element carries more than the pool's share of it, an
// attribute or a vertex with defaults the full pool has no room for is
// refused with the document unchanged, a vertex without defaults is
// not, and an attribute removed frees its slot for another element.
func TestAttrPoolShared(t *testing.T) {
	d, n := poolDoc(t)
	if got := d.Vertex(n[0]).Attrs().Len(); got != 4 {
		t.Fatalf("n0 carries %d attributes, want 4", got)
	}
	refuse(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[1], Key: "b", Value: "z"}, full+`; none is left for vertex "n1"`)
	refuse(t, d, gw.Command{Op: gw.AddVertex, Kind: kNode, ID: "n3"}, full+`; none is left for a vertex of kind "node"`)
	addVertex(t, d, kLeaf, "l0")
	apply(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[0], Key: "a", Value: ""})
	apply(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[1], Key: "b", Value: "z"})
	if v := d.Vertex(n[1]).Attrs(); v.Len() != 3 || v.Value("b") != "z" || v.At(2) != (gw.Attr{Key: "b", Value: "z"}) {
		t.Fatalf("n1's attributes: %d, b %q", v.Len(), v.Value("b"))
	}
	refuse(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[2], Key: "c", Value: "w"}, full)
}

// TestAttrPoolUndo: undone in order, the commands after an attribute's
// removal give back what they took, so the attribute goes back in its
// place though the pool was full in between; redone, the document is as
// it was. An undone vertex gives back its defaults, and takes them again
// when redone.
func TestAttrPoolUndo(t *testing.T) {
	d, n := poolDoc(t)
	before := snapshot(d)
	apply(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[0], Key: "note", Value: ""})
	apply(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[0], Key: "a", Value: ""})
	addVertex(t, d, kNode, "n3")
	refuse(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[1], Key: "b", Value: "z"}, full)
	after := snapshot(d)
	for range 3 {
		d.Undo()
	}
	if got := snapshot(d); got != before {
		t.Fatalf("undone:\n%s\nwant\n%s", got, before)
	}
	for range 3 {
		d.Redo()
	}
	if got := snapshot(d); got != after {
		t.Fatalf("redone:\n%s\nwant\n%s", got, after)
	}
	refuse(t, d, gw.Command{Op: gw.SetAttr, Vertex: n[1], Key: "b", Value: "z"}, full)
}

// TestAttrPoolCompact: a deleted vertex keeps its attributes, so that
// undo can bring it back, until Compact frees them.
func TestAttrPoolCompact(t *testing.T) {
	d, n := poolDoc(t)
	apply(t, d, gw.Command{Op: gw.DeleteVertex, Vertex: n[2]})
	refuse(t, d, gw.Command{Op: gw.AddVertex, Kind: kNode, ID: "n3"}, full)
	d.Compact()
	addVertex(t, d, kNode, "n3")
	if v := d.Vertex(d.VertexByID("n0")).Attrs(); v.Len() != 4 || v.Value("a") != "y" {
		t.Fatalf("n0 after compacting: %d attributes, a %q", v.Len(), v.Value("a"))
	}
}

// TestAttrPoolDefault: with no pool given, a document holds four
// attributes per vertex and edge capacity, or what one element can carry
// when that is more, and fewer per element when an element carries fewer.
func TestAttrPoolDefault(t *testing.T) {
	for _, c := range []struct {
		caps gw.Caps
		want int
	}{
		{gw.Caps{}, 4 * (4096 + 16384)},
		{gw.Caps{Vertices: 128, Edges: 512}, 4 * 640},
		{gw.Caps{Vertices: 2, Edges: 1}, 16},
		{gw.Caps{Vertices: 10, Edges: 10, AttrsPerElement: 3}, 60},
		{gw.Caps{Vertices: 10, Edges: 10, Attrs: 7, AttrsPerElement: 3}, 7},
	} {
		d := newDoc(t, c.caps)
		if got := d.Caps().Attrs; got != c.want {
			t.Errorf("%+v: %d attributes, want %d", c.caps, got, c.want)
		}
	}
	if got := newDoc(t, gw.DefaultCaps()).Caps().Attrs; got != 4*(4096+16384) {
		t.Errorf("default capacities: %d attributes", got)
	}
	if _, err := makeDoc(testSchema(), gw.Caps{Attrs: 1}); err == nil {
		t.Error("a pool too small for a kind's defaults was taken")
	}
}
