// Package svg draws a graph document as SVG text and answers which
// element a point hits, from the same geometry. It writes no DOM: the
// text goes to any io.Writer, the same on every target, so a drawing
// can be frozen and diffed.
package svg

import (
	"io"
	"math"

	gw "code.eitanity.com/graphedwright"
)

// Mode is what the drawing is for: looking at, or editing.
type Mode uint8

// The modes.
const (
	View Mode = iota
	Edit
)

// String is the mode as the drawing's data-mode has it: edit or view.
func (m Mode) String() string {
	if m == Edit {
		return "edit"
	}
	return "view"
}

// KindClassPrefix goes before a kind's name in the class of each of its
// elements and arrowheads. None of the renderer's own classes starts
// with it, so a kind of any name, "port" or "overlay" among them, is
// styled and found as that kind alone.
const KindClassPrefix = "kind-"

// kindClass writes the class of a kind's elements: the prefix, then the
// name with anything but letters, digits, '-' and '_' as '_'.
func (r *Renderer) kindClass(name string) {
	r.o.Str(KindClassPrefix)
	r.o.Name(name)
}

// Annotation is a figure drawn on an element for one render: under a
// vertex's label, or at an edge's midpoint. Class joins the element's
// classes. On an edge, a Weight above zero sets the stroke width in
// place of the edge's own. On a vertex, Icon names an icon the schema
// declares, drawn after the label's last line with the class flag, the
// two centred together; under a shape without a label, it starts the
// annotation's line. A name the schema does not declare draws nothing.
type Annotation struct {
	Text   string
	Class  string
	Weight float64
	Icon   string
}

// Options shape one render. VertexNotes and EdgeNotes are indexed by
// vertex and edge; a missing or empty entry draws nothing. CharWidth is
// the estimated width of one character of a label at the default font,
// 7 units when not positive; FontSize the label's size, 12 when not
// positive. Selected vertices and edges are outlined in the overlay in
// edit mode.
type Options struct {
	Mode          Mode
	Title, Desc   string
	VertexNotes   []Annotation
	EdgeNotes     []Annotation
	CharWidth     float64
	FontSize      float64
	Selection     Selection   // what the overlay outlines, in edit mode; nil for nothing
	DefaultWeight float64     // the stroke width of an unweighted edge, 1.5 when zero
	Style         string      // a stylesheet embedded in the drawing; "" for none
	Ghost         [2]gw.Point // a line the overlay draws, from a port to the pointer, in edit mode
	HasGhost      bool
	Marquee       gw.Viewport // a box the overlay draws, in edit mode
	HasMarquee    bool
	Target        gw.VertexIndex // a vertex the overlay rings as where an edge can start or end, in edit mode
	HasTarget     bool
	Handle        gw.VertexIndex // a vertex the overlay draws the resize handle of, in edit mode
	HasHandle     bool
	Hover         gw.VertexIndex // a vertex the overlay draws the cut texts of in full, in either mode
	HasHover      bool
	// Placing is a vertex kind the overlay outlines, in edit mode, as a
	// vertex of it would be added: its shape at the size a new vertex of
	// it takes, centred on PlacingAt.
	Placing    gw.KindIndex
	PlacingAt  gw.Point
	HasPlacing bool
	// NoFullText writes a cut text without its full text after it, for
	// the stylesheet to show on hover; its title still holds it.
	NoFullText bool
	// IDPrefix goes before the IDs the renderer makes, the title's and
	// the arrowheads', so that two drawings in one page do not share
	// them; DocIDPrefix goes before each vertex's and edge's ID, so that
	// a document cannot take an ID the page uses. Both are written as
	// tokens: letters, digits, '-' and '_', anything else as '_'.
	IDPrefix    string
	DocIDPrefix string
	// Focus, when not nil, marks by index the vertices in focus: the
	// others, and the edges not between two in focus, are drawn dimmed
	// (the class dim), or with FocusHide not at all. A fold is in focus
	// when it is marked; gw.Document.Around marks what to give it, and
	// the editor's Focus marks a fold for what it holds.
	Focus     []bool
	FocusHide bool
	// Symbols makes the drawing a graphics document a screen reader
	// walks, named by the title and described by the description, in
	// place of one image: each vertex and edge a graphics symbol named
	// by its kind and label, the overlay hidden from it.
	Symbols bool
}

// inFocus reports whether vertex v is in the focus, or there is none.
func (opts *Options) inFocus(v gw.VertexIndex) bool {
	return opts.Focus == nil || int(v) < len(opts.Focus) && v >= 0 && opts.Focus[v]
}

// edgeInFocus reports whether an edge as drawn joins two vertices in
// the focus, or there is none.
func (opts *Options) edgeInFocus(e shown) bool {
	return opts.inFocus(e.From()) && opts.inFocus(e.To())
}

// vertexShown reports whether vertex v is written: not hidden in a
// fold, and in the focus or the focus not hiding.
func vertexShown(d *gw.Document, opts *Options, v gw.VertexIndex) bool {
	return !d.Hidden(v) && (!opts.FocusHide || opts.inFocus(v))
}

// edgeShown reports whether edge e is written: drawn (EdgeDrawn), and in
// the focus or the focus not hiding.
func edgeShown(d *gw.Document, opts *Options, e gw.EdgeIndex) bool {
	return EdgeDrawn(d, e) && (!opts.FocusHide || opts.edgeInFocus(shownEdge(d, e)))
}

// Selection is what the overlay outlines: the vertices and edges it
// names by position, from 0 to the counts. An edit.Editor is one; a
// caller that draws a selection of its own gives a Selected. The
// renderer reads it while it draws, and draws no more than the
// document's capacities.
type Selection interface {
	SelectedCount() (vertices, edges int)
	SelectedVertex(i int) gw.VertexIndex
	SelectedEdge(i int) gw.EdgeIndex
}

// Selected is a Selection the caller holds: the vertices and edges in V
// and E.
type Selected struct {
	V []gw.VertexIndex
	E []gw.EdgeIndex
}

// SelectedCount is the number of vertices and edges.
func (s Selected) SelectedCount() (vertices, edges int) { return len(s.V), len(s.E) }

// SelectedVertex is the ith vertex, or None out of range.
func (s Selected) SelectedVertex(i int) gw.VertexIndex {
	if i < 0 || i >= len(s.V) {
		return gw.None
	}
	return s.V[i]
}

// SelectedEdge is the ith edge, or None out of range.
func (s Selected) SelectedEdge(i int) gw.EdgeIndex {
	if i < 0 || i >= len(s.E) {
		return gw.None
	}
	return s.E[i]
}

