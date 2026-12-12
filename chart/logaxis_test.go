package chart

import (
	"bytes"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// logPlot is a plot of one line on a log Y axis over the values given.
func logPlot(ys []float64, y Axis) Plot {
	xs := make([]float64, len(ys))
	for i := range xs {
		xs[i] = float64(i + 1)
	}
	y.Scale = Log
	return Plot{X: Axis{}, Y: y, Series: []Series{{X: xs, Y: ys}}}
}

func testRenderer(t testing.TB) *Renderer {
	t.Helper()
	r, err := New(DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// ticksOf is the scale's ticks.
func ticksOf(s *scale) []float64 {
	vs := make([]float64, 0, s.ticks())
	for k := range s.ticks() {
		vs = append(vs, s.tick(k))
	}
	return vs
}

// near reports whether a and b agree to 12 significant digits.
func near(a, b float64) bool { return math.Abs(a-b) <= 1e-12*math.Max(math.Abs(a), math.Abs(b)) }

// TestLogEnds: a log axis ends at the data, or at the range fixed, with
// its ticks inside; a range from a power of ten draws as before.
func TestLogEnds(t *testing.T) {
	r := testRenderer(t)
	cases := []struct {
		name   string
		ys     []float64
		axis   Axis
		lo, hi float64 // the ends, as values
		ticks  []float64
	}{
		{"found", []float64{1, 0.1, 0.0004}, Axis{}, 0.0004, 1, []float64{0.001, 0.01, 0.1, 1}},
		{"from a power, as before", []float64{1, 0.1, 0.0001}, Axis{}, 0.0001, 1, []float64{0.0001, 0.001, 0.01, 0.1, 1}},
		{"fixed", []float64{1, 0.1, 0.0004}, Axis{Min: 0.0004, Max: 1}, 0.0004, 1, []float64{0.001, 0.01, 0.1, 1}},
		{"fixed within the data", []float64{1, 0.1, 0.0004}, Axis{Min: 0.003, Max: 0.5}, 0.003, 0.5, []float64{0.005, 0.01, 0.02, 0.05, 0.1, 0.2, 0.5}},
		{"no power inside", []float64{0.2, 0.25, 0.3}, Axis{}, 0.2, 0.3, nil},
		{"a single value", []float64{0.5}, Axis{}, 0.1, 1, []float64{0.1, 0.2, 0.5, 1}},
	}
	for _, c := range cases {
		p := logPlot(c.ys, c.axis)
		f, err := r.plotFrame(&p)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if !near(math.Pow(10, f.y.lo), c.lo) || !near(math.Pow(10, f.y.hi), c.hi) {
			t.Errorf("%s: ends at %g and %g, want %g and %g", c.name, math.Pow(10, f.y.lo), math.Pow(10, f.y.hi), c.lo, c.hi)
		}
		got := ticksOf(&f.y)
		if c.ticks != nil {
			ok := len(got) == len(c.ticks)
			for i := 0; ok && i < len(got); i++ {
				ok = near(got[i], c.ticks[i])
			}
			if !ok {
				t.Errorf("%s: ticks %v, want %v", c.name, got, c.ticks)
			}
		}
		if len(got) < 2 {
			t.Errorf("%s: %d ticks, want 2 or more", c.name, len(got))
		}
		for _, v := range got {
			if v < c.lo*(1-1e-9) || v > c.hi*(1+1e-9) {
				t.Errorf("%s: tick %g outside %g to %g", c.name, v, c.lo, c.hi)
			}
		}
	}
	// A power of ten at an end is drawn exactly there, as before.
	p := logPlot([]float64{1, 0.0001}, Axis{})
	f, _ := r.plotFrame(&p)
	if f.y.lo != -4 || f.y.hi != 0 || math.Abs(f.y.at(1)-f.y.b) > 1e-9 || math.Abs(f.y.at(0.0001)-f.y.a) > 1e-9 {
		t.Errorf("0.0001 to 1 ends at %v to %v, drawn %v to %v of %v to %v", f.y.lo, f.y.hi, f.y.at(0.0001), f.y.at(1), f.y.a, f.y.b)
	}
}

// TestLogTicksRead: no two ticks of a log axis read the same, a format
// of too few digits given more; a linear axis keeps its format.
func TestLogTicksRead(t *testing.T) {
	r := testRenderer(t)
	for _, f := range []Format{{Style: Percent, Digits: 1}, {Style: Number}, {Style: Compact, Digits: 1}} {
		p := logPlot([]float64{0.2, 0.3}, Axis{Format: f})
		fr, err := r.plotFrame(&p)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, v := range ticksOf(&fr.y) {
			s := string(r.format(v, fr.yf))
			if seen[s] {
				t.Errorf("%+v: two ticks read %s", f, s)
			}
			seen[s] = true
		}
	}
	lin := Axis{Format: Format{Digits: 0}}
	s := linearScale(0, 2, false)
	if got := r.tickFormat(&lin, &s); got != lin.Format {
		t.Errorf("a linear axis's format became %+v", got)
	}
}

// FuzzLogScale: any range a log axis is given, a single value included,
// has a tick, no more than maxTicks, and finite positions.
func FuzzLogScale(f *testing.F) {
	f.Add(0.0004, 1.0)
	f.Add(0.2, 0.3)
	f.Add(0.5, 0.5)
	f.Add(1e30, 1e30)
	f.Add(1e-300, 1e30)
	f.Add(0.2, math.Nextafter(0.2, 1))
	f.Fuzz(func(t *testing.T, lo, hi float64) {
		if !(lo > 0) || !(hi > 0) || hi > MaxValue || lo > MaxValue {
			return
		}
		if hi < lo {
			lo, hi = hi, lo
		}
		s := logScale(lo, hi)
		s.a, s.b = 0, 100
		n := s.ticks()
		if n < 1 || n > maxTicks {
			t.Fatalf("%g to %g: %d ticks", lo, hi, n)
		}
		for k := range n {
			v := s.tick(k)
			if x := s.at(v); math.IsNaN(x) || math.IsInf(x, 0) || !(v > 0) {
				t.Fatalf("%g to %g: tick %d, %g, at %g", lo, hi, k, v, x)
			}
		}
		for _, v := range []float64{lo, hi} {
			if x := s.at(v); math.IsNaN(x) || math.IsInf(x, 0) {
				t.Fatalf("%g to %g: %g at %g", lo, hi, v, x)
			}
		}
	})
}

// The parts of a plot's SVG the label tests read.
var (
	markLabelRE = regexp.MustCompile(`<text class="mark-label" x="([^"]+)" y="([^"]+)"( text-anchor="end")?>([^<]*)<`)
	markRE      = regexp.MustCompile(`<circle class="mark" cx="([^"]+)" cy="([^"]+)"`)
	lineRE      = regexp.MustCompile(`<path class="line" d="([^"]+)"`)
	pointRE     = regexp.MustCompile(`([ML])([-0-9.]+) ([-0-9.]+)`)
)

func num(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// drawn is what the label tests read of a plot drawn: the mark labels'
// boxes and anchors, the marks, the lines and whether a leader is drawn.
type drawn struct {
	labels  []box
	anchors [][2]float64 // each label's x and y
	marks   [][2]float64
	lines   [][][2]float64
	leaders int
}

func drawPlot(t *testing.T, r *Renderer, p Plot) drawn {
	t.Helper()
	var b bytes.Buffer
	if err := r.Plot(&b, p); err != nil {
		t.Fatal(err)
	}
	svg := b.String()
	var d drawn
	for _, m := range markLabelRE.FindAllStringSubmatch(svg, -1) {
		x, y := num(t, m[1]), num(t, m[2])
		d.labels = append(d.labels, labelBox(x, y, m[3] != "", min(runes(m[4]), markChars)))
		d.anchors = append(d.anchors, [2]float64{x, y})
	}
	for _, m := range markRE.FindAllStringSubmatch(svg, -1) {
		d.marks = append(d.marks, [2]float64{num(t, m[1]), num(t, m[2])})
	}
	for _, m := range lineRE.FindAllStringSubmatch(svg, -1) {
		qs := pointRE.FindAllStringSubmatch(m[1], -1)
		pts := make([][2]float64, 0, len(qs))
		for _, q := range qs {
			pts = append(pts, [2]float64{num(t, q[2]), num(t, q[3])})
		}
		d.lines = append(d.lines, pts)
	}
	d.leaders = strings.Count(svg, `class="mark-leader"`)
	return d
}

// crossesLine reports whether box b crosses any of the lines.
func crossesLine(lines [][][2]float64, b box) bool {
	for _, pts := range lines {
		for i := 1; i < len(pts); i++ {
			if crosses(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], b) {
				return true
			}
		}
	}
	return false
}

// threeLines is three falling lines, a unit apart, with a mark on the
// top one and one on the middle one.
func threeLines() Plot {
	xs := []float64{0, 2, 4, 6, 8, 10}
	ys := func(c float64) []float64 {
		v := make([]float64, len(xs))
		for i, x := range xs {
			v[i] = 12 - x + c
		}
		return v
	}
	return Plot{
		X: Axis{Min: 0, Max: 10}, Y: Axis{Min: 0, Max: 14},
		Series: []Series{{Name: "a", X: xs, Y: ys(1)}, {Name: "b", X: xs, Y: ys(0)}, {Name: "c", X: xs, Y: ys(-1)}},
		Marks:  []Mark{{X: 5, Y: 8, Label: "1 in 10: 35 h"}, {X: 7, Y: 5, Label: "1 in 100: 50 h"}},
	}
}

// TestMarkLabelsClear: on three lines, where a label below left of its
// mark would cross a line, every mark's label crosses no line, no other
// label and no edge of the plot.
func TestMarkLabelsClear(t *testing.T) {
	r := testRenderer(t)
	p := threeLines()
	f, err := r.plotFrame(&p)
	if err != nil {
		t.Fatal(err)
	}
	d := drawPlot(t, r, p)
	if len(d.labels) != 2 || len(d.lines) != 3 {
		t.Fatalf("%d labels, %d lines", len(d.labels), len(d.lines))
	}
	// The test's premise: below left, each would cross a line.
	for _, m := range d.marks {
		if b := labelBox(m[0]-8, m[1]+14, true, 14); !crossesLine(d.lines, b) {
			t.Fatalf("below left of %v crosses no line: the test proves nothing", m)
		}
	}
	for i, b := range d.labels {
		if crossesLine(d.lines, b) {
			t.Errorf("label %d at %+v crosses a line", i, b)
		}
		if b.x0 < f.x.a || b.x1 > f.x.b || b.y0 < f.top || b.y1 > f.bottom {
			t.Errorf("label %d at %+v passes the plot's edge", i, b)
		}
		for j := range i {
			if overlaps(b, d.labels[j]) {
				t.Errorf("labels %d and %d overlap", j, i)
			}
		}
	}
}

// TestMarkLeader: a mark whose four places beside it are all crossed
// by lines has its label further out, joined to it by a leader line,
// clear; a mark with a clear place has none, and one clear below left
// keeps its label there.
func TestMarkLeader(t *testing.T) {
	r := testRenderer(t)
	// Lines a unit above and below a mark, and two crossing at it.
	xs := []float64{0, 10}
	p := Plot{
		X: Axis{Min: 0, Max: 10}, Y: Axis{Min: 0, Max: 10},
		Series: []Series{
			{X: xs, Y: []float64{5.5, 5.5}}, {X: xs, Y: []float64{4.5, 4.5}},
			{X: xs, Y: []float64{0, 10}}, {X: xs, Y: []float64{10, 0}},
		},
		Marks: []Mark{{X: 5, Y: 5, Label: "boxed in"}},
	}
	d := drawPlot(t, r, p)
	if d.leaders != 1 || len(d.labels) != 1 || crossesLine(d.lines, d.labels[0]) {
		t.Errorf("boxed in: %d leaders, labels %+v", d.leaders, d.labels)
	}
	// One line, its marks clear below left: as before, no leader.
	p = logPlot([]float64{1, 0.5, 0.1, 0.01}, Axis{})
	p.Marks = []Mark{{X: 3, Y: 0.1, Label: "1 in 10"}}
	d = drawPlot(t, r, p)
	if d.leaders != 0 || len(d.anchors) != 1 || d.anchors[0] != [2]float64{d.marks[0][0] - 8, d.marks[0][1] + 14} {
		t.Errorf("one line: %d leaders, label at %v for the mark at %v", d.leaders, d.anchors, d.marks)
	}
}

// TestPlaceAllocates: placing labels allocates nothing.
func TestPlaceAllocates(t *testing.T) {
	r := testRenderer(t)
	p := threeLines()
	var b bytes.Buffer
	if n := testing.AllocsPerRun(10, func() { b.Reset(); _ = r.Plot(&b, p) }); n != 0 {
		t.Errorf("a plot with its labels placed allocates %v", n)
	}
}
