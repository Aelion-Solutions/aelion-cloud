// Copyright 2018 The Go Authors. All rights reserved.
// Copyright (c) 2022, Eric Lagergren. All rights reserved.
// Use of this source code is governed by the BSD-style licenses in
// LICENSE.subtle.
//
// Ported from github.com/ericlagergren/subtle's aliasing.go (itself
// attributed to the Go Authors) so this package has no external dependency
// beyond the Go standard library.
package aegis

import "unsafe"

// anyOverlap reports whether x and y share memory at any (not necessarily
// corresponding) index. The memory beyond the slice length is ignored.
func anyOverlap(x, y []byte) bool {
	return len(x) > 0 && len(y) > 0 &&
		uintptr(unsafe.Pointer(&x[0])) <= uintptr(unsafe.Pointer(&y[len(y)-1])) &&
		uintptr(unsafe.Pointer(&y[0])) <= uintptr(unsafe.Pointer(&x[len(x)-1]))
}

// InexactOverlap reports whether x and y share memory at any
// non-corresponding index. The memory beyond the slice length is ignored.
// Note that x and y can have different lengths and still not have any
// inexact overlap.
//
// InexactOverlap is used to implement the buffer-aliasing requirements of
// the crypto/cipher AEAD interface.
func InexactOverlap(x, y []byte) bool {
	if len(x) == 0 || len(y) == 0 || &x[0] == &y[0] {
		return false
	}
	return anyOverlap(x, y)
}

// SliceForAppend takes a slice and a requested number of bytes. It returns a
// slice with the contents of the given slice followed by that many bytes and
// a second slice that aliases into it and contains only the extra bytes. If
// the original slice has sufficient capacity, no allocation is performed.
func SliceForAppend(in []byte, n int) (head, tail []byte) {
	if total := len(in) + n; cap(in) >= total {
		head = in[:total]
	} else {
		head = make([]byte, total)
		copy(head, in)
	}
	tail = head[len(in):]
	return
}
