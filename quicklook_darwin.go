//go:build darwin && cgo

package main

/*
#cgo darwin LDFLAGS: -framework AppKit -framework QuickLookUI
#include <stdlib.h>
const char *lx_quicklook_preview(const char *path);
*/
import "C"

import (
	"fmt"
	"runtime"
	"unsafe"
)

func lockQuickLookThread() {
	runtime.LockOSThread()
}

func quickLookPreview(path string) error {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	if message := C.lx_quicklook_preview(cPath); message != nil {
		return fmt.Errorf("%s", C.GoString(message))
	}
	return nil
}
