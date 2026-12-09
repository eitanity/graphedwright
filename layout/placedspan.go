package layout

// allPinned reports whether every live vertex of the level being laid
// out is placed.
func (l *Layouter) allPinned() bool {
	some := false
	for i := range l.realN {
		if l.liveReal[i] {
			if !l.pin[i] {
				return false
			}
			some = true
		}
	}
	return some
}

// placedLayers makes the layers of a level whose every vertex is placed
// lie where those vertices are. A placed vertex's layer is the band of
// the pitch its x falls in, but the layers are spread further where wide
// nodes or labels need the room, so a long edge's dummies, routed
// through their layers' bands, would lie past its placed target and
// the route run beyond it and back. Instead a layer that holds placed
// vertices spans them, its centre and width theirs, and a layer of
// dummies alone lies evenly between the layers about it that hold any,
// so that every edge is routed between its ends.
func (l *Layouter) placedLayers(g float64) {
	// bound: the layers
	for k := 0; k < l.layers; k++ {
		l.lw[k] = -1 // no placed vertex yet
	}
	for i := range l.realN {
		if !l.liveReal[i] {
			continue
		}
		k := l.layer[i]
		lo, hi := l.fx[i]-float64(l.w[i]/2), l.fx[i]+float64(l.w[i]/2)
		if l.lw[k] >= 0 {
			lo = min(lo, l.lx[k]-float64(l.lw[k]/2))
			hi = max(hi, l.lx[k]+float64(l.lw[k]/2))
		}
		l.lx[k], l.lw[k] = float64((lo+hi)/2), hi-lo
	}
	prev := -1
	// bound: the layers
	for k := 0; k < l.layers; k++ {
		if l.lw[k] < 0 {
			continue
		}
		if prev >= 0 && k-prev > 1 {
			l.spaceBetween(prev, k, g)
		}
		prev = k
	}
}

// spaceBetween shares the room between the bands of layers a and b,
// which hold placed vertices, among the layers strictly between them,
// of dummies alone: each the middle of an equal slot, as wide as its
// widest dummy but a grid step clear of the slot's ends, since a
// dummy's bends lie half a step out and out to the grid, so that the
// route runs on through them and no bend lies in a placed vertex.
func (l *Layouter) spaceBetween(a, b int, g float64) {
	lo, hi := l.lx[a]+float64(l.lw[a]/2), l.lx[b]-float64(l.lw[b]/2)
	slot := (hi - lo) / float64(b-a-1)
	// bound: the layers between two
	for k := a + 1; k < b; k++ {
		l.lx[k], l.lw[k] = lo+float64(slot*(float64(k-a)-0.5)), 0
	}
	// bound: the nodes
	for i := l.realN; i < l.n; i++ {
		if k := int(l.layer[i]); k > a && k < b && l.w[i] > l.lw[k] {
			l.lw[k] = l.w[i]
		}
	}
	room := max(0, slot-float64(2*g))
	// bound: the layers between two
	for k := a + 1; k < b; k++ {
		l.lw[k] = min(l.lw[k], room)
	}
}
