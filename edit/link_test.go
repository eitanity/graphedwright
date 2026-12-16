package edit_test

import (
	"errors"
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
)

// liveEdges counts the document's live edges.
func liveEdges(d *gw.Document) int {
	n := 0
	for i := range d.EdgeSlots() {
		if d.Edge(gw.EdgeIndex(i)).Live() { //nolint:gosec // bounded by the capacity
			n++
		}
	}
	return n
}

// TestLink: with a selected alone, Ctrl+Enter starts an edge from its
// first port to the first end after it the schema lets it join, b's in
// port, ringed and reached by the ghost; Tab steps through the ends, b's
// out port, then c, which has none, and round to b's in port again, and
// Shift+Tab back; an arrow moves the start to a's out port; Enter adds the
// edge, of the kind that joins them, and the selection stays. One undo
// takes it back.
func TestLink(t *testing.T) {
	d, e := fixture(t, gw.Caps{})
	send(t, e, key("Tab", 0), key("Tab", 0), key("Enter", edit.Ctrl))
	if e.State() != edit.Linking {
		t.Fatalf("state %s, want Linking", e.State())
	}
	end := func(want string) {
		t.Helper()
		v, ok := e.Target()
		from, to, ghost := e.Ghost()
		if !ok || string(d.Vertex(v).ID()) != want[:1] || !ghost {
			t.Fatalf("target %d %v ghost %v, want %s", v, ok, ghost, want)
		}
		port := gw.PortIndex(gw.None)
		if len(want) > 1 {
			port = gw.PortIndex(want[1] - '0')
		}
		if p := e.Document().Vertex(v).Pos(); port == gw.None && to != p {
			t.Errorf("ghost to %v, want %s's centre %v", to, want, p)
		}
		if port != gw.None && to.X != p0(d, v, port) {
			t.Errorf("ghost to %v, want %s's port %d", to, want, port)
		}
		if from.X != 160 {
			t.Errorf("ghost from %v, want a's in port", from)
		}
	}
	end("b0")
	for _, step := range []struct {
		k    string
		m    edit.Modifiers
		want string
	}{{"Tab", 0, "b1"}, {"Tab", 0, "c"}, {"Tab", 0, "b0"}, {"Tab", edit.Shift, "c"}, {"Tab", edit.Shift, "b1"}, {"Tab", edit.Shift, "b0"}} {
		send(t, e, key(step.k, step.m))
		end(step.want)
	}
	send(t, e, key("ArrowRight", 0))
	if from, _, _ := e.Ghost(); from.X != 280 {
		t.Errorf("ghost from %v after an arrow, want a's out port", from)
	}
	before := liveEdges(d)
	ch, err := e.Handle(key("Enter", 0))
	if err != nil || e.State() != edit.Idle || len(ch.Edges) != 1 || liveEdges(d) != before+1 {
		t.Fatalf("enter: %v, state %s, change %+v, %d edges", err, e.State(), ch, liveEdges(d))
	}
	x := d.Edge(ch.Edges[0])
	if string(d.Vertex(x.From()).ID()) != "a" || string(d.Vertex(x.To()).ID()) != "b" || x.FromPort() != 1 || x.ToPort() != 0 || x.Kind() != eOutcome {
		t.Errorf("edge %s.%d to %s.%d of kind %d", d.Vertex(x.From()).ID(), x.FromPort(), d.Vertex(x.To()).ID(), x.ToPort(), x.Kind())
	}
	if v, _ := selected(e); ids(d, v) != "a" {
		t.Errorf("selected %q after the link, want a", ids(d, v))
	}
	if _, ok := e.Target(); ok {
		t.Error("a target after the link")
	}
	send(t, e, key("z", edit.Ctrl))
	if liveEdges(d) != before {
		t.Errorf("%d edges after one undo, want %d", liveEdges(d), before)
	}
}

// p0 is the x of a vertex's port.
func p0(d *gw.Document, v gw.VertexIndex, p gw.PortIndex) float64 {
	if p == 0 {
		return d.Vertex(v).Pos().X - 60
	}
	return d.Vertex(v).Pos().X + 60
}

// TestLinkRefused: Escape drops a link and a press ends it, adding
// nothing; a vertex no edge can leave is refused at once, as is a link in
// view mode; two selected start nothing; an edge the document refuses,
// from a full port, is refused as a drag's is, back to Idle; and a drag
// from a port, the control, still connects.
func TestLinkRefused(t *testing.T) {
	d, e := fixture(t, gw.Caps{})
	before := liveEdges(d)
	send(t, e, key("Tab", 0), key("Tab", 0), key("Enter", edit.Ctrl), key("Escape", 0))
	if e.State() != edit.Idle || liveEdges(d) != before {
		t.Errorf("escape: state %s, %d edges", e.State(), liveEdges(d))
	}
	send(t, e, key("Enter", edit.Ctrl), down(10, 190, 0), up(10, 190))
	if e.State() != edit.Idle || liveEdges(d) != before {
		t.Errorf("a press: state %s, %d edges", e.State(), liveEdges(d))
	}
	// c, a leaf, starts no edge.
	send(t, e, key("Tab", 0), key("Tab", 0), key("Tab", 0), key("Tab", 0))
	if _, err := e.Handle(key("Enter", edit.Ctrl)); !errors.Is(err, edit.ErrNoEdgeKind) || e.State() != edit.Idle {
		t.Errorf("from a leaf: %v, state %s", err, e.State())
	}
	send(t, e, down(10, 10, 0), move(300, 150), up(300, 150), key("Enter", edit.Ctrl))
	if e.State() != edit.Idle {
		t.Errorf("two selected: state %s", e.State())
	}
	// a's out port takes two edges: two to b fill it, and a third is refused.
	send(t, e, down(10, 190, 0), up(10, 190), key("Tab", 0), key("Tab", 0))
	for i := range 3 {
		_, err := e.Handle(key("Enter", edit.Ctrl))
		if err == nil {
			_, err = e.Handle(key("ArrowRight", 0))
		}
		if err == nil {
			_, err = e.Handle(key("Enter", 0))
		}
		if (err != nil) != (i == 2) || e.State() != edit.Idle {
			t.Errorf("link %d: %v, state %s", i, err, e.State())
		}
	}
	if liveEdges(d) != before+2 {
		t.Errorf("%d edges, want %d", liveEdges(d), before+2)
	}
	e.SetMode(edit.View)
	if _, err := e.Handle(key("Enter", edit.Ctrl)); !errors.Is(err, edit.ErrView) {
		t.Errorf("view mode: %v", err)
	}
	e.SetMode(edit.Edit)
	// The control: a drag from b's out port to c.
	send(t, e, down(480, 100, 0), move(620, 100), up(620, 100))
	if liveEdges(d) != before+3 {
		t.Errorf("a drag: %d edges, want %d", liveEdges(d), before+3)
	}
}

// TestLinkAllocates: starting a link, stepping through its ends and
// ports and dropping it allocates nothing.
func TestLinkAllocates(t *testing.T) {
	_, e := fixture(t, gw.Caps{})
	send(t, e, key("Tab", 0), key("Tab", 0))
	evs := []edit.Event{key("Enter", edit.Ctrl), key("Tab", 0), key("Tab", edit.Shift), key("ArrowRight", 0), key("Escape", 0)}
	if n := testing.AllocsPerRun(50, func() {
		for _, ev := range evs {
			_, _ = e.Handle(ev)
		}
	}); n > 0 {
		t.Errorf("a link allocates %v", n)
	}
}
