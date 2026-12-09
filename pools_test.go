package graphedwright_test

import (
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
)

// filledDefaults are the capacities a document given none has: the
// defaults, with the pools the documented 4 attributes and 64 bytes of
// text per vertex and edge.
func filledDefaults() gw.Caps {
	c := gw.DefaultCaps()
	c.Attrs, c.TextBytes = 81920, 1310720
	return c
}

// TestDefaultPools: the default capacities leave the shared pools to the
// vertices and edges, so lowered they give pools in proportion; given
// none, a document has the documented pools; a pool set is kept.
func TestDefaultPools(t *testing.T) {
	c := gw.DefaultCaps()
	if c.Attrs != 0 || c.TextBytes != 0 {
		t.Errorf("default pools set: %d attributes, %d bytes", c.Attrs, c.TextBytes)
	}
	c.Vertices, c.Edges = 128, 256
	if got := newDoc(t, c).Caps(); got.Attrs != 4*384 || got.TextBytes != 64*384 {
		t.Errorf("128 vertices and 256 edges: %d attributes, %d bytes of text", got.Attrs, got.TextBytes)
	}
	c.Attrs, c.TextBytes = 3000, 50000
	if got := newDoc(t, c).Caps(); got.Attrs != 3000 || got.TextBytes != 50000 {
		t.Errorf("pools set: %d attributes, %d bytes of text", got.Attrs, got.TextBytes)
	}
	if got := newDoc(t, gw.Caps{}).Caps(); got != filledDefaults() {
		t.Errorf("no capacities: %+v", got)
	}
}

// TestPoolUse: the text pool's use grows by the text a command sets,
// each text at least 4 bytes, and the attribute pool's by the
// attributes it adds; when the text pool fills, it reclaims the text no
// longer named and its use falls to what is; reading either allocates
// nothing, and a grown document starts with the same use.
func TestPoolUse(t *testing.T) {
	d := newDoc(t, gw.Caps{Vertices: 8, Edges: 8, TextBytes: 400, UndoDepth: 1})
	v := addVertex(t, d, kNode, "a")
	text, attrs := d.TextUsed(), d.AttrsUsed()
	if attrs != 2 { // the node's two defaults, p and mode
		t.Errorf("a node: %d attributes", attrs)
	}
	apply(t, d, gw.Command{Op: gw.SetAttr, Vertex: v, Key: "note", Value: "xy"})
	if d.TextUsed() != text+4+4 || d.AttrsUsed() != attrs+1 {
		t.Errorf("a note of 2 bytes, its key 4: text %d → %d, attributes %d → %d", text, d.TextUsed(), attrs, d.AttrsUsed())
	}
	text = d.TextUsed()
	// Each label is 40 bytes; the undo log, one step deep, names the
	// label its command set, the vertex's own, and the one it replaced.
	// The pool fills and reclaims the labels neither names, the first,
	// "a", among them.
	label := func(i int) string { return strings.Repeat("abcdefghijkl"[i:i+1], 40) }
	fell := false
	for i := range 12 {
		before := d.TextUsed()
		apply(t, d, gw.Command{Op: gw.Relabel, Vertex: v, Text: label(i)})
		switch got := d.TextUsed(); {
		case got == before+40:
		case got < before:
			fell = true
			// The pool reclaims before the command sets its label, so
			// what is named is the text before the labels but the
			// first, and three of 40 bytes: the label the vertex had
			// and the one the log's step replaced, then the label set.
			if want := text - 4 + 3*40; got != want {
				t.Errorf("label %d reclaimed to %d bytes, want %d", i, got, want)
			}
		default:
			t.Errorf("label %d: %d bytes → %d", i, before, got)
		}
		if d.TextUsed() > d.Caps().TextBytes {
			t.Fatalf("use %d past the pool", d.TextUsed())
		}
	}
	if !fell {
		t.Error("the pool never reclaimed")
	}
	if n := testing.AllocsPerRun(100, func() { _, _ = d.TextUsed(), d.AttrsUsed() }); n != 0 {
		t.Errorf("reading the use allocates %v", n)
	}
	text, attrs = d.TextUsed(), d.AttrsUsed()
	g, err := d.Grow(gw.Caps{Vertices: 16, Edges: 16, TextBytes: 800, UndoDepth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if g.TextUsed() != text || g.AttrsUsed() != attrs {
		t.Errorf("grown: %d bytes and %d attributes, from %d and %d", g.TextUsed(), g.AttrsUsed(), text, attrs)
	}
}
