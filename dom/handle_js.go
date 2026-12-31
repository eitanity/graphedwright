package dom

import (
	"bytes"
	"errors"
	"io"
	"math"
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
	"code.eitanity.com/graphedwright/layout"
	"code.eitanity.com/graphedwright/svg"
)

// Host is what a host implements to hear from an editor it mounted.
// Each method is called after the change it reports is drawn, at most
// once per event, never per draw. While one runs, the document is
// locked and a call into the handle is refused with ErrReentered: the
// host reads in a method and acts after it returns, or, from Changed,
// returns the command it wants applied. A method must not panic: on
// wasm a panic ends the program and every editor in the page.
type Host interface {
	// Changed reports what a change drew, a gesture's progress among
	// them, such as a vertex following the pointer. A command it
	// returns with ok is applied in the same undo step as the edit,
	// drawn, and reported to Changed in turn, up to Options.MaxFollow
	// times per event. The edit and its follow-ups stand or fall
	// together: when the host asks for one more than that, or a
	// follow-up is refused, all of them and the edit are taken back,
	// the refusal is reported, and then the change that took them back,
	// for which a follow-up is not applied. One returned while a gesture
	// is under way (the editor's State is not Idle) is refused, and
	// nothing taken back, since it would split the action.
	Changed(ch gw.Change) (follow gw.Command, ok bool)
	// Selected reports the selection after an event that changed it,
	// or with anything selected. The slices are copies, valid only for
	// the call: changing them changes nothing in the editor.
	Selected(v []gw.VertexIndex, e []gw.EdgeIndex)
	// Refused reports an edit refused, with the rule it would break.
	Refused(err error)
	// EditingLabel reports that a vertex's or an edge's label (the
	// other is gw.None) is about to be edited in the input, with the
	// text the input starts with: the label, or the value of the
	// attribute the kind edits in its place (gw.VertexKindView.EditAttr).
	EditingLabel(v gw.VertexIndex, e gw.EdgeIndex, text string)
	// Context reports a context request, the browser's contextmenu, when
	// Options.Context says the host takes them: what it is on, by index,
	// and where, in document units and at client, the page's client
	// coordinates, where a menu goes. It is called once the selection
	// the request settled is drawn and reported. The host's actions on
	// it come later, from its own menu, through Apply.
	Context(req edit.ContextRequest, client gw.Point)
	// Opened reports that a vertex or an edge (the other is gw.None) of
	// a kind not edited in place (NoText) was double-clicked, or typed
	// at while selected: it is selected alone, and no input is shown,
	// so that the host can move the focus to its own editor of it. It
	// is called once the selection is drawn and reported.
	Opened(v gw.VertexIndex, e gw.EdgeIndex)
	// Gesture reports that the editor's gesture began, active, or
	// ended: once when its State leaves edit.Idle, and once when it
	// comes back, whatever ended it, the pointer let go or cancelled,
	// Escape, a blur, a context request, Hold, SetMode, Load, Reload or
	// Destroy. A press that has not yet moved, a pan, a palette item
	// being placed and label editing are gestures; going from one
	// straight to another calls nothing. Gesture(true) comes before the
	// event's other calls; Gesture(false) before its last Changed and
	// Selected, so the editor is idle for them and a follow-up returned
	// from that Changed is applied. Destroy calls it, if a gesture was
	// under way, before the editor leaves the page.
	Gesture(active bool)
}

// NoHost hears nothing. A host embeds it to implement only the methods
// it needs.
type NoHost struct{}

// Changed asks for nothing.
func (NoHost) Changed(gw.Change) (gw.Command, bool) { return gw.Command{}, false }

// Selected does nothing.
func (NoHost) Selected([]gw.VertexIndex, []gw.EdgeIndex) {}

// Refused does nothing.
func (NoHost) Refused(error) {}

// EditingLabel does nothing.
func (NoHost) EditingLabel(gw.VertexIndex, gw.EdgeIndex, string) {}

