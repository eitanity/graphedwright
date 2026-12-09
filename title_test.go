package graphedwright_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
)

// TestKindTitles: a kind's title is the schema's Title, or its Name
// when it gives none, and its hint the schema's Hint; edge kinds of the
// same Title the schema gives share a palette item, and none shares one
// with a kind the palette leaves out or of another title.
func TestKindTitles(t *testing.T) {
	s := testSchema()
	s.VertexKinds[kNode].Title, s.VertexKinds[kNode].Hint = "Process step", "a step of the process"
	s.EdgeKinds[0].Title, s.EdgeKinds[1].Title, s.EdgeKinds[2].Title = "Sequence flow", "Sequence flow", "Sequence flow"
	s.EdgeKinds[2].NoPalette = true
	k, err := gw.Compile(s)
	if err != nil {
		t.Fatal(err)
	}
	if v := k.Vertex(kNode); v.Title() != "Process step" || v.Hint() != "a step of the process" || v.Name() != "node" {
		t.Errorf("node: %q %q %q", v.Title(), v.Hint(), v.Name())
	}
	if v := k.Vertex(kLeaf); v.Title() != "leaf" || v.Hint() != "" {
		t.Errorf("leaf: %q %q", v.Title(), v.Hint())
	}
	to, outcome, anyKind := k.Edge(0), k.Edge(1), k.Edge(2)
	if !to.SharesItem(outcome) || !outcome.SharesItem(to) || !to.SharesItem(to) {
		t.Error("two kinds of one title share no item")
	}
	if to.SharesItem(anyKind) || anyKind.SharesItem(anyKind) {
		t.Error("a kind the palette leaves out shares an item")
	}
	s = testSchema()
	if k, err = gw.Compile(s); err != nil {
		t.Fatal(err)
	}
	if k.Edge(0).SharesItem(k.Edge(1)) || k.Edge(0).Title() != "to" {
		t.Error("kinds without titles share an item")
	}
	if (gw.EdgeKindView{}).SharesItem(k.Edge(0)) || (gw.VertexKindView{}).Title() != "" {
		t.Error("the zero view")
	}
}
