package svg_test

import (
	"bytes"
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/svg"
)

// symbols is a drawing of a titled kind's vertex labelled on two lines
// with a quote, an unlabelled one of another kind, and an edge between
// them labelled, and one not, with Symbols, a title and a description.
func symbols(t testing.TB) (*gw.Document, svg.Options) {
	t.Helper()
	k, err := gw.Compile(gw.Schema{
		VertexKinds: []gw.VertexKind{
			{Name: "step", Title: "Process step", Shape: gw.Rect, Size: gw.Size{W: 120, H: 40}},
			{Name: "end", Shape: gw.Pill, Size: gw.Size{W: 80, H: 30}},
		},
		EdgeKinds: []gw.EdgeKind{{Name: "flow", Title: "Flow", Arrow: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := gw.New(k, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []gw.Command{
		{Op: gw.AddVertex, Kind: 0, ID: "a", Text: "Pump \"P1\"\nfails"},
		{Op: gw.AddVertex, Kind: 1, ID: "b"},
		{Op: gw.Move, Vertex: 1, Pos: gw.Point{X: 200}},
		{Op: gw.AddEdge, Kind: 0, ID: "x", From: 0, To: 1, FromPort: gw.None, ToPort: gw.None, Text: "on demand"},
		{Op: gw.AddEdge, Kind: 0, ID: "y", From: 1, To: 0, FromPort: gw.None, ToPort: gw.None},
	} {
		if _, err := d.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	return d, svg.Options{Mode: svg.Edit, Title: "Cooling", Desc: "Two steps", IDPrefix: "p-", Symbols: true}
}

// TestSymbols: with Symbols the drawing is a graphics document named by
// its title and described by its description, each vertex and edge a
// graphics symbol named by its kind's title and its label, an edge also
// by its ends, a vertex without a label by its kind alone, and the
// overlay hidden. The control, without Symbols, is one image and names
// no element.
func TestSymbols(t *testing.T) {
	d, opts := symbols(t)
	var buf bytes.Buffer
	if err := svg.Render(d, opts, &buf); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	for _, want := range []string{
		`role="graphics-document" aria-labelledby="p-graphedwright-title" aria-describedby="p-graphedwright-title-desc">`,
		`<title id="p-graphedwright-title">Cooling</title><desc id="p-graphedwright-title-desc">Two steps</desc>`,
		`id="a" data-kind="step" transform="translate(0 0)" role="graphics-symbol" aria-label="Process step: Pump &quot;P1&quot; fails"`,
		`id="b" data-kind="end" transform="translate(200 0)" role="graphics-symbol" aria-label="end"`,
		`role="graphics-symbol" aria-label="Flow: on demand, from Pump &quot;P1&quot; fails to end"`,
		`role="graphics-symbol" aria-label="Flow, from end to Pump &quot;P1&quot; fails"`,
		`<g class="overlay" aria-hidden="true">`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
	if n := strings.Count(s, "graphics-symbol"); n != 4 {
		t.Errorf("%d symbols, want 4", n)
	}
	opts.Symbols = false
	buf.Reset()
	if err := svg.Render(d, opts, &buf); err != nil {
		t.Fatal(err)
	}
	s = buf.String()
	if !strings.Contains(s, `role="img" aria-labelledby="p-graphedwright-title"><title id="p-graphedwright-title">Cooling</title><desc>Two steps</desc>`) ||
		strings.Contains(s, `aria-label="`) || strings.Contains(s, "aria-hidden") {
		t.Errorf("without Symbols:\n%s", s)
	}
}

// TestSymbolsAllocate: a render with Symbols allocates nothing once the
// renderer has met the document.
func TestSymbolsAllocate(t *testing.T) {
	d, opts := symbols(t)
	r := svg.New()
	var buf bytes.Buffer
	if err := r.Render(d, opts, &buf); err != nil {
		t.Fatal(err)
	}
	if n := testing.AllocsPerRun(20, func() {
		buf.Reset()
		if err := r.Render(d, opts, &buf); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Errorf("%v allocations a render", n)
	}
}
