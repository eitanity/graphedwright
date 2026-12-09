package main

import (
	"errors"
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
	editLabels(el, h, t, r)
}

// editLabels checks the label input a host opens: EditLabel shows it
// over the vertex, focused and holding its label selected, as Enter on
// the vertex selected does; "Pump" and Enter relabel it, one undo step;
// a dead vertex is refused, reported, and nothing opens.
func editLabels(el js.Value, h *dom.Handle, t *host, r *report) {
	d := h.Document()
	a := d.VertexByID("a")
	input := el.Call("querySelector", "textarea.graphedwright-label")
	shown := func() string {
		if input.Get("style").Get("display").String() != "block" {
			return "hidden"
		}
		at := js.Global().Get("document").Get("activeElement").Equal(input)
		return strconv.Quote(input.Get("value").String()) + " selected " + strconv.Itoa(input.Get("selectionStart").Int()) + "-" + strconv.Itoa(input.Get("selectionEnd").Int()) + " focused " + strconv.FormatBool(at)
	}
	key := func(target js.Value, k string) {
		target.Call("dispatchEvent", js.Global().Get("KeyboardEvent").New("keydown", obj(map[string]any{keyField: k, bubbles: true})))
	}
	// The control: Enter on the vertex selected.
	errSel := h.Select([]gw.VertexIndex{a}, nil)
	key(el, "Enter")
	byEnter := shown()
	key(input, "Escape")
	editing := t.editing
	err := h.EditLabel(a)
	byHost := shown()
	input.Set("value", "Pump")
	key(input, "Enter")
	relabelled := d.Vertex(a).Label()
	undone := h.Undo()
	want := `"a" selected 0-1 focused true`
	r.check("EditLabel opens the input Enter opens, reported, and the text typed relabels the vertex, one undo step",
		errSel == nil && err == nil && undone && byEnter == want && byHost == want && t.editing == editing+1 && relabelled == "Pump" && d.Vertex(a).Label() == "a",
		"by Enter "+byEnter+", by the host "+byHost+", label "+relabelled+" then "+d.Vertex(a).Label()+" "+errText(errors.Join(errSel, err)))
	refused := len(t.refusals)
	err = h.EditLabel(99)
	r.check("EditLabel refuses a dead vertex, reported, and opens nothing", err != nil && len(t.refusals) == refused+1 && shown() == "hidden", shown()+" "+errText(err))
}
