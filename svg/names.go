package svg

import (
	"math"

	gw "code.eitanity.com/graphedwright"
)

// A provided shape that has its label below (gw.LabelBelow) draws its
// name outside its box: under it, or top to bottom beside it
// (gw.Document.LabelBeside), with its annotation under the name. The
// boxes those texts take, at the default character width and font size,
// from the positions the renderer draws them at: a press on the name
// hits the shape (hitName), and the placer keeps the edges' texts off
// both (PlaceLabelsWith).

// nameLine is the height of the box of one line of such a text: the
// font's size and its descent.
const nameLine = defaultFontSize + 4

// nameAt is where the name of vertex i, a provided shape's that has it
// below, is drawn: the x it is anchored at, in the middle below the
// shape and at the start beside it; its first line's baseline; and
// whether it is beside. noted is whether the vertex is drawn with an
// annotation, which a name beside its shape moves up for. ok is false
// for any other vertex.
func nameAt(d *gw.Document, i gw.VertexIndex, noted bool) (x, y float64, beside, ok bool) {
	v := d.Vertex(i)
	kind := d.Kinds().Vertex(v.Kind())
	if !v.Live() || kind.Shape() < gw.Provided || !labelBelow(d, v) || kind.Container() || d.ShowsCompartments(i) {
		return 0, 0, false, false
	}
	if !d.LabelBeside(i) {
		return v.Pos().X, v.Pos().Y + float64(v.Size().H/2) + belowGap, false, true
	}
	y = v.Pos().Y + 4 - float64(gw.MoreLines(d.VertexLabelLines(i))/2)
	if noted {
		y -= 6
	}
	if kind.Keyword() != "" {
		y += defaultFontSize/2 + 1
	}
	return v.Pos().X + float64(v.Size().W/2) + gw.LabelBesideGap, y, true, true
}

// nameBox is the box the name of vertex i takes as drawn outside its
// shape, with its keyword's line where that is over a name beside the
// shape; ok is false for a vertex whose name is in its shape, and one
// with neither.
func nameBox(d *gw.Document, i gw.VertexIndex, noted bool) (gw.Viewport, bool) {
	x, y, beside, ok := nameAt(d, i, noted)
	runes := d.VertexLabelRunes(i)
	keyword := runeCount(d.Kinds().Vertex(d.Vertex(i).Kind()).Keyword())
	if !ok || runes == 0 && (keyword == 0 || !beside) {
		return gw.Viewport{}, false
	}
	b := gw.Viewport{X: x, Y: y - defaultFontSize, W: float64(float64(runes) * defaultCharWidth), H: nameLine + gw.MoreLines(d.VertexLabelLines(i))}
	if !beside {
		b.X -= float64(b.W / 2)
		return b, true
	}
	if keyword > 0 {
		b.Y, b.H = b.Y-defaultFontSize-2, b.H+defaultFontSize+2
		b.W = math.Max(b.W, float64(float64(keyword)*defaultCharWidth))
	}
	return b, true
}

// vertexNoteBox is the box the annotation text of vertex i takes under
// its name outside its shape, on one line; ok is false for a vertex
// whose name is in its shape, where its annotation is too, and for no
// text.
func vertexNoteBox(d *gw.Document, i gw.VertexIndex, text string) (gw.Viewport, bool) {
	x, y, beside, ok := nameAt(d, i, text != "")
	if !ok || text == "" {
		return gw.Viewport{}, false
	}
	w := float64(float64(runeCount(text)) * defaultCharWidth)
	b := gw.Viewport{X: x, Y: y + gw.MoreLines(d.VertexLabelLines(i)), W: w, H: nameLine}
	if !beside {
		b.X -= float64(w / 2)
	}
	return b, true
}

// NoteRunes puts in dst how many characters each of the vertices'
// annotations has, by index, as a layout takes them to keep room for
// one drawn beside its vertex (layout.Options.VertexNotes), and returns
// it: dst itself where it has the room, so that a host that lays out
// again and again keeps one.
func NoteRunes(dst []int, notes []Annotation) []int {
	dst = dst[:0]
	for i := range notes {
		dst = append(dst, runeCount(notes[i].Text))
	}
	return dst
}

// hitName names the vertex drawn last whose name, outside its shape,
// holds the point.
func hitName(d *gw.Document, p gw.Point) (Hit, bool) {
	for i := d.VertexSlots() - 1; i >= 0; i-- {
		v := gw.VertexIndex(i) //nolint:gosec // bounded by the capacity
		if !drawnVertex(d, v) {
			continue
		}
		if b, ok := nameBox(d, v, false); ok && p.X >= b.X && p.X <= b.X+b.W && p.Y >= b.Y && p.Y <= b.Y+b.H {
			return Hit{Kind: VertexHit, Vertex: v, Port: gw.None, Edge: gw.None}, true
		}
	}
	return Hit{}, false
}

// edgeNoteBox is the box the annotation text of an edge takes, drawn
// with its label at mid on its way w: left to right under the stroke,
// or over it on the side its label is under; top to bottom on the other
// side of the stroke from the label.
func edgeNoteBox(w *way, mid gw.Point, text string) gw.Viewport {
	wide := float64(float64(runeCount(text)) * defaultCharWidth)
	side := w.side()
	if w.f.down {
		b := gw.Viewport{X: mid.X - defaultStroke/2 - 4 - wide, Y: mid.Y + defaultFontSize/3 - defaultFontSize, W: wide, H: nameLine}
		if side < 0 {
			b.X = mid.X + defaultStroke/2 + 4
		}
		return b
	}
	b := gw.Viewport{X: mid.X - float64(wide/2), Y: mid.Y + defaultStroke/2, W: wide, H: nameLine}
	if side < 0 {
		b.Y = mid.Y - defaultStroke/2 - 4 - defaultFontSize
	}
	return b
}
