//go:build linux

package proc

import "unsafe"

// unsafeBytes exposes a string's backing array for in-place overwrite. The
// overwritten strings are only ever os.Args members, which the runtime does
// not read after startup.
func unsafeBytes(s string) []byte {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.StringData(s))), len(s))
}