// Context does nothing.
func (NoHost) Context(edit.ContextRequest, gw.Point) {}

// Opened does nothing.
func (NoHost) Opened(gw.VertexIndex, gw.EdgeIndex) {}

// Gesture does nothing.
func (NoHost) Gesture(bool) {}

// DefaultMaxFollow is the most follow-up commands Changed may ask for in
// one event when Options.MaxFollow is 0.
const DefaultMaxFollow = 8

// Options are how an editor is mounted. The zero value is an editor in
// edit mode on an 8-unit grid that patches the drawing by element.
type Options struct {
	View        bool    // mount in view mode
	Grid        float64 // the snap and nudge step; 0 or less for 8
	NoPatch     bool    // redraw everything on every change
	NoExpand    bool    // the overlay does not draw in full the cut texts of the vertex under the pointer
	NoFullText  bool    // a cut text is written without its full text after it (svg.Options.NoFullText)
	IDPrefix    string  // before the renderer's own IDs; give each editor in a page its own
	DocIDPrefix string  // before each vertex's and edge's id in the page
	Context     bool    // the host takes context requests: the browser's menu is not shown, and Host.Context is called
	HostEvents  bool    // the host gives the handle its events with Event: the handle listens to none itself
	NoPalette   bool    // no palette bar: the host has its own, and places with Place and Ghost
	// Title names the drawing to a screen reader and Desc describes it;
	// SetTitle changes them.
	Title, Desc string
	// MaxFollow is the most follow-up commands Changed may ask for in one
	// event: 0 for DefaultMaxFollow, and at most the document's vertex
	// and edge capacities together, enough for a rule that changes each
	// element once. A rule's commands are undone with the edit, so its
	// longest reaction must also fit within the undo depth.
	MaxFollow int
	// Dummies is the layouter's budget of dummy vertices per edge
	// capacity (layout.NewBudget): 0 for layout.DummiesPerEdge.
	Dummies int
}

// The refusals of a handle's own calls.
var (
	ErrReentered = errors.New("called from inside the host's own method: return a follow-up from Changed, or call once it returns")
	ErrDestroyed = errors.New("the editor was destroyed")
	errFollow    = errors.New("the host's follow-up commands passed their limit, so the edit was taken back")
	errFollowErr = errors.New("a follow-up command was refused, so the edit was taken back")
	errKept      = errors.New("the edit could not be taken back: it and its follow-ups outgrew the undo log")
	errMaxFollow = errors.New("MaxFollow is less than 0 or more than the document's vertex and edge capacities together")
	errGesture   = errors.New("a follow-up command while a gesture is under way; return it once the editor is idle")
	errMount     = errors.New("mount needs an element, a document and a host")
	errPrefix    = errors.New("an ID prefix may hold only letters, digits, '-' and '_'")
	errZoom      = errors.New("the zoom factor is a positive number")
	errNotes     = errors.New("more annotations than the document has room for")
)

