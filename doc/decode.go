// Package doc reads and writes a document as JSON: a hand-written
// encoder, and a bounded decoder that never recurses, refuses unknown
// keys with their path, and checks every size against the capacities
// before it allocates. The schema is named, not embedded; the host
// supplies the schemas it has.
package doc

import (
	"errors"
	"math"
	"strconv"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/layout"
)

// Named is a compiled schema the host supplies under a name. Every
// document decoded with it shares its Kinds.
type Named struct {
	Name  string
	Kinds *gw.Kinds
}

// Options shape a decode: the schemas known, the capacities of the
// document made, whether to lay out a document whose vertices lack
// positions (on by default; NoLayout turns it off) and the layouter to
// do it with, and the Codec that reads the host's data, with the longest
// "data" member it takes. A document with "data" and no codec is
// refused. EncodeWith takes the Codec and DataBytes too.
type Options struct {
	Schemas   []Named
	Caps      gw.Caps // the document's; DecodeInto reads into one that has its own
	NoLayout  bool
	Layouter  *layout.Layouter // made for at least the document's capacities, or nil to make one for it
	Codec     Codec
	DataBytes int // DefaultDataBytes if 0; at most MaxInput
}

// Decode reads a document. The text is refused beyond MaxInput before
// anything is parsed; every element goes through Apply, so the
// schema's rules and the capacities hold for a decoded document as for
// an edited one. The commands that built it are not in its undo log.
func Decode(data []byte, opts Options) (*gw.Document, error) {
	d, _, err := DecodeNamed(data, opts)
	return d, err
}

// DecodeNamed is Decode that also returns the name of the document's
// schema, which a host needs to encode it again.
func DecodeNamed(data []byte, opts Options) (*gw.Document, string, error) {
	dec, err := decode(data, opts, nil)
	if err != nil {
		return nil, "", err
	}
	return dec.d, dec.name, nil
}

// DecodeInto reads a document into d, which it empties first
// (gw.Document.Reset) and returns the name of the document's schema:
// a host that shows one document after another reads each into the
// room it already holds, and nothing is allocated for the capacities.
// They are d's, and opts.Caps is not read. A document that does not fit
// them (more vertices or edges, more attributes on an element or ports
// on a vertex, more bend points than the edges have room for, or a text
// longer than d's LabelBytes) is refused before d is touched, and d is
// left as it was; so is d while it is locked, and for a schema with more
// vertex kinds than d was made with. A document refused for anything
// else, which one Encode wrote never is, leaves d empty. To lay out a
// document without positions it takes opts.Layouter, which it makes
// when nil, as Decode does.
func DecodeInto(d *gw.Document, data []byte, opts Options) (string, error) {
	if d == nil {
		return "", errNoDocument
	}
	if err := checkSize(data); err != nil {
		return "", err
	}
	if d.Locked() {
		return "", gw.ErrLocked
	}
	if err := fits(data, d.Caps()); err != nil {
		return "", err
	}
	dec, err := decode(data, opts, d)
	if err != nil {
		if dec.d != nil {
			// Refused after d was emptied: what was read of it goes too.
			_ = d.Reset(d.Kinds()) // discarded: d took these kinds a moment ago, and nothing has locked it since
		}
		return "", err
	}
	return dec.name, nil
}

// errNoDocument refuses DecodeInto without a document to read into.
var errNoDocument = errors.New("no document to read into")

// checkSize refuses text beyond MaxInput, before anything is parsed.
func checkSize(data []byte) error {
	if len(data) > MaxInput {
		return errors.New("document of " + strconv.Itoa(len(data)) + " bytes exceeds the limit of " + strconv.Itoa(MaxInput))
	}
	return nil
}

// decode reads a document, into the one given or, for nil, a new one,
// and returns the decoder, whose d is the document once the schema is
// read, refused or not.
func decode(data []byte, opts Options, into *gw.Document) (*decoder, error) {
	dec := &decoder{opts: opts, into: into}
	if err := checkSize(data); err != nil {
		return dec, err
	}
	caps := opts.Caps
	if into != nil {
		caps = into.Caps()
	}
	if caps.LabelBytes == 0 {
		caps.LabelBytes = gw.DefaultCaps().LabelBytes
	}
	dec.s = &scanner{data: data, path: make([]byte, 0, 64), maxS: caps.LabelBytes}
	if err := dec.root(); err != nil {
		return dec, err
	}
	if dec.d == nil {
		return dec, errors.New("document has no schema")
	}
	if dec.unplaced && !opts.NoLayout {
		l := opts.Layouter
		if l == nil {
			l = layout.New(dec.d.Caps())
		}
		if _, err := l.Run(dec.d, layout.Options{}); err != nil {
			return dec, err
		}
	}
	dec.d.ClearUndo()
	return dec, dec.handOver()
}

