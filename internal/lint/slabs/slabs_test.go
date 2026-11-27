// Package slabs checks that a document's slabs hold no pointers.
package slabs

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"
)

// pointers reports whether a value of the type holds a pointer the
// collector would follow: a pointer, a slice, a string, a map, a
// channel, a function or an interface, at any depth.
func pointers(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Kind() == types.String || u.Kind() == types.UnsafePointer
	case *types.Array:
		return pointers(u.Elem())
	case *types.Struct:
		for i := range u.NumFields() {
			if pointers(u.Field(i).Type()) {
				return true
			}
		}
		return false
	}
	return true
}

// TestSlabsHoldNoPointers: what every slab a graphedwright document
// owns holds has no pointer in it, so that a collection never scans the
// slab: the vertices, the edges, the attribute pool, the ports, the
// bends, the text pool, the undo log and its ports, and the IDs held
// for the store. The package's source is type-checked, and each slab's
// element type walked. It is here, built by Go alone, since TinyGo
// cannot build the type checker's importer.
func TestSlabsHoldNoPointers(t *testing.T) {
	fset := token.NewFileSet()
	names, err := filepath.Glob("../../../*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, n, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	pkg, err := conf.Check("code.eitanity.com/graphedwright", fset, files, nil)
	if err != nil {
		t.Fatal(err)
	}
	field := func(typ, name string) types.Type {
		st := pkg.Scope().Lookup(typ).Type().Underlying().(*types.Struct) //nolint:forcetypeassert // the package's own struct
		for i := range st.NumFields() {
			if st.Field(i).Name() == name {
				return st.Field(i).Type()
			}
		}
		t.Fatalf("%s has no field %s", typ, name)
		return nil
	}
	for _, slab := range [...]struct{ typ, field, name string }{
		{"Document", "vertices", "the vertices"}, {"Document", "edges", "the edges"},
		{"Document", "attrPool", "the attribute pool"}, {"Document", "portSlab", "the ports"},
		{"Document", "bendSlab", "the bends"}, {"Document", "textPool", "the text pool"},
		{"Document", "textMoved", "the texts moved"}, {"undoLog", "entries", "the undo log"},
		{"undoLog", "ports", "the undo log's ports"}, {"host", "ids", "the store's IDs"},
	} {
		s, ok := field(slab.typ, slab.field).(*types.Slice)
		if !ok {
			t.Fatalf("%s is not a slice", slab.name)
		}
		if pointers(s.Elem()) {
			t.Errorf("%s hold %v, which holds a pointer", slab.name, s.Elem())
		}
	}
	if !pointers(pkg.Scope().Lookup("Command").Type()) {
		t.Error("the check finds no pointer in a Command, which holds strings")
	}
}
