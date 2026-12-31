// Package edit turns pointer and keyboard input into commands on a
// document. The editor is a state machine, driven by events a host
// feeds it and answering with what changed, so that pointer behaviour
// is tested without a browser and is the same in every host.
package edit

import (
	"errors"
	"math"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit/gesture"
	"code.eitanity.com/graphedwright/svg"
	"code.eitanity.com/merilo/fsm"
)

// Mode is what the editor allows: looking, or editing.
type Mode uint8

// The modes.
const (
	View Mode = iota
	Edit
)

// State is where the editor is between events: the state of its
// gesture machine, which decides what every event means in every state.
type State = gesture.State

// The states.
const (
	Idle        = gesture.Idle
	Selecting   = gesture.Selecting   // a marquee from the pointer-down point
	Dragging    = gesture.Dragging    // the selection follows the pointer
	Connecting  = gesture.Connecting  // an edge from a port to the pointer
	Placing     = gesture.Placing     // a palette item follows the pointer
	Panning     = gesture.Panning     // the viewport follows the pointer
	EditingText = gesture.EditingText // the host shows an input for a label, or the attribute its kind edits
	Resizing    = gesture.Resizing    // the selected vertex's corner follows the pointer
	Linking     = gesture.Linking     // an edge from the selected vertex to an end chosen by key
)

// EventKind is what happened.
type EventKind uint8

// The events a host sends. Resize carries the element's size in
// Point; Wheel carries the scroll in Delta; TextDone carries the label
// in Text.
const (
	PointerDown EventKind = iota
	PointerMove
	PointerUp
	Wheel
	Key
	PaletteStart
	Blur
	Resize
	TextDone
	TextCancel
	DoubleClick // at Point: edits the label of what is there
	Context     // at Point, or from the keyboard: the host's own actions on what is there (Editor.Context)
)

// Modifiers are the keys held during an event.
type Modifiers uint8

// The modifier bits.
const (
	Shift Modifiers = 1 << iota
	Ctrl
	Alt
)

// Event is one input. Point is in the SVG element's client
// coordinates; the editor applies the viewport. Button is 0 for the
// main button, 1 for the middle one, 2 for the secondary, whose press
// starts nothing: the Context event that follows it does the work.
type Event struct {
	Kind      EventKind
	Point     gw.Point
	Button    int
	Modifiers Modifiers
	Key       string
	Item      gw.KindIndex // for PaletteStart: the vertex kind to place, or the edge kind to choose
	IsEdge    bool         // for PaletteStart: an edge kind, which chooses it for new edges, or unchooses it
	Delta     float64      // for Wheel: the vertical scroll in document units, positive down; with Ctrl it zooms, out when positive, 100 a notch
	DeltaX    float64      // for Wheel: the horizontal scroll in document units
	Text      string       // for TextDone
	Keyboard  bool         // for Context: from the keyboard, with no point; it is on the selection
	// Off is for PointerMove and PointerUp, from a host that knows: the
	// pointer is off the drawing, so a palette item carried there is not
	// outlined, and dropped there adds nothing.
	Off bool
}

// ContextRequest is the last Context event: what it is on, where, and
// whether it came from the keyboard. A request from the keyboard is on
// the first selected vertex, or edge, at the centre of the selection,
// or on the background at the view's centre when nothing is selected.
// The host's actions on it are commands, so they undo as any edit.
type ContextRequest struct {
	Hit      svg.Hit
	Point    gw.Point // in document units
	Keyboard bool
}

// ErrView is the refusal of any command in view mode.
var ErrView = errors.New("view mode: the document cannot be changed")

// ErrHeld is the refusal of the user's edits and gestures while the host
// holds the editor.
var ErrHeld = errors.New("the editor is held while the host finishes its work: try again once it is released")

// ErrNoEdgeKind is the refusal of a connection no edge kind allows.
var ErrNoEdgeKind = errors.New("no edge kind joins these vertices")