// Handle is one editor mounted in an element.
type Handle struct {
	el        js.Value // the host element
	svgEl     js.Value // the SVG inside it
	drawEl    js.Value // the element the SVG lives in
	palette   js.Value
	zoom      js.Value   // the zoom buttons' bar
	edgeItems []js.Value // the palette's edge kind buttons, by kind; null for a kind with none
	palBuilt  bool       // the palette was made, for palMode and palKinds
	palMode   edit.Mode  // the mode the palette was made for
	palKinds  *gw.Kinds  // the kinds it was made for, by name
	grid      float64    // the grid Mount was given, for each editor Load makes
	noExpand  bool       // no overlay expansion of cut texts, for each editor Load makes
	maxFollow int        // Options.MaxFollow, or its default
	follow    int        // what Options.MaxFollow asked for, checked again against each document Load gives
	input     js.Value
	inputH    float64 // the height the label input was put at, of the label's box
	d         *gw.Document
	ed        *edit.Editor
	r         *svg.Renderer
	lay       *layout.Layouter
	layCaps   gw.Caps // the capacities lay was made for
	dummies   int     // Options.Dummies, for each layouter made
	host      Host
	notesV    []svg.Annotation
	notesE    []svg.Annotation
	drawnV    []svg.Annotation // the annotations as last drawn (noted)
	drawnE    []svg.Annotation
	longV     []svg.Annotation // the longest each has been since the labels were last placed by a layout (place)
	longE     []svg.Annotation
	wereAt    [svg.PlaceEdges]float64 // where the edges' labels were, as noted began
	unplaced  bool                    // longV or longE have grown since the labels were placed with them
	morph     morpher                 // draws an annotated element again in place
	noteRunes []int                   // the length of each of notesV, for a layout (relayout)
	selV      []gw.VertexIndex        // the selection given to the host, which it may change
	selE      []gw.EdgeIndex
	opts      svg.Options
	buf       bytes.Buffer
	text      pageText    // puts buf into the page with no Go string
	id, sel   []byte      // an element's id with the prefix, and its selector, made in place
	patch     bool        // patch the DOM by element, else re-render the whole drawing
	context   bool        // the host takes context requests
	lastSel   int         // the selection's size at the last report, to notice a change
	shown     gw.Viewport // the view last drawn, which Reload keeps
	ptr       pointers    // the pointer that drives the editor
	hovering  bool        // the element hears hovers: no pointer is down in it
	inHost    bool        // a Host method is running
	gesturing bool        // the host was last told a gesture is under way
	wasLocked bool        // the document was locked before it
	redraw    bool        // a Host method annotated: show it once the change is reported
	destroyed bool
	// hostEvents: the host gives the handle its events (Options.HostEvents).
	hostEvents bool
	noPalette  bool // no palette bar (Options.NoPalette)
	// statusEl is the status line, and said what it says (status).
	statusEl js.Value
	said     statusKey
	// at is the edges at a vertex patched, named by its label.
	at []gw.EdgeIndex
}

// Mount shows the document in the element, in an editor, and reports
// to the host. The handle holds the document from then on: the host
// reads it through Document and changes it through the handle.
func Mount(el js.Value, d *gw.Document, opts Options, host Host) (*Handle, error) {
	if el.Type() != js.TypeObject || d == nil || host == nil {
		return nil, errMount
	}
	if !token(opts.IDPrefix) || !token(opts.DocIDPrefix) {
		return nil, errPrefix
	}
	maxFollow, err := followFor(opts.MaxFollow, d)
	if err != nil {
		return nil, err
	}
	mode := edit.Edit
	if opts.View {
		mode = edit.View
	}
	h := &Handle{el: el, d: d, r: svg.New(), lay: layout.NewBudget(d.Caps(), opts.Dummies), layCaps: d.Caps(), dummies: opts.Dummies, host: host, patch: !opts.NoPatch, context: opts.Context, grid: opts.Grid, noExpand: opts.NoExpand, maxFollow: maxFollow, follow: opts.MaxFollow, hostEvents: opts.HostEvents, noPalette: opts.NoPalette, id: make([]byte, 0, len(opts.DocIDPrefix)+d.Caps().LabelBytes)}
	h.opts.IDPrefix, h.opts.DocIDPrefix, h.opts.NoFullText = opts.IDPrefix, opts.DocIDPrefix, opts.NoFullText
	h.opts.Title, h.opts.Desc, h.opts.Symbols = opts.Title, opts.Desc, true
	h.ed = edit.New(d, mode, h.grid)
	h.ed.SetExpand(!h.noExpand)
	h.makeNotes(d.Caps())
	h.selV, h.selE = make([]gw.VertexIndex, 0, d.Caps().Vertices), make([]gw.EdgeIndex, 0, d.Caps().Edges)
	h.at = make([]gw.EdgeIndex, 0, d.Caps().Edges)
	h.mount()
	svg.PlaceLabels(d)
	// An empty document is shown one unit to a pixel, as Load shows it,
	// so that a vertex added to it is drawn at its size.
	h.fitView()
	h.renderAll()
	return h, nil
}

