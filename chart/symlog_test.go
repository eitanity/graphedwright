package chart

import (
	"bytes"
	"math"
	"testing"
)

// symPlot is a plot of dots at 1, 2, … across on a symmetric log Y axis.
func symPlot(ys []float64, y Axis) Plot {
	p := logPlot(ys, y)
	p.Y.Scale = SymLog
	p.Series[0].Draw = Points
	return p
}

// sameTicks reports whether the ticks are those wanted.
func sameTicks(got, want []float64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if !near(got[i], want[i]) {
			return false
		}
	}
	return true
}

// TestSymLogPlaces: 0, a value within the threshold and values past it,
// of either sign, are each drawn at sign(x)·log10(1 + |x|/threshold), on
// a range fixed and on one found.
func TestSymLogPlaces(t *testing.T) {
	r := testRenderer(t)
	ys := []float64{0, 5, 50, 5000, -5, -300}
	for _, a := range []Axis{{Threshold: 10}, {Threshold: 10, Min: -1000, Max: 10000}} {
		p := symPlot(ys, a)
		lo, hi := -300.0, 5000.0
		if fixed(&a) {
			lo, hi = a.Min, a.Max
		}
		f, err := r.plotFrame(&p)
		if err != nil {
			t.Fatal(err)
		}
		place := func(v float64) float64 { return math.Copysign(math.Log10(1+math.Abs(v)/10), v) }
		for _, v := range ys {
			want := f.bottom + (f.top-f.bottom)*(place(v)-place(lo))/(place(hi)-place(lo))
			if got := f.y.at(v); math.Abs(got-want) > 1e-9 {
				t.Errorf("%g to %g: %g drawn at %g, want %g", lo, hi, v, got, want)
			}
		}
		var b bytes.Buffer
		if err := r.Plot(&b, p); err != nil {
			t.Fatal(err)
		}
		if n := bytes.Count(b.Bytes(), []byte(`<circle class="point"`)); n != len(ys) {
			t.Errorf("%d points drawn of %d", n, len(ys))
		}
	}
}

// TestSymLogTicks: 0, the threshold either side and the powers of ten
// past it, inside the range; a linear scale's steps when there are fewer
// than two.
func TestSymLogTicks(t *testing.T) {
	r := testRenderer(t)
	data := []float64{0, 5, 50, 5000}
	cases := []struct {
		name string
		ys   []float64
		axis Axis
		want []float64
	}{
		{"found", data, Axis{Threshold: 10}, []float64{0, 10, 100, 1000}},
		{"fixed out to a power", data, Axis{Threshold: 10, Max: 10000}, []float64{0, 10, 100, 1000, 10000}},
		{"either sign", []float64{-200, 0, 3000}, Axis{Threshold: 10}, []float64{-100, -10, 0, 10, 100, 1000}},
		{"below 0", []float64{-2000, -5}, Axis{Threshold: 10}, []float64{-1000, -100, -10}},
		{"a threshold not a power", data, Axis{Threshold: 25}, []float64{0, 25, 100, 1000}},
		{"0 not reached", []float64{20, 5000}, Axis{Threshold: 10}, []float64{100, 1000}},
		{"within the threshold", []float64{0, 5}, Axis{Threshold: 10}, []float64{0, 1, 2, 3, 4, 5}},
		{"between powers", []float64{200, 900}, Axis{Threshold: 10}, []float64{200, 400, 600, 800}},
		{"only 0", []float64{0, 0}, Axis{Threshold: 10}, []float64{0, 10}},
		{"a single value", []float64{300}, Axis{Threshold: 10}, []float64{100, 1000}},
		{"a single value below 0", []float64{-300}, Axis{Threshold: 10}, []float64{-1000, -100}},
		{"the largest value", []float64{MaxValue}, Axis{Threshold: 10}, []float64{1e29, 1e30}},
		{"the largest threshold", []float64{0, MaxValue}, Axis{Threshold: MaxValue}, []float64{0, 1e30}},
	}
	for _, c := range cases {
		p := symPlot(c.ys, c.axis)
		f, err := r.plotFrame(&p)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if got := ticksOf(&f.y); !sameTicks(got, c.want) {
			t.Errorf("%s: ticks %v, want %v", c.name, got, c.want)
		}
	}
}

