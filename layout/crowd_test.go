package layout_test

import (
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/layout"
)

// The kinds the crowded gaps are tested with: a small box, as a split
// or a source has, and boxes as wide and tall as steps that list what
// they hold.
const (
	crowdDot gw.KindIndex = iota
	crowdStep
	crowdWide
	crowdTall
)

// crowdTarget is a box a fan runs to, and the label of the edge to it.
type crowdTarget struct {
	kind gw.KindIndex
	text string
}

// crowdFan lays out, left to right, a small box with an edge of the
// route to each target, in order down the next layer; and returns the
// document, and the room between the two layers' bands.
func crowdFan(t *testing.T, route gw.Route, targets ...crowdTarget) (*gw.Document, float64) {
	t.Helper()
	sizes := [...]gw.Size{crowdDot: {W: 44, H: 44}, crowdStep: {W: 170, H: 44}, crowdWide: {W: 261, H: 74}, crowdTall: {W: 268, H: 116}}
	s := gw.Schema{EdgeKinds: []gw.EdgeKind{{Name: "way", Route: route}}}
	for k, size := range sizes {
		s.VertexKinds = append(s.VertexKinds, gw.VertexKind{Name: "box" + string(rune('a'+k)), Shape: gw.Rect, Size: size})
	}
	d, err := makeDoc(s, gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: crowdDot}); err != nil {
		t.Fatal(err)
	}
	wide := 0.0
	for k, c := range targets {
		if _, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: c.kind}); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Apply(gw.Command{Op: gw.AddEdge, From: 0, To: gw.VertexIndex(k + 1), FromPort: gw.None, ToPort: gw.None, Text: c.text}); err != nil { //nolint:gosec // a few
			t.Fatal(err)
		}
		wide = max(wide, sizes[c.kind].W)
	}
	if _, err := layout.New(d.Caps()).Run(d, layout.Options{All: true}); err != nil {
		t.Fatal(err)
	}
	return d, d.Vertex(1).Pos().X - d.Vertex(0).Pos().X - sizes[crowdDot].W/2 - wide/2
}

// TestCrowdRoom: left to right, the gap that the labelled edges of a
// fan cross, each climbing past another's label, has the room of the
// widest label and at most one climb, 64, more, to the grid, not twice
// the label's: two labelled edges, straight or curved, that climb
// apart; and a straight fan with the label on the level edge between
// two that climb far.
func TestCrowdRoom(t *testing.T) {
	long, short := strings.Repeat("m", 48), strings.Repeat("m", 46)
	room := float64(len(long)*7 + 16)
	for _, c := range []struct {
		name    string
		route   gw.Route
		targets []crowdTarget
	}{
		{"two straight", gw.Straight, []crowdTarget{{crowdStep, long}, {crowdStep, short}}},
		{"two curved", gw.Curve, []crowdTarget{{crowdStep, long}, {crowdStep, short}}},
		{"between two far", gw.Straight, []crowdTarget{{crowdTall, ""}, {crowdStep, long}, {crowdTall, ""}}},
	} {
		if _, gap := crowdFan(t, c.route, c.targets...); gap < room || gap > room+64+2*8 {
			t.Errorf("%s: the gap has room %v, want the label's %v and at most a climb more, to the grid", c.name, gap, room)
		}
	}
}

// TestCrowdRoomNear: a label on the level edge of a straight fan whose
// others climb to boxes just above and below it needs more of the gap
// clear of them than its own room, and has it, in less than twice that:
// beside two boxes as small as its own; and, in less than half as much
// again, as a step's outcomes with their holding times are, between a
// small box and a tall one whose edge is labelled too.
func TestCrowdRoomNear(t *testing.T) {
	long, short := strings.Repeat("m", 48), strings.Repeat("m", 46)
	room := float64(len(long)*7 + 16)
	for _, c := range []struct {
		name    string
		most    float64
		targets []crowdTarget
	}{
		{"small boxes", 2, []crowdTarget{{crowdStep, ""}, {crowdStep, long}, {crowdStep, ""}}},
		{"outcomes", 1.5, []crowdTarget{{crowdStep, ""}, {crowdWide, long}, {crowdTall, short}}},
	} {
		if _, gap := crowdFan(t, gw.Straight, c.targets...); gap <= room || gap >= c.most*room {
			t.Errorf("%s: the gap has room %v, want more than the label's %v and less than %v times it", c.name, gap, room, c.most)
		}
	}
}

// TestCrowdRoomTwice: the gap keeps twice the label's room where no
// place is looked for: an orthogonal fan, whose label is on its last
// leg; a fan of more edges beside the label than are sketched; and a
// level with a placed vertex.
func TestCrowdRoomTwice(t *testing.T) {
	text := strings.Repeat("m", 48)
	room := float64(len(text)*7 + 16)
	fan := []crowdTarget{{crowdStep, ""}, {crowdStep, text}, {crowdStep, ""}}
	if _, gap := crowdFan(t, gw.Orthogonal, fan...); gap < 2*room {
		t.Errorf("orthogonal: the gap has room %v, want twice the label's %v", gap, room)
	}
	many := make([]crowdTarget, 19)
	for k := range many {
		many[k] = crowdTarget{kind: crowdDot}
	}
	many[9].text = text
	if _, gap := crowdFan(t, gw.Straight, many...); gap < 2*room {
		t.Errorf("19 edges: the gap has room %v, want twice the label's %v", gap, room)
	}
	d, before := crowdFan(t, gw.Straight, append(fan, crowdTarget{crowdStep, ""})...)
	if before >= 2*room {
		t.Fatalf("no vertex placed: the gap has room %v, want less than twice the label's %v", before, room)
	}
	if _, err := d.Apply(gw.Command{Op: gw.Move, Vertex: 4, Pos: d.Vertex(4).Pos()}); err != nil {
		t.Fatal(err)
	}
	if _, err := layout.New(d.Caps()).Run(d, layout.Options{}); err != nil {
		t.Fatal(err)
	}
	if gap := d.Vertex(2).Pos().X - d.Vertex(0).Pos().X - 22 - 85; gap < 2*room {
		t.Errorf("a vertex placed: the gap has room %v, want twice the label's %v", gap, room)
	}
}