// refuse reports whether a call on the handle is to be refused, and why.
func (h *Handle) refuse() error {
	switch {
	case h.destroyed:
		return ErrDestroyed
	case h.inHost:
		return ErrReentered
	}
	return nil
}

// Document is the document shown, to read; it is changed through the
// handle, so that the drawing follows.
func (h *Handle) Document() *gw.Document { return h.d }

// Editor is the editor, to read: its selection, state and properties.
func (h *Handle) Editor() *edit.Editor { return h.ed }

// Apply applies a command from the host, drawn and reported to Changed
// as an edit is. The change is valid until the next change, a
// follow-up's included.
func (h *Handle) Apply(c gw.Command) (gw.Change, error) {
	if err := h.refuse(); err != nil {
		return gw.Change{}, err
	}
	h.d.Group()
	ch, err := h.d.Apply(c)
	if back := h.after(ch, nil); err == nil {
		err = back
	}
	return ch, err
}

// Undo undoes the last command, or the action it was part of, and
// reports whether there was one.
func (h *Handle) Undo() bool {
	if h.refuse() != nil {
		return false
	}
	h.d.Group()
	ch, ok := h.d.Undo()
	h.report(ch, nil)
	return ok
}

// Redo applies the last undone command again, or its action.
func (h *Handle) Redo() bool {
	if h.refuse() != nil {
		return false
	}
	h.d.Group()
	ch, ok := h.d.Redo()
	h.report(ch, nil)
	return ok
}

// Load shows another document in place of the one shown, in a new
// editor with the handle's options, mode and hold, its annotations
// cleared. A document of the capacities of the one shown is shown in
// the editor, layouter and arrays the handle already has, so that
// nothing is allocated for them: with doc.DecodeInto, a host shows one
// document after another in the same room, reading each into the
// handle's own Document, or into a second one of its capacities that it
// swaps with it.
func (h *Handle) Load(d *gw.Document) error { return h.load(d, false) }

// load is Load, keeping the view last drawn when keep is set (Reload)
// and fitting the view to the document otherwise.
func (h *Handle) load(d *gw.Document, keep bool) error {
	if err := h.refuse(); err != nil {
		return err
	}
	if d == nil {
		return errMount
	}
	maxFollow, err := followFor(h.follow, d)
	if err != nil {
		return err
	}
	h.d, h.maxFollow = d, maxFollow
	held, mode := h.ed.Held(), h.ed.Mode()
	if !h.ed.Reset(d, mode, h.grid) {
		h.ed = edit.New(d, mode, h.grid)
	}
	h.ed.SetExpand(!h.noExpand)
	if held {
		h.ed.Hold()
	}
	if c := d.Caps(); c != h.layCaps {
		h.lay, h.layCaps = layout.NewBudget(c, h.dummies), c
	}
	if n := len(h.opts.DocIDPrefix) + d.Caps().LabelBytes; cap(h.id) < n {
		h.id = make([]byte, 0, n)
	}
	if c := d.Caps(); c.Vertices != len(h.notesV) || c.Edges != len(h.notesE) {
		h.makeNotes(c)
		h.selV, h.selE = make([]gw.VertexIndex, 0, c.Vertices), make([]gw.EdgeIndex, 0, c.Edges)
		h.at = make([]gw.EdgeIndex, 0, c.Edges)
	}
	clear(h.notesV)
	clear(h.notesE)
	h.placed()
	// A document laid out as it was read, or read with labels placed
	// otherwise, takes the places this layout finds.
	svg.PlaceLabels(d)
	if keep {
		d.SetView(h.shown)
	} else {
		h.fitView()
	}
	h.renderAll()
	h.gesture()
	return nil
}

