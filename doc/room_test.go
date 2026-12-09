package doc_test

import (
	"bytes"
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
)

// TestRoomKept: the room an open container made is written and read
// back, so that folding it after a reload moves back what opening it
// moved; a room on what is no container, or out of range, is refused.
func TestRoomKept(t *testing.T) {
	k, err := gw.Compile(gw.Schema{VertexKinds: []gw.VertexKind{
		{Name: "box", Size: gw.Size{W: 40, H: 20}},
		{Name: "zone", Size: gw.Size{W: 100, H: 60}, Container: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	opts := doc.Options{Schemas: []doc.Named{{Name: "own", Kinds: k}}}
	in := `{"schema":"own","vertices":[
	{"id":"a","kind":"box","x":0,"y":0,"placed":true,"parent":"z"},
	{"id":"b","kind":"box","x":300,"y":200,"placed":true,"parent":"z"},
	{"id":"z","kind":"zone","x":0,"y":0,"placed":true,"folded":true},
	{"id":"r","kind":"box","x":124,"y":-16,"placed":true}]}`
	// z, folded, is 100 wide from x -50 (its corner kept from the box
	// around a and b), and r lies 40 past it.
	d, err := doc.Decode([]byte(in), opts)
	if err != nil {
		t.Fatal(err)
	}
	z, r := d.VertexByID("z"), d.VertexByID("r")
	was := d.Vertex(r).Pos()
	if _, err := d.Apply(gw.Command{Op: gw.Unfold, Vertex: z}); err != nil {
		t.Fatal(err)
	}
	if d.Vertex(z).Room() == (gw.Point{}) || d.Vertex(r).Pos() == was {
		t.Fatalf("unfolding made no room: %v, r at %v", d.Vertex(z).Room(), d.Vertex(r).Pos())
	}
	var out bytes.Buffer
	if err := doc.Encode(d, "own", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"room_x":`) {
		t.Fatalf("no room written:\n%s", out.String())
	}
	back, err := doc.Decode(out.Bytes(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if back.Vertex(back.VertexByID("z")).Room() != d.Vertex(z).Room() {
		t.Errorf("room read back %v, written %v", back.Vertex(back.VertexByID("z")).Room(), d.Vertex(z).Room())
	}
	if _, err := back.Apply(gw.Command{Op: gw.Fold, Vertex: back.VertexByID("z")}); err != nil {
		t.Fatal(err)
	}
	if got := back.Vertex(back.VertexByID("r")).Pos(); got != was {
		t.Errorf("folded after a reload, r at %v, was at %v", got, was)
	}
	for _, bad := range []string{
		`{"schema":"own","vertices":[{"id":"r","kind":"box","x":0,"y":0,"room_x":10,"room_y":0}]}`,
		`{"schema":"own","vertices":[{"id":"z","kind":"zone","x":0,"y":0,"room_x":1e12,"room_y":0}]}`,
	} {
		if _, err := doc.Decode([]byte(bad), opts); err == nil {
			t.Errorf("read %s", bad)
		}
	}
}
