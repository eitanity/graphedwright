package graphedwright

// VertexSlots is the number of vertex indices in use, tombstones
// (Live false) included, until Compact: the indices run from 0 to it.
func (d *Document) VertexSlots() int { return len(d.vertices) }

// EdgeSlots is the number of edge indices in use, tombstones included.
func (d *Document) EdgeSlots() int { return len(d.edges) }

// Vertex reads the vertex at the index, live or a tombstone; out of
// range, every read of it is the zero value, or None for an index.
func (d *Document) Vertex(v VertexIndex) VertexView {
	if v < 0 || int(v) >= len(d.vertices) {
		return VertexView{}
	}
	return VertexView{&d.vertices[v], d, v}
}

// Edge reads the edge at the index, live or a tombstone; out of range,
// every read of it is the zero value, or None for an index.
func (d *Document) Edge(e EdgeIndex) EdgeView {
	if e < 0 || int(e) >= len(d.edges) {
		return EdgeView{}
	}
	return EdgeView{&d.edges[e], d}
}

// VertexView reads one vertex of a document, by index. It reads the
// document as it is at each call.
type VertexView struct {
	x *vertex
	d *Document
	i VertexIndex
}

// Valid reports whether the view names a vertex index in use.
func (v VertexView) Valid() bool { return v.x != nil }

// ID is the vertex's ID, made a string, which allocates: the renderer
// and the editor read CopyID.
func (v VertexView) ID() ID {
	if v.x == nil {
		return ""
	}
	return ID(v.d.textString(v.x.id))
}

// CopyID copies the vertex's ID into dst, as much as its capacity
// holds, and returns the part written: a buffer of the document's
// LabelBytes holds any ID.
func (v VertexView) CopyID(dst []byte) []byte {
	if v.x == nil {
		return dst[:0]
	}
	return into(dst, v.d.textOf(v.x.id))
}

// Kind is the vertex's kind, an index into the document's Kinds.
func (v VertexView) Kind() KindIndex {
	if v.x == nil {
		return None
	}
	return v.x.Kind
}

// Label is the label as set, made a string, which allocates: the
// renderer and the editor read CopyLabel.
func (v VertexView) Label() string {
	if v.x == nil {
		return ""
	}
	return v.d.textString(v.x.label)
}

// CopyLabel copies the label as set into dst, as much as its capacity
// holds, and returns the part written: a buffer of the document's
// LabelBytes holds any label.
func (v VertexView) CopyLabel(dst []byte) []byte {
	if v.x == nil {
		return dst[:0]
	}
	return into(dst, v.d.textOf(v.x.label))
}

// Pos is the vertex's centre.
func (v VertexView) Pos() Point {
	if v.x == nil {
		return Point{}
	}
	return v.x.Pos
}

// Size is the vertex's size as drawn.
func (v VertexView) Size() Size {
	if v.x == nil {
		return Size{}
	}
	return v.x.Size
}

// Min is a container's own size, or the least of a vertex with
// compartments; zero for its kind's size.
func (v VertexView) Min() Size {
	if v.x == nil {
		return Size{}
	}
	return v.x.Min
}

// Ports are the vertex's ports, its kind's first.
func (v VertexView) Ports() PortList {
	if v.x == nil {
		return PortList{}
	}
	return v.d.portList(v.i)
}

// Attrs are the attributes the vertex carries.
func (v VertexView) Attrs() AttrList {
	if v.x == nil {
		return AttrList{}
	}
	return v.d.attrList(v.x.attrs)
}

// Placed reports whether a layout or a drag has given it a position.
func (v VertexView) Placed() bool { return v.x != nil && v.x.Placed }

// Live reports whether the vertex is in the document, not a tombstone.
func (v VertexView) Live() bool { return v.x != nil && v.x.Live }

// Parent is the container the vertex is in, or None.
func (v VertexView) Parent() VertexIndex {
	if v.x == nil {
		return None
	}
	return v.x.Parent
}

// Folded reports whether the vertex is a container folded into one
// vertex, what it holds hidden.
func (v VertexView) Folded() bool { return v.x != nil && v.x.Folded }

