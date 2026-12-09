package graphedwright

import "strconv"

// ID is a stable, host-visible name of a vertex or an edge. The document
// mints one as v1, v2, … or e1, e2, … when the host gives none, and a
// minted ID never repeats within a document.
type ID string

// VertexIndex, EdgeIndex, KindIndex and PortIndex number the elements of
// a document and its schema; None is the absent one.
type (
	VertexIndex int32
	EdgeIndex   int32
	KindIndex   int32
	PortIndex   int32
)

// None is the absent index of any kind.
const None = -1

// Point is a position in document units.
type Point struct{ X, Y float64 }

// Size is a width and a height in document units.
type Size struct{ W, H float64 }

// Viewport is the part of the document shown: the SVG viewBox.
type Viewport struct{ X, Y, W, H float64 }

// Flow is the direction a document's layers run in: the way a layout
// places them and the way a curved or orthogonal edge leaves and enters
// a vertex without ports.
type Flow uint8

// The flows.
const (
	LeftToRight Flow = iota // layers left to right; edges leave the right side and enter the left
	TopToBottom             // layers top to bottom, as a dependency tree; edges leave the bottom and enter the top
)

// String is the flow's name, as a Layout command and the document
// format name it.
func (f Flow) String() string {
	switch f {
	case LeftToRight:
		return "left-to-right"
	case TopToBottom:
		return "top-to-bottom"
	}
	return "flow " + itoa(int(f))
}

// FlowNamed is the flow of a name, or ok = false.
func FlowNamed(name string) (Flow, bool) {
	for _, f := range [...]Flow{LeftToRight, TopToBottom} {
		if f.String() == name {
			return f, true
		}
	}
	return LeftToRight, false
}

// Side is the side of a vertex a port sits on.
type Side uint8

// The sides of a vertex.
const (
	Left Side = iota
	Right
	Top
	Bottom
)

// Port is a place on a vertex's side where edges attach. Max is the
// number of edges it takes; 0 is unbounded.
type Port struct {
	Name string
	Side Side
	Max  int
}

// Attr is one key and value on a vertex or an edge, shown as data-* on
// its SVG element.
type Attr struct{ Key, Value string }

// vertex is one vertex of a document.
type vertex struct {
	id     text      // in the document's text pool
	Kind   KindIndex // into the document's Kinds: Kinds().Vertex
	label  text
	Pos    Point
	Size   Size        // from the kind, overridable
	Min    Size        // a container's own size, what it is when it holds nothing and least when it holds something, or the least of a vertex with compartments; zero for its kind's size
	own    int32       // ports of its own, after its kind's, in its slot's room in the port slab
	attrs  attrChain   // in the document's pool
	Placed bool        // false until a layout or a drag gives it a position
	Live   bool        // false for a tombstone
	Parent VertexIndex // the container it is in, or None
	Folded bool        // a container drawn as one vertex, what it holds hidden
	room   Point       // how far opening the container moved what lies past it, which folding it moves back; see Room
	diedBy uint64
}

// edge is one edge of a document.
type edge struct {
	id       text      // in the document's text pool
	Kind     KindIndex // into the document's Kinds: Kinds().Edge
	From, To VertexIndex
	FromPort PortIndex
	ToPort   PortIndex
	label    text
	attrs    attrChain // in the document's pool
	Weight   float64   // drives stroke width when the kind says so; 0 = none
	Live     bool
	shown    bool    // its route is the points it is drawn through between its ends; see SetBends
	LabelAt  float64 // where along its route its label is drawn, a fraction, negative on its line's other side, or 0 for its middle; see SetLabelAt
	diedBy   uint64
	routeAt  int32   // the bends it was given, in the slab: where they start
	routeN   int32   // and how many there are
	routeOn  bool    // it was given a route, which may hold none
	routed   ends    // where its ends were then
	routeGen uint64  // the reservation route is, which a BendWriter names; 0 for none
	labelT   float64 // the place LabelAt shows while the ends are where routed says; 0 for none
}

