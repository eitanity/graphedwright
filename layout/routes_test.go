package layout_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/layout"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// TestRoutesGolden: every example, laid out afresh in each flow, places
// each vertex and routes each edge, its detours included, as the golden
// file records; -update rewrites it.
func TestRoutesGolden(t *testing.T) {
	files, err := filepath.Glob("../web/examples/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no examples: %v", err)
	}
	var got bytes.Buffer
	for _, f := range files {
		data, err := os.ReadFile(f) //nolint:gosec // repository file
		if err != nil {
			t.Fatal(err)
		}
		for _, flow := range []gw.Flow{gw.LeftToRight, gw.TopToBottom} {
			d, err := doc.Decode(data, doc.Options{Schemas: doc.Builtin()})
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			d.SetFlow(flow)
			if _, err := layout.New(d.Caps()).Run(d, layout.Options{All: true}); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			got.WriteString("# " + filepath.Base(f) + " flow " + strconv.Itoa(int(flow)) + "\n")
			writeRoutes(&got, d)
		}
	}
	golden := filepath.Join("testdata", "routes.golden")
	if *update {
		if err := os.WriteFile(golden, got.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden) //nolint:gosec // repository file
	if err != nil {
		t.Fatalf("no golden file; run with -update: %v", err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Error("the routes differ from the golden file; if the change is intended, regenerate with -update")
	}
}

// writeRoutes writes each live vertex's position and each live edge's
// bends.
func writeRoutes(b *bytes.Buffer, d *gw.Document) {
	pt := func(p gw.Point) {
		b.WriteString(" " + strconv.FormatFloat(p.X, 'g', -1, 64) + "," + strconv.FormatFloat(p.Y, 'g', -1, 64))
	}
	for i := range d.VertexSlots() {
		v := d.Vertex(gw.VertexIndex(i)) //nolint:gosec // bounded by the capacity
		if v.Live() {
			b.WriteString("v " + string(v.ID()))
			pt(v.Pos())
			b.WriteByte('\n')
		}
	}
	for i := range d.EdgeSlots() {
		e := d.Edge(gw.EdgeIndex(i)) //nolint:gosec // bounded by the capacity
		if !e.Live() {
			continue
		}
		b.WriteString("e " + string(e.ID()))
		for k := range e.Bends().Len() {
			pt(e.Bends().At(k))
		}
		b.WriteByte('\n')
	}
}
