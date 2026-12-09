package svg

import (
	"io"

	gw "code.eitanity.com/graphedwright"
)

// headRoom is how far past the stroke's end a head reaches: the widest
// head marker, the bar's.
const headRoom = 11

// The size a glyph is drawn at, in pixels: a vertex kind's shape scaled
// to fit it, an edge kind's stroke drawn across it at a unit a pixel.
const (
	GlyphW = 28
	GlyphH = 16
)

// Glyph writes a small drawing of a kind, for a palette item beside its
// title: a vertex kind's shape, its provided one or a built-in, scaled
// to fit GlyphW by GlyphH; an edge kind's stroke across it, dashed and
// with its tail and head as the kind's. It is an svg element of the
// class graphedwright-glyph, hidden from assistive technology, whose
// group is a vertex-glyph or an edge-glyph with the kind's class, and
// container or dashed as the kind is: classes of its own, so that a
// page's query for the drawing's svg, or its vertices and edges, finds
// none in a glyph; the shapes and markers within carry the drawing's
// own classes. The markers' IDs start
// with the prefix, which keeps them apart from every other glyph's and
// drawing's in the page. A kind out of range writes nothing.
func (r *Renderer) Glyph(kinds *gw.Kinds, k gw.KindIndex, edge bool, prefix string, w io.Writer) error {
	r.o.Reset(w)
	if edge && k >= 0 && int(k) < kinds.EdgeKinds() {
		r.edgeGlyph(kinds.Edge(k), int(k), prefix)
	} else if !edge && k >= 0 && int(k) < kinds.VertexKinds() {
		r.vertexGlyph(kinds, kinds.Vertex(k))
	}
	r.o.Flush()
	return r.o.Err()
}

// glyphOpen opens a glyph's svg element on the view box given.
func (r *Renderer) glyphOpen(x, y, w, h float64) {
	o := r.o
	o.Str(`<svg xmlns="http://www.w3.org/2000/svg" class="graphedwright-glyph" aria-hidden="true" focusable="false" width="`)
	o.Int(GlyphW)
	o.Str(`" height="`)
	o.Int(GlyphH)
	o.Str(`" viewBox="`)
	o.Point(x, y)
	o.Byte(' ')
	o.Point(w, h)
	o.Str(`">`)
}

// vertexGlyph writes a vertex kind's shape at its size, the view box
// around it with room for its stroke, so the glyph scales it to fit.
func (r *Renderer) vertexGlyph(kinds *gw.Kinds, v gw.VertexKindView) {
	s := v.Size()
	pad := float64(max(s.W, s.H) / 16)
	r.glyphOpen(float64(-s.W/2)-pad, float64(-s.H/2)-pad, s.W+float64(2*pad), s.H+float64(2*pad))
	o := r.o
	o.Str(`<g class="vertex-glyph `)
	r.kindClass(v.Name())
	if v.Container() {
		o.Str(" container")
	}
	if v.Dashed() {
		o.Str(" dashed")
	}
	o.Str(`">`)
	r.shape(shapeClass, kinds, v.Shape(), s, false)
	if sh := v.Shape(); sh == gw.Actor || sh == gw.DataStore {
		r.figure(sh, s, 0)
	}
	o.Str(`</g></svg>`)
}

// edgeGlyph writes an edge kind's stroke across the glyph, a unit a
// pixel, with its markers defined within it. A head drawn past the
// stroke's end, any but an open one, which ends at its tip, has its
// room left at the glyph's right.
func (r *Renderer) edgeGlyph(e gw.EdgeKindView, i int, prefix string) {
	r.glyphOpen(0, -GlyphH/2, GlyphW, GlyphH)
	o := r.o
	o.Str(`<defs>`)
	r.tailMarker(i, e, prefix)
	r.arrowMarker(i, e, prefix)
	o.Str(`</defs><g class="edge-glyph `)
	r.kindClass(e.Name())
	if e.Dashed() {
		o.Str(" dashed")
	}
	end := GlyphW - 2
	if e.Arrow() && e.Head() != gw.OpenHead {
		end -= headRoom
	}
	o.Str(`"><path d="M 2 0 L `)
	o.Int(end)
	o.Str(` 0" stroke-width="1.5"`)
	r.markers(e, gw.KindIndex(i), prefix) //nolint:gosec // an edge kind's index
	o.Str(`/></g></svg>`)
}
