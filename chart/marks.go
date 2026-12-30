package chart

import "math"

// box is a rectangle on the chart, from x0, y0 to x1, y1.
type box struct{ x0, y0, x1, y1 float64 }

// A mark's label: the most characters it is written to, and its text's
// reach above and below its baseline.
const (
	markChars    = 24
	labelAscent  = 9
	labelDescent = 3
)

// spot is a place a mark's label is tried at: the offset from the mark
// to its baseline's anchor, and whether the text ends there or starts.
type spot struct {
	dx, dy float64
	end    bool
}

// anchor is the end of a label's text that is at the spot.
func (s spot) anchor() string {
	if s.end {
		return "end"
	}
	return "start"
}

// spotAt is spot i of those tried, in order: the four beside the mark,
// below left first, then above right, above left and below right; and
// then the same further out, nearest first, joined to the mark by a
// leader line.
func spotAt(i int) spot {
	return [...]spot{
		{-8, 14, true}, {8, -8, false}, {-8, -8, true}, {8, 14, false},
		{-16, 30, true}, {16, -24, false}, {-16, -24, true}, {16, 30, false},
		{-24, 46, true}, {24, -40, false}, {-24, -40, true}, {24, 46, false},
		{-32, 62, true}, {32, -56, false}, {-32, -56, true}, {32, 62, false},
	}[i]
}

// The spots: the first beside the mark, and all of them.
const (
	besideSpots = 4
	spots       = 16
)

// labelBox is the box of n characters written at x, y, ending there or
// starting, the width the package estimates rounded up.
func labelBox(x, y float64, end bool, n int) box {
	w := math.Ceil(width(n))
	if end {
		return box{x - w, y - labelAscent, x, y + labelDescent}
	}
	return box{x, y - labelAscent, x + w, y + labelDescent}
}

// placeLabel is where the label of n characters of the mark at cx, cy
// goes: the first spot whose box is clear, and whether it is one that
// needs a leader line; when none is, below left with none.
func (r *Renderer) placeLabel(p *Plot, f *plotFrame, cx, cy float64, n int) (spot, box, bool) {
	// bound: the spots, 16
	for i := range spots {
		s := spotAt(i)
		b := labelBox(float64(cx+s.dx), float64(cy+s.dy), s.end, n)
		if r.clear(p, f, b) {
			return s, b, i >= besideSpots
		}
	}
	s := spotAt(0)
	return s, labelBox(float64(cx+s.dx), float64(cy+s.dy), s.end, n), false
}

// clear reports whether box b lies inside the plot's area and crosses
// no series line, dot, mark, reference line or label placed. A band or a
// grid line may be crossed.
func (r *Renderer) clear(p *Plot, f *plotFrame, b box) bool {
	if !f.surrounds(b) || refCrosses(p, f, b) {
		return false
	}
	for _, q := range r.boxes {
		if overlaps(b, q) {
			return false
		}
	}
	for i := range p.Marks {
		if m := &p.Marks[i]; markDrawn(p, f, m) && dotIn(f.x.at(m.X), f.y.at(m.Y), b) {
			return false
		}
	}
	for k := range p.Series {
		if seriesCrosses(p, f, &p.Series[k], b) {
			return false
		}
	}
	return true
}

// seriesCrosses reports whether series s's line or dots cross box b.
func seriesCrosses(p *Plot, f *plotFrame, s *Series, b box) bool {
	var px, py float64
	have := false
	for i := range s.X {
		if !kept(p, s, i) {
			continue
		}
		x, y := f.x.at(s.X[i]), f.y.at(s.Y[i])
		if s.Draw != Line && dotIn(x, y, b) {
			return true
		}
		if s.Draw != Points && have && crosses(px, py, x, y, b) {
			return true
		}
		px, py, have = x, y, true
	}
	return false
}

// markKept reports whether mark m counts towards the range: on a log
// axis, a value of 0 or less does not.
func markKept(p *Plot, m *Mark) bool {
	return (p.X.Scale != Log || m.X > 0) && (p.Y.Scale != Log || m.Y > 0)
}

// markDrawn reports whether mark m is drawn: kept, and in the area.
func markDrawn(p *Plot, f *plotFrame, m *Mark) bool {
	return markKept(p, m) && f.area().holds(f.x.at(m.X), f.y.at(m.Y))
}

// overlaps reports whether boxes a and b share any area.
func overlaps(a, b box) bool {
	return a.x0 < b.x1 && b.x0 < a.x1 && a.y0 < b.y1 && b.y0 < a.y1
}

// dotIn reports whether a dot at x, y meets box b.
func dotIn(x, y float64, b box) bool {
	return overlaps(box{x - pointR, y - pointR, x + pointR, y + pointR}, b)
}

// crosses reports whether the segment from x0, y0 to x1, y1 meets box b.
func crosses(x0, y0, x1, y1 float64, b box) bool {
	_, _, ok := clip(x0, y0, x1, y1, b)
	return ok
}

// clip is the part of the segment from x0, y0 to x1, y1 in box b, from
// t0 to t1 of the way along it, and whether there is any, found by
// clipping it to each of the box's sides in turn (Liang–Barsky).
func clip(x0, y0, x1, y1 float64, b box) (t0, t1 float64, ok bool) {
	t0, t1 = 0.0, 1.0
	dx, dy := x1-x0, y1-y0
	sides := [4][2]float64{{-dx, x0 - b.x0}, {dx, b.x1 - x0}, {-dy, y0 - b.y0}, {dy, b.y1 - y0}}
	for _, e := range sides {
		q, d := e[1], e[0]
		if d == 0 {
			if q < 0 {
				return 0, 0, false
			}
			continue
		}
		t := q / d
		if d < 0 {
			if t > t1 {
				return 0, 0, false
			}
			t0 = max(t0, t)
		} else {
			if t < t0 {
				return 0, 0, false
			}
			t1 = min(t1, t)
		}
	}
	return t0, t1, true
}
