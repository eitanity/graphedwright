package graphedwright

// attrSlot is one attribute in a document's pool, with the slot of the
// next attribute of the same element, or noSlot.
type attrSlot struct {
	a    Attr
	next int32
}

// noSlot ends a chain of attribute slots, and the pool's free list.
const noSlot = -1

// attrChain is an element's attributes, in order: the first and last of
// their slots in the pool, and how many there are. The zero value holds
// none.
type attrChain struct {
	head, tail int32
	n          int32
}

// attrRoom reports whether the pool has n slots free.
func (d *Document) attrRoom(n int) bool { return d.attrUsed+n <= len(d.attrPool) }

// attrsFull is the refusal of an attribute the pool has no slot for.
func (d *Document) attrsFull(where string) error {
	return refusal("the document's " + itoa(len(d.attrPool)) + " attributes are all in use; none is left for " + where)
}

// attrTake takes a free slot, which attrRoom has found, and puts a in it.
func (d *Document) attrTake(a Attr) int32 {
	i := d.attrFree
	if i != noSlot {
		d.attrFree = d.attrPool[i].next
	} else {
		i = d.attrTop
		d.attrTop++
	}
	d.attrPool[i] = attrSlot{a: a, next: noSlot}
	d.attrUsed++
	return i
}

// attrGive returns a slot to the free list, keeping none of its text.
func (d *Document) attrGive(i int32) {
	d.attrPool[i] = attrSlot{next: d.attrFree}
	d.attrFree = i
	d.attrUsed--
}

// attrPush adds a to the end of the chain, in a slot attrRoom has found.
func (d *Document) attrPush(ch *attrChain, a Attr) {
	i := d.attrTake(a)
	if ch.n == 0 {
		ch.head = i
	} else {
		d.attrPool[ch.tail].next = i
	}
	ch.tail = i
	ch.n++
}

// attrAt is the slot of the kth attribute of the chain, which has it.
func (d *Document) attrAt(ch attrChain, k int) int32 {
	i := ch.head
	// bound: the chain, at most AttrsPerElement
	for range k {
		i = d.attrPool[i].next
	}
	return i
}

// attrFind is where in the chain the attribute with the key is, and its
// slot, or -1 and noSlot.
func (d *Document) attrFind(ch attrChain, key string) (int, int32) {
	i := ch.head
	// bound: the chain, at most AttrsPerElement
	for k := range int(ch.n) {
		if d.attrPool[i].a.Key == key {
			return k, i
		}
		i = d.attrPool[i].next
	}
	return -1, noSlot
}

// attrRemoveAt removes the kth attribute of the chain, which has it.
func (d *Document) attrRemoveAt(ch *attrChain, k int) {
	if k == 0 {
		i := ch.head
		ch.head = d.attrPool[i].next
		d.attrGive(i)
	} else {
		p := d.attrAt(*ch, k-1)
		i := d.attrPool[p].next
		d.attrPool[p].next = d.attrPool[i].next
		if i == ch.tail {
			ch.tail = p
		}
		d.attrGive(i)
	}
	ch.n--
}

// attrInsertAt puts a in the chain as its kth attribute, in a slot
// attrRoom has found; k is at most the chain's length.
func (d *Document) attrInsertAt(ch *attrChain, k int, a Attr) {
	if k == int(ch.n) {
		d.attrPush(ch, a)
		return
	}
	i := d.attrTake(a)
	if k == 0 {
		d.attrPool[i].next = ch.head
		ch.head = i
	} else {
		p := d.attrAt(*ch, k-1)
		d.attrPool[i].next = d.attrPool[p].next
		d.attrPool[p].next = i
	}
	ch.n++
}

// attrDrop returns every slot of the chain to the pool and empties it.
func (d *Document) attrDrop(ch *attrChain) {
	i := ch.head
	// bound: the chain, at most AttrsPerElement
	for range int(ch.n) {
		next := d.attrPool[i].next
		d.attrGive(i)
		i = next
	}
	*ch = attrChain{}
}

// defaults is how many of the specifications have a default.
func defaults(specs []AttrSpec) int {
	n := 0
	for _, s := range specs {
		if s.Default != "" {
			n++
		}
	}
	return n
}

// attrDefaults adds every attribute with a default to the empty chain,
// in slots attrRoom has found.
func (d *Document) attrDefaults(ch *attrChain, specs []AttrSpec) {
	for _, s := range specs {
		if s.Default != "" {
			d.attrPush(ch, Attr{Key: s.Key, Value: s.Default})
		}
	}
}

// attrList reads the chain as a list.
func (d *Document) attrList(ch attrChain) AttrList {
	return AttrList{pool: d.attrPool, head: ch.head, n: int(ch.n)}
}

// attrClear empties the pool, keeping none of its text.
func (d *Document) attrClear() {
	clear(d.attrPool)
	d.attrTop, d.attrFree, d.attrUsed = 0, noSlot, 0
}
