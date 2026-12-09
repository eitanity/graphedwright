package main

import (
	"errors"
	"math"
	"strconv"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/doc"
	"code.eitanity.com/graphedwright/dom"
	"code.eitanity.com/graphedwright/edit"
)

// ownPaletteDoc is two boxes, unjoined, for a host with its own palette.
const ownPaletteDoc = `{"schema":"own","vertices":[
 {"id":"a","kind":"box","label":"a","x":120,"y":100,"placed":true},
 {"id":"b","kind":"box","label":"b","x":360,"y":100,"placed":true}],
 "edges":[]}`

// kindHost is a host that picks each new edge's kind itself: it turns an
// edge of the first kind, which the editor gives an edge drawn with no
// kind chosen, into one of the second, by follow-ups in the same undo
// step.
type kindHost struct {
	host
	from, to gw.VertexIndex // the ends of the edge taken out, until it is replaced
	replaced int
}

// Changed takes out a new edge of kind 0, then adds one of kind 1
// between its ends.
func (t *kindHost) Changed(ch gw.Change) (gw.Command, bool) {
	t.changed++
	d := t.h.Document()
	if t.from != gw.None {
		from, to := t.from, t.to
		t.from, t.to = gw.None, gw.None
		t.replaced++
		return gw.Command{Op: gw.AddEdge, Kind: 1, From: from, To: to, FromPort: gw.None, ToPort: gw.None}, true
	}
	for _, e := range ch.Edges {
		if x := d.Edge(e); x.Live() && x.Kind() == 0 && t.h.Editor().State() == edit.Idle {
			t.from, t.to = x.From(), x.To()
			return gw.Command{Op: gw.DeleteEdge, Edge: e}, true
		}
	}
	return gw.Command{}, false
}

// ownPalette checks a host with a palette of its own: mounted with
// NoPalette, the editor has no bar; Ghost outlines a kind under the
// pointer and clears it; Place adds a vertex under the point, selected,
// as one undo step, refused outside the drawing and in view mode; and an
// edge drawn from a vertex's outline takes the first kind that joins its
// ends, which the host turns into another in Changed, one undo step in
// all.
func ownPalette(page js.Value, r *report) {
	const what = "a host's own palette"
	k, err := gw.Compile(gw.Schema{
		VertexKinds: []gw.VertexKind{{Name: boxKind, Size: gw.Size{W: 80, H: 40}}, {Name: "pill", Shape: gw.Pill, Size: gw.Size{W: 96, H: 24}}},
		EdgeKinds:   []gw.EdgeKind{{Name: "seq", Arrow: true}, {Name: "msg", Arrow: true, Dashed: true}},
	})
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	el := page.Call("createElement", "div")
	el.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:500px;height:240px")
	page.Get("body").Call("appendChild", el)
	defer page.Get("body").Call("removeChild", el)
	d, err := doc.Decode([]byte(ownPaletteDoc), doc.Options{Schemas: []doc.Named{{Name: "own", Kinds: k}}})
	t := &kindHost{host: host{first: gw.None}, from: gw.None, to: gw.None}
	var h *dom.Handle
	if err == nil {
		h, err = dom.Mount(el, d, dom.Options{IDPrefix: "gop-", NoPalette: true}, t)
	}
	if err != nil {
		r.check(what, false, err.Error())
		return
	}
	t.h = h
	defer r.destroy(h)
	r.check("mounted with NoPalette, the editor has no palette bar",
		!el.Call("querySelector", ".graphedwright-palette").Truthy() && el.Call("querySelector", "svg").Truthy(), "")

	ghosts(el, h, r)
	places(el, h, t, r)
	hostKind(el, h, t, r)
}

// drawingAt is a client point in the drawing, its left and top and a
// fraction of its width and height across.
func drawingAt(el js.Value, fx, fy float64) (float64, float64) {
	b := el.Call("querySelector", ".graphedwright-drawing").Call("getBoundingClientRect")
	return b.Get("left").Float() + b.Get("width").Float()*fx, b.Get("top").Float() + b.Get("height").Float()*fy
}

