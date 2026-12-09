package graphedwright

import "strconv"

// IconDef is an icon a schema declares: paths drawn in a box of its
// own, origin at the top left, scaled whole to fit a square one line
// high. A compartment's line, or an edge's label as its kind's format
// draws it, names one by starting with {:name}; Name is written as the
// class icon-<name>.
type IconDef struct {
	Name  string
	Box   Size
	Paths []ShapePath
}

// The limits of the icons a schema declares, and the room one takes.
const (
	MaxIcons    = 64 // icons in a schema
	maxIconName = 32
	// IconRunes is the characters of a line's room an icon takes, in
	// place of its token's.
	IconRunes = 2
)

// compileIcons checks the schema's icons and parses their paths.
func compileIcons(defs []IconDef) ([]shape, error) {
	if len(defs) > MaxIcons {
		return nil, schemaError("", "more than "+itoa(MaxIcons)+" icons")
	}
	if len(defs) == 0 {
		return nil, nil
	}
	// An icon is compiled as a shape of its name, box and paths, and read
	// as one.
	out := make([]shape, len(defs))
	for i, def := range defs {
		where := "icon " + strconv.Quote(def.Name)
		if err := checkIconName(defs, i); err != nil {
			return nil, schemaError(where, err.Error())
		}
		var err error
		if out[i], err = compileShape(where, ShapeDef{Name: def.Name, Box: def.Box, Paths: def.Paths}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// checkIconName refuses a name a token cannot hold, and one an earlier
// icon has.
func checkIconName(defs []IconDef, i int) error {
	name := defs[i].Name
	if !iconName(name) {
		return refusal("the name must be 1 to " + itoa(maxIconName) + " lowercase letters, digits, '-' and '_'")
	}
	for j := range i {
		if defs[j].Name == name {
			return refusal("duplicate name")
		}
	}
	return nil
}

// iconName reports whether s is a name a token holds.
func iconName[T Chars](s T) bool {
	if len(s) == 0 || len(s) > maxIconName {
		return false
	}
	// bound: the name, at most maxIconName bytes
	for k := 0; k < len(s); k++ {
		if c := s[k]; (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// IconOf is the icon a line starts with: the name its token {:name}
// holds, and the token's bytes; 0 bytes when it starts with none.
func IconOf[T Chars](line T) (name T, n int) {
	if len(line) < 4 || line[0] != '{' || line[1] != ':' {
		return line[:0], 0
	}
	// bound: the name, at most maxIconName bytes
	for k := 2; k < len(line) && k <= maxIconName+2; k++ {
		if line[k] == '}' {
			if !iconName(line[2:k]) {
				break
			}
			return line[2:k], k + 1
		}
	}
	return line[:0], 0
}

// LabelIcon is the icon the label a format draws starts with (IconOf):
// the token is at the start of the first part with any text, which is a
// value, as a format's own text holds no brace.
func LabelIcon[T Chars](format string, label T, attrs AttrList) (name T, n int) {
	// bound: the format's parts, at most its length
	for more := true; more; {
		var before string
		var value T
		before, value, _, format = NextLabelPart(format, label, attrs)
		if before != "" {
			return value[:0], 0
		}
		if len(value) > 0 {
			return IconOf(value)
		}
		more = format != ""
	}
	return label[:0], 0
}

// IconLabelLines is LabelLines for a label that may hold icons, an
// edge's: each token at the start of a value the format draws, or of a
// line within one (IconAt), counted as IconRunes characters; and the
// characters of its first line, the icons' room included.
func IconLabelLines[T Chars](format string, label T, attrs AttrList) (widest, lines, first int) {
	return labelLines(format, label, attrs, true)
}

// IconAt is the icon that starts at byte i of a value a label format
// draws, an edge's label or an attribute's value: a token {:name} at
// the value's start or just after a line break in it (IconOf); 0 bytes
// where none does.
func IconAt[T Chars](value T, i int) (name T, n int) {
	if i > 0 && value[i-1] != '\n' && value[i-1] != '\r' {
		return value[:0], 0
	}
	return IconOf(value[i:])
}

// lineRunes is the characters of a compartment's line, an icon it starts
// with counted as IconRunes.
func lineRunes[T Chars](line T) int {
	if _, n := IconOf(line); n > 0 {
		return runes(line[n:]) + IconRunes
	}
	return runes(line)
}

// Icons is the number of icons the schema declares.
func (k *Kinds) Icons() int {
	if k == nil {
		return 0
	}
	return len(k.icons)
}

// Icon is the ith icon the schema declares, read as a shape of its
// name, box and paths; it is not Valid out of range.
func (k *Kinds) Icon(i int) ShapeView {
	if k == nil || i < 0 || i >= len(k.icons) {
		return ShapeView{}
	}
	return ShapeView{&k.icons[i]}
}

// IconIndex is the index of the icon with the name, or -1 for a name
// the schema does not declare.
func (k *Kinds) IconIndex(name []byte) int {
	if k == nil {
		return -1
	}
	for i := range k.icons {
		if same(name, k.icons[i].def.Name) {
			return i
		}
	}
	return -1
}
