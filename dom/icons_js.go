package dom

import (
	"syscall/js"

	gw "code.eitanity.com/graphedwright"
)

// iconsFromJS reads the icons a schema object declares under icons:
//
//	[{name, w, h, paths: [{d, fill}]}]
//
// Past the schema's limits it reads one more of each list, which the
// schema refuses.
func iconsFromJS(v js.Value) []gw.IconDef {
	if v.Type() != js.TypeObject {
		return nil
	}
	n := min(v.Length(), gw.MaxIcons+1)
	out := make([]gw.IconDef, 0, n)
	// bound: at most MaxIcons+1 icons
	for i := range n {
		c := v.Index(i)
		out = append(out, gw.IconDef{Name: str(c, "name"), Box: gw.Size{W: float(c, "w"), H: float(c, "h")}, Paths: pathsFromJS(get(c, "paths"))})
	}
	return out
}