// decoder holds the document being built and what the root has seen.
type decoder struct {
	s        *scanner
	opts     Options
	into     *gw.Document // the document to read into, or nil to make one
	d        *gw.Document
	name     string // the schema's
	unplaced bool
	seen     uint8 // bits for the root keys, each allowed once
	parents  []parentOf
	spans    []span // the "data" members read, for the codec
}

// parentOf is a vertex's container, named before every vertex is read,
// and the path to report it at.
type parentOf struct {
	v    gw.VertexIndex
	id   string
	path string
}

// dataKey is the member that holds the host's data.
const dataKey = "data"

// Root keys, as bits in seen.
const (
	sawSchema uint8 = 1 << iota
	sawVertices
	sawEdges
	sawView
	sawFlow
	sawData
)

// root reads the top-level object. The schema must come before the
// vertices and edges, since they are validated against it.
func (dec *decoder) root() error {
	s := dec.s
	s.push("document")
	if err := s.open('{'); err != nil {
		return err
	}
	for s.peek() != '}' {
		k, err := s.key()
		if err != nil {
			return err
		}
		if err := dec.rootKey(k); err != nil {
			return err
		}
		more, err := s.more('}')
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}
	s.close()
	if s.peek() != 0 {
		return s.errorf("text after the document")
	}
	return nil
}

func (dec *decoder) rootKey(k string) error {
	s := dec.s
	switch k {
	case "schema":
		if dec.seen&sawSchema != 0 {
			return s.errorf(`"schema" given twice`)
		}
		dec.seen |= sawSchema
		return dec.schema()
	case "vertices":
		if dec.seen&sawVertices != 0 {
			return s.errorf(`"vertices" given twice`)
		}
		dec.seen |= sawVertices
		if err := dec.vertices(); err != nil {
			return err
		}
		return dec.resolveParents()
	case "edges":
		if dec.seen&sawEdges != 0 {
			return s.errorf(`"edges" given twice`)
		}
		dec.seen |= sawEdges
		return dec.edges()
	case "view":
		if dec.seen&sawView != 0 {
			return s.errorf(`"view" given twice`)
		}
		dec.seen |= sawView
		return dec.view()
	case "flow":
		if dec.seen&sawFlow != 0 {
			return s.errorf(`"flow" given twice`)
		}
		dec.seen |= sawFlow
		return dec.flow()
	case dataKey:
		if dec.seen&sawData != 0 {
			return s.errorf(`"data" given twice`)
		}
		dec.seen |= sawData
		return dec.rootData()
	}
	return s.errorf("unknown key " + strconv.Quote(k))
}

// rootData reads the document's own "data".
func (dec *decoder) rootData() error {
	s := dec.s
	s.push(".data")
	sp, err := dec.data()
	if err != nil {
		return err
	}
	s.pop(len(".data"))
	dec.keep(sp, gw.None, gw.None)
	return nil
}

// schema reads the schema's name and makes the document.
func (dec *decoder) schema() error {
	s := dec.s
	s.push(".schema")
	defer s.pop(len(".schema"))
	name, err := s.str()
	if err != nil {
		return err
	}
	for _, n := range dec.opts.Schemas {
		if n.Name == name {
			d, err := dec.made(n.Kinds)
			if err != nil {
				return s.errorf(err.Error())
			}
			dec.d, dec.name = d, name
			return nil
		}
	}
	return s.errorf("schema " + strconv.Quote(name) + " not supplied")
}

// made is the document read into, emptied for the kinds, or a new one
// of them.
func (dec *decoder) made(k *gw.Kinds) (*gw.Document, error) {
	if dec.into == nil {
		return gw.New(k, dec.opts.Caps)
	}
	if err := dec.into.Reset(k); err != nil {
		return nil, err
	}
	return dec.into, nil
}

// need refuses vertices or edges before the schema.
func (dec *decoder) need() error {
	if dec.d == nil {
		return dec.s.errorf(`"schema" must come first`)
	}
	return nil
}

