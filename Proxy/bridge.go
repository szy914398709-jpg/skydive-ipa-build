//go:build ios

package main

/*
#include <stdlib.h>
*/
import "C"
import "unsafe"

//export skydive_proxy
func skydive_proxy(data unsafe.Pointer, size C.int) *C.char {
	if size <= 0 || size > 12<<20 {
		return nil
	}
	response := handle(C.GoBytes(data, size))
	if response == "" {
		return nil
	}
	return C.CString(response)
}
