package doc_test

import (
	"bytes"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
)

// TestNoPaletteKinds: elements of kinds only the host makes, which the
// palette leaves out, are read and written as any other's.
func TestNoPaletteKinds(t *testing.T) {
	k, err := gw.Compile(gw.Schema{
		VertexKinds: []gw.VertexKind{{Name: "step", Size: gw.Size{W: 80, H: 40}}, {Name: "copy", Size: gw.Size{W: 80, H: 40}, NoPalette: true}},
		EdgeKinds:   []gw.EdgeKind{{Name: "joins", Arrow: true, NoPalette: true}, {Name: "next", Arrow: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := []byte(`{"schema":"own","vertices":[{"id":"a","kind":"step","label":"a","x":100,"y":100,"placed":true},{"id":"c","kind":"copy","label":"c","x":300,"y":100,"placed":true}],"edges":[{"id":"j","kind":"joins","from":"a","to":"c"},{"id":"n","kind":"next","from":"c","to":"a"}]}`)
	opts := doc.Options{Schemas: []doc.Named{{Name: "own", Kinds: k}}}
	d, err := doc.Decode(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	if d.Vertex(d.VertexByID("c")).Kind() != 1 || d.Edge(d.EdgeByID("j")).Kind() != 0 {
		t.Fatalf("kinds read: copy %v, joins %v", d.Vertex(d.VertexByID("c")).Kind(), d.Edge(d.EdgeByID("j")).Kind())
	}
	var once, twice bytes.Buffer
	if err := doc.Encode(d, "own", &once); err != nil {
		t.Fatal(err)
	}
	d2, err := doc.Decode(once.Bytes(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Encode(d2, "own", &twice); err != nil {
		t.Fatal(err)
	}
	if once.String() != twice.String() || !bytes.Contains(once.Bytes(), []byte(`"kind":"copy"`)) || !bytes.Contains(once.Bytes(), []byte(`"kind":"joins"`)) {
		t.Errorf("written:\n%s\nread back and written:\n%s", once.String(), twice.String())
	}
}
