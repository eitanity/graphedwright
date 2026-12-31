package svg

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/layout"
)

// besideSchema is flankSchema with a diamond that has a keyword and its
// name below, so that its texts beside it are higher than it is, a
// container, and a curved and an orthogonal line.
func besideSchema() gw.Schema {
	s := flankSchema()
	s.Shapes = append(s.Shapes, gw.ShapeDef{Name: "gateway", Box: gw.Size{W: 40, H: 40}, Outline: gw.OutlineDiamond, Label: gw.LabelBelow,
		Paths: []gw.ShapePath{{D: "M 20 0 L 40 20 L 20 40 L 0 20 Z"}}})
	s.VertexKinds = append(s.VertexKinds,
		gw.VertexKind{Name: "gate", Shape: gw.Provided + 1, Size: gw.Size{W: 40, H: 40}, Keyword: "gate"},
		gw.VertexKind{Name: "zone", Shape: gw.Rect, Size: gw.Size{W: 60, H: 40}, Container: true})
	s.EdgeKinds = append(s.EdgeKinds, gw.EdgeKind{Name: "curve", Route: gw.Curve}, gw.EdgeKind{Name: "elbow", Route: gw.Orthogonal})
	return s
}

// besideDoc is a document of besideSchema, top to bottom, with nothing
// in it yet.
func besideDoc(t *testing.T) *gw.Document {
	t.Helper()
	d, err := makeDoc(besideSchema(), gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	d.SetFlow(gw.TopToBottom)
	return d
}

func layOut(t *testing.T, d *gw.Document, notes []Annotation) {
	t.Helper()
	if _, err := layout.New(d.Caps()).Run(d, layout.Options{All: true, VertexNotes: NoteRunes(nil, notes)}); err != nil {
		t.Fatal(err)
	}
}

// throughTexts is how many of the texts drawn beside vertex v, its name
// with its keyword, and its annotation note, edge e passes through as
// drawn.
func throughTexts(d *gw.Document, e gw.EdgeIndex, v gw.VertexIndex, note string) int {
	if !d.LabelBeside(v) {
		return 0
	}
	n := 0
	w := wayOf(d, e)
	name, named := nameBox(d, v, note != "")
	noted, ok := vertexNoteBox(d, v, note)
	prev := w.a
	in := [2]bool{}
	const steps = 240 // legs, short beside a curve drawn here
	for k := 1; k <= steps; k++ {
		q := along(w.f, w.route, w.a, w.through, w.b, float64(k)/steps)
		in[0] = in[0] || named && segmentMeets(prev, q, name)
		in[1] = in[1] || ok && segmentMeets(prev, q, noted)
		prev = q
	}
	for _, hit := range in {
		if hit {
			n++
		}
	}
	return n
}

// eventAbove is an event or a gate, of kind, named name, with a straight
// line to each of n boxes in the next layer, laid out top to bottom.
func eventAbove(t *testing.T, kind gw.KindIndex, name string, n int, notes []Annotation) *gw.Document {
	t.Helper()
	d := besideDoc(t)
	apply(t, d, gw.Command{Op: gw.AddVertex, Kind: kind, Text: name})
	for k := range n {
		apply(t, d, gw.Command{Op: gw.AddVertex, Text: "box " + strconv.Itoa(k)})
		apply(t, d, gw.Command{Op: gw.AddEdge, From: 0, To: gw.VertexIndex(k + 1), FromPort: gw.None, ToPort: gw.None}) //nolint:gosec // a few
	}
	layOut(t, d, notes)
	return d
}

// TestLeavesClearOfTexts: top to bottom, a line to a box down and to the
// right of a shape with its name beside it leaves the shape at its foot,
// past the name and the annotation under it; while the line straight
// down, and those down and to the left, leave it where the line to its
// middle meets its outline, with no bends there, as they did.
func TestLeavesClearOfTexts(t *testing.T) {
	const note = "2.64 a year"
	d := eventAbove(t, 1, "fault check", 7, nil)
	v := d.Vertex(0)
	foot := gw.Point{X: v.Pos().X, Y: v.Pos().Y + v.Size().H/2}
	through := 0
	for k := range d.EdgeSlots() {
		e := gw.EdgeIndex(k) //nolint:gosec // a few
		to := d.Vertex(d.Edge(e).To()).Pos()
		w := wayOf(d, e)
		if n := throughTexts(d, e, 0, note); n != 0 {
			t.Errorf("the line to %v passes through %d of the texts", to, n)
		}
		want := vertexClip(d, v, to)
		if name, _ := nameBox(d, 0, true); segmentMeets(want, to, name) {
			through++
			want = foot
		} else if noted, _ := vertexNoteBox(d, 0, note); segmentMeets(want, to, noted) {
			through++
			want = foot
		}
		if bends := d.Edge(e).Bends(); bends.Len() > 0 && bends.At(0).Y < d.Vertex(1).Pos().Y-40 {
			t.Errorf("the line to %v has bends %v by the shape, want none", to, bends)
		}
		if w.a != want && w.through.Len() == 0 {
			t.Errorf("the line to %v leaves at %v, want %v", to, w.a, want)
		}
	}
	if through == 0 {
		t.Error("no line toward the shape's middle passes through its texts, which this test is for")
	}
}

// TestRunsPastHighTexts: a line to the far right of a shape whose texts
// are higher than it is runs straight down past them first; to the
// left it has no such run.
func TestRunsPastHighTexts(t *testing.T) {
	d := eventAbove(t, 2, "a gate\nof three\nlines", 7, nil)
	v := d.Vertex(0)
	for k := range d.EdgeSlots() {
		e := gw.EdgeIndex(k) //nolint:gosec // a few
		to := d.Vertex(d.Edge(e).To()).Pos()
		if n := throughTexts(d, e, 0, "2.64 a year"); n != 0 {
			t.Errorf("the line to %v passes through %d of the texts", to, n)
		}
		bends := d.Edge(e).Bends()
		switch {
		case to.X <= v.Pos().X && bends.Len() > 0 && bends.At(0).X != to.X:
			t.Errorf("the line to %v, not to the right, has bends %v by the shape", to, bends)
		case k == d.EdgeSlots()-1 && (bends.Len() < 2 || bends.At(0).X != v.Pos().X || bends.At(1).X != v.Pos().X || bends.At(1).Y < v.Pos().Y+d.LabelBesideHeight(0)/2):
			t.Errorf("the line to %v has bends %v, want a run down past the texts, %v high", to, bends, d.LabelBesideHeight(0))
		}
	}
}

// TestLeftToRightLeavesAsBefore: left to right, where the name is under
// the shape, a line leaves where the line to its middle meets the
// outline.
func TestLeftToRightLeavesAsBefore(t *testing.T) {
	d := eventAbove(t, 1, "fault check", 5, nil)
	d.SetFlow(gw.LeftToRight)
	layOut(t, d, nil)
	was := places(d)
	for k := range d.EdgeSlots() {
		e := gw.EdgeIndex(k) //nolint:gosec // a few
		w := wayOf(d, e)
		to := d.Vertex(d.Edge(e).To()).Pos()
		if w.through.Len() > 0 {
			to = w.through.At(0)
		}
		if want := vertexClip(d, d.Vertex(0), to); w.a != want {
			t.Errorf("edge %d leaves at %v, want %v", k, w.a, want)
		}
	}
	layOut(t, d, []Annotation{{Text: "an annotation much longer than the name"}})
	if got := places(d); got != was {
		t.Errorf("laid out with an annotation\n%s\nwithout\n%s", got, was)
	}
}

// TestRoomForAnnotation: top to bottom, a vertex next in its layer after
// one with its name beside it stands clear of an annotation wider than
// the name that the layout is told of; without one, and with one no
// wider than the name, it stands where the name's room puts it.
func TestRoomForAnnotation(t *testing.T) {
	two := func(notes []Annotation) *gw.Document {
		d := besideDoc(t)
		apply(t, d, gw.Command{Op: gw.AddVertex, Kind: 1, Text: "an event"})
		apply(t, d, gw.Command{Op: gw.AddVertex, Kind: 1, Text: "another"})
		layOut(t, d, notes)
		return d
	}
	const long = "2.64 a year, or 0.007 a day"
	d := two([]Annotation{{Text: long}})
	note, ok := vertexNoteBox(d, 0, long)
	if next := vertexBox(d.Vertex(1)); !ok || note.X+note.W > next.X || next.X > note.X+note.W+32 {
		t.Errorf("the annotation %+v, the next event %+v, want it clear and the gap on", note, next)
	}
	plain := places(two(nil))
	if got := places(two([]Annotation{{Text: "2.64"}})); got != plain {
		t.Errorf("an annotation shorter than the name: laid out %s, without %s", got, plain)
	}
	if places(d) == plain {
		t.Error("the long annotation was given no room")
	}
}

// besideGraph is a random graph of besideSchema of up to a dozen
// vertices, half its lines labelled; with zones, some of it in containers;
// and with high, some of its names of three lines or with a keyword.
func besideGraph(t *testing.T, seed uint64, zones int, high bool) *gw.Document {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 7)) //nolint:gosec // the same graphs each time
	d := besideDoc(t)
	kinds := 2
	if high {
		kinds = 3
	}
	n := 3 + r.IntN(9)
	for i := range n + zones {
		c := gw.Command{Op: gw.AddVertex, Kind: gw.KindIndex(r.IntN(kinds)), Text: "event " + strconv.Itoa(i)} //nolint:gosec // a few
		if i < zones {
			c.Kind = 3
		}
		if high && r.IntN(3) == 0 {
			c.Text += "\nsecond line\nthird"
		}
		apply(t, d, c)
		if i >= zones && zones > 0 && r.IntN(2) == 0 {
			apply(t, d, gw.Command{Op: gw.SetParent, Vertex: gw.VertexIndex(i), To: gw.VertexIndex(r.IntN(zones))}) //nolint:gosec // a few
		}
	}
	for range n + r.IntN(n) {
		a, b, text := gw.VertexIndex(r.IntN(n+zones)), gw.VertexIndex(r.IntN(n+zones)), "" //nolint:gosec // a few
		if r.IntN(2) == 0 {
			text = "a label of some length"[:3+r.IntN(19)]
		}
		if a != b {
			apply(t, d, gw.Command{Op: gw.AddEdge, Kind: gw.KindIndex(r.IntN(3)), From: a, To: b, FromPort: gw.None, ToPort: gw.None, Text: text}) //nolint:gosec // a few
		}
	}
	return d
}

