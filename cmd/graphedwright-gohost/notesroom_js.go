package main

import (
	"strconv"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/dom"
	"code.eitanity.com/graphedwright/layout"
	"code.eitanity.com/graphedwright/shapes"
	"code.eitanity.com/graphedwright/svg"
)

// notesRoom checks that a layout keeps room for the handle's annotations:
// top to bottom, of two events side by side with their names beside them,
// the second stands further off when the first has an annotation longer
// than its name, and where it stood once that is taken away.
func notesRoom(page js.Value, r *report) {
	const what = "a layout keeps room for an annotation drawn beside its shape"
	disc, _ := shapes.Named(shapes.DoubleCircle)
	k, err := gw.Compile(gw.Schema{
		Shapes:      []gw.ShapeDef{disc},
		VertexKinds: []gw.VertexKind{{Name: "event", Shape: gw.Provided, Size: disc.Box}},
	})
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	d, err := gw.New(k, gw.Caps{Vertices: 8, Edges: 8})
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	el := page.Call("createElement", "div")
	el.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:600px;height:300px")
	page.Get("body").Call("appendChild", el)
	defer page.Get("body").Call("removeChild", el)
	h, err := dom.Mount(el, d, dom.Options{IDPrefix: "nr-"}, &host{first: gw.None})
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	defer r.destroy(h)
	for range 2 {
		if _, err := h.Apply(gw.Command{Op: gw.AddVertex, Text: "trip"}); err != nil {
			r.check(what, false, err.Error())
			return
		}
	}
	var apart [3]float64
	for i, note := range [3]string{"", "2.64 a year, or 0.007 a day", ""} {
		err := h.Annotate([]svg.Annotation{{Text: note}}, nil)
		if err == nil {
			_, err = h.Layout(layout.Options{All: true}, gw.TopToBottom)
		}
		if err != nil {
			r.check(what, false, err.Error())
			return
		}
		apart[i] = d.Vertex(1).Pos().X - d.Vertex(0).Pos().X
	}
	f := func(x float64) string { return strconv.FormatFloat(x, 'f', 1, 64) }
	r.check(what, apart[0] > 0 && apart[1] >= apart[0]+100 && apart[2] == apart[0], "apart "+f(apart[0])+", with the annotation "+f(apart[1])+", without it again "+f(apart[2]))
}