// Caps are the capacities fixed when a document is made. Everything the
// document holds is allocated then; an edit past a capacity is refused.
type Caps struct {
	Vertices        int
	Edges           int
	PortsPerVertex  int
	AttrsPerElement int // the most one vertex or edge carries
	Attrs           int // attributes, shared by every vertex and edge
	LabelBytes      int
	TextBytes       int // the text of every ID, label, port name and attribute, shared
	UndoDepth       int
	UndoLayouts     int // layouts the undo log can reach back across
	BendsPerEdge    int // bend points per edge capacity, shared among the edges
}

// DefaultCaps are the capacities a document has when the host gives none.
// The shared pools, Attrs and TextBytes, are left zero: New sizes them
// from the vertices and edges it is given, so a host that starts from
// these and lowers them gets pools in proportion (81,920 attributes and
// 1,310,720 bytes of text at these).
func DefaultCaps() Caps {
	return Caps{Vertices: 4096, Edges: 16384, PortsPerVertex: 8, AttrsPerElement: 16, LabelBytes: 256, UndoDepth: 256, UndoLayouts: 8, BendsPerEdge: 16}
}

// Document is a directed graph with typed vertices and edges, a schema
// that says what is allowed, positions for drawing, and a viewport.
// Vertices and edges are read by index, through Vertex and Edge; a
// deleted one is a tombstone until Compact. Every change goes through
// Apply, but for the viewport, the flow, the positions and the bends,
// which have methods of their own.
type Document struct {
	kinds    *Kinds
	vertices []vertex // by index, tombstones included: read through Vertex
	edges    []edge   // by index, tombstones included: read through Edge
	view     Viewport
	flow     Flow // the way the layers run: set by a Layout command, or by SetFlow
	caps     Caps
	locked   bool // Lock: no method may change the document

	portSlab []port
	bendSlab []Point

	// The text of every ID, label, port name and attribute, and the
	// pool it is copied into when compacted: the bytes in use, and for
	// compacting, where the next text goes and the texts moved.
	textPool, textSpare []byte
	textN, textNext     int
	textMoved           []uint64

	// The attributes of every vertex and edge, each element's a chain
	// of slots: the slots handed out from the top, the freed ones linked
	// from attrFree, and how many are in chains.
	attrPool []attrSlot
	attrTop  int32
	attrFree int32
	attrUsed int

	bendN   int    // bend points handed out since ClearBends
	bendGen uint64 // the last reservation made, counting from 1

	// Adjacency as intrusive lists over the edge indices; tombstones
	// stay in the lists and are skipped.
	outHead, inHead []int32
	nextOut, nextIn []int32

	kindCount    []int32
	nextVertexID uint64
	nextEdgeID   uint64
	seq          uint64
	log          undoLog
	host         host // the host's store, if it set one

	// Scratch for the cycle search, the change report and Compact.
	mark    []uint32
	gen     uint32
	stack   []int32
	queue   []int32 // Around's and Outline's, apart from the cycle search's stack
	parent  []int32
	changeV []VertexIndex
	changeE []EdgeIndex
	vmap    []VertexIndex
	emap    []EdgeIndex
	vmapN   int
	emapN   int

	// Every vertex slot's position before and after each layout the log
	// still holds: a ring of UndoLayouts pairs of snapshots, each
	// covering the slots that existed when it was taken.
	layoutPos    []Point
	layoutPlaced []bool
	layoutN      []int
	layouts      uint64 // layouts applied, numbering each

	// A change names each element once: the stamp of the change that
	// last named it, per slot.
	vstamp, estamp []uint32
	stamp          uint32
	resized        bool // the change grew or shrank a vertex to its compartments

	// Scratch for fitting the containers: each vertex's depth, the box
	// around what each holds, x0 y0 x1 y1, and the extents along the flow
	// that decide its band room (bandSpan); and whether an edge from
	// outside each vertex's container runs to it or into it.
	depth    []int32
	box      []float64
	crossing []bool

	// The live containers in drawing order, and per container the
	// first container it holds and the next beside it, for building it.
	order    []VertexIndex
	kid, sib []VertexIndex
}

