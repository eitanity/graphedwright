package graphedwright

import "strconv"

// Kinds is a schema compiled: checked once, and copied into storage it
// alone holds, so that nothing can change it afterwards. Any number of
// documents share one. Its kinds are read by index, through values,
// and their lists by position.
type Kinds struct {
	vertex    []VertexKind
	edge      []EdgeKind
	acyclic   bool
	connected bool
	shapes    []shape
	icons     []shape
	anyTurns  bool // a vertex kind's shape turns with the flow

	// The key and value of every attribute with a default, as bytes a
	// document's elements name (kindText), the vertex kinds' first and
	// then the edge kinds', and where each kind's start.
	defBytes []byte
	defs     []text
	defAt    []int32
}

// Compile checks a schema and copies it. It refuses a schema without a
// vertex kind, with a name twice or a kind or port out of range, or
// with an attribute whose default does not fit it, naming the kind.
// The checks that depend on a document's capacities are New's.
func Compile(s Schema) (*Kinds, error) {
	if err := checkSchema(s); err != nil {
		return nil, err
	}
	shapes, err := compileShapes(s.Shapes)
	if err != nil {
		return nil, err
	}
	icons, err := compileIcons(s.Icons)
	if err != nil {
		return nil, err
	}
	k := &Kinds{shapes: shapes, icons: icons, vertex: make([]VertexKind, len(s.VertexKinds)), edge: make([]EdgeKind, len(s.EdgeKinds)), acyclic: s.Acyclic, connected: s.Connected}
	for i, v := range s.VertexKinds {
		v.Ports = clonePorts(v.Ports)
		v.Attrs = cloneSpecs(v.Attrs)
		v.Contains = cloneKinds(v.Contains)
		v.Compartments = cloneStrings(v.Compartments)
		if len(v.Compartments) == 0 {
			// The lines kept for the annotation are under the label, in
			// the shape.
			v.Size.H += float64(float64(v.NoteLines) * LabelLine)
		}
		k.vertex[i] = v
	}
	for i := range k.vertex {
		k.anyTurns = k.anyTurns || k.turns(KindIndex(i)) //nolint:gosec // bounded by the kinds
	}
	for i, e := range s.EdgeKinds {
		e.From, e.To = cloneKinds(e.From), cloneKinds(e.To)
		e.Attrs = cloneSpecs(e.Attrs)
		k.edge[i] = e
	}
	k.compileDefaults()
	return k, nil
}

// compileDefaults copies the key and value of every attribute with a
// default into the kinds' bytes, naming each as a kind's text.
func (k *Kinds) compileDefaults() {
	n, room := 0, 0
	for i := range k.vertex {
		a, b := defaults(k.vertex[i].Attrs)
		n, room = n+a, room+b
	}
	for i := range k.edge {
		a, b := defaults(k.edge[i].Attrs)
		n, room = n+a, room+b
	}
	k.defBytes = make([]byte, 0, room)
	k.defs = make([]text, 0, 2*n)
	k.defAt = make([]int32, 0, len(k.vertex)+len(k.edge)+1)
	for i := range k.vertex {
		k.kindDefaults(k.vertex[i].Attrs)
	}
	for i := range k.edge {
		k.kindDefaults(k.edge[i].Attrs)
	}
	k.defAt = append(k.defAt, int32(len(k.defs))) //nolint:gosec // bounded by the schema
}

// kindDefaults adds one kind's defaults, after where they start.
func (k *Kinds) kindDefaults(specs []AttrSpec) {
	k.defAt = append(k.defAt, int32(len(k.defs))) //nolint:gosec // bounded by the schema
	for _, s := range specs {
		if s.Default != "" {
			k.defs = append(k.defs, k.defText(s.Key), k.defText(s.Default))
		}
	}
}

// defText copies s into the kinds' bytes as a kind's text.
func (k *Kinds) defText(s string) text {
	t := text{at: kindText | uint32(len(k.defBytes)), n: uint32(len(s))} //nolint:gosec // a schema's text, far below 2^31
	k.defBytes = append(k.defBytes, s...)
	return t
}

