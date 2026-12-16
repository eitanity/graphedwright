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

// The kinds of noteSchema, by index.
const (
	noteBox gw.KindIndex = iota
	notePlain
	noteEvent
	noteActor
	noteGroup
	noteTag
	notePart
)

// noteSchema has a box that keeps two lines for its annotation and one
// that keeps none, an event whose label goes below it, an actor, a
// container, a tag without a label, and a part with compartments that
// keeps two lines; and an icon to flag them with.
func noteSchema() gw.Schema {
	circle := gw.ShapeDef{Name: "event", Box: gw.Size{W: 36, H: 36}, Outline: gw.OutlineEllipse, Label: gw.LabelBelow,
		Paths: []gw.ShapePath{{D: "M 0 18 A 18 18 0 0 1 36 18 A 18 18 0 0 1 0 18 Z"}}}
	tag := gw.ShapeDef{Name: "tag", Box: gw.Size{W: 40, H: 30}, Label: gw.LabelNone,
		Paths: []gw.ShapePath{{D: "M 0 0 H 30 L 40 15 L 30 30 H 0 Z"}}}
	return gw.Schema{
		VertexKinds: []gw.VertexKind{
			{Name: "box", Shape: gw.Rect, Size: gw.Size{W: 170, H: 40}, NoteLines: 2},
			{Name: "plain", Shape: gw.Rect, Size: gw.Size{W: 170, H: 40}},
			{Name: "event", Shape: gw.Provided, Size: gw.Size{W: 36, H: 36}},
			{Name: "actor", Shape: gw.Actor, Size: gw.Size{W: 40, H: 60}},
			{Name: "group", Container: true, Shape: gw.Rect, Size: gw.Size{W: 200, H: 120}},
			{Name: "tag", Shape: gw.Provided + 1, Size: gw.Size{W: 40, H: 30}},
			{Name: "part", Shape: gw.Rect, Size: gw.Size{W: 170, H: 40}, Attrs: []gw.AttrSpec{{Key: "values"}}, Compartments: []string{"values"}, NoteLines: 2},
		},
		EdgeKinds: []gw.EdgeKind{{Name: "flow", Arrow: true}},
		Shapes:    []gw.ShapeDef{circle, tag},
		Icons: []gw.IconDef{{Name: "warn", Box: gw.Size{W: 12, H: 12}, Paths: []gw.ShapePath{
			{D: "M 6 0 L 12 12 L 0 12 Z", Fill: true},
		}}},
	}
}

// The annotations of the examples.
const (
	note30 = "0.889 per 30 years · 0.889 a y"                              // 30 characters, two lines in a 170-unit box
	note60 = "a figure of sixty characters that runs past two whole lines" // three lines, cut at the end of the second
	note10 = "0.5/period"
)