// Renderer holds the output buffer; one can render any number of
// documents, one at a time, without allocating.
type Renderer struct {
	o *out
	// expand is set while the overlay writes the hovered vertex's cut
	// texts in full, at its centre: its texts are walked as the
	// vertex draws them, and only those cut are written.
	expand bool
	centre gw.Point
	// turn is set while an edge's texts are written turned to read up
	// along its run (turnedLabels).
	turn bool
	// lines is the most lines of a text formatted writes, the last cut
	// with an ellipsis when it has more; 0 for all.
	lines int
	// wrapped is a vertex's annotation, wrapped (wrapNote).
	wrapped []byte
	// The text read from the document, copied out of it: the label
	// written, a compartment's value, and an ID, a key or a value, each
	// in a buffer of the document's label capacity (room).
	lab, comp, scratch []byte
}

// Render writes the whole document.
func (r *Renderer) Render(d *gw.Document, opts Options, w io.Writer) error {
	o := r.o
	o.Reset(w)
	r.room(d)
	opts = opts.filled()
	viewBox(o, d)
	o.Str(` class="graphedwright" data-mode="`)
	o.Str(opts.Mode.String())
	o.Byte('"')
	documentRole(o, &opts)
	o.Str(`><title id="`)
	o.Name(opts.IDPrefix)
	o.Str(`graphedwright-title">`)
	o.Text(opts.Title)
	o.Str(`</title>`)
	descOpen(o, &opts)
	o.Text(opts.Desc)
	o.Str(`</desc>`)
	if opts.Style != "" {
		o.Str(`<style>`)
		o.Text(opts.Style)
		o.Str(`</style>`)
	}
	r.defs(d, opts.IDPrefix)
	maxW := maxWeight(d, opts)
	// Containers first, each before what it holds and the one beside it
	// with all it holds, so that what they hold and the edges between
	// draw over them, and two that overlap do not interleave.
	o.Str(`<g class="containers">`)
	for at := range d.Containers().Len() {
		if v := d.Containers().At(at); vertexShown(d, &opts, v) {
			r.vertex(d, opts, v)
		}
	}
	o.Str(`</g><g class="edges">`)
	for i := range d.EdgeSlots() {
		if edgeShown(d, &opts, gw.EdgeIndex(i)) { //nolint:gosec // bounded by the capacity
			r.edge(d, opts, gw.EdgeIndex(i), maxW) //nolint:gosec // bounded by the capacity
		}
	}
	o.Str(`</g><g class="vertices">`)
	for i := range d.VertexSlots() {
		v := gw.VertexIndex(i) //nolint:gosec // bounded by the capacity
		if d.Vertex(v).Live() && !d.Kinds().Vertex(d.Vertex(v).Kind()).Container() && vertexShown(d, &opts, v) {
			r.vertex(d, opts, v)
		}
	}
	o.Str(`</g>`)
	r.overlay(d, opts, maxW)
	o.Str(`</svg>`)
	o.Byte('\n')
	o.Flush()
	return o.Err()
}

