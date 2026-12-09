package svg_test

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/svg"
)

// iconSchema has a part kind with a compartment, an edge kind drawing
// its label, and one drawing a transition from attributes, with three
// icons: a hump and a bell drawn as lines, and bars drawn as marks.
func iconSchema() gw.Schema {
	return gw.Schema{
		VertexKinds: []gw.VertexKind{{
			Name: "part", Shape: gw.Rect, Size: gw.Size{W: 120, H: 40},
			Attrs: []gw.AttrSpec{{Key: "values"}}, Compartments: []string{"values"}, MaxWidth: 220,
		}},
		EdgeKinds: []gw.EdgeKind{
			{Name: "flow", Arrow: true},
			{Name: "transition", Arrow: true, Attrs: []gw.AttrSpec{{Key: "trigger"}, {Key: "effect"}}, LabelFormat: "{trigger}{ / |effect}"},
		},
		Icons: []gw.IconDef{
			{Name: "pert", Box: gw.Size{W: 16, H: 12}, Paths: []gw.ShapePath{{D: "M 0 12 Q 5 0 8 2 Q 11 4 16 12"}}},
			{Name: "normal", Box: gw.Size{W: 16, H: 12}, Paths: []gw.ShapePath{{D: "M 0 12 C 5 12 6 1 8 1 C 10 1 11 12 16 12"}}},
			{Name: "count", Box: gw.Size{W: 16, H: 12}, Paths: []gw.ShapePath{
				{D: "M 1 12 L 1 6 L 4 6 L 4 12 Z", Fill: true},
				{D: "M 6 12 L 6 2 L 9 2 L 9 12 Z", Fill: true},
				{D: "M 11 12 L 11 8 L 14 8 L 14 12 Z", Fill: true},
			}},
		},
	}
}

// iconValues is a compartment with an icon on most lines: two declared,
// one the schema does not declare, a line without, and a line cut at
// the kind's widest.
const iconValues = "{:pert}duration : PERT(2, 3, 5)\n{:normal}mass : Normal(1200, 80)\n{:nope}unknown icon\nplain line\n{:count}a count of trips long enough to be cut"

