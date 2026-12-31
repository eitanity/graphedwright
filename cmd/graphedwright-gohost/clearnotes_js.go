package main

import (
	"errors"
	"strconv"
	"syscall/js"

	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/dom"
	"code.eitanity.com/graphedwright/edit"
	"code.eitanity.com/graphedwright/svg"
)

// clearDoc is a box with a line to each of three, left to right, the
// label of the level one just under the line above it, where that one's
// annotation goes.
const clearDoc = `{"schema":"basic","vertices":[
 {"id":"a","kind":"box","label":"a","x":60,"y":120,"placed":true},
 {"id":"b","kind":"box","label":"b","x":460,"y":70,"placed":true},
 {"id":"c","kind":"box","label":"c","x":460,"y":120,"placed":true},
 {"id":"d","kind":"box","label":"d","x":460,"y":240,"placed":true}],
 "edges":[{"id":"ab","kind":"arrow","from":"a","to":"b"},
 {"id":"ac","kind":"arrow","label":"probability","from":"a","to":"c"},
 {"id":"ad","kind":"arrow","label":"rest","from":"a","to":"d"}]}`

// clearNotes checks that Annotate keeps an edge's label and another
// edge's annotation that would be drawn over it clear of each other, by
// the texts' boxes in the page, and leaves a label clear of them; that a
// figure as long as the last or shorter moves nothing; and that during
// a gesture they wait for its end.
func clearNotes(page js.Value, r *report) {
	const what = "Annotate moves only what is over another text, and a figure no longer moves nothing"
	d, err := doc.Decode([]byte(clearDoc), doc.Options{Schemas: doc.Builtin()})
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	el := page.Call("createElement", "div")
	el.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:700px;height:360px")
	page.Get("body").Call("appendChild", el)
	defer page.Get("body").Call("removeChild", el)
	t := &host{}
	h, err := dom.Mount(el, d, dom.Options{IDPrefix: "cn-", DocIDPrefix: "cn-"}, t)
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	t.h = h
	defer r.destroy(h)
	ab, ac, ad := d.EdgeByID("ab"), d.EdgeByID("ac"), d.EdgeByID("ad")
	places := func() [3]float64 { return [3]float64{d.Edge(ab).LabelAt(), d.Edge(ac).LabelAt(), d.Edge(ad).LabelAt()} }
	was := places()
	annotate := func(text string) error {
		notes := make([]svg.Annotation, d.EdgeSlots())
		notes[ab].Text = text
		return h.Annotate(nil, notes)
	}

	// In a gesture, a text pressed on is not moved from under the pointer.
	x, y := press(el, "cn-a", 60)
	errHeld := annotate("12.25%")
	held := h.Editor().State() != edit.Idle && places() == was && textsMeet(el, "#cn-ac .label", "#cn-ab .annotation")
	js.Global().Call("dispatchEvent", pointerAt("pointerup", x, y, 60))
	moved := places()
	clear := h.Editor().State() == edit.Idle && moved != was && !textsMeet(el, "#cn-ac .label", "#cn-ab .annotation")
	r.check("a label and an annotation drawn over it during a gesture are moved apart at its end", errHeld == nil && held && clear,
		errText(errHeld)+" held "+strconv.FormatBool(held)+", clear "+strconv.FormatBool(clear))

	err = errors.Join(annotate("99.75%"), annotate("1%"), annotate("12.25%"))
	r.check(what, err == nil && clear && places() == moved && moved[2] == was[2] && !textsMeet(el, "#cn-ac .label", "#cn-ab .annotation"),
		errText(err)+" at "+num(places()[0])+", "+num(places()[1])+" and "+num(places()[2]))

	// Loaded again, with nothing under way, they move at once.
	err = errors.Join(h.Load(d), annotate("12.25%"))
	r.check("Annotate after Load moves them apart at once", err == nil && !textsMeet(el, "#cn-ac .label", "#cn-ab .annotation"), errText(err))
}

// textsMeet reports whether the texts two selectors find in el are drawn
// one over the other, by more than the room over and under the letters
// in a line's box.
func textsMeet(el js.Value, a, b string) bool {
	x, y := el.Call("querySelector", a), el.Call("querySelector", b)
	p, q := x.Call("getBoundingClientRect"), y.Call("getBoundingClientRect")
	f := func(r js.Value, side string) float64 { return r.Get(side).Float() }
	return f(p, "left") < f(q, "right") && f(q, "left") < f(p, "right") && f(p, "top")+lineRoom < f(q, "bottom") && f(q, "top")+lineRoom < f(p, "bottom")
}

// lineRoom is the room over and under the letters in a line's box, in
// pixels.
const lineRoom = 3
