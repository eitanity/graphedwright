package graphedwright_test

import (
	"strconv"
	"testing"

	gw "code.eitanity.com/graphedwright"
)

// refitSchema has a class kind with compartments, a box without, a zone
// that holds anything, and a curved edge kind whose label shows an
// attribute, for which a container makes room.
func refitSchema() gw.Schema {
	return gw.Schema{
		VertexKinds: []gw.VertexKind{
			{
				Name: "class", Shape: gw.Rect, Size: gw.Size{W: 100, H: 40},
				Attrs:        []gw.AttrSpec{{Key: "fields"}, {Key: "methods"}, {Key: "note"}},
				Compartments: []string{"fields", "methods"}, MaxWidth: 200,
			},
			{Name: "box", Size: gw.Size{W: 40, H: 20}, Attrs: []gw.AttrSpec{{Key: "note"}}},
			{Name: "zone", Size: gw.Size{W: 100, H: 60}, Container: true, Attrs: []gw.AttrSpec{{Key: "note"}}},
		},
		EdgeKinds: []gw.EdgeKind{{Name: "uses", Route: gw.Curve, Attrs: []gw.AttrSpec{{Key: "k"}}, LabelFormat: "{label}{ |k}"}},
	}
}

// The kinds of refitSchema.
const (
	rClass gw.KindIndex = iota
	rBox
	rZone
)

// geometry is every vertex's position and size.
func geometry(d *gw.Document) []gw.Point {
	g := make([]gw.Point, 0, 2*d.VertexSlots())
	for i := range d.VertexSlots() {
		v := d.Vertex(gw.VertexIndex(i))
		g = append(g, v.Pos(), gw.Point{X: v.Size().W, Y: v.Size().H})
	}
	return g
}

// fitHolds checks that a fit of the whole document changes nothing: that
// what the command refitted is what the whole fit gives.
func fitHolds(t *testing.T, d *gw.Document, step string) {
	t.Helper()
	before := geometry(d)
	d.Fit()
	after := geometry(d)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("%s: vertex %d at %v, a whole fit gives %v", step, i/2, before[i], after[i])
		}
	}
}