// viewBox opens the root element with its viewBox: the document's
// viewport, or, when it has none it can use, the drawing's bounds with
// their own size as its width and height, a unit to a pixel, so that a
// drawing is not scaled up to fill what it is shown in.
func viewBox(o *out, d *gw.Document) {
	view, sized := d.View(), false
	if !usable(view) {
		view, sized = bounds(d), true
	}
	o.Str(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="`)
	o.Point(view.X, view.Y)
	o.Byte(' ')
	o.Point(view.W, view.H)
	o.Byte('"')
	if sized {
		o.NumAttr("width", view.W)
		o.NumAttr("height", view.H)
	}
}

// RenderVertex writes one vertex's element alone, for a host that
// replaces it in place; for a vertex hidden in a fold, or out of a
// focus that hides, which is not drawn, nothing.
func (r *Renderer) RenderVertex(d *gw.Document, opts Options, v gw.VertexIndex, w io.Writer) error {
	r.o.Reset(w)
	r.room(d)
	if vertexShown(d, &opts, v) {
		r.vertex(d, opts.filled(), v)
	}
	r.o.Flush()
	return r.o.Err()
}

// RenderOverlay writes the overlay group alone, for a host that
// replaces it after a selection change.
func (r *Renderer) RenderOverlay(d *gw.Document, opts Options, w io.Writer) error {
	r.o.Reset(w)
	r.room(d)
	opts = opts.filled()
	r.overlay(d, opts, maxWeight(d, opts))
	r.o.Flush()
	return r.o.Err()
}

// RenderEdge writes one edge's element alone; for one that is not drawn
// (EdgeDrawn), or is out of a focus that hides, nothing.
func (r *Renderer) RenderEdge(d *gw.Document, opts Options, e gw.EdgeIndex, w io.Writer) error {
	r.o.Reset(w)
	r.room(d)
	opts = opts.filled()
	if edgeShown(d, &opts, e) {
		r.edge(d, opts, e, maxWeight(d, opts))
	}
	r.o.Flush()
	return r.o.Err()
}

// defaultCharWidth is the estimated width of a character of a label when
// the host gives none.
const defaultCharWidth = 7

// filled puts the defaults in the zero options.
func (opts Options) filled() Options {
	if !(opts.CharWidth > 0) {
		opts.CharWidth = defaultCharWidth
	}
	if !(opts.FontSize > 0) {
		opts.FontSize = defaultFontSize
	}
	if !(opts.DefaultWeight > 0) {
		opts.DefaultWeight = defaultStroke
	}
	return opts
}

// defs writes an arrowhead marker for every edge kind with an arrow,
// and a tail marker for every one with a tail, named by the kind's
// index.
func (r *Renderer) defs(d *gw.Document, prefix string) {
	o := r.o
	o.Str(`<defs>`)
	kinds := d.Kinds()
	// bound: the edge kinds
	for i := range kinds.EdgeKinds() {
		k := kinds.Edge(gw.KindIndex(i)) //nolint:gosec // bounded by the kinds
		r.tailMarker(i, k, prefix)
		r.arrowMarker(i, k, prefix)
	}
	if kinds.Icons() > 0 {
		r.iconSymbols(kinds, prefix)
	}
	o.Str(`</defs>`)
}

// arrowMarker writes the marker of edge kind i's arrowhead, if it has
// one.
func (r *Renderer) arrowMarker(i int, k gw.EdgeKindView, prefix string) {
	if !k.Arrow() {
		return
	}
	o := r.o
	o.Str(`<marker id="`)
	o.Name(prefix)
	o.Str(`arrow-`)
	o.Int(i)
	o.Str(`" class="arrowhead `)
	r.kindClass(k.Name())
	switch k.Head() {
	case gw.FilledHead:
		o.Str(`" viewBox="0 0 10 10" refX="1" refY="5" markerWidth="10" markerHeight="10" markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z"/></marker>`)
	case gw.OpenHead:
		// The edge runs to the tip, so the tip is the reference.
		o.Str(` open" viewBox="0 0 10 10" refX="10" refY="5" markerWidth="10" markerHeight="10" markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10"/></marker>`)
	case gw.HollowHead:
		o.Str(` hollow" viewBox="-1 -1 12 12" refX="1" refY="5" markerWidth="12" markerHeight="12" markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z"/></marker>`)
	case gw.TypedHead:
		o.Str(` hollow typed" viewBox="-1 -1 12 12" refX="1" refY="5" markerWidth="12" markerHeight="12" markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z"/><circle cx="3" cy="3.5" r="1.1"/><circle cx="3" cy="6.5" r="1.1"/></marker>`)
	case gw.BarHead:
		// The bar crosses the stroke just before the base.
		o.Str(` hollow bar" viewBox="-4 -1 15 12" refX="1" refY="5" markerWidth="15" markerHeight="12" markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z"/><path d="M -3 0 L -3 10"/></marker>`)
	}
}

// tailMarker writes the marker of edge kind i's tail, if it has one. It
// is drawn at the stroke's start, which stops the tail's length short
// of the source (way.started), and points back along the edge, so the
// tail spans from there to the source's outline.
func (r *Renderer) tailMarker(i int, k gw.EdgeKindView, prefix string) {
	if k.Tail() == gw.NoTail {
		return
	}
	o := r.o
	o.Str(`<marker id="`)
	o.Name(prefix)
	o.Str(`tail-`)
	o.Int(i)
	o.Str(`" class="tail `)
	r.kindClass(k.Name())
	switch k.Tail() {
	case gw.FilledDiamond:
		o.Str(`" viewBox="-1 -1 14 12" refX="0" refY="5" markerWidth="14" markerHeight="12" markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M 0 5 L 6 0 L 12 5 L 6 10 z"/></marker>`)
	case gw.HollowDiamond:
		o.Str(` hollow" viewBox="-1 -1 14 12" refX="0" refY="5" markerWidth="14" markerHeight="12" markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M 0 5 L 6 0 L 12 5 L 6 10 z"/></marker>`)
	case gw.CircledPlus:
		o.Str(` plus" viewBox="-1 -1 12 12" refX="0" refY="5" markerWidth="12" markerHeight="12" markerUnits="userSpaceOnUse" orient="auto-start-reverse"><circle cx="5" cy="5" r="5"/><path d="M 0 5 L 10 5 M 5 0 L 5 10"/></marker>`)
	case gw.NoTail: // returned above
	}
}

// maxWeight is the largest weight among live weighted edges and their
// annotations, for the stroke scale; 1 when there is none.
func maxWeight(d *gw.Document, opts Options) float64 {
	m := 0.0
	for i := range d.EdgeSlots() {
		e := d.Edge(gw.EdgeIndex(i)) //nolint:gosec // bounded by the capacity
		if !e.Live() || !d.Kinds().Edge(e.Kind()).Weighted() {
			continue
		}
		w := e.Weight()
		if i < len(opts.EdgeNotes) && noteWeight(opts.EdgeNotes[i].Weight) {
			w = opts.EdgeNotes[i].Weight
		}
		if w > m {
			m = w
		}
	}
	if m <= 0 {
		return 1
	}
	return m
}

// noteWeight reports whether an annotation's weight is one to draw:
// positive and within gw.MaxCoord, as an edge's own is. NaN and the
// infinities are not, and the edge keeps its own weight.
func noteWeight(w float64) bool { return w > 0 && w <= gw.MaxCoord }

// strokeWidth is an edge's stroke width: the default, or for a weighted
// edge 1 to 7 by its weight against the largest.
func strokeWidth(d *gw.Document, opts Options, i int, maxW float64) float64 {
	e := d.Edge(gw.EdgeIndex(i)) //nolint:gosec // bounded by the capacity
	if !d.Kinds().Edge(e.Kind()).Weighted() {
		return opts.DefaultWeight
	}
	w := e.Weight()
	if i < len(opts.EdgeNotes) && noteWeight(opts.EdgeNotes[i].Weight) {
		w = opts.EdgeNotes[i].Weight
	}
	if w <= 0 {
		return 1
	}
	return 1 + 6*w/maxW
}

// edge writes one edge: its group with the kind's class, the data
// attributes, the path with its arrow and width, and its label and
// annotation at the midpoint.
func (r *Renderer) edge(d *gw.Document, opts Options, i gw.EdgeIndex, maxW float64) {
	o := r.o
	e := d.Edge(i)
	kind := d.Kinds().Edge(e.Kind())
	note := noteOf(opts.EdgeNotes, int(i))
	o.Str(`<g class="edge `)
	r.kindClass(kind.Name())
	if kind.Dashed() {
		o.Str(" dashed")
	}
	if note.Class != "" {
		o.Byte(' ')
		o.Name(note.Class)
	}
	merged := r.edgeMarks(d, opts, i)
	o.Str(`" id="`)
	o.Name(opts.DocIDPrefix)
	r.scratch = e.CopyID(r.scratch)
	o.AttrBytes(r.scratch)
	o.Str(`" data-kind="`)
	o.Attr(kind.Name())
	r.mergedAttr(merged)
	o.Str(`" data-from="`)
	r.scratch = d.Vertex(e.From()).CopyID(r.scratch)
	o.AttrBytes(r.scratch)
	o.Str(`" data-to="`)
	r.scratch = d.Vertex(e.To()).CopyID(r.scratch)
	o.AttrBytes(r.scratch)
	o.Byte('"')
	if opts.Symbols {
		r.symbol(d, gw.None, i)
	}
	r.dataAttrs(e.Attrs())
	o.Byte('>')
	w := wayOf(d, i)
	f := w.f
	end, drop := w.shortened(kind)
	r.path(f, w.route, w.started(kind), w.drawn(drop), end)
	width := strokeWidth(d, opts, int(i), maxW)
	o.NumAttr("stroke-width", width)
	r.markers(kind, e.Kind(), opts.IDPrefix)
	o.Str(`/>`)
	mid := w.middle(w.route)
	r.mergedCount(merged, mid, width)
	if c, ok := w.turnedAt(mid, turnedLength(d, i)); ok {
		r.turnedLabels(d, kind, e, note, gw.Point{X: mid.X, Y: c}, width, w.side(), opts)
		o.Str(`</g>`)
		return
	}
	if f.down {
		r.besideLabels(d, kind, e, note, mid, width, w.side(), opts)
		o.Str(`</g>`)
		return
	}
	r.levelLabels(d, kind, e, note, mid, width, w.side(), opts)
	o.Str(`</g>`)
}

// markers writes the path's tail and arrowhead markers, the kind's.
func (r *Renderer) markers(kind gw.EdgeKindView, k gw.KindIndex, prefix string) {
	o := r.o
	if kind.Tail() != gw.NoTail {
		o.Str(` marker-start="url(#`)
		o.Name(prefix)
		o.Str(`tail-`)
		o.Int(int(k))
		o.Str(`)"`)
	}
	if kind.Arrow() {
		o.Str(` marker-end="url(#`)
		o.Name(prefix)
		o.Str(`arrow-`)
		o.Int(int(k))
		o.Str(`)"`)
	}
}

// edgeMarks writes edge i's classes for a fold and a focus: merged
// when it is drawn for several, dim out of the focus. It returns how
// many it is drawn for.
func (r *Renderer) edgeMarks(d *gw.Document, opts Options, i gw.EdgeIndex) int {
	_, merged := Merged(d, i)
	if merged > 1 {
		r.o.Str(" merged")
	}
	if !opts.edgeInFocus(shownEdge(d, i)) {
		r.o.Str(" dim")
	}
	return merged
}

// mergedAttr writes, within the edge's opening tag, how many edges it is
// drawn for, when more than one.
func (r *Renderer) mergedAttr(merged int) {
	if merged > 1 {
		r.o.Str(`" data-merged="`)
		r.o.Int(merged)
	}
}

// mergedCount writes the number of edges one is drawn for, when more
// than one, above its middle.
func (r *Renderer) mergedCount(merged int, mid gw.Point, width float64) {
	if merged > 1 {
		r.count(merged, mid.X, mid.Y-float64(width/2)-4)
	}
}

// count writes the number a folded container holds, or of the edges
// drawn as one, centred at (x, y).
func (r *Renderer) count(n int, x, y float64) {
	o := r.o
	o.Str(`<text class="count"`)
	o.NumAttr("x", x)
	o.NumAttr("y", y)
	o.Str(` text-anchor="middle">`)
	o.Int(n)
	o.Str(`</text>`)
}

// levelLabels writes an edge's texts for a left-to-right flow: the
// stereotype and then the label above the stroke at the middle, the
// annotation below it; on side -1, for a lane below the others, the
// other way about, so that they are outside the lanes.
func (r *Renderer) levelLabels(d *gw.Document, kind gw.EdgeKindView, e gw.EdgeView, note Annotation, mid gw.Point, width, side float64, opts Options) {
	above, below := mid.Y-float64(width/2)-4, mid.Y+float64(width/2)+opts.FontSize
	near, step, far := above, -opts.FontSize, below
	if side < 0 {
		near, step, far = below, opts.FontSize, above
	}
	if kind.Stereotype() != "" {
		r.label("stereotype", kind.Stereotype(), mid.X, near, 0, opts)
		near += step
	}
	if runes, lines, _ := gw.IconLabelLines(kind.LabelFormat(), r.edgeLabel(e), e.Attrs()); runes > 0 {
		// Above the stroke, its last line is the nearest.
		if side >= 0 {
			near -= gw.MoreLines(lines)
		}
		r.edgeText(d, kind, e, mid.X, near, "middle", opts)
	}
	if note.Text != "" {
		r.label("annotation", note.Text, mid.X, far, 0, opts)
	}
}

// besideLabels writes an edge's texts for a top-to-bottom flow, whose
// edges mostly run down: the label to the right of the stroke at the
// middle, the stereotype above the label, the annotation to the left;
// on side -1, for a lane left of the others, the other way about.
func (r *Renderer) besideLabels(d *gw.Document, kind gw.EdgeKindView, e gw.EdgeView, note Annotation, mid gw.Point, width, side float64, opts Options) {
	x, other, y := mid.X+float64(width/2)+4, mid.X-float64(width/2)-4, mid.Y+opts.FontSize/3
	anchor, otherAnchor := anchorStart, anchorEnd
	if side < 0 {
		x, other, anchor, otherAnchor = other, x, otherAnchor, anchor
	}
	above := y
	if runes, lines, _ := gw.IconLabelLines(kind.LabelFormat(), r.edgeLabel(e), e.Attrs()); runes > 0 {
		// Its lines centred on the middle, the stereotype over them.
		first := y - float64(gw.MoreLines(lines)/2)
		r.edgeText(d, kind, e, x, first, anchor, opts)
		above = first - opts.FontSize
	}
	if kind.Stereotype() != "" {
		r.labelAt("stereotype", kind.Stereotype(), x, above, 0, anchor, opts)
	}
	if note.Text != "" {
		r.labelAt("annotation", note.Text, other, y, 0, otherAnchor, opts)
	}
}

// turnedLabels writes an edge's texts for a top-to-bottom flow turned
// to read up along its run, centred on at: the label beside the stroke
// on the right, the stereotype beyond it, the annotation on the left;
// on side -1 the other way about.
func (r *Renderer) turnedLabels(d *gw.Document, kind gw.EdgeKindView, e gw.EdgeView, note Annotation, at gw.Point, width, side float64, opts Options) {
	// A turned text's glyphs stand left of its baseline by the font's
	// ascent, some three quarters of its size, and its descent right.
	right := at.X + float64(width/2) + 4 + float64(opts.FontSize*3/4)
	left := at.X - float64(width/2) - 4 - float64(opts.FontSize/4)
	near, step, far := right, opts.FontSize, left
	if side < 0 {
		near, step, far = left, -opts.FontSize, right
	}
	r.turn = true
	if runes, lines, _ := gw.IconLabelLines(kind.LabelFormat(), r.edgeLabel(e), e.Attrs()); runes > 0 {
		// A turned text's lines go right, each a line under the one
		// before as it reads, so on the left the first is the furthest.
		more := gw.MoreLines(lines)
		if side < 0 {
			near -= more
		}
		r.edgeText(d, kind, e, near, at.Y, "middle", opts)
		if side >= 0 {
			near += more
		}
		near += step
	}
	if kind.Stereotype() != "" {
		r.label("stereotype", kind.Stereotype(), near, at.Y, 0, opts)
	}
	if note.Text != "" {
		r.label("annotation", note.Text, far, at.Y, 0, opts)
	}
	r.turn = false
}

// path writes the opening of an edge's path element with its route
// from a through the bends to b, leg by leg, each worked out in the
// frame and written back in the document's axes.
func (r *Renderer) path(f frame, route gw.Route, a gw.Point, bends gw.PointList, b gw.Point) {
	o := r.o
	o.Str(`<path d="M `)
	o.Point(a.X, a.Y)
	across, down := ` H `, ` V `
	if f.down {
		across, down = down, across
	}
	for k := range bends.Len() + 1 {
		p, q := leg(a, bends, b, k)
		p, q = f.t(p), f.t(q)
		switch legRoute(route, bends.Len() > 0, p, q) {
		case gw.Straight:
			r.at(f, ` L `, q)
		case gw.Curve:
			c1, c2 := f.controls(p, q)
			r.at(f, ` C `, c1)
			r.at(f, `, `, c2)
			r.at(f, `, `, q)
		case gw.Orthogonal:
			o.Str(across)
			o.Num((p.X + q.X) / 2)
			o.Str(down)
			o.Num(q.Y)
			o.Str(across)
			o.Num(q.X)
		}
	}
	o.Byte('"')
}

// at writes a separator and a point of the frame in the document's axes.
func (r *Renderer) at(f frame, sep string, p gw.Point) {
	p = f.t(p)
	r.o.Str(sep)
	r.o.Point(p.X, p.Y)
}

// noteOf is the annotation at index i, or none.
func noteOf(notes []Annotation, i int) Annotation {
	if i < len(notes) {
		return notes[i]
	}
	return Annotation{}
}

// vertex writes one vertex: its group translated to its centre, the
// shape, its texts and the ports.
func (r *Renderer) vertex(d *gw.Document, opts Options, i gw.VertexIndex) {
	o := r.o
	v := d.Vertex(i)
	kind := d.Kinds().Vertex(v.Kind())
	note := noteOf(opts.VertexNotes, int(i))
	o.Str(`<g class="vertex `)
	r.kindClass(kind.Name())
	if kind.Container() {
		o.Str(" container")
	}
	if kind.Dashed() {
		o.Str(" dashed")
	}
	if v.Folded() {
		o.Str(" folded")
	}
	if !opts.inFocus(i) {
		o.Str(" dim")
	}
	frameless := kind.Frameless() && !v.Folded()
	if frameless {
		o.Str(" frameless")
	}
	if note.Class != "" {
		o.Byte(' ')
		o.Name(note.Class)
	}
	if !v.Placed() {
		o.Str(" unplaced")
	}
	o.Str(`" id="`)
	o.Name(opts.DocIDPrefix)
	r.scratch = v.CopyID(r.scratch)
	o.AttrBytes(r.scratch)
	o.Str(`" data-kind="`)
	o.Attr(kind.Name())
	o.Str(`" transform="translate(`)
	o.Point(v.Pos().X, v.Pos().Y)
	o.Str(`)"`)
	if opts.Symbols {
		r.symbol(d, i, gw.None)
	}
	r.dataAttrs(v.Attrs())
	if v.Folded() {
		o.Str(` data-holds="`)
		o.Int(d.Members(i))
		o.Byte('"')
	}
	o.Byte('>')
	if frameless {
		// A group the host names: what it holds is drawn, and it is not.
		o.Str(`</g>`)
		return
	}
	r.shape(shapeClass, d.Kinds(), kind.Shape(), v.Size(), turned(d, v))
	if kind.Shape() == gw.Actor || kind.Shape() == gw.DataStore {
		r.figure(kind.Shape(), v.Size(), gw.MoreLines(d.VertexLabelLines(i)))
	}
	r.texts(d, opts, i)
	r.ports(d, i)
	o.Str(`</g>`)
}

// texts writes a vertex's texts, each cut at the room it has with the
// full text as its title: the keyword and label, the container's
// title or the compartments, and the annotation; beside the shape
// where its label goes there (gw.Document.LabelBeside).
func (r *Renderer) texts(d *gw.Document, opts Options, i gw.VertexIndex) {
	v := d.Vertex(i)
	kind := d.Kinds().Vertex(v.Kind())
	note := noteOf(opts.VertexNotes, int(i))
	// The label's slot: across the shape, between a provided shape's
	// margins, at the foot, or none.
	labelX, slotY, labelW, below, none := labelSlot(d, v)
	noteW := labelW
	labelY := slotY + 4
	if note.Text != "" {
		labelY = slotY - 2
	}
	anchor := anchorMiddle
	switch {
	case d.LabelBeside(i):
		// Top to bottom, an edge leaves a shape under it: the texts of
		// a provided shape that has them below go beside it, from its
		// right side, as wide as they need, about its middle as they
		// would be in it.
		labelX, labelW, noteW, below, anchor = float64(v.Size().W/2)+gw.LabelBesideGap, 0, 0, false, anchorStart
	case below:
		// An actor's label is at the foot of its box, under the
		// figure, as wide as it needs, as its annotation is; a
		// provided shape's is under its box, which the figure fills.
		labelY, labelW, noteW = float64(v.Size().H/2)-4, 0, 0
		if kind.Shape() >= gw.Provided {
			labelY = float64(v.Size().H/2) + opts.FontSize + 2 // belowGap at the default size
		}
	}
	// An annotation wrapped to more than one line moves the label up by
	// half the room its lines after the first take; a kind with
	// compartments keeps its lines over them, and draws one cut line
	// when it shows none, as it was sized.
	lines := 0
	if kind.Compartments().Len() == 0 {
		lines = r.wrapNote(kind, note.Text, noteW, opts)
		labelY -= float64(gw.MoreLines(lines) / 2)
	}
	// A label of more than one line has them one under another: centred
	// where its one line would be; at an actor's foot up from it, the
	// figure above them, and under a provided shape's box down from it.
	more := gw.MoreLines(d.VertexLabelLines(i))
	shift := float64(more / 2)
	switch {
	case below && kind.Shape() >= gw.Provided:
		shift = 0
	case below:
		shift = more
	}
	last := labelY // the label's last line, which the annotation is under
	switch {
	case kind.Container():
		r.title(d, v, kind, note, opts)
		if v.Folded() {
			r.count(d.Members(i), 0, float64(-v.Size().H/2)+gw.ContainerTitle+opts.FontSize)
		}
	case d.ShowsCompartments(i):
		note = r.compartments(d, v, kind, labelW, d.TitleHeight(i), more, note, opts)
	case none:
	default:
		labelY -= shift
		if kw := kind.Keyword(); kw != "" {
			// The keyword is the line above the label, the two centred
			// in the shape; an actor's, whose label is at its foot, is
			// above its head.
			half := float64(opts.FontSize/2) + 1
			kwY := labelY - half
			if below {
				kwY = float64(-v.Size().H/2) - 4
			} else {
				labelY += half
			}
			r.labelAt("keyword", kw, labelX, kwY, labelW, anchor, opts)
		}
		r.markedLabel(d, v, kind, note, labelX, labelY, labelW, anchor, opts)
		last = labelY + more
	}
	r.annotation(d, kind, note, labelX, last+opts.FontSize, labelY, noteW, lines, none, anchor, opts)
}

// compartments draws the label at the top of a vertex, under its
// keyword if it has one, in the room given, its lines after its first
// taking more, and below it each compartment with a value:
// a rule across the vertex, then a line of text for each line of the
// value, cut at the vertex's width as a label is; the icon the
// annotation names follows the label. An annotated kind's annotation
// has its own lines under the label, above the first rule (NoteRoom);
// what is left of the annotation to draw is returned, for a kind that
// is not annotated. The sizes are the document's, by which the vertex
// was sized to hold them.
func (r *Renderer) compartments(d *gw.Document, v gw.VertexView, kind gw.VertexKindView, labelW, room, more float64, note Annotation, opts Options) Annotation {
	o := r.o
	top := float64(-v.Size().H / 2)
	if kind.Keyword() != "" {
		r.label("keyword", kind.Keyword(), 0, top+gw.CompartmentTitle-8, labelW, opts)
	}
	r.markedLabel(d, v, kind, note, 0, top+room-gw.NoteRoom(kind)-8-more, labelW, "middle", opts)
	if keep := gw.NoteRoom(kind); keep > 0 {
		if note.Text != "" {
			r.noteText(kind, note.Text, 0, top+room-keep-8+gw.CompartmentLine, labelW, r.wrapNote(kind, note.Text, labelW, opts), anchorMiddle, opts)
		}
		note = Annotation{}
	}
	fixed := opts
	fixed.CharWidth = gw.CharWidth
	left, w, y := float64(-v.Size().W/2), v.Size().W, top+room
	// bound: the kind's compartments
	for c := range kind.Compartments().Len() {
		key := kind.Compartments().At(c)
		r.comp = v.Attrs().CopyValueOf(r.comp, key)
		val := r.comp
		if len(val) == 0 {
			continue
		}
		if !r.expand {
			o.Str(`<g class="compartment" data-key="`)
			o.Attr(key)
			o.Str(`"><line`)
			o.NumAttr("x1", left)
			o.NumAttr("y1", y)
			o.NumAttr("x2", left+w)
			o.NumAttr("y2", y)
			o.Str(`/>`)
		}
		y += gw.CompartmentPad
		// bound: the value's lines, at most its length
		for more := true; more; {
			var line []byte
			line, val, more = gw.NextLine(val)
			y += gw.CompartmentLine
			x := left + gw.CompartmentInset
			line, room := r.entryIcon(d.Kinds(), line, x, y-3, opts.IDPrefix)
			formatted(r, "entry", "", line, gw.AttrList{}, x+room, y-3, w-2*gw.CompartmentInset-room, anchorStart, fixed)
		}
		y += gw.CompartmentPad
		if !r.expand {
			o.Str(`</g>`)
		}
	}
	return note
}

// title draws a container's label, its title, in the room at its top,
// after its kind's keyword if it has one, and the icon its annotation
// names after it.
func (r *Renderer) title(d *gw.Document, v gw.VertexView, kind gw.VertexKindView, note Annotation, opts Options) {
	keyword := kind.Keyword()
	x, y, w := float64(-v.Size().W/2)+8, float64(-v.Size().H/2)+gw.ContainerTitle-6, v.Size().W-16
	if keyword != "" {
		r.labelAt("keyword", keyword, x, y, w, anchorStart, opts)
		// A keyword is drawn smaller than a label, at about nine
		// tenths of its width a character, and half a character apart.
		kw := math.Min(w, float64(float64(runeCount(keyword))*float64(opts.CharWidth*0.9))+float64(opts.CharWidth/2))
		x, w = x+kw, w-kw
	}
	r.markedLabel(d, v, kind, note, x, y, w, anchorStart, opts)
}

// shapeClass is the class of a vertex's own shape, as against the
// overlay's ring.
const shapeClass = "shape"

// shape writes the vertex's shape centred on the origin, with the class:
// a built-in, or one of the kinds' provided shapes, turned for a turned
// vertex.
func (r *Renderer) shape(class string, kinds *gw.Kinds, shape gw.Shape, s gw.Size, turned bool) {
	if shape >= gw.Provided {
		r.provided(class, kinds.ShapeOf(shape), s, turned)
		return
	}
	r.builtin(class, shape, s)
}

// builtin writes a built-in shape centred on the origin, with the class.
func (r *Renderer) builtin(class string, shape gw.Shape, s gw.Size) {
	o := r.o
	w, h := s.W, s.H
	switch shape {
	case gw.Rect, gw.RoundRect, gw.Pill:
		o.Str(`<rect class="`)
		o.Str(class)
		o.Byte('"')
		o.NumAttr("x", -w/2)
		o.NumAttr("y", -h/2)
		o.NumAttr("width", w)
		o.NumAttr("height", h)
		if shape == gw.RoundRect {
			o.NumAttr("rx", 6)
		}
		if shape == gw.Pill {
			o.NumAttr("rx", h/2)
		}
		o.Str(`/>`)
	case gw.Diamond:
		o.Str(`<polygon class="`)
		o.Str(class)
		o.Str(`" points="`)
		o.Point(0, -h/2)
		o.Byte(' ')
		o.Point(w/2, 0)
		o.Byte(' ')
		o.Point(0, h/2)
		o.Byte(' ')
		o.Point(-w/2, 0)
		o.Str(`"/>`)
	case gw.Circle:
		o.Str(`<ellipse class="`)
		o.Str(class)
		o.Str(`" cx="0" cy="0"`)
		o.NumAttr("rx", w/2)
		o.NumAttr("ry", h/2)
		o.Str(`/>`)
	case gw.Actor, gw.DataStore:
		// Their box, filled for the hit and the ring, with the
		// figure's strokes over it.
		o.Str(`<rect class="`)
		o.Str(class)
		if class == shapeClass && shape == gw.Actor {
			o.Str(` box`)
		} else if class == shapeClass {
			o.Str(` store`)
		}
		o.Byte('"')
		o.NumAttr("x", -w/2)
		o.NumAttr("y", -h/2)
		o.NumAttr("width", w)
		o.NumAttr("height", h)
		o.Str(`/>`)
	case gw.Provided: // drawn by provided, above
	}
}

// actorLabel is the height at the foot of an actor's box kept for its
// label.
const actorLabel = 16

// figure writes the strokes of an actor or a data store over its box:
// a stick figure above the label, with more room at the foot for the
// label's lines after its first, or the two lines that close a store
// above and below.
func (r *Renderer) figure(shape gw.Shape, s gw.Size, more float64) {
	o := r.o
	w, h := s.W, s.H
	if shape == gw.DataStore {
		o.Str(`<path class="figure" d="M `)
		o.Point(-w/2, -h/2)
		o.Str(` H `)
		o.Num(w / 2)
		o.Str(` M `)
		o.Point(-w/2, h/2)
		o.Str(` H `)
		o.Num(w / 2)
		o.Str(`"/>`)
		return
	}
	fh := h - actorLabel - more
	if fh <= 0 {
		fh = h
	}
	top := float64(-h / 2)
	head := float64(math.Min(w, fh) * 0.22)
	neck, hip, foot := top+float64(2*head), top+float64(fh*0.62), top+fh
	o.Str(`<circle class="figure head"`)
	o.NumAttr("cx", 0)
	o.NumAttr("cy", top+head)
	o.NumAttr("r", head)
	o.Str(`/><path class="figure" d="M `)
	o.Point(0, neck)
	o.Str(` V `)
	o.Num(hip)
	o.Str(` M `)
	o.Point(-w/2, neck+float64(fh*0.12))
	o.Str(` H `)
	o.Num(w / 2)
	o.Str(` M `)
	o.Point(-w/2*0.8, foot)
	o.Str(` L `)
	o.Point(0, hip)
	o.Str(` L `)
	o.Point(w/2*0.8, foot)
	o.Str(`"/>`)
}

// label writes a centred text element. A label wider than width (when
// width is positive) is cut with an ellipsis at the estimated character
// width, and marked cut; the full text follows it, marked full and not
// displayed, for the stylesheet to show in its place on hover, and then
// goes into a title child, which is also the tooltip.
func (r *Renderer) label(class, text string, x, y, width float64, opts Options) {
	r.labelAt(class, text, x, y, width, "middle", opts)
}

// labelAt is label anchored at the start, middle or end of the text.
func (r *Renderer) labelAt(class, text string, x, y, width float64, anchor string, opts Options) {
	formatted(r, class, "", text, gw.AttrList{}, x, y, width, anchor, opts)
}

// formatted is labelAt for the label a kind's format draws from the
// label as set and the attributes, written part by part, with nothing
// built. A label of more than one line is written a line to a tspan,
// each gw.LabelLine below the one before, the first at (x, y), and each
// line wider than width is cut.
func formatted[T string | []byte](r *Renderer, class, format string, text T, attrs gw.AttrList, x, y, width float64, anchor string, opts Options) {
	o := r.o
	// The fit is converted only below the text's length, so that it is
	// within an int on every target.
	runes, lines := gw.LabelLines(format, text, attrs)
	shown := lines
	if r.lines > 0 {
		shown = min(lines, r.lines)
	}
	fit := runes
	if shown < lines {
		// Room for the ellipsis after the last line shown.
		fit++
	}
	if n := width / opts.CharWidth; width > 0 && n < float64(fit) {
		fit = int(n)
	}
	if r.expand {
		if runes > fit || shown < lines {
			expanded(r, class, format, text, attrs, x, y, runes, lines, anchor, opts)
		}
		return
	}
	if runes <= fit && shown == lines {
		r.textOpen(class, "", x, y, anchor)
		writeLines(r, format, text, attrs, x, y, lines, runes, false)
		o.Str(`</text>`)
		return
	}
	if opts.NoFullText {
		r.textOpen(class, "", x, y, anchor)
	} else {
		r.textOpen(class, cutMark, x, y, anchor)
	}
	writeLines(r, format, text, attrs, x, y, shown, fit, shown < lines)
	o.Str(`</text>`)
	if !opts.NoFullText {
		r.textOpen(class, fullMark, x, y, anchor)
		writeLines(r, format, text, attrs, x, y, lines, runes, false)
		o.Str(`</text>`)
	}
	o.Str(`<title>`)
	// bound: the label's lines
	for k := range lines {
		if k > 0 {
			o.Byte('\n')
		}
		writeLine(r, format, text, attrs, k, runes, true)
	}
	o.Str(`</title>`)
}

// writeLines writes the label a format draws, of the number of lines given,
// each cut with an ellipsis where it has more than fit characters: one
// line as it is, more a line to a tspan, the first at (x, y) and each
// gw.LabelLine below the one before; the last ends with an ellipsis
// when the label has more lines than are written.
func writeLines[T string | []byte](r *Renderer, format string, label T, attrs gw.AttrList, x, y float64, lines, fit int, more bool) {
	o := r.o
	// bound: the label's lines
	for k := range lines {
		if lines > 1 {
			o.Str(`<tspan`)
			o.NumAttr("x", x)
			o.NumAttr("y", y+float64(float64(k)*gw.LabelLine))
			o.Byte('>')
		}
		if n := writeLine(r, format, label, attrs, k, 0, false); n > fit || more && k == lines-1 {
			writeLine(r, format, label, attrs, k, min(n, max(fit-1, 0)), true)
			o.Str("…")
		} else {
			writeLine(r, format, label, attrs, k, n, true)
		}
		if lines > 1 {
			o.Str(`</tspan>`)
		}
	}
}

// writeLine writes, when write is set, the first n characters of line k of
// the label a format draws, escaped, and is the number of characters
// the line has (gw.LabelLines).
func writeLine[T string | []byte](r *Renderer, format string, label T, attrs gw.AttrList, k, n int, write bool) int {
	w := lineWalk{o: r.o, k: k, n: n, write: write}
	// bound: the format's parts, at most its length
	for more := true; more && w.at <= k; {
		var before, after string
		var value T
		before, value, after, format = gw.NextLabelPart(format, label, attrs)
		feed(&w, before)
		feed(&w, value)
		feed(&w, after)
		more = format != ""
	}
	return w.count
}

// lineWalk walks the parts of a label for its line k, counting its
// characters and writing the first n of them when write is set; at is
// the line it is on, and cr whether the last byte was a carriage
// return, whose line feed is part of the same break.
type lineWalk struct {
	o         *out
	k, n      int
	at, count int
	cr, write bool
}

// feed walks one part of the label.
func feed[T string | []byte](w *lineWalk, s T) {
	// bound: the part
	for i := 0; i < len(s) && w.at <= w.k; i++ {
		c := s[i]
		brk := c == '\r' || c == '\n' && !w.cr
		w.cr = c == '\r'
		switch {
		case brk:
			w.at++
		case c == '\n' || w.at != w.k: // the line feed of a CRLF, or another line
		case nonchar(s, i):
			// Counted, as the document refuses it and the writer drops it.
			w.count++
			i += 2
		default:
			if c&0xC0 != 0x80 {
				w.count++
			}
			if w.write && w.count <= w.n {
				w.o.TextByte(c)
			}
		}
	}
}

// The marks of a cut text and of the full text written after it.
const (
	cutMark  = "cut"
	fullMark = "full"
)

// textOpen opens a text element of the class and the mark, if any, at
// the point and anchor; a full text is not displayed unless the
// stylesheet displays it, so that without one only the cut text shows.
func (r *Renderer) textOpen(class, mark string, x, y float64, anchor string) {
	o := r.o
	o.Str(`<text class="`)
	o.Str(class)
	if mark != "" {
		o.Byte(' ')
		o.Str(mark)
	}
	o.Byte('"')
	if mark == fullMark {
		o.Str(` display="none"`)
	}
	o.NumAttr("x", x)
	o.NumAttr("y", y)
	o.Str(` text-anchor="`)
	o.Str(anchor)
	o.Byte('"')
	r.turnAbout(x, y)
	o.Byte('>')
}

// expanded writes a cut text in full for the overlay, at its place in
// the hovered vertex, over a box as wide as its estimated width, the
// width it was cut by.
func expanded[T string | []byte](r *Renderer, class, format string, text T, attrs gw.AttrList, x, y float64, runes, lines int, anchor string, opts Options) {
	o := r.o
	w := float64(float64(runes)*opts.CharWidth) + 4
	left := x - 2
	switch anchor {
	case anchorMiddle:
		left = x - float64(w/2)
	case anchorEnd:
		left = x + 2 - w
	}
	o.Str(`<g class="expanded" transform="translate(`)
	o.Point(r.centre.X, r.centre.Y)
	o.Str(`)">`)
	r.rect(`<rect class="backing"`, gw.Viewport{X: left, Y: y - opts.FontSize, W: w, H: opts.FontSize + 4 + gw.MoreLines(lines)})
	r.textOpen(class, "", x, y, anchor)
	writeLines(r, format, text, attrs, x, y, lines, runes, false)
	o.Str(`</text></g>`)
}

// runeCount counts the characters of a string.
func runeCount(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i]&0xC0 != 0x80 {
			n++
		}
	}
	return n
}

