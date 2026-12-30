package chart

// A range a host fixes may leave values out. What a plot draws of them
// is cut at the edge of its area by arithmetic: a chart has no ids for a
// clip path to be named by, and a nested svg would take the page's own
// rules for one.

// edgeTol is how far past the area's edge a value still counts as on
// it, for the rounding of its place, and farAway how far from the chart
// a place is taken to be at most, so that every one is finite.
const (
	edgeTol = 1e-6
	farAway = 1e12
)

// point is a place on the chart.
type point struct{ x, y float64 }

// polyRoom is the most corners a band's piece has while it is cut: four,
// and at most half as many again for each of the area's four sides.
const polyRoom = 20

// polygon is a piece of a band being cut.
type polygon struct {
	at [polyRoom]point
	n  int
}

func (q *polygon) add(p point) {
	if q.n < polyRoom {
		q.at[q.n] = p
		q.n++
	}
}

// area is where the frame's points are drawn.
func (f *plotFrame) area() box { return box{f.x.a, f.top, f.x.b, f.bottom} }

// holds reports whether x, y lies in the box or on its edge.
func (b box) holds(x, y float64) bool {
	return x >= b.x0-edgeTol && x <= b.x1+edgeTol && y >= b.y0-edgeTol && y <= b.y1+edgeTol
}

// into is p moved to the nearest place in the box.
func (b box) into(p point) point {
	return point{min(max(p.x, b.x0), b.x1), min(max(p.y, b.y0), b.y1)}
}

// where is the place of x, y on the plot, no further than farAway.
func (f *plotFrame) where(x, y float64) point {
	return box{-farAway, -farAway, farAway, farAway}.into(point{f.x.at(x), f.y.at(y)})
}

// leaves reports whether any point of series s drawn, or its band there,
// lies outside the area.
func (f *plotFrame) leaves(p *Plot, s *Series) bool {
	b := f.area()
	for i := range s.X {
		if !kept(p, s, i) {
			continue
		}
		x := f.x.at(s.X[i])
		if !b.holds(x, f.y.at(s.Y[i])) || s.Lo != nil && !(b.holds(x, f.y.at(s.Lo[i])) && b.holds(x, f.y.at(s.Hi[i]))) {
			return true
		}
	}
	return false
}

// along is the point at t of the way from p to q.
func along(p, q point, t float64) point {
	return point{p.x + float64(t*(q.x-p.x)), p.y + float64(t*(q.y-p.y))}
}

// cutLine writes the parts of series s's line inside the area as a
// path's data.
func (r *Renderer) cutLine(p *Plot, f *plotFrame, s *Series) {
	b := f.area()
	var last point
	have, open := false, false
	for i := range s.X {
		if !kept(p, s, i) {
			continue
		}
		q := f.where(s.X[i], s.Y[i])
		if have {
			t0, t1, ok := clip(last.x, last.y, q.x, q.y, b)
			if ok {
				if !open || t0 > 0 {
					r.pathTo('M', b.into(along(last, q, t0)))
				}
				r.pathTo('L', b.into(along(last, q, t1)))
			}
			open = ok && t1 >= 1
		}
		last, have = q, true
	}
}

// pathTo writes a path's command to a point.
func (r *Renderer) pathTo(cmd byte, p point) {
	r.o.Byte(cmd)
	r.o.Point(p.x, p.y)
}

// cutBand writes the parts of series s's band inside the area as a
// path's data: a piece between each two points kept.
func (r *Renderer) cutBand(p *Plot, f *plotFrame, s *Series) {
	j := -1
	for i := range s.X {
		if !kept(p, s, i) {
			continue
		}
		if j >= 0 {
			r.piece.n = 0
			r.piece.add(f.where(s.X[j], s.Hi[j]))
			r.piece.add(f.where(s.X[i], s.Hi[i]))
			r.piece.add(f.where(s.X[i], s.Lo[i]))
			r.piece.add(f.where(s.X[j], s.Lo[j]))
			r.writePiece(f.area())
		}
		j = i
	}
}

// writePiece writes the part of the renderer's piece inside box b,
// cutting it by each of the box's sides in turn (Sutherland–Hodgman).
func (r *Renderer) writePiece(b box) {
	for side := range 4 {
		r.cutPiece(b, side)
	}
	if r.piece.n < 3 {
		return
	}
	cmd := byte('M')
	for _, q := range r.piece.at[:r.piece.n] {
		r.pathTo(cmd, b.into(q))
		cmd = 'L'
	}
	r.o.Byte('Z')
}

// cutPiece cuts the renderer's piece by one side of box b.
func (r *Renderer) cutPiece(b box, side int) {
	from := &r.whole
	*from = r.piece
	r.piece.n = 0
	for i, q := range from.at[:from.n] {
		p := from.at[(i+from.n-1)%from.n]
		dp, dq := b.within(p, side), b.within(q, side)
		if (dp < 0) != (dq < 0) {
			r.piece.add(along(p, q, dp/(dp-dq)))
		}
		if dq >= 0 {
			r.piece.add(q)
		}
	}
}

// within is how far p lies inside one side of the box, below 0 outside:
// the left, the right, the top or the bottom.
func (b box) within(p point, side int) float64 {
	return [...]float64{p.x - b.x0, b.x1 - p.x, p.y - b.y0, b.y1 - p.y}[side]
}