// vertices reads the vertex array.
func (dec *decoder) vertices() error {
	if err := dec.need(); err != nil {
		return err
	}
	s := dec.s
	s.push(".vertices")
	defer s.pop(len(".vertices"))
	if err := s.open('['); err != nil {
		return err
	}
	for i := 0; s.peek() != ']'; i++ {
		seg := "[" + strconv.Itoa(i) + "]"
		s.push(seg)
		if err := dec.vertex(); err != nil {
			return err
		}
		s.pop(len(seg))
		more, err := s.more(']')
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}
	s.close()
	return nil
}

// vertexFields gathers one vertex object before it is applied.
type vertexFields struct {
	cmd       gw.Command
	hasPos    bool
	placed    bool
	folded    bool
	room      gw.Point
	hasRoom   bool
	parent    string
	hasParent bool
	ports     []gw.Port
	data      span
	hasData   bool
}

// vertex reads one vertex object and applies it.
func (dec *decoder) vertex() error {
	s := dec.s
	if err := s.open('{'); err != nil {
		return err
	}
	f := vertexFields{cmd: gw.Command{Op: gw.AddVertex, Kind: gw.None}}
	var attrs []gw.Attr
	for s.peek() != '}' {
		k, err := s.key()
		if err != nil {
			return err
		}
		s.push("." + k)
		if attrs, err = dec.vertexKey(k, &f, attrs); err != nil {
			return err
		}
		s.pop(len(k) + 1)
		more, err := s.more('}')
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}
	s.close()
	return dec.applyVertex(&f, attrs)
}

// applyVertex adds the gathered vertex, places it and sets its
// attributes.
func (dec *decoder) applyVertex(f *vertexFields, attrs []gw.Attr) error {
	s := dec.s
	if f.cmd.Kind == gw.None {
		return s.errorf(`"kind" missing`)
	}
	ch, err := dec.d.Apply(f.cmd)
	if err != nil {
		return s.errorf(err.Error())
	}
	v := ch.Vertices[0]
	if f.hasParent {
		dec.parents = append(dec.parents, parentOf{v: v, id: f.parent, path: string(s.path)})
	}
	if f.hasPos {
		dec.d.Place(v, f.cmd.Pos, f.placed)
	} else {
		dec.unplaced = true
	}
	for _, a := range attrs {
		if _, err := dec.d.Apply(gw.Command{Op: gw.SetAttr, Vertex: v, Key: a.Key, Value: a.Value}); err != nil {
			return s.errorf(err.Error())
		}
	}
	for _, p := range f.ports {
		if _, err := dec.d.Apply(gw.Command{Op: gw.AddPort, Vertex: v, Port: p}); err != nil {
			return s.errorf(err.Error())
		}
	}
	if f.folded {
		if _, err := dec.d.Apply(gw.Command{Op: gw.Fold, Vertex: v}); err != nil {
			return s.errorf(err.Error())
		}
	}
	if f.hasRoom && !dec.d.SetRoom(v, f.room) {
		return s.errorf("room_x and room_y are for a container, each within ±1e9")
	}
	if f.hasData {
		dec.keep(f.data, v, gw.None)
	}
	return nil
}

// vertexKey reads one key of a vertex object.
func (dec *decoder) vertexKey(k string, f *vertexFields, attrs []gw.Attr) ([]gw.Attr, error) {
	s := dec.s
	var err error
	switch k {
	case "id":
		var id string
		id, err = s.str()
		f.cmd.ID = gw.ID(id)
	case "kind":
		f.cmd.Kind, err = dec.vertexKind()
	case "label":
		f.cmd.Text, err = s.str()
	case "x":
		f.cmd.Pos.X, err = s.num()
		f.hasPos = true
	case "y":
		f.cmd.Pos.Y, err = s.num()
		f.hasPos = true
	case "w":
		f.cmd.Size.W, err = s.num()
	case "h":
		f.cmd.Size.H, err = s.num()
	case "placed":
		f.placed, err = s.boolean()
	case "folded":
		f.folded, err = s.boolean()
	case "room_x":
		f.room.X, err = s.num()
		f.hasRoom = true
	case "room_y":
		f.room.Y, err = s.num()
		f.hasRoom = true
	case "parent":
		f.parent, err = s.str()
		f.hasParent = true
	case "attrs":
		return dec.attrs(attrs)
	case "ports":
		f.ports, err = dec.ports()
	case dataKey:
		if f.hasData {
			return attrs, s.errorf(`"data" given twice`)
		}
		f.data, err = dec.data()
		f.hasData = true
	default:
		err = s.errorf("unknown key " + strconv.Quote(k))
	}
	return attrs, err
}

