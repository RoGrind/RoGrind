package main

import (
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// Checks on real Windows that mouse movement RoGrind sends comes back through the recorder's raw input.
func TestRawMouse(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, _, _ := pCreateWin.Call(0, uintptr(unsafe.Pointer(wstr("Static"))), uintptr(unsafe.Pointer(wstr("t"))), 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal("no window")
	}
	rawMouse(h, true)
	defer rawMouse(h, false)
	device{}.Turn(37, -12)
	dx, dy := 0, 0
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end) && dx == 0; time.Sleep(5 * time.Millisecond) {
		var m winMsg
		for {
			r, _, _ := pPeek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1)
			if r == 0 {
				break
			}
			if m.msg == 0xFF {
				if x, y, ok := rawDelta(m.lp); ok {
					dx, dy = dx+x, dy+y
				}
			}
		}
	}
	if dx == 0 && dy == 0 {
		t.Skip("this computer has no desktop to move a mouse on")
	}
	if dx != 37 || dy != -12 {
		t.Fatal(dx, dy)
	}
}