// annotations draws annotations under a shape's label, wrapped in a box
// that keeps lines for them and cut in one that keeps none, and icons
// flagging a box's label, a cut label, an event's, a container's
// title, a part's and a tag's, which has no label.
func annotations(t testing.TB) (*gw.Document, svg.Options) {
	d, err := makeDoc(noteSchema(), gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	notes := make([]svg.Annotation, 16)
	put := func(kind gw.KindIndex, id string, x, y float64, n svg.Annotation) gw.VertexIndex {
		v := vertex(t, d, kind, id, x, y)
		notes[v] = n
		return v
	}
	put(noteBox, "two lines", 120, 60, svg.Annotation{Text: note30})
	put(noteBox, "cut at two", 120, 160, svg.Annotation{Text: note60})
	put(noteBox, "one line", 120, 260, svg.Annotation{Text: note10})
	put(notePlain, "keeps none", 120, 340, svg.Annotation{Text: note30})
	put(noteEvent, "alarm", 340, 60, svg.Annotation{Text: "0 per 30 years"})
	put(noteActor, "operator", 340, 180, svg.Annotation{Text: "2.42 a year"})
	put(noteBox, "pump", 560, 60, svg.Annotation{Text: note10, Icon: "warn"})
	put(notePlain, "a label long enough to be cut", 560, 160, svg.Annotation{Icon: "warn"})
	put(noteEvent, "flagged", 560, 260, svg.Annotation{Text: "0 per 30 years", Icon: "warn"})
	put(noteTag, "tag", 760, 60, svg.Annotation{Text: note10, Icon: "warn"})
	put(noteTag, "bare", 760, 140, svg.Annotation{Icon: "warn"})
	put(notePlain, "unknown", 760, 240, svg.Annotation{Text: note10, Icon: "nope"})
	part := put(notePart, "part", 340, 360, svg.Annotation{Text: note30, Icon: "warn"})
	must(t, d, gw.Command{Op: gw.SetAttr, Vertex: part, Key: "values", Value: "mass : 1200"})
	put(noteGroup, "group", 900, 360, svg.Annotation{Icon: "warn"})
	put(notePart, "empty part", 900, 60, svg.Annotation{Text: note30})
	return d, svg.Options{Title: "Annotations", Mode: svg.View, VertexNotes: notes}
}

// drawn renders the vertex with the id alone.
func drawn(t *testing.T, d *gw.Document, opts svg.Options, id string) string {
	t.Helper()
	var b bytes.Buffer
	if err := svg.New().RenderVertex(d, opts, d.VertexByID(gw.ID(id)), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// attrNum is the number attribute a of the first element that starts with
// start in s.
func attrNum(t *testing.T, s, start, a string) float64 {
	t.Helper()
	i := strings.Index(s, start)
	if i < 0 {
		t.Fatalf("no %s in %s", start, s)
	}
	m := regexp.MustCompile(` ` + a + `="([-0-9.]+)"`).FindStringSubmatch(s[i:])
	if m == nil {
		t.Fatalf("no %s on %s", a, start)
	}
	f, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// TestNoteUnderShape: under a shape whose label goes below it, and an
// actor's, an annotation is drawn whole, as the label is; the label is
// placed as without it.
func TestNoteUnderShape(t *testing.T) {
	d, opts := annotations(t)
	for _, c := range []struct{ id, text string }{{"alarm", "0 per 30 years"}, {"operator", "2.42 a year"}} {
		s := drawn(t, d, opts, c.id)
		if !strings.Contains(s, `<text class="annotation"`) || !strings.Contains(s, ">"+c.text+"<") || strings.Contains(s, "annotation cut") {
			t.Errorf("%s: annotation not whole: %s", c.id, s)
		}
		bare := opts
		bare.VertexNotes = nil
		if got, want := attrNum(t, s, `<text class="label"`, "y"), attrNum(t, drawn(t, d, bare, c.id), `<text class="label"`, "y"); got != want {
			t.Errorf("%s: label at %v, want %v", c.id, got, want)
		}
	}
}

// TestNoteLines: a box that keeps two lines for its annotation is two
// lines taller than its kind's size, and wraps an annotation to them,
// cutting what passes the second; one that keeps none keeps its size
// and one cut line, as does a part showing no compartment, which keeps
// no room for its lines.
func TestNoteLines(t *testing.T) {
	d, opts := annotations(t)
	if h := d.Vertex(d.VertexByID("two lines")).Size().H; h != 40+2*gw.LabelLine {
		t.Errorf("box %v high", h)
	}
	if h := d.Vertex(d.VertexByID("keeps none")).Size().H; h != 40 {
		t.Errorf("control %v high", h)
	}
	for _, c := range []struct {
		id         string
		tspans     int
		cut        bool
		whole, not string
	}{
		{"two lines", 2, false, ">0.889 per 30 years ·</tspan>", ""},
		{"cut at two", 2, true, "", ""},
		{"one line", 0, false, ">" + note10, ""},
		{"keeps none", 0, true, ">0.889 per 30 years · 0…", "<tspan"},
		{"empty part", 0, true, ">0.889 per 30 years · 0…", "<tspan"},
	} {
		s := drawn(t, d, opts, c.id)
		i := strings.Index(s, `<text class="annotation`)
		if i < 0 {
			t.Fatalf("%s: no annotation", c.id)
		}
		first := s[i : i+strings.Index(s[i:], "</text>")]
		if n := strings.Count(first, "<tspan"); n != c.tspans || strings.Contains(first, "cut") != c.cut {
			t.Errorf("%s: %d lines, cut %v: %s", c.id, n, strings.Contains(first, "cut"), first)
		}
		if c.not != "" && strings.Contains(first, c.not) {
			t.Errorf("%s: %q in %s", c.id, c.not, first)
		}
		if c.whole != "" && !strings.Contains(first, c.whole) {
			t.Errorf("%s: no %q in %s", c.id, c.whole, first)
		}
		if c.cut && c.tspans > 0 && !strings.Contains(first, "…</tspan>") {
			t.Errorf("%s: second line not cut: %s", c.id, first)
		}
	}
	// The label and its annotation are centred together in the box.
	s := drawn(t, d, opts, "two lines")
	if ly, ny := attrNum(t, s, `<text class="label"`, "y"), attrNum(t, s, `<text class="annotation`, "y"); ly != -9 || ny != 3 {
		t.Errorf("label at %v, annotation at %v", ly, ny)
	}
}

// TestFlag: the icon an annotation names follows the label's last line,
// the two centred together, clear of the label and the annotation; a
// cut label is cut the icon's room shorter; under a shape without a
// label it starts the annotation's line, or is centred alone; a name
// the schema does not declare draws nothing and moves nothing.
func TestFlag(t *testing.T) {
	d, opts := annotations(t)
	room := float64(gw.IconRunes * gw.CharWidth)
	for _, c := range []struct {
		id    string
		chars int // the label's last line, as drawn
	}{{"pump", 4}, {"a label long enough to be cut", 21}, {"flagged", 7}, {"part", 4}} {
		s := drawn(t, d, opts, c.id)
		x, y := attrNum(t, s, `<text class="label`, "x"), attrNum(t, s, `<text class="label`, "y")
		ux, uy := attrNum(t, s, `<use class="icon icon-warn flag"`, "x"), attrNum(t, s, `<use class="icon icon-warn flag"`, "y")
		end := x + float64(c.chars*gw.CharWidth)/2
		if x != -room/2 || ux < end || ux+svg.IconSize > end+room || uy != y-svg.IconSize+2 {
			t.Errorf("%s: label at %v, %v; icon at %v, %v", c.id, x, y, ux, uy)
		}
		if i := strings.Index(s, `<text class="annotation`); i >= 0 && attrNum(t, s, `<text class="annotation`, "y")-gw.LabelLine+2 < uy+svg.IconSize-2 {
			t.Errorf("%s: icon over the annotation", c.id)
		}
	}
	if s := drawn(t, d, opts, "a label long enough to be cut"); !strings.Contains(s, ">a label long enough …<") {
		t.Errorf("cut label: %s", s)
	}
	s := drawn(t, d, opts, "tag")
	if ux, nx := attrNum(t, s, `<use class="icon icon-warn flag"`, "x"), attrNum(t, s, `<text class="annotation"`, "x"); nx != room/2 || ux != -(room+10*gw.CharWidth)/2 {
		t.Errorf("tag: icon at %v, annotation at %v", ux, nx)
	}
	if ux := attrNum(t, drawn(t, d, opts, "bare"), `<use class="icon icon-warn flag"`, "x"); ux != -svg.IconSize/2 {
		t.Errorf("bare tag: icon at %v", ux)
	}
	s = drawn(t, d, opts, "group")
	if x, ux := attrNum(t, s, `<text class="label"`, "x"), attrNum(t, s, `<use class="icon icon-warn flag"`, "x"); ux < x+5*gw.CharWidth {
		t.Errorf("title at %v, icon at %v", x, ux)
	}
	s = drawn(t, d, opts, "unknown")
	if strings.Contains(s, "<use") || attrNum(t, s, `<text class="label"`, "x") != 0 {
		t.Errorf("undeclared icon: %s", s)
	}
}

// TestAnnotationsAllocate: rendering wrapped annotations and icons
// allocates nothing once the renderer has met the document.
func TestAnnotationsAllocate(t *testing.T) {
	d, opts := annotations(t)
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
