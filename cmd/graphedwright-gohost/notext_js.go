package main

import (
	"strconv"
	"strings"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/dom"
)

// noTextDoc is two boxes joined by an edge of a kind not edited in place.
const noTextDoc = `{"schema":"notext","vertices":[
 {"id":"a","kind":"box","label":"a","x":120,"y":100,"placed":true},
 {"id":"b","kind":"box","label":"b","x":360,"y":100,"placed":true}],
 "edges":[{"id":"e","kind":"plain","from":"a","to":"b"}]}`

// noText checks a kind not edited in place: a double-click on its edge,
// and a key typed with it selected, tell the host it was opened and show
// no input, and nothing is applied; a double-click on a vertex of a kind
// without it shows the input.
func noText(page js.Value, r *report) {
	const what = "a kind not edited in place is opened for the host, with no input and no command"
	k, err := gw.Compile(gw.Schema{
		VertexKinds: []gw.VertexKind{{Name: boxKind, Size: gw.Size{W: 80, H: 40}}},
		EdgeKinds:   []gw.EdgeKind{{Name: "plain", Arrow: true, NoText: true}},
	})
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	el := page.Call("createElement", "div")
	el.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:500px;height:200px")
	page.Get("body").Call("appendChild", el)
	defer page.Get("body").Call("removeChild", el)
	d, err := doc.Decode([]byte(noTextDoc), doc.Options{Schemas: []doc.Named{{Name: "notext", Kinds: k}}})
	t := &host{first: gw.None}
	var h *dom.Handle
	if err == nil {
		h, err = dom.Mount(el, d, dom.Options{IDPrefix: "gon-"}, t)
	}
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	t.h = h
	defer r.destroy(h)
	dbl := func(sel string) {
		target := el.Call("querySelector", sel)
		box := target.Call("getBoundingClientRect")
		x, y := box.Get("left").Float()+box.Get("width").Float()/2, box.Get("top").Float()+box.Get("height").Float()/2
		target.Call("dispatchEvent", js.Global().Get("MouseEvent").New("dblclick", obj(map[string]any{clientX: x, clientY: y, buttonField: 0, bubbles: true})))
	}
	shown := func() bool {
		return el.Call("querySelector", "textarea.graphedwright-label").Get("style").Get("display").String() != "none"
	}
	dbl("#e path")
	byClick, inputClick := strings.Join(t.opened, ","), shown()
	el.Call("dispatchEvent", js.Global().Get("KeyboardEvent").New("keydown", obj(map[string]any{keyField: "x", bubbles: true})))
	byKey, inputKey := strings.Join(t.opened, ","), shown()
	nothing := !d.CanUndo() && d.Edge(d.EdgeByID("e")).Label() == "" && t.editing == 0
	dbl("#a")
	control := shown() && t.editing == 1 && len(t.opened) == 2
	r.check(what, byClick == "e" && byKey == "e,e" && !inputClick && !inputKey && nothing && control,
		"opened by a double-click "+byClick+", then by a key "+byKey+"; input shown "+strconv.FormatBool(inputClick)+", "+strconv.FormatBool(inputKey)+
			"; nothing applied "+strconv.FormatBool(nothing)+"; the vertex's input "+strconv.FormatBool(control))
}