// ErrNotInPalette refuses a palette item of a kind only the host makes
// (NoPalette).
var ErrNotInPalette = errors.New("the kind is made by the host alone, not from the palette")

// errInvalid is the gesture machine's refusal of an input it cannot hold,
// such as a hit kind the editor does not know.
var errInvalid = errors.New("edit: the editor refused an impossible input")

// Editor wraps a document with the state between events, the
// selection, and what the overlay should show. The gesture machine holds
// the control state and the mode; the editor holds the geometry and does
// what the machine's actions ask.
type Editor struct {
	d     *gw.Document
	g     gesture.Machine
	grid  float64
	elemW float64 // the element's size in client units, for the viewport
	elemH float64
	// pixW and pixH are the element's size in CSS pixels, which Fit
	// never scales the drawing past a unit to (SetElementSize).
	pixW, pixH float64
	// placingKind is the vertex kind the overlay outlines at placingAt
	// for a host's own palette (ShowPlacing), or gw.None.
	placingKind gw.KindIndex
	placingAt   gw.Point
	// overDrawing: while a palette item is carried, the pointer has
	// moved over the drawing, and the overlay outlines the item there.
	overDrawing bool

	selV     []gw.VertexIndex
	selE     []gw.EdgeIndex
	hover    svg.Hit
	noExpand bool // the overlay draws no hovered vertex's cut texts

	down     gw.Point // where the pointer went down, in document units
	last     gw.Point // the last pointer position, in document units
	panned   bool     // the move being handled panned the viewport
	orig     []gw.Point
	dragV    []gw.VertexIndex // what a drag moves: the selection and what its containers hold
	dropTo   []gw.VertexIndex // per vertex, the container a drag drops it in
	connFrom gw.VertexIndex
	connPort gw.PortIndex
	connKind gw.KindIndex   // the edge kind of the connection in progress, or None for the schema's first that allows
	edgeKind gw.KindIndex   // the edge kind chosen from the palette for new edges, or None
	connAt   gw.Point       // where a connection without a port began, for the ghost
	linkTo   gw.VertexIndex // the vertex a connection by key ends at, or None
	linkPort gw.PortIndex   // its port, or None for a vertex without ports
	sizeV    gw.VertexIndex // the vertex being resized
	corner   gw.Point       // its top left corner, which a resize keeps
	item     gw.KindIndex
	typed    string // the character typed to start editing a label, or none
	editV    gw.VertexIndex
	editE    gw.EdgeIndex
	ctx      ContextRequest // the last Context event
	openV    gw.VertexIndex // the element the last event opened, of a kind not edited in place
	openE    gw.EdgeIndex
	opened   bool

	changeV []gw.VertexIndex
	changeE []gw.EdgeIndex
	inV     []bool         // per vertex, whether changeV holds it, so it holds each once
	inE     []bool         // per edge, whether changeE holds it
	atV     []gw.EdgeIndex // the edges at a dragged vertex, found before they are recorded
	layout  bool

	focus     []bool           // per vertex, in the focus (Focus)
	focusFrom []gw.VertexIndex // the vertices a focus is taken from
	focused   bool
	focusN    int  // the vertex slots when the focus was taken or last drawn: those after are in it
	focusHide bool // what is out of the focus is not drawn

	// src and out are the text being edited, copied from the document,
	// and the text an edit makes of it, without or given back its
	// icons: each of the document's LabelBytes.
	src, out []byte
}

// errNotLive refuses a reveal or a selection of an element that is not
// in the document.
var errNotLive = errors.New("edit: the element is not in the document")

// errBusy refuses a reveal or a selection while a gesture is under way.
var errBusy = errors.New("edit: a gesture is under way")

// idle reports whether no gesture is under way, in either mode, held or
// not.
func (e *Editor) idle() bool {
	s := e.g.Activity()
	return s == gesture.Idle || s == gesture.ViewIdle || s == gesture.HeldIdle || s == gesture.ViewHeldIdle
}

