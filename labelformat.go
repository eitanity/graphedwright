package graphedwright

import "strconv"

// A label format builds the label a kind's elements are drawn with from
// the label as set and the attributes. Text outside braces is drawn as
// it is. {key} is the label, when key is label, or the attribute's
// value; {before|key} and {before|key|after} add the text either side
// only when the value is not empty. So "{label}{ : |type}{ [|mult|]}"
// draws "wheels : Wheel [4]", or "wheels" when neither attribute is set.

// labelKey is the key of a format's placeholder for the label as set.
const labelKey = "label"

// Chars is text held as a string or as bytes, which the label
// functions read alike: a host's string, or bytes the renderer copied
// from a document, read without making a string.
type Chars interface{ ~string | ~[]byte }

// NextLabelPart is the next part of the label drawn by a format, and
// the rest of the format after it: text outside braces as before, or a
// placeholder's before, value and after, all empty when the value is.
// An empty format draws the label as set. The value is the label or an
// attribute's, as the label is held; an attribute of a document's read
// as a string is made one, which allocates.
func NextLabelPart[T Chars](format string, label T, attrs AttrList) (before string, value T, after, rest string) {
	if format == "" {
		return "", label, "", ""
	}
	open := indexByte(format, '{')
	switch {
	case open < 0:
		return format, value, "", ""
	case open > 0:
		return format[:open], value, "", format[open:]
	}
	// A schema refuses a format whose braces are not paired.
	end := indexByte(format, '}')
	before, key, after := placeholder(format[1:end])
	value = label
	if key != labelKey {
		value = valueAs[T](attrs, key)
	}
	if len(value) == 0 {
		return "", value[:0], "", format[end+1:]
	}
	return before, value, after, format[end+1:]
}

// valueAs is the value of the attribute with the key, held as T.
func valueAs[T Chars](attrs AttrList, key string) T {
	b, s := attrs.valueOf(key)
	if attrs.pool == nil {
		return T(s)
	}
	return T(b)
}

// LabelRunes is the number of characters of the widest line of the
// label drawn by a format, by which the layout makes room for it and the
// renderer cuts it (LabelLines).
func LabelRunes[T Chars](format string, label T, attrs AttrList) int {
	widest, _ := LabelLines(format, label, attrs)
	return widest
}

// lineCount counts the characters of a part of a label into the
// current line, n, starting another at each break, and keeping the
// first line's in first; cr is whether the last byte was a carriage
// return.
func lineCount[T Chars](s T, widest, n, lines, first int, cr bool) (int, int, int, int, bool) {
	// bound: the part
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\n' && cr: // the line feed of a CRLF, whose return broke the line
		case c == '\n' || c == '\r':
			if lines == 1 {
				first = n
			}
			widest, n = max(widest, n), 0
			lines++
		case c&0xC0 != 0x80:
			n++
		}
		cr = c == '\r'
	}
	return widest, n, lines, first, cr
}

// LabelLines is the size of the label drawn by a format: the number of
// characters of its widest line, and its number of lines, one at least.
// A line ends at a line feed, a carriage return, or the two together,
// which is one break (NextLine), wherever in the format's parts it
// falls; the lines are drawn LabelLine apart.
func LabelLines[T Chars](format string, label T, attrs AttrList) (widest, lines int) {
	widest, lines, _ = labelLines(format, label, attrs, false)
	return widest, lines
}

// labelLines is LabelLines with the first skip bytes of the label, an
// icon's token in its first part with text, counted as IconRunes
// characters, and the characters of its first line.
func labelLines[T Chars](format string, label T, attrs AttrList, icons bool) (widest, lines, first int) {
	n, cr := 0, false
	first = -1
	lines = 1
	// bound: the format's parts, at most its length
	for more := true; more; {
		var before, after string
		var value T
		before, value, after, format = NextLabelPart(format, label, attrs)
		widest, n, lines, first, cr = lineCount(before, widest, n, lines, first, cr)
		// bound: the value's icons, at most one a line
		for at := 0; at < len(value); {
			end := len(value)
			if icons {
				if _, k := IconAt(value, at); k > 0 {
					n += IconRunes
					at += k
					continue
				}
				end = nextBreak(value, at)
			}
			widest, n, lines, first, cr = lineCount(value[at:end], widest, n, lines, first, cr)
			at = end
		}
		widest, n, lines, first, cr = lineCount(after, widest, n, lines, first, cr)
		more = format != ""
	}
	if first < 0 {
		first = n
	}
	return max(widest, n), lines, first
}