// Room is how far opening the container moved what lies past it, along
// x and along y, which folding it moves back: zero for one that moved
// nothing, and for any other vertex.
func (v VertexView) Room() Point {
	if v.x == nil {
		return Point{}
	}
	return v.x.room
}

// EdgeView reads one edge of a document, by index. It reads the
// document as it is at each call.
type EdgeView struct {
	x *edge
	d *Document
}

// Valid reports whether the view names an edge index in use.
func (e EdgeView) Valid() bool { return e.x != nil }

// ID is the edge's ID, made a string, which allocates: the renderer
// and the editor read CopyID.
func (e EdgeView) ID() ID {
	if e.x == nil {
		return ""
	}
	return ID(e.d.textString(e.x.id))
}

// CopyID copies the edge's ID into dst, as VertexView.CopyID does.
func (e EdgeView) CopyID(dst []byte) []byte {
	if e.x == nil {
		return dst[:0]
	}
	return into(dst, e.d.textOf(e.x.id))
}

// Kind is the edge's kind, an index into the document's Kinds.
func (e EdgeView) Kind() KindIndex {
	if e.x == nil {
		return None
	}
	return e.x.Kind
}

// From is the vertex the edge leaves.
func (e EdgeView) From() VertexIndex {
	if e.x == nil {
		return None
	}
	return e.x.From
}

// To is the vertex the edge enters.
func (e EdgeView) To() VertexIndex {
	if e.x == nil {
		return None
	}
	return e.x.To
}

// FromPort is the port of From it leaves by, or None.
func (e EdgeView) FromPort() PortIndex {
	if e.x == nil {
		return None
	}
	return e.x.FromPort
}

// ToPort is the port of To it enters by, or None.
func (e EdgeView) ToPort() PortIndex {
	if e.x == nil {
		return None
	}
	return e.x.ToPort
}

// Label is the label as set, made a string, which allocates: the
// renderer and the editor read CopyLabel.
func (e EdgeView) Label() string {
	if e.x == nil {
		return ""
	}
	return e.d.textString(e.x.label)
}

// CopyLabel copies the label as set into dst, as VertexView.CopyLabel
// does.
func (e EdgeView) CopyLabel(dst []byte) []byte {
	if e.x == nil {
		return dst[:0]
	}
	return into(dst, e.d.textOf(e.x.label))
}

// Attrs are the attributes the edge carries.
func (e EdgeView) Attrs() AttrList {
	if e.x == nil {
		return AttrList{}
	}
	return e.d.attrList(e.x.attrs)
}

// Weight drives the stroke width when the kind says so; 0 for none.
func (e EdgeView) Weight() float64 {
	if e.x == nil {
		return 0
	}
	return e.x.Weight
}

// Live reports whether the edge is in the document, not a tombstone.
func (e EdgeView) Live() bool { return e.x != nil && e.x.Live }

// Bends are the points the edge is drawn through between its ends.
func (e EdgeView) Bends() PointList {
	if e.x == nil {
		return PointList{}
	}
	return PointList{s: e.d.bendsOf(e.x)}
}

// LabelAt is where along its route the edge's label is drawn, as a
// fraction from its source to its target, each leg between its bends an
// equal share, negative where the label is on the other side of its
// line; 0 for the middle the renderer finds (Document.SetLabelAt).
func (e EdgeView) LabelAt() float64 {
	if e.x == nil {
		return 0
	}
	return e.x.LabelAt
}

// LabelLines is the size of the vertex's label as its kind's format
// draws it: the characters of its widest line and its lines
// (LabelLines), read in place.
func (v VertexView) LabelLines() (widest, lines int) {
	if v.x == nil {
		return 0, 1
	}
	return LabelLines(v.d.kinds.vertex[v.x.Kind].LabelFormat, v.d.textOf(v.x.label), v.d.attrList(v.x.attrs))
}

// LabelChars is the number of characters of the edge's label as set,
// read in place.
func (e EdgeView) LabelChars() int {
	if e.x == nil {
		return 0
	}
	return runes(e.d.textOf(e.x.label))
}