func background() svg.Hit {
	return svg.Hit{Kind: svg.Background, Vertex: gw.None, Port: gw.None, Edge: gw.None}
}

// Document is the document the editor edits.
func (e *Editor) Document() *gw.Document { return e.d }

// Mode is the editor's mode.
func (e *Editor) Mode() Mode {
	if e.g.View() {
		return View
	}
	return Edit
}

// SetExpand turns on or off the drawing of the hovered vertex's cut
// texts in full in the overlay; it is on when the editor is made.
func (e *Editor) SetExpand(on bool) { e.noExpand = !on }

// SetMode switches between viewing and editing, cancelling whatever
// was in progress. It reports what a drag's return changed, as Hold
// does.
func (e *Editor) SetMode(m Mode) gw.Change {
	e.resetChange()
	k := gesture.EvEdit
	if m != Edit {
		k = gesture.EvView
	}
	// discarded: a mode change has no refusal and changes no document.
	_ = e.fire(gesture.Event{Kind: k}, input{})
	return gw.Change{Vertices: e.changeV, Edges: e.changeE, Layout: e.layout}
}

// Hold holds the editor while the host waits on work of its own: a
// fetch, a save, a check. It ends the gesture under way as a mode change
// does, a drag going back to where it began, and cancels label editing.
// While held, every event that would change the document or start a
// gesture but a pan is refused with ErrHeld; hover, pan, zoom and
// selection by Tab or a context request still work. The host's own
// commands are not held. It reports what the drag's return changed;
// holding twice does nothing.
func (e *Editor) Hold() gw.Change {
	e.resetChange()
	// discarded: a hold has no refusal and applies no command.
	_ = e.fire(gesture.Event{Kind: gesture.EvHold}, input{})
	return gw.Change{Vertices: e.changeV, Edges: e.changeE, Layout: e.layout}
}

// Release ends the hold, leaving the mode as it was.
func (e *Editor) Release() {
	// discarded: a release has no refusal and changes nothing.
	_ = e.fire(gesture.Event{Kind: gesture.EvUnhold}, input{})
}

// Held reports whether the host holds the editor.
func (e *Editor) Held() bool { return e.g.Held() }

// EdgeKind is the edge kind chosen from the palette, which every new
// edge takes, or None when the editor takes the schema's first kind
// that allows the two vertices.
func (e *Editor) EdgeKind() gw.KindIndex { return e.edgeKind }

// State is where the editor is.
func (e *Editor) State() State { return e.g.Activity() }

// Selected appends the selected vertices to dstV and the selected edges
// to dstE, within their capacities, and returns them. The slices are
// the caller's: writing to them changes nothing in the editor.
func (e *Editor) Selected(dstV []gw.VertexIndex, dstE []gw.EdgeIndex) ([]gw.VertexIndex, []gw.EdgeIndex) {
	dstV = dstV[:len(dstV)+copy(dstV[len(dstV):cap(dstV)], e.selV)]
	dstE = dstE[:len(dstE)+copy(dstE[len(dstE):cap(dstE)], e.selE)]
	return dstV, dstE
}

// SelectedCount is the number of vertices and edges selected; with
// SelectedVertex and SelectedEdge it is the editor's svg.Selection.
func (e *Editor) SelectedCount() (vertices, edges int) { return len(e.selV), len(e.selE) }

// SelectedVertex is the ith selected vertex, or None out of range.
func (e *Editor) SelectedVertex(i int) gw.VertexIndex {
	if i < 0 || i >= len(e.selV) {
		return gw.None
	}
	return e.selV[i]
}

// SelectedEdge is the ith selected edge, or None out of range.
func (e *Editor) SelectedEdge(i int) gw.EdgeIndex {
	if i < 0 || i >= len(e.selE) {
		return gw.None
	}
	return e.selE[i]
}

// Context is the last context request: after a Context event, what
// the host's actions are on. The selection is what they apply to.
func (e *Editor) Context() ContextRequest { return e.ctx }

