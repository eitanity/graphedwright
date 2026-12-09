package graphedwright_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
)

// box is a vertex's sides.
type box struct{ x0, y0, x1, y1 float64 }

func boxOf(d *gw.Document, v gw.VertexIndex) box {
	p, s := d.Vertex(v).Pos(), d.Vertex(v).Size()
	return box{p.X - s.W/2, p.Y - s.H/2, p.X + s.W/2, p.Y + s.H/2}
}

// apart reports whether two vertices' boxes lie at least gap apart one
// way or the other.
func apart(d *gw.Document, a, b gw.VertexIndex, gap float64) bool {
	p, q := boxOf(d, a), boxOf(d, b)
	return q.x0-p.x1 >= gap || p.x0-q.x1 >= gap || q.y0-p.y1 >= gap || p.y0-q.y1 >= gap
}

// roomDoc is zone z holding boxes a and b, folded, in the flow given,
// with box r past it along the flow and box u past it across, each 40
// from it and facing it, and box f past it along the flow but clear of
// where it opens. near puts r and u that close, or far clear of it too.
func roomDoc(t *testing.T, f gw.Flow, near bool) (d *gw.Document, z, r, u, far gw.VertexIndex) {
	t.Helper()
	d = containerDoc(t)
	d.SetFlow(f)
	a := at(t, d, cBox, "a", 0, 0)
	b := at(t, d, cBox, "b", 300, 200)
	z = at(t, d, cZone, "z", 0, 0)
	for _, v := range []gw.VertexIndex{a, b} {
		apply(t, d, gw.Command{Op: gw.SetParent, Vertex: v, To: z})
	}
	apply(t, d, gw.Command{Op: gw.Fold, Vertex: z})
	fz := boxOf(d, z)
	off := 40.0
	if !near {
		off = 600
	}
	// along and across in the flow's own axes
	pt := func(along, across float64) gw.Point {
		if f == gw.TopToBottom {
			return gw.Point{X: across, Y: along}
		}
		return gw.Point{X: along, Y: across}
	}
	a0, a1, c0, c1 := fz.x0, fz.x1, fz.y0, fz.y1
	if f == gw.TopToBottom {
		a0, a1, c0, c1 = fz.y0, fz.y1, fz.x0, fz.x1
	}
	r = at(t, d, cBox, "r", 0, 0)
	u = at(t, d, cBox, "u", 0, 0)
	far = at(t, d, cBox, "f", 0, 0)
	half := 20.0 // a box is 40 by 20: half its length either way is at most 20
	apply(t, d, gw.Command{Op: gw.Move, Vertex: r, Pos: pt(a1+off+half, (c0+c1)/2)})
	apply(t, d, gw.Command{Op: gw.Move, Vertex: u, Pos: pt((a0+a1)/2, c1+off+half)})
	apply(t, d, gw.Command{Op: gw.Move, Vertex: far, Pos: pt(a1+off+half, c1+2000)})
	_ = a0
	return d, z, r, u, far
}

// alongOf is a vertex's position along the flow and across it.
func alongOf(d *gw.Document, v gw.VertexIndex) (along, across float64) {
	p := d.Vertex(v).Pos()
	if d.Flow() == gw.TopToBottom {
		return p.Y, p.X
	}
	return p.X, p.Y
}