// icons draws icons before compartments' lines, before an edge's label,
// and before a transition's label from its trigger, in a left-to-right
// flow; and a part whose lines start with tokens that are not icons.
func icons(t testing.TB) (*gw.Document, svg.Options) {
	d, err := makeDoc(iconSchema(), gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	vehicle := vertex(t, d, 0, "vehicle", 140, 100)
	must(t, d, gw.Command{Op: gw.SetAttr, Vertex: vehicle, Key: "values", Value: iconValues})
	depot := vertex(t, d, 0, "depot", 520, 60)
	must(t, d, gw.Command{Op: gw.SetAttr, Vertex: depot, Key: "values", Value: "{:}empty\n{:Pert}capital\ntext {:pert} inside"})
	yard := vertex(t, d, 0, "yard", 520, 220)
	edge(t, d, 0, vehicle, depot, gw.None, gw.None, "{:count}12 trips\n{:pert}per day", 0)
	move := edge(t, d, 1, vehicle, yard, gw.None, gw.None, "", 0)
	must(t, d, gw.Command{Op: gw.SetAttr, Edge: move, Vertex: gw.None, Key: "trigger", Value: "{:pert}arrive"})
	must(t, d, gw.Command{Op: gw.SetAttr, Edge: move, Vertex: gw.None, Key: "effect", Value: "{:count}load()"})
	return d, svg.Options{Title: "Icons", Mode: svg.View}
}

// iconsDown draws icons before edges' labels in a top-to-bottom flow:
// one beside its stroke, and one turned to read along its run.
func iconsDown(t testing.TB) (*gw.Document, svg.Options) {
	d, err := makeDoc(iconSchema(), gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	d.SetFlow(gw.TopToBottom)
	a := vertex(t, d, 0, "a", 100, 40)
	b := vertex(t, d, 0, "b", 100, 200)
	c := vertex(t, d, 0, "c", 300, 440)
	edge(t, d, 0, a, b, gw.None, gw.None, "{:normal}weight", 0)
	long := edge(t, d, 0, a, c, gw.None, gw.None, "{:pert}lead time", 0)
	if !d.SetBends(long, []gw.Point{{X: 300, Y: 100}, {X: 300, Y: 400}}) {
		t.Fatal("no bends")
	}
	return d, svg.Options{Title: "Icons down", Mode: svg.View}
}

// TestIconRoom: an icon takes IconRunes characters of a line's room in
// place of its token, a declared icon or not, so a compartment's widest
// line and an edge's label are measured with it; a token that is not
// one is counted as text.
func TestIconRoom(t *testing.T) {
	d, err := makeDoc(iconSchema(), gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		label string
		want  int
	}{{"{:count}12 trips", gw.IconRunes + 8}, {"{:nope}12 trips", gw.IconRunes + 8}, {"{:}12 trips", 11}, {"12 trips", 8}, {"{:pert}", gw.IconRunes}} {
		a, b := vertex(t, d, 0, "a"+c.label, 0, 0), vertex(t, d, 0, "b"+c.label, 0, 0)
		e := edge(t, d, 0, a, b, gw.None, gw.None, c.label, 0)
		if got := d.EdgeLabelRunes(e); got != c.want {
			t.Errorf("label %q: %d characters, want %d", c.label, got, c.want)
		}
	}
	v := vertex(t, d, 0, "v", 0, 0)
	must(t, d, gw.Command{Op: gw.SetAttr, Vertex: v, Key: "values", Value: "{:pert}" + strings.Repeat("x", 20)})
	if got, want := d.Vertex(v).Size().W, float64((20+gw.IconRunes)*gw.CharWidth+2*gw.CompartmentInset); got != want {
		t.Errorf("width %v, want %v", got, want)
	}
}

// TestIconsAllocate: rendering a drawing with icons allocates nothing
// once the renderer has met the document.
func TestIconsAllocate(t *testing.T) {
	for _, build := range []func(testing.TB) (*gw.Document, svg.Options){icons, iconsDown} {
		d, opts := build(t)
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
			t.Errorf("%s: %v allocations a render", opts.Title, n)
		}
	}
}

// TestEdgeIconGap: each icon of an edge's label, at the start of a line
// or of a value its format draws, lies its room, IconRunes characters,
// before the text it goes before, on that text's line, whatever the
// anchor and turned or not; and each of the label's lines is drawn.
func TestEdgeIconGap(t *testing.T) {
	use := regexp.MustCompile(`<use class="icon[^"]*" href="[^"]*" x="([-\d.]+)" y="([-\d.]+)"`)
	span := regexp.MustCompile(`<tspan x="([-\d.]+)" y="([-\d.]+)"`)
	for _, c := range []struct {
		name  string
		draw  func(testing.TB) (*gw.Document, svg.Options)
		icons int
	}{{"across", icons, 4}, {"down", iconsDown, 2}} {
		d, opts := c.draw(t)
		out := render(t, d, opts)
		out = out[strings.Index(out, `<g class="edges"`):strings.Index(out, `<g class="vertices"`)]
		spans := map[[2]float64]bool{}
		for _, m := range span.FindAllStringSubmatch(out, -1) {
			spans[[2]float64{num(t, m[1]), num(t, m[2])}] = true
		}
		uses := use.FindAllStringSubmatch(out, -1)
		if len(uses) != c.icons {
			t.Errorf("%s: %d icons drawn, want %d", c.name, len(uses), c.icons)
		}
		for _, m := range uses {
			at := [2]float64{num(t, m[1]) + gw.IconRunes*7, num(t, m[2]) + svg.IconSize - 2}
			if !spans[at] {
				t.Errorf("%s: icon at %s,%s has no text at %v", c.name, m[1], m[2], at)
			}
		}
	}
}

func num(t *testing.T, s string) float64 {
	t.Helper()
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// TestIconPaint: an icon's symbol carries its paths' paint, so that a
// use's copy is drawn as lines or marks where the stylesheet does not
// reach it: a line unfilled and stroked in currentColor, a mark filled
// in it; a provided shape's paths are left to the stylesheet.
func TestIconPaint(t *testing.T) {
	d, opts := icons(t)
	out := render(t, d, opts)
	line := `<path class="line" fill="none" stroke="currentColor" stroke-width="1.5"`
	mark := `<path class="mark" fill="currentColor" stroke="none"`
	symbols := out[strings.Index(out, "<symbol"):strings.LastIndex(out, "</symbol>")]
	if strings.Count(symbols, line) != 2 || strings.Count(symbols, mark) == 0 {
		t.Errorf("icon symbols do not carry their paint: %s", symbols)
	}
	if strings.Count(out, `fill="none"`) != strings.Count(symbols, `fill="none"`) {
		t.Error("paint written outside the icons' symbols")
	}
}
