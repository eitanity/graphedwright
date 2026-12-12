package main

import (
	"errors"
	"strconv"
	"strings"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/dom"
	"code.eitanity.com/graphedwright/edit"
)

// gestureHost records, in order, its Gesture calls (T for true, F for
// false), its Changed (C) and its Selected (S) calls, and each Gesture
// whose active is not whether the editor is under way.
type gestureHost struct {
	dom.NoHost
	h       *dom.Handle
	el      js.Value
	log     []byte
	wrong   int  // Gesture calls whose active was not the editor's state
	leaving bool // a Load, Reload or Destroy is under way, whose editor may be on its way out
	follow  bool // the next Changed with the editor idle asks for a relabel
	inPage  bool // the drawing was in the page at the last Gesture(false)
	ended   int  // the log's length once a trial ended its gesture, or -1
}

// Gesture records the call, and whether it agrees with the editor.
func (g *gestureHost) Gesture(active bool) {
	if !active {
		g.log = append(g.log, 'F')
		g.inPage = g.el.Call("querySelector", "svg").Truthy()
	} else {
		g.log = append(g.log, 'T')
	}
	if !g.leaving && active != (g.h.Editor().State() != edit.Idle) {
		g.wrong++
	}
}

// Changed records the call, and asks once for a relabel when follow is
// set and the editor is idle.
func (g *gestureHost) Changed(ch gw.Change) (gw.Command, bool) {
	g.log = append(g.log, 'C')
	if g.follow && g.h.Editor().State() == edit.Idle && len(ch.Vertices) > 0 {
		g.follow = false
		return gw.Command{Op: gw.Relabel, Vertex: ch.Vertices[0], Text: "followed"}, true
	}
	return gw.Command{}, false
}

// Selected records the call.
func (g *gestureHost) Selected([]gw.VertexIndex, []gw.EdgeIndex) { g.log = append(g.log, 'S') }

// take is the log since the last take, emptied.
func (g *gestureHost) take() string {
	s := string(g.log)
	g.log = g.log[:0]
	return s
}