// ports reads a vertex's own ports, an array of {name, side, max}, no
// more than a vertex holds.
func (dec *decoder) ports() ([]gw.Port, error) {
	s := dec.s
	if err := s.open('['); err != nil {
		return nil, err
	}
	var ports []gw.Port
	for s.peek() != ']' {
		if len(ports) == dec.d.Caps().PortsPerVertex {
			return nil, s.errorf("ports exceed the limit of " + strconv.Itoa(dec.d.Caps().PortsPerVertex))
		}
		p, err := dec.port1()
		if err != nil {
			return nil, err
		}
		ports = append(ports, p)
		more, err := s.more(']')
		if err != nil {
			return nil, err
		}
		if !more {
			break
		}
	}
	s.close()
	return ports, nil
}

// port1 reads one port object.
func (dec *decoder) port1() (gw.Port, error) {
	s := dec.s
	var p gw.Port
	if err := s.open('{'); err != nil {
		return p, err
	}
	for s.peek() != '}' {
		k, err := s.key()
		if err != nil {
			return p, err
		}
		switch k {
		case "name":
			p.Name, err = s.str()
		case "side":
			var side string
			if side, err = s.str(); err == nil {
				p.Side, err = sideNamed(s, side)
			}
		case "max":
			p.Max, err = portMax(s)
		default:
			err = s.errorf("unknown key " + strconv.Quote(k))
		}
		if err != nil {
			return p, err
		}
		more, err := s.more('}')
		if err != nil {
			return p, err
		}
		if !more {
			break
		}
	}
	s.close()
	return p, nil
}

// portMax reads a port's max: a whole number from 0 to 2^30, checked
// before it is made an int.
func portMax(s *scanner) (int, error) {
	n, err := s.num()
	if err != nil {
		return 0, err
	}
	if n < 0 || n > 1<<30 || n != math.Trunc(n) {
		return 0, s.errorf("port max must be a whole number, not negative")
	}
	return int(n), nil
}

// sideName is a side as the format names it.
func sideName(side gw.Side) string {
	return [...]string{gw.Left: "left", gw.Right: "right", gw.Top: "top", gw.Bottom: "bottom"}[side]
}

// sideNamed is the side with the name.
func sideNamed(s *scanner, name string) (gw.Side, error) {
	for _, side := range [...]gw.Side{gw.Left, gw.Right, gw.Top, gw.Bottom} {
		if sideName(side) == name {
			return side, nil
		}
	}
	return 0, s.errorf("side " + strconv.Quote(name) + " is not left, right, top or bottom")
}

// resolveParents puts each vertex that names a container in it, once
// every vertex is read, so that a container may come after what it
// holds.
func (dec *decoder) resolveParents() error {
	for _, p := range dec.parents {
		c := dec.d.VertexByID(gw.ID(p.id))
		if c == gw.None {
			return errors.New(p.path + ".parent: unknown vertex " + strconv.Quote(p.id))
		}
		if _, err := dec.d.Apply(gw.Command{Op: gw.SetParent, Vertex: p.v, To: c}); err != nil {
			return errors.New(p.path + ": " + err.Error())
		}
	}
	return nil
}

// vertexKind reads a vertex kind by name.
func (dec *decoder) vertexKind() (gw.KindIndex, error) {
	name, err := dec.s.str()
	if err != nil {
		return gw.None, err
	}
	if k := dec.d.Kinds().VertexNamed(name); k != gw.None {
		return k, nil
	}
	return gw.None, dec.s.errorf("unknown vertex kind " + strconv.Quote(name))
}

// attrs reads an object of string values into the list, bounded by the
// capacity, the limit refused by Apply when exceeded.
func (dec *decoder) attrs(attrs []gw.Attr) ([]gw.Attr, error) {
	s := dec.s
	if err := s.open('{'); err != nil {
		return attrs, err
	}
	for s.peek() != '}' {
		k, err := s.key()
		if err != nil {
			return attrs, err
		}
		v, err := s.str()
		if err != nil {
			return attrs, err
		}
		if len(attrs) >= dec.d.Caps().AttrsPerElement {
			return attrs, s.errorf("more than " + strconv.Itoa(dec.d.Caps().AttrsPerElement) + " attributes")
		}
		attrs = append(attrs, gw.Attr{Key: k, Value: v})
		more, err := s.more('}')
		if err != nil {
			return attrs, err
		}
		if !more {
			break
		}
	}
	s.close()
	return attrs, nil
}