// clonePorts is a copy of ports, nil for none.
func clonePorts(s []Port) []Port {
	if len(s) == 0 {
		return nil
	}
	return append([]Port(nil), s...)
}

// cloneKinds is a copy of kind indices, nil for none.
func cloneKinds(s []KindIndex) []KindIndex {
	if len(s) == 0 {
		return nil
	}
	return append([]KindIndex(nil), s...)
}

// cloneStrings is a copy of strings, nil for none.
func cloneStrings(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return append([]string(nil), s...)
}

// cloneSpecs is a copy of attribute specifications and their choices,
// nil for none.
func cloneSpecs(specs []AttrSpec) []AttrSpec {
	if len(specs) == 0 {
		return nil
	}
	specs = append([]AttrSpec(nil), specs...)
	for i := range specs {
		specs[i].Choices = cloneStrings(specs[i].Choices)
	}
	return specs
}

// fits refuses a kind with more ports or attributes than the
// capacities allow, or more attributes with defaults than the pool.
func (k *Kinds) fits(caps Caps) error {
	for _, v := range k.vertex {
		where := "vertex kind " + strconv.Quote(v.Name)
		if len(v.Ports) > caps.PortsPerVertex {
			return schemaError(where, itoa(len(v.Ports))+" ports exceed the limit of "+itoa(caps.PortsPerVertex))
		}
		if len(v.Attrs) > caps.AttrsPerElement {
			return schemaError(where, itoa(len(v.Attrs))+" attributes exceed the limit of "+itoa(caps.AttrsPerElement))
		}
		if err := longText(v, caps.LabelBytes); err != nil {
			return err
		}
		if n, _ := defaults(v.Attrs); n > caps.Attrs {
			return schemaError(where, itoa(n)+" attributes with defaults exceed the document's "+itoa(caps.Attrs))
		}
	}
	for _, e := range k.edge {
		if len(e.Attrs) > caps.AttrsPerElement {
			return schemaError("edge kind "+strconv.Quote(e.Name), itoa(len(e.Attrs))+" attributes exceed the limit of "+itoa(caps.AttrsPerElement))
		}
		if err := longDefault("edge kind ", e.Name, e.Attrs, caps.LabelBytes); err != nil {
			return err
		}
		if n, _ := defaults(e.Attrs); n > caps.Attrs {
			return schemaError("edge kind "+strconv.Quote(e.Name), itoa(n)+" attributes with defaults exceed the document's "+itoa(caps.Attrs))
		}
	}
	return nil
}

// longText refuses a vertex kind with a port name, or an attribute's
// key or default, longer than the label limit.
func longText(v VertexKind, limit int) error {
	for _, p := range v.Ports {
		if len(p.Name) > limit {
			return schemaError("vertex kind "+strconv.Quote(v.Name), "port "+strconv.Quote(p.Name)+" is longer than the label limit of "+itoa(limit)+" bytes")
		}
	}
	return longDefault("vertex kind ", v.Name, v.Attrs, limit)
}

// longDefault refuses an attribute whose key or default is longer than
// the label limit, which every text a document holds is within.
func longDefault(what, name string, specs []AttrSpec, limit int) error {
	for _, s := range specs {
		if len(s.Key) > limit || len(s.Default) > limit {
			return schemaError(what+strconv.Quote(name), "attribute "+strconv.Quote(s.Key)+" or its default is longer than the label limit of "+itoa(limit)+" bytes")
		}
	}
	return nil
}

// VertexKinds is the number of vertex kinds.
func (k *Kinds) VertexKinds() int {
	if k == nil {
		return 0
	}
	return len(k.vertex)
}

// EdgeKinds is the number of edge kinds.
func (k *Kinds) EdgeKinds() int {
	if k == nil {
		return 0
	}
	return len(k.edge)
}

// Acyclic reports whether the graph must stay a DAG.
func (k *Kinds) Acyclic() bool { return k != nil && k.acyclic }

// Connected reports whether every vertex should be reachable from a
// root kind: a warning, not a refusal.
func (k *Kinds) Connected() bool { return k != nil && k.connected }