// Annotate sets the figures drawn on the vertices and edges, by index,
// replacing the last ones; either may be shorter than the document. It
// may be called from a Host method, since it calls no host code: the
// drawing then shows them once the change being reported is done. Only
// what they draw otherwise than the last is changed in the page, each
// element in place, so that a click or a double-click under way on one
// still reaches it. Where an edge's label and another edge's
// annotation, longer than it has been, would be drawn one over the
// other, one moves along its edge clear, where there is room; the rest
// stay where they are.
func (h *Handle) Annotate(vertices, edges []svg.Annotation) error {
	if h.destroyed {
		return ErrDestroyed
	}
	if len(vertices) > len(h.notesV) || len(edges) > len(h.notesE) {
		return errNotes
	}
	clear(h.notesV)
	clear(h.notesE)
	copy(h.notesV, vertices)
	copy(h.notesE, edges)
	if h.inHost {
		h.redraw = true
		return nil
	}
	h.noted()
	return nil
}

// SetMode switches between viewing and editing, ending label editing
// and the gesture under way. Only what the mode draws, and what a drag it
// ended had moved, is changed in the page, as with Annotate.
func (h *Handle) SetMode(m edit.Mode) error {
	if err := h.refuse(); err != nil {
		return err
	}
	// SetMode cancels label editing, so the input goes with it: left
	// showing, it would take text the editor no longer wants. As for
	// Escape in the input, the editor hears first, so the blur that
	// hiding causes finds nothing to commit.
	if h.ed.State() == edit.EditingText {
		h.handle(edit.Event{Kind: edit.TextCancel})
		h.hideInput()
	}
	h.draw(h.ed.SetMode(m), true)
	h.svgEl.Call("setAttribute", "data-mode", h.opts.Mode.String())
	h.syncPalette()
	h.gesture()
	return nil
}

// Layout lays the document out in the flow given, as an undoable
// Layout command, and shows the result. The annotations drawn beside
// their vertices have room (layout.Options.VertexNotes): the handle's
// own, unless the options say how long others are.
func (h *Handle) Layout(o layout.Options, f gw.Flow) (layout.Result, error) {
	if err := h.refuse(); err != nil {
		return layout.Result{}, err
	}
	return h.relayout(o, f.String())
}

// relayout lays out in the flow named, or the document's own for "".
func (h *Handle) relayout(o layout.Options, flow string) (layout.Result, error) {
	text := ""
	if o.All {
		text = "all"
	}
	if _, err := h.d.Apply(gw.Command{Op: gw.Layout, Text: text, Value: flow}); err != nil {
		return layout.Result{}, err
	}
	if o.VertexNotes == nil {
		h.noteRunes = svg.NoteRunes(h.noteRunes, h.notesV)
		o.VertexNotes = h.noteRunes
	}
	res, err := h.lay.Run(h.d, o)
	if err != nil {
		return layout.Result{}, err
	}
	h.placed()
	svg.PlaceLabelsWith(h.d, svg.Options{VertexNotes: h.notesV, EdgeNotes: h.notesE})
	h.fitView()
	h.renderAll()
	return res, nil
}

// fitView shows the whole drawing when any vertex lies outside the
// viewport, so a layout is never off the screen, at most a unit to a
// pixel, so a small drawing is shown at its size (svg.FitView).
func (h *Handle) fitView() {
	w, ht := h.elementSize()
	if h.d.LiveVertices() == 0 {
		// Nothing to fit: one unit to a pixel of the drawing, so that a
		// vertex placed in it is drawn at its size.
		if w <= 0 || ht <= 0 {
			w, ht = 800, 480
		}
		h.d.SetView(gw.Viewport{W: w, H: ht})
		return
	}
	b := svg.Bounds(h.d)
	// The bounds carry the renderer's margin; the vertices themselves
	// are what must be in view.
	x0, y0, x1, y1 := b.X+svg.Margin, b.Y+svg.Margin, b.X+b.W-svg.Margin, b.Y+b.H-svg.Margin
	v := h.d.View()
	if v.W <= 0 || v.H <= 0 || x0 < v.X || y0 < v.Y || x1 > v.X+v.W || y1 > v.Y+v.H {
		h.d.SetView(svg.FitView(h.d, w, ht))
	}
}