// marks is the log's Gesture calls alone.
func marks(log string) string {
	var b strings.Builder
	for _, c := range []byte(log) { // bound: the log
		if c == 'T' || c == 'F' {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// trial is one thing done to the editor, and the Gesture calls it
// should make.
type trial struct {
	name string
	do   func()
}

// gestures checks Host.Gesture: one true and one false for each
// gesture, however it ends, none for what leaves the editor idle, the
// true before a drag's first Changed and the false before its last,
// whose follow-up is the drag's undo step; and every call agrees with
// the editor's state.
func gestures(page js.Value, r *report) {
	el := page.Call("createElement", "div")
	el.Get("style").Set("cssText", "width:500px;height:240px")
	page.Get("body").Call("appendChild", el)
	defer page.Get("body").Call("removeChild", el)
	d, err := doc.Decode([]byte(example), doc.Options{Schemas: doc.Builtin()})
	g := &gestureHost{el: el}
	var h *dom.Handle
	if err == nil {
		h, err = dom.Mount(el, d, dom.Options{IDPrefix: "gog-"}, g)
	}
	if err != nil {
		r.check("mount for gestures", false, err.Error())
		return
	}
	g.h = h

	// A drag that moves a vertex, its last Changed asking for a relabel.
	g.follow = true
	a := d.VertexByID("a")
	x0 := d.Vertex(a).Pos().X
	drag(el, "a", 80)
	log := strings.ReplaceAll(g.take(), "S", "")
	followed := d.Vertex(a).Label() == "followed" && d.Vertex(a).Pos().X != x0
	undone := h.Undo() && d.Vertex(a).Label() == "a" && d.Vertex(a).Pos().X == x0
	g.take()
	r.check("Gesture(true) comes before a drag's first Changed and Gesture(false) before its last, whose follow-up is the drag's undo step",
		strings.HasPrefix(log, "TC") && strings.HasSuffix(log, "FCC") && marks(log) == "TF" && followed && undone,
		"calls "+log+", followed "+strconv.FormatBool(followed)+", undone "+strconv.FormatBool(undone))

	starts := runTrials(g, gestureStarts(el, h))
	r.check("a drag, a connection, a marquee, a pan, a palette drop, a label edited and committed or blurred, and a click on a vertex each call Gesture(true) then Gesture(false)", starts == "", starts)
	ends := runTrials(g, gestureEnds(el, h, g, r))
	r.check("a drag ended by Escape, pointercancel, a context request, Hold, SetMode, Load and Reload calls Gesture(true) then Gesture(false)", ends == "", ends)
	var missed []string
	controls := runTrials(g, gestureControls(el, h, &missed))
	r.check("a click on an edge, a hover, a wheel zoom, Undo and Load with no gesture call Gesture not at all", controls == "" && len(missed) == 0, controls+" missed: "+strings.Join(missed, ", "))

	// Destroy during a drag, while the drawing is still in the page.
	press(el, "a", 50)
	js.Global().Call("dispatchEvent", pointerAt("pointermove", 400, 120, 50))
	g.take()
	g.leaving = true
	errDestroy := h.Destroy()
	g.leaving = false
	log = g.take()
	r.check("Destroy during a drag calls Gesture(false) before the drawing leaves the page",
		errDestroy == nil && log == "F" && g.inPage && el.Get("innerHTML").String() == "", "calls "+log+" "+errText(errDestroy))
	r.check("every Gesture call agrees with the editor's state", g.wrong == 0, strconv.Itoa(g.wrong)+" did not")
}

// runTrials runs each trial, and is the ones whose Gesture calls were
// not one true then one false, or none for a control, with what they
// were.
func runTrials(g *gestureHost, trials []trial) string {
	var bad []string
	for _, t := range trials { // bound: the trials
		g.take()
		want := "TF"
		name := t.name
		if rest, ok := strings.CutPrefix(name, "none: "); ok {
			want, name = "", rest
		}
		g.ended = -1
		t.do()
		got := g.take()
		// A trial that ends a gesture before letting the pointer go has
		// its calls by then: the release must add none.
		if g.ended >= 0 && marks(got[:g.ended]) != want {
			bad = append(bad, name+": "+got[:g.ended]+" by its end")
		} else if marks(got) != want {
			bad = append(bad, name+": "+got)
		}
	}
	return strings.Join(bad, "; ")
}

// press presses the main button at the middle of the element with the
// document id, as the pointer id.
func press(el js.Value, id string, pointer int) (x, y float64) {
	x, y = centre(el, id)
	el.Call("querySelector", "#"+id).Call("dispatchEvent", pointerAt("pointerdown", x, y, pointer))
	return x, y
}

// buttons is a pointer event's buttons held.
const buttons = "buttons"

// pointerWith is a pointer event of the main button, held, at the
// point, with the fields given set too.
func pointerWith(kind string, x, y float64, id int, more map[string]any) js.Value {
	fields := map[string]any{clientX: x, clientY: y, "pointerId": id, buttonField: 0, buttons: 1, "isPrimary": true, bubbles: true}
	for k, v := range more { // unordered: each field is set on its own
		fields[k] = v
	}
	return js.Global().Get("PointerEvent").New(kind, obj(fields))
}

// gestureStarts are the gestures, each begun and ended by the user.
func gestureStarts(el js.Value, h *dom.Handle) []trial {
	win := js.Global()
	input := el.Call("querySelector", "textarea.graphedwright-label")
	key := func(target js.Value, k string) {
		target.Call("dispatchEvent", win.Get("KeyboardEvent").New("keydown", obj(map[string]any{keyField: k, bubbles: true})))
	}
	return []trial{
		{"a drag", func() { drag(el, "a", 40); h.Undo() }},
		{"a connection", func() {
			a := el.Call("querySelector", "#a")
			ab := a.Call("getBoundingClientRect")
			x, y := ab.Get("right").Float()-2, ab.Get("top").Float()+ab.Get("height").Float()/2
			bx, by := centre(el, "b")
			a.Call("dispatchEvent", pointerAt("pointerdown", x, y, 51))
			win.Call("dispatchEvent", pointerAt("pointermove", (x+bx)/2, by, 51))
			win.Call("dispatchEvent", pointerAt("pointermove", bx, by, 51))
			win.Call("dispatchEvent", pointerAt("pointerup", bx, by, 51))
			h.Undo()
		}},
		{"a marquee", func() { marquee(el) }},
		{"a pan", func() {
			x, y := drawingAt(el, 0.1, 0.9)
			alt := map[string]any{"altKey": true}
			el.Call("querySelector", "svg").Call("dispatchEvent", pointerWith("pointerdown", x, y, 52, alt))
			win.Call("dispatchEvent", pointerWith("pointermove", x+30, y, 52, alt))
			win.Call("dispatchEvent", pointerWith("pointerup", x+30, y, 52, alt))
		}},
		{"a palette drop", func() {
			item := el.Call("querySelector", ".graphedwright-palette .graphedwright-item")
			box := item.Call("getBoundingClientRect")
			bx, by := box.Get("left").Float()+2, box.Get("top").Float()+2
			x, y := drawingAt(el, 0.5, 0.8)
			item.Call("dispatchEvent", pointerAt("pointerdown", bx, by, 53))
			win.Call("dispatchEvent", pointerAt("pointermove", x, y, 53))
			win.Call("dispatchEvent", pointerAt("pointerup", x, y, 53))
			h.Undo()
		}},
		{"a label committed", func() {
			_ = h.EditLabel(h.Document().VertexByID("a")) // discarded: a refusal shows as no Gesture call
			input.Set("value", "Pump")
			key(input, "Enter")
			h.Undo()
		}},
		{"a label blurred", func() {
			_ = h.EditLabel(h.Document().VertexByID("a")) // discarded: a refusal shows as no Gesture call
			input.Call("dispatchEvent", win.Get("FocusEvent").New("blur"))
			h.Undo()
		}},
		{"a click on a vertex", func() {
			x, y := press(el, "a", 54)
			win.Call("dispatchEvent", pointerAt("pointerup", x, y, 54))
		}},
	}
}

// gestureEnds are drags ended otherwise than by letting go: each
// presses a, moves, ends the drag, and then lets the pointer go.
func gestureEnds(el js.Value, h *dom.Handle, g *gestureHost, r *report) []trial {
	win := js.Global()
	end := func(id int, stop func()) func() {
		return func() {
			x, y := press(el, "a", id)
			win.Call("dispatchEvent", pointerAt("pointermove", x+30, y, id))
			stop()
			g.ended = len(g.log)
			win.Call("dispatchEvent", pointerAt("pointerup", x+30, y, id))
		}
	}
	load := func(reload bool) func() {
		return func() {
			d, err := doc.Decode([]byte(example), doc.Options{Schemas: doc.Builtin()})
			if err == nil {
				g.leaving = true
				if reload {
					err = h.Reload(d)
				} else {
					err = h.Load(d)
				}
				g.leaving = false
			}
			if err != nil {
				r.check("load during a drag", false, err.Error())
			}
		}
	}
	var errs error
	return []trial{
		{"Escape", end(60, func() {
			el.Call("dispatchEvent", win.Get("KeyboardEvent").New("keydown", obj(map[string]any{keyField: "Escape", bubbles: true})))
		})},
		{"pointercancel", end(61, func() { win.Call("dispatchEvent", pointerAt("pointercancel", 0, 0, 61)) })},
		{"a context request", end(62, func() {
			x, y := centre(el, "b")
			el.Call("querySelector", "#b").Call("dispatchEvent", win.Get("MouseEvent").New("contextmenu", obj(map[string]any{clientX: x, clientY: y, buttonField: 2, bubbles: true, cancelable: true})))
		})},
		{"Hold", end(63, func() { errs = errors.Join(errs, h.Hold()) })},
		{"none: Release", func() {
			errs = errors.Join(errs, h.Release())
			if errs != nil {
				r.check("hold and release", false, errs.Error())
			}
		}},
		{"SetMode", end(64, func() { errs = errors.Join(errs, h.SetMode(edit.View)) })},
		{"none: SetMode back", func() {
			errs = errors.Join(errs, h.SetMode(edit.Edit))
			if errs != nil {
				r.check("set the mode", false, errs.Error())
			}
		}},
		{"Load", end(65, load(false))},
		{"Reload", end(66, load(true))},
	}
}

// gestureControls are events that leave the editor idle; missed names
// each that did not do what it does.
func gestureControls(el js.Value, h *dom.Handle, missed *[]string) []trial {
	win := js.Global()
	miss := func(ok bool, what string) {
		if !ok {
			*missed = append(*missed, what)
		}
	}
	return []trial{
		{"none: a click on an edge", func() {
			x, y := centre(el, "e")
			el.Call("querySelector", "#e").Call("dispatchEvent", pointerAt("pointerdown", x, y, 70))
			win.Call("dispatchEvent", pointerAt("pointerup", x, y, 70))
			sv, se := h.Editor().SelectedCount()
			miss(sv == 0 && se == 1, "the edge selected")
		}},
		{"none: a hover", func() {
			x, y := centre(el, "b")
			el.Call("querySelector", "#b").Call("dispatchEvent", pointerWith("pointermove", x, y, 71, map[string]any{buttons: 0}))
			miss(h.Editor().Hover().Vertex == h.Document().VertexByID("b"), "b hovered")
		}},
		{"none: a wheel zoom", func() {
			x, y := drawingAt(el, 0.5, 0.5)
			view := h.Document().View()
			el.Call("querySelector", "svg").Call("dispatchEvent", win.Get("WheelEvent").New("wheel", obj(map[string]any{clientX: x, clientY: y, "deltaY": -100, bubbles: true, cancelable: true})))
			miss(h.Document().View() != view, "the view zoomed")
		}},
		{"none: Undo", func() {
			_, _ = h.Apply(gw.Command{Op: gw.Relabel, Vertex: h.Document().VertexByID("a"), Text: "undone"}) // discarded: Undo is what is checked
			miss(h.Undo(), "the relabel undone")
		}},
		{"none: Load", func() {
			d, err := doc.Decode([]byte(example), doc.Options{Schemas: doc.Builtin()})
			if err == nil {
				_ = h.Load(d) // discarded: a refusal makes no Gesture call either
			}
		}},
	}
}