// TestSymLogTicksRead: ticks a format has too few digits for are given
// more, so that a threshold below 1 does not read as 0.
func TestSymLogTicksRead(t *testing.T) {
	r := testRenderer(t)
	p := symPlot([]float64{0, 20}, Axis{Threshold: 0.1})
	f, err := r.plotFrame(&p)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(r.format(f.y.tick(1), f.yf)); got != "0.1" {
		t.Errorf("a threshold of 0.1 reads %s", got)
	}
}

// TestSymLogHistogram: bars on a symmetric log axis run edge to edge
// across the area, the first from 0, and a count of 0 has no height on
// a symmetric log axis up.
func TestSymLogHistogram(t *testing.T) {
	r := testRenderer(t)
	h := Histogram{
		X:     Axis{Scale: SymLog, Threshold: 10},
		Y:     Axis{Scale: SymLog, Threshold: 1},
		Edges: []float64{0, 10, 100, 1000}, Counts: []float64{5000, 0, 3},
	}
	f, err := r.histogramFrame(&h)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := f.x.at(0), f.x.at(1000); math.Abs(a-f.x.a) > 1e-9 || math.Abs(b-f.x.b) > 1e-9 {
		t.Errorf("bins from %g to %g in an area from %g to %g", a, b, f.x.a, f.x.b)
	}
	if y := f.y.at(0); math.Abs(y-f.bottom) > 1e-9 {
		t.Errorf("a count of 0 at %g, the baseline at %g", y, f.bottom)
	}
	if err := r.Histogram(&bytes.Buffer{}, h); err != nil {
		t.Error(err)
	}
}

// FuzzSymLogScale: any range and threshold a symmetric log axis is given
// have a tick, rising and no more than the table's powers either side of
// 0 and its threshold, and finite positions.
func FuzzSymLogScale(f *testing.F) {
	f.Add(0.0, 5000.0, 10.0)
	f.Add(-1e30, 1e30, 1e-30)
	f.Add(0.0, 0.0, 1e30)
	f.Add(1e30, 1e30, 1.0)
	f.Add(0.0, 1e-35, 1e-30)
	f.Add(5.0, math.Nextafter(5, 6), 10.0)
	f.Fuzz(func(t *testing.T, lo, hi, threshold float64) {
		if !(abs(lo) <= MaxValue) || !(abs(hi) <= MaxValue) || !(threshold >= MinLog && threshold <= MaxValue) {
			return
		}
		if hi < lo {
			lo, hi = hi, lo
		}
		s := symLogScale(lo, hi, threshold)
		s.a, s.b = 0, 100
		n := s.ticks()
		if n < 1 || n > 2*decades+3 {
			t.Fatalf("%g to %g past %g: %d ticks", lo, hi, threshold, n)
		}
		for k := range n {
			v := s.tick(k)
			if k > 0 && v <= s.tick(k-1) {
				t.Fatalf("%g to %g past %g: tick %d, %g, not above the one before", lo, hi, threshold, k, v)
			}
			if x := s.at(v); !(x >= -1e-3 && x <= 100+1e-3) {
				t.Fatalf("%g to %g past %g: tick %d, %g, at %g", lo, hi, threshold, k, v, x)
			}
		}
		for _, v := range []float64{lo, hi} {
			if x := s.at(v); !(x >= -1e-3 && x <= 100+1e-3) {
				t.Fatalf("%g to %g past %g: %g at %g", lo, hi, threshold, v, x)
			}
		}
	})
}
