package edit

// commandText is the text a command carries, made from bytes the editor
// built: the one string a commit of a text holding icons makes, since a
// command holds strings. It is kept out of the files whose code must
// not allocate (internal/lint/hotpath.txt).
func commandText(b []byte) string { return string(b) }
