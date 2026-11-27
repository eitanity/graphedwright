package graphedwright

// The lists a document and its kinds hold are read through these
// values: each holds the list but gives no way to change it, and reads
// by position, the zero value out of range. A caller's own list is
// read the same way through PortsOf, AttrsOf, PointsOf and EdgesOf,
// and one point through PointOf.

// PortList is a list of ports: a caller's or a kind's, then a vertex's
// own, held in its document's port slab.
type PortList struct {
	s    []Port
	own  []port
	text []byte
}

// PortsOf reads the caller's own ports as a list.
func PortsOf(s []Port) PortList { return PortList{s: s} }

// Len is the number of ports.
func (l PortList) Len() int { return len(l.s) + len(l.own) }

// At is the ith port; out of range, the zero Port. A vertex's own
// port's name is made a string, which allocates: the renderer and the
// editor read Side, Max and CopyName.
func (l PortList) At(i int) Port {
	switch {
	case i < 0 || i >= l.Len():
		return Port{}
	case i < len(l.s):
		return l.s[i]
	}
	p := l.own[i-len(l.s)]
	return Port{Name: string(l.text[p.name.at : p.name.at+p.name.n]), Side: p.side, Max: int(p.max)}
}

// Side is the side of the ith port; out of range, Left.
func (l PortList) Side(i int) Side {
	switch {
	case i < 0 || i >= l.Len():
		return Left
	case i < len(l.s):
		return l.s[i].Side
	}
	return l.own[i-len(l.s)].side
}

// Max is the most edges the ith port takes, 0 for unbounded; out of
// range, 0.
func (l PortList) Max(i int) int {
	switch {
	case i < 0 || i >= l.Len():
		return 0
	case i < len(l.s):
		return l.s[i].Max
	}
	return int(l.own[i-len(l.s)].max)
}

// CopyName copies the name of the ith port into dst, as much as its
// capacity holds, and returns the part written; out of range, nothing.
// A buffer of the document's LabelBytes holds any name.
func (l PortList) CopyName(dst []byte, i int) []byte {
	switch {
	case i < 0 || i >= l.Len():
		return dst[:0]
	case i < len(l.s):
		return into(dst, l.s[i].Name)
	}
	n := l.own[i-len(l.s)].name
	return into(dst, l.text[n.at:n.at+n.n])
}

// NameRunes is how many characters the name of the ith port has; out
// of range, 0.
func (l PortList) NameRunes(i int) int {
	switch {
	case i < 0 || i >= l.Len():
		return 0
	case i < len(l.s):
		return runes(l.s[i].Name)
	}
	n := l.own[i-len(l.s)].name
	return runes(l.text[n.at : n.at+n.n])
}

// Rest is the list from position i on: empty past its end, all of it
// below 0.
func (l PortList) Rest(i int) PortList {
	i = min(max(i, 0), l.Len())
	if i <= len(l.s) {
		return PortList{s: l.s[i:], own: l.own, text: l.text}
	}
	return PortList{own: l.own[i-len(l.s):], text: l.text}
}

// AttrList is a list of attributes: a caller's slice, or an element's
// chain in its document's pool, its text in the document's text pool.
type AttrList struct {
	s    []Attr
	pool []attrSlot
	text []byte
	kind []byte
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

// slot is the pool slot of the ith attribute, which the list has.
func (l AttrList) slot(i int) attrSlot {
	k := l.head
	// bound: the chain, at most AttrsPerElement
	for range i {
		k = l.pool[k].next
	}
	return l.pool[k]
}

// bytes is a text of the list's document, read in place.
func (l AttrList) bytes(t text) []byte { return textIn(l.text, l.kind, t) }

// At is the ith attribute; out of range, the zero Attr. An element's
// attribute is made into strings, which allocates: the renderer and the
// editor read CopyKey, CopyValue and CopyValueOf.
func (l AttrList) At(i int) Attr {
	switch {
	case i < 0 || i >= l.Len():
		return Attr{}
	case l.pool == nil:
		return l.s[i]
	}
	a := l.slot(i)
	return Attr{Key: string(l.bytes(a.key)), Value: string(l.bytes(a.val))}
}

// CopyKey copies the key of the ith attribute into dst, as much as its
// capacity holds, and returns the part written; out of range, nothing.
// A buffer of the document's LabelBytes holds any key or value.
func (l AttrList) CopyKey(dst []byte, i int) []byte {
	switch {
	case i < 0 || i >= l.Len():
		return dst[:0]
	case l.pool == nil:
		return into(dst, l.s[i].Key)
	}
	return into(dst, l.bytes(l.slot(i).key))
}

// CopyValue copies the value of the ith attribute into dst, as CopyKey
// does.
func (l AttrList) CopyValue(dst []byte, i int) []byte {
	switch {
	case i < 0 || i >= l.Len():
		return dst[:0]
	case l.pool == nil:
		return into(dst, l.s[i].Value)
	}
	return into(dst, l.bytes(l.slot(i).val))
}

// valueOf is the value of the attribute with the key, read in place
// for a list of a document's, or nil.
func (l AttrList) valueOf(key string) ([]byte, string) {
	if l.pool == nil {
		return nil, AttrValue(l.s, key)
	}
	k := l.head
	// bound: the chain, at most AttrsPerElement
	for range l.n {
		if same(l.bytes(l.pool[k].key), key) {
			return l.bytes(l.pool[k].val), ""
		}
		k = l.pool[k].next
	}
	return nil, ""
}

// Value is the value of the attribute with the key, or "". An
// element's is made a string, which allocates: the renderer and the
// editor read CopyValueOf and HasValue.
func (l AttrList) Value(key string) string {
	b, s := l.valueOf(key)
	if l.pool == nil {
		return s
	}
	return string(b)
}

// CopyValueOf copies the value of the attribute with the key into dst,
// as CopyKey does; nothing when there is none.
func (l AttrList) CopyValueOf(dst []byte, key string) []byte {
	b, s := l.valueOf(key)
	if l.pool == nil {
		return into(dst, s)
	}
	return into(dst, b)
}

// HasValue reports whether the attribute with the key has a value.
func (l AttrList) HasValue(key string) bool {
	b, s := l.valueOf(key)
	return len(b) > 0 || s != ""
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

// IDList is a list of IDs, held in a document's text pool.
type IDList struct {
	s    []text
	text []byte
}

// Len is the number of IDs.
func (l IDList) Len() int { return len(l.s) }

// At is the ith ID, made a string, which allocates; out of range, "".
func (l IDList) At(i int) ID {
	if i < 0 || i >= len(l.s) {
		return ""
	}
	return ID(l.text[l.s[i].at : l.s[i].at+l.s[i].n])
}

// CopyID copies the ith ID into dst, as much as its capacity holds,
// and returns the part written; out of range, nothing.
func (l IDList) CopyID(dst []byte, i int) []byte {
	if i < 0 || i >= len(l.s) {
		return dst[:0]
	}
	return into(dst, l.text[l.s[i].at:l.s[i].at+l.s[i].n])
}