// ghosts checks Ghost: a kind's outline under the pointer, on the grid,
// moved with it, and cleared by gw.None and by a point off the drawing.
func ghosts(el js.Value, h *dom.Handle, r *report) {
	outline := func() js.Value { return el.Call("querySelector", "svg .overlay .placing") }
	x, y := drawingAt(el, 0.5, 0.8)
	errIn := h.Ghost(1, x, y)
	g := outline()
	shown := g.Truthy() && g.Call("querySelector", "rect.ghost").Truthy()
	_, at, _ := h.Editor().Placing()
	onGrid := math.Mod(at.X, 8) == 0 && math.Mod(at.Y, 8) == 0
	var under bool
	if shown {
		b := g.Call("getBoundingClientRect")
		cx, cy := b.Get("left").Float()+b.Get("width").Float()/2, b.Get("top").Float()+b.Get("height").Float()/2
		under = math.Abs(cx-x) <= 8 && math.Abs(cy-y) <= 8
	}
	errMove := h.Ghost(1, x+40, y)
	_, at2, _ := h.Editor().Placing()
	moved := outline().Truthy() && at2.X > at.X
	errNone := h.Ghost(gw.None, 0, 0)
	cleared := !outline().Truthy()
	_ = h.Ghost(1, x, y) // discarded: in range, as above
	errOff := h.Ghost(1, -50, -50)
	off := !outline().Truthy()
	errBad := h.Ghost(7, x, y)
	r.check("Ghost outlines a kind under the pointer, on the grid, follows it, and goes with gw.None or off the drawing",
		errIn == nil && shown && onGrid && under && errMove == nil && moved && errNone == nil && cleared && errOff == nil && off && errBad != nil && !d0Changed(h),
		"shown "+strconv.FormatBool(shown)+" at "+num(at.X)+","+num(at.Y)+", under "+strconv.FormatBool(under)+", moved "+strconv.FormatBool(moved)+
			", cleared "+strconv.FormatBool(cleared)+", off "+strconv.FormatBool(off)+", bad kind "+errText(errBad)+errText(errIn)+errText(errMove)+errText(errNone)+errText(errOff))
}

// d0Changed reports whether the document holds anything to undo.
func d0Changed(h *dom.Handle) bool { return h.Document().CanUndo() }

// places checks Place: a vertex under the client point, selected and
// reported, one undo step, and the outline cleared; refused, adding
// nothing, outside the drawing and in view mode.
func places(el js.Value, h *dom.Handle, t *kindHost, r *report) {
	d := h.Document()
	live := d.LiveVertices()
	x, y := drawingAt(el, 0.5, 0.8)
	_ = h.Ghost(1, x, y) // discarded: in range
	changes := t.changed
	err := h.Place(1, x, y)
	v := gw.VertexIndex(d.VertexSlots() - 1) //nolint:gosec // the vertex just added, within the capacity
	var under bool
	if node := el.Call("querySelector", "#"+string(d.Vertex(v).ID())); node.Truthy() {
		b := node.Call("getBoundingClientRect")
		cx, cy := b.Get("left").Float()+b.Get("width").Float()/2, b.Get("top").Float()+b.Get("height").Float()/2
		under = math.Abs(cx-x) <= 8 && math.Abs(cy-y) <= 8
	}
	_, _, outlined := h.Editor().Placing()
	added := err == nil && d.LiveVertices() == live+1 && d.Vertex(v).Kind() == 1 && d.Vertex(v).Placed()
	reported := t.changed > changes && t.selected == string(d.Vertex(v).ID())
	ghostGone := !outlined && !el.Call("querySelector", "svg .overlay .placing").Truthy()
	undone := h.Undo() && d.LiveVertices() == live && !d.CanUndo()
	r.check("Place adds a vertex of the kind under the point, selected and reported, as one undo step, and clears the outline",
		added && under && reported && ghostGone && undone,
		"added "+strconv.FormatBool(added)+", under "+strconv.FormatBool(under)+", selected "+t.selected+", outline left "+strconv.FormatBool(outlined)+", undone "+strconv.FormatBool(undone)+errText(err))

	errOut := h.Place(1, -50, -50)
	errMode := h.SetMode(edit.View)
	errView := h.Place(1, x, y)
	if err := h.SetMode(edit.Edit); errMode == nil {
		errMode = err
	}
	errKind := h.Place(9, x, y)
	r.check("Place is refused outside the drawing, in view mode and for a kind not a vertex kind, adding nothing",
		errOut != nil && errors.Is(errView, edit.ErrView) && errKind != nil && errMode == nil && d.LiveVertices() == live && !d.CanUndo(),
		"outside"+errText(errOut)+", view"+errText(errView)+", kind"+errText(errKind)+", vertices "+strconv.Itoa(d.LiveVertices())+errText(errMode))
}