// Opened reports the vertex or the edge (the other is gw.None) the last
// event opened: one of a kind not edited in place (NoText), double-
// clicked or typed at, which is selected alone and given no input, so
// that the host can move the focus to its own editor of it.
func (e *Editor) Opened() (gw.VertexIndex, gw.EdgeIndex, bool) {
	return e.openV, e.openE, e.opened
}

// noText reports whether the vertex's or the edge's kind is not edited
// in place.
func (e *Editor) noText(v gw.VertexIndex, x gw.EdgeIndex) bool {
	if v != gw.None {
		return e.d.Kinds().Vertex(e.d.Vertex(v).Kind()).NoText()
	}
	return x != gw.None && e.d.Kinds().Edge(e.d.Edge(x).Kind()).NoText()
}

// Hover is what the pointer was last over.
func (e *Editor) Hover() svg.Hit { return e.hover }

// Editing is the vertex or edge whose label the host is editing, when
// the state is EditingText.
func (e *Editor) Editing() (gw.VertexIndex, gw.EdgeIndex) { return e.editV, e.editE }

// Typed is the character whose key began the label editing, which the
// host's input starts with in place of the label, or "" when the
// editing began by Enter, F2 or a double-click.
func (e *Editor) Typed() string { return e.typed }

// Ghost is the line the overlay draws while connecting, from the port
// to the pointer, or by key to the end chosen.
func (e *Editor) Ghost() (from, to gw.Point, ok bool) {
	if e.g.Activity() == Linking && e.linkTo != gw.None {
		return e.portPoint(e.connFrom, e.connPort), e.portPoint(e.linkTo, e.linkPort), true
	}
	if e.g.Activity() != Connecting {
		return gw.Point{}, gw.Point{}, false
	}
	if e.connPort == gw.None {
		return e.connAt, e.last, true
	}
	return e.portPoint(e.connFrom, e.connPort), e.last, true
}

// Target is the vertex an edge can start from or end at under the
// pointer: an outline to start from when idle, or, while connecting, a
// vertex the edge can join that is not where it began; while linking,
// the end chosen by key.
func (e *Editor) Target() (gw.VertexIndex, bool) {
	if e.g.View() {
		return gw.None, false
	}
	h := e.hover
	switch e.g.Activity() {
	case Idle:
		return h.Vertex, h.Kind == svg.OutlineHit
	case Connecting:
		ok := h.Kind == svg.PortHit || h.Kind == svg.OutlineHit ||
			h.Kind == svg.VertexHit && e.d.Vertex(h.Vertex).Ports().Len() == 0
		return h.Vertex, ok && h.Vertex != e.connFrom && e.joins(e.connFrom, h.Vertex)
	case Linking:
		return e.linkTo, e.linkTo != gw.None
	case Selecting, Dragging, Placing, Panning, EditingText, Resizing,
		gesture.ViewIdle, gesture.ViewPanning, gesture.ViewSelecting, gesture.HeldIdle, gesture.HeldPanning, gesture.ViewHeldIdle, gesture.ViewHeldPanning:
		return gw.None, false
	default:
		return gw.None, false
	}
}

// Expanded is the vertex whose cut texts the overlay draws in full:
// the one under the pointer, when idle, in either mode, unless turned
// off by SetExpand.
func (e *Editor) Expanded() (gw.VertexIndex, bool) {
	h := e.hover
	switch h.Kind {
	case svg.VertexHit, svg.PortHit, svg.OutlineHit:
		return h.Vertex, !e.noExpand && e.g.Activity() == Idle
	case svg.Background, svg.EdgeHit:
		return gw.None, false
	default:
		return gw.None, false
	}
}

