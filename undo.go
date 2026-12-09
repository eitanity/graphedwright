package graphedwright

import "math"

// entry is one applied command with what Undo needs: the sequence number
// that marked the tombstones it made, the element it touched, and the
// previous value of what it changed.
type entry struct {
	cmd     logged
	seq     uint64
	vertex  VertexIndex
	edge    EdgeIndex
	prev    logged
	placed  bool
	hadAttr bool
	at      int     // the attribute's index, for SetAttr
	layout  uint64  // the layout's number, naming its snapshots
	flows   [2]Flow // the flow before and after a layout
	ports   int32   // the vertex's own ports before a SetPorts, in the log's port slab at the entry's ring index
	min     Size    // a container's own size before a Resize
	group   uint64  // the group the command was applied in, undone and redone as one; 0 for none
	room    bool    // a Fold's or Unfold's change to the room a container made, from prev.Pos to cmd.Pos, not the fold itself
}

// logged is what an entry keeps of a command: what undo and redo read,
// its text named in the document's text pool.
type logged struct {
	Op               Op
	To               VertexIndex
	Pos              Point
	Size             Size
	Token            uint64
	Text, Key, Value text
	Port             port
}

// logOf is what the log keeps of a command but its text, which the
// command sets as it names it in the pool.
func logOf(c Command) logged {
	return logged{Op: c.Op, To: c.To, Pos: c.Pos, Size: c.Size, Token: c.Token}
}

// undoLog is a ring of entries: the oldest fall off when it is full, a
// new command clears what could be redone.
type undoLog struct {
	entries []entry
	ports   []port // depth × portsPerVertex, the previous own ports of SetPorts entries
	per     int    // ports per entry
	start   int    // ring index of the oldest entry
	n       int    // entries kept
	done    int    // entries applied; n − done can be redone
	groups  uint64 // groups begun
	group   uint64 // the group open, or 0
	open    int    // Group calls not yet ended, so a group within a group stays one
	lost    uint64 // the last group an entry fell off the ring from, which Discard can no longer take back whole
}

func newUndoLog(depth, portsPerVertex int) undoLog {
	return undoLog{entries: make([]entry, depth), ports: make([]port, depth*portsPerVertex), per: portsPerVertex}
}

// next is the ring index the next push takes.
func (l *undoLog) next() int {
	if l.done == len(l.entries) {
		return l.start
	}
	return (l.start + l.done) % len(l.entries)
}

// portsFor is the room in the ring's port slab of the entry at ring
// index i, n ports long.
func (l *undoLog) portsFor(i, n int) []port {
	return l.ports[i*l.per : i*l.per+n]
}

// ring is the ring index of the entry pop or unpop last returned.
func (l *undoLog) ring() int { return (l.start + l.done) % len(l.entries) }

// push records an applied command, in the group open, dropping anything
// that could be redone and, when the ring is full, the oldest entry.
func (l *undoLog) push(e entry) {
	if len(l.entries) == 0 {
		return
	}
	e.group = l.group
	if l.done == len(l.entries) {
		l.lost = l.entries[l.start].group
		l.entries[l.start] = e
		l.start = (l.start + 1) % len(l.entries)
		l.n = l.done
		return
	}
	l.entries[(l.start+l.done)%len(l.entries)] = e
	l.done++
	l.n = l.done
}

// pop takes the last applied entry for Undo.
func (l *undoLog) pop() (entry, bool) {
	if l.done == 0 {
		return entry{}, false
	}
	l.done--
	return l.entries[(l.start+l.done)%len(l.entries)], true
}

// unpop takes the next undone entry for Redo.
func (l *undoLog) unpop() (entry, bool) {
	if l.done == l.n {
		return entry{}, false
	}
	e := l.entries[(l.start+l.done)%len(l.entries)]
	l.done++
	return e, true
}

// throughLayout is how many of the oldest entries go up to and
// including the layout numbered k, when it is still applied; 0 when it
// is not.
func (l *undoLog) throughLayout(k uint64) int {
	// bound: the applied entries, at most the ring's length
	for i := 0; i < l.done; i++ {
		if e := &l.entries[(l.start+i)%len(l.entries)]; e.cmd.Op == Layout && e.layout == k {
			return i + 1
		}
	}
	return 0
}

// drop drops the oldest n entries, all applied, so a layout's snapshots
// can be reused. They stay in the ring, before its start, until a push
// takes their places. An open group's entries are the newest, so when
// any of them goes, the last one dropped is in it, and the group can no
// longer be taken back whole.
func (l *undoLog) drop(n int) {
	if n > 0 {
		l.lost = l.entries[(l.start+n-1)%len(l.entries)].group
	}
	l.start = (l.start + n) % len(l.entries)
	l.done -= n
	l.n -= n
}