// hostKind checks an edge drawn from a vertex's outline with no edge
// kind chosen: it takes the first kind that joins its ends, which the
// host replaces by another in Changed, one undo step in all.
func hostKind(el js.Value, h *dom.Handle, t *kindHost, r *report) {
	d := h.Document()
	a := el.Call("querySelector", "#a")
	ab := a.Call("getBoundingClientRect")
	// On a's outline band, inside its right side.
	x, y := ab.Get("right").Float()-2, ab.Get("top").Float()+ab.Get("height").Float()/2
	bx, by := centre(el, "b")
	a.Call("dispatchEvent", pointerAt("pointerdown", x, y, 40))
	connecting := h.Editor().State() == edit.Connecting
	js.Global().Call("dispatchEvent", pointerAt("pointermove", (x+bx)/2, by, 40))
	js.Global().Call("dispatchEvent", pointerAt("pointermove", bx, by, 40))
	js.Global().Call("dispatchEvent", pointerAt("pointerup", bx, by, 40))
	kind, n := gw.KindIndex(gw.None), d.LiveEdges()
	if n == 1 {
		// bound: the edge slots
		for i := range d.EdgeSlots() {
			if e := d.Edge(gw.EdgeIndex(i)); e.Live() { //nolint:gosec // bounded by the capacity
				kind = e.Kind()
			}
		}
	}
	undone := h.Undo() && d.LiveEdges() == 0 && !d.CanUndo()
	r.check("an edge drawn with no kind chosen takes the first that joins its ends, and the host's Changed turns it into another, one undo step",
		connecting && t.replaced == 1 && n == 1 && kind == 1 && undone,
		"connecting "+strconv.FormatBool(connecting)+", replaced "+strconv.Itoa(t.replaced)+", edges "+strconv.Itoa(n)+" of kind "+strconv.Itoa(int(kind))+", undone "+strconv.FormatBool(undone))
}

// paletteDrag checks a drag from the palette bar: while the item is
// carried over the drawing, its kind's shape at its size is outlined
// under the pointer, and goes off the drawing; a drop over the drawing
// adds the vertex where the outline was; and a click on the button,
// let go where it was pressed, adds nothing and leaves no outline.
func paletteDrag(el js.Value, h *dom.Handle, r *report) {
	d := h.Document()
	item := el.Call("querySelector", ".graphedwright-palette .graphedwright-item")
	if !item.Truthy() {
		r.check("a palette drag outlines its kind under the pointer", false, "no palette item")
		return
	}
	outline := func() js.Value { return el.Call("querySelector", "svg .overlay .placing") }
	box := item.Call("getBoundingClientRect")
	bx, by := box.Get("left").Float()+2, box.Get("top").Float()+2
	x, y := drawingAt(el, 0.5, 0.5)
	before := d.LiveVertices()

	item.Call("dispatchEvent", pointerAt("pointerdown", bx, by, 41))
	pressedOnly := !outline().Truthy()
	js.Global().Call("dispatchEvent", pointerAt("pointermove", x, y, 41))
	g := outline()
	var under bool
	var w float64
	if g.Truthy() {
		b := g.Call("getBoundingClientRect")
		cx, cy := b.Get("left").Float()+b.Get("width").Float()/2, b.Get("top").Float()+b.Get("height").Float()/2
		under, w = math.Abs(cx-x) <= 8 && math.Abs(cy-y) <= 8, b.Get("width").Float()
	}
	_, at, _ := h.Editor().Placing()
	js.Global().Call("dispatchEvent", pointerAt("pointermove", bx, by, 41))
	offGone := !outline().Truthy()
	js.Global().Call("dispatchEvent", pointerAt("pointermove", x, y, 41))
	js.Global().Call("dispatchEvent", pointerAt("pointerup", x, y, 41))
	v := gw.VertexIndex(d.VertexSlots() - 1) //nolint:gosec // the vertex just added, within the capacity
	dropped := d.LiveVertices() == before+1 && d.Vertex(v).Pos() == at && !outline().Truthy()
	r.check("a palette drag outlines its kind under the pointer over the drawing, not off it, and drops where the outline was",
		pressedOnly && under && w > 0 && offGone && dropped,
		"no outline on the press "+strconv.FormatBool(pressedOnly)+", under "+strconv.FormatBool(under)+" "+num(w)+" wide, gone off the drawing "+strconv.FormatBool(offGone)+
			", dropped "+strconv.FormatBool(dropped)+" at "+num(d.Vertex(v).Pos().X)+","+num(d.Vertex(v).Pos().Y)+" for "+num(at.X)+","+num(at.Y))
	h.Undo()

	before = d.LiveVertices()
	item.Call("dispatchEvent", pointerAt("pointerdown", bx, by, 42))
	js.Global().Call("dispatchEvent", pointerAt("pointerup", bx, by, 42))
	r.check("a click on a vertex kind's button adds nothing and leaves the editor idle",
		d.LiveVertices() == before && h.Editor().State() == edit.Idle && !outline().Truthy(),
		"vertices "+strconv.Itoa(before)+" then "+strconv.Itoa(d.LiveVertices())+", state "+h.Editor().State().String())
}
