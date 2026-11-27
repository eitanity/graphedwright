package dom

import "syscall/js"

// pageText puts bytes into the page as a JavaScript string with no Go
// string made for them: they are copied into an array of the page's,
// kept and grown as needed, which a decoder of the page's reads. It
// costs a few calls to the page whatever the length, and so is for a
// whole drawing; a fragment is cheaper copied.
type pageText struct {
	arr     js.Value // a Uint8Array, as long as the most bytes put yet
	decoder js.Value // a TextDecoder, for UTF-8
}

// minText is the least length of the array.
const minText = 4096

// of is the bytes as a string of the page's.
func (t *pageText) of(b []byte) js.Value {
	if !t.decoder.Truthy() {
		t.decoder = js.Global().Get("TextDecoder").New()
	}
	if !t.arr.Truthy() || t.arr.Length() < len(b) {
		t.arr = js.Global().Get("Uint8Array").New(max(2*len(b), minText))
	}
	n := js.CopyBytesToJS(t.arr, b)
	return t.decoder.Call("decode", t.arr.Call("subarray", 0, n))
}
