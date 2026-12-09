package doc

import (
	"io"
	"strconv"

	gw "code.eitanity.com/graphedwright"
)

// Encode writes the document's live content as JSON under the schema
// name, in index order, so that the same document gives the same text.
// It writes no host data: EncodeWith does.
func Encode(d *gw.Document, schema string, w io.Writer) error {
	return EncodeWith(d, schema, Options{}, w)
}

// EncodeWith is Encode that also writes the host's data through the
// options' Codec, when they give one: a "data" member on each element
// the codec has data for, and on the document. An Encode that writes
// more than DataBytes, or other than one well-formed JSON value, fails
// the encode, naming the element. The text is as deterministic as what
// the codec writes.
func EncodeWith(d *gw.Document, schema string, opts Options, w io.Writer) error {
	e := &encoder{w: w, buf: make([]byte, 0, 4096), codec: opts.Codec, limit: opts.dataBytes()}
	e.str(`{"schema":`)
	e.quote(schema)
	if d.Flow() != gw.LeftToRight {
		e.field("flow")
		e.quote(d.Flow().String())
	}
	e.str(`,"vertices":[`)
	first := true
	for i := range d.VertexSlots() {
		if v := d.Vertex(gw.VertexIndex(i)); v.Live() { //nolint:gosec // bounded by the capacity
			if !first {
				e.byte(',')
			}
			first = false
			e.vertex(d, v)
		}
	}
	e.str(`],"edges":[`)
	first = true
	for i := range d.EdgeSlots() {
		if ed := d.Edge(gw.EdgeIndex(i)); ed.Live() { //nolint:gosec // bounded by the capacity
			if !first {
				e.byte(',')
			}
			first = false
			e.edge(d, ed)
		}
	}
	e.str(`],"view":{"x":`)
	e.num(d.View().X)
	e.str(`,"y":`)
	e.num(d.View().Y)
	e.str(`,"w":`)
	e.num(d.View().W)
	e.str(`,"h":`)
	e.num(d.View().H)
	e.byte('}')
	e.data(d, "", "document")
	e.str("}\n")
	return e.flush()
}

// encoder buffers the text and writes it through.
type encoder struct {
	w     io.Writer
	buf   []byte
	err   error
	codec Codec   // the host's data, or nil
	limit int     // the longest data
	out   *capped // what the codec writes, once it is called
}

func (e *encoder) flush() error {
	if e.err == nil && len(e.buf) > 0 {
		_, e.err = e.w.Write(e.buf)
	}
	e.buf = e.buf[:0]
	return e.err
}

func (e *encoder) byte(c byte) {
	if len(e.buf) == cap(e.buf) {
		_ = e.flush() // discarded: kept in e.err and returned by Encode
	}
	e.buf = append(e.buf, c)
}

func (e *encoder) str(s string) {
	for i := 0; i < len(s); i++ {
		e.byte(s[i])
	}
}

// quote writes a JSON string.
func (e *encoder) quote(s string) {
	e.byte('"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			e.str(`\"`)
		case c == '\\':
			e.str(`\\`)
		case c == '\n':
			e.str(`\n`)
		case c == '\r':
			e.str(`\r`)
		case c == '\t':
			e.str(`\t`)
		case c < 0x20:
			e.str(`\u00`)
			e.byte("0123456789abcdef"[c>>4])
			e.byte("0123456789abcdef"[c&0xf])
		default:
			e.byte(c)
		}
	}
	e.byte('"')
}

// num writes a number in the shortest form that reads back the same.
func (e *encoder) num(x float64) {
	var tmp [32]byte
	for _, c := range strconv.AppendFloat(tmp[:0], x, 'g', -1, 64) {
		e.byte(c)
	}
}

func (e *encoder) field(name string) {
	e.byte(',')
	e.quote(name)
	e.byte(':')
}

