package svg

import (
	gw "code.eitanity.com/graphedwright"
)

// With Options.Symbols, the drawing is a graphics document a screen
// reader can walk, rather than one image: each vertex and edge is a
// graphics symbol named by its kind and label (symbol), and the overlay,
// which only repeats what is selected or under the pointer, is hidden
// from it.

// documentRole writes the root's role and names: one image named by
// the title, or with Symbols a graphics document named by it and
// described by the description, whose ID is the title's with -desc.
func documentRole(o *out, opts *Options) {
	if !opts.Symbols {
		o.Str(` role="img" aria-labelledby="`)
		o.Name(opts.IDPrefix)
		o.Str(`graphedwright-title"`)
		return
	}
	o.Str(` role="graphics-document" aria-labelledby="`)
	o.Name(opts.IDPrefix)
	o.Str(`graphedwright-title" aria-describedby="`)
	o.Name(opts.IDPrefix)
	o.Str(`graphedwright-title-desc"`)
}

// descOpen opens the description, with its ID when Symbols names it.
func descOpen(o *out, opts *Options) {
	if !opts.Symbols {
		o.Str(`<desc>`)
		return
	}
	o.Str(`<desc id="`)
	o.Name(opts.IDPrefix)
	o.Str(`graphedwright-title-desc">`)
}

// The words an element's name is made of, between its parts.
const (
	nameSep  = ": "
	nameFrom = ", from "
	nameTo   = " to "
)

// symbol writes, with Symbols, a vertex's or an edge's role and name,
// the other index None: the kind's title, then the label, if any, and
// for an edge the vertices it goes from and to, each by its label or
// else its kind's title. A label's line breaks are spaces.
func (r *Renderer) symbol(d *gw.Document, v gw.VertexIndex, e gw.EdgeIndex) {
	o := r.o
	o.Str(` role="graphics-symbol" aria-label="`)
	if v != gw.None {
		x := d.Vertex(v)
		o.Attr(d.Kinds().Vertex(x.Kind()).Title())
		r.nameLabel(r.vertexLabel(x))
	} else {
		x := d.Edge(e)
		o.Attr(d.Kinds().Edge(x.Kind()).Title())
		r.nameLabel(r.edgeLabel(x))
		o.Str(nameFrom)
		r.endName(d, x.From())
		o.Str(nameTo)
		r.endName(d, x.To())
	}
	o.Byte('"')
}

// nameLabel writes a label in a name, after its kind's title, unless it
// is empty.
func (r *Renderer) nameLabel(label []byte) {
	if len(label) > 0 {
		r.o.Str(nameSep)
		r.o.AttrBytes(label)
	}
}

// endName writes the name of an edge's end: its label, or its kind's
// title when it has none.
func (r *Renderer) endName(d *gw.Document, v gw.VertexIndex) {
	x := d.Vertex(v)
	if label := r.vertexLabel(x); len(label) > 0 {
		r.o.AttrBytes(label)
		return
	}
	r.o.Attr(d.Kinds().Vertex(x.Kind()).Title())
}

// overlayHidden hides the overlay from a screen reader, with Symbols.
func overlayHidden(o *out, opts *Options) {
	if opts.Symbols {
		o.Str(` aria-hidden="true"`)
	}
}
