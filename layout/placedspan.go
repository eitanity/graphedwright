package layout

import "math"

// placedLayers makes the layers of a level with placed vertices lie
// where those vertices are. A placed vertex is in the layer of the band
// of the pitch its x falls in, and keeps its x; but the layers are
// spaced for their nodes and labels, so they can run ahead of the
// placed vertices or fall behind them, and a long edge, routed through
// its dummies' bands, then lies past a placed end and runs back.
//
// Instead a layer that holds placed vertices, an anchor, is centred on
// them and spans them and its other nodes. The layers between two
// anchors keep their places after the first's band where the vertices
// left for the layout in them fit before the second's, and are drawn in
// as far as they must be where they do not (between). The layers past
// the last anchor follow it as they were spaced. Every edge is then
// routed between its ends.
func (l *Layouter) placedLayers(g float64) {
	// bound: the layers
	for k := 0; k < l.layers; k++ {
		l.lg[k] = l.widestFree(k) // spent once the layers are spaced
	}
	a, oldA, oldWA := -1, 0.0, 0.0
	// bound: the layers
	for k := 0; k < l.layers; k++ {
		lo, hi := l.placedExtent(k)
		if lo > hi {
			continue
		}
		oldB, oldWB := l.lx[k], l.lw[k]
		l.lx[k], l.lw[k] = float64((lo+hi)/2), max(hi-lo, l.lw[k])
		if a < 0 {
			l.shiftLayers(0, k, l.lx[k]-float64(l.lw[k]/2)-(oldB-float64(oldWB/2)))
		} else if k-a > 1 {
			l.between(a, k, oldA+float64(oldWA/2), g)
		}
		a, oldA, oldWA = k, oldB, oldWB
	}
	if a >= 0 {
		l.shiftLayers(a+1, l.layers, l.lx[a]+float64(l.lw[a]/2)-(oldA+float64(oldWA/2)))
	}
}

// shiftLayers moves layers from up to to by dx.
func (l *Layouter) shiftLayers(from, to int, dx float64) {
	// bound: the layers
	for k := from; k < to; k++ {
		l.lx[k] += dx
	}
}

// placedExtent is the extent along the flow of the placed vertices of
// layer k, lo past hi for a layer with none.
func (l *Layouter) placedExtent(k int) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	// bound: the nodes of one layer
	for p := l.keys[k]; p < l.keys[k+1]; p++ {
		if v := l.order[p]; l.isFixed(v) && l.liveReal[v] {
			lo, hi = min(lo, l.fx[v]-float64(l.w[v]/2)), max(hi, l.fx[v]+float64(l.w[v]/2))
		}
	}
	return lo, hi
}

// widestFree is the width of layer k's widest vertex left for the
// layout, which cannot be narrowed as a dummy's band can.
func (l *Layouter) widestFree(k int) float64 {
	w := 0.0
	// bound: the nodes of one layer
	for p := l.keys[k]; p < l.keys[k+1]; p++ {
		if v := l.order[p]; int(v) < l.realN && !l.pin[v] && l.liveReal[v] {
			w = max(w, l.w[v])
		}
	}
	return w
}

// between places the layers strictly between anchors a and b, which are
// placed by now, in the room between their bands: where they were after
// a's band, whose far side was at oldLo, then drawn in from b, and out
// from a, as far as they must be for each to keep clear of the next
// (sep); spread evenly where even that does not fit. A band of dummies
// is then narrowed to its room, so that no bend lies in a placed vertex.
func (l *Layouter) between(a, b int, oldLo, g float64) {
	lo, hi := l.lx[a]+float64(l.lw[a]/2), l.lx[b]-float64(l.lw[b]/2)
	l.shiftLayers(a+1, b, lo-oldLo)
	// bound: the layers between two
	for k := b - 1; k > a; k-- {
		edge := hi
		if k+1 < b {
			edge = l.lx[k+1] - float64(l.lg[k+1]/2)
		}
		l.lx[k] = min(l.lx[k], edge-l.sep(k, k+1, a, b, g)-float64(l.lg[k]/2))
	}
	// bound: the layers between two
	for k := a + 1; k < b; k++ {
		edge := lo
		if k-1 > a {
			edge = l.lx[k-1] + float64(l.lg[k-1]/2)
		}
		l.lx[k] = max(l.lx[k], edge+l.sep(k-1, k, a, b, g)+float64(l.lg[k]/2))
	}
	if l.lx[b-1]+float64(l.lg[b-1]/2)+l.sep(b-1, b, a, b, g) > hi {
		l.evenly(a, b, lo, hi)
	}
	l.narrow(a, b, lo, hi, g)
}

// sep is how far apart adjacent layers j and k, between anchors a and b
// or one of them, keep their vertices left for the layout (lg), or an
// anchor's band: two grid steps between two that hold vertices; a step
// and a half from a layer of dummies alone, whose bends lie half a step
// out from its band and out to the grid; and none between two of
// dummies alone, which may share a place, the bends of each running on
// from the last's (dummyBends).
func (l *Layouter) sep(j, k, a, b int, g float64) float64 {
	dj, dk := j != a && l.lg[j] == 0, k != b && l.lg[k] == 0
	switch {
	case dj && dk:
		return 0
	case dj || dk:
		return float64(3 * g / 2)
	}
	return 2 * g
}

// narrow keeps each band strictly between anchors a and b, from lo to
// hi, within its room: the band, half a grid step and out to the grid
// lie before the next layer's vertices, and after the last's.
func (l *Layouter) narrow(a, b int, lo, hi, g float64) {
	// bound: the layers between two
	for k := a + 1; k < b; k++ {
		left, right := lo, hi
		if k-1 > a {
			left = l.lx[k-1] + float64(l.lg[k-1]/2)
		}
		if k+1 < b {
			right = l.lx[k+1] - float64(l.lg[k+1]/2)
		}
		room := 2*min(l.lx[k]-left, right-l.lx[k]) - float64(3*g)
		l.lw[k] = max(l.lg[k], min(l.lw[k], room))
	}
}

// evenly places the layers strictly between a and b evenly in the room
// from lo to hi, their vertices left for the layout (lg) an equal gap
// apart, none where they do not fit.
func (l *Layouter) evenly(a, b int, lo, hi float64) {
	need := 0.0
	// bound: the layers between two
	for k := a + 1; k < b; k++ {
		need += l.lg[k]
	}
	gap := max(0, (hi-lo-need)/float64(b-a))
	at := lo + gap
	// bound: the layers between two
	for k := a + 1; k < b; k++ {
		l.lx[k] = at + float64(l.lg[k]/2)
		at += l.lg[k] + gap
	}
}