// elementSize reads the drawing's size in CSS pixels and gives it to
// the editor, whose Fit scales no further than a unit to a pixel.
func (h *Handle) elementSize() (w, ht float64) {
	el := h.drawing()
	w, ht = el.Get("clientWidth").Float(), el.Get("clientHeight").Float()
	h.ed.SetElementSize(w, ht)
	return w, ht
}

// Zoom zooms the view about its centre, in by a factor above 1 and out
// by one below.
func (h *Handle) Zoom(f float64) error {
	if err := h.refuse(); err != nil {
		return err
	}
	if !(f > 0) || math.IsInf(f, 0) {
		return errZoom
	}
	h.d.Group()
	h.report(h.ed.Zoom(f), nil)
	return nil
}

// Hold holds the editor while the host waits on work of its own, so
// that the user cannot change the document meanwhile (edit.Editor.Hold):
// a gesture under way ends, a label being edited is dropped, and the
// host element carries data-held. The host's own calls still work, and
// Load keeps the hold, so a fetched document is loaded by Hold, fetch,
// Load, Release.
func (h *Handle) Hold() error {
	if err := h.refuse(); err != nil {
		return err
	}
	// As SetMode does, the input goes with the editing the hold
	// cancels, the editor hearing first.
	if h.ed.State() == edit.EditingText {
		h.handle(edit.Event{Kind: edit.TextCancel})
		h.hideInput()
	}
	h.d.Group()
	h.report(h.ed.Hold(), nil)
	h.el.Call("setAttribute", "data-held", "")
	return nil
}

// Release ends the hold, leaving the mode as it was.
func (h *Handle) Release() error {
	if err := h.refuse(); err != nil {
		return err
	}
	h.ed.Release()
	h.el.Call("removeAttribute", "data-held")
	return nil
}

// Fit sets the view to show the whole drawing, at most a unit to a
// pixel, so a drawing smaller than the element is shown at its size,
// centred.
func (h *Handle) Fit() error {
	if err := h.refuse(); err != nil {
		return err
	}
	h.elementSize()
	h.d.Group()
	h.report(h.ed.Fit(), nil)
	return nil
}

// SetTitle names the drawing to a screen reader and describes it, as
// Options.Title and Desc do, and draws it again.
func (h *Handle) SetTitle(title, desc string) error {
	if err := h.refuse(); err != nil {
		return err
	}
	h.opts.Title, h.opts.Desc = title, desc
	h.renderAll()
	return nil
}

// SVG writes the current drawing, a document of its own and so without
// the page's ID prefixes, and one image, as the native renderer writes
// it, rather than the elements a screen reader walks in the page.
func (h *Handle) SVG(w io.Writer) error {
	if h.destroyed {
		return ErrDestroyed
	}
	h.ed.Overlay(&h.opts)
	opts := h.opts
	opts.IDPrefix, opts.DocIDPrefix, opts.Symbols = "", "", false
	return h.r.Render(h.d, opts, w)
}

// Destroy removes the editor from the element and stops the page's
// events reaching it; every later call is refused.
func (h *Handle) Destroy() error {
	if err := h.refuse(); err != nil {
		return err
	}
	h.endGesture()
	h.unmount()
	h.destroyed = true
	return nil
}

// handle passes an event from the page to the editor and shows what
// it did, as one undo step with any follow-up. An event the page
// dispatches while a Host method runs, such as the blur a focus there
// causes, is dropped: the document is locked.
func (h *Handle) handle(e edit.Event) {
	if h.inHost || h.destroyed {
		return
	}
	h.d.Group()
	ch, err := h.ed.Handle(e)
	h.report(ch, err)
}

