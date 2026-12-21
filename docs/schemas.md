# Schemas

A schema says what a document may contain and how it looks: its vertex
kinds and edge kinds, their shapes, ports and attributes, and the rules
a document keeps. The editor's palette is the schema's kinds, in order.

A schema is defined in Go as a `gw.Schema`, or in a web page as a plain
object. Documents name their schema rather than embed it, so whoever
reads a document supplies the schema under that name.

## Built-in schemas

`doc.Builtin()` returns four schemas that the command line and the
browser build know without being told. The demo page has an example of
each in [`web/examples`](../web/examples).

Each also has, after its own kinds, a `note` vertex kind, a folded note
140 × 50 that any container may hold, and an `anchor` edge kind, from a
note to any kind, dashed and without an arrow, that joins the note to
what it explains ([Concepts](concepts.md#notes)).

### `basic`

General diagrams: any vertex may join any other, with free attributes.

| Vertex kind | Shape | Size |
|---|---|---|
| `box` | rounded rectangle | 120 × 36 |
| `pill` | pill | 100 × 28 |
| `diamond` | diamond | 90 × 54 |
| `circle` | ellipse | 44 × 44 |
| `group` | dashed rounded rectangle, a container that holds any kind | 200 × 120 |

| Edge kind | Drawn as |
|---|---|
| `arrow` | a straight arrow |
| `line` | a straight line |
| `curve` | a curved arrow, its width following its weight |
| `wire` | right angles, no arrow |

![A basic diagram](images/diamond.svg)

### `use-case`

UML use case diagrams.

| Vertex kind | Shape | Notes |
|---|---|---|
| `actor` | a stick figure with its label below | |
| `use case` | an ellipse, 150 × 48 | |
| `system` | a rectangle | a container that holds use cases |

| Edge kind | Joins | Drawn as |
|---|---|---|
| `association` | an actor to a use case | a plain line |
| `include` | use case to use case | dashed, open arrowhead, `«include»` |
| `extend` | use case to use case | dashed, open arrowhead, `«extend»` |
| `generalisation` | actor to actor, or use case to use case | hollow arrowhead |

![A use case diagram](images/use-case.svg)

### `threat-model`

Data flow diagrams for STRIDE threat modelling. Each element carries
what an analysis reads, and a free-text list of threats.

| Vertex kind | Shape | Attributes |
|---|---|---|
| `external entity` | rectangle | `trust` (untrusted, partial, trusted), `threats` |
| `process` | ellipse | `trust`, `threats` |
| `data store` | a box with a line above and below | `encrypted` (unknown, yes, no), `threats` |
| `trust boundary` | dashed rounded rectangle, a container that nests | `trust` |

| Edge kind | Joins | Attributes |
|---|---|---|
| `data flow` | entities, processes and stores | `protocol` (text), `encrypted`, `authenticated` (unknown, yes, no), `threats` |

![A threat model](images/threat-model.svg)

### `state-machine`

UML state machine diagrams. A state carries its behaviour as text, and
a transition its trigger, written `event [guard] / actions` in UML.

| Vertex kind | Shape | Notes |
|---|---|---|
| `initial` | a filled circle (`shapes.FilledCircle`) | where the machine starts; takes no incoming transition |
| `state` | rounded rectangle | `entry`, `exit` and `internal` (text): what it does on entering, on leaving, and for events that leave it where it is |
| `choice` | diamond | a branch on guards |
| `final` | a bullseye (`shapes.Bullseye`) | where the machine ends; takes no outgoing transition |
| `composite state` | rounded rectangle, a container that nests | holds states, choices, initial and final states; `entry`, `exit`, `internal` |

| Edge kind | Joins | Attributes |
|---|---|---|
| `transition` | from an initial state, a state, a choice or a composite state, to a state, a choice, a final state or a composite state; curved, with an arrowhead | `event`, `guard`, `actions` (text) |

The example is graphedwright's own editor: the states between events,
and what a press, a release, a key, the palette, a context request or
the host's label input does in each, in edit and view mode and while
the host holds the editor.

![A state machine](images/state-machine.svg)

## Defining a schema in Go

```go
schema := gw.Schema{
	VertexKinds: []gw.VertexKind{
		{Name: "source", Shape: gw.Pill, Size: gw.Size{W: 96, H: 24}, Root: true},
		{Name: "step", Shape: gw.RoundRect, Size: gw.Size{W: 120, H: 36},
			Ports: []gw.Port{{Name: "in", Side: gw.Left}, {Name: "out", Side: gw.Right, Max: 2}},
			Attrs: []gw.AttrSpec{
				{Key: "p", Kind: gw.Number, Required: true, Default: "0.5"},
				{Key: "mode", Kind: gw.Choice, Choices: []string{"fast", "slow"}},
			}},
		{Name: "stage", Shape: gw.RoundRect, Size: gw.Size{W: 200, H: 120}, Container: true, Contains: []gw.KindIndex{1}},
	},
	EdgeKinds: []gw.EdgeKind{
		{Name: "feeds", From: []gw.KindIndex{0}, To: []gw.KindIndex{1}, Arrow: true},
		{Name: "then", From: []gw.KindIndex{1}, Route: gw.Curve, Arrow: true, Weighted: true},
	},
	Acyclic: true,
}
kinds, err := gw.Compile(schema)
d, err := gw.New(kinds, gw.Caps{})
```

`gw.Compile` checks the schema and refuses one that is inconsistent: no
vertex kinds, two kinds with one name, a kind index out of range, a
required attribute without a default, a default its own kind refuses,
and so on. The error names the kind and the problem. It copies the
schema, so changing the `gw.Schema` afterwards changes nothing, and any
number of documents share the `*Kinds` it returns. `gw.New` refuses
kinds with more ports or attributes than the document's capacities
allow.

Kinds are referred to by index (`gw.KindIndex`) in the schema and in
commands.

### `Schema`

| Field | Meaning |
|---|---|
| `VertexKinds` | the vertex kinds, the palette's shapes in order, but for those it leaves out (`NoPalette`); at least one |
| `EdgeKinds` | the edge kinds, the palette's lines in order, but for those it leaves out |
| `Acyclic` | an edge that would close a cycle is refused |
| `Connected` | every vertex should be reachable from a root kind; a warning that `Document.Unreachable` reports, not a refusal |
| `Shapes` | shapes the schema provides (below), which its vertex kinds name as `gw.Provided + i` |
| `Icons` | icons a compartment's line or an edge's label may start with (below) |

### `VertexKind`

| Field | Meaning |
|---|---|
| `Name` | the palette entry, the name in documents, and the SVG class after `kind-`, with spaces as `_` (`kind-use_case`) |
| `Shape` | `Rect`, `RoundRect`, `Pill`, `Diamond`, `Circle` (an ellipse filling the size), `Actor` (a stick figure, label below) or `DataStore` (a line above and a line below); or `gw.Provided + i`, the schema's `i`th shape |
| `Size` | a new vertex's width and height, each positive and at most `gw.MaxCoord` (10⁹); a vertex can be resized |
| `Ports` | named places on the sides where edges attach: `{Name, Side, Max}`, with `Side` one of `Left`, `Right`, `Top`, `Bottom`, and `Max` the edges it takes, 0 for any. A side's ports are spaced evenly along it |
| `Attrs` | the attributes the kind takes (below) |
| `Root`, `Leaf` | a root kind takes no incoming edge; a leaf kind no outgoing one; either takes an anchor |
| `Max` | the most vertices of the kind a document holds; 0 for any number |
| `Dashed` | the outline is dashed |
| `Container` | the kind holds other vertices ([Concepts](concepts.md#containers)) |
| `Frameless` | a container drawn only when it is folded: a group the host names, such as a template's instance ([Concepts](concepts.md#large-drawings)) |
| `Contains` | the kinds a container may hold; empty for any |
| `Keyword` | text drawn on every vertex of the kind above its label, such as `«block»`, before a container's title, or above an actor's head; a kind with one, but for a container or an actor, is at least `KeywordHeight` (32) high |
| `Compartments` | keys of the kind's attributes drawn as compartments below the label, in order, each one with a value; only for a `Rect` or `RoundRect` that is not a container ([Concepts](concepts.md#schemas)) |
| `MaxWidth` | how wide compartments may make a vertex; 0 for the kind's width. A longer line is cut with an ellipsis |
| `Annotated` | a kind with compartments keeps a line under its label, above the first compartment, for the host's annotation, given or not. A kind without compartments draws an annotation under its label in the shape, on one line cut at the shape's width |
| `NoteLines` | the lines, up to `gw.MaxNoteLines` (4), a kind keeps for the host's annotation, which is wrapped at spaces to the label's width and cut with an ellipsis at the end of the last. A kind without compartments is that many lines (`gw.LabelLine`, 14) taller than its `Size`, and one with them keeps that many under its label in place of `Annotated`'s one. Only for a kind whose label is in a shape that stays level: not a container, an actor, or a provided shape whose label is below or none, or that turns |
| `LabelFormat` | builds the label drawn from the label as set and the attributes ([Concepts](concepts.md#schemas)); empty draws the label as set |
| `EditAttr` | an attribute of the kind that the label input edits in place of the label, for a kind whose `LabelFormat` draws it: a double-click, Enter or typing then edits that value, and the text done sets it as a `SetAttr`. Empty edits the label |
| `NoText` | the kind is not edited in place, for one whose `LabelFormat` draws neither the label nor an attribute the input could edit: a double-click, or a key typed with a vertex selected, selects it alone and opens it for the host's own editor (`edit.Editor.Opened`, `dom.Host.Opened`, the object's `"open"` callback), with no input and no command |
| `NoPalette` | a kind only the host makes, such as a template's instance it adds from its model: its vertices are drawn, laid out, edited and stored as any other's, but the palette has no item for it, and a palette press on it is refused (`edit.ErrNotInPalette`). The host makes one by command, or by `Place` from a palette of its own |
| `Title` | the kind's name in people's words: the palette item's text and accessible name. Empty shows `Name`. A document still stores `Name`, so a title can change without changing what saved documents hold |
| `Hint` | the palette item's tooltip, such as the kind's meaning in a line. Empty keeps the binding's own, which says what a press does |
| `Note` | the kind's vertices are notes, which explain others ([Concepts](concepts.md#notes)): any container holds one, whatever its `Contains` lists, and an edge joining one is an anchor. A note kind is not a container |

### `ShapeDef`

A schema can provide shapes of its own: paths drawn in a box, scaled to
each vertex. A start node, a package with a tab, a note with a folded
corner or a flowchart symbol is one of these.

```go
gw.ShapeDef{
	Name:    "package",
	Box:     gw.Size{W: 100, H: 60},
	Margins: [4]float64{40, 12, 0, 0}, // the tab keeps its size
	Paths: []gw.ShapePath{
		{D: "M 0 12 H 100 V 60 H 0 Z"},
		{D: "M 0 0 H 40 V 12 H 0 Z"},
	},
}
```

| Field | Meaning |
|---|---|
| `Name` | lowercase letters, digits and `-`, starting with a letter; not a built-in's (`rect`, `round`, `pill`, `diamond`, `circle`, `actor`, `datastore`) and not another shape's. The shape is drawn with the class `shape-<name>` |
| `Box` | the size the paths are drawn in, the origin at its top left; at most 10000 |
| `Margins` | left, top, right, bottom. A point within a margin keeps its distance from that side, a point between the margins scales across the middle, and an arc's radii scale as the part its end point is in. So a tab, a fold or a corner icon keeps its size, and a circle with no margins becomes the vertex's ellipse. Margins wider than the vertex shrink to fit it |
| `Paths` | up to 8, drawn in order: `{D, Fill}`. `D` takes `M`, `L`, `H`, `V`, `C`, `Q`, `A` and `Z`, absolute, at most 64 commands, every number in the box, arcs unrotated. `Fill` draws the path filled solid (`path.mark`), else as the shape is (`path.line`) |
| `Outline` | what edges are clipped to and the hit test reads: `OutlineBox` (the default), `OutlineDiamond`, `OutlineEllipse`, or `OutlinePolygon` |
| `Polygon` | with `OutlinePolygon`: a convex polygon of 3 to 16 points in the box, scaled as the paths are |
| `Label` | `LabelInside` (the default), centred between the margins and cut at that width; `LabelBelow`, under the box, as wide as it needs, with the kind's keyword over it, which a layout makes room for (`Kinds.LabelBelow`), or in a top-to-bottom flow beside the box, from its right side, where no edge leaves it (`Document.LabelBeside`); a press on the name hits the vertex; or `LabelNone` |
| `Turns` | the shape turns with the flow, as a fork bar does to stay across it. Its kinds' sizes are given for a left-to-right flow; in a top-to-bottom one its paths and outline are drawn transposed, its vertices' width and height are swapped, and their ports' sides turn, left to top and right to bottom. A `Layout` that changes the flow swaps the sizes and its undo swaps them back; `Document.NewSize` is the size a new vertex takes, and `Document.Turned` reports whether one is turned |

A schema has at most 32 shapes. The paths are parsed when the schema is
compiled, and the renderer writes the parsed numbers, so nothing of the
path text reaches the SVG. Anything else in it is refused, naming the
shape, the path and the byte. A port sits where the outline meets the
line in from its place on the box's side, and `svg.PortOn` gives where
that is.

### The shape library

The package `graphedwright/shapes` holds common shapes written the same
way, so that a host that does not import it does not link it.
`shapes.Library()` gives them all and `shapes.Named(name)` one, each
made afresh for the schema to keep:

| Name | Shape | Outline | Label |
|---|---|---|---|
| `filled-circle` | a solid disc: an initial state or node | ellipse | below |
| `bullseye` | a ring round a disc: a final state or node | ellipse | below |
| `crossed-circle` | a ring with a cross: a flow final node | ellipse | below |
| `double-circle` | two rings: an intermediate event | ellipse | below |
| `bar` | a solid bar, 8 by 60, across a left-to-right flow and turning with it: a fork or a join | box | none |
| `tabbed-rectangle` | a box with a tab 40 by 12 at its top left: a package or a folder | the body | inside |
| `folded-note` | a box with its top right corner folded: a note or a data object | polygon | inside |
| `document` | a box with a wavy foot | box | inside |
| `cylinder` | a drum, its lid 12 high: a database or a store | box | inside |
| `parallelogram` | input or output | polygon | inside |
| `hexagon` | preparation | polygon | inside |
| `trapezoid` | wider at the top: a manual operation | polygon | inside |

```go
end, _ := shapes.Named(shapes.Bullseye)
s := gw.Schema{
	Shapes:      []gw.ShapeDef{end},
	VertexKinds: []gw.VertexKind{{Name: "final", Shape: gw.Provided, Size: gw.Size{W: 28, H: 28}}},
}
```

![The shape library](images/library.svg)

### `IconDef`

A schema can declare icons: small marks drawn in the text's colour
before a line of a compartment, or before an edge's label. A line names
one by starting with `{:name}`:

```go
s := gw.Schema{
	Icons: []gw.IconDef{{
		Name:  "pert",
		Box:   gw.Size{W: 16, H: 12},
		Paths: []gw.ShapePath{{D: "M 0 12 Q 8 0 16 12"}},
	}},
	// …
}
d.Apply(gw.Command{Op: gw.SetAttr, Vertex: v, Key: "values", Value: "{:pert}duration : PERT(2, 3, 5)"})
```

| Field | Meaning |
|---|---|
| `Name` | 1 to 32 lowercase letters, digits, `-` and `_`, and not another icon's. The icon is drawn with the class `icon-<name>` |
| `Box` | the size the paths are drawn in, the origin at its top left; at most 10000. The paths are scaled whole, keeping their proportions, to fit a square one line high (`svg.IconSize`, 12) |
| `Paths` | up to 8, as a shape's: `{D, Fill}`, `Fill` for a mark (`path.mark`), else a line (`path.line`) |

- **Where a token counts:** at the start of each line of a
  compartment's value, and in an edge's label at the start of each
  value its kind's `LabelFormat` draws, the label or an attribute's, and
  of each line within one. Anywhere else, such as a vertex's label, the
  format's own text, the middle of a line, or a line starting `{:}` or
  `{:Pert}`, it is text.
- **Room:** the token is not drawn. The icon takes `gw.IconRunes` (2)
  characters of the line's room in its place, so a compartment's widest
  line and the layout's room for an edge's label count it. A name the
  schema does not declare keeps that room and draws nothing.
- **Memory:** the token is the text it is, held in the document's text
  pool, so icons add nothing to a document's capacities but the token's
  bytes in `Caps.TextBytes`.
- **Drawing:** each icon is written once in the drawing's `<defs>` as a
  `<symbol class="icon icon-<name>">`, and each line that starts with it
  has a `<use class="icon icon-<name>">` before its text. A cut line
  keeps its icon and cuts the text. An edge's label with an icon is
  written from its left, its widest line placed as the label would be,
  and each text after an icon is a `tspan` of its own starting the
  icon's room on, so the icon lies one space from it in any font; a
  turned label's icons turn with it. An icon's paths carry their paint
  as attributes in `currentColor`, `fill="none"` and a stroke for a
  line, a fill for a mark, so a `use`'s copy is drawn the same in every
  browser; the default stylesheet sets an icon's `color` to the text's
  fill, so a host restyles an icon by `color`.
- **Editing:** the label input shows the text without the tokens that
  start its lines. Done, each line gets back the token it started
  with, unless it was typed with one of its own, so a label left as it
  was keeps its icons; a line added has none. A text that would pass
  the label limit (`Caps.LabelBytes`) once its tokens are back is
  refused, and the label kept.

A schema has at most 64 icons. Their paths are parsed and refused as a
shape's are, naming the icon.

![Icons before compartments' lines and edges' labels](images/icons.svg)

### `EdgeKind`

| Field | Meaning |
|---|---|
| `Name` | the palette entry, the name in documents, and the SVG class after `kind-` |
| `From`, `To` | the vertex kinds allowed at each end; empty for any |
| `SameKind` | both ends must be of one kind, as a generalisation is between actors or between use cases (`sameKind` from JavaScript) |
| `Route` | `Straight`, `Curve` or `Orthogonal` |
| `Arrow` | draws an arrowhead at the end |
| `Head` | `FilledHead` (the default), `OpenHead`, `HollowHead`, `TypedHead` (hollow, two dots inside) or `BarHead` (hollow, a bar across its base) |
| `Tail` | drawn where the edge leaves its source: `NoTail` (the default), `FilledDiamond`, `HollowDiamond` or `CircledPlus` |
| `Dashed` | the line is dashed |
| `Stereotype` | text drawn on every edge of the kind, such as `«include»` |
| `Weighted` | the stroke width follows the edge's weight, 1 to 7 against the heaviest |
| `Attrs` | the attributes the kind takes |
| `LabelFormat` | builds the label drawn, as a vertex kind's does |
| `EditAttr` | the attribute the label input edits, as a vertex kind's does |
| `NoText` | the kind is not edited in place, as a vertex kind's |
| `NoPalette` | a kind only the host makes, as a vertex kind's: no palette item chooses it, and an edge drawn with no kind chosen takes the first kind that joins its ends and is not one of these, or none |
| `Title`, `Hint` | as a vertex kind's. Edge kinds of the same `Title` share one palette item, the first's: chosen, it draws each edge as the first of them the schema allows between its ends, so one "Sequence flow" can stand for kinds that differ by what they join. A host that picks the kind by rules of its own turns the edge into another in `Changed`, in the same undo step |

### `AttrSpec`

| Field | Meaning |
|---|---|
| `Key` | the attribute's name: lowercase letters, digits, `-` and `_`, and not `kind`, `from` or `to`, which the drawing uses; drawn on the SVG element as `data-<key>` |
| `Kind` | `Text` (anything), `Number` (a finite number) or `Choice` (one of `Choices`) |
| `Choices` | the values a choice allows |
| `Required` | the attribute must be present; needs a `Default` |
| `Default` | the value a new element starts with |
| `Bounded`, `Min`, `Max` | a bounded number must lie from `Min` to `Max`, both included; a value outside is refused, naming the bounds. Either may be infinite (`math.Inf`), for a number bounded on one side |

An element can also carry attributes its kind does not name. They are
kept, written to the document and shown as text in a properties panel.

## Defining a schema in a web page

The browser build takes the same schema as a plain object, either
passed straight to `create` or registered by name first. Either way it
is checked when it is given: `registerSchema` refuses an inconsistent
one, which is then not known.

```js
graphedwright.registerSchema("pipeline", {
  acyclic: true,
  vertexKinds: [
    { name: "source", shape: "pill", w: 96, h: 24, root: true },
    { name: "step", shape: "round", w: 120, h: 36,
      ports: [{ name: "in", side: "left" }, { name: "out", side: "right", max: 2 }],
      attrs: [{ key: "p", kind: "number", required: true, default: "0.5" },
              { key: "mode", kind: "choice", choices: ["fast", "slow"] }] },
    { name: "stage", shape: "round", w: 200, h: 120, container: true, contains: ["step"] },
  ],
  edgeKinds: [
    { name: "feeds", from: ["source"], to: ["step"], arrow: true },
    { name: "then", from: ["step"], route: "curve", arrow: true, weighted: true },
  ],
});
const g = graphedwright.create(el, { schema: "pipeline" }).ok;
```

The fields are those of the Go structs, in lower camel case, with these
differences:

- **Names instead of indices:** the kinds an edge joins and a container
  holds are named, not numbered.
- **Size:** it is `w` and `h`.
- **Shapes:** `"rect"`, `"round"`, `"pill"`, `"diamond"`, `"circle"`,
  `"actor"` or `"datastore"`; the name of a shape the object defines
  under `shapes`; or the name of one of the library's, such as
  `"bullseye"`.
- **Provided shapes:** `shapes` is a list of `{ name, w, h, margins:
  [left, top, right, bottom], paths: [{ d, fill }], outline, polygon:
  [[x, y], …], label, turns }`. Outlines are `"box"`, `"diamond"`,
  `"ellipse"` or `"polygon"`; labels `"inside"`, `"below"` or `"none"`.
  A shape defined there takes its name before the library's.
- **Icons:** `icons` is a list of `{ name, w, h, paths: [{ d, fill }] }`.
- **Sides:** `"left"`, `"right"`, `"top"` or `"bottom"`.
- **Routes:** `"straight"`, `"curve"` or `"orthogonal"`.
- **Heads:** `"filled"`, `"open"`, `"hollow"`, `"typed"` or `"bar"`.
- **Tails:** `"none"`, `"filled-diamond"`, `"hollow-diamond"` or
  `"circled-plus"`.
- **Attribute kinds:** `"text"`, `"number"` or `"choice"`.
- **Bounds:** a number with `min` or `max`, or both, is bounded by
  them; the one left out is infinite.

A missing field takes the first value in each list.

A Go program built for the browser can also add schemas before the
page starts, by passing them to `dom.Main`, as
`dom.Main(doc.Named{Name: name, Kinds: kinds})`, with `kinds` from
`gw.Compile`.
