package main

import (
	"runtime"
	"strconv"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/dom"
)

// cost is what a run of pointer events allocated in Go, per event.
type cost struct{ mallocs, bytes uint64 }

func (c cost) String() string {
	return strconv.FormatUint(c.mallocs, 10) + " allocations, " + strconv.FormatUint(c.bytes, 10) + " bytes"
}

// send is a pointer event and the element it is sent to.
type send struct{ to, ev js.Value }

// sends is n events of kind made beforehand, so that making them is not
// counted, the kth sent to to(k) at at(k).
func sends(n int, kind string, id int, at func(k int) (float64, float64), to func(x, y float64) js.Value) []send {
	s := make([]send, 0, n)
	for k := range n {
		x, y := at(k)
		s = append(s, send{to(x, y), pointerAt(kind, x, y, id)})
	}
	return s
}

// per measures what the events allocate in Go, per event.
func per(s []send) cost {
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	for _, e := range s {
		e.to.Call("dispatchEvent", e.ev)
	}
	runtime.ReadMemStats(&m1)
	n := uint64(len(s)) //nolint:gosec // a length
	return cost{(m1.Mallocs - m0.Mallocs) / n, (m1.TotalAlloc - m0.TotalAlloc) / n}
}

// moveSet is what pointer events allocate in one drawing among others
// mounted: a hover and a drag move over it, its press and release, a
// move outside every drawing, one sent to an element nothing listens
// to, which is what sending costs, and, with others mounted, a move
// over another during the drag, which enters Go twice to do nothing.
type moveSet struct{ hover, drag, down, up, outside, none, idle cost }

// boxes mounts count drawings of n boxes each, measures the moves in the
// first, and destroys them.
func boxes(page js.Value, n, count int, r *report) (moveSet, string) {
	var set moveSet
	els := make([]js.Value, 0, count)
	hs := make([]*dom.Handle, 0, count)
	defer func() {
		for i, h := range hs {
			r.destroy(h)
			page.Get("body").Call("removeChild", els[i])
		}
	}()
	for range count {
		el := page.Call("createElement", "div")
		// Fixed in the viewport, one under another, so that a point of each
		// has an element.
		el.Get("style").Set("cssText", "position:fixed;left:0;top:"+strconv.Itoa(210*len(hs))+"px;width:500px;height:200px")
		page.Get("body").Call("appendChild", el)
		d, err := doc.Decode([]byte(example), doc.Options{Schemas: doc.Builtin(), Caps: gw.Caps{Vertices: 128, Edges: 512}})
		if err != nil {
			return set, err.Error()
		}
		// bound: n boxes
		for i := 2; i < n; i++ {
			c, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: 0, ID: gw.ID("v" + strconv.Itoa(i)), Text: "v", Pos: gw.Point{X: float64(40 + i%10*45), Y: float64(200 + i/10*40)}})
			if err != nil {
				return set, err.Error()
			}
			if _, err := d.Apply(gw.Command{Op: gw.AddEdge, Kind: 0, From: c.Vertices[0] - 1, To: c.Vertices[0], FromPort: gw.None, ToPort: gw.None}); err != nil {
				return set, err.Error()
			}
		}
		// A host that does nothing, so that what is counted is the binding's.
		h, err := dom.Mount(el, d, dom.Options{IDPrefix: "gom" + strconv.Itoa(len(hs)) + "-"}, dom.NoHost{})
		if err != nil {
			return set, err.Error()
		}
		els, hs = append(els, el), append(hs, h)
	}
	el, h := els[0], hs[0]
	ax, ay := centre(el, "a")
	under := func(x, y float64) js.Value { return page.Call("elementFromPoint", x, y) }
	window := func(float64, float64) js.Value { return js.Global() }
	near := func(k int) (float64, float64) { return ax + float64(k%4), ay }
	per(sends(1, "pointermove", 20, near, under)) // the first hover draws what the rest redraw
	set.hover = per(sends(20, "pointermove", 20, near, under))
	set.outside = per(sends(20, "pointermove", 20, near, window))
	quiet := page.Call("createElement", "div")
	set.none = per(sends(20, "pointermove", 20, near, func(float64, float64) js.Value { return quiet }))
	set.down = per(sends(1, "pointerdown", 21, near, under))
	set.drag = per(sends(20, "pointermove", 21, func(k int) (float64, float64) { return ax + float64(2*k), ay }, window))
	if count > 1 {
		// A move over another drawing during the drag is dropped there:
		// what an entry into Go costs that does nothing.
		bx, by := centre(els[1], "a")
		set.idle = per(sends(20, "pointermove", 22, func(int) (float64, float64) { return bx, by }, under))
	}
	set.up = per(sends(1, "pointerup", 21, near, window))
	h.Undo()
	return set, ""
}