// edges reads the edge array.
func (dec *decoder) edges() error {
	if err := dec.need(); err != nil {
		return err
	}
	s := dec.s
	s.push(".edges")
	defer s.pop(len(".edges"))
	if err := s.open('['); err != nil {
		return err
	}
	for i := 0; s.peek() != ']'; i++ {
		seg := "[" + strconv.Itoa(i) + "]"
		s.push(seg)
		if err := dec.edge(); err != nil {
			return err
		}
		s.pop(len(seg))
		more, err := s.more(']')
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}
	s.close()
	return nil
}

// edgeFields gathers one edge object; the ports are resolved once the
// ends are known.
type edgeFields struct {
	cmd              gw.Command
	fromPort, toPort string
	hasFromP, hasToP bool
	hasFrom, hasTo   bool
	hasKind          bool
	fromName, toName string
	kindName         string
	bends            []gw.Point
	labelAt          float64 // 0 for none
	data             span
	hasData          bool
}

// edge reads one edge object and applies it.
func (dec *decoder) edge() error {
	s := dec.s
	if err := s.open('{'); err != nil {
		return err
	}
	f := edgeFields{cmd: gw.Command{Op: gw.AddEdge, Vertex: gw.None, FromPort: gw.None, ToPort: gw.None}}
	var attrs []gw.Attr
	for s.peek() != '}' {
		k, err := s.key()
		if err != nil {
			return err
		}
		s.push("." + k)
		if attrs, err = dec.edgeKey(k, &f, attrs); err != nil {
			return err
		}
		s.pop(len(k) + 1)
		more, err := s.more('}')
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}
	s.close()
	if err := dec.resolveEdge(&f); err != nil {
		return err
	}
	ch, err := dec.d.Apply(f.cmd)
	if err != nil {
		return s.errorf(err.Error())
	}
	for _, a := range attrs {
		if _, err := dec.d.Apply(gw.Command{Op: gw.SetAttr, Vertex: gw.None, Edge: ch.Edges[0], Key: a.Key, Value: a.Value}); err != nil {
			return s.errorf(err.Error())
		}
	}
	if len(f.bends) > 0 && !dec.d.SetBends(ch.Edges[0], f.bends) {
		return s.errorf("bends exceed the room left for them")
	}
	if f.labelAt != 0 && !dec.d.SetLabelAt(ch.Edges[0], f.labelAt) {
		return s.errorf("label_at must be strictly between -1 and 1, and not 0")
	}
	if f.hasData {
		dec.keep(f.data, gw.None, ch.Edges[0])
	}
	return nil
}

// edgeKey reads one key of an edge object.
func (dec *decoder) edgeKey(k string, f *edgeFields, attrs []gw.Attr) ([]gw.Attr, error) {
	s := dec.s
	var err error
	switch k {
	case "id":
		var id string
		id, err = s.str()
		f.cmd.ID = gw.ID(id)
	case "kind":
		f.kindName, err = s.str()
		f.hasKind = true
	case "from":
		f.fromName, err = s.str()
		f.hasFrom = true
	case "to":
		f.toName, err = s.str()
		f.hasTo = true
	case "from_port":
		f.fromPort, err = s.str()
		f.hasFromP = true
	case "to_port":
		f.toPort, err = s.str()
		f.hasToP = true
	case "label":
		f.cmd.Text, err = s.str()
	case "weight":
		f.cmd.Weight, err = s.num()
	case "bends":
		f.bends, err = dec.bends()
	case "label_at":
		f.labelAt, err = s.num()
	case "attrs":
		return dec.attrs(attrs)
	case dataKey:
		if f.hasData {
			return attrs, s.errorf(`"data" given twice`)
		}
		f.data, err = dec.data()
		f.hasData = true
	default:
		err = s.errorf("unknown key " + strconv.Quote(k))
	}
	return attrs, err
}

