package main

import (
	"strconv"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/dom"
	"code.eitanity.com/graphedwright/edit"
)

// selects checks a host's selection and reload: Select selects a vertex
// and an edge, draws and reports them and leaves the view, and refuses
// a dead element, reported, the selection kept; Reload keeps the view
// last drawn, where Load fits.
func selects(el js.Value, h *dom.Handle, t *host, r *report) {
	d := h.Document()
	errMode := h.SetMode(edit.Edit)
	errZoom := h.Zoom(2)
	view := d.View()
	a, e := d.VertexByID("a"), d.EdgeByID("e")
	err := h.Select([]gw.VertexIndex{a}, []gw.EdgeIndex{e})
	outlined := el.Call("querySelectorAll", "svg g.overlay .selection").Length()
	r.check("Select selects a vertex and an edge, drawn and reported, the view where it was",
		errMode == nil && errZoom == nil && err == nil && t.selected == "ae" && outlined > 0 && d.View() == view,
		"selected "+strconv.Quote(t.selected)+", outlines "+strconv.Itoa(outlined)+", view "+num(d.View().W)+" from "+num(view.W)+" "+errText(err))
	refused := len(t.refusals)
	err = h.Select([]gw.VertexIndex{99}, nil)
	sv, se := h.Editor().SelectedCount()
	r.check("Select refuses a dead element, reported, the selection kept", err != nil && len(t.refusals) == refused+1 && sv == 1 && se == 1,
		"selected "+strconv.Itoa(sv)+" and "+strconv.Itoa(se)+" "+errText(err))

	d2, err2 := doc.Decode([]byte(example), doc.Options{Schemas: doc.Builtin()})
	d3, err3 := doc.Decode([]byte(example), doc.Options{Schemas: doc.Builtin()})
	if err2 != nil || err3 != nil {
		r.check("decode", false, "")
		return
	}
	errReload := h.Reload(d2)
	kept := d2.View()
	errLoad := h.Load(d3)
	r.check("Reload keeps the view last drawn, and Load fits", errReload == nil && errLoad == nil && kept == view && d3.View() != view,
		"reloaded "+num(kept.W)+", loaded "+num(d3.View().W)+", was "+num(view.W)+" "+errText(errReload)+errText(errLoad))
}
