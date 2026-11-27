package dom

import (
	"unicode/utf8"
)

// appendIDSelector appends to b the selector of the element with the id,
// "#" and the id escaped as CSS.escape escapes it (CSSOM §2.1), so that
// any id is a valid selector: a selector built by hand from document
// text that the page could not parse would throw.
func appendIDSelector(b, id []byte) []byte {
	b = append(b, '#')
	if len(id) == 1 && id[0] == '-' {
		return append(b, '\\', '-')
	}
	i := 0
	// bound: the id's characters
	for i < len(id) {
		r, n := utf8.DecodeRune(id[i:])
		digit := r >= '0' && r <= '9'
		switch {
		case r == 0:
			b = utf8.AppendRune(b, utf8.RuneError)
		case r < 0x20 || r == 0x7f, digit && (i == 0 || i == 1 && id[0] == '-'):
			b = appendHexEscape(b, r)
		case r >= 0x80, r == '-', r == '_', digit, r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
			b = append(b, id[i:i+n]...)
		default:
			b = append(b, '\\', byte(r))
		}
		i += n
	}
	return b
}

// appendHexEscape appends a character as CSS's hex escape: a backslash,
// its code in lower-case hex and a space.
func appendHexEscape(b []byte, r rune) []byte {
	const hex = "0123456789abcdef"
	b = append(b, '\\')
	if r >= 0x10 {
		b = append(b, hex[r>>4&0xf])
	}
	return append(b, hex[r&0xf], ' ')
}