// after shows a change and reports it, applying each follow-up the
// host returns, and ends the undo step the caller began with Group. The
// loop is the trampoline that makes a host's reaction a tail call
// rather than a call back in. A reaction that cannot be completed is
// taken back with the edit, and after returns why.
func (h *Handle) after(ch gw.Change, err error) error {
	h.draw(ch, false)
	h.gesture()
	if err != nil {
		h.refused(err)
	}
	var back error
	// bound: maxFollow follow-ups, and one more to refuse
	for i := 0; i <= h.maxFollow; i++ {
		if len(ch.Vertices) == 0 && len(ch.Edges) == 0 && !ch.Layout {
			break
		}
		next, ok := h.changed(ch)
		if !ok {
			break
		}
		if h.ed.State() != edit.Idle {
			h.refused(errGesture)
			break
		}
		if i == h.maxFollow {
			back = h.takeBack(errFollow, nil)
			break
		}
		if ch, err = h.d.Apply(next); err != nil {
			back = h.takeBack(errFollowErr, err)
			break
		}
		h.draw(ch, false)
	}
	h.d.EndGroup()
	if h.redraw || h.unplaced && h.ed.State() == edit.Idle {
		h.redraw = false
		h.noted()
	}
	sv, se := h.ed.Selected(h.selV[:0], h.selE[:0])
	// Before the host is given the selection, which it may change.
	h.status(sv, se)
	if n := len(sv) + len(se); n != h.lastSel || n > 0 {
		h.lastSel = n
		h.enter()
		h.host.Selected(sv, se)
		h.leave()
	}
	return back
}

// report is after for an event of the page's, whose refusals the host
// hears through Refused alone.
func (h *Handle) report(ch gw.Change, err error) {
	// discarded: after has given every refusal to Refused already.
	_ = h.after(ch, err)
}

// takeBack takes back the edit and the follow-ups applied so far, as the
// host's reaction could not be completed: it reports why, with the
// follow-up's own refusal if there was one, then the change that took
// them back, to Changed, whose follow-up is not applied. It returns the
// refusal reported.
func (h *Handle) takeBack(why, cause error) error {
	ch, ok := h.d.Discard()
	if !ok {
		why = errKept
	}
	if cause != nil {
		why = errors.Join(why, cause)
	}
	h.refused(why)
	if ok {
		h.draw(ch, false)
		_, _ = h.changed(ch)
	}
	return why
}

// followFor is the follow-up bound for the document: the one asked for,
// or the default, if the document's capacities allow it.
func followFor(asked int, d *gw.Document) (int, error) {
	c := d.Caps()
	if asked < 0 || asked > c.Vertices+c.Edges {
		return 0, errMaxFollow
	}
	if asked == 0 {
		return DefaultMaxFollow, nil
	}
	return asked, nil
}

// draw patches the drawing from a change, with keep in place (patchOne),
// or redraws it.
func (h *Handle) draw(ch gw.Change, keep bool) {
	// The selection loses what the change deleted or folded away before
	// the overlay draws it.
	h.ed.Settle()
	if ch.Layout || !h.patch {
		h.renderAll()
		return
	}
	h.patchElements(ch, keep)
	h.renderOverlay()
}

// changed calls the host's Changed.
func (h *Handle) changed(ch gw.Change) (gw.Command, bool) {
	h.enter()
	c, ok := h.host.Changed(ch)
	h.leave()
	return c, ok
}

// refused calls the host's Refused.
func (h *Handle) refused(err error) {
	h.enter()
	h.host.Refused(err)
	h.leave()
}

// enter and leave bracket a call into host code: the document is
// locked, as it was or not before, and the handle refuses calls.
func (h *Handle) enter() {
	h.inHost, h.wasLocked = true, h.d.Locked()
	h.d.Lock()
}

func (h *Handle) leave() {
	if !h.wasLocked {
		h.d.Unlock()
	}
	h.inHost = false
}
