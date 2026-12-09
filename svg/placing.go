package svg

import gw "code.eitanity.com/graphedwright"

// placing outlines a vertex of the kind as it would be added at the
// point: the kind's shape, turned with the flow when it turns, at the
// size a new vertex of it takes, in a group of the class placing. A kind
// out of range draws nothing.
func (r *Renderer) placing(d *gw.Document, kind gw.KindIndex, at gw.Point) {
	kinds := d.Kinds()
	if kind < 0 || int(kind) >= kinds.VertexKinds() {
		return
	}
	shape := kinds.Vertex(kind).Shape()
	o := r.o
	o.Str(`<g class="placing" transform="translate(`)
	o.Point(at.X, at.Y)
	o.Str(`)">`)
	r.shape("ghost", kinds, shape, d.NewSize(kind), d.Flow() == gw.TopToBottom && kinds.ShapeOf(shape).Turns())
	o.Str(`</g>`)
}