// grouped reports whether the next entry for Undo, or for Redo when redo
// is true, is in group g, so it goes with the one just taken.
func (l *undoLog) grouped(g uint64, redo bool) bool {
	if g == 0 || len(l.entries) == 0 {
		return false
	}
	if redo {
		return l.done < l.n && l.entries[(l.start+l.done)%len(l.entries)].group == g
	}
	return l.done > 0 && l.entries[(l.start+l.done-1)%len(l.entries)].group == g
}

func (l *undoLog) clear() { l.start, l.n, l.done = 0, 0, 0 }

// Group makes the commands applied until the matching EndGroup one step
// for Undo and Redo: one user action that changes several elements, such
// as moving or deleting a selection. Groups within a group stay part of
// it. A group whose oldest entries fall off a full log is undone as far
// as it is kept.
func (d *Document) Group() {
	if d.locked {
		return
	}
	l := &d.log
	if l.open == 0 {
		if l.groups == math.MaxUint64 {
			l.groups = 0 // 2⁶⁴ groups: a reused number names no entry still kept
		}
		l.groups++
		l.group = l.groups
	}
	if l.open < math.MaxInt32 {
		l.open++
	}
}

// EndGroup ends the group the last Group began.
func (d *Document) EndGroup() {
	if d.locked {
		return
	}
	l := &d.log
	if l.open > 0 {
		l.open--
	}
	if l.open == 0 {
		l.group = 0
	}
}

// Discard takes back every command applied in the open group and
// forgets them, so that they can be neither undone nor redone: for a
// host whose reaction to an edit cannot be completed, so that the edit
// and the reaction stand or fall together. The group stays open until
// its EndGroup. It reports what it drew back, or false, having taken
// back nothing, when no group is open, the document is locked, the
// undo log is off, or the log no longer holds the group's first
// command because the group held more than the undo depth.
func (d *Document) Discard() (Change, bool) {
	l := &d.log
	if d.locked || l.group == 0 || len(l.entries) == 0 || l.lost == l.group {
		return Change{}, false
	}
	d.resetChange()
	st, mv := false, false
	// bound: the group's entries, at most the log's depth
	for i := 0; i < len(l.entries) && l.grouped(l.group, false); i++ {
		en, _ := l.pop()
		s, m := d.undoOne(en)
		st, mv = st || s, mv || m
	}
	d.forgetFrom(l.done, l.n)
	l.n = l.done
	return d.settle(st, mv), true
}

// ClearUndo empties the undo log, so that what built the document, a
// decode or a host's setup, is not undone.
func (d *Document) ClearUndo() {
	if !d.locked {
		d.clearLog()
	}
}

// CanUndo and CanRedo report whether there is anything to undo or redo.
func (d *Document) CanUndo() bool { return d.log.done > 0 }

// CanRedo reports whether an undone command can be applied again.
func (d *Document) CanRedo() bool { return d.log.done < d.log.n }

// Undo reverses the last applied command, or the whole group it was
// applied in, and reports what it touched;
// ok is false when there is nothing to undo.
func (d *Document) Undo() (Change, bool) {
	if d.locked {
		return Change{}, false
	}
	d.resetChange()
	en, ok := d.log.pop()
	if !ok {
		return Change{}, false
	}
	st, mv := d.undoOne(en)
	// bound: a group's entries, at most the log's depth
	for i := 0; i < len(d.log.entries) && d.log.grouped(en.group, false); i++ {
		next, _ := d.log.pop()
		s, m := d.undoOne(next)
		st, mv = st || s, mv || m
	}
	return d.settle(st, mv), true
}

// undoOne reverses one entry and reports whether it was structural and
// whether it moved anything.
func (d *Document) undoOne(en entry) (st, mv bool) {
	switch en.cmd.Op {
	case AddVertex:
		d.killVertex(en.vertex, en.seq)
		d.attrDrop(&d.vertices[en.vertex].attrs)
	case DeleteVertex:
		d.reviveVertex(en.vertex, en.seq)
	case AddEdge:
		d.edges[en.edge].Live = false
		d.edges[en.edge].diedBy = en.seq
		d.attrDrop(&d.edges[en.edge].attrs)
		d.touchEdge(en.edge)
	case DeleteEdge:
		d.edges[en.edge].Live = true
		d.touchEdge(en.edge)
	case Move:
		d.moveTo(en.vertex, en.prev.Pos, en.placed)
	case Resize:
		d.setSize(en.vertex, en.prev.Size, en.min)
	case Relabel:
		d.setLabel(en.vertex, en.edge, en.prev.Text)
	case SetAttr:
		d.undoAttr(en)
	case SetPorts:
		d.vertices[en.vertex].own = en.ports
		copy(d.ownPorts(en.vertex), d.log.portsFor(d.log.ring(), int(en.ports)))
		d.portsChanged(en.vertex)
	case AddPort:
		d.removePort(en.vertex, en.at)
	case DeletePort:
		d.insertPort(en.vertex, en.at, en.cmd.Port)
	case Layout:
		// The positions the layout gave are kept for its redo.
		d.savePositions(d.layoutSnap(en.layout, true))
		d.loadPositions(d.layoutSnap(en.layout, false))
		if en.flows[0] != en.flows[1] {
			d.turnSizes()
		}
		d.flow = en.flows[0]
	case Compact:
	case SetParent:
		d.putIn(en.vertex, en.prev.To)
	case HostChange:
		d.undoHost(en)
	case Fold, Unfold:
		if en.room {
			d.vertices[en.vertex].room = en.prev.Pos
			break
		}
		d.setFolded(en.vertex, en.cmd.Op == Unfold)
	}
	return structural(en.cmd.Op), d.refits(en.cmd.Op)
}