// New makes an empty document of the kinds with the capacities,
// allocating everything it will ever hold. A zero capacity takes its
// default. It refuses nil kinds, and kinds with more ports or attributes
// than the capacities allow.
func New(kinds *Kinds, caps Caps) (*Document, error) {
	if kinds == nil {
		return nil, errNoKinds
	}
	caps = caps.filled()
	if err := caps.check(); err != nil {
		return nil, err
	}
	if err := kinds.fits(caps); err != nil {
		return nil, err
	}
	d := &Document{kinds: kinds, caps: caps}
	d.vertices = make([]vertex, 0, caps.Vertices)
	d.edges = make([]edge, 0, caps.Edges)
	d.portSlab = make([]port, caps.Vertices*caps.PortsPerVertex)
	d.textPool, d.textSpare = make([]byte, caps.TextBytes), make([]byte, caps.TextBytes)
	d.textMoved = make([]uint64, (caps.TextBytes+63)/64)
	d.attrPool, d.attrFree = make([]attrSlot, caps.Attrs), noSlot
	d.bendSlab = make([]Point, caps.Edges*caps.BendsPerEdge)
	d.outHead = make([]int32, caps.Vertices)
	d.inHead = make([]int32, caps.Vertices)
	d.nextOut = make([]int32, caps.Edges)
	d.nextIn = make([]int32, caps.Edges)
	d.kindCount = make([]int32, len(kinds.vertex))
	d.mark = make([]uint32, caps.Vertices)
	d.stack = make([]int32, caps.Vertices)
	d.queue = make([]int32, caps.Vertices)
	d.parent = make([]int32, caps.Vertices)
	d.changeV = make([]VertexIndex, 0, caps.Vertices)
	d.changeE = make([]EdgeIndex, 0, caps.Edges)
	d.vmap = make([]VertexIndex, caps.Vertices)
	d.emap = make([]EdgeIndex, caps.Edges)
	d.log = newUndoLog(caps.UndoDepth, caps.PortsPerVertex)
	d.layoutPos = make([]Point, 2*caps.UndoLayouts*caps.Vertices)
	d.layoutPlaced = make([]bool, 2*caps.UndoLayouts*caps.Vertices)
	d.layoutN = make([]int, 2*caps.UndoLayouts)
	d.vstamp = make([]uint32, caps.Vertices)
	d.estamp = make([]uint32, caps.Edges)
	d.depth = make([]int32, caps.Vertices)
	d.box = make([]float64, fitSlots*caps.Vertices)
	d.crossing = make([]bool, caps.Vertices)
	d.order = make([]VertexIndex, 0, caps.Vertices)
	d.kid = make([]VertexIndex, caps.Vertices)
	d.sib = make([]VertexIndex, caps.Vertices)
	return d, nil
}

// Caps are the document's capacities.
func (d *Document) Caps() Caps { return d.caps }

// TextUsed is the bytes of the text pool in use, of Caps().TextBytes:
// every ID, label, port name and attribute set, each at least 4 bytes,
// and text no longer named until the pool next reclaims it, which it
// does when a command's text does not fit. A command needing more than
// what is left reclaims first, so the use read is the most the text
// still named takes; Grow copies it as it is.
func (d *Document) TextUsed() int { return d.textN }

// AttrsUsed is the attributes of the shared pool in use, of
// Caps().Attrs: every live element's, and a deleted one's until Compact,
// so that undo can bring them back. A command that would add more than
// what is left is refused.
func (d *Document) AttrsUsed() int { return d.attrUsed }

// Kinds is the compiled schema the document was made with, which other
// documents may share.
func (d *Document) Kinds() *Kinds { return d.kinds }

// filled puts the default in every zero capacity.
func (c Caps) filled() Caps {
	def := DefaultCaps()
	if c.Vertices == 0 {
		c.Vertices = def.Vertices
	}
	if c.Edges == 0 {
		c.Edges = def.Edges
	}
	if c.PortsPerVertex == 0 {
		c.PortsPerVertex = def.PortsPerVertex
	}
	if c.AttrsPerElement == 0 {
		c.AttrsPerElement = def.AttrsPerElement
	}
	if c.LabelBytes == 0 {
		c.LabelBytes = def.LabelBytes
	}
	if c.UndoDepth == 0 {
		c.UndoDepth = def.UndoDepth
	}
	if c.UndoLayouts == 0 {
		c.UndoLayouts = def.UndoLayouts
	}
	if c.BendsPerEdge == 0 {
		c.BendsPerEdge = def.BendsPerEdge
	}
	if c.Attrs == 0 {
		c.Attrs = defaultAttrs(c)
	}
	if c.TextBytes == 0 {
		c.TextBytes = defaultText(c)
	}
	return c
}

