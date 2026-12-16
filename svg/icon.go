package svg

import gw "code.eitanity.com/graphedwright"

// IconSize is the side of the square an icon is drawn in, at the start
// of its line: a line high, less a pixel above and below.
const IconSize = gw.LabelLine - 2

// iconSymbols writes each icon the schema declares as a symbol, its
// paths as a provided shape's, centred on the origin of its box, which
// a use scales whole into its square.
func (r *Renderer) iconSymbols(kinds *gw.Kinds, prefix string) {
	o := r.o
	// bound: the icons, at most MaxIcons
	for i := range kinds.Icons() {
		c := kinds.Icon(i)
		box := c.Box()
		n := nine{bw: box.W, bh: box.H, w: box.W, h: box.H}
		o.Str(`<symbol id="`)
		o.Name(prefix)
		o.Str(`icon-`)
		o.Int(i)
		o.Str(`" class="icon icon-`)
		o.Str(c.Name()) // lowercase letters, digits, '-' and '_', as the schema checked it
		o.Str(`" viewBox="`)
		o.Point(-box.W/2, -box.H/2)
		o.Byte(' ')
		o.Point(box.W, box.H)
		o.Str(`">`)
		r.paths(n, c, true)
		o.Str(`</symbol>`)
	}
}

// icon writes the icon named, if the schema declares it, in its square
// at x, on the line whose baseline is at y, with the class given after
// its own; turned about the point (cx, cy) when the text it goes
// before is.
func icon[T gw.Chars](r *Renderer, kinds *gw.Kinds, name T, class string, x, y, cx, cy float64, prefix string) {
	i := iconIndex(kinds, name)
	if i < 0 {
		return
	}
	o := r.o
	o.Str(`<use class="icon icon-`)
	// bound: the name, at most 32 bytes of lowercase letters, digits, '-'
	// and '_', as IconOf found it
	for k := 0; k < len(name); k++ {
		o.Byte(name[k])
	}
	if class != "" {
		o.Byte(' ')
		o.Str(class)
	}
	o.Str(`" href="#`)
	o.Name(prefix)
	o.Str(`icon-`)
	o.Int(i)
	o.Byte('"')
	o.NumAttr("x", x)
	o.NumAttr("y", y-IconSize+2)
	o.NumAttr("width", IconSize)
	o.NumAttr("height", IconSize)
	r.turnAbout(cx, cy)
	o.Str(`/>`)
}

// iconIndex is the index of the icon the schema declares with the name,
// or -1.
func iconIndex[T gw.Chars](kinds *gw.Kinds, name T) int {
	// bound: the icons, at most MaxIcons
	for i := range kinds.Icons() {
		if n := kinds.Icon(i).Name(); len(n) == len(name) && n == string(name) {
			return i
		}
	}
	return -1
}

// edgeText writes an edge's label as its kind's format draws it at
// (x, y), with the anchor: with its icons from its left (iconLabel)
// when it holds any.
func (r *Renderer) edgeText(d *gw.Document, kind gw.EdgeKindView, e gw.EdgeView, x, y float64, anchor string, opts Options) {
	label, format := r.edgeLabel(e), kind.LabelFormat()
	if hasIcon(format, label, e.Attrs()) {
		iconLabel(r, d.Kinds(), "label", format, label, e.Attrs(), x, y, anchor, opts)
		return
	}
	formatted(r, "label", format, label, e.Attrs(), x, y, 0, anchor, opts)
}

// entryIcon writes the icon a compartment's line starts with at x, on
// the baseline y, but in the overlay, which draws only cut texts; it
// returns the line without its token and the room the icon takes.
func (r *Renderer) entryIcon(kinds *gw.Kinds, line []byte, x, y float64, prefix string) ([]byte, float64) {
	name, n := gw.IconOf(line)
	if n == 0 {
		return line, 0
	}
	if !r.expand {
		icon(r, kinds, name, "", x, y, x, y, prefix)
	}
	return line[n:], gw.IconRunes * gw.CharWidth
}