// TestRoutesClearOfOwnTexts: in random graphs laid out top to bottom, no
// line passes through the texts beside the vertex it leaves or arrives
// at, whatever its route, how many layers it crosses, or whether its
// ends share a layer; but a curved or an orthogonal one in a lane, which
// is drawn through its lane's point, may pass texts higher than their
// shape. With containers and texts no higher than their shapes, none
// does between two layers, in or out of a container; with higher ones a
// few do, whose way on from the end is found only once the other end's
// way into its container is.
func TestRoutesClearOfOwnTexts(t *testing.T) {
	const parts, graphs = 6, 300
	for _, c := range []struct {
		name  string
		zones int
		high  bool
		ends  int // the least checked in a part
		most  int // the most that may pass through a text in a part
	}{{"high texts", 0, true, 500, 0}, {"containers", 2, false, 250, 0}, {"containers, high texts", 2, true, 250, 1}} {
		for part := range uint64(parts) {
			t.Run(c.name+" "+strconv.FormatUint(part, 10), func(t *testing.T) {
				t.Parallel()
				seen, through := 0, 0
				for seed := part; seed < graphs; seed += parts {
					d := besideGraph(t, seed, c.zones, c.high)
					layOut(t, d, slices.Repeat([]Annotation{{Text: besideNote}}, d.VertexSlots()))
					for k := range d.EdgeSlots() {
						e := gw.EdgeIndex(k) //nolint:gosec // a few
						if !ownTextsKept(d, e) {
							continue
						}
						seen += 2
						if n := throughTexts(d, e, d.Edge(e).From(), besideNote) + throughTexts(d, e, d.Edge(e).To(), besideNote); n > 0 {
							through++
							t.Logf("graph %d: edge %d from %v to %v passes through %d texts", seed, k, d.Vertex(d.Edge(e).From()).Pos(), d.Vertex(d.Edge(e).To()).Pos(), n)
						}
					}
				}
				if seen < c.ends {
					t.Errorf("%d ends checked, want %d", seen, c.ends)
				}
				if through > c.most {
					t.Errorf("%d edges pass through texts beside their ends, want at most %d", through, c.most)
				}
			})
		}
	}
}

