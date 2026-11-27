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
		r.paths(n, c)
		o.Str(`</symbol>`)
	}
}

// icon writes the icon named, if the schema declares it, in its square
// at x, on the line whose baseline is at y; turned about the point
// (px, y) when the text it goes before is.
func (r *Renderer) icon(kinds *gw.Kinds, name []byte, x, y, px float64, prefix string) {
	i := kinds.IconIndex(name)
	if i < 0 {
		return
	}
	o := r.o
	o.Str(`<use class="icon icon-`)
	o.Bytes(name) // lowercase letters, digits, '-' and '_', as IconOf found it
	o.Str(`" href="#`)
	o.Name(prefix)
	o.Str(`icon-`)
	o.Int(i)
	o.Byte('"')
	o.NumAttr("x", x)
	o.NumAttr("y", y-IconSize+2)
	o.NumAttr("width", IconSize)
	o.NumAttr("height", IconSize)
	if r.turn {
		o.Str(` transform="rotate(-90 `)
		o.Point(px, y)
		o.Str(`)"`)
	}
	o.Str(`/>`)
}

// edgeText writes an edge's label as its kind's format draws it at
// (x, y), with the anchor, after the icon it starts with: the text
// moved past the icon's room, and a label centred on the edge centred
// with its icon by the estimated width of its first line, of chars
// characters with the icon's room (IconLabelLines).
func (r *Renderer) edgeText(d *gw.Document, kind gw.EdgeKindView, e gw.EdgeView, chars int, x, y float64, anchor string, opts Options) {
	label, format := r.edgeLabel(e), kind.LabelFormat()
	name, n := gw.LabelIcon(format, label, e.Attrs())
	at := x
	if n > 0 {
		r.skip = n
		first := float64(float64(chars-gw.IconRunes) * opts.CharWidth)
		room := float64(gw.IconRunes * opts.CharWidth)
		start := x
		switch anchor {
		case "middle":
			start, at = x-float64((room+first)/2), x+float64(room/2)
		case anchorEnd:
			start = x - first - room
		default:
			at = x + room
		}
		r.icon(d.Kinds(), name, start, y, at, opts.IDPrefix)
	}
	formatted(r, "label", format, label, e.Attrs(), at, y, 0, anchor, opts)
	r.skip = 0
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
		r.icon(kinds, name, x, y, x, prefix)
	}
	return line[n:], gw.IconRunes * gw.CharWidth
}