// Marquee is the rectangle the overlay draws while selecting, or while
// resizing the box the vertex will have.
func (e *Editor) Marquee() (gw.Viewport, bool) {
	switch e.g.Activity() {
	case Selecting:
		return rect(e.down, e.last), true
	case Resizing:
		return e.sizeBox(), true
	case Idle, Dragging, Connecting, Placing, Panning, EditingText, Linking,
		gesture.ViewIdle, gesture.ViewPanning, gesture.ViewSelecting, gesture.HeldIdle, gesture.HeldPanning, gesture.ViewHeldIdle, gesture.ViewHeldPanning:
		return gw.Viewport{}, false
	default:
		return gw.Viewport{}, false
	}
}

// ResizeHandle is the vertex whose resize handle the overlay draws: the one
// selected vertex, alone and idle in edit mode.
func (e *Editor) ResizeHandle() (gw.VertexIndex, bool) {
	if e.g.View() || e.g.Activity() != Idle {
		return gw.None, false
	}
	return e.onlyVertex()
}

// onlyVertex is the one selected vertex, when it is all that is selected
// and live.
func (e *Editor) onlyVertex() (gw.VertexIndex, bool) {
	if len(e.selV) != 1 || len(e.selE) != 0 || !e.d.Vertex(e.selV[0]).Live() {
		return gw.None, false
	}
	return e.selV[0], true
}

// Overlay fills the renderer's options with the selection, the ghost
// and the marquee.
func (e *Editor) Overlay(opts *svg.Options) {
	opts.Selection = e
	opts.Ghost[0], opts.Ghost[1], opts.HasGhost = e.Ghost()
	opts.Marquee, opts.HasMarquee = e.Marquee()
	opts.Target, opts.HasTarget = e.Target()
	opts.Handle, opts.HasHandle = e.ResizeHandle()
	opts.Hover, opts.HasHover = e.Expanded()
	opts.Placing, opts.PlacingAt, opts.HasPlacing = e.Placing()
	e.focusOptions(opts)
	if e.g.View() {
		opts.Mode = svg.View
	} else {
		opts.Mode = svg.Edit
	}
}

// Handle takes one event and reports what changed in the document.
// A refusal comes back as the error, with the document as it was.
func (e *Editor) Handle(ev Event) (gw.Change, error) {
	e.resetChange()
	var err error
	switch ev.Kind {
	case Resize:
		e.elemW, e.elemH = ev.Point.X, ev.Point.Y
	case PointerDown:
		err = e.pointerDown(ev)
	case PointerMove:
		err = e.pointerMove(ev)
	case PointerUp:
		err = e.pointerUp(ev)
	case Wheel:
		e.wheel(ev)
	case Key:
		err = e.key(ev)
	case PaletteStart:
		err = e.paletteStart(ev)
	case Blur:
		err = e.fire(gesture.Event{Kind: gesture.EvBlur}, input{})
	case TextDone:
		err = e.fire(gesture.Event{Kind: gesture.EvTextDone}, input{ev: ev})
	case TextCancel:
		err = e.fire(gesture.Event{Kind: gesture.EvTextCancel}, input{})
	case DoubleClick:
		err = e.doubleClick(ev)
	case Context:
		err = e.context(ev)
	}
	return gw.Change{Vertices: e.changeV, Edges: e.changeE, Layout: e.layout}, err
}

// Zoom scales the view about its centre by the factor, in when it is
// above 1, and reports the change, which names nothing but the view.
// A zoom past the view's bounds is ignored.
func (e *Editor) Zoom(f float64) gw.Change {
	e.resetChange()
	e.zoomBy(f)
	return gw.Change{Vertices: e.changeV, Edges: e.changeE, Layout: e.layout}
}

// Fit sets the view to show the whole drawing, when it holds anything,
// and reports the change, which names nothing but the view. It never
// scales the drawing past a unit to a pixel of the element: a drawing
// smaller than the element is shown at its size, centred
// (svg.FitView). The element's size is SetElementSize's, or else a
// Resize event's; while neither is known, the view is the bounds.
func (e *Editor) Fit() gw.Change {
	e.resetChange()
	e.fit()
	return gw.Change{Vertices: e.changeV, Edges: e.changeE, Layout: e.layout}
}

