package svg_test

import (
	"bytes"
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/svg"
)

// glyph is a kind's glyph in a built-in schema.
func glyph(t *testing.T, schema string, k gw.KindIndex, edge bool) string {
	t.Helper()
	for _, n := range doc.Builtin() {
		if n.Name == schema {
			var b bytes.Buffer
			if err := svg.New().Glyph(n.Kinds, k, edge, "p-glyph-", &b); err != nil {
				t.Fatal(err)
			}
			return b.String()
		}
	}
	t.Fatalf("no schema %s", schema)
	return ""
}

// TestGlyph: a vertex kind's glyph is its shape scaled into the glyph,
// with the classes its vertices carry and a figure's strokes; an edge
// kind's is its stroke across it, dashed as the kind is, with its tail
// and head as markers of its own, the head's room left; a kind out of
// range writes nothing.
func TestGlyph(t *testing.T) {
	kinds := func(schema string) *gw.Kinds {
		for _, n := range doc.Builtin() {
			if n.Name == schema {
				return n.Kinds
			}
		}
		return nil
	}
	has := func(what, got string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in %s", what, w, got)
			}
		}
	}
	basic := kinds("basic")
	box := glyph(t, "basic", 0, false)
	has("a box", box, `<svg xmlns="http://www.w3.org/2000/svg" class="graphedwright-glyph" aria-hidden="true" focusable="false" width="28" height="16" viewBox="`,
		`<g class="vertex-glyph kind-`+basic.Vertex(0).Name()+`"><rect class="shape"`, `</g></svg>`)
	tm := kinds("threat-model")
	for i := range tm.VertexKinds() {
		if tm.Vertex(gw.KindIndex(i)).Shape() == gw.DataStore {
			has("a data store", glyph(t, "threat-model", gw.KindIndex(i), false), `class="shape store"`, `<path class="figure"`)
		}
	}
	uc := kinds("use-case")
	for i := range uc.VertexKinds() {
		if uc.Vertex(gw.KindIndex(i)).Shape() == gw.Actor {
			has("an actor", glyph(t, "use-case", gw.KindIndex(i), false), `class="shape box"`, `<circle class="figure head"`)
		}
	}
	for i := range uc.EdgeKinds() {
		e := uc.Edge(gw.KindIndex(i))
		g := glyph(t, "use-case", gw.KindIndex(i), true)
		has("an edge kind", g, `<g class="edge-glyph kind-`+e.Name(), `<path d="M 2 0 L `)
		if e.Dashed() {
			has("a dashed kind", g, ` dashed"`)
		}
		if e.Arrow() {
			has("an arrowed kind", g, `<marker id="p-glyph-arrow-`, `marker-end="url(#p-glyph-arrow-`)
			if e.Head() != gw.OpenHead {
				has("a head drawn past the end", g, `L 15 0"`)
			}
		} else if strings.Contains(g, "<marker") || !strings.Contains(g, `L 26 0"`) {
			t.Errorf("an edge kind without a head: %s", g)
		}
	}
	for _, c := range []struct {
		k    gw.KindIndex
		edge bool
	}{{-1, false}, {gw.KindIndex(basic.VertexKinds()), false}, {gw.KindIndex(basic.EdgeKinds()), true}} { //nolint:gosec // a few kinds
		if g := glyph(t, "basic", c.k, c.edge); g != "" {
			t.Errorf("kind %d out of range: %s", c.k, g)
		}
	}
}
