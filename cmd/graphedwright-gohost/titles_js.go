package main

import (
	"bytes"
	"strings"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/dom"
)

// titles checks the palette's items: each draws its kind's glyph beside
// its title, which names it, with its hint as the tooltip; a kind
// without them shows its name and the tooltip of before; edge kinds of
// one title have one item; and a document of a kind with a title still
// holds its name.
func titles(page js.Value, r *report) {
	const what = "the palette's titles"
	k, err := gw.Compile(gw.Schema{
		VertexKinds: []gw.VertexKind{
			{Name: "task", Title: "Task", Hint: "a unit of work", Size: gw.Size{W: 120, H: 40}},
			{Name: "gate", Shape: gw.Diamond, Size: gw.Size{W: 60, H: 60}},
		},
		EdgeKinds: []gw.EdgeKind{
			{Name: "flow", Title: "Sequence flow", Hint: "the order things happen in", Arrow: true, From: []gw.KindIndex{0}, To: []gw.KindIndex{0}},
			{Name: "finish", Title: "Sequence flow", Arrow: true, From: []gw.KindIndex{0}, To: []gw.KindIndex{1}},
			{Name: "plain", Dashed: true},
		},
	})
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	el := page.Call("createElement", "div")
	el.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:600px;height:300px")
	page.Get("body").Call("appendChild", el)
	defer page.Get("body").Call("removeChild", el)
	d, err := doc.Decode([]byte(`{"schema":"titled"}`), doc.Options{Schemas: []doc.Named{{Name: "titled", Kinds: k}}})
	var h *dom.Handle
	if err == nil {
		h, err = dom.Mount(el, d, dom.Options{IDPrefix: "tt-"}, &host{first: gw.None})
	}
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	defer r.destroy(h)
	items := el.Call("querySelectorAll", ".graphedwright-palette .graphedwright-item")
	var got []string
	glyphs := 0
	for i := range items.Length() {
		b := items.Index(i)
		got = append(got, b.Get("textContent").String()+"|"+b.Call("getAttribute", "aria-label").String()+"|"+b.Get("title").String())
		if g := b.Call("querySelector", "svg.graphedwright-glyph"); g.Truthy() && g.Call("querySelector", ".shape, path").Truthy() {
			if box := g.Call("getBoundingClientRect"); box.Get("width").Float() == 28 && box.Get("height").Float() == 16 {
				glyphs++
			}
		}
	}
	want := []string{
		"Task|Task|a unit of work",
		"gate|gate|drag onto the drawing",
		"Sequence flow|Sequence flow|the order things happen in",
		"plain|plain|draw new edges as plain; press again to let the shapes choose",
	}
	r.check("a palette item shows its kind's title, named by it, its hint the tooltip, and the name and tooltip of before without them; edge kinds of one title share an item",
		strings.Join(got, "; ") == strings.Join(want, "; "), strings.Join(got, "; "))
	r.check("each palette item draws its kind's glyph, 28 by 16", glyphs == len(want), "glyphs "+strings.Repeat("|", glyphs))

	_, errAdd := h.Apply(gw.Command{Op: gw.AddVertex, Kind: 0, Text: "Review"})
	var saved bytes.Buffer
	errSave := doc.Encode(h.Document(), "titled", &saved)
	r.check("a document of a titled kind holds its name", errAdd == nil && errSave == nil && strings.Contains(saved.String(), `"kind":"task"`) && !strings.Contains(saved.String(), "Task"), saved.String())
}
