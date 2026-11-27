package dom

import "testing"

// TestIDSelector: an id is escaped as the page's CSS.escape escapes it.
func TestIDSelector(t *testing.T) {
	for _, c := range []struct{ id, want string }{
		{"a", "#a"},
		{"go-a_1", "#go-a_1"},
		{"1a", `#\31 a`},
		{"-1", `#-\31 `},
		{"-", `#\-`},
		{"--x", "#--x"},
		{"a b.c#d", `#a\ b\.c\#d`},
		{"a\x00b", "#a�b"},
		{"a\x01\x7f", `#a\1 \7f `},
		{"é→", "#é→"},
		{"", "#"},
	} {
		if got := string(appendIDSelector(nil, []byte(c.id))); got != c.want {
			t.Errorf("%q: %q, want %q", c.id, got, c.want)
		}
	}
}