// Vertex is the vertex kind at the index; out of range, every read of
// it is the zero value.
func (k *Kinds) Vertex(i KindIndex) VertexKindView {
	if k == nil || i < 0 || int(i) >= len(k.vertex) {
		return VertexKindView{}
	}
	return VertexKindView{&k.vertex[i]}
}

// Edge is the edge kind at the index; out of range, every read of it is
// the zero value.
func (k *Kinds) Edge(i KindIndex) EdgeKindView {
	if k == nil || i < 0 || int(i) >= len(k.edge) {
		return EdgeKindView{}
	}
	return EdgeKindView{&k.edge[i]}
}

// Holds reports whether a container of kind c may hold a vertex of the
// kind given: a note, or one its Contains allows.
func (k *Kinds) Holds(c, kind KindIndex) bool {
	return k.Vertex(c).Holds(kind) || k.Vertex(c).Container() && k.Vertex(kind).Note()
}

// VertexNamed is the index of the vertex kind with the name, or None.
func (k *Kinds) VertexNamed(name string) KindIndex {
	// bound: the kinds, at most their number
	for i := range k.VertexKinds() {
		if k.vertex[i].Name == name {
			return KindIndex(i) //nolint:gosec // bounded by the kinds
		}
	}
	return None
}

// EdgeNamed is the index of the edge kind with the name, or None.
func (k *Kinds) EdgeNamed(name string) KindIndex {
	// bound: the kinds, at most their number
	for i := range k.EdgeKinds() {
		if k.edge[i].Name == name {
			return KindIndex(i) //nolint:gosec // bounded by the kinds
		}
	}
	return None
}

// VertexKindView reads one vertex kind of a Kinds (see VertexKind).
type VertexKindView struct{ k *VertexKind }

// Valid reports whether the view names a kind.
func (v VertexKindView) Valid() bool { return v.k != nil }

// Name is the kind's name.
func (v VertexKindView) Name() string {
	if v.k == nil {
		return ""
	}
	return v.k.Name
}

// Shape is how the kind is drawn.
func (v VertexKindView) Shape() Shape {
	if v.k == nil {
		return Rect
	}
	return v.k.Shape
}

// Size is the kind's size, a kind without compartments taller by the
// lines it keeps for its annotation (NoteLines).
func (v VertexKindView) Size() Size {
	if v.k == nil {
		return Size{}
	}
	return v.k.Size
}

// Ports are the kind's ports.
func (v VertexKindView) Ports() PortList {
	if v.k == nil {
		return PortList{}
	}
	return PortList{s: v.k.Ports}
}

// Attrs are the specifications of the attributes the kind takes.
func (v VertexKindView) Attrs() AttrSpecList {
	if v.k == nil {
		return AttrSpecList{}
	}
	return AttrSpecList{v.k.Attrs}
}

// Contains are the kinds a container of the kind may hold: any, when
// it names none (see Holds).
func (v VertexKindView) Contains() KindList {
	if v.k == nil {
		return KindList{}
	}
	return KindList{v.k.Contains}
}

// Compartments are the keys of the attributes drawn in compartments.
func (v VertexKindView) Compartments() StringList {
	if v.k == nil {
		return StringList{}
	}
	return StringList{v.k.Compartments}
}

// Root reports whether a vertex of the kind takes no incoming edge.
func (v VertexKindView) Root() bool { return v.k != nil && v.k.Root }

// Leaf reports whether a vertex of the kind takes no outgoing edge.
func (v VertexKindView) Leaf() bool { return v.k != nil && v.k.Leaf }

// Max bounds how many of the kind a document holds; 0 is unbounded.
func (v VertexKindView) Max() int {
	if v.k == nil {
		return 0
	}
	return v.k.Max
}

// Dashed reports whether the kind's outline is drawn dashed.
func (v VertexKindView) Dashed() bool { return v.k != nil && v.k.Dashed }

// Container reports whether the kind holds other vertices.
func (v VertexKindView) Container() bool { return v.k != nil && v.k.Container }

// Frameless reports whether the kind is a container drawn only when it
// is folded: a group the host names.
func (v VertexKindView) Frameless() bool { return v.k != nil && v.k.Frameless }