// settle redoes what follows from the entries just undone or redone:
// the order after a structural change, and the containers' fit and the
// routes after a move.
func (d *Document) settle(st, mv bool) Change {
	if st {
		d.reorder()
	}
	if mv {
		d.fit()
		d.rebend()
	}
	return d.change(st || d.resized)
}

// Redo applies the last undone command again, or the whole group it was
// applied in; ok is false when there is nothing to redo.
func (d *Document) Redo() (Change, bool) {
	if d.locked {
		return Change{}, false
	}
	d.resetChange()
	en, ok := d.log.unpop()
	if !ok {
		return Change{}, false
	}
	st, mv := d.redoOne(en)
	// bound: a group's entries, at most the log's depth
	for i := 0; i < len(d.log.entries) && d.log.grouped(en.group, true); i++ {
		next, _ := d.log.unpop()
		s, m := d.redoOne(next)
		st, mv = st || s, mv || m
	}
	return d.settle(st, mv), true
}

// redoOne applies one undone entry again and reports whether it was
// structural and whether it moved anything.
func (d *Document) redoOne(en entry) (st, mv bool) {
	switch en.cmd.Op {
	case AddVertex:
		d.reviveVertex(en.vertex, en.seq)
		d.attrDefaults(&d.vertices[en.vertex].attrs, vertexDefaults(d.vertices[en.vertex].Kind))
	case DeleteVertex:
		d.killVertex(en.vertex, en.seq)
	case AddEdge:
		d.edges[en.edge].Live = true
		d.attrDefaults(&d.edges[en.edge].attrs, d.edgeDefaults(d.edges[en.edge].Kind))
		d.touchEdge(en.edge)
	case DeleteEdge:
		d.edges[en.edge].Live = false
		d.edges[en.edge].diedBy = en.seq
		d.touchEdge(en.edge)
	case Move:
		d.moveTo(en.vertex, en.cmd.Pos, true)
	case Resize:
		d.setSize(en.vertex, en.cmd.Size, en.cmd.Size)
	case Relabel:
		d.setLabel(en.vertex, en.edge, en.cmd.Text)
	case SetAttr:
		d.redoAttr(en)
	case SetPorts:
		clear(d.ownPorts(en.vertex))
		d.vertices[en.vertex].own = 0
		d.portsChanged(en.vertex)
	case AddPort:
		d.insertPort(en.vertex, en.at, en.cmd.Port)
	case DeletePort:
		d.removePort(en.vertex, en.at)
	case Layout:
		d.loadPositions(d.layoutSnap(en.layout, true))
		if en.flows[0] != en.flows[1] {
			d.turnSizes()
		}
		d.flow = en.flows[1]
	case Compact:
	case SetParent:
		d.putIn(en.vertex, en.cmd.To)
	case HostChange:
		d.redoHost(en)
	case Fold, Unfold:
		if en.room {
			d.vertices[en.vertex].room = en.cmd.Pos
			break
		}
		d.setFolded(en.vertex, en.cmd.Op == Fold)
	}
	return structural(en.cmd.Op), d.refits(en.cmd.Op)
}

// setLabel names a text as the label of a vertex, or of an edge when v
// is None.
func (d *Document) setLabel(v VertexIndex, e EdgeIndex, t text) {
	if v != None {
		d.vertices[v].label = t
		d.touchVertex(v)
		return
	}
	d.edges[e].label = t
	d.touchEdge(e)
}

// structural reports whether an op changes what the layout has to place.
func structural(op Op) bool {
	switch op {
	case AddVertex, DeleteVertex, AddEdge, DeleteEdge, Layout, Compact, SetParent, Fold, Unfold:
		return true
	case Move, Resize, Relabel, SetAttr, SetPorts, AddPort, DeletePort, HostChange:
		return false
	}
	return false
}