// ports writes a vertex's ports as circles on its sides.
func (r *Renderer) ports(d *gw.Document, vi gw.VertexIndex) {
	v := d.Vertex(vi)
	if v.Ports().Len() == 0 {
		return
	}
	o := r.o
	o.Str(`<g class="ports">`)
	for i := range v.Ports().Len() {
		p := portOn(d, vi, gw.PortIndex(i)) //nolint:gosec // bounded by the ports per vertex
		o.Str(`<circle class="port" data-port="`)
		r.scratch = v.Ports().CopyName(r.scratch, i)
		o.AttrBytes(r.scratch)
		o.Byte('"')
		o.NumAttr("cx", p.X-v.Pos().X)
		o.NumAttr("cy", p.Y-v.Pos().Y)
		o.NumAttr("r", portRadius)
		o.Str(`/>`)
	}
	// A vertex's own ports are named beside them; its kind's are
	// known from the kind.
	// bound: the vertex's own ports, at most the ports per vertex
	for i := d.Kinds().Vertex(v.Kind()).Ports().Len(); i < v.Ports().Len(); i++ {
		x, y, anchor, _ := portLabel(d, vi, gw.PortIndex(i)) //nolint:gosec // bounded by the ports per vertex
		o.Str(`<text class="port-label"`)
		o.NumAttr("x", x-v.Pos().X)
		o.NumAttr("y", y-v.Pos().Y)
		o.Str(` text-anchor="`)
		o.Str(anchor)
		o.Str(`">`)
		r.scratch = v.Ports().CopyName(r.scratch, i)
		o.TextBytes(r.scratch)
		o.Str(`</text>`)
	}
	o.Str(`</g>`)
}

