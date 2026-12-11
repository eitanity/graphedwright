package edit_test

import (
	"strings"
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

// TestEditIconsAllocs: a commit allocates nothing for a label without
// icons, and at most the text it sets for one with them, short or long;
// the input's text at most the string it is; a hover, the control,
// nothing.
func TestEditIconsAllocs(t *testing.T) {
	for _, c := range []struct {
		label        string
		commit, read float64
	}{
		{"trips\r\nper day", 0, 1},
		{"{:pert}trips\r\n{:count}per day", 1, 1},
		{"{:pert}trips\r\n{:count}per day\n{:pert}and a third line past 32 bytes", 1, 1},
	} {
		d, e := fixture(t, gw.Caps{LabelBytes: 128})
		relabel := gw.Command{Op: gw.Relabel, Vertex: 1, Text: c.label}
		if _, err := d.Apply(relabel); err != nil {
			t.Fatal(err)
		}
		send(t, e, down(220, 100, 0), up(220, 100))
		var text string
		read := testing.AllocsPerRun(50, func() {
			_, _ = e.Handle(key("Enter", 0))
			text = e.EditText()
			_, _ = e.Handle(edit.Event{Kind: edit.TextCancel})
		})
		commit := testing.AllocsPerRun(50, func() {
			_, _ = e.Handle(key("Enter", 0))
			_, _ = e.Handle(edit.Event{Kind: edit.TextDone, Text: "trips\r\nper day"})
			_, _ = d.Apply(relabel)
		})
		hover := testing.AllocsPerRun(50, func() { _, _ = e.Handle(move(300, 100)) })
		if commit > c.commit || read > c.read || hover != 0 || !strings.HasPrefix(text, "trips\r\nper day") {
			t.Errorf("%q: a commit allocates %v times, want at most %v; the input's text %v, want at most %v; a hover %v; the text %q",
				c.label, commit, c.commit, read, c.read, hover, text)
		}
	}
}

// TestEditIconsTooLong: a text that fits a label but not once given back
// its icons is refused, and the label kept; one that fits is set.
func TestEditIconsTooLong(t *testing.T) {
	d, e := fixture(t, gw.Caps{LabelBytes: 24})
	const label = "{:pert}trips"
	if _, err := d.Apply(gw.Command{Op: gw.Relabel, Vertex: 1, Text: label}); err != nil {
		t.Fatal(err)
	}
	send(t, e, down(220, 100, 0), up(220, 100), key("Enter", 0))
	if _, err := e.Handle(edit.Event{Kind: edit.TextDone, Text: "twenty bytes of text"}); err == nil || d.Vertex(1).Label() != label {
		t.Errorf("a text too long with its icon: %v, label %q", err, d.Vertex(1).Label())
	}
	send(t, e, key("Enter", 0), edit.Event{Kind: edit.TextDone, Text: "seventeen bytes!!"})
	if got := d.Vertex(1).Label(); got != "{:pert}seventeen bytes!!" {
		t.Errorf("a text that fits with its icon: label %q", got)
	}
}

// TestEditIconsReset: an editor reset onto a document whose labels may
// be longer gives a long label back its icons in full.
func TestEditIconsReset(t *testing.T) {
	_, e := fixture(t, gw.Caps{LabelBytes: 16})
	d, _ := fixture(t, gw.Caps{LabelBytes: 128})
	label := "{:pert}" + strings.Repeat("x", 60) + "\n{:count}" + strings.Repeat("y", 40)
	if _, err := d.Apply(gw.Command{Op: gw.Relabel, Vertex: 1, Text: label}); err != nil {
		t.Fatal(err)
	}
	if !e.Reset(d, edit.Edit, 8) {
		t.Fatal("reset refused")
	}
	send(t, e, down(220, 100, 0), up(220, 100), key("Enter", 0))
	typed := e.EditText()
	send(t, e, edit.Event{Kind: edit.TextDone, Text: typed})
	if got := d.Vertex(1).Label(); got != label || len(typed) != len(label)-len("{:pert}{:count}") {
		t.Errorf("after a reset: input %q, label %q", typed, got)
	}
}