// Holds reports whether a container of the kind may hold a vertex of
// the kind given by its Contains: any, when it names none. A container
// holds a note whatever it names (see Kinds.Holds).
func (v VertexKindView) Holds(kind KindIndex) bool {
	return v.k != nil && v.k.Container && kindIn(v.k.Contains, kind)
}

// Note reports whether the kind's vertices are notes, which explain
// others (see VertexKind).
func (v VertexKindView) Note() bool { return v.k != nil && v.k.Note }

// NoText reports whether the kind is not edited in place: a
// double-click or a typed key opens its element for the host's own
// editor, with no input (see VertexKind).
func (v VertexKindView) NoText() bool { return v.k != nil && v.k.NoText }

// NoPalette reports whether only the host makes vertices of the kind:
// the palette has no item for it (see VertexKind).
func (v VertexKindView) NoPalette() bool { return v.k != nil && v.k.NoPalette }

// Title is the kind's name in people's words, the palette item's text
// and accessible name: the schema's Title, or Name when it gives none.
func (v VertexKindView) Title() string {
	if v.k == nil || v.k.Title == "" {
		return v.Name()
	}
	return v.k.Title
}

// Hint is the palette item's tooltip the schema gives, or "".
func (v VertexKindView) Hint() string {
	if v.k == nil {
		return ""
	}
	return v.k.Hint
}

// Annotated reports whether the kind's vertices keep a line under the
// label for an annotation, above their compartments (see VertexKind).
func (v VertexKindView) Annotated() bool { return v.k != nil && v.k.Annotated }

// NoteLines is the lines the kind keeps for its annotation (see
// VertexKind).
func (v VertexKindView) NoteLines() int {
	if v.k == nil {
		return 0
	}
	return v.k.NoteLines
}

// Keyword is drawn on every vertex of the kind, such as «block».
func (v VertexKindView) Keyword() string {
	if v.k == nil {
		return ""
	}
	return v.k.Keyword
}

// MaxWidth is the width a vertex with compartments grows to at most.
func (v VertexKindView) MaxWidth() float64 {
	if v.k == nil {
		return 0
	}
	return v.k.MaxWidth
}

// LabelFormat builds the label drawn.
func (v VertexKindView) LabelFormat() string {
	if v.k == nil {
		return ""
	}
	return v.k.LabelFormat
}

// EditAttr is the attribute the text input edits in place of the label.
func (v VertexKindView) EditAttr() string {
	if v.k == nil {
		return ""
	}
	return v.k.EditAttr
}

// EdgeKindView reads one edge kind of a Kinds (see EdgeKind).
type EdgeKindView struct{ k *EdgeKind }

// Valid reports whether the view names a kind.
func (e EdgeKindView) Valid() bool { return e.k != nil }

// Name is the kind's name.
func (e EdgeKindView) Name() string {
	if e.k == nil {
		return ""
	}
	return e.k.Name
}

// Allows reports whether an edge of the kind may join a vertex of the
// first kind to one of the second.
func (e EdgeKindView) Allows(from, to KindIndex) bool { return e.k != nil && e.k.allows(from, to) }

// From are the vertex kinds an edge of the kind may leave: any, when it
// names none.
func (e EdgeKindView) From() KindList {
	if e.k == nil {
		return KindList{}
	}
	return KindList{e.k.From}
}

// To are the vertex kinds an edge of the kind may enter: any, when it
// names none.
func (e EdgeKindView) To() KindList {
	if e.k == nil {
		return KindList{}
	}
	return KindList{e.k.To}
}

// Attrs are the specifications of the attributes the kind takes.
func (e EdgeKindView) Attrs() AttrSpecList {
	if e.k == nil {
		return AttrSpecList{}
	}
	return AttrSpecList{e.k.Attrs}
}

// Route is how the kind is drawn between its ends.
func (e EdgeKindView) Route() Route {
	if e.k == nil {
		return Straight
	}
	return e.k.Route
}

// Arrow reports whether the kind has an arrowhead.
func (e EdgeKindView) Arrow() bool { return e.k != nil && e.k.Arrow }