// The most a hover and a drag move may allocate in Go beyond what
// sending the event and entering Go cost, under either toolchain: what
// is left is the strings handed to the page, a fragment and a selector
// for each element changed, and the page's calls.
const (
	hoverMallocs = 32
	hoverBytes   = 1024
	dragMallocs  = 80
	dragBytes    = 4096
)

// Go's own accounting of a run moves by a few bytes from one to the
// next; a cost that grew with the drawing would move by far more.
const (
	slackMallocs = 1
	slackBytes   = 64
)

// within reports whether a costs no more than b, give or take the slack.
func within(a, b cost) bool {
	return a.mallocs <= b.mallocs+slackMallocs && a.bytes <= b.bytes+slackBytes
}

// beyond is what c allocated beyond sending an event and one entry into
// Go, each as measured.
func beyond(c cost, s moveSet) cost {
	entry := cost{(s.idle.mallocs - s.none.mallocs) / 2, (s.idle.bytes - s.none.bytes) / 2}
	less := func(a, b uint64) uint64 { return a - min(a, b) }
	return cost{less(c.mallocs, s.none.mallocs+entry.mallocs), less(c.bytes, s.none.bytes+entry.bytes)}
}

// moves checks that a move outside every drawing calls into nothing,
// and that a hover or a drag move allocates no more at 50 boxes than at
// 4, nor with three drawings mounted than with one, and within the
// bounds beyond what entering Go costs; and that a hover a host gives
// the handle allocates no more than one the handle hears itself, both
// entering Go once.
func moves(page js.Value, r *report, hostHover cost) {
	small, m1 := boxes(page, 4, 1, r)
	large, m2 := boxes(page, 50, 1, r)
	many, m3 := boxes(page, 50, 3, r)
	if m := m1 + m2 + m3; m != "" {
		r.check("drawings for the moves", false, m)
		return
	}
	r.check("with three drawings mounted and no pointer down, a move outside them calls into nothing",
		many.outside == many.none, "outside "+many.outside.String()+", against "+many.none.String()+" for an element nothing listens to")
	hover, drag := beyond(many.hover, many), beyond(many.drag, many)
	same := func(a, b moveSet) bool {
		return within(a.hover, b.hover) && within(b.hover, a.hover) && within(a.drag, b.drag) && within(b.drag, a.drag)
	}
	r.check("a hover and a drag move allocate the same, within a few bytes, at 4 boxes as at 50, and with three drawings as with one, within the bound",
		same(small, large) && same(large, many) && hover.mallocs <= hoverMallocs && hover.bytes <= hoverBytes && drag.mallocs <= dragMallocs && drag.bytes <= dragBytes,
		"beyond entering Go: hover "+hover.String()+", drag "+drag.String()+
			"; as measured: 4 boxes hover "+small.hover.String()+", drag "+small.drag.String()+
			"; 50 hover "+large.hover.String()+", drag "+large.drag.String()+
			"; 50 among 3 hover "+many.hover.String()+", drag "+many.drag.String()+
			"; press "+many.down.String()+", release "+many.up.String()+"; an entry doing nothing, twice, "+many.idle.String())
	r.check("a hover the host gives allocates no more than one the handle hears",
		within(hostHover, many.hover), "given "+hostHover.String()+", heard "+many.hover.String())
}
