package chart

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

var (
	refRE      = regexp.MustCompile(`<line class="ref ([xy])" x1="([^"]+)" y1="([^"]+)" x2="([^"]+)" y2="([^"]+)"><title>([^<]*)<`)
	refLabelRE = regexp.MustCompile(`<text class="ref-label" x="([^"]+)" y="([^"]+)"( text-anchor="end")?>([^<]*)<`)
	nameRE     = regexp.MustCompile(`<text class="series-name" x="([^"]+)" y="([^"]+)">([^<]*)<`)
)

// TestRefLines: a reference line on each axis spans the area, is titled
// with its value, counts towards the range found, and has its label
// clear of the series; one outside a range fixed is not drawn.
func TestRefLines(t *testing.T) {
	r := testRenderer(t)
	p := threeLines()
	p.Y = Axis{}
	p.Marks = nil
	p.RefLines = []RefLine{{At: 7, Label: "a budget"}, {OnX: true, At: 5, Label: "today"}, {At: 20, Label: "limit"}, {OnX: true, At: 11, Label: "past the range"}}
	f := mustFrame(t, r, &p)
	if f.y.hi < 20 {
		t.Errorf("the range found ends at %g, below the line at 20", f.y.hi)
	}
	d := drawPlot(t, r, p)
	var b bytes.Buffer
	if err := r.Plot(&b, p); err != nil {
		t.Fatal(err)
	}
	lines := refRE.FindAllStringSubmatch(b.String(), -1)
	if len(lines) != 3 || lines[0][6] != "a budget: 7" {
		t.Fatalf("reference lines %v", lines)
	}
	es := make([]box, 0, len(lines))
	for _, m := range lines {
		e := box{num(t, m[2]), num(t, m[3]), num(t, m[4]), num(t, m[5])}
		es = append(es, e)
		if m[1] == "y" && abs(e.x1-e.x0-f.x.span()) > 0.02 || m[1] == "x" && abs(e.y1-e.y0-(f.bottom-f.top)) > 0.02 {
			t.Errorf("%s does not span the area: %+v", m[6], e)
		}
	}
	labels := refLabelRE.FindAllStringSubmatch(b.String(), -1)
	if len(labels) != 3 {
		t.Fatalf("%d labels", len(labels))
	}
	for _, m := range labels {
		q := labelBox(num(t, m[1]), num(t, m[2]), m[3] != "", runes(m[4]))
		if crossesLine(d.lines, q) {
			t.Errorf("the label %q crosses a series", m[4])
		}
		for _, e := range es {
			if crosses(e.x0, e.y0, e.x1, e.y1, q) {
				t.Errorf("the label %q is crossed by a reference line", m[4])
			}
		}
	}
}

// TestEndNames: series are named beside the ends of their lines and not
// by a legend, unless two names would overlap there or a line ends
// outside the area.
func TestEndNames(t *testing.T) {
	r := testRenderer(t)
	xs := []float64{0, 10}
	p := Plot{EndNames: true, Series: []Series{{Name: "first", X: xs, Y: []float64{0, 10}}, {Name: "second", X: xs, Y: []float64{0, 4}}}}
	draw := func() string {
		t.Helper()
		var b bytes.Buffer
		if err := r.Plot(&b, p); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	svg := draw()
	names := nameRE.FindAllStringSubmatch(svg, -1)
	if len(names) != 2 || strings.Contains(svg, `class="legend"`) {
		t.Fatalf("names %v, and a legend: %v", names, strings.Contains(svg, `class="legend"`))
	}
	f := mustFrame(t, r, &p)
	for i, m := range names {
		x, y := num(t, m[1]), num(t, m[2])
		if y0 := f.y.at(p.Series[i].Y[1]); abs(y-4-y0) > 0.02 || x < f.x.b || x+width(runes(m[3])) > Width {
			t.Errorf("%s at %g, %g beside a line ending at %g", m[3], x, y, y0)
		}
	}
	p.Series[1].Y[1] = 9.8
	if svg = draw(); nameRE.MatchString(svg) || !strings.Contains(svg, `class="legend"`) {
		t.Error("names that overlap are not given to the legend")
	}
	p.Series[1].Y[1], p.Y = 4, Axis{Max: 5}
	if svg = draw(); nameRE.MatchString(svg) || !strings.Contains(svg, `class="legend"`) {
		t.Error("a line that ends outside the area is named there")
	}
}

// TestSeriesWithoutColour: the stylesheet gives each of the first four
// series's lines a dash of its own, and the legend shows it by drawing
// each key as its line.
func TestSeriesWithoutColour(t *testing.T) {
	seen := map[string]string{}
	for _, k := range []string{"s1", "s2", "s3", "s4"} {
		dash := ""
		for _, line := range strings.Split(Stylesheet, "\n") {
			if _, v, ok := strings.Cut(line, "stroke-dasharray: "); ok && strings.HasPrefix(line, ".gw-chart ."+k+" .line ") {
				dash, _, _ = strings.Cut(v, ";")
			}
		}
		if by, ok := seen[dash]; ok {
			t.Errorf("%s and %s have the same dash, %q", by, k, dash)
		}
		seen[dash] = k
	}
	r := testRenderer(t)
	var b bytes.Buffer
	if err := r.Plot(&b, threeLines()); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"s1", "s2", "s3"} {
		if !strings.Contains(b.String(), `<g class="key `+k+`"><line class="line"`) {
			t.Errorf("no key for %s drawn as its line", k)
		}
	}
}