// Head is how the kind's arrow ends.
func (e EdgeKindView) Head() Head {
	if e.k == nil {
		return FilledHead
	}
	return e.k.Head
}

// Tail is the decoration at the kind's start.
func (e EdgeKindView) Tail() Tail {
	if e.k == nil {
		return NoTail
	}
	return e.k.Tail
}

// Dashed reports whether the kind is drawn dashed.
func (e EdgeKindView) Dashed() bool { return e.k != nil && e.k.Dashed }

// Stereotype is drawn on every edge of the kind, such as «include».
func (e EdgeKindView) Stereotype() string {
	if e.k == nil {
		return ""
	}
	return e.k.Stereotype
}

// Weighted reports whether an edge of the kind is drawn as wide as its
// weight.
func (e EdgeKindView) Weighted() bool { return e.k != nil && e.k.Weighted }

// LabelFormat builds the label drawn.
func (e EdgeKindView) LabelFormat() string {
	if e.k == nil {
		return ""
	}
	return e.k.LabelFormat
}

// NoText reports whether the kind is not edited in place (see
// EdgeKind).
func (e EdgeKindView) NoText() bool { return e.k != nil && e.k.NoText }

// NoPalette reports whether only the host makes edges of the kind: no
// palette item chooses it, and an edge drawn with no kind chosen never
// takes it (see EdgeKind).
func (e EdgeKindView) NoPalette() bool { return e.k != nil && e.k.NoPalette }

// Title is the kind's name in people's words, the palette item's text
// and accessible name: the schema's Title, or Name when it gives none.
// Edge kinds of the same Title the schema gives share one item.
func (e EdgeKindView) Title() string {
	if e.k == nil || e.k.Title == "" {
		return e.Name()
	}
	return e.k.Title
}

// Hint is the palette item's tooltip the schema gives, or "".
func (e EdgeKindView) Hint() string {
	if e.k == nil {
		return ""
	}
	return e.k.Hint
}

// SharesItem reports whether edge kind o shares this kind's palette
// item: both offered in the palette, with the same Title the schema
// gives. A kind shares its own.
func (e EdgeKindView) SharesItem(o EdgeKindView) bool {
	if e.k == nil || o.k == nil || e.k.NoPalette || o.k.NoPalette {
		return false
	}
	return e.k == o.k || e.k.Title != "" && e.k.Title == o.k.Title
}

// EditAttr is the attribute the text input edits in place of the label.
func (e EdgeKindView) EditAttr() string {
	if e.k == nil {
		return ""
	}
	return e.k.EditAttr
}

// AttrSpecView reads one attribute specification of a kind (see
// AttrSpec).
type AttrSpecView struct{ a *AttrSpec }

// Valid reports whether the view names a specification.
func (s AttrSpecView) Valid() bool { return s.a != nil }

// Key is the attribute's key.
func (s AttrSpecView) Key() string {
	if s.a == nil {
		return ""
	}
	return s.a.Key
}

// Kind says what the value may be.
func (s AttrSpecView) Kind() AttrKind {
	if s.a == nil {
		return Text
	}
	return s.a.Kind
}

// Choices are the values a choice may take.
func (s AttrSpecView) Choices() StringList {
	if s.a == nil {
		return StringList{}
	}
	return StringList{s.a.Choices}
}

// Required reports whether the attribute must be present.
func (s AttrSpecView) Required() bool { return s.a != nil && s.a.Required }

// Default is what the attribute starts as.
func (s AttrSpecView) Default() string {
	if s.a == nil {
		return ""
	}
	return s.a.Default
}

// Bounded reports whether a number must lie from Min to Max.
func (s AttrSpecView) Bounded() bool { return s.a != nil && s.a.Bounded }

// Min is a bounded number's least value.
func (s AttrSpecView) Min() float64 {
	if s.a == nil {
		return 0
	}
	return s.a.Min
}

// Max is a bounded number's greatest value.
func (s AttrSpecView) Max() float64 {
	if s.a == nil {
		return 0
	}
	return s.a.Max
}

// Accepts reports whether the value fits the specification.
func (s AttrSpecView) Accepts(value string) bool { return s.a != nil && s.a.accepts(value) }