// SetElementSize gives the size in CSS pixels of the element the
// drawing is shown in, for Fit alone: unlike a Resize event, it leaves
// the points of the events as they are given, in document units, as
// the browser binding gives them. A size not positive is unknown.
func (e *Editor) SetElementSize(w, h float64) {
	e.pixW, e.pixH = w, h
}

// toDoc maps client coordinates to document units through the viewport.
func (e *Editor) toDoc(p gw.Point) gw.Point {
	v := e.d.View()
	if v.W <= 0 || v.H <= 0 || e.elemW <= 0 || e.elemH <= 0 {
		return p
	}
	return gw.Point{X: v.X + p.X*v.W/e.elemW, Y: v.Y + p.Y*v.H/e.elemH}
}

// snap rounds a point to the grid.
func (e *Editor) snap(p gw.Point) gw.Point {
	return gw.Point{X: math.Round(p.X/e.grid) * e.grid, Y: math.Round(p.Y/e.grid) * e.grid}
}

// rect is the box between two corners.
func rect(a, b gw.Point) gw.Viewport {
	return gw.Viewport{X: math.Min(a.X, b.X), Y: math.Min(a.Y, b.Y), W: math.Abs(b.X - a.X), H: math.Abs(b.Y - a.Y)}
}

// portPoint is where a port of a vertex is, or the vertex's centre.
func (e *Editor) portPoint(v gw.VertexIndex, p gw.PortIndex) gw.Point {
	if p == gw.None {
		return e.d.Vertex(v).Pos()
	}
	return svg.PortOn(e.d, v, p)
}

// record merges a command's change into the event's.
func (e *Editor) record(ch gw.Change) {
	for _, v := range ch.Vertices {
		e.touch(v)
	}
	for _, x := range ch.Edges {
		e.touchEdge(x)
	}
	e.layout = e.layout || ch.Layout
}

// touch records a vertex as changed, once in an event.
func (e *Editor) touch(v gw.VertexIndex) {
	if !e.inV[v] {
		e.inV[v] = true
		e.changeV = push(e.changeV, v)
	}
}

// touchEdge records an edge as changed, once in an event.
func (e *Editor) touchEdge(x gw.EdgeIndex) {
	if !e.inE[x] {
		e.inE[x] = true
		e.changeE = push(e.changeE, x)
	}
}

// resetChange empties the event's change, before an event or a call
// that reports one.
func (e *Editor) resetChange() {
	for _, v := range e.changeV {
		e.inV[v] = false
	}
	for _, x := range e.changeE {
		e.inE[x] = false
	}
	e.changeV, e.changeE, e.layout = e.changeV[:0], e.changeE[:0], false
	e.opened = false
}

// push writes x after the last element of s, within the capacity New
// gave it, which every caller keeps to by holding each element once:
// a vertex or an edge index is below its capacity.
func push[T gw.VertexIndex | gw.EdgeIndex](s []T, x T) []T {
	n := len(s)
	s = s[:n+1]
	s[n] = x
	return s
}

// apply runs a command in edit mode and records its change.
func (e *Editor) apply(c gw.Command) error {
	if e.g.View() {
		return ErrView
	}
	ch, err := e.d.Apply(c)
	if err != nil {
		return err
	}
	e.record(ch)
	return nil
}

// reset drops what a gesture or label editing held, when the machine
// ends them.
func (e *Editor) reset() {
	e.sizeV = gw.None
	e.connFrom, e.connPort, e.connKind = gw.None, gw.None, gw.None
	e.linkTo, e.linkPort = gw.None, gw.None
	e.editV, e.editE, e.typed = gw.None, gw.None, ""
}

// input is what the editor knows of an event besides what the gesture
// machine reads: where the pointer is, what is under it, and the host's
// event itself, for its modifiers, key, item and text.
type input struct {
	p   gw.Point
	hit svg.Hit
	ev  Event
}