const besideNote = "123.45 a year, or so"

// ownTextsKept reports whether edge e is one that a layout keeps off the
// texts beside its ends: not a curved or an orthogonal one in a lane, one
// between a container and what it holds, or one between two containers'
// members that stand level.
func ownTextsKept(d *gw.Document, e gw.EdgeIndex) bool {
	from, to := d.Vertex(d.Edge(e).From()), d.Vertex(d.Edge(e).To())
	_, lanes := d.Parallel(e)
	level := from.Parent() != to.Parent() && math.Abs(from.Pos().Y-to.Pos().Y) < (from.Size().H+to.Size().H)/2
	return (lanes < 2 || d.Route(e) == gw.Straight) && d.Enclosing(d.Edge(e).From(), d.Edge(e).To()) == 0 && !level
}

// TestCurvesRunLevelPastTexts: a curve that runs straight down or up past
// the texts of a vertex where others end too runs level with where it is
// drawn along the vertex's side, not with the side's middle: one curve of
// each of three of the graphs, at the vertex it leaves or arrives at.
func TestCurvesRunLevelPastTexts(t *testing.T) {
	for _, c := range []struct {
		seed uint64
		e    gw.EdgeIndex
		to   bool
	}{{0, 6, false}, {138, 3, true}, {140, 1, false}} {
		d := besideGraph(t, c.seed, 0, true)
		layOut(t, d, slices.Repeat([]Annotation{{Text: besideNote}}, d.VertexSlots()))
		w := wayOf(d, c.e)
		n := w.through.Len()
		if d.Route(c.e) != gw.Curve || n < 2 {
			t.Fatalf("graph %d: edge %d has %d bends, want a curve with a run", c.seed, c.e, n)
		}
		v, at, p, q := d.Edge(c.e).From(), w.a, w.through.At(0), w.through.At(1)
		if c.to {
			v, at, p, q = d.Edge(c.e).To(), w.b, w.through.At(n-1), w.through.At(n-2)
		}
		if at.X == d.Vertex(v).Pos().X || math.Abs(p.X-at.X) > 0.01 || math.Abs(q.X-at.X) > 0.01 {
			t.Errorf("graph %d: edge %d is drawn at %v on vertex %d at %v, and runs from %v to %v", c.seed, c.e, at, v, d.Vertex(v).Pos(), p, q)
		}
	}
}
