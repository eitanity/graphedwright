package graphedwright

import (
	"math"
	"strconv"
)

// setAttr sets or removes an attribute on a vertex, or on an edge when
// Vertex is None, as the kind's specification allows.
func (d *Document) setAttr(c Command) error {
	if c.Key == "" {
		return refusal("attribute key must not be empty")
	}
	if len(c.Value) > d.caps.LabelBytes {
		return refusal("attribute value of " + itoa(len(c.Value)) + " bytes exceeds the limit of " + d.limitLabel())
	}
	if len(c.Key) > d.caps.LabelBytes {
		return refusal("attribute key of " + itoa(len(c.Key)) + " bytes exceeds the limit of " + d.limitLabel())
	}
	if err := checkKey(c.Key); err != nil {
		return err
	}
	if err := checkText("attribute value", c.Value); err != nil {
		return err
	}
	if c.Vertex != None {
		if !d.vertexLive(c.Vertex) {
			return refusal("vertex " + itoa(int(c.Vertex)) + " is not live")
		}
		v := &d.vertices[c.Vertex]
		if err := d.checkAttr(c, d.kinds.vertex[v.Kind].Attrs); err != nil {
			return err
		}
		en, err := d.writeAttr(&v.attrs, c)
		if err != nil {
			return err
		}
		en.vertex, en.edge = c.Vertex, None
		d.seq++
		en.seq = d.seq
		d.record(en)
		d.touchVertex(c.Vertex)
		return nil
	}
	if !d.edgeLive(c.Edge) {
		return refusal("edge " + itoa(int(c.Edge)) + " is not live")
	}
	e := &d.edges[c.Edge]
	if err := d.checkAttr(c, d.kinds.edge[e.Kind].Attrs); err != nil {
		return err
	}
	en, err := d.writeAttr(&e.attrs, c)
	if err != nil {
		return err
	}
	en.vertex, en.edge = None, c.Edge
	d.seq++
	en.seq = d.seq
	d.record(en)
	d.touchEdge(c.Edge)
	return nil
}

func (d *Document) limitLabel() string { return itoa(d.caps.LabelBytes) }

// attrWhere names the element a SetAttr command addresses, for a
// refusal; it is built only when one is needed.
func (d *Document) attrWhere(c Command) string {
	if c.Vertex != None {
		return "vertex " + d.vertexName(c.Vertex)
	}
	return "edge " + strconv.Quote(d.textString(d.edges[c.Edge].id))
}

// checkAttr applies the kind's specification to a value: a number must
// be one, a choice one of the choices, and a required attribute cannot
// be removed.
func (d *Document) checkAttr(c Command, specs []AttrSpec) error {
	s, ok := spec(specs, c.Key)
	if !ok {
		return nil
	}
	if c.Value == "" {
		if s.Required {
			return refusal(d.attrName(c) + " is required")
		}
		return nil
	}
	if !s.accepts(c.Value) {
		switch s.Kind {
		case Number:
			return refusal(d.attrName(c) + " must be " + s.numberText() + ": " + strconv.Quote(c.Value))
		case Choice:
			return refusal(d.attrName(c) + " must be one of " + joinChoices(s.Choices))
		case Text:
		}
	}
	return nil
}

func (d *Document) attrName(c Command) string {
	return "attribute " + strconv.Quote(c.Key) + " of " + d.attrWhere(c)
}

// numberText says what number a specification takes, for a refusal.
func (a AttrSpec) numberText() string {
	switch {
	case !a.Bounded:
		return "a number"
	case math.IsInf(a.Min, -1) && math.IsInf(a.Max, 1):
		return "a number"
	case math.IsInf(a.Min, -1):
		return "a number at most " + formatNumber(a.Max)
	case math.IsInf(a.Max, 1):
		return "a number at least " + formatNumber(a.Min)
	}
	return "a number from " + formatNumber(a.Min) + " to " + formatNumber(a.Max)
}

func formatNumber(x float64) string { return strconv.FormatFloat(x, 'g', -1, 64) }

// joinChoices lists choices for a refusal.
func joinChoices(choices []string) string {
	out := ""
	for i, c := range choices {
		if i > 0 {
			out += ", "
		}
		out += c
	}
	return out
}

// writeAttr sets, adds or removes the attribute in the element's chain
// and returns the log entry recording what was there, the text it names
// in the pool. An empty value removes. Refused, it changes nothing.
func (d *Document) writeAttr(ch *attrChain, c Command) (entry, error) {
	en := entry{cmd: logOf(c)}
	at, slot := d.attrFind(*ch, c.Key)
	if slot == noSlot && c.Value == "" {
		return en, nil
	}
	need := textRoomFor(c.Value)
	if slot == noSlot {
		if int(ch.n) == d.caps.AttrsPerElement {
			return en, refusal("attribute limit " + itoa(d.caps.AttrsPerElement) + " reached on " + d.attrWhere(c))
		}
		if !d.attrRoom(1) {
			return en, d.attrsFull(d.attrWhere(c))
		}
		need += textRoomFor(c.Key)
	}
	if !d.textRoom(need) {
		return en, d.textFull("attribute " + strconv.Quote(c.Key) + " of " + d.attrWhere(c))
	}
	if slot != noSlot {
		en.hadAttr, en.at = true, at
		en.cmd.Key, en.prev.Value = d.attrPool[slot].key, d.attrPool[slot].val
		if c.Value == "" {
			d.attrRemoveAt(ch, at)
			return en, nil
		}
		en.cmd.Value = d.textPut(c.Value)
		d.attrPool[slot].val = en.cmd.Value
		return en, nil
	}
	en.at = int(ch.n)
	en.cmd.Key, en.cmd.Value = d.textPut(c.Key), d.textPut(c.Value)
	d.attrPush(ch, en.cmd.Key, en.cmd.Value)
	return en, nil
}

// chainOf is the attributes of the element the entry touched.
func (d *Document) chainOf(en entry) *attrChain {
	if en.vertex != None {
		d.touchVertex(en.vertex)
		return &d.vertices[en.vertex].attrs
	}
	d.touchEdge(en.edge)
	return &d.edges[en.edge].attrs
}

// undoAttr puts an attribute back as the entry recorded it. Undone in
// order, the commands after it have given back the slot it took or
// freed, so the pool has room for it.
func (d *Document) undoAttr(en entry) {
	ch := d.chainOf(en)
	switch {
	case en.hadAttr && en.cmd.Value.n != 0:
		d.attrPool[d.attrAt(*ch, en.at)].val = en.prev.Value
	case en.hadAttr:
		if d.attrRoom(1) {
			d.attrInsertAt(ch, en.at, en.cmd.Key, en.prev.Value)
		}
	case en.cmd.Value.n != 0:
		d.attrRemoveAt(ch, en.at)
	}
}

// redoAttr applies the entry's command again without logging, with the
// text the log names. Redone in order, the slot it takes is free.
func (d *Document) redoAttr(en entry) {
	ch := d.chainOf(en)
	switch {
	case en.hadAttr && en.cmd.Value.n != 0:
		d.attrPool[d.attrAt(*ch, en.at)].val = en.cmd.Value
	case en.hadAttr:
		d.attrRemoveAt(ch, en.at)
	case en.cmd.Value.n != 0:
		if d.attrRoom(1) {
			d.attrInsertAt(ch, en.at, en.cmd.Key, en.cmd.Value)
		}
	}
}
