package main

import (
	"strconv"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/dom"
	"code.eitanity.com/graphedwright/edit"
)

// feeder is a host's own listener, which gives each event it hears to
// the handle, as a host that delegates its page's events does.
type feeder struct {
	h     *dom.Handle
	taken int
}

func (f *feeder) run(_ js.Value, args []js.Value) any {
	if len(args) > 0 && f.h != nil && f.h.Event(args[0]) {
		f.taken++
	}
	return nil
}

// The events the feeder hears on the host element, and on the window.
var (
	fedOnElement = [...]string{"pointerdown", "dblclick", "contextmenu", "keydown", "input", "focusout", "click", "wheel"} //nolint:gochecknoglobals // a read-only table
	fedOnWindow  = [...]string{"pointermove", "pointerup", "pointercancel"}                                                //nolint:gochecknoglobals // a read-only table
)

// hostEvents checks a handle mounted with HostEvents: its mount makes no
// function and adds no listener, so the page's events reach nothing, and
// driven by Event from the host's own listeners alone, a drag, a hover,
// a palette press, a zoom button and Ctrl+Z work as with listeners, with
// Holding true while the pointer is down. It runs before any other
// handle is mounted, so that the functions counted are its own. It
// returns what a hover given by the host allocates, the host's own
// entry into Go included.
func hostEvents(page js.Value, r *report) cost {
	el := page.Call("createElement", "div")
	el.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:500px;height:200px")
	page.Get("body").Call("appendChild", el)
	defer page.Get("body").Call("removeChild", el)
	d, err := doc.Decode([]byte(example), doc.Options{Schemas: doc.Builtin()})
	if err != nil {
		r.check("decode for host events", false, err.Error())
		return cost{}
	}
	made := dom.FuncsMade()
	t := &host{first: gw.None}
	h, err := dom.Mount(el, d, dom.Options{IDPrefix: "goe-", HostEvents: true}, t)
	if err != nil {
		r.check("mount with host events", false, err.Error())
		return cost{}
	}
	t.h = h
	defer r.destroy(h)
	a := d.VertexByID("a")
	x0 := d.Vertex(a).Pos().X
	drag(el, "a", 80)
	r.check("with host events, the mount makes no function and the page's events reach nothing",
		dom.FuncsMade() == made && d.Vertex(a).Pos().X == x0, "functions "+strconv.Itoa(made)+" then "+strconv.Itoa(dom.FuncsMade())+", x "+num(x0)+" then "+num(d.Vertex(a).Pos().X))

	defer feed(el, h, "addEventListener")()
	return fed(page, el, h, t, r)
}

// feed has the host's own listener hear the events it gives the handle,
// and returns what stops it.
func feed(el js.Value, h *dom.Handle, m string) func() {
	f := &feeder{h: h}
	fn := js.FuncOf(f.run)
	listen := func(m string) {
		for _, ev := range fedOnElement {
			el.Call(m, ev, fn)
		}
		for _, ev := range fedOnWindow {
			js.Global().Call(m, ev, fn)
		}
	}
	listen(m)
	return func() {
		listen("removeEventListener")
		fn.Release()
	}
}

// fed drives the handle through the host's listener alone: a drag,
// Ctrl+Z, a hover, a zoom button and a palette press, and returns what
// a hover allocates.
func fed(page, el js.Value, h *dom.Handle, t *host, r *report) cost {
	d := h.Document()
	a := d.VertexByID("a")
	x0 := d.Vertex(a).Pos().X
	// A drag, holding between the press and the release.
	ax, ay := centre(el, "a")
	el.Call("querySelector", "#a").Call("dispatchEvent", pointerAt("pointerdown", ax, ay, 30))
	held := h.Holding()
	js.Global().Call("dispatchEvent", pointerAt("pointermove", ax+40, ay, 30))
	js.Global().Call("dispatchEvent", pointerAt("pointermove", ax+80, ay, 30))
	js.Global().Call("dispatchEvent", pointerAt("pointerup", ax+80, ay, 30))
	moved := d.Vertex(a).Pos().X
	r.check("given by the host, a drag moves the vertex and is reported, holding until the release",
		held && !h.Holding() && moved != x0 && t.changed > 0, "held "+strconv.FormatBool(held)+", x "+num(x0)+" then "+num(moved)+", changes "+strconv.Itoa(t.changed))

	// Ctrl+Z undoes it.
	el.Call("dispatchEvent", js.Global().Get("KeyboardEvent").New("keydown", obj(map[string]any{keyField: "z", "ctrlKey": true, bubbles: true})))
	undone := d.Vertex(a).Pos().X == x0

	// A hover over a vertex whose label is cut draws it in full.
	_, errRel := h.Apply(gw.Command{Op: gw.Relabel, Vertex: a, Text: "a label far too long to fit in its box"})
	ax, ay = centre(el, "a")
	page.Call("elementFromPoint", ax, ay).Call("dispatchEvent", pointerAt("pointermove", ax, ay, 31))
	hovered := expanded(el)
	under := func(x, y float64) js.Value { return page.Call("elementFromPoint", x, y) }
	near := func(k int) (float64, float64) { return ax + float64(k%4), ay }
	hover := per(sends(20, "pointermove", 31, near, under))

	r.check("given by the host, Ctrl+Z undoes and a hover expands a cut label", undone && errRel == nil && hovered,
		"undone "+strconv.FormatBool(undone)+", hovered "+strconv.FormatBool(hovered)+errText(errRel))
	controlsFed(el, h, r)
	return hover
}

// controlsFed checks a zoom button and a palette press given by the
// host.
func controlsFed(el js.Value, h *dom.Handle, r *report) {
	d := h.Document()
	// A zoom button zooms.
	view := d.View()
	el.Call("querySelector", `.graphedwright-zoom [data-zoom="in"]`).Call("click")
	zoomed := d.View() != view

	// A palette press places a vertex where the pointer is let go.
	live := d.LiveVertices()
	placing, placed := false, 0
	if item := el.Call("querySelector", ".graphedwright-palette .graphedwright-item"); item.Truthy() {
		box := item.Call("getBoundingClientRect")
		item.Call("dispatchEvent", pointerAt("pointerdown", box.Get("left").Float()+2, box.Get("top").Float()+2, 32))
		placing = h.Editor().State() == edit.Placing
		at := el.Call("querySelector", "svg").Call("getBoundingClientRect")
		px, py := at.Get("left").Float()+at.Get("width").Float()/2, at.Get("top").Float()+at.Get("height").Float()-4
		js.Global().Call("dispatchEvent", pointerAt("pointermove", px, py, 32))
		js.Global().Call("dispatchEvent", pointerAt("pointerup", px, py, 32))
		placed = d.LiveVertices()
	}
	r.check("given by the host, a zoom button zooms and a palette press places a vertex", zoomed && placing && placed == live+1,
		"zoomed "+strconv.FormatBool(zoomed)+", placing "+strconv.FormatBool(placing)+", vertices "+strconv.Itoa(live)+" then "+strconv.Itoa(placed))
}