// attrsPerSlot is how many attributes the default pool holds per vertex
// and edge capacity.
const attrsPerSlot = 4

// defaultAttrs is the pool the capacities take when they give none:
// attrsPerSlot per vertex and edge, or fewer when an element carries
// fewer, and at least what one element can carry, within MaxCap.
func defaultAttrs(c Caps) int {
	if c.Vertices < 0 || c.Edges < 0 || c.AttrsPerElement < 0 || c.Vertices > MaxCap || c.Edges > MaxCap || c.AttrsPerElement > MaxCap {
		return 0 // check refuses them
	}
	n := (c.Vertices + c.Edges) * min(attrsPerSlot, c.AttrsPerElement)
	return min(max(n, c.AttrsPerElement), MaxCap)
}

// textPerSlot is how many bytes of text the default pool holds per
// vertex and edge capacity.
const textPerSlot = 64

// defaultText is the text pool the capacities take when they give none:
// textPerSlot bytes per vertex and edge, and at least room for one
// label, within MaxCap.
func defaultText(c Caps) int {
	if c.Vertices < 0 || c.Edges < 0 || c.LabelBytes < 0 || c.Vertices > MaxCap || c.Edges > MaxCap || c.LabelBytes > MaxCap {
		return 0 // check refuses them
	}
	return min(max((c.Vertices+c.Edges)*textPerSlot, c.LabelBytes+textMin), MaxCap)
}

// MaxCap bounds every capacity so that indices fit an int32 and the
// slabs stay within reason.
const MaxCap = 1 << 24

// check refuses a negative capacity or one beyond MaxCap.
func (c Caps) check() error {
	for _, v := range [...]struct {
		name string
		n    int
	}{{"vertices", c.Vertices}, {"edges", c.Edges}, {"ports per vertex", c.PortsPerVertex}, {"attributes per element", c.AttrsPerElement}, {"attributes", c.Attrs}, {"label bytes", c.LabelBytes}, {"text bytes", c.TextBytes}, {"undo depth", c.UndoDepth}, {"undo layouts", c.UndoLayouts}, {"bends per edge", c.BendsPerEdge}} {
		if v.n < 0 || v.n > MaxCap {
			return capError(v.name, v.n)
		}
	}
	return c.checkBytes()
}

// maxBytes bounds the memory the capacities may ask for: each is within
// MaxCap, but their products need not be.
const maxBytes = 1 << 30

// checkBytes refuses capacities whose document and layout would take
// more than maxBytes, naming the largest part. The sizes are those of
// the structures on a 64-bit target, rounded up, and the layout's share
// counts its default eight placeholder nodes per edge (layout.DummiesPerEdge);
// the estimate needs to be of the right size, not exact.
func (c Caps) checkBytes() error {
	v, e := uint64(c.Vertices), uint64(c.Edges) //nolint:gosec // within MaxCap, checked above
	parts := [...]struct {
		name  string
		bytes uint64
	}{
		{"vertices", v * 400},
		{"edges", e * 1200},
		{"vertices × ports per vertex", v * uint64(c.PortsPerVertex) * 32},                           //nolint:gosec // within MaxCap
		{"attributes", uint64(c.Attrs) * 40},                                                         //nolint:gosec // within MaxCap
		{"text bytes", uint64(c.TextBytes) * 2 * 17 / 16},                                            //nolint:gosec // within MaxCap
		{"edges × bends per edge", e * uint64(c.BendsPerEdge) * 16},                                  //nolint:gosec // within MaxCap
		{"undo depth × ports per vertex", uint64(c.UndoDepth) * (400 + uint64(c.PortsPerVertex)*32)}, //nolint:gosec // within MaxCap
		{"undo layouts × vertices", 2 * uint64(c.UndoLayouts) * v * 17},                              //nolint:gosec // within MaxCap
	}
	var total uint64
	largest := 0
	for i, p := range parts {
		total += p.bytes
		if p.bytes > parts[largest].bytes {
			largest = i
		}
	}
	if total > maxBytes {
		return refusal("capacities would take about " + utoa(total>>20) + " MiB, over the limit of " + utoa(maxBytes>>20) + " MiB; the largest part is " + parts[largest].name)
	}
	return nil
}