// fire hands the gesture machine one event and carries out its actions,
// in the order they are declared. A refusal while held is ErrHeld, and
// in view mode ErrView. Every action runs, so a
// gesture ends even when its command is refused, and the first error is
// the event's.
func (e *Editor) fire(ge gesture.Event, in input) error {
	var acts gesture.Actions
	var out fsm.Outcome
	e.g, acts, out = e.g.Fire(ge)
	switch out {
	case fsm.Rejected:
		if e.g.Held() {
			return ErrHeld
		}
		return ErrView
	case fsm.Invalid:
		return errInvalid
	case fsm.Moved, fsm.Ignored:
	default:
		return errInvalid
	}
	var first error
	for a := gesture.Actions(1); a != 0; a <<= 1 {
		if acts&a == 0 {
			continue
		}
		if err := e.do(a, ge, in); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// do carries out one action.
func (e *Editor) do(a gesture.Actions, ge gesture.Event, in input) error {
	shift := in.ev.Modifiers&Shift != 0
	switch a {
	case gesture.ActPress:
		e.down, e.last = in.p, in.p
	case gesture.ActRestoreDrag:
		e.restoreDrag()
	case gesture.ActReset:
		e.reset()
	case gesture.ActSelectHit:
		e.selectHit(in.hit, ge.Shift)
	case gesture.ActClearSelection:
		e.clearSelection()
	case gesture.ActStartDrag:
		e.startDrag()
	case gesture.ActMoveDrag:
		e.moveDrag(in.p)
	case gesture.ActCommitDrag:
		return e.endDrag()
	case gesture.ActSelectIn:
		e.selectIn(rect(e.down, in.p), shift)
	case gesture.ActBeginConnect:
		e.beginConnect(in.p, in.hit)
	case gesture.ActEndConnect:
		return e.endConnect(in.p, shift)
	case gesture.ActEndLink, gesture.ActBeginLink, gesture.ActLinkNext, gesture.ActLinkPort:
		return e.link(a, in)
	case gesture.ActPan:
		e.pan(in.p)
	case gesture.ActStartResize:
		e.startResize()
	case gesture.ActEndResize:
		return e.endResize()
	case gesture.ActPlacing:
		e.item, e.overDrawing = in.ev.Item, false
	case gesture.ActPlace:
		return e.drop(in)
	case gesture.ActChooseEdge:
		e.chooseEdge(in.ev.Item)
	case gesture.ActTab:
		e.tab()
	case gesture.ActDelete:
		return e.deleteSelection()
	case gesture.ActNudge:
		return e.nudgeKey(in.ev.Key)
	case gesture.ActUndo:
		e.undo()
	case gesture.ActRedo:
		e.redo()
	case gesture.ActStartText:
		e.startText(ge.Kind, in.ev.Key)
	case gesture.ActOpen:
		e.openV, e.openE, e.opened = e.one()
	case gesture.ActCommitText:
		return e.commitText(in.ev.Text)
	case gesture.ActContext:
		e.ctx = ContextRequest{Hit: in.hit, Point: in.p, Keyboard: in.ev.Keyboard}
	default:
		return errInvalid
	}
	return nil
}

// hitOf is the gesture machine's name for what the pointer is over.
func hitOf(h svg.Hit) gesture.Hit {
	switch h.Kind {
	case svg.Background:
		return gesture.HitBackground
	case svg.VertexHit:
		return gesture.HitVertex
	case svg.OutlineHit:
		return gesture.HitOutline
	case svg.PortHit:
		return gesture.HitPort
	case svg.EdgeHit:
		return gesture.HitEdge
	}
	var none gesture.Hit // the machine refuses it
	return none
}

// selectHit selects what a press or a double-click hit.
func (e *Editor) selectHit(h svg.Hit, add bool) {
	if h.Kind == svg.EdgeHit {
		e.selectEdge(h.Edge, add)
		return
	}
	e.selectVertex(h.Vertex, add)
}
