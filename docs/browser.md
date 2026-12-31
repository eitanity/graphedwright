# In the browser

The browser build is the library compiled to WebAssembly, with a small
JavaScript API on a global `graphedwright` object. It draws a document
in an element of your page and, in edit mode, lets people edit it with
the pointer and keyboard. The [tutorial](tutorial.md#part-2-in-a-web-page)
builds a page step by step; [`web/tutorial.html`](../web/tutorial.html)
is a complete small one, and [`web/index.html`](../web/index.html) the
full demo.

## Building and serving

Build with either toolchain:

```sh
# Go: about 3 MB
GOOS=js GOARCH=wasm go build -trimpath -o graphedwright.wasm ./cmd/graphedwright-wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" .

# TinyGo: under 1.25 MiB
tinygo build -o graphedwright.wasm -target wasm -opt=z -no-debug -stack-size=32KB ./cmd/graphedwright-wasm
cp "$(tinygo env TINYGOROOT)/targets/wasm_exec.js" .
```

TinyGo runs each call from the page into Go, such as a pointer event,
on a stack of its own that it allocates for the call: 64 KB unless
`-stack-size` says otherwise. At 32 KB each event allocates half as
much, so the collector runs half as often; every page graphedwright
tests is built at 32 KB. A drawing's listeners call into Go only for a
move over it, or while a pointer is down in it.

Each toolchain needs its own `wasm_exec.js`. Serve the `.wasm` file
(as `application/wasm`), `wasm_exec.js`, the stylesheet
[`svg/graphedwright.css`](../svg/graphedwright.css) and your page.
`make demo` builds both and serves the demo on
<http://127.0.0.1:8001/>, choosing the toolchain with `?toolchain=tinygo`.

```html
<link rel="stylesheet" href="graphedwright.css">
<div id="graph" style="height: 520px"></div>
<script src="wasm_exec.js"></script>
<script>
  const go = new Go();
  WebAssembly.instantiateStreaming(fetch("graphedwright.wasm"), go.importObject).then(({ instance }) => {
    go.run(instance);
    const g = graphedwright.create(document.getElementById("graph"), { schema: "basic" }).ok;
    graphedwright.load(g, { schema: "basic", vertices: [{ id: "a", kind: "box", label: "hello" }] });
  });
</script>
```

The stylesheet holds the drawing's look and the few rules the binding's
own elements need, such as placing the label input. Give the element a
height; the drawing fills it below the palette.

### Content Security Policy

The library needs one allowance beyond a strict policy:
`'wasm-unsafe-eval'`, to compile the WebAssembly. It runs no inline
script, uses no `eval`, and positions its label input through
`element.style`, which a policy does not restrict. The demo server sends
this policy, which a host can start from:

```
default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline';
img-src 'self' data: blob:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'
```

`'unsafe-inline'` in `style-src` is only for the demo pages' own
`<style>` blocks. Keep page scripts in files, as
[`web/tutorial.js`](../web/tutorial.js) is.

The binding inserts the SVG it renders with `innerHTML`. That is safe,
since every string in it is escaped, but a page that enforces Trusted
Types (`require-trusted-types-for 'script'`) will refuse it.

## The API

Every call returns `{ok: value}` or `{error: "reason"}` and never
throws. The first argument of every call after `create` is the handle
`create` returned.

| Call | What it does |
|---|---|
| `create(element, options)` | mounts an editor in the element and returns a handle |
| `load(g, document)` | replaces the document with one in the [format](format.md), as a JSON string or an object; laid out if it has no positions |
| `export(g)` | the document as an object in the format |
| `svg(g)` | the current drawing as SVG text, one image, as the command line writes it |
| `setMode(g, "view" \| "edit")` | switches between viewing and editing |
| `layout(g, {all, flow})` | lays the document out; `all` includes placed vertices, `flow` is `"left-to-right"` or `"top-to-bottom"` (the document's own if absent). An annotation drawn beside its shape has room, as set by `annotate` before it. Returns `{layers, crossings}` |
| `undo(g)`, `redo(g)` | undo or redo the last command, or the editor action it was part of, such as a drag or a nudge of several vertices; `ok` is whether there was one |
| `properties(g)` | the one selected vertex or edge, described for a properties panel, or `null` (below) |
| `setLabel(g, text)` | relabels the one selected vertex or edge |
| `setAttr(g, key, value)` | sets an attribute of the one selected vertex or edge; `""` removes it |
| `addPort(g, {name, side, max})` | gives the one selected vertex a port of its own; `side` is `"left"`, `"right"`, `"top"` or `"bottom"` |
| `deletePort(g, name)` | removes a port of the one selected vertex's own that no edge uses |
| `zoom(g, factor)` | zooms the view about its centre: in by a factor above 1, out by one below |
| `fit(g)` | shows the whole drawing, scaled down to fit the element when it is larger, and at its own size, a unit to a pixel and centred, when it is smaller |
| `find(g, text, after)` | the ID of the next vertex after the one with the ID `after`, or from the first, whose label or ID holds the text, its case folded; `null` for none |
| `reveal(g, id)` | unfolds the folds a vertex is in, as one step for undo, selects it and centres it |
| `fold(g, id)`, `unfold(g, id)` | folds a container into one vertex, or unfolds it, as a command |
| `focus(g, depth, way)` | dims all but the selection and the vertices within `depth` edges of it; `way` is `"both"`, `"successors"` or `"predecessors"`. `ok` is false with nothing selected |
| `unfocus(g)` | ends the focus |
| `outline(g)` | the vertices in drawing order, each container before what it holds: `[{id, label, depth, folded, holds}]` |
| `hold(g)`, `release(g)` | hold the editor while the page waits on work of its own, and release it (below) |
| `setTitle(g, title, desc)` | names the drawing to a screen reader and describes it, as `create`'s `title` and `desc` do; call it again as the document changes ([Accessibility](#accessibility)) |
| `annotate(g, {id: {text, class, weight, icon}})` | draws a figure on each element named, replacing the last set: text under a vertex's label or at an edge's middle, a class added to it, on an edge a weight that sets its stroke width, and on a vertex an icon the schema declares, drawn after its label |
| `on(g, event, callback)` | listens for an event (below) |
| `destroy(g)` | removes the editor and frees what it holds |
| `registerSchema(name, schema)` | checks a schema described as an object and adds it, or refuses it ([Schemas](schemas.md#defining-a-schema-in-a-web-page)) |

### `create` options

| Option | Meaning |
|---|---|
| `schema` | a schema's name (`"basic"`, `"use-case"`, `"threat-model"`, `"state-machine"` or one registered), or a schema object; `"basic"` by default |
| `mode` | `"edit"` (the default) or `"view"` |
| `caps` | capacities: `vertices`, `edges`, `portsPerVertex`, `attrsPerElement`, `attrs`, `labelBytes`, `textBytes`, `undoDepth`, `undoLayouts`, `bendsPerEdge`; any left out take their defaults ([Concepts](concepts.md#capacities)) |
| `grid` | the snap and nudge step, 8 by default; kept when a document is loaded |
| `patch` | `false` redraws everything on every change instead of only what changed |
| `expand` | `false` stops the overlay drawing in full the cut texts of the shape under the pointer |
| `fullText` | `false` writes a cut text without its full text after it, in the page and in `svg(g)`, so the stylesheet cannot show it on hover; its tooltip still holds it |
| `idPrefix` | goes before each vertex's and edge's `id` in the page, so that a document cannot take an ID the page uses; letters, digits, `-` and `_` |
| `title`, `desc` | the drawing's name and description for a screen reader; `setTitle` changes them ([Accessibility](#accessibility)) |

A number option that is `NaN` or infinite counts as absent and takes its
default, in `create` and in `annotate`.

### Events

| Event | Callback argument |
|---|---|
| `"change"` | `{vertices: [id], edges: [id], layout}`: what a command changed, and whether everything was redrawn |
| `"select"` | `{vertices: [id], edges: [id]}`: the selection, when it changes |
| `"error"` | the text of a refusal, such as `edge would make a cycle: a → b → a` |
| `"edit-label"` | `{id, text}`: a label, or the attribute its kind edits in its place, is about to be edited in the input, which starts with `text` |
| `"context"` | `{target, id, port, x, y, clientX, clientY, keyboard, vertices: [id], edges: [id]}`: a context request on the drawing (below) |
| `"open"` | `{target, id}`, the target `"vertex"` or `"edge"`: an element of a kind not edited in place (`noText`) was double-clicked or typed at; it is selected, and no input is shown, so the page can open its own editor of it |

Callbacks run as a microtask, just after the call or the event that
caused them, never in the middle of a redraw. One that throws is
reported by the browser like any uncaught exception and doesn't affect
the editor.

### Holding the editor

`hold(g)` stops the user changing the document while the page does
something it must finish first: a fetch, a save, a check that runs
elsewhere. A drag, connection, marquee, placement or resize under way
ends, a drag going back to where it began, and a label being edited is
dropped. While held, every press, double-click, palette item and key
that would edit is refused, and the `"error"` callback says so. Hover,
pan, zoom, Tab and context requests still work, so the user can look.
The page's own calls are not held, and `load` keeps the hold. The host
element carries `data-held` meanwhile, for the stylesheet.
`release(g)` ends the hold, in the mode it was in.

Loading a document is hold, fetch, load, release:

```js
async function open(g, url) {
  graphedwright.hold(g);
  try {
    graphedwright.load(g, await (await fetch(url)).text());
  } finally {
    graphedwright.release(g);
  }
}
```

A check that waits is the same around the edit just made: hold on its
`"change"`, and when the answer comes, keep the edit or `undo` it.
Nothing else can have been edited in between.

### Context requests

A context request is the browser's `contextmenu` on the drawing: a
secondary click, Ctrl+click on a Mac, the menu key, or a long press. The
editor ends any gesture under way, as Escape does, and settles the
selection: what was hit, unless it is already selected, when the
selection stays, so an action applies to all of it; on the background,
nothing. With a `"context"` listener the browser's own menu is not
shown, and the listener hears the request once the selection is drawn:

- `target` is `"vertex"` (a container among them), `"edge"`, `"port"`
  or `"background"`, and `id` the element's, the vertex's for a port,
  whose name is `port`;
- `x` and `y` are in document units, `clientX` and `clientY` in the
  page's, where a menu goes;
- `keyboard` is true for the menu key or Shift+F10, which have no
  pointer: the request is then on the selection, at its centre;
- `vertices` and `edges` are the selection.

The menu and its items are the page's. Its actions are the editor's
calls (`setLabel`, `setAttr`, `addPort`, `deletePort`, `layout`), so
`undo` and Ctrl+Z take them back as any edit:

```js
const menu = document.getElementById("menu");   // a positioned list, hidden
graphedwright.on(g, "context", (req) => {
  if (req.target !== "vertex") return;
  menu.style.left = req.clientX + "px";
  menu.style.top = req.clientY + "px";
  menu.hidden = false;
  menu.onclick = (ev) => {
    menu.hidden = true;
    if (ev.target.dataset.action === "rename") graphedwright.setLabel(g, prompt("Label") || "");
  };
});
```

A secondary press starts nothing on the drawing: no drag, no marquee.

### Properties

`properties(g)` describes the one selected vertex or edge:

```js
{
  id: "f3", element: "edge", kind: "data flow", label: "REST",
  from: "web", to: "api",                 // edges only
  attrs: [
    { key: "protocol", value: "HTTP", kind: "text", choices: [], required: false, known: true },
    { key: "encrypted", value: "no", kind: "choice", choices: ["unknown", "yes", "no"], required: false, known: true },
    …
  ]
}
```

The attributes come in the schema's order, then any the element carries
that its kind does not name (`known: false`). A bounded number also has
`min` and `max`, either of which may be `Infinity`. `setLabel` and `setAttr`
are commands: the schema checks them, so a word for a number comes back
as an error, and `undo` takes them back. Build the panel with DOM calls,
not HTML strings, since labels and values are user text.

## A host written in Go

An application written in Go and compiled to WebAssembly mounts the
editor from Go, holds its document and hears its changes in Go, with
no JavaScript in the page but the loader. It never needs the
`graphedwright` object: its `main` calls `dom.Mount` rather than
`dom.Main`, and the build then carries none of the object's code.

```go
type app struct {
	dom.NoHost // the methods this host does not need
	h *dom.Handle
}

// Changed is told what each change drew. It reads the document and may
// annotate; a command it returns is applied in the same undo step.
func (a *app) Changed(ch gw.Change) (gw.Command, bool) {
	d := a.h.Document()
	notes := make([]svg.Annotation, d.VertexSlots())
	for _, v := range ch.Vertices {
		notes[v] = svg.Annotation{Text: "changed"}
	}
	a.h.Annotate(notes, nil)
	return gw.Command{}, false
}

func main() {
	d, _ := doc.Decode(data, doc.Options{Schemas: doc.Builtin()})
	a := &app{}
	el := js.Global().Get("document").Call("getElementById", "graph")
	a.h, _ = dom.Mount(el, d, dom.Options{IDPrefix: "g1-"}, a)
	select {} // keep the program alive for the editor's events
}
```

- **The handle** draws whatever the host changes through it: `Apply`,
  `Undo`, `Redo`, `Load`, `Layout`, `SetMode`, `Annotate`, `Zoom`,
  `Fit`, `Place` and `Destroy`; `Ghost` draws, and changes nothing. `Hold` and `Release` hold the editor while the
  host waits on work of its own, as `hold(g)` and `release(g)` do. `Document` and `Editor` are for reading; change
  the document through the handle, so that the drawing follows.
- **Figures that change while the user works:** `Annotate` and `SetMode`
  may be called at any moment, by a simulation as it runs, for one.
  They change in the page only what is drawn otherwise, each element in
  place, so a press, a click or a double-click under way on a name still
  reaches it. Where an edge's label and another edge's annotation would
  be drawn one over the other, one of them, or both, move along their
  edges clear of the other, once no gesture is under way. They are placed only when an
  annotation is longer than it has been since the last `Load` or
  `Layout`, so figures that count do not make the labels jump. An editor
  mounted with `NoPatch` draws the whole drawing again instead, and a
  click under way can be lost, as it can when `Load`, `Layout` or a
  change of the view does. Where the palette is shown, a mode change
  shows or hides its bar, which moves the drawing under the pointer.
- **Showing one document after another:** `Load` of a document at the
  capacities of the one shown keeps the handle's editor, layouter and
  arrays, so nothing is allocated for the capacities. Read each into
  the handle's own document and load it:
  `doc.DecodeInto(h.Document(), data, opts)`, then `h.Load(h.Document())`.
  A document too big for them is refused, and the one shown is left as
  it was.
  When the document shown has filled, `g, err := h.Document().Grow(caps)`
  and `h.Load(g)` go on in a larger one, keeping what the user can undo.
- **Keeping the user's place:** a host that builds its document again,
  after an undo of its own for one, loads it with `h.Reload(d)`, which
  is `Load` keeping the view last drawn where `Load` fits the drawing,
  and then gives back what was selected with `h.Select(vertices,
  edges)`. `Select` leaves the view where it is, where `Reveal` pans to
  its vertex, and is reported to `Selected` as a click is. An element
  not live, or hidden in a folded container, is refused, reported to
  `Refused`, and the selection is left as it was. The editor's own is
  `Editor.Select`.
- **Offering a name to type over:** `h.EditLabel(v)` selects vertex `v`
  alone and opens the label input over it, holding its label selected,
  as Enter on it does, so a host that names a vertex itself, one added
  on a drop for one, lets the user type the real name at once. It is
  reported to `Selected` and `EditingLabel`; the text typed is one
  `Relabel` (or `SetAttr` for a kind with an `EditAttr`), one undo
  step. A vertex not live, hidden in a fold or of a `NoText` kind, and
  a call in view mode, held or during a gesture, are refused, reported
  to `Refused`, and nothing opens. The editor's own is
  `Editor.EditLabel`.
- **Naming the drawing:** `dom.Options.Title` and `Desc` name it to a
  screen reader and describe it, and `h.SetTitle(title, desc)` changes
  them as the document changes ([Accessibility](#accessibility)).
- **The host** implements `dom.Host`: `Changed`, `Selected`,
  `Refused`, `EditingLabel`, `Context`, `Opened`, which hears an
  element of a `NoText` kind double-clicked or typed at, and `Gesture`,
  which hears the editor's gesture begin and end. It embeds `dom.NoHost` to
  leave out the ones it doesn't need. Each method runs after the change
  it reports is drawn. The selection `Selected` is given is a copy,
  valid only for the call.
- **Holding the page during a gesture:** `Gesture(true)` comes once
  when the editor's `State` leaves `edit.Idle`, and `Gesture(false)`
  once when it comes back, however the gesture ended: the pointer let
  go or cancelled, Escape, a blur, a context request, `Hold`,
  `SetMode`, `Load`, `Reload` or `Destroy`. A press that has not
  moved, a pan, a palette item carried and label editing are gestures;
  a click on an edge, a hover, a wheel zoom and `Undo` are not. The
  true comes before the event's other calls; the false before its
  last `Changed` and `Selected`, so a follow-up from that `Changed` is
  applied. A host holds the rest of its page between the two, with no
  need to poll the editor.
- **The binding makes its JavaScript functions once:** the object's at
  `Install`, and one listener per event the first time a handle is
  mounted, shared by every handle in the page and routed by where the
  event happened. A drag goes to the handle it began in alone, and a
  hover to the one under the pointer. The window listens only while a
  pointer is down in a handle, so a move elsewhere on the page calls
  into nothing. `Mount`, `Load`, `Annotate`,
  `SetMode`, the redraws and `Destroy` make none, so there is nothing
  to release; `dom.FuncsMade` counts them for a test.
- **A host that handles its page's events** mounts with
  `Options.HostEvents`. The handle then adds no listener and makes no
  function, and the host passes it the events it hears with
  `h.Event(ev)`, which reports whether the handle took the event:
  - pointer down, move, up, cancel and leave; wheel; double-click;
    context menu; key down; input; blur or focusout; and click;
  - a move with no pointer down is a hover, and is passed only if the
    host wants hovers (cut labels drawn in full);
  - while `h.Holding()` is true, a pointer is down in the handle, and
    the host passes its moves, release and cancel wherever they happen,
    so it need listen for moves only then.

  Each event then calls into Go once, for the host's own handler.
- **Context requests** reach `Context(req, client)` when
  `Options.Context` is set, and only then is the browser's menu not
  shown: `req` is the editor's `ContextRequest` (the hit by index, the
  point in document units, and whether it came from the keyboard), and
  `client` is where to put a menu. The menu acts once `Context` has
  returned, through `Apply`, so its commands are undone as any edit.
- **Inside a host method the document is locked.** Calls that change
  it, through the handle or the document, are refused (`dom.ErrReentered`,
  `gw.ErrLocked`); reading and `Annotate` are allowed. To answer a
  change with a command, return it from `Changed`. It is applied in the
  same undo step as the edit, so one undo takes both back, and reported
  to `Changed` in turn, up to `Options.MaxFollow` times per event (8
  unless the host sets it). A command returned while a gesture is under
  way, such as a vertex following the pointer, is refused, since it
  would split the action.
- **An edit and its follow-ups stand or fall together.** When the host
  asks for more than `MaxFollow`, or the document refuses a follow-up,
  the edit and every follow-up are taken back. `Refused` hears why, then
  `Changed` hears the change that took them back; a follow-up returned
  for that one is not applied. A rule that may take many commands, one
  per element it changes, needs a `MaxFollow` and an undo depth
  (`gw.Caps.UndoDepth`) to match.
- **A palette of the host's own:** mount with `Options.NoPalette`, and
  the editor has no palette bar. While the user drags one of the
  host's tiles over the drawing, `h.Ghost(kind, clientX, clientY)`
  outlines a vertex of the kind under the pointer, on the grid, as the
  bar's own drag does; `h.Ghost(gw.None, 0, 0)` clears it, and a point
  off the drawing clears it too. On the drop, `h.Place(kind, clientX,
  clientY)` adds the vertex under the point, as a drop from the bar
  does: snapped, placed, in the container there that takes its kind,
  and selected, as one undo step, reported to `Changed` and
  `Selected`. It is refused outside the drawing, in view mode, while
  held and during a gesture. Without the bar no edge kind is chosen, so
  an edge drawn from a vertex's outline takes the first kind that joins
  its ends; a host that picks the kind itself returns a `DeleteEdge` of
  it from `Changed`, then an `AddEdge` of the kind it wants, both in
  the edit's undo step.
- **A host method must not panic.** On wasm a panic ends the program,
  and every editor in the page with it.
- **`dom.Options`** take what `create`'s options do, in Go: `View`,
  `Grid`, `NoPatch`, `NoExpand`, `NoFullText`, `IDPrefix` (the
  renderer's own IDs; give each editor in a page its own),
  `DocIDPrefix`, `MaxFollow`, and `Context`, and, in Go alone,
  `HostEvents`, `NoPalette` and `Dummies`, the layouter's budget of
  dummy vertices per edge ([Go](go.md#layout)).
- **A palette item carried off the drawing** is told to the editor as
  `edit.Event.Off` on the pointer's moves and release: it is not
  outlined there, and let go there adds nothing.

[`cmd/graphedwright-eventtree`](../cmd/graphedwright-eventtree) is an
application built this way: an editor of event trees, with its own
schema, a probability computed and drawn on every edit, a branch's
probability edited on the drawing (its kind's `EditAttr`, bounded from 0
to 1), a rule kept by follow-ups (a new branch splits its event evenly),
a check that flags an event whose branches do not sum to 1, and a
panel, a status line, and Open and Save of its own. Run `make demo` and open
`/eventtree.html`. [`cmd/graphedwright-gohost`](../cmd/graphedwright-gohost)
is the host the smoke test uses to check the rules above.

## Using the editor

In edit mode the drawing shows a palette of the schema's kinds above it,
each item a small drawing of its kind's shape, or of its line, dash and
heads, beside its title ([Schemas](schemas.md)).

| To | Do this |
|---|---|
| select | click a shape, an edge or an edge's label; Shift-click adds to the selection; drag on the background to select a rectangle |
| move | drag a shape; it snaps to the grid when released. Dragging a container carries what it holds; dropping a shape in a container's box puts it in, dragging it out takes it out |
| resize | select one shape and drag the square on its bottom right corner; its top left corner stays, and its size snaps to the grid. A container keeps the size given as its least, growing past it to fit what it holds and shrinking back to it as shapes leave |
| add a shape | drag a kind from the palette onto the drawing: its outline follows the pointer over the drawing, and the shape is added where it is let go. Let go off the drawing, or a click on the kind without a drag, adds nothing |
| connect | drag from a port, or from the edge of a shape without ports (it shows a ring and a crosshair), to another shape. By keys: select one shape and press Ctrl+Enter; the edge runs from it, at its first port if it has ports, to the first shape after it the schema lets it join, ringed. Tab chooses the next shape, or the next port of one with ports, and Shift+Tab the one before; an arrow key chooses the port it starts at; Enter joins them, refused as a drag would be, and Escape drops it. A shape no edge can leave is refused at once |
| choose a line kind | click an edge kind in the palette: new edges take it until it is clicked again; otherwise the first kind the two shapes allow is used, but for one the palette leaves out ([Schemas](schemas.md)) |
| edit a label | double-click a shape, an edge or a container, or select one and press Enter, press F2 or just start typing; Enter or a click elsewhere keeps the text, Shift+Enter starts a new line, Escape drops it. A kind with an `EditAttr` edits that attribute instead, and a `NoText` kind is opened for the host's own editor with no input ([Schemas](schemas.md)) |
| delete | Delete or Backspace |
| nudge | the arrow keys, one grid step |
| undo, redo | Ctrl+Z; Ctrl+Shift+Z or Ctrl+Y (Cmd on a Mac) |
| cancel | Escape ends a drag, a resize, a connection, by pointer or by keys, or an edit, and with nothing selected a focus |
| fold, unfold | select one container and press Ctrl+[ to fold it into one shape, Ctrl+] to unfold it; double-click a folded one to unfold it |
| context menu | right-click, Ctrl+click on a Mac, the menu key or a long press: the page's menu, when it listens for `"context"`, else the browser's |
| step through | Tab selects the next shape |
| pan | scroll, drag with the middle button, or Alt+drag |
| zoom | Ctrl+scroll or pinch; the + and − buttons, or Ctrl+= and Ctrl+-; Fit, or Ctrl+0, shows the whole drawing, never larger than its own size |

A refused edit, such as an edge the schema does not allow or one that
would close a cycle, changes nothing and is reported through the
`"error"` event. In view mode, panning, zooming, selecting and hovering
work, and every edit is refused.

## Accessibility

A screen reader reads the mounted drawing as a graphics document
(`role="graphics-document"`) named by the `title` and described by the
`desc` given to `create` or `setTitle`, not as one image. Each shape
and each edge is a graphics symbol (`role="graphics-symbol"`) whose
name, its `aria-label`, is its kind's title and its label, such as
`Step: Mix`, and for an edge also where it goes: `Next, from Mix to
Bake`, each end by its label or else its kind's title. Relabelling a
shape names its edges again. The overlay is hidden from it
(`aria-hidden`). Browsers expose the two roles as a document and an
image, as the Graphics Accessibility API Mappings say.

The host element has a status line, `.graphedwright-status` with
`role="status"`, which a screen reader reads out as it changes: the
name of the one shape or edge selected, or how many are; and while
connecting by keys, `connect Step: Mix to Step: Bake`, with a port's
name after its shape's. The stylesheet keeps it out of sight.

`svg(g)` writes the drawing as the command line does, one image named
by its title (`role="img"`); `svg.Options.Symbols` writes it as the
page shows it.

## Styling

Everything in the drawing is addressable by class and ID, so a page can
restyle it with CSS or script it.

- **`svg.graphedwright`** is the root, with `data-mode="view"` or
  `"edit"`. A drawing rendered from a document with no view, as the
  command line renders one, carries `width` and `height`, its own size
  in pixels, and the default stylesheet scales it down to its room
  when it is wider.
- **Groups:** `g.containers`, `g.edges`, `g.vertices` and `g.overlay`,
  drawn in that order. The overlay's `rect.handle` is the resize handle,
  and its `g.placing` the outline `Ghost` draws, its shape of the class
  `ghost`.
- **Around the drawing:** the host holds `.graphedwright-palette` in
  edit mode, `.graphedwright-drawing`, and `.graphedwright-zoom`, the
  zoom buttons, over the drawing's bottom right corner.
- **IDs:** each editor's own IDs, the title's and the arrowheads', start
  `gw<handle>-`, so that editors in one page keep them apart. A
  document's IDs are written as they are, or after the `idPrefix` given
  to `create`. Without one, a document can hold an ID the page uses, and
  `document.getElementById` then finds whichever comes first. `svg(g)`
  writes neither prefix.
- **Kinds:** a vertex's or an edge's kind is a class, its name after
  `kind-`, with anything but letters, digits, `-` and `_` as `_`: the
  kind `use case` is `.kind-use_case`. The prefix keeps a kind's class
  apart from the drawing's own, so a kind may be named `port`, `label`
  or `overlay` and is styled as itself alone. The name as written is
  also in `data-kind`.
- **Shapes:** each is a `g.vertex` with its kind's class, its ID as
  `id`, and its attributes as `data-*`. Inside are `.shape`, `text.label`,
  `text.keyword` for a kind with a keyword, `.annotation`, a `use.flag`
  for the icon an annotation names, and `.port`
  circles, with a `text.port-label` naming each of a vertex's own. Each compartment is a `g.compartment` with its attribute's
  key as `data-key`, holding a `line` and a `text.entry` for each line. Extra classes are `.container`,
  `.dashed`, and `.unplaced` for a vertex no layout or user has placed.
  A folded container has `.folded`, `data-holds` and a `text.count` of
  what it holds; a frameless one, open, has `.frameless` and nothing
  inside. Out of a focus, a shape or an edge has `.dim`.
- **Cut texts:** a label, keyword, title, compartment line or
  annotation too long for its room is cut with an ellipsis and has
  `.cut` as well. The full text follows it with `.full` and
  `display="none"`, and then a `<title>` holding it. The default
  stylesheet shows the full text in the cut one's place while the
  pointer is over the vertex, so a saved or embedded drawing shows it
  too, with no script. A vertex drawn later can cover it. `fullText:
  false` at `create` leaves the full text and `.cut` out.
- **Edges:** each is a `g.edge` with its kind's class, `id`,
  `data-from`, `data-to` and its attributes. Inside are the `path`, and
  `text.label` and `text.stereotype`. A dashed kind has `.dashed`. The
  one edge drawn for several a fold brings together has `.merged`,
  `data-merged` and a `text.count`.
- **Arrowheads** are markers with the class `.arrowhead` plus the edge
  kind's class, and `.open` or `.hollow`, with `.typed` or `.bar` for
  the marked hollow heads. **Tails** are markers with the class `.tail`
  plus the edge kind's class, and `.hollow` for a hollow diamond or
  `.plus` for a circled plus.
- **Icons:** each icon the schema declares is a `symbol.icon` with
  `.icon-<name>` in the `defs`, holding a `path.line` or `path.mark` for
  each of its paths, its paint as attributes in `currentColor`. A
  compartment's line, or a line or value of an edge's label, that starts
  with one has a `use.icon` with the same `.icon-<name>` before its
  text. The default stylesheet sets an icon's `color` to the text's
  fill, so restyle an icon by its `color`; a rule on `.icon .line` or
  `.icon .mark` still overrides the attributes.
- **Annotations:** the class given to `annotate` is added as it is. It
  shares the drawing's own names, so one such as `label` or `port`
  takes the default stylesheet's rules for those. A vertex's annotation
  is drawn under its label, as wide as it needs under a shape whose
  label goes below; in the shape, on one line cut at its width, or
  wrapped onto the lines its kind keeps (`noteLines`). The icon it
  names is a `use.icon.flag` with `.icon-<name>` after the label's last
  line, the two centred together and the label cut the icon's room
  shorter; under a shape with no label, it starts the annotation's
  line. A name the schema does not declare draws nothing. The vertex's
  group has the annotation's class, so `.broken .flag` selects it.
- **The overlay** holds `.selection` (a selected shape's dashed outline,
  or a halo over a selected edge), `.ghost` (the edge being drawn),
  `.marquee`, and `.target .ring` (where an edge can start or end).
  In either mode, it also holds a `g.expanded` for each cut text of
  the vertex under the pointer: the text in full, with its own class,
  over a `rect.backing`, above everything else in the drawing, unless
  `create` was given `expand: false`.
- **Around the drawing:** the binding makes `.graphedwright-host`,
  `.graphedwright-palette` with `.graphedwright-item` buttons
  (`.graphedwright-vertex` and `.graphedwright-edge`, the chosen one
  `.graphedwright-chosen`), which carry their kind as `data-kind`, and
  `data-edge` for an edge kind, and are named by the kind's title
  (`aria-label`). Each holds an `svg.graphedwright-glyph`, hidden from
  assistive technology, whose group is a `g.vertex-glyph` or
  `g.edge-glyph` with the kind's class, before a `span` of the title.
  The palette follows `.graphedwright-drawing` in the page, shown above
  it by the stylesheet (`order: -1`), so the host's first `svg` is the
  drawing's; a glyph's shapes and markers carry the drawing's own
  classes, so query the drawing's within `.graphedwright-drawing`.
  Then `.graphedwright-drawing`, the
  `.graphedwright-zoom` buttons, each naming what it does as
  `data-zoom` (`in`, `out` or `fit`), the
  `.graphedwright-label` textarea, which keeps a label's lines, and the
  `.graphedwright-status` line ([Accessibility](#accessibility)). The host element carries `data-held`
  while the page holds the editor.

The default stylesheet sets an edge halo's colour but not its width,
which the renderer writes from the edge's own. A rule that sets
`stroke-width` on `.selection` would hide the halo.