func (e *encoder) vertex(d *gw.Document, v gw.VertexView) {
	e.str(`{"id":`)
	e.quote(string(v.ID()))
	e.field("kind")
	e.quote(d.Kinds().Vertex(v.Kind()).Name())
	if v.Label() != "" {
		e.field("label")
		e.quote(v.Label())
	}
	e.field("x")
	e.num(v.Pos().X)
	e.field("y")
	e.num(v.Pos().Y)
	// A container's size is its own, which its fit grows from, and so
	// is a vertex's with compartments or ports of its own; the size it
	// is drawn at follows from what it holds.
	size, kind := v.Size(), d.Kinds().Vertex(v.Kind())
	own := v.Ports().Rest(kind.Ports().Len())
	if kind.Container() || kind.Compartments().Len() > 0 || own.Len() > 0 {
		size = v.Min()
	}
	if size != d.NewSize(v.Kind()) && size != (gw.Size{}) {
		e.field("w")
		e.num(size.W)
		e.field("h")
		e.num(size.H)
	}
	if v.Placed() {
		e.str(`,"placed":true`)
	}
	if v.Folded() {
		e.str(`,"folded":true`)
	}
	if r := v.Room(); r != (gw.Point{}) {
		e.field("room_x")
		e.num(r.X)
		e.field("room_y")
		e.num(r.Y)
	}
	if v.Parent() != gw.None {
		e.field("parent")
		e.quote(string(d.Vertex(v.Parent()).ID()))
	}
	e.attrs(v.Attrs())
	e.ports(own)
	e.data(d, v.ID(), "vertex "+strconv.Quote(string(v.ID())))
	e.byte('}')
}

// ports writes a vertex's own ports, when it has any.
func (e *encoder) ports(ports gw.PortList) {
	if ports.Len() == 0 {
		return
	}
	e.str(`,"ports":[`)
	// bound: the vertex's own ports
	for i := range ports.Len() {
		p := ports.At(i)
		if i > 0 {
			e.byte(',')
		}
		e.str(`{"name":`)
		e.quote(p.Name)
		e.field("side")
		e.quote(sideName(p.Side))
		if p.Max > 0 {
			e.field("max")
			e.num(float64(p.Max))
		}
		e.byte('}')
	}
	e.byte(']')
}

func (e *encoder) edge(d *gw.Document, ed gw.EdgeView) {
	e.str(`{"id":`)
	e.quote(string(ed.ID()))
	e.field("kind")
	e.quote(d.Kinds().Edge(ed.Kind()).Name())
	e.field("from")
	e.quote(string(d.Vertex(ed.From()).ID()))
	e.field("to")
	e.quote(string(d.Vertex(ed.To()).ID()))
	if ed.FromPort() != gw.None {
		e.field("from_port")
		e.quote(d.Vertex(ed.From()).Ports().At(int(ed.FromPort())).Name)
	}
	if ed.ToPort() != gw.None {
		e.field("to_port")
		e.quote(d.Vertex(ed.To()).Ports().At(int(ed.ToPort())).Name)
	}
	if ed.Label() != "" {
		e.field("label")
		e.quote(ed.Label())
	}
	if ed.Weight() != 0 {
		e.field("weight")
		e.num(ed.Weight())
	}
	if ed.Bends().Len() > 0 {
		e.field("bends")
		e.byte('[')
		for i := range ed.Bends().Len() {
			p := ed.Bends().At(i)
			if i > 0 {
				e.byte(',')
			}
			e.byte('[')
			e.num(p.X)
			e.byte(',')
			e.num(p.Y)
			e.byte(']')
		}
		e.byte(']')
	}
	if ed.LabelAt() != 0 {
		e.field("label_at")
		e.num(ed.LabelAt())
	}
	e.attrs(ed.Attrs())
	e.data(d, ed.ID(), "edge "+strconv.Quote(string(ed.ID())))
	e.byte('}')
}

func (e *encoder) attrs(attrs gw.AttrList) {
	if attrs.Len() == 0 {
		return
	}
	e.str(`,"attrs":{`)
	// bound: the element's attributes
	for i := range attrs.Len() {
		a := attrs.At(i)
		if i > 0 {
			e.byte(',')
		}
		e.quote(a.Key)
		e.byte(':')
		e.quote(a.Value)
	}
	e.byte('}')
}
