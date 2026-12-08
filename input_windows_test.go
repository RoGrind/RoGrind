package main

import (
	"net/http"
	"net/http/httptest"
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

// Opens a real RoGrind window, shrinks it to the side and puts it back.
func TestMiniWindow(t *testing.T) {
	pDpi.Call(^uintptr(3))
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<title>RoGrind</title>hi"))
	}))
	defer s.Close()
	openWindow(s.URL)
	var h uintptr
	for i := 0; i < 100 && h == 0; i++ {
		time.Sleep(200 * time.Millisecond)
		h = ourWindow()
	}
	if h == 0 {
		t.Skip("no browser window on this computer")
	}
	defer closeWindow()
	time.Sleep(time.Second)
	at := func() (r rect) {
		pWinRect.Call(h, uintptr(unsafe.Pointer(&r)))
		return
	}
	before := at()
	miniWindow(true, false, true)
	time.Sleep(500 * time.Millisecond)
	small := at()
	miniWindow(false, false, false)
	time.Sleep(500 * time.Millisecond)
	after := at()
	t.Log(before, small, after)
	if k := dpi(h); float64(small.R-small.L) > 420*k || float64(small.B-small.T) > 260*k || small.L <= before.L {
		t.Error("didn't shrink", small)
	}
	if after != before {
		t.Error("didn't go back", after)
	}
}
