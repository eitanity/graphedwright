package graphedwright

import "encoding/binary"

// text is text held in a document's pool: where it starts and how many
// bytes it has. The zero value is empty.
type text struct{ at, n uint32 }

// textMin is the least room a text takes in the pool: enough to hold
// where it moved to while the pool is compacted.
const textMin = 4

// kindText marks a text that is the kinds' own, a default of an
// attribute, held in their bytes and never moved.
const kindText = 1 << 31

// textRoomFor is the room a string takes in the pool.
func textRoomFor(s string) int {
	if s == "" {
		return 0
	}
	return max(len(s), textMin)
}

// textRoom reports whether the pool has room for need bytes, compacting
// it first when it has not. A command calls it, for all the text it
// writes, before it changes anything; textPut then never compacts, so
// that a text the command holds stays where it is.
func (d *Document) textRoom(need int) bool {
	if d.textN+need <= len(d.textPool) {
		return true
	}
	d.compactText()
	return d.textN+need <= len(d.textPool)
}

// textFull is the refusal of text the pool has no room for.
func (d *Document) textFull(what string) error {
	return refusal(what + " does not fit the document's " + itoa(len(d.textPool)) + " bytes of text")
}

// textPut copies s into the pool, in room textRoom has found.
func (d *Document) textPut(s string) text {
	if s == "" {
		return text{}
	}
	t := text{at: uint32(d.textN), n: uint32(len(s))} //nolint:gosec // within TextBytes, at most MaxCap
	copy(d.textPool[d.textN:], s)
	d.textN += max(len(s), textMin)
	return t
}

// textPutBytes copies b into the pool, in room textRoom has found.
func (d *Document) textPutBytes(b []byte) text {
	if len(b) == 0 {
		return text{}
	}
	t := text{at: uint32(d.textN), n: uint32(len(b))} //nolint:gosec // within TextBytes, at most MaxCap
	copy(d.textPool[d.textN:], b)
	d.textN += max(len(b), textMin)
	return t
}

// textOf is the text's bytes in the pool, valid until the pool is next
// compacted; it is read in place, never kept.
func (d *Document) textOf(t text) []byte { return textIn(d.textPool, d.kinds.defBytes, t) }

// textIn is a text's bytes in a pool, or in the kinds' bytes for a
// kinds' text.
func textIn(pool, kind []byte, t text) []byte {
	if t.at&kindText != 0 {
		at := t.at &^ kindText
		return kind[at : at+t.n]
	}
	return pool[t.at : t.at+t.n]
}

// textString makes a string of the text, for a host's read.
func (d *Document) textString(t text) string { return string(d.textOf(t)) }

// textIs reports whether the text is s, reading it in place.
func (d *Document) textIs(t text, s string) bool { return same(d.textOf(t), s) }

// same reports whether b holds the bytes of s.
func same[T Chars](b []byte, s T) bool {
	if len(b) != len(s) {
		return false
	}
	for i := range b {
		if b[i] != s[i] {
			return false
		}
	}
	return true
}

// compactText copies the text still named into the spare pool, each
// text once however many name it, and swaps the two. A text moved has
// the place it moved to written over its old start, and a bit set for
// that start, so that another name of it follows.
func (d *Document) compactText() {
	clear(d.textMoved)
	d.textNext = 0
	d.eachText()
	d.textPool, d.textSpare = d.textSpare, d.textPool
	d.textN = d.textNext
}

// moveText moves one named text into the spare pool, or to where it was
// moved already.
func (d *Document) moveText(t *text) {
	if t.n == 0 || t.at&kindText != 0 {
		return
	}
	bit, word := uint64(1)<<(t.at%64), t.at/64
	if d.textMoved[word]&bit != 0 {
		t.at = binary.LittleEndian.Uint32(d.textPool[t.at:])
		return
	}
	at := uint32(d.textNext) //nolint:gosec // within TextBytes, at most MaxCap
	copy(d.textSpare[at:], d.textPool[t.at:t.at+t.n])
	d.textNext += max(int(t.n), textMin)
	binary.LittleEndian.PutUint32(d.textPool[t.at:], at)
	d.textMoved[word] |= bit
	t.at = at
}

// textClear empties the pools, keeping none of their text.
func (d *Document) textClear() {
	clear(d.textPool[:d.textN])
	clear(d.textSpare)
	d.textN = 0
}

// eachText moves every text the document names: its vertices' and
// edges', their attributes' and own ports', the log's, and the IDs held
// for the store.
func (d *Document) eachText() {
	for i := range d.vertices {
		v := &d.vertices[i]
		d.moveText(&v.id)
		d.moveText(&v.label)
		d.moveChain(v.attrs)
		own := d.ownPorts(VertexIndex(i)) //nolint:gosec // bounded by the capacity
		for k := range own {
			d.moveText(&own[k].name)
		}
	}
	for i := range d.edges {
		e := &d.edges[i]
		d.moveText(&e.id)
		d.moveText(&e.label)
		d.moveChain(e.attrs)
	}
	l := &d.log
	// bound: the entries kept, at most the log's depth
	for i := 0; i < l.n; i++ {
		at := (l.start + i) % len(l.entries)
		e := &l.entries[at]
		d.moveLogged(&e.cmd)
		d.moveLogged(&e.prev)
		if e.cmd.Op == SetPorts {
			ports := l.portsFor(at, int(e.ports))
			for k := range ports {
				d.moveText(&ports[k].name)
			}
		}
	}
	for i := range d.host.ids {
		d.moveText(&d.host.ids[i])
	}
}

// moveChain moves the keys and values of a chain of attributes.
func (d *Document) moveChain(ch attrChain) {
	i := ch.head
	// bound: the chain, at most AttrsPerElement
	for range int(ch.n) {
		d.moveText(&d.attrPool[i].key)
		d.moveText(&d.attrPool[i].val)
		i = d.attrPool[i].next
	}
}

// moveLogged moves the text a log entry names.
func (d *Document) moveLogged(c *logged) {
	d.moveText(&c.Text)
	d.moveText(&c.Key)
	d.moveText(&c.Value)
	d.moveText(&c.Port.name)
}

// into copies s into dst, as much as its capacity holds, and returns
// the part written; it never allocates.
func into[T Chars](dst []byte, s T) []byte {
	return dst[:copy(dst[:cap(dst)], s)]
}