// TestUnfoldMakesRoom: opening a container moves what it would come
// within RoomGap of out of its way, what lies past it along the flow on
// along the flow and what lies past it across the flow on across it,
// keeping their order; one Undo puts back the fold and the moves, Redo
// does both again, and Fold moves them back where they were; in either
// flow.
func TestUnfoldMakesRoom(t *testing.T) {
	for _, f := range []gw.Flow{gw.LeftToRight, gw.TopToBottom} {
		d, z, r, u, far := roomDoc(t, f, true)
		folded := snapshot(d)
		ra, rc := alongOf(d, r)
		ua, uc := alongOf(d, u)
		fa, fc := alongOf(d, far)
		apply(t, d, gw.Command{Op: gw.Unfold, Vertex: z})
		opened := snapshot(d)
		for _, v := range []gw.VertexIndex{r, u} {
			if !apart(d, z, v, gw.RoomGap) {
				t.Errorf("flow %d: z opened at %v, %s at %v within %d", f, boxOf(d, z), d.Vertex(v).ID(), boxOf(d, v), gw.RoomGap)
			}
		}
		ra2, rc2 := alongOf(d, r)
		ua2, uc2 := alongOf(d, u)
		fa2, fc2 := alongOf(d, far)
		if ra2 <= ra || rc2 != rc || ua2 != ua || uc2 <= uc || fa2-fa != ra2-ra || fc2 != fc {
			t.Errorf("flow %d: r %v,%v to %v,%v; u %v,%v to %v,%v; f %v,%v to %v,%v", f, ra, rc, ra2, rc2, ua, uc, ua2, uc2, fa, fc, fa2, fc2)
		}
		if _, ok := d.Undo(); !ok || snapshot(d) != folded {
			t.Errorf("flow %d: one undo:\n%s\nwant\n%s", f, snapshot(d), folded)
		}
		if _, ok := d.Redo(); !ok || snapshot(d) != opened {
			t.Errorf("flow %d: redo:\n%s\nwant\n%s", f, snapshot(d), opened)
		}
		apply(t, d, gw.Command{Op: gw.Fold, Vertex: z})
		if got := snapshot(d); got != folded {
			t.Errorf("flow %d: folded again:\n%s\nwant\n%s", f, got, folded)
		}
		d.Undo()
		if snapshot(d) != opened {
			t.Errorf("flow %d: the fold undone:\n%s\nwant\n%s", f, snapshot(d), opened)
		}
		apply(t, d, gw.Command{Op: gw.Fold, Vertex: z})
		if snapshot(d) != folded {
			t.Errorf("flow %d: folded after the undo:\n%s\nwant\n%s", f, snapshot(d), folded)
		}
	}
}

// TestUnfoldWithRoom: a container opened where it has room moves
// nothing else, nor does folding it again.
func TestUnfoldWithRoom(t *testing.T) {
	for _, f := range []gw.Flow{gw.LeftToRight, gw.TopToBottom} {
		d, z, r, u, far := roomDoc(t, f, false)
		was := map[gw.VertexIndex]gw.Point{}
		for _, v := range []gw.VertexIndex{r, u, far} {
			was[v] = d.Vertex(v).Pos()
		}
		apply(t, d, gw.Command{Op: gw.Unfold, Vertex: z})
		apply(t, d, gw.Command{Op: gw.Fold, Vertex: z})
		apply(t, d, gw.Command{Op: gw.Unfold, Vertex: z})
		for v, p := range was {
			if d.Vertex(v).Pos() != p {
				t.Errorf("flow %d: %s moved from %v to %v", f, d.Vertex(v).ID(), p, d.Vertex(v).Pos())
			}
		}
	}
}

// TestUnfoldBringsMembers: a folded container placed without what it
// holds, as a layout places it, opens where it stands, its top left
// corner kept, with what it holds brought along.
func TestUnfoldBringsMembers(t *testing.T) {
	d, z, _, _, _ := roomDoc(t, gw.LeftToRight, false)
	if !d.Place(z, gw.Point{X: -3000, Y: -2000}, true) {
		t.Fatal("place")
	}
	fz := boxOf(d, z)
	apply(t, d, gw.Command{Op: gw.Unfold, Vertex: z})
	if oz := boxOf(d, z); oz.x0 != fz.x0 || oz.y0 != fz.y0 || oz.x1 <= fz.x1 {
		t.Errorf("z folded at %v opened at %v", fz, oz)
	}
}

// TestUnfoldNestedRoom: a container that grows the one holding it makes
// room at both levels, and folding it gives both back.
func TestUnfoldNestedRoom(t *testing.T) {
	d, z, _, _, _ := roomDoc(t, gw.LeftToRight, false)
	o := at(t, d, cZone, "o", 0, 0)
	apply(t, d, gw.Command{Op: gw.SetParent, Vertex: z, To: o})
	ob := boxOf(d, o)
	x := at(t, d, cBox, "x", ob.x1+40+20, (ob.y0+ob.y1)/2)
	before := snapshot(d)
	apply(t, d, gw.Command{Op: gw.Unfold, Vertex: z})
	if boxOf(d, o).x1 <= ob.x1 {
		t.Fatalf("o did not grow: %v, was %v", boxOf(d, o), ob)
	}
	if !apart(d, o, x, gw.RoomGap) {
		t.Errorf("o grown to %v, x at %v within %d", boxOf(d, o), boxOf(d, x), gw.RoomGap)
	}
	apply(t, d, gw.Command{Op: gw.Fold, Vertex: z})
	if got := snapshot(d); got != before {
		t.Errorf("folded again:\n%s\nwant\n%s", got, before)
	}
}
