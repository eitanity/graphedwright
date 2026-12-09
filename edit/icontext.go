package edit

import (
	"strings"

	gw "code.eitanity.com/graphedwright"
)

// A label, or a value a kind edits in its place, may start a line with
// an icon's token {:name} (gw.IconAt). The input shows the text without
// them, and the text done gets each back at the start of the line it
// started: so a label left as it was keeps its icons, and a line
// retyped keeps its own.

// withoutIcons is text with the token that starts each of its lines
// left out.
func withoutIcons(text string) string {
	if !strings.Contains(text, "{:") {
		return text
	}
	var b strings.Builder
	// bound: the text
	for i := 0; i < len(text); i++ {
		if _, n := gw.IconAt(text, i); n > 0 {
			i += n - 1
			continue
		}
		b.WriteByte(text[i])
	}
	return b.String()
}

// withIcons is typed, the input's text, with each line started by the
// token that started the same line of was, the text it was made from,
// where typed does not start it with one of its own.
func withIcons(was, typed string) string {
	if !strings.Contains(was, "{:") {
		return typed
	}
	var b strings.Builder
	line, i := 0, 0
	// bound: the lines typed
	for {
		if _, own := gw.IconOf(typed[i:]); own == 0 {
			b.WriteString(lineIcon(was, line))
		}
		end := lineEnd(typed, i)
		b.WriteString(typed[i:end])
		if end == len(typed) {
			return b.String()
		}
		i, line = end, line+1
	}
}

// lineEnd is the index just past the line break that ends the line of s
// starting at i, a carriage return and its line feed together, or
// len(s).
func lineEnd(s string, i int) int {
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

// lineIcon is the token that starts line k of s, or "".
func lineIcon(s string, k int) string {
	i := 0
	// bound: the lines of s up to k
	for ; k > 0 && i < len(s); k-- {
		i = lineEnd(s, i)
	}
	if k > 0 || i > len(s) {
		return ""
	}
	_, n := gw.IconOf(s[i:])
	return s[i : i+n]
}
