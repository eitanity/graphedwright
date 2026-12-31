package main

import (
	"errors"
	"math/rand/v2"
	"strconv"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/dom"
	"code.eitanity.com/graphedwright/edit"
	"code.eitanity.com/graphedwright/svg"
)

// inPlaceDoc has what an annotation is drawn in otherwise: kinds with
// compartments, with a label of lines or beside its shape, too long a
// label, a container, and weighted edges, over a stretch of drawing.
const inPlaceDoc = `{"schema":"inplace","vertices":[
 {"id":"a","kind":"box","label":"one\ntwo","x":80,"y":60,"placed":true},
 {"id":"b","kind":"box","label":"a label too long for its box, so cut","x":280,"y":60,"placed":true},
 {"id":"c","kind":"list","label":"list","x":480,"y":80,"placed":true,"attrs":{"items":"first\nsecond"}},
 {"id":"d","kind":"group","label":"group","x":180,"y":220,"placed":true},
 {"id":"f","kind":"gone","label":"no label drawn","x":480,"y":220,"placed":true}],
 "edges":[{"id":"ab","kind":"flow","label":"goes","from":"a","to":"b","weight":2},
 {"id":"bc","kind":"flow","from":"b","to":"c","weight":1},{"id":"df","kind":"link","from":"d","to":"f"}]}`

func inPlaceKinds() (*gw.Kinds, error) {
	return gw.Compile(gw.Schema{
		Icons:  []gw.IconDef{{Name: "flag", Box: gw.Size{W: 16, H: 16}, Paths: []gw.ShapePath{{D: "M 2 2 L 14 6 L 2 10 Z", Fill: true}}}},
		Shapes: []gw.ShapeDef{{Name: "bare", Box: gw.Size{W: 40, H: 40}, Label: gw.LabelNone, Paths: []gw.ShapePath{{D: "M 0 0 H 40 V 40 H 0 Z"}}}},
		VertexKinds: []gw.VertexKind{
			{Name: "box", Size: gw.Size{W: 100, H: 50}, NoteLines: 2},
			{Name: "list", Size: gw.Size{W: 120, H: 90}, Annotated: true, Attrs: []gw.AttrSpec{{Key: "items"}}, Compartments: []string{"items"}},
			{Name: "group", Size: gw.Size{W: 160, H: 80}, Container: true},
			{Name: "gone", Shape: gw.Provided, Size: gw.Size{W: 40, H: 40}},
		},
		EdgeKinds: []gw.EdgeKind{{Name: "flow", Arrow: true, Weighted: true}, {Name: "link"}},
	})
}

// inPlace checks that Annotate and SetMode keep the page's elements and
// draw what a whole drawing of the document would, over random
// annotations put on and taken off, and mode changes, one of them during
// a drag.
func inPlace(page js.Value, r *report) {
	const what = "Annotate and SetMode draw in place what a whole drawing has"
	k, err := inPlaceKinds()
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	d, err := doc.Decode([]byte(inPlaceDoc), doc.Options{Schemas: []doc.Named{{Name: "inplace", Kinds: k}}})
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	el := page.Call("createElement", "div")
	el.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:600px;height:300px")
	page.Get("body").Call("appendChild", el)
	defer page.Get("body").Call("removeChild", el)
	t := &host{first: gw.None}
	h, err := dom.Mount(el, d, dom.Options{IDPrefix: "ip-"}, t)
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	t.h = h
	defer r.destroy(h)
	errs := []error{h.Select([]gw.VertexIndex{0}, []gw.EdgeIndex{0})}
	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same annotations each time
	wrong := ""
	for i := range 200 { // bound: as said
		root := el.Call("querySelector", "svg")
		names := root.Call("querySelectorAll", "g.vertex, g.edge, text.label:not(.full), text.label:not(.full) tspan, .shape")
		if i%5 == 4 {
			errs = append(errs, h.SetMode([]edit.Mode{edit.View, edit.Edit}[rnd.IntN(2)]))
		} else {
			errs = append(errs, h.Annotate(randomNotes(rnd, d.VertexSlots()), randomNotes(rnd, d.EdgeSlots())))
		}
		lost := ""
		for j := range names.Length() { // bound: the elements
			if x := names.Index(j); !x.Get("isConnected").Bool() {
				lost += x.Get("outerHTML").String()
			}
		}
		if whole, same := asWhole(el, h); (lost != "" || !same) && wrong == "" {
			wrong = "step " + strconv.Itoa(i) + ", lost " + lost + ", drawn " + whole
		}
	}
	err = errors.Join(errs...)
	r.check(what, err == nil && wrong == "", errText(err)+" "+wrong)

	errEdit, errClear := h.SetMode(edit.Edit), h.Annotate(nil, nil)
	was := d.Vertex(0).Pos()
	press(el, "a", 50)
	js.Global().Call("dispatchEvent", pointerAt("pointermove", 300, 150, 50))
	dragged := d.Vertex(0).Pos() != was
	errView := h.SetMode(edit.View)
	back := d.Vertex(0).Pos() == was
	whole, same := asWhole(el, h)
	js.Global().Call("dispatchEvent", pointerAt("pointerup", 300, 150, 50))
	err = errors.Join(errEdit, errClear, errView)
	r.check("SetMode during a drag draws the vertex back where it was", err == nil && dragged && back && same, errText(err)+" dragged "+strconv.FormatBool(dragged)+", back "+strconv.FormatBool(back)+", drawn "+whole)
}

// asWhole reports whether the drawing in el is as one drawn whole, and
// is its markup with that one's when not. It leaves the one drawn whole.
func asWhole(el js.Value, h *dom.Handle) (string, bool) {
	now := el.Call("querySelector", "svg")
	kept := now.Call("cloneNode", true)
	parent := now.Get("parentNode")
	if err := h.SetTitle("", ""); err != nil { // draws it whole
		return err.Error(), false
	}
	drawn := parent.Call("querySelector", "svg")
	if drawn.Call("isEqualNode", kept).Bool() {
		return "", true
	}
	return kept.Get("outerHTML").String() + " whole " + drawn.Get("outerHTML").String(), false
}

// randomNotes is an annotation or none for each of n elements, of a few
// texts, classes, weights and icons.
func randomNotes(rnd *rand.Rand, n int) []svg.Annotation {
	notes := make([]svg.Annotation, n)
	for i := range notes { // bound: n
		if rnd.IntN(2) == 0 {
			continue
		}
		notes[i] = svg.Annotation{
			Text:   []string{"", "12%", "2.64 a year & more of it than fits"}[rnd.IntN(3)],
			Class:  []string{"", "hot", "label"}[rnd.IntN(3)],
			Weight: []float64{0, 1, 9}[rnd.IntN(3)],
			Icon:   []string{"", "flag"}[rnd.IntN(2)],
		}
	}
	return notes
}