// Live reports whether vertex v is in range and not a tombstone.
func (d *Document) vertexLive(v VertexIndex) bool {
	return v >= 0 && int(v) < len(d.vertices) && d.vertices[v].Live
}

// edgeLive reports whether edge e is in range and not a tombstone.
func (d *Document) edgeLive(e EdgeIndex) bool {
	return e >= 0 && int(e) < len(d.edges) && d.edges[e].Live
}

// VertexByID finds a live vertex by its ID, or None.
func (d *Document) VertexByID(id ID) VertexIndex { return VertexByIDOf(d, id) }

// VertexByIDOf finds a live vertex by its ID, held as a string or as
// bytes, or None.
func VertexByIDOf[T Chars](d *Document, id T) VertexIndex {
	for i := range d.vertices {
		if d.vertices[i].Live && same(d.textOf(d.vertices[i].id), id) {
			return VertexIndex(i) //nolint:gosec // bounded by the capacity
		}
	}
	return None
}

// EdgeByID finds a live edge by its ID, or None.
func (d *Document) EdgeByID(id ID) EdgeIndex { return EdgeByIDOf(d, id) }

// EdgeByIDOf finds a live edge by its ID, held as a string or as bytes,
// or None.
func EdgeByIDOf[T Chars](d *Document, id T) EdgeIndex {
	for i := range d.edges {
		if d.edges[i].Live && same(d.textOf(d.edges[i].id), id) {
			return EdgeIndex(i) //nolint:gosec // bounded by the capacity
		}
	}
	return None
}

// idUsed reports whether any vertex or edge, live or not, carries the ID.
// A tombstone keeps its ID so that an undo can bring it back unchanged.
func idUsed[T Chars](d *Document, id T) bool {
	for i := range d.vertices {
		if same(d.textOf(d.vertices[i].id), id) {
			return true
		}
	}
	for i := range d.edges {
		if same(d.textOf(d.edges[i].id), id) {
			return true
		}
	}
	return false
}

// idRoom is the room in the text pool a vertex's or an edge's ID takes:
// the one given, or one minted.
func idRoom(id ID) int {
	if id == "" {
		return mintRoom
	}
	return textRoomFor(string(id))
}

// mintRoom is the most room a minted ID takes: a letter and a uint64.
const mintRoom = 21

// mintID is the next unused <letter><n>, counting next on, written into
// the text pool in room textRoom has found.
func (d *Document) mintID(letter byte, next *uint64) text {
	var b [mintRoom]byte
	// bound: every used ID is distinct, so at most len(Vertices)+len(Edges)+1 tries
	for {
		*next++
		id := strconv.AppendUint(append(b[:0], letter), *next, 10)
		if !idUsed(d, id) {
			return d.textPutBytes(id)
		}
	}
}

// LiveVertices counts the vertices that are not tombstones.
func (d *Document) LiveVertices() int {
	n := 0
	for i := range d.vertices {
		if d.vertices[i].Live {
			n++
		}
	}
	return n
}

// LiveEdges counts the edges that are not tombstones.
func (d *Document) LiveEdges() int {
	n := 0
	for i := range d.edges {
		if d.edges[i].Live {
			n++
		}
	}
	return n
}

// Place sets a vertex's position and its Placed flag outside the
// command log: for a layout engine after a Layout command, whose undo
// keeps the positions it sets, which leaves the flag false so the vertex
// is laid out again next time, and for a loader restoring a pinned
// vertex. It reports
// whether the vertex was live.
func (d *Document) Place(v VertexIndex, p Point, placed bool) bool {
	if d.locked || !d.vertexLive(v) || !point(p) {
		return false
	}
	d.vertices[v].Pos, d.vertices[v].Placed = p, placed
	return true
}

// SetRoom sets the room a container made, outside the command log
// (see VertexView.Room): for a loader restoring a document saved with a
// container open. It reports whether the vertex was a live container
// and the room in range.
func (d *Document) SetRoom(v VertexIndex, room Point) bool {
	if d.locked || !d.vertexLive(v) || !d.isContainer(v) || !point(room) {
		return false
	}
	d.vertices[v].room = room
	return true
}
