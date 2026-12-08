package svg

import (
	"math"
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
)

// TestUsable: a viewport is drawn when its corner is within MaxCoord of
// the origin, either way on either axis, and its width and height are
// positive and at most MaxCoord; any other gives way to the drawing's
// bounds.
func TestUsable(t *testing.T) {
	const m = gw.MaxCoord
	for _, c := range []struct {
		v    gw.Viewport
		want bool
	}{
		{gw.Viewport{X: 0, Y: 0, W: 100, H: 50}, true},
		{gw.Viewport{X: -m, Y: m, W: m, H: m}, true},
		{gw.Viewport{X: m, Y: -m, W: 1, H: 1}, true},
		{gw.Viewport{X: -m * 2, Y: 0, W: 1, H: 1}, false},
		{gw.Viewport{X: m * 2, Y: 0, W: 1, H: 1}, false},
		{gw.Viewport{X: 0, Y: -m * 2, W: 1, H: 1}, false},
		{gw.Viewport{X: 0, Y: m * 2, W: 1, H: 1}, false},
		{gw.Viewport{X: math.NaN(), Y: 0, W: 1, H: 1}, false},
		{gw.Viewport{X: 0, Y: 0, W: 0, H: 1}, false},
		{gw.Viewport{X: 0, Y: 0, W: 1, H: 0}, false},
		{gw.Viewport{X: 0, Y: 0, W: m * 2, H: 1}, false},
		{gw.Viewport{X: 0, Y: 0, W: 1, H: m * 2}, false},
		{gw.Viewport{}, false},
	} {
		if got := usable(c.v); got != c.want {
			t.Errorf("%+v: usable %v, want %v", c.v, got, c.want)
		}
	}
}

// oneBox is a document of one 120 by 40 box at (100, 50), and its view.
func oneBox(t *testing.T, view gw.Viewport) *gw.Document {
	t.Helper()
	d, err := makeDoc(gw.Schema{VertexKinds: []gw.VertexKind{{Name: "box", Size: gw.Size{W: 120, H: 40}}}}, gw.Caps{Vertices: 8, Edges: 8})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Apply(gw.Command{Op: gw.AddVertex, Pos: gw.Point{X: 100, Y: 50}}); err != nil {
		t.Fatal(err)
	}
	d.SetView(view)
	return d
}

// TestFitView: a drawing smaller than the element both ways is shown at
// its size, a view the element's size centred on its bounds; one wider
// or taller than the element is its bounds, scaled down to it; an
// unknown size is the bounds.
func TestFitView(t *testing.T) {
	d := oneBox(t, gw.Viewport{})
	b := bounds(d)
	if b != (gw.Viewport{X: 16, Y: 6, W: 168, H: 88}) {
		t.Fatalf("bounds %+v", b)
	}
	for _, c := range []struct {
		w, h float64
		want gw.Viewport
	}{
		{793, 342, gw.Viewport{X: 100 - 793.0/2, Y: 50 - 342.0/2, W: 793, H: 342}},
		{168, 88, b},       // exactly its size: a unit to a pixel
		{160, 342, b},      // narrower than the drawing
		{793, 80, b},       // lower than the drawing
		{0, 342, b},        // unknown
		{793, -1, b},       // unknown
		{math.NaN(), 1, b}, // unknown
		{math.Inf(1), math.Inf(1), b},
	} {
		got := FitView(d, c.w, c.h)
		if got != c.want {
			t.Errorf("%g by %g: %+v, want %+v", c.w, c.h, got, c.want)
		}
		// The scale the browser draws it at, a viewBox met in the
		// element, is never above a unit to a pixel.
		if c.w > 0 && c.h > 0 && !math.IsInf(c.w, 0) {
			if s := math.Min(c.w/got.W, c.h/got.H); s > 1 {
				t.Errorf("%g by %g: scale %g", c.w, c.h, s)
			}
		}
	}
}

// TestRenderEmptyViewSize: a document rendered without a usable view is
// drawn at its own size, its width and height its bounds' in pixels;
// one with a view carries none, and fills what it is shown in.
func TestRenderEmptyViewSize(t *testing.T) {
	var b strings.Builder
	if err := New().Render(oneBox(t, gw.Viewport{}), Options{}, &b); err != nil {
		t.Fatal(err)
	}
	if want := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="16 6 168 88" width="168" height="88" class="graphedwright"`; !strings.HasPrefix(b.String(), want) {
		t.Errorf("empty view: %.120s", b.String())
	}
	b.Reset()
	if err := New().Render(oneBox(t, gw.Viewport{W: 800, H: 400}), Options{}, &b); err != nil {
		t.Fatal(err)
	}
	if want := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 400" class="graphedwright"`; !strings.HasPrefix(b.String(), want) {
		t.Errorf("a view: %.120s", b.String())
	}
}