// dataAttrs writes an element's attributes as data-* attributes.
func (r *Renderer) dataAttrs(attrs gw.AttrList) {
	o := r.o
	for i := range attrs.Len() {
		o.Str(` data-`)
		r.scratch = attrs.CopyKey(r.scratch, i)
		o.NameBytes(r.scratch)
		o.Str(`="`)
		r.scratch = attrs.CopyValue(r.scratch, i)
		o.AttrBytes(r.scratch)
		o.Byte('"')
	}
}

// vertexLabel copies a vertex's label as set into the label buffer.
func (r *Renderer) vertexLabel(v gw.VertexView) []byte {
	r.lab = v.CopyLabel(r.lab)
	return r.lab
}

// edgeLabel copies an edge's label as set into the label buffer.
func (r *Renderer) edgeLabel(e gw.EdgeView) []byte {
	r.lab = e.CopyLabel(r.lab)
	return r.lab
}

// nonchar reports whether U+FFFE or U+FFFF starts at byte i.
func nonchar[T gw.Chars](s T, i int) bool {
	return s[i] == 0xef && i+2 < len(s) && s[i+1] == 0xbf && s[i+2] >= 0xbe
}

// overlay writes the selection outlines in edit mode, and the hovered
// vertex's cut texts in full in either mode; an empty group otherwise.
func (r *Renderer) overlay(d *gw.Document, opts Options, maxW float64) {
	o := r.o
	o.Str(`<g class="overlay"`)
	overlayHidden(o, &opts)
	o.Byte('>')
	if opts.Mode == Edit {
		r.selection(d, opts, maxW)
		if opts.HasHandle && vertexLive(d, opts.Handle) {
			r.rect(`<rect class="handle"`, HandleBox(d, opts.Handle))
		}
		if opts.HasGhost {
			o.Str(`<path class="ghost" d="M `)
			o.Point(opts.Ghost[0].X, opts.Ghost[0].Y)
			o.Str(` L `)
			o.Point(opts.Ghost[1].X, opts.Ghost[1].Y)
			o.Str(`"/>`)
		}
		if opts.HasTarget && vertexLive(d, opts.Target) {
			r.target(d, d.Vertex(opts.Target))
		}
		if opts.HasMarquee {
			r.rect(`<rect class="marquee"`, opts.Marquee)
		}
		if opts.HasPlacing {
			r.placing(d, opts.Placing, opts.PlacingAt)
		}
	}
	// The hovered vertex's cut texts are drawn in full over everything,
	// in either mode.
	if opts.HasHover && vertexLive(d, opts.Hover) {
		r.expand, r.centre = true, d.Vertex(opts.Hover).Pos()
		r.texts(d, opts, opts.Hover)
		r.expand = false
	}
	o.Str(`</g>`)
}

