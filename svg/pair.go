package svg

import gw "code.eitanity.com/graphedwright"

// Two edges side by side can each have its texts over the other's with
// no place for either while the other stays, and be clear once both
// move: one above its line and one below, or one nearer the vertex they
// leave. So where placing them one by one leaves two over each other,
// their places are looked for together.

// pairSeats is the most places an edge's texts are tried at: those a
// label moved alone is, either side of the middle and on both sides of
// the line; and pairsMost the most pairs placed in one call, so that a
// drawing too dense for its texts costs little more for them.
const (
	pairSeats = 2 * (2*placeSteps + 1)
	pairsMost = 16
)

// seat is the boxes of an edge's texts at a place.
type seat struct {
	label, note gw.Viewport
}

// place is a place an edge's texts can take: which (seatAt), and how
// many lines they cross there, fewer than placeVertex.
type place struct{ k, n uint8 }

// pairs places again each two edges of d whose texts are over each
// other, where there is a place for both, up to pairsMost.
func pairs(d *gw.Document, opts *Options) {
	tried := 0
	// bound: PlaceEdges squared
	for i := range d.EdgeSlots() {
		for k := range i {
			e, o := gw.EdgeIndex(k), gw.EdgeIndex(i) //nolint:gosec // bounded by PlaceEdges
			if tried < pairsMost && d.Edge(e).Live() && d.Edge(o).Live() && textsMeet(d, e, o, opts) {
				tried++
				pair(d, e, o, opts)
			}
		}
	}
}

// textsMeet reports whether the texts of e and o are drawn over each
// other where they are.
func textsMeet(d *gw.Document, e, o gw.EdgeIndex, opts *Options) bool {
	w, x := wayOf(d, e), wayOf(d, o)
	a, b := boxesAt(d, e, opts, &w, w.middle(w.route)), boxesAt(d, o, opts, &x, x.middle(x.route))
	return a.meets(&b, textsOf(d, e, opts), textsOf(d, o, opts))
}

// texts is which texts an edge has.
type texts struct{ label, note bool }

func textsOf(d *gw.Document, e gw.EdgeIndex, opts *Options) texts {
	return texts{d.EdgeLabelRunes(e) > 0, noteOf(opts.EdgeNotes, int(e)).Text != ""}
}

// boxesAt is the boxes of edge e's texts at mid on its way w.
func boxesAt(d *gw.Document, e gw.EdgeIndex, opts *Options, w *way, mid gw.Point) seat {
	var s seat
	has := textsOf(d, e, opts)
	if has.label {
		s.label = drawnLabel(d, e, w, mid)
	}
	if has.note {
		s.note = edgeNoteBox(w, mid, noteOf(opts.EdgeNotes, int(e)).Text)
	}
	return s
}

// meets reports whether the texts at s, an edge's that has those of a,
// are over those at q, of one that has those of b.
func (s *seat) meets(q *seat, a, b texts) bool {
	return a.label && b.label && boxesMeet(s.label, q.label) ||
		a.label && b.note && boxesMeet(s.label, q.note) ||
		a.note && b.label && boxesMeet(s.note, q.label) ||
		a.note && b.note && boxesMeet(s.note, q.note)
}

// pair moves the texts of e and o to the places, of those where neither
// is over the other, a vertex or another text, that cross fewest lines,
// the nearest to e's middle and then to o's of those that cross as few.
// Where there are none both stay.
func pair(d *gw.Document, e, o gw.EdgeIndex, opts *Options) {
	w, x := wayOf(d, e), wayOf(d, o)
	if w.n > 1 || w.ownLeg || x.n > 1 || x.ownLeg {
		return
	}
	var places [pairSeats]place // o's
	n := 0
	for k := range pairSeats {
		if c := crossingAt(d, o, e, opts, &x, k); c < placeVertex {
			places[n] = place{uint8(k), uint8(c)} //nolint:gosec // below pairSeats and placeVertex
			n++
		}
	}
	has, other := textsOf(d, e, opts), textsOf(d, o, opts)
	best := 2 * placeVertex // more than any two places cross
	var et, ot float64
	// bound: pairSeats squared; two that cross nothing are not bettered
	for k := 0; k < pairSeats && best > 0; k++ {
		c := crossingAt(d, e, o, opts, &w, k)
		if c >= placeVertex || c >= best {
			continue
		}
		t, mid := seatAt(&w, k)
		p := boxesAt(d, e, opts, &w, mid)
		for _, at := range places[:n] {
			if c+int(at.n) >= best {
				continue
			}
			u, mid := seatAt(&x, int(at.k))
			if q := boxesAt(d, o, opts, &x, mid); !p.meets(&q, has, other) {
				best, et, ot = c+int(at.n), t, u
			}
		}
	}
	d.SetLabelAt(e, et) // refused where there were none: et is 0
	d.SetLabelAt(o, ot)
}

// crossingAt is what the texts of edge e, drawn by w, cross at its k-th
// place, those of edge o left out: placeVertex at least where it is off
// the route, or they are over a vertex or a text there.
func crossingAt(d *gw.Document, e, o gw.EdgeIndex, opts *Options, w *way, k int) int {
	t, mid := seatAt(w, k)
	if t == 0 {
		return placeVertex
	}
	return textCrossings(d, e, o, opts, w, mid)
}

// seatAt is the k-th place for the texts of the edge that w draws, the
// nearer its middle first: where along its route, as
// gw.Document.SetLabelAt takes it, 0 for none, and the point; w is left
// drawing them on the place's side of the line.
func seatAt(w *way, k int) (float64, gw.Point) {
	t := middleT(w.f, w.through)
	if off := float64(float64((k/2+1)/2) * placeStep); k/2%2 == 1 {
		t += off
	} else {
		t -= off
	}
	if t < placeEnds || t > 1-placeEnds {
		return 0, gw.Point{}
	}
	w.flip = k%2 == 1
	mid := along(w.f, w.route, w.a, w.through, w.b, t)
	if w.flip {
		t = -t
	}
	return t, mid
}