// TestRefitIsWholeFit: after every command that sets a label or an
// attribute, or adds a vertex, of a vertex or an edge, in a container
// or not, and after each undo and redo, every size and position is what
// a fit of the whole document gives.
func TestRefitIsWholeFit(t *testing.T) {
	d, err := makeDoc(refitSchema(), gw.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	apply := func(step string, c gw.Command) gw.Change {
		t.Helper()
		ch, err := d.Apply(c)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		fitHolds(t, d, step)
		return ch
	}
	add := func(kind gw.KindIndex, x, y float64) gw.VertexIndex {
		return apply("add", gw.Command{Op: gw.AddVertex, Kind: kind, Text: "v", Pos: gw.Point{X: x, Y: y}}).Vertices[0]
	}
	outer := add(rZone, 400, 300)
	inner := add(rZone, 400, 300)
	apply("nest", gw.Command{Op: gw.SetParent, Vertex: inner, To: outer})
	classes := make([]gw.VertexIndex, 0, 4)
	for i := range 4 {
		c := add(rClass, float64(100+i*150), 300)
		classes = append(classes, c)
	}
	box := add(rBox, 50, 50)
	apply("in inner", gw.Command{Op: gw.SetParent, Vertex: classes[0], To: inner})
	apply("in outer", gw.Command{Op: gw.SetParent, Vertex: classes[1], To: outer})
	apply("box in inner", gw.Command{Op: gw.SetParent, Vertex: box, To: inner})
	e := apply("edge", gw.Command{Op: gw.AddEdge, Kind: 0, From: classes[0], To: classes[2], FromPort: gw.None, ToPort: gw.None}).Edges[0]
	in := apply("edge in", gw.Command{Op: gw.AddEdge, Kind: 0, From: inner, To: classes[0], FromPort: gw.None, ToPort: gw.None}).Edges[0]

	lines := "a : Integer\nb : Real\nc : a rather long type name to widen it"
	for i, c := range classes {
		s := strconv.Itoa(i)
		apply("fields "+s, gw.Command{Op: gw.SetAttr, Vertex: c, Key: "fields", Value: lines[:10*(i+1)]})
		apply("methods "+s, gw.Command{Op: gw.SetAttr, Vertex: c, Key: "methods", Value: "run()"})
		apply("note "+s, gw.Command{Op: gw.SetAttr, Vertex: c, Key: "note", Value: "not shown"})
		apply("relabel "+s, gw.Command{Op: gw.Relabel, Vertex: c, Text: "a label\nof two lines"})
	}
	apply("box note", gw.Command{Op: gw.SetAttr, Vertex: box, Key: "note", Value: "x"})
	apply("box relabel", gw.Command{Op: gw.Relabel, Vertex: box, Text: "a much longer label"})
	apply("zone relabel", gw.Command{Op: gw.Relabel, Vertex: inner, Text: "a zone\nwith a title\nof three lines"})
	apply("zone note", gw.Command{Op: gw.SetAttr, Vertex: outer, Key: "note", Value: "x"})
	apply("edge attr", gw.Command{Op: gw.SetAttr, Vertex: gw.None, Edge: e, Key: "k", Value: "a long edge attribute"})
	apply("edge relabel", gw.Command{Op: gw.Relabel, Vertex: gw.None, Edge: e, Text: "a long edge label"})
	apply("edge in attr", gw.Command{Op: gw.SetAttr, Vertex: gw.None, Edge: in, Key: "k", Value: "a long edge attribute"})
	apply("edge in relabel", gw.Command{Op: gw.Relabel, Vertex: gw.None, Edge: in, Text: "a longer label of the edge in"})
	apply("shrink", gw.Command{Op: gw.SetAttr, Vertex: classes[0], Key: "fields", Value: ""})
	apply("add in zone", gw.Command{Op: gw.AddVertex, Kind: rClass, Text: "late", Pos: gw.Point{X: 400, Y: 300}})

	n := 0
	for ; d.CanUndo(); n++ {
		d.Undo()
		fitHolds(t, d, "undo "+strconv.Itoa(n))
	}
	for i := 0; d.CanRedo(); i++ {
		d.Redo()
		fitHolds(t, d, "redo "+strconv.Itoa(i))
	}
}

// BenchmarkBuildCompartments builds a document of n class vertices by
// commands, each added and given three attributes and a label, with an
// edge from each to the one before. The time per build should grow as
// n, not as n squared: 512 vertices about 8 times 64's.
func BenchmarkBuildCompartments(b *testing.B) {
	for _, n := range []int{64, 512} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			k, err := gw.Compile(refitSchema())
			if err != nil {
				b.Fatal(err)
			}
			d, err := gw.New(k, gw.Caps{})
			if err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			for range b.N {
				if err := d.Reset(k); err != nil {
					b.Fatal(err)
				}
				for i := range n {
					do := func(c gw.Command) gw.Change {
						ch, err := d.Apply(c)
						if err != nil {
							b.Fatal(err)
						}
						return ch
					}
					v := do(gw.Command{Op: gw.AddVertex, Kind: rClass, Pos: gw.Point{X: float64(i * 10), Y: 0}}).Vertices[0]
					do(gw.Command{Op: gw.SetAttr, Vertex: v, Key: "fields", Value: "a : Integer\nb : Real"})
					do(gw.Command{Op: gw.SetAttr, Vertex: v, Key: "methods", Value: "run()"})
					do(gw.Command{Op: gw.SetAttr, Vertex: v, Key: "note", Value: "not shown"})
					do(gw.Command{Op: gw.Relabel, Vertex: v, Text: "vertex " + strconv.Itoa(i)})
					if i > 0 {
						e := do(gw.Command{Op: gw.AddEdge, Kind: 0, From: v - 1, To: v, FromPort: gw.None, ToPort: gw.None}).Edges[0]
						do(gw.Command{Op: gw.SetAttr, Vertex: gw.None, Edge: e, Key: "k", Value: "x"})
					}
				}
			}
		})
	}
}
