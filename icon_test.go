package graphedwright_test

import (
	"strings"
	"testing"

	gw "code.eitanity.com/graphedwright"
)

// hump is an icon of a PERT distribution's shape.
func hump() gw.IconDef {
	return gw.IconDef{Name: "pert", Box: gw.Size{W: 16, H: 12}, Paths: []gw.ShapePath{{D: "M 0 12 Q 8 0 16 12"}}}
}

// TestIconOf: a line names an icon by starting with {:name}, the name
// of lowercase letters, digits, '-' and '_' and at most 32 bytes; any
// other start is text.
func TestIconOf(t *testing.T) {
	long := strings.Repeat("a", 32)
	for _, c := range []struct {
		line, name string
		n          int
	}{
		{"{:pert}x", "pert", 7}, {"{:pert}", "pert", 7}, {"{:a-b_2} y", "a-b_2", 8}, {"{:" + long + "}", long, 35},
		{"{:" + long + "a}", "", 0}, {"{:}x", "", 0}, {"{:Pert}x", "", 0}, {"{:a b}x", "", 0}, {"{pert}x", "", 0},
		{" {:pert}", "", 0}, {"{:pert", "", 0}, {"x{:pert}", "", 0}, {"", "", 0}, {"{:", "", 0},
	} {
		name, n := gw.IconOf(c.line)
		if name != c.name || n != c.n {
			t.Errorf("%q: %q, %d bytes; want %q, %d", c.line, name, n, c.name, c.n)
		}
		if bn, bnn := gw.IconOf([]byte(c.line)); string(bn) != c.name || bnn != c.n {
			t.Errorf("%q as bytes: %q, %d bytes", c.line, bn, bnn)
		}
	}
}

// TestLabelIcon: an edge's label as its format draws it starts with an
// icon when the first part with text does, a value; a format's own text
// before it, or an icon later in the label, is none. Every icon at the
// start of a value or of a line within one counts as IconRunes
// characters of its line; a token inside a line is text.
func TestLabelIcon(t *testing.T) {
	attrs := func(kv ...string) gw.AttrList {
		var a []gw.Attr
		for i := 0; i+1 < len(kv); i += 2 {
			a = append(a, gw.Attr{Key: kv[i], Value: kv[i+1]})
		}
		return gw.AttrsOf(a)
	}
	for _, c := range []struct {
		format, label string
		attrs         gw.AttrList
		name          string
		widest, lines int
	}{
		{"", "{:pert}ab", gw.AttrList{}, "pert", 4, 1},
		{"{trigger}{ / |effect}", "", attrs("trigger", "{:pert}go", "effect", "x"), "pert", 8, 1},
		{"{trigger}{ / |effect}", "", attrs("effect", "{:pert}x"), "", 6, 1},
		{"{guard}{trigger}", "", attrs("trigger", "{:pert}go\nlonger line"), "pert", 11, 2},
		{"«{trigger}»", "", attrs("trigger", "{:pert}go"), "", 6, 1},
		{"{trigger}", "", attrs("trigger", "{:pert}go\n{:pert}on and on"), "pert", 11, 2},
		{"{label}", "a\r\n{:pert}bc", gw.AttrList{}, "", 4, 2},
		{"{label}", "ab{:pert}", gw.AttrList{}, "", 9, 1},
	} {
		name, _ := gw.LabelIcon(c.format, c.label, c.attrs)
		widest, lines, _ := gw.IconLabelLines(c.format, c.label, c.attrs)
		if name != c.name || widest != c.widest || lines != c.lines {
			t.Errorf("%q over %q: icon %q, %d by %d; want %q, %d by %d", c.format, c.label, name, widest, lines, c.name, c.widest, c.lines)
		}
	}
}

// TestIconRefusals: each refusal names the icon; its paths are refused
// as a shape's are.
func TestIconRefusals(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*gw.Schema)
		want   string
	}{
		{"empty name", func(s *gw.Schema) { s.Icons[0].Name = "" }, `icon "": the name must be 1 to 32 lowercase letters, digits, '-' and '_'`},
		{"capital", func(s *gw.Schema) { s.Icons[0].Name = "Pert" }, "the name must be"},
		{"brace", func(s *gw.Schema) { s.Icons[0].Name = "a}" }, "the name must be"},
		{"long name", func(s *gw.Schema) { s.Icons[0].Name = strings.Repeat("a", 33) }, "the name must be"},
		{"twice", func(s *gw.Schema) { s.Icons = append(s.Icons, hump()) }, `icon "pert": duplicate name`},
		{"no box", func(s *gw.Schema) { s.Icons[0].Box = gw.Size{W: 16} }, `icon "pert": the box must be positive`},
		{"outside", func(s *gw.Schema) { s.Icons[0].Paths[0].D = "M 0 0 L 17 5" }, `icon "pert": path 0: at byte 8: x 17 is outside the box`},
		{"empty path", func(s *gw.Schema) { s.Icons[0].Paths[0].D = "" }, "path 0: the path is empty"},
		{"too many paths", func(s *gw.Schema) {
			for len(s.Icons[0].Paths) <= gw.MaxShapePaths {
				s.Icons[0].Paths = append(s.Icons[0].Paths, gw.ShapePath{D: "M 0 0"})
			}
		}, `icon "pert": more than 8 paths`},
		{"too many", func(s *gw.Schema) {
			for i := range gw.MaxIcons {
				c := hump()
				c.Name = "i" + strings.Repeat("a", i%30) + string(rune('a'+i/30))
				s.Icons = append(s.Icons, c)
			}
		}, "more than 64 icons"},
	} {
		s := gw.Schema{VertexKinds: []gw.VertexKind{{Name: "v", Size: gw.Size{W: 10, H: 10}}}, Icons: []gw.IconDef{hump()}}
		c.change(&s)
		_, err := gw.Compile(s)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// TestIconsCopied: the kinds hold their own copy of the icons, read by
// index and found by name.
func TestIconsCopied(t *testing.T) {
	defs := []gw.IconDef{hump(), {Name: "bar", Box: gw.Size{W: 4, H: 4}, Paths: []gw.ShapePath{{D: "M 0 0 H 4 V 4 Z", Fill: true}}}}
	k, err := gw.Compile(gw.Schema{VertexKinds: []gw.VertexKind{{Name: "v", Size: gw.Size{W: 10, H: 10}}}, Icons: defs})
	if err != nil {
		t.Fatal(err)
	}
	defs[0].Name, defs[1].Paths[0].Fill = "changed", false
	if k.Icons() != 2 || k.Icon(0).Name() != "pert" || !k.Icon(1).Path(0).Fill() || k.Icon(1).Box() != (gw.Size{W: 4, H: 4}) {
		t.Errorf("icons not copied: %d, %q", k.Icons(), k.Icon(0).Name())
	}
	if k.IconIndex([]byte("bar")) != 1 || k.IconIndex([]byte("nope")) != -1 || k.Icon(2).Valid() || k.Icon(-1).Paths() != 0 {
		t.Errorf("lookup by name or out of range")
	}
	if k.Icon(0).Path(0).Len() != 2 || k.Icon(0).Path(1).Valid() {
		t.Errorf("paths: %d commands", k.Icon(0).Path(0).Len())
	}
}