// bends reads an edge's bends, an array of [x, y] pairs, no more than
// the document's bend slab holds.
func (dec *decoder) bends() ([]gw.Point, error) {
	s := dec.s
	caps := dec.d.Caps()
	limit := caps.Edges * caps.BendsPerEdge
	if err := s.open('['); err != nil {
		return nil, err
	}
	var pts []gw.Point
	for s.peek() != ']' {
		if len(pts) == limit {
			return nil, s.errorf("bends exceed the limit of " + strconv.Itoa(limit))
		}
		var p gw.Point
		if err := s.open('['); err != nil {
			return nil, err
		}
		var err error
		if p.X, err = s.num(); err != nil {
			return nil, err
		}
		if err := s.expect(','); err != nil {
			return nil, err
		}
		if p.Y, err = s.num(); err != nil {
			return nil, err
		}
		if err := s.expect(']'); err != nil {
			return nil, err
		}
		pts = append(pts, p)
		more, err := s.more(']')
		if err != nil {
			return nil, err
		}
		if !more {
			break
		}
	}
	s.close()
	return pts, nil
}

// resolveEdge turns the names of an edge's kind, ends and ports into
// indices.
func (dec *decoder) resolveEdge(f *edgeFields) error {
	s := dec.s
	if !f.hasKind || !f.hasFrom || !f.hasTo {
		return s.errorf(`"kind", "from" and "to" are required`)
	}
	f.cmd.Kind = dec.d.Kinds().EdgeNamed(f.kindName)
	if f.cmd.Kind == gw.None {
		return s.errorf("unknown edge kind " + strconv.Quote(f.kindName))
	}
	f.cmd.From = dec.d.VertexByID(gw.ID(f.fromName))
	f.cmd.To = dec.d.VertexByID(gw.ID(f.toName))
	if f.cmd.From == gw.None {
		return s.errorf("unknown vertex " + strconv.Quote(f.fromName))
	}
	if f.cmd.To == gw.None {
		return s.errorf("unknown vertex " + strconv.Quote(f.toName))
	}
	var err error
	if f.hasFromP {
		if f.cmd.FromPort, err = dec.port(f.cmd.From, f.fromPort); err != nil {
			return err
		}
	}
	if f.hasToP {
		f.cmd.ToPort, err = dec.port(f.cmd.To, f.toPort)
	}
	return err
}

// port finds a port of a vertex by name.
func (dec *decoder) port(v gw.VertexIndex, name string) (gw.PortIndex, error) {
	for i := range dec.d.Vertex(v).Ports().Len() {
		p := dec.d.Vertex(v).Ports().At(i)
		if p.Name == name {
			return gw.PortIndex(i), nil //nolint:gosec // bounded by the ports per vertex
		}
	}
	return gw.None, dec.s.errorf("vertex " + strconv.Quote(string(dec.d.Vertex(v).ID())) + " has no port " + strconv.Quote(name))
}

// flow reads the direction the layers run in.
func (dec *decoder) flow() error {
	if err := dec.need(); err != nil {
		return err
	}
	s := dec.s
	s.push(".flow")
	defer s.pop(len(".flow"))
	name, err := s.str()
	if err != nil {
		return err
	}
	f, ok := gw.FlowNamed(name)
	if !ok {
		return s.errorf("unknown flow " + strconv.Quote(name))
	}
	dec.d.SetFlow(f)
	return nil
}

// viewRule is what is wrong with a viewport number, or "": a corner
// within gw.MaxCoord of the origin, a width and height not negative and
// at most gw.MaxCoord.
func viewRule(k string, v float64) string {
	if k == "w" || k == "h" {
		if !(v >= 0) || v > gw.MaxCoord {
			return k + " must not be negative and at most 1e9"
		}
		return ""
	}
	if !(v >= -gw.MaxCoord) || v > gw.MaxCoord {
		return k + " must be within 1e9 of the origin"
	}
	return ""
}

// view reads the viewport object.
func (dec *decoder) view() error {
	if err := dec.need(); err != nil {
		return err
	}
	s := dec.s
	s.push(".view")
	defer s.pop(len(".view"))
	if err := s.open('{'); err != nil {
		return err
	}
	var v gw.Viewport
	for s.peek() != '}' {
		k, err := s.key()
		if err != nil {
			return err
		}
		var dst *float64
		switch k {
		case "x":
			dst = &v.X
		case "y":
			dst = &v.Y
		case "w":
			dst = &v.W
		case "h":
			dst = &v.H
		default:
			return s.errorf("unknown key " + strconv.Quote(k))
		}
		if *dst, err = s.num(); err != nil {
			return err
		}
		if msg := viewRule(k, *dst); msg != "" {
			return s.errorf(msg)
		}
		more, err := s.more('}')
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}
	s.close()
	dec.d.SetView(v)
	return nil
}
