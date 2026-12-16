package graphedwright

// The sizes by which a vertex holds its compartments. They are fixed
// here, not taken from the renderer's options, so that the layout, Fit
// and the renderer agree on a vertex's size with nothing measured.
const (
	// CharWidth is the estimated width of a character of a
	// compartment's line.
	CharWidth = 7
	// CompartmentLine is the height of a line of a compartment.
	CompartmentLine = 14
	// CompartmentTitle is the room for the label above the
	// compartments, and for the keyword above it when the kind has one.
	CompartmentTitle = 24
	// CompartmentPad is the room above and below a compartment's lines.
	CompartmentPad = 4
	// CompartmentInset is the room either side of a compartment's
	// lines.
	CompartmentInset = 8
)

// TitleRoom is the height of what is above a vertex's compartments: its
// label, the keyword line above that when the kind has one, and the
// annotation's line under it when the kind is annotated (NoteRoom).
func TitleRoom(k VertexKindView) float64 {
	room := float64(CompartmentTitle) + NoteRoom(k)
	if k.Keyword() != "" {
		room += CompartmentLine
	}
	return room
}

// NoteRoom is the room under the label of a vertex with compartments for
// its annotation: the lines the kind keeps (NoteLines), or a line when
// it is annotated, else none.
func NoteRoom(k VertexKindView) float64 {
	if k.k == nil || len(k.k.Compartments) == 0 {
		return 0
	}
	n := k.NoteLines()
	if n == 0 && k.Annotated() {
		n = 1
	}
	return float64(n) * CompartmentLine
}

// NextLine splits off the first line of a compartment's value or a
// label: a line ends at a line feed, a carriage return, or the two
// together, which is one break; rest is empty after the last line.
func NextLine[T Chars](s T) (line, rest T, more bool) {
	// bound: the string
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\n':
			return s[:i], s[i+1:], true
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				return s[:i], s[i+2:], true
			}
			return s[:i], s[i+1:], true
		}
	}
	return s, s[len(s):], false
}

// AttrValue is the value of the attribute with the key, or empty.
func AttrValue(attrs []Attr, key string) string {
	for _, a := range attrs {
		if a.Key == key {
			return a.Value
		}
	}
	return ""
}

// hasCompartments reports whether a live vertex is of a kind with
// compartments, whose size its attributes then set.
func (d *Document) hasCompartments() bool {
	for i, k := range d.kinds.vertex {
		if len(k.Compartments) > 0 && d.kindCount[i] > 0 {
			return true
		}
	}
	return false
}

// holdsCompartments reports whether a vertex's kind has compartments.
func (d *Document) holdsCompartments(v VertexIndex) bool {
	return len(d.kinds.vertex[d.vertices[v].Kind].Compartments) > 0
}

// refits reports whether a command, applied or undone, can change what
// the fit sizes: a move, a vertex's attributes or label when
// compartments show them, a container's ports or title, or an edge, its
// label or its attributes, which a container's sides make room for
// (EnclosedRoom).
func (d *Document) refits(op Op) bool {
	switch op {
	case SetPorts, AddPort, DeletePort, AddEdge, DeleteEdge:
		return d.hasContainers()
	case SetAttr, Relabel:
		return d.hasCompartments() || d.hasContainers()
	case AddVertex:
		return d.hasCompartments()
	case DeleteVertex, Move, Resize, Layout, Compact, SetParent, HostChange, Fold, Unfold:
	}
	return moves(op)
}

// refitAfter fits what an applied command can resize. A label or an
// attribute set on a vertex, or a vertex added, resizes that vertex
// alone, unless it is a container, or is in one and its size changed:
// then, as for any other command that refits, the whole document is
// fitted. A label or an attribute set on an edge resizes nothing when
// there is no container to make room for it.
func (d *Document) refitAfter(c Command) {
	if !d.refits(c.Op) {
		return
	}
	v := c.Vertex
	switch c.Op {
	case AddVertex:
		v = VertexIndex(len(d.vertices) - 1) //nolint:gosec // bounded by the capacity
	case SetAttr, Relabel:
		if v == None && !d.hasContainers() {
			return
		}
	case DeleteVertex, AddEdge, DeleteEdge, Move, Resize, SetPorts, Layout, Compact, SetParent, AddPort, DeletePort, HostChange, Fold, Unfold:
		v = None
	}
	if v != None && !d.isContainer(v) {
		size := d.vertices[v].Size
		if d.holdsCompartments(v) {
			d.fitContent(v)
		}
		if d.vertices[v].Parent == None || d.vertices[v].Size == size {
			d.rebend()
			return
		}
	}
	d.fit()
	d.rebend()
}

// fitted is the size of a vertex that holds compartments or ports of
// its own: its own size, grown to its ports' room (portRoom), then to
// the label's room and every compartment with a value, as wide as the
// widest line up to the kind's MaxWidth.
func (d *Document) fitted(i VertexIndex, own Size) Size {
	v := &d.vertices[i]
	kind := &d.kinds.vertex[v.Kind]
	h, w, shown := d.TitleHeight(i), 0.0, false
	for _, key := range kind.Compartments {
		val, _ := d.attrList(v.attrs).valueOf(key)
		if len(val) == 0 {
			continue
		}
		shown = true
		lines := 0
		// bound: the value's lines, at most its length
		for more := true; more; {
			var line []byte
			line, val, more = NextLine(val)
			lines++
			w = max(w, float64(float64(lineRunes(line))*CharWidth)+2*CompartmentInset)
		}
		h += float64(float64(lines)*CompartmentLine) + 2*CompartmentPad
	}
	room := d.portRoom(i)
	own = Size{W: max(own.W, room.W), H: max(own.H, room.H)}
	if !shown {
		return own
	}
	limit := max(kind.MaxWidth, own.W)
	return Size{W: max(own.W, min(w, limit)), H: max(own.H, h)}
}

// fitContent sizes a vertex to its compartments and ports about its
// centre, which is where a document saves it, and names it as resized
// when that changes its size.
func (d *Document) fitContent(i VertexIndex) {
	v := &d.vertices[i]
	size := d.fitted(i, d.ownSize(i))
	if size == v.Size {
		return
	}
	v.Size = size
	d.resized = true
	d.touchVertex(i)
	d.touchEdgesAt(i)
}

// runes counts the characters of a text.
func runes[T Chars](s T) int {
	n := 0
	// bound: the string
	for i := 0; i < len(s); i++ {
		if s[i]&0xC0 != 0x80 {
			n++
		}
	}
	return n
}

// ShowsCompartments reports whether a vertex draws any compartment:
// whether its kind has them and one has a value. Its label is then at
// its top, above them.
func (d *Document) ShowsCompartments(v VertexIndex) bool {
	x := &d.vertices[v]
	for _, key := range d.kinds.vertex[x.Kind].Compartments {
		if d.attrList(x.attrs).HasValue(key) {
			return true
		}
	}
	return false
}
