package svg

import (
	_ "embed"
	"io"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/internal/xmltext"
)

// Stylesheet is the default look of a drawing, for a host to serve as
// a file or to embed through Options.Style.
//
//go:embed graphedwright.css
var Stylesheet string

// New makes a renderer with its buffer, the one allocation a renderer
// ever makes.
func New() *Renderer { return &Renderer{o: newOut()} }

// room makes the text buffers of a document's label capacity, when
// those it has are smaller: once, at the first render of a document
// with more room than the last. It is kept out of line, so that the
// buffers are made here and not in the render that calls it.
//
//go:noinline
func (r *Renderer) room(d *gw.Document) {
	if n := d.Caps().LabelBytes; cap(r.lab) < n {
		r.lab, r.comp, r.scratch = make([]byte, 0, n), make([]byte, 0, n), make([]byte, 0, n)
	}
}

// noteRoom makes the buffer an annotation is wrapped in (wrapNote) n
// bytes long, when the one it has is shorter: once, at the first
// annotation longer than any before. It is kept out of line, as room
// is.
//
//go:noinline
func (r *Renderer) noteRoom(n int) {
	if cap(r.wrapped) < n {
		r.wrapped = make([]byte, 0, n)
	}
}

// newOut makes an output buffer.
func newOut() *out { return xmltext.New() }

// out is the buffered writer every element is written through.
type out = xmltext.Writer

// Render writes a document as SVG text to w with a fresh renderer.
func Render(d *gw.Document, opts Options, w io.Writer) error {
	return New().Render(d, opts, w)
}