// selection outlines each selected vertex and lays a halo over each
// selected edge, as wide as its stroke and 6 more.
func (r *Renderer) selection(d *gw.Document, opts Options, maxW float64) {
	if opts.Selection == nil {
		return
	}
	o := r.o
	nv, ne := opts.Selection.SelectedCount()
	nv, ne = min(nv, d.VertexSlots()), min(ne, d.EdgeSlots())
	// bound: the selected vertices, at most the document's capacity
	for i := range nv {
		v := opts.Selection.SelectedVertex(i)
		if !vertexLive(d, v) {
			continue
		}
		vx := d.Vertex(v)
		o.Str(`<rect class="selection"`)
		o.NumAttr("x", vx.Pos().X-float64(vx.Size().W/2)-3)
		o.NumAttr("y", vx.Pos().Y-float64(vx.Size().H/2)-3)
		o.NumAttr("width", vx.Size().W+6)
		o.NumAttr("height", vx.Size().H+6)
		o.Str(`/>`)
	}
	// bound: the selected edges, at most the document's capacity
	for i := range ne {
		e := opts.Selection.SelectedEdge(i)
		if !edgeLive(d, e) {
			continue
		}
		ed := d.Edge(e)
		kind := d.Kinds().Edge(ed.Kind())
		w := wayOf(d, e)
		end, drop := w.shortened(kind)
		r.path(w.f, w.route, w.a, w.drawn(drop), end)
		o.Str(` class="selection"`)
		o.NumAttr("stroke-width", strokeWidth(d, opts, int(e), maxW)+6)
		o.Str(`/>`)
	}
}

