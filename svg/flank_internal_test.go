package svg

import (
	"bytes"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/layout"
)

// flankSchema has a box, an event, a round shape with its name below,
// and a straight line.
func flankSchema() gw.Schema {
	return gw.Schema{
		Shapes: []gw.ShapeDef{{Name: "disc", Box: gw.Size{W: 36, H: 36}, Outline: gw.OutlineEllipse, Label: gw.LabelBelow,
			Paths: []gw.ShapePath{{D: "M 0 18 A 18 18 0 0 1 36 18 A 18 18 0 0 1 0 18 Z"}}}},
		VertexKinds: []gw.VertexKind{
			{Name: "box", Shape: gw.RoundRect, Size: gw.Size{W: 120, H: 40}},
			{Name: "event", Shape: gw.Provided, Size: gw.Size{W: 36, H: 36}},
		},
		EdgeKinds: []gw.EdgeKind{{Name: "line", Route: gw.Straight}},
	}
}

// flankDoc is a document of the schema with a vertex of each kind
// given, labelled its index, and a line for each pair, labelled the
// text of the same index, laid out top to bottom.
func flankDoc(t *testing.T, kinds []gw.KindIndex, edges [][2]gw.VertexIndex, texts []string) *gw.Document {
	t.Helper()
	d, err := makeDoc(flankSchema(), gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for i, k := range kinds {
		if _, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: k, Text: "vertex " + string(rune('a'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	for i, e := range edges {
		if _, err := d.Apply(gw.Command{Op: gw.AddEdge, From: e[0], To: e[1], FromPort: gw.None, ToPort: gw.None, Text: texts[i]}); err != nil {
			t.Fatal(err)
		}
	}
	d.SetFlow(gw.TopToBottom)
	if _, err := layout.New(d.Caps()).Run(d, layout.Options{All: true}); err != nil {
		t.Fatal(err)
	}
	return d
}

// places are the positions of a document's vertices and the bends of
// its edges, as text.
func places(d *gw.Document) string {
	var b strings.Builder
	for i := range d.VertexSlots() {
		p := d.Vertex(gw.VertexIndex(i)).Pos() //nolint:gosec // bounded by the capacity
		b.WriteString(num(p.X) + "," + num(p.Y) + " ")
	}
	for i := range d.EdgeSlots() {
		bends := d.Edge(gw.EdgeIndex(i)).Bends() //nolint:gosec // bounded by the capacity
		b.WriteString("|")
		for k := range bends.Len() {
			b.WriteString(num(bends.At(k).X) + "," + num(bends.At(k).Y) + " ")
		}
	}
	return b.String()
}

// vertexTextRE finds a text of the class as the renderer writes it on
// one line: its x, y, anchor and text.
func vertexTextRE(class string) *regexp.Regexp {
	return regexp.MustCompile(`<text class="` + class + `" x="([^"]*)" y="([^"]*)" text-anchor="([a-z]*)">([^<]*)`)
}

func atof(t *testing.T, s string) float64 {
	t.Helper()
	x, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// TestSideBySideLabelsClear: top to bottom, a box with labelled lines
// to boxes side by side under it, the labels wider than the boxes: laid
// out and placed, no label lies over another, a box or another line,
// where before the layout gave them no room across the flow and they
// lay over each other; each edge but one straight down has a run
// straight down into its box, beside which its label is level; and the
// boxes stand no further apart than a label and its room.
func TestSideBySideLabelsClear(t *testing.T) {
	const text = "fault check to repair: probability"
	wide := float64(len(text))*defaultCharWidth + 16
	for _, n := range []int{3, 5} {
		kinds := make([]gw.KindIndex, n+1)
		var edges [][2]gw.VertexIndex
		var texts []string
		for k := 1; k <= n; k++ {
			edges, texts = append(edges, [2]gw.VertexIndex{0, gw.VertexIndex(k)}), append(texts, text) //nolint:gosec // a few
		}
		d := flankDoc(t, kinds, edges, texts)
		PlaceLabels(d)
		edgeTextsClear(t, "a fan of "+strconv.Itoa(n), d)
		for k := 1; k <= n; k++ {
			v := d.Vertex(gw.VertexIndex(k))             //nolint:gosec // a few
			bends := d.Edge(gw.EdgeIndex(k - 1)).Bends() //nolint:gosec // a few
			switch {
			case v.Pos().X == d.Vertex(0).Pos().X:
				if bends.Len() != 0 {
					t.Errorf("a fan of %d: the edge straight down has %d bends", n, bends.Len())
				}
			case bends.Len() != 2 || bends.At(0).X != v.Pos().X || bends.At(1).X != v.Pos().X || bends.At(1).Y <= bends.At(0).Y:
				t.Errorf("a fan of %d: edge %d to a box at %v has bends %v, want a run down into it", n, k, v.Pos(), bends)
			}
			if k > 1 {
				if gap := v.Pos().X - d.Vertex(gw.VertexIndex(k-1)).Pos().X; gap < wide-16 || gap > wide+16 { //nolint:gosec // a few
					t.Errorf("a fan of %d: boxes %d and %d are %v apart, want a label's room %v", n, k-1, k, gap, wide)
				}
			}
		}
	}
}

// TestClearLabelsKeepTheirLayout: top to bottom, a fan whose labels
// have a clear place as it is laid out, short ones, is laid out exactly
// as it is without labels, with no bends; and so is one labelled line
// between two boxes.
func TestClearLabelsKeepTheirLayout(t *testing.T) {
	kinds := []gw.KindIndex{0, 0, 0, 0}
	edges := [][2]gw.VertexIndex{{0, 1}, {0, 2}, {0, 3}}
	plain := places(flankDoc(t, kinds, edges, []string{"", "", ""}))
	d := flankDoc(t, kinds, edges, []string{"yes", "no", "maybe"})
	if got := places(d); got != plain {
		t.Errorf("short labels: laid out\n%s\nwithout labels\n%s", got, plain)
	}
	PlaceLabels(d)
	edgeTextsClear(t, "short labels", d)
	one := places(flankDoc(t, kinds[:2], edges[:1], []string{""}))
	if got := places(flankDoc(t, kinds[:2], edges[:1], []string{"a label much wider than either of the boxes"})); got != one {
		t.Errorf("one line: laid out\n%s\nwithout its label\n%s", got, one)
	}
}

// TestLabelsMeetingHaveRunsWhereTheyLeave: top to bottom, labelled
// lines from boxes side by side to one box under them have their runs
// at the boxes they leave, where they are apart, and are placed clear.
func TestLabelsMeetingHaveRunsWhereTheyLeave(t *testing.T) {
	const text = "a label wider than the box"
	d := flankDoc(t, []gw.KindIndex{0, 0, 0, 0}, [][2]gw.VertexIndex{{0, 3}, {1, 3}, {2, 3}}, []string{text, text, text})
	PlaceLabels(d)
	edgeTextsClear(t, "lines meeting", d)
	runs := 0
	for k := range 3 {
		v := d.Vertex(gw.VertexIndex(k))                                //nolint:gosec // a few
		if bends := d.Edge(gw.EdgeIndex(k)).Bends(); bends.Len() == 2 { //nolint:gosec // a few
			runs++
			if bends.At(0).X != v.Pos().X || bends.At(1).X != v.Pos().X {
				t.Errorf("edge %d from a box at %v has bends %v, want a run down out of it", k, v.Pos(), bends)
			}
		}
	}
	if runs != 2 {
		t.Errorf("%d edges have a run, want the two that are not straight down", runs)
	}
}

// TestNameBesideShape: top to bottom, a shape that has its name below
// has it beside it, from its right side, where no line leaves it: the
// line to the box under it does not pass through the name, the box
// beside it stands clear of the name, the drawing's bounds hold it, and
// a press on it hits the shape. Left to right the name is under the
// shape as before, and a press on it hits the shape there too.
func TestNameBesideShape(t *testing.T) {
	d := flankDoc(t, []gw.KindIndex{1, 0, 1, 0}, [][2]gw.VertexIndex{{0, 1}, {2, 3}}, []string{"", ""})
	if _, err := d.Apply(gw.Command{Op: gw.Relabel, Vertex: 0, Edge: gw.None, Text: "an event with a long name"}); err != nil {
		t.Fatal(err)
	}
	if _, err := layout.New(d.Caps()).Run(d, layout.Options{All: true}); err != nil {
		t.Fatal(err)
	}
	v := d.Vertex(0)
	name, ok := nameBox(d, 0, false)
	if !ok || name.X < v.Pos().X+v.Size().W/2 || name.Y > v.Pos().Y || name.Y+name.H < v.Pos().Y {
		t.Fatalf("the name's box %+v, want beside the shape at %v", name, v.Pos())
	}
	var buf bytes.Buffer
	if err := Render(d, Options{}, &buf); err != nil {
		t.Fatal(err)
	}
	if want := `<text class="label" x="24" y="4" text-anchor="start">an event with a long name</text>`; !strings.Contains(buf.String(), want) {
		t.Errorf("the drawing has no %s", want)
	}
	w := wayOf(d, 0)
	if w.crosses(w.route, name) {
		t.Errorf("the line down from the shape passes through its name %+v", name)
	}
	for i := 1; i < 4; i++ {
		if o := vertexBox(d.Vertex(gw.VertexIndex(i))); boxesMeet(o, name) { //nolint:gosec // a few
			t.Errorf("vertex %d %+v lies over the name %+v", i, o, name)
		}
	}
	if b := Bounds(d); name.X+name.W > b.X+b.W || name.X < b.X {
		t.Errorf("the bounds %+v do not hold the name %+v", b, name)
	}
	for _, flow := range []gw.Flow{gw.TopToBottom, gw.LeftToRight} {
		d.SetFlow(flow)
		if _, err := layout.New(d.Caps()).Run(d, layout.Options{All: true}); err != nil {
			t.Fatal(err)
		}
		name, _ := nameBox(d, 0, false)
		for _, p := range []gw.Point{{X: name.X + name.W/2, Y: name.Y + name.H/2}, {X: name.X + 1, Y: name.Y + 1}, {X: name.X + name.W - 1, Y: name.Y + name.H - 1}} {
			if h := HitTest(d, p); h.Kind != VertexHit || h.Vertex != 0 {
				t.Errorf("flow %d: a press on the name at %v hits %+v, want the shape", flow, p, h)
			}
		}
		if below := name.Y >= d.Vertex(0).Pos().Y+d.Vertex(0).Size().H/2; below != (flow == gw.LeftToRight) {
			t.Errorf("flow %d: the name's box %+v, the shape at %v", flow, name, d.Vertex(0).Pos())
		}
	}
}

// TestPlacedClearOfNames: in either flow, a line whose label and
// annotation would lie over the name of a shape that has it outside its
// box, or over the annotation under that name, has them placed clear of
// both; and a line with an annotation alone has it placed so too.
func TestPlacedClearOfNames(t *testing.T) {
	for _, flow := range []gw.Flow{gw.LeftToRight, gw.TopToBottom} {
		for _, label := range []string{"a label", ""} {
			d, err := makeDoc(flankSchema(), gw.Caps{})
			if err != nil {
				t.Fatal(err)
			}
			d.SetFlow(flow)
			// The shape, and a line past it through where its name and
			// the annotation under the name are drawn.
			at := [3]gw.Point{{}, {X: -240, Y: 40}, {X: 240, Y: 40}}
			if flow == gw.TopToBottom {
				at = [3]gw.Point{{}, {X: 70, Y: -150}, {X: 70, Y: 150}}
			}
			for i, p := range at {
				kind := gw.KindIndex(0)
				if i == 0 {
					kind = 1
				}
				if _, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: kind, Pos: p, Text: "the event's name"}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := d.Apply(gw.Command{Op: gw.AddEdge, From: 1, To: 2, FromPort: gw.None, ToPort: gw.None, Text: label}); err != nil {
				t.Fatal(err)
			}
			opts := Options{VertexNotes: []Annotation{{Text: "2.42 a year"}}, EdgeNotes: []Annotation{{Text: "16.7%"}}}
			name, _ := nameBox(d, 0, true)
			note, _ := vertexNoteBox(d, 0, opts.VertexNotes[0].Text)
			over := func() int {
				w := wayOf(d, 0)
				mid := w.middle(w.route)
				n := 0
				for _, b := range []gw.Viewport{name, note} {
					if label != "" && boxesMeet(b, drawnLabel(d, 0, &w, mid)) {
						n++
					}
					if boxesMeet(b, edgeNoteBox(&w, mid, opts.EdgeNotes[0].Text)) {
						n++
					}
				}
				return n
			}
			if over() == 0 {
				t.Fatalf("flow %d, label %q: the line's texts are over neither the name %+v nor its annotation %+v", flow, label, name, note)
			}
			PlaceLabelsWith(d, opts)
			if n := over(); n != 0 || d.Edge(0).LabelAt() == 0 {
				t.Errorf("flow %d, label %q: placed at %v, the line's texts are over the name or its annotation %d times", flow, label, d.Edge(0).LabelAt(), n)
			}
		}
	}
}

// TestNameBoxAsDrawn: the box of a name outside its shape, and of the
// annotation under it, hold the texts where the renderer writes them,
// in either flow.
func TestNameBoxAsDrawn(t *testing.T) {
	for _, flow := range []gw.Flow{gw.LeftToRight, gw.TopToBottom} {
		d, err := makeDoc(flankSchema(), gw.Caps{})
		if err != nil {
			t.Fatal(err)
		}
		d.SetFlow(flow)
		if _, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: 1, Pos: gw.Point{X: 100, Y: 50}, Text: "the event's name"}); err != nil {
			t.Fatal(err)
		}
		opts := Options{VertexNotes: []Annotation{{Text: "2.42 a year"}}}
		var buf bytes.Buffer
		if err := Render(d, opts, &buf); err != nil {
			t.Fatal(err)
		}
		name, _ := nameBox(d, 0, true)
		note, _ := vertexNoteBox(d, 0, opts.VertexNotes[0].Text)
		for class, box := range map[string]gw.Viewport{"label": name, "annotation": note} {
			m := vertexTextRE(class).FindStringSubmatch(buf.String())
			if m == nil {
				t.Fatalf("flow %d: no %s in the drawing", flow, class)
			}
			x, y := atof(t, m[1]), atof(t, m[2])
			drawn := lineBox(100+x, 50+y, m[3], m[4])
			if drawn.X < box.X-0.5 || drawn.X+drawn.W > box.X+box.W+0.5 || drawn.Y < box.Y-0.5 || drawn.Y+drawn.H > box.Y+box.H+0.5 || math.Abs(drawn.W-box.W) > 0.5 {
				t.Errorf("flow %d: the %s is drawn in %+v, its box is %+v", flow, class, drawn, box)
			}
		}
	}
}