// nextBreak is the index just past the next line break in s from i,
// a carriage return and the line feed after it together, or len(s).
func nextBreak[T Chars](s T, i int) int {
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

// LabelLine is how far apart the lines of a label are drawn, as a
// compartment's are.
const LabelLine = CompartmentLine

// AppendLabel appends the label drawn by a format.
func AppendLabel[T Chars](dst []byte, format string, label T, attrs AttrList) []byte {
	// bound: the format's parts, at most its length
	for more := true; more; {
		var before, after string
		var value T
		before, value, after, format = NextLabelPart(format, label, attrs)
		dst = append(append(append(dst, before...), value...), after...)
		more = format != ""
	}
	return dst
}

// placeholder splits what is inside a placeholder's braces into the
// text before, the key and the text after.
func placeholder(s string) (before, key, after string) {
	i := indexByte(s, '|')
	if i < 0 {
		return "", s, ""
	}
	before, s = s[:i], s[i+1:]
	if j := indexByte(s, '|'); j >= 0 {
		return before, s[:j], s[j+1:]
	}
	return before, s, ""
}

// checkLabelFormat refuses a format whose braces are not paired, or
// nested, a placeholder with more than two bars, and a key that is
// neither label nor an attribute the kind declares.
func checkLabelFormat(format string, attrs []AttrSpec) error {
	if err := checkText("label format", format); err != nil {
		return err
	}
	open := -1
	// bound: the format
	for i := 0; i < len(format); i++ {
		switch format[i] {
		case '{':
			if open >= 0 {
				return refusal("label format has a brace without its pair")
			}
			open = i
		case '}':
			if open < 0 {
				return refusal("label format has a brace without its pair")
			}
			_, key, after := placeholder(format[open+1 : i])
			if indexByte(after, '|') >= 0 {
				return refusal("label format has a placeholder with more than two bars")
			}
			if _, ok := spec(attrs, key); key != labelKey && !ok {
				return refusal("label format names " + strconv.Quote(key) + ", neither label nor an attribute of the kind")
			}
			open = -1
		}
	}
	if open >= 0 {
		return refusal("label format has a brace without its pair")
	}
	return nil
}

// indexByte is the index of the first c in s, or -1.
func indexByte(s string, c byte) int {
	// bound: the string
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// VertexLabelRunes is the number of characters of a vertex's label as
// its kind's format draws it.
func (d *Document) VertexLabelRunes(v VertexIndex) int {
	x := &d.vertices[v]
	return LabelRunes(d.kinds.vertex[x.Kind].LabelFormat, d.textOf(x.label), d.attrList(x.attrs))
}

// EdgeLabelRunes is the number of characters of an edge's label as its
// kind's format draws it, an icon it starts with counted as IconRunes.
func (d *Document) EdgeLabelRunes(e EdgeIndex) int {
	x := &d.edges[e]
	widest, _, _ := IconLabelLines(d.kinds.edge[x.Kind].LabelFormat, d.textOf(x.label), d.attrList(x.attrs))
	return widest
}

// VertexLabelLines is the number of lines of a vertex's label as its
// kind's format draws it.
func (d *Document) VertexLabelLines(v VertexIndex) int {
	x := &d.vertices[v]
	_, lines := LabelLines(d.kinds.vertex[x.Kind].LabelFormat, d.textOf(x.label), d.attrList(x.attrs))
	return lines
}

// EdgeLabelLines is the number of lines of an edge's label as its
// kind's format draws it.
func (d *Document) EdgeLabelLines(e EdgeIndex) int {
	x := &d.edges[e]
	_, lines, _ := IconLabelLines(d.kinds.edge[x.Kind].LabelFormat, d.textOf(x.label), d.attrList(x.attrs))
	return lines
}

// MoreLines is the room the lines of a label after its first take, of
// lines in all: LabelLine each.
func MoreLines(lines int) float64 { return float64(float64(max(lines-1, 0)) * LabelLine) }

// TitleHeight is the room at the top of vertex v for its label: a
// container's title (ContainerTitle), or what is above a vertex's
// compartments (TitleRoom), with a line's more for each line of the
// label after its first.
func (d *Document) TitleHeight(v VertexIndex) float64 {
	room := float64(ContainerTitle)
	if k := (VertexKindView{&d.kinds.vertex[d.vertices[v].Kind]}); !k.Container() {
		room = TitleRoom(k)
	}
	return room + MoreLines(d.VertexLabelLines(v))
}