// rect writes a rectangle, opened by start, over the box.
func (r *Renderer) rect(start string, b gw.Viewport) {
	o := r.o
	o.Str(start)
	o.NumAttr("x", b.X)
	o.NumAttr("y", b.Y)
	o.NumAttr("width", b.W)
	o.NumAttr("height", b.H)
	o.Str(`/>`)
}

// target rings a vertex where an edge can start or end: its shape again,
// stroked as wide as the band the hit test takes as its outline.
func (r *Renderer) target(d *gw.Document, v gw.VertexView) {
	o := r.o
	o.Str(`<g class="target" transform="translate(`)
	o.Point(v.Pos().X, v.Pos().Y)
	o.Str(`)"`)
	o.NumAttr("stroke-width", 2*band(v))
	o.Byte('>')
	r.shape("ring", d.Kinds(), d.Kinds().Vertex(v.Kind()).Shape(), v.Size(), turned(d, v))
	o.Str(`</g>`)
}

func vertexLive(d *gw.Document, v gw.VertexIndex) bool {
	return v >= 0 && int(v) < d.VertexSlots() && d.Vertex(v).Live()
}

func edgeLive(d *gw.Document, e gw.EdgeIndex) bool {
	return e >= 0 && int(e) < d.EdgeSlots() && d.Edge(e).Live()
}
