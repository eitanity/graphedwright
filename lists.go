package graphedwright

// The lists a document and its kinds hold are read through these
// values: each holds the list but gives no way to change it, and reads
// by position, the zero value out of range. A caller's own list is
// read the same way through PortsOf, AttrsOf, PointsOf and EdgesOf,
// and one point through PointOf.

// PortList is a list of ports.
type PortList struct{ s []Port }

// PortsOf reads the caller's own ports as a list.
func PortsOf(s []Port) PortList { return PortList{s} }

// Len is the number of ports.
func (l PortList) Len() int { return len(l.s) }

// At is the ith port; out of range, the zero Port.
func (l PortList) At(i int) Port {
	if i < 0 || i >= len(l.s) {
		return Port{}
	}
	return l.s[i]
}

// Rest is the list from position i on: empty past its end, all of it
// below 0.
func (l PortList) Rest(i int) PortList { return PortList{l.s[min(max(i, 0), len(l.s)):]} }

// AttrList is a list of attributes: a caller's slice, or an element's
// chain in its document's pool.
type AttrList struct {
	s    []Attr
	pool []attrSlot
	head int32
	n    int
}

// AttrsOf reads the caller's own attributes as a list.
func AttrsOf(s []Attr) AttrList { return AttrList{s: s} }

// Len is the number of attributes.
func (l AttrList) Len() int {
	if l.pool != nil {
		return l.n
	}
	return len(l.s)
}

// At is the ith attribute; out of range, the zero Attr.
func (l AttrList) At(i int) Attr {
	if i < 0 || i >= l.Len() {
		return Attr{}
	}
	if l.pool == nil {
		return l.s[i]
	}
	k := l.head
	// bound: the chain, at most AttrsPerElement
	for range i {
		k = l.pool[k].next
	}
	return l.pool[k].a
}

// Value is the value of the attribute with the key, or "".
func (l AttrList) Value(key string) string {
	if l.pool == nil {
		return AttrValue(l.s, key)
	}
	k := l.head
	// bound: the chain, at most AttrsPerElement
	for range l.n {
		if l.pool[k].a.Key == key {
			return l.pool[k].a.Value
		}
		k = l.pool[k].next
	}
	return ""
}

// PointList is a list of points. It holds a caller's slice, or one
// point in itself (PointOf), which a copy of the list carries.
type PointList struct {
	s   []Point
	one Point
	n1  bool // it holds one, in one, and not s
}

// PointsOf reads the caller's own points as a list.
func PointsOf(s []Point) PointList { return PointList{s: s} }

// PointOf is the list of the one point p, held in the list itself, so
// that it needs no slice to read: a list that lives no longer than the
// value holding it.
func PointOf(p Point) PointList { return PointList{one: p, n1: true} }

// Len is the number of points.
func (l PointList) Len() int {
	if l.n1 {
		return 1
	}
	return len(l.s)
}

// Prefix is the first n points, all of them when n is past the end and
// none when it is below 1.
func (l PointList) Prefix(n int) PointList {
	if l.n1 {
		if n < 1 {
			return PointList{}
		}
		return l
	}
	return PointList{s: l.s[:max(0, min(n, len(l.s)))]}
}

// At is the ith point; out of range, the zero Point.
func (l PointList) At(i int) Point {
	if l.n1 {
		if i == 0 {
			return l.one
		}
		return Point{}
	}
	if i < 0 || i >= len(l.s) {
		return Point{}
	}
	return l.s[i]
}

// KindList is a list of kind indices.
type KindList struct{ s []KindIndex }

// Len is the number of kinds.
func (l KindList) Len() int { return len(l.s) }

// At is the ith kind; out of range, None.
func (l KindList) At(i int) KindIndex {
	if i < 0 || i >= len(l.s) {
		return None
	}
	return l.s[i]
}

// StringList is a list of strings.
type StringList struct{ s []string }

// Len is the number of strings.
func (l StringList) Len() int { return len(l.s) }

// At is the ith string; out of range, "".
func (l StringList) At(i int) string {
	if i < 0 || i >= len(l.s) {
		return ""
	}
	return l.s[i]
}

// AttrSpecList is a kind's attribute specifications.
type AttrSpecList struct{ s []AttrSpec }

// Len is the number of specifications.
func (l AttrSpecList) Len() int { return len(l.s) }

// At is the ith specification; out of range, every read of it is the
// zero value.
func (l AttrSpecList) At(i int) AttrSpecView {
	if i < 0 || i >= len(l.s) {
		return AttrSpecView{}
	}
	return AttrSpecView{&l.s[i]}
}

// VertexList is a list of vertex indices.
type VertexList struct{ s []VertexIndex }

// Len is the number of indices.
func (l VertexList) Len() int { return len(l.s) }

// At is the ith index; out of range, None.
func (l VertexList) At(i int) VertexIndex {
	if i < 0 || i >= len(l.s) {
		return None
	}
	return l.s[i]
}

// EdgeList is a list of edge indices.
type EdgeList struct{ s []EdgeIndex }

// EdgesOf reads the caller's own edge indices as a list.
func EdgesOf(s []EdgeIndex) EdgeList { return EdgeList{s} }

// Len is the number of indices.
func (l EdgeList) Len() int { return len(l.s) }

// At is the ith index; out of range, None.
func (l EdgeList) At(i int) EdgeIndex {
	if i < 0 || i >= len(l.s) {
		return None
	}
	return l.s[i]
}

// IDList is a list of IDs.
type IDList struct{ s []ID }

// Len is the number of IDs.
func (l IDList) Len() int { return len(l.s) }

// At is the ith ID; out of range, "".
func (l IDList) At(i int) ID {
	if i < 0 || i >= len(l.s) {
		return ""
	}
	return l.s[i]
}
