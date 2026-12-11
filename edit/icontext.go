package edit

import (
	"errors"

	gw "code.eitanity.com/graphedwright"
)

// A label, or a value a kind edits in its place, may start a line with
// an icon's token {:name} (gw.IconAt). The input shows the text without
// them, and the text done gets each back at the start of the line it
// started: so a label left as it was keeps its icons, and a line
// retyped keeps its own. Both are made in the editor's own buffers, of
// the document's LabelBytes, so that a commit without icons allocates
// nothing.

// errIconsLong refuses a text that, given back its icons, is longer than
// a label may be.
var errIconsLong = errors.New("edit: the text with its icons exceeds the label limit")

// copySource copies the text of the element being edited as it stands,
// its label or the attribute edited in its place, into the editor's
// buffer, and returns it.
func (e *Editor) copySource() []byte {
	if key := e.editAttr(); key != "" {
		if e.editV != gw.None {
			e.src = e.d.Vertex(e.editV).Attrs().CopyValueOf(e.src, key)
		} else {
			e.src = e.d.Edge(e.editE).Attrs().CopyValueOf(e.src, key)
		}
		return e.src
	}
	if e.editV != gw.None {
		e.src = e.d.Vertex(e.editV).CopyLabel(e.src)
	} else {
		e.src = e.d.Edge(e.editE).CopyLabel(e.src)
	}
	return e.src
}

// withoutIcons writes text into dst with the token that starts each of
// its lines left out, and returns what it wrote; dst holds as much as
// text.
func withoutIcons(dst, text []byte) []byte {
	dst = dst[:0]
	// bound: the text
	for i := 0; i < len(text); i++ {
		if _, n := gw.IconAt(text, i); n > 0 {
			i += n - 1
			continue
		}
		dst = dst[:len(dst)+1]
		dst[len(dst)-1] = text[i]
	}
	return dst
}

// withIcons writes typed, the input's text, into dst with each line
// started by the token that started the same line of was, the text it
// was made from, where typed does not start it with one of its own. It
// reports false when the text does not fit in dst.
func withIcons(dst, was []byte, typed string) ([]byte, bool) {
	dst = dst[:0]
	line, i := 0, 0
	ok := true
	// bound: the lines typed
	for ok {
		if _, own := gw.IconOf(typed[i:]); own == 0 {
			dst, ok = put(dst, lineIcon(was, line))
		}
		end := lineEnd(typed, i)
		if ok {
			dst, ok = put(dst, typed[i:end])
		}
		if end == len(typed) {
			break
		}
		i, line = end, line+1
	}
	return dst, ok
}

// commitSource is the text a commit sets: the host's text, given back
// the icons its source started its lines with, in the editor's buffer.
// It reports whether the source had any, which a text without needs no
// buffer for.
func (e *Editor) commitSource(typed string) (out []byte, icons bool, err error) {
	src := e.copySource()
	if !hasIcons(src) {
		return nil, false, nil
	}
	out, ok := withIcons(e.out, src, typed)
	if !ok {
		return nil, true, errIconsLong
	}
	e.out = out
	return out, true, nil
}

// hasIcons reports whether a line of text starts with an icon's token.
func hasIcons(text []byte) bool {
	// bound: the text
	for i := range text {
		if _, n := gw.IconAt(text, i); n > 0 {
			return true
		}
	}
	return false
}

// put writes s after what dst holds, within its capacity, and reports
// whether it fitted; dst is unchanged when it did not.
func put[S gw.Chars](dst []byte, s S) ([]byte, bool) {
	n := len(dst)
	if len(s) > cap(dst)-n {
		return dst, false
	}
	dst = dst[:n+len(s)]
	copy(dst[n:], s)
	return dst, true
}

// lineEnd is the index just past the line break that ends the line of s
// starting at i, a carriage return and its line feed together, or
// len(s).
func lineEnd[S gw.Chars](s S, i int) int {
	// bound: the rest of s
	for ; i < len(s); i++ {
		if c := s[i]; c == '\n' || c == '\r' {
			if c == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			return i + 1
		}
	}
	return len(s)
}

// lineIcon is the token that starts line k of s, or none.
func lineIcon(s []byte, k int) []byte {
	i := 0
	// bound: the lines of s up to k
	for ; k > 0 && i < len(s); k-- {
		i = lineEnd(s, i)
	}
	if k > 0 || i > len(s) {
		return s[:0]
	}
	_, n := gw.IconOf(s[i:])
	return s[i : i+n]
}
