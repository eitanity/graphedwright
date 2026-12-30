package chart

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

// tickLabels is each tick of a scale as it is written.
func tickLabels(r *Renderer, s *scale, f Format) []string {
	ls := make([]string, 0, s.ticks())
	for _, v := range ticksOf(s) {
		ls = append(ls, string(r.format(v, f)))
	}
	return ls
}

func mustFrame(t *testing.T, r *Renderer, p *Plot) plotFrame {
	t.Helper()
	f, err := r.plotFrame(p)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// yPlot is a line over the values given on Y axis y.
func yPlot(ys []float64, y Axis) Plot {
	p := logPlot(ys, y)
	p.Y = y
	return p
}

// TestLinearTicksRead: no two ticks of a linear axis read the same: the
// steps are as large as the format tells apart, where the values span
// two of those, and else the ticks are given more digits.
func TestLinearTicksRead(t *testing.T) {
	r := testRenderer(t)
	cases := []struct {
		ys   []float64
		axis Axis
		want string
	}{
		{[]float64{1, 3}, Axis{}, "1 2 3"},
		{[]float64{0, 1}, Axis{}, "0 1"},
		{[]float64{0, 2}, Axis{}, "0 1 2"},
		{[]float64{0, 1}, Axis{Max: 1}, "0 1"},
		{[]float64{0, 1}, Axis{Format: Format{Digits: 1}}, "0.0 0.2 0.4 0.6 0.8 1.0"},
		{[]float64{0.1, 0.3}, Axis{}, "0.10 0.15 0.20 0.25 0.30"},
		{[]float64{0.2, 0.3}, Axis{Format: Format{Style: Percent, Digits: 1}}, "20% 22% 24% 26% 28% 30%"},
	}
	for _, c := range cases {
		p := yPlot(c.ys, c.axis)
		f := mustFrame(t, r, &p)
		if got := strings.Join(tickLabels(r, &f.y, f.yf), " "); got != c.want {
			t.Errorf("%v on %+v reads %s, want %s", c.ys, c.axis, got, c.want)
		}
	}
}

// TestStep: a step the host sets is the one drawn, a range found runs
// out to it, and a first tick at a fixed end is not lost to rounding.
func TestStep(t *testing.T) {
	r := testRenderer(t)
	cases := []struct {
		ys   []float64
		axis Axis
		want []float64
	}{
		{[]float64{0, 24}, Axis{Min: 0, Max: 24, Step: 6}, []float64{0, 6, 12, 18, 24}},
		{[]float64{1, 20}, Axis{Step: 6}, []float64{0, 6, 12, 18, 24}},
		{[]float64{1, 20}, Axis{Min: 1, Max: 20, Step: 6}, []float64{6, 12, 18}},
		{[]float64{1.1, 1.4}, Axis{Min: 1.1, Max: 1.4, Step: 0.1}, []float64{1.1, 1.2, 1.3, 1.4}},
		{[]float64{0, 63}, Axis{Max: 63, Step: 1}, nil},
		{[]float64{1, 2}, Axis{Min: 1, Max: 2, Step: 5}, []float64{}},
	}
	for _, c := range cases {
		p := yPlot(c.ys, c.axis)
		f := mustFrame(t, r, &p)
		got := ticksOf(&f.y)
		if c.want == nil {
			if len(got) != maxTicks {
				t.Errorf("%+v: %d ticks, want %d", c.axis, len(got), maxTicks)
			}
			continue
		}
		if !sameTicks(got, c.want) {
			t.Errorf("%v on %+v: ticks %v, want %v", c.ys, c.axis, got, c.want)
		}
	}
}

// TestTicksListed: a list of ticks draws those inside the range and no
// others, on each scale, and each reads differently.
func TestTicksListed(t *testing.T) {
	r := testRenderer(t)
	list := []float64{-50, 0, 2.5, 50, 5000}
	for _, c := range []struct {
		axis Axis
		want []float64
	}{
		{Axis{Ticks: list}, []float64{2.5, 50}},
		{Axis{Ticks: list, Min: -100, Max: 100}, []float64{-50, 0, 2.5, 50}},
		{Axis{Ticks: list, Scale: Log}, []float64{2.5, 50}},
		{Axis{Ticks: list, Scale: SymLog, Threshold: 10, Min: -100, Max: 10000}, list},
		{Axis{Ticks: []float64{1e6}}, []float64{}},
	} {
		p := yPlot([]float64{1, 100}, c.axis)
		f := mustFrame(t, r, &p)
		if got := ticksOf(&f.y); !sameTicks(got, c.want) {
			t.Errorf("%+v: ticks %v, want %v", c.axis, got, c.want)
		}
		seen := map[string]bool{}
		for _, l := range tickLabels(r, &f.y, f.yf) {
			if seen[l] {
				t.Errorf("%+v: two ticks read %s", c.axis, l)
			}
			seen[l] = true
		}
		var b bytes.Buffer
		if err := r.Plot(&b, p); err != nil {
			t.Error(err)
		}
	}
}

// minorsOf is the scale's minor ticks.
func minorsOf(s *scale, parts int) []float64 {
	var vs []float64
	for j := range s.minors(parts) {
		if v, ok := s.minor(j, parts); ok {
			vs = append(vs, v)
		}
	}
	return vs
}

// TestMinor: minor ticks are 2 to 9 times each power on a log axis, the
// same past the threshold on a symmetric one, and parts of each step on
// a linear one; none where they would stand too close, and none unless
// asked for.
func TestMinor(t *testing.T) {
	r := testRenderer(t)
	cases := []struct {
		name string
		ys   []float64
		axis Axis
		n    int
		has  []float64
	}{
		{"three decades", []float64{1, 1000}, Axis{Scale: Log, Minor: 2}, 24, []float64{2, 90, 900}},
		{"not asked for", []float64{1, 1000}, Axis{Scale: Log}, 0, nil},
		{"among 1, 2 and 5", []float64{1, 10}, Axis{Scale: Log, Minor: 2}, 6, []float64{3, 4, 6, 7, 8, 9}},
		{"too many decades", []float64{1, 1e8}, Axis{Scale: Log, Minor: 2}, 0, nil},
		{"past a threshold", []float64{-100, 1000}, Axis{Scale: SymLog, Threshold: 10, Minor: 2}, 24, []float64{-90, -20, 20, 900}},
		{"a threshold not a power", []float64{0, 100}, Axis{Scale: SymLog, Threshold: 25, Minor: 2}, 7, []float64{30, 90}},
		{"halves", []float64{0, 4}, Axis{Max: 4, Step: 2, Minor: 2}, 2, []float64{1, 3}},
		{"before the first tick", []float64{1, 5}, Axis{Min: 1, Max: 5, Step: 2, Minor: 2}, 3, []float64{1, 3, 5}},
		{"too many parts", []float64{0, 63}, Axis{Max: 63, Step: 1, Minor: 10}, 0, nil},
	}
	for _, c := range cases {
		p := yPlot(c.ys, c.axis)
		f := mustFrame(t, r, &p)
		got := minorsOf(&f.y, c.axis.Minor)
		if len(got) != c.n {
			t.Errorf("%s: %d minor ticks %v, want %d", c.name, len(got), got, c.n)
		}
		for _, w := range c.has {
			found := false
			for _, v := range got {
				found = found || near(v, w)
			}
			if !found {
				t.Errorf("%s: no minor tick at %g among %v", c.name, w, got)
			}
		}
		var b bytes.Buffer
		if err := r.Plot(&b, p); err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(b.String(), `<line class="minor y"`); n != c.n {
			t.Errorf("%s: %d minor ticks drawn, want %d", c.name, n, c.n)
		}
	}
}

// pathIn fails unless every point of the paths of the class given lies
// in the frame's area, and returns how many there are.
func pathIn(t *testing.T, svg, class string, f *plotFrame) int {
	t.Helper()
	n := 0
	for _, part := range strings.Split(svg, `<path class="`+class+`" d="`)[1:] {
		d, _, _ := strings.Cut(part, `"`)
		for _, q := range pointRE.FindAllStringSubmatch(d, -1) {
			n++
			x, y := num(t, q[2]), num(t, q[3])
			if x < f.x.a-0.01 || x > f.x.b+0.01 || y < f.top-0.01 || y > f.bottom+0.01 {
				t.Errorf("a %s at %g, %g outside the area %+v", class, x, y, f.area())
			}
		}
	}
	return n
}

// TestCut: with a range fixed inside the values, the lines and the bands
// are cut at the area's edge where they cross it, and dots and marks
// outside left out; a line inside is drawn whole.
func TestCut(t *testing.T) {
	r := testRenderer(t)
	xs := []float64{1, 2, 3}
	p := Plot{
		Y: Axis{Min: 0, Max: 5},
		Series: []Series{
			{X: xs, Y: []float64{1, 10, 2}, Lo: []float64{0.5, 8, 1}, Hi: []float64{2, 12, 3}, Draw: LinePoints},
			{X: xs, Y: []float64{1, 2, 3}},
		},
		Marks: []Mark{{X: 2, Y: 10, Label: "outside"}, {X: 3, Y: 2, Label: "inside"}},
	}
	f := mustFrame(t, r, &p)
	var b bytes.Buffer
	if err := r.Plot(&b, p); err != nil {
		t.Fatal(err)
	}
	svg := b.String()
	// The first line leaves at 5 and comes back: two parts of two points,
	// and the second line's three.
	if n := pathIn(t, svg, "line", &f); n != 4+3 {
		t.Errorf("%d points in the lines, want 7:\n%s", n, svg)
	}
	if n := pathIn(t, svg, "band", &f); n < 6 {
		t.Errorf("%d points in the band, want two pieces", n)
	}
	if n := strings.Count(svg, `class="point" data-i`); n != 2 {
		t.Errorf("%d dots, want 2", n)
	}
	if strings.Contains(svg, "outside") || !strings.Contains(svg, "inside") {
		t.Error("a mark outside is drawn, or the one inside is not")
	}
	// The line leaves 4/9 of the way from 1 to 10.
	want := f.x.at(1 + 4.0/9)
	if d := drawPlot(t, r, p); math.Abs(d.lines[0][1][0]-want) > 0.01 || math.Abs(d.lines[0][1][1]-f.top) > 0.01 {
		t.Errorf("the line leaves at %v, want %g, %g", d.lines[0][1], want, f.top)
	}
	b.Reset()
	if err := r.PlotTable(&b, p); err != nil || !strings.Contains(b.String(), `data-value="10"`) {
		t.Errorf("the table leaves out the value outside: %v", err)
	}
}

// TestCutHistogram: bars past a range fixed end at the area's edge, and
// one wholly outside is left out.
func TestCutHistogram(t *testing.T) {
	r := testRenderer(t)
	h := Histogram{X: Axis{Min: 5, Max: 25}, Y: Axis{Min: 1, Max: 10}, Edges: []float64{0, 10, 20, 30, 40}, Counts: []float64{50, 5, 0, 7}}
	f, err := r.histogramFrame(&h)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := r.Histogram(&b, h); err != nil {
		t.Fatal(err)
	}
	bars := strings.Split(b.String(), `<rect class="bar"`)[1:]
	if len(bars) != 3 {
		t.Fatalf("%d bars, want 3", len(bars))
	}
	for i, s := range bars {
		at := func(name string) float64 {
			_, v, _ := strings.Cut(s, " "+name+`="`)
			v, _, _ = strings.Cut(v, `"`)
			return num(t, v)
		}
		x, y := at("x"), at("y")
		if x < f.x.a || x+at("width") > f.x.b+0.01 || y < f.top-0.01 || y+at("height") > f.bottom+0.01 {
			t.Errorf("bar %d leaves the area", i)
		}
	}
}

// FuzzCut: whatever range is fixed, on any scale, no line or band leaves
// the area.
func FuzzCut(f *testing.F) {
	f.Add(1.0, 10.0, 2.0, 5.0, 0.0, 5.0, uint8(0))
	f.Add(-1e30, 1e30, 2.0, 1e-30, 1.0, 1.0000001, uint8(1))
	f.Add(-1e30, 1e30, -2.0, 0.0, -5.0, 5.0, uint8(2))
	r := testRenderer(f)
	f.Fuzz(func(t *testing.T, a, b, c, d, lo, hi float64, mode uint8) {
		p := Plot{
			X:      Axis{Scale: Scale(mode / 3 % 3), Threshold: 1},
			Y:      Axis{Scale: Scale(mode % 3), Threshold: 1, Min: lo, Max: hi},
			Series: []Series{{X: []float64{1, 2, 3, 4}, Y: []float64{a, b, c, d}, Lo: []float64{b, a, d, c}, Hi: []float64{a, c, b, d}}},
		}
		if mode&64 != 0 {
			p.X.Min, p.X.Max = 1.5, 3.25
		}
		fr, err := r.plotFrame(&p)
		if err != nil {
			return
		}
		var w bytes.Buffer
		if err := r.Plot(&w, p); err != nil {
			t.Fatal(err)
		}
		if s := w.String(); strings.Contains(s, "NaN") || strings.Contains(s, "Inf") {
			t.Fatal(s)
		}
		pathIn(t, w.String(), "line", &fr)
		pathIn(t, w.String(), "band", &fr)
	})
}
