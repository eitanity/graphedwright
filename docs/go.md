# The Go API

graphedwright is a set of packages under `code.eitanity.com/graphedwright`
that import only the standard library and merilo's `fsm`
(`code.eitanity.com/merilo/fsm`), which imports nothing. They build
with Go and with TinyGo, for the host and for WebAssembly. The full
reference is in the package documentation (`go doc`); this guide shows
how the pieces fit.

| Package | What it holds |
|---|---|
| [`graphedwright`](#graphedwright) (imported as `gw`) | the document, its schema, commands and undo |
| [`layout`](#layout) | the layered layout |
| [`svg`](#svg) | the renderer, the hit test and the default stylesheet |
| [`doc`](#doc) | the JSON format and the built-in schemas |
| `shapes` | a library of common shapes for a schema to provide: start and final nodes, fork bars, packages, notes and flowchart symbols ([Schemas](schemas.md#the-shape-library)); `doc`'s `state-machine` schema imports it |
| [`chart`](charts.md) | charts from plain values, as SVG and as an HTML table, and their default stylesheet |
| [`edit`](#edit) | the editor: input events in, commands out |
| `dom` | the browser binding, for `GOOS=js` only: an editor mounted in an element from Go (`Mount`), or from JavaScript (`Main`) ([browser guide](browser.md)) |

The [tutorial](tutorial.md) walks through a whole program, and
[`example_test.go`](../example_test.go) holds it as a runnable example.

## graphedwright

```go
kinds, err := gw.Compile(schema)      // check the schema once, and copy it
d, err := gw.New(kinds, gw.Caps{})    // allocate everything
ch, err := d.Apply(gw.Command{Op: gw.AddVertex, Kind: 0, Text: "a"})
v := ch.Vertices[0]                    // copy out at once: valid until the next Apply
d.Undo()
d.Redo()
```

- **`Compile(schema)`** checks a schema and refuses an inconsistent
  one, naming the kind. It copies the schema into a `*Kinds` that
  nothing can change afterwards, so any number of documents can share
  it. [Schemas](schemas.md) describes the schema.
- **`New(kinds, caps)`** makes an empty document of the kinds. It
  refuses nil kinds, and kinds with more ports or attributes than the
  capacities allow. [Concepts](concepts.md#capacities) describes the
  capacities.
- **`Reset(kinds)`** empties a document as `New` made it, for the kinds
  given, in the room it has, and allocates nothing. It is refused while
  the document is locked and for kinds the document has no room for,
  and the document is then left as it was.
- **`Grow(caps)`** makes a document of larger capacities that holds all
  this one holds, its undo log among it: the vertices and edges at the
  same indices, the bends, the view, the snapshots of the layouts the
  log reaches back across, and the host's store. A host whose drawing
  has filled goes on in the larger one, and the user keeps their undo.
  Every capacity must be at least the document's. It allocates the new
  document, as `New` does, and leaves this one empty, without the store
  or the log; the store is told of nothing. Load the new one into a
  handle with `h.Load`.
- **Large drawings:** `Find(text, after)` and `FindCount(text)` search
  the labels and IDs; `Around(from, depth, way, in)` marks a
  neighbourhood; `Outline(dst)` lists the vertices in drawing order with
  their depth; `Hidden(v)`, `DrawnAs(v)` and `EdgeHidden(e)` say what a
  fold hides and what an edge is drawn to; `Members(c)` counts what a
  container holds. `FirstIn` and `NextIn` walk a vertex's edges in, as
  `FirstOut` and `NextOut` walk those out. [Concepts](concepts.md#large-drawings)
  describes them.
- **`Kinds()`** is the document's kinds. They are read by index, as
  values: `k.Vertex(i)` and `k.Edge(i)`, with `VertexKinds()` and
  `EdgeKinds()` their numbers and `VertexNamed` and `EdgeNamed` an
  index by name. A kind's lists, such as `Ports()` and `Attrs()`, are
  read-only lists (below).
- **`Apply(cmd)`** applies a command or refuses it, leaving the document
  as it was. It returns the `Change`: the vertices and edges touched,
  and whether the layout is stale. The commands are listed in
  [Concepts](concepts.md#commands-and-undo).
- **`Undo()`, `Redo()`, `CanUndo()`, `CanRedo()`, `ClearUndo()`** work
  the undo log.
- **`Vertex(v)` and `Edge(e)`** read an element by index, as a value:
  `d.Vertex(v).Label()`, `d.Edge(e).From()`. `VertexSlots()` and
  `EdgeSlots()` are the number of indices in use. Deleted elements stay
  as tombstones (`Live()` false) until `Compact()`, which renumbers and
  returns the maps from old indices to new, read by the old index:
  `vmap.At(int(v))` is the new index, or `None` for one dropped.
- **Lists** an element or a kind holds, its ports, attributes and
  bends, are read-only lists: `Len()` and `At(i)`, and `Value(key)` for
  attributes, and `Prefix(n)`, the first n, for points, such as
  `d.Edge(e).Bends().At(0)`. They copy nothing and
  give no way to change the document. Out of range, a read is the zero
  value, or `None` for an index. `gw.PortsOf`, `gw.AttrsOf`,
  `gw.PointsOf` and `gw.EdgesOf` read a caller's own slice the same way, for the
  functions that take a list, such as `gw.LabelRunes`.
- **`VertexByID`, `EdgeByID`, `EdgesAt`, `LiveVertices`, `LiveEdges`**
  answer common questions, **`FirstOut(v)` and `NextOut(e)`** walk a
  vertex's out edges without allocating, **`Parallel(e)`** gives an
  edge's lane among those between the same two vertices, and
  **`EndSlot(e, target)`** and **`EndOffset(e, target)`** where an end is
  spread along its vertex's side among the others drawn to it.
- **`Caps()`, `AttrsUsed()` and `TextUsed()`** are the capacities and
  the use of the shared pools, for a host that grows a document
  (`Grow`) before an edit is refused ([Capacities](concepts.md#capacities)).
- **`Unreachable(dst)`** lists the vertices no root kind reaches, for a
  schema with `Connected`.
- **`Depth(v)` and `Within(v, c)`** answer questions about containers,
  and **`Containers()`** lists them in the order they are drawn, as a
  read-only `gw.VertexList`.
- **`Flow()`** is the way the layers run, set by a `Layout` command.
  **`View()`** is the viewport, the part of the drawing shown; empty, it
  shows the whole drawing.

Five calls change the document outside the command log. They are for a
front end, a layout engine or a loader, not for edits a user should be
able to undo. Each checks its parameters and does nothing while the
document is locked; those that report a result report false then:
- **`SetView(v)`** sets the viewport: its corner within `gw.MaxCoord` of
  the origin, its width and height from 0 to `gw.MaxCoord`. The editor
  sets it to pan and zoom.
- **`SetFlow(f)`** sets the way the layers run, for a loader; a
  `Layout` command sets it so that it can be undone.
- **`Place(v, p, placed)`** sets a vertex's position.
- **`Fit()`** fits every container around what it holds.
- **`SetBends(e, pts)`** gives an edge its route, checked and copied.
- **`SetLabelAt(e, t)`** gives an edge the place along its route where
  its label is drawn, a fraction from its source to its target, negative
  for the label on the other side of its line; like its bends, it holds
  for the ends where they are, and a new route or `ClearBends` drops
  it. An edge's `LabelAt()` is the place, or 0 for the middle.
  **`ReserveBends(e, n)`** reserves n points and returns a
  `gw.BendWriter` to build the route in place, as a layout does before
  placing the ends: `Set(i, p)`, `At(i)`, `Move(to, from, n)` and
  `Keep(n)`. Every write is checked, and once the reservation is no
  longer the edge's own, after `ClearBends`, another reservation or
  `Compact`, the writer writes nothing.

`Lock` makes a document read-only through its methods until `Unlock`:
`Apply` refuses with `gw.ErrLocked`, and the rest do nothing. It is for
code that hands the document to other code that may only read it, as
`dom` does while a host's method runs.

`SetStore(s)` gives the document a host's `gw.Store`, for data of the
host's own on its elements, changed by `HostChange` commands and undone
with the rest ([Concepts](concepts.md#host-data)). It is refused for
nil, while locked, and once the undo log holds anything.

`Discard` takes back every command applied since the open `Group` and
forgets them, so that they cannot be redone: for code whose reaction to
an edit cannot be completed, so that the edit and the reaction stand or
fall together, as `dom` does with a host's follow-ups. It does nothing,
and reports false, when the group held more commands than the undo
depth and its first has fallen off the log.

## layout

```go
l := layout.New(d.Caps())     // allocate the working arrays once
d.Apply(gw.Command{Op: gw.Layout, Text: "all", Value: "top-to-bottom"})   // so it can be undone
res, err := l.Run(d, layout.Options{All: true})
```

`Run` places every vertex that isn't placed and routes the long edges.
With `All`, it places every vertex. Precede it with a `Layout` command
when the layout should be undoable, and to change the flow.

| Option | Default | Meaning |
|---|---|---|
| `Pitch` | 160, or 96 top to bottom | the least distance between layers; more where wide vertices or, left to right, edge labels need it |
| `Gap` | 24 | the least gap between vertices in a layer |
| `Grid` | 8 | the grid positions snap to |
| `Sweeps` | 8 | the crossing-reduction passes |
| `All` | false | lay out placed vertices too |
| `VertexNotes` | none | how many characters the annotation drawn on each vertex has, by index, so that one drawn beside its shape has room there: `svg.NoteRunes(nil, notes)` gives them |

`Result` gives the number of layers, the edge crossings left, and the
edges taken as reversed to break cycles, so a host can mark them.

A long edge has a placeholder node, a **dummy vertex**, in each layer it
crosses. The layouter's budget for them is 8 per edge capacity, shared
by every edge, and most of its working arrays grow with it: at 128
vertices and 512 edges, a layouter is about 1.4 MB, of which each unit
of budget is about 61 KB. A host whose edges cross few layers can make
one with a lower budget, `layout.NewBudget(d.Caps(), 2)`; `Run` refuses
a document that needs more dummies than the budget, naming it. In the
browser binding, `dom.Options.Dummies` sets it.

A label at the middle of its route can cross another edge, label or
vertex. After a layout, `svg.PlaceLabels` moves each such label along
its route to the nearest place where it crosses nothing, or fewest
(`Document.SetLabelAt`). The browser binding and the command do this
after a layout and when a document is read; a program that runs the
layout itself, or reads a document with `doc.Decode`, which lays out
one without positions, does it too:

```go
svg.PlaceLabels(d) // after each layout, or once a document is read
```

A drawing rendered with annotations (`svg.Options.VertexNotes`,
`EdgeNotes`) is placed with them, `svg.PlaceLabelsWith(d, opts)`: an
edge's annotation is then kept clear as its label is, and both stay off
the annotation under a name drawn outside its shape. Give the layout
the vertices' annotations too, so that it keeps room for those drawn
beside their shapes. The browser binding does both with the annotations
the handle has. Placed again with other annotations, only the texts that
are over something move:

```go
res, err := l.Run(d, layout.Options{All: true, VertexNotes: svg.NoteRunes(nil, opts.VertexNotes)})
svg.PlaceLabelsWith(d, opts)
```

It keeps nothing and allocates nothing. Each place tried is tested
against every other edge, so the work grows as the square of the
edges: a document with more than `svg.PlaceEdges` (128) edges keeps its
labels where they are. A
document that needs more placeholder points than the budget (8 per edge
capacity) is refused with an error. The same input always gives the
same layout.

## svg

```go
err := svg.Render(d, svg.Options{Title: "My graph", Style: svg.Stylesheet}, w)
```

`Render` writes the whole document as SVG to any `io.Writer`. It
allocates nothing per element. A `svg.Renderer` (from `svg.New()`) keeps
its buffer between renders and can also write one vertex, one edge or
the overlay alone (`RenderVertex`, `RenderEdge`, `RenderOverlay`), for
patching a page in place.

| Option | Meaning |
|---|---|
| `Mode` | `svg.View` or `svg.Edit`; the overlay's selection and feedback are drawn in edit mode |
| `Title`, `Desc` | the SVG's `<title>` and `<desc>` |
| `Style` | a stylesheet to embed, such as `svg.Stylesheet`; empty for none |
| `VertexNotes`, `EdgeNotes` | annotations by index: `{Text, Class, Weight, Icon}`, a figure under a vertex's label or at an edge's middle; `Icon` names an icon the schema declares, drawn after a vertex's label ([Browser](browser.md)) |
| `CharWidth`, `FontSize` | the label metrics used to cut long labels, 7 and 12 by default |
| `DefaultWeight` | the stroke width of an unweighted edge, 1.5 by default |
| `Selection`, `Ghost`, `Marquee`, `Target`, `Placing` | the overlay's contents (`Placing`, a vertex kind outlined at `PlacingAt` where it would be added); an `edit.Editor` fills these with `Overlay(&opts)`, and is itself the `Selection`, which the renderer reads by position; `svg.Selected{V, E}` is one a caller holds |
| `Hover`, `HasHover` | a vertex whose cut texts the overlay draws in full, in either mode; the editor sets the one under the pointer when idle |
| `NoFullText` | writes a cut text without its full text after it, which the stylesheet shows on hover; its title still holds it |
| `IDPrefix` | goes before the renderer's own IDs, the title's and the arrowheads', for more than one drawing in a page |
| `DocIDPrefix` | goes before each vertex's and edge's `id`, so that a document cannot take an ID the page uses |
| `Focus`, `FocusHide` | the vertices in focus, by index: the rest, and the edges not between two in focus, are drawn with the class `dim`, or with `FocusHide` not at all; nil for no focus |
| `Symbols` | the drawing is a graphics document a screen reader walks, named by `Title` and described by `Desc`, rather than one image: each vertex and edge a graphics symbol named by its kind's title and label, an edge also by its ends, and the overlay hidden ([Browser](browser.md#accessibility)); `dom` sets it in the page |

The output is the same, byte for byte, on every platform, so it can be
compared in tests. The viewport is the document's `View`, or when that
is empty, the box around every vertex and bend with a margin
(`svg.Bounds`). [The browser guide](browser.md#styling) lists the
classes it writes.

To serve drawings from a web server:

```go
http.HandleFunc("/graph.svg", func(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	if err := svg.Render(d, svg.Options{Style: svg.Stylesheet}, w); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
})
```

The geometry the renderer draws from is also exported:

- **`HitTest(d, p)`** names what is drawn at a point: a port, a
  vertex's outline band, a vertex or its name drawn outside its shape,
  an edge (its path or its label), a container, or the background.
- **`ContainerAt(d, p, v)`** is the container vertex `v` would go in if
  dropped at `p`; never a folded one.
- **`EdgeDrawn(d, e)`** and **`Merged(d, e)`** say whether an edge is
  drawn, and which edge, and how many, a fold draws it as one with.
- **`HandleBox(d, v)`** is the square of a vertex's resize handle, on
  its bottom right corner.
- **`VertexLabelBox` and `EdgeLabelBox`** are where a label is drawn,
  for placing an input to edit it; **`EdgeLabelInputBox`** is the
  edge's box level about the same centre, where its label is turned to
  read along its run, since text is typed level.
- **`PortOn(d, v, p)`** is where a port is drawn: on its box's side,
  or on the outline of a provided shape. **`Bounds`** is the box around
  the drawing.

## doc

```go
d, err := doc.Decode(data, doc.Options{Schemas: doc.Builtin()})
d, name, err := doc.DecodeNamed(data, opts)      // also the schema's name
err = doc.Encode(d, name, w)
```

`Decode` reads the [document format](format.md). It refuses anything
the schema or the capacities don't allow, naming where. A document
without positions is laid out unless `NoLayout` is set.

- **Schemas:** `Options.Schemas` lists the schemas the reader knows by
  name. `doc.Builtin()` gives `basic`, `use-case`, `threat-model` and
  `state-machine`;
  append your own as `doc.Named{Name, Kinds}`. Every document decoded
  with one shares its `Kinds`.
- **Capacities:** `Options.Caps` gives the capacities of the document
  made.
- **Into a document held:** `doc.DecodeInto(d, data, opts)` empties `d`
  and reads the document into it, at `d`'s capacities, so that a host
  showing one document after another allocates nothing for them. A
  document that doesn't fit them is refused before `d` is touched, and
  `d` is left as it was; a document refused for anything else leaves
  `d` empty. It returns the schema's name. `Options.Layouter`, made for
  the capacities, lays out a document without positions instead of a
  layouter made for it.
- **Host data:** `Options.Codec` reads each `data` member, and
  `EncodeWith(d, name, opts, w)` writes them through the same codec
  ([Host data](format.md#host-data)).

`Encode` writes the live content deterministically.

## edit

An `edit.Editor` turns input into commands. It knows nothing of the
browser, so a test or another front end can drive it with events:

```go
e := edit.New(d, edit.Edit, 8)        // the grid is the snap and nudge step
e.Reset(d2, edit.Edit, 8)             // another document of d's capacities, in the same arrays
ch, err := e.Handle(edit.Event{Kind: edit.PointerDown, Point: gw.Point{X: 220, Y: 100}})
ch, err = e.Handle(edit.Event{Kind: edit.PointerUp, Point: gw.Point{X: 300, Y: 140}})   // a drag: a Move
ch, err = e.Handle(edit.Event{Kind: edit.Key, Key: "Delete"})
```

- **Events:** `PointerDown`, `PointerMove`, `PointerUp`, `Wheel`, `Key`,
  `DoubleClick`, `PaletteStart` (a vertex kind to place, or an edge kind
  to choose), `TextDone`, `TextCancel`, `Blur`, `Resize` and `Context`.
  Points are in document units, or, once a `Resize` event has given the
  element's size, in its pixels, mapped through the document's view. A
  press with `Button: 2` starts nothing. While a vertex kind from the
  palette is carried, `Placing()` outlines it where a release would add
  it, once the pointer has moved; a host that knows the pointer is off
  the drawing sets `Off` on the move, which takes the outline away, and
  on the release, which then adds nothing, as a click on the palette
  should. With `Off` never set, a release adds the vertex wherever it
  is.
- **Context requests:** a `Context` event ends the gesture under way,
  as Escape does, and selects what is at its point unless it is
  already selected; on the background it selects nothing. With
  `Keyboard` set it is on the selection instead. `Context()` then
  reports the request, what it hit and where, for the host's own
  menu, whose actions are commands.
- **Return value:** each `Handle` returns the `Change` and the refusal,
  if any.
- **State:** `State`, `Selected`, `Hover`, `Editing`, `EditText`,
  `Typed` and `ResizeHandle` report where the editor is, which is what
  a front end needs to draw it. `EditText` is what the label input
  starts with: the label, or the value of the attribute the kind edits
  in its place (`EditAttr`). `Opened` is the element the last event
  opened, of a `NoText` kind, which gets no input. `Selected(dstV, dstE)` appends the
  selection to buffers you give, within their capacities, as `EdgesAt`
  does.
- **View:** `Zoom(factor)` zooms about the view's centre and `Fit()`
  shows the whole drawing, for a front end's buttons; Ctrl with `=`,
  `-` and `0` do the same from the keyboard. `Fit` never scales the
  drawing past a unit to a pixel: one smaller than the element is shown
  at its size, centred. It knows the element's size from
  `SetElementSize(w, h)`, in CSS pixels, which leaves the events' points
  as they are given, or else from a `Resize` event; knowing neither, it
  takes the drawing's bounds. `svg.FitView(d, w, h)` is the view it
  sets.
  `Overlay(&opts)` fills the renderer's options to draw the selection,
  the feedback, and the cut texts of the vertex under the pointer
  (`Expanded()`); `SetExpand(false)` turns that last off.
  `Select(vertices, edges)` sets the selection for a host, leaving the
  view where it is, and refuses an element not live or hidden in a
  folded container, leaving the selection as it was. `EditLabel(v)`
  selects a vertex alone and begins editing its label as Enter on it
  does, refused for one not live, hidden, or of a `NoText` kind, and in
  view mode, held or during a gesture.
- **Large drawings:** `Reveal(v)` unfolds what holds a vertex, as one
  step for undo, selects it and centres it; `Focus(depth, way)` focuses
  on the selection's neighbourhood, `Unfocus()` ends it, `InFocus(v)`
  reads it and `SetFocusHide(true)` leaves the rest undrawn; Ctrl with
  `[` and `]` fold and unfold the one selected container. `Settle()`
  drops from the selection what a change the editor did not make
  deleted or folded away.
- **A host's own palette:** `Place(kind, p)` adds a vertex of any
  kind, one the palette leaves out (`NoPalette`) included, at a
  document point as a drop from the palette does: snapped, kept in
  the view, placed, in the container there that takes it, selected
  alone, as one undo step; refused in view mode, while held, during a
  gesture and for a kind that is not a vertex kind. `ShowPlacing(kind,
  p)` has the overlay outline the kind where `Place` would put it, and
  `ShowPlacing(gw.None, p)` clears it; `Placing()` reads it, or the
  palette item being carried, and
  `Overlay` passes it to the renderer (`svg.Options.Placing`).
- **Connecting by keys:** Ctrl+Enter with one vertex selected starts
  an edge from it, at its first port, to the first end after it the
  schema lets it join (`Linking`); Tab and Shift+Tab choose the next or
  the one before, a vertex without ports or a port of one with them,
  an arrow the port it starts at, and Enter adds it, refused as a drag
  is, as one step for undo. `Ghost` and `Target` show it, and `Link()`
  reports it. A vertex that can join none is refused with
  `ErrNoEdgeKind`.
- **Properties:** `Properties()` describes the one selected element for
  a panel, and `SetLabel` and `SetAttr` change it as commands.
- **Mode:** `SetMode(edit.View)` turns editing off; edits are then
  refused with `edit.ErrView`. It ends the gesture under way and returns
  the change that puts a drag back, for the host to draw.
- **Hold:** `Hold()` stops the user's edits while the host waits on
  work of its own, ending the gesture under way and returning the
  change the drag's return made; the user's edits and gestures, but a
  pan, are then refused with `edit.ErrHeld`, while hover, pan, zoom and
  the host's own commands work. `Release()` ends it, in the mode it was
  in, and `Held()` reports it.

In a browser, `dom.Mount` puts an editor in an element and drives it
from the element's events; [the browser guide](browser.md#a-host-written-in-go)
shows a host written in Go.

[The browser guide](browser.md#using-the-editor) lists what each gesture
does.

## Coding rules

The packages keep to rules that let them run in TinyGo and in a browser
without pauses, and that keep each package's state its own:
- **No allocation once made:** capacities are fixed when a document is
  made, and nothing allocates afterwards.
- **Bounded work:** no recursion, and every loop has a stated bound.
- **No `fmt`, `reflect` or `unsafe`.**
- **Allocation-free hot paths:** the render path and the editor's event
  path don't allocate.
- **The browser binding's pointer path:** a move calls into Go only
  over a drawing, or while a pointer is down in one. In Go it allocates
  only the strings and calls handed to the page, within a stated bound
  per move, the same at any drawing's size and however many are
  mounted. Built with TinyGo, a host should pass `-stack-size=32KB`:
  TinyGo allocates a stack of that size for each call from the page.
- **JavaScript functions at start-up alone:** the browser binding makes
  each `js.Func` in one function, once, and routes every event through
  them by where it happened.
- **Sealed state:** a document, its kinds, an editor, a handle, a
  layouter and a renderer have no exported field, and no exported
  method returns a slice, a map or an open pointer into its state; reads
  are values and read-only lists, and changes are commands or checked
  methods.

`make ci` checks all of these, with the linters and the project's own
analyzers in `internal/lint`, and it checks the TinyGo build stays under
1.25 MiB.
