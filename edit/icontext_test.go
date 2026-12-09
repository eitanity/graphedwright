package edit_test

import (
	"testing"

	gw "code.eitanity.com/graphedwright"
	"code.eitanity.com/graphedwright/edit"
)

// TestEditIcons: the label input shows a label without the icon tokens
// that start its lines; done unchanged, the label keeps them; retyped,
// each line keeps its own, a line added has none, and a token typed is
// kept.
func TestEditIcons(t *testing.T) {
	d, e := fixture(t, gw.Caps{LabelBytes: 64})
	const label = "{:pert}trips\r\n{:count}per day"
	if _, err := d.Apply(gw.Command{Op: gw.Relabel, Vertex: 1, Text: label}); err != nil {
		t.Fatal(err)
	}
	send(t, e, down(220, 100, 0), up(220, 100))
	for _, c := range []struct{ typed, want string }{
		{"trips\r\nper day", label},
		{"more trips\r\nper day\nthird", "{:pert}more trips\r\n{:count}per day\nthird"},
		{"{:warn}one", "{:warn}one"},
	} {
		send(t, e, key("Enter", 0))
		if got := e.EditText(); got != "trips\r\nper day" {
			t.Errorf("the input shows %q, want the label without its tokens", got)
		}
		send(t, e, edit.Event{Kind: edit.TextDone, Text: c.typed})
		if got := d.Vertex(1).Label(); got != c.want {
			t.Errorf("typed %q: label %q, want %q", c.typed, got, c.want)
		}
		if _, err := d.Apply(gw.Command{Op: gw.Relabel, Vertex: 1, Text: label}); err != nil {
			t.Fatal(err)
		}
	}
}
