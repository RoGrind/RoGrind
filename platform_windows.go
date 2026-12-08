package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	pSendInput     = user32.NewProc("SendInput")
	pMapKey        = user32.NewProc("MapVirtualKeyW")
	pForeground    = user32.NewProc("GetForegroundWindow")
	pSetForeground = user32.NewProc("SetForegroundWindow")
	pWinPid        = user32.NewProc("GetWindowThreadProcessId")
	pEnum          = user32.NewProc("EnumWindows")
	pVisible       = user32.NewProc("IsWindowVisible")
	pText          = user32.NewProc("GetWindowTextW")
	pClass         = user32.NewProc("GetClassNameW")
	pShow          = user32.NewProc("ShowWindow")
	pSetPos        = user32.NewProc("SetWindowPos")
	pPost          = user32.NewProc("PostMessageW")
	pIconic        = user32.NewProc("IsIconic")
	pClientRect    = user32.NewProc("GetClientRect")
	pToScreen      = user32.NewProc("ClientToScreen")
	pToClient      = user32.NewProc("ScreenToClient")
	pSetCursor     = user32.NewProc("SetCursorPos")
	pCursorPos     = user32.NewProc("GetCursorPos")
	pRawReg        = user32.NewProc("RegisterRawInputDevices")
	pRawData       = user32.NewProc("GetRawInputData")
	pWinRect       = user32.NewProc("GetWindowRect")
	pMonitor       = user32.NewProc("MonitorFromWindow")
	pMonitorInfo   = user32.NewProc("GetMonitorInfoW")
	pWinDpi        = user32.NewProc("GetDpiForWindow")
	pGetMsg        = user32.NewProc("GetMessageW")
	pDispatch      = user32.NewProc("DispatchMessageW")
	pPostThread    = user32.NewProc("PostThreadMessageW")
	pPeek          = user32.NewProc("PeekMessageW")
	pRegHot        = user32.NewProc("RegisterHotKey")
	pUnregHot      = user32.NewProc("UnregisterHotKey")
	pSetHook       = user32.NewProc("SetWindowsHookExW")
	pUnhook        = user32.NewProc("UnhookWindowsHookEx")
	pNextHook      = user32.NewProc("CallNextHookEx")
	pCreateWin     = user32.NewProc("CreateWindowExW")
	pLoadIcon      = user32.NewProc("LoadIconW")
	pMsgBox        = user32.NewProc("MessageBoxW")
	pDpi           = user32.NewProc("SetProcessDpiAwarenessContext")
	pThreadID      = kernel32.NewProc("GetCurrentThreadId")
	pOpenProc      = kernel32.NewProc("OpenProcess")
	pCloseHandle   = kernel32.NewProc("CloseHandle")
	pImageName     = kernel32.NewProc("QueryFullProcessImageNameW")
	pModule        = kernel32.NewProc("GetModuleHandleW")
	pNotify        = shell32.NewProc("Shell_NotifyIconW")
)

var (
	theApp   *app
	uiThread atomic.Uint32
)

const (
	cmdRecOn = 0x8001 + iota
	cmdRecOff
	cmdPanicOn
	cmdPanicOff
)

func wstr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

func fatal(s string) {
	pMsgBox.Call(0, uintptr(unsafe.Pointer(wstr(s))), uintptr(unsafe.Pointer(wstr("RoGrind"))), 0x10)
}

// ---- finding windows ----

func winPid(h uintptr) uint32 {
	var pid uint32
	pWinPid.Call(h, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func exeName(pid uint32) string { return processes()[pid] }

// isRoblox knows the Roblox player by its program name.
func isRoblox(name string) bool {
	return name == "robloxplayerbeta.exe" || name == "windows10universal.exe" || name == "roblox.exe"
}

var (
	procMu   sync.Mutex
	procAt   time.Time
	procList map[uint32]string
)

// processes lists running programs without having to open any of them.
func processes() map[uint32]string {
	procMu.Lock()
	defer procMu.Unlock()
	if time.Since(procAt) < time.Second && procList != nil {
		return procList
	}
	out := map[uint32]string{}
	if h, e := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0); e == nil {
		var p syscall.ProcessEntry32
		p.Size = uint32(unsafe.Sizeof(p))
		for e = syscall.Process32First(h, &p); e == nil; e = syscall.Process32Next(h, &p) {
			out[p.ProcessID] = strings.ToLower(syscall.UTF16ToString(p.ExeFile[:]))
		}
		syscall.CloseHandle(h)
	}
	procAt, procList = time.Now(), out
	return out
}

// robloxWindow returns the window in front, if it's Roblox.
func robloxWindow() uintptr {
	h, _, _ := pForeground.Call()
	if h == 0 || !isRoblox(exeName(winPid(h))) {
		return 0
	}
	return h
}

var (
	enumMu sync.Mutex
	enumFn func(h uintptr) bool
	enumCb = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if enumFn(h) {
			return 1
		}
		return 0
	})
)

func eachWindow(f func(h uintptr) bool) {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumFn = func(h uintptr) bool {
		if v, _, _ := pVisible.Call(h); v == 0 {
			return true
		}
		return f(h)
	}
	pEnum.Call(enumCb, 0)
}

func robloxRunning() bool {
	for _, n := range processes() {
		if isRoblox(n) {
			return true
		}
	}
	return false
}

// robloxMain finds Roblox's window even when it isn't in front.
func robloxMain() (win uintptr) {
	eachWindow(func(h uintptr) bool {
		if isRoblox(exeName(winPid(h))) {
			win = h
		}
		return win == 0
	})
	return
}

func robloxReady() bool { return robloxMain() != 0 }

func discordOpen(i int) (io.ReadWriteCloser, error) {
	return os.OpenFile(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i), os.O_RDWR, 0)
}

// ---- the small window at the side, for recording and playing macros ----

const miniW, miniH = 330, 210

var (
	miniMu   sync.Mutex
	miniOn   bool
	miniBack rect
)

func dpi(h uintptr) float64 {
	if d, _, _ := pWinDpi.Call(h); d > 0 {
		return float64(d) / 96
	}
	return 1
}

// miniWindow shrinks RoGrind to the right side, above the game, or puts it back where it was.
func miniWindow(on, pin, focus bool) {
	miniMu.Lock()
	defer miniMu.Unlock()
	h, game := ourWindow(), robloxMain()
	if on && h != 0 {
		if !miniOn {
			if m, _, _ := pIconic.Call(h); m != 0 {
				pShow.Call(h, 4) // show without taking focus
			}
			pWinRect.Call(h, uintptr(unsafe.Pointer(&miniBack)))
			pShow.Call(h, 4)
			miniOn = true
		}
		near := h
		if game != 0 {
			near = game
		}
		mi := struct {
			size       uint32
			whole, use rect
			flags      uint32
		}{size: 40}
		mon, _, _ := pMonitor.Call(near, 2)
		pMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi)))
		k := dpi(near)
		w, t := int32(miniW*k), int32(miniH*k)
		x, y := mi.use.R-w-int32(12*k), mi.use.T+(mi.use.B-mi.use.T-t)/2
		pSetPos.Call(h, ^uintptr(0), uintptr(x), uintptr(y), uintptr(w), uintptr(t), 0x50)
	}
	if on && focus && game != 0 && robloxWindow() == 0 {
		if m, _, _ := pIconic.Call(game); m != 0 {
			pShow.Call(game, 9)
		}
		// Windows only lets an app that just got input switch windows
		device{}.Key(0x12, true)
		pSetForeground.Call(game)
		device{}.Key(0x12, false)
	}
	if !on && miniOn {
		miniOn = false
		if h == 0 {
			return
		}
		after := ^uintptr(1)
		if pin {
			after = ^uintptr(0)
		}
		b := miniBack
		pSetPos.Call(h, after, uintptr(b.L), uintptr(b.T), uintptr(b.R-b.L), uintptr(b.B-b.T), 0x10)
		if g := robloxWindow(); g != 0 && !pin { // stay behind the game
			pSetPos.Call(h, g, 0, 0, 0, 0, 0x13)
		}
	}
}

// grow fixes a window that was closed while it was small.
func grow(h uintptr) {
	miniMu.Lock()
	defer miniMu.Unlock()
	var r rect
	pWinRect.Call(h, uintptr(unsafe.Pointer(&r)))
	if k := dpi(h); !miniOn && float64(r.R-r.L) < 560*k {
		pSetPos.Call(h, 0, 0, 0, uintptr(1120*k), uintptr(780*k), 0x16)
	}
}

func ourWindow() (win uintptr) {
	eachWindow(func(h uintptr) bool {
		var t, c [64]uint16
		pText.Call(h, uintptr(unsafe.Pointer(&t[0])), 64)
		if syscall.UTF16ToString(t[:]) != "RoGrind" {
			return true
		}
		pClass.Call(h, uintptr(unsafe.Pointer(&c[0])), 64)
		if strings.HasPrefix(syscall.UTF16ToString(c[:]), "Chrome_WidgetWin") {
			win = h
			return false
		}
		return true
	})
	return
}

// ---- RoGrind's window ----

func openWindow(url string) {
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			exe := filepath.Join(base, rel)
			if _, e := os.Stat(exe); base == "" || e != nil {
				continue
			}
			c := exec.Command(exe, "--app="+url, "--window-size=1120,780", "--no-first-run", "--no-default-browser-check",
				"--user-data-dir="+filepath.Join(os.Getenv("LocalAppData"), "RoGrind", "window"))
			if c.Start() == nil {
				go c.Wait()
				return
			}
		}
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func topmost(h uintptr, on bool) {
	after := ^uintptr(1) // -2: not on top
	if on {
		after = ^uintptr(0) // -1: on top
	}
	pSetPos.Call(h, after, 0, 0, 0, 0, 0x13) // no size, no move, no focus
}

func pinWindow(on bool) {
	if h := ourWindow(); h != 0 {
		topmost(h, on)
	}
}

func showWindow(url string, pin bool) {
	if h := ourWindow(); h != 0 {
		if m, _, _ := pIconic.Call(h); m != 0 {
			pShow.Call(h, 9)
		}
		topmost(h, pin)
		pSetForeground.Call(h)
		return
	}
	openWindow(url)
	go func() {
		for i := 1; i <= 90; i++ {
			time.Sleep(200 * time.Millisecond)
			if i%30 == 0 && i < 90 && ourWindow() == 0 {
				openWindow(url) // the browser sometimes misses the first try
			}
			if h := ourWindow(); h != 0 {
				miniMu.Lock()
				miniOn = false
				miniMu.Unlock()
				grow(h)
				topmost(h, pin)
				brand(h)
				return
			}
		}
	}()
}

// closeWindow closes a window left by an older run, which can't talk to this one.
func closeWindow() {
	for i := 0; i < 20; i++ {
		h := ourWindow()
		if h == 0 {
			return
		}
		pPost.Call(h, 0x10, 0, 0)
		time.Sleep(100 * time.Millisecond)
	}
}

// restart opens the new version and makes sure it stays open.
func restart(exe string) error {
	c := exec.Command(exe, "--updated")
	if e := c.Start(); e != nil {
		return e
	}
	died := make(chan struct{})
	go func() { c.Wait(); close(died) }()
	select {
	case <-died:
		return errors.New("The new version closed right away")
	case <-time.After(2 * time.Second):
		return nil
	}
}

func toggleWindow(url string, pin bool) {
	if h := ourWindow(); h != 0 {
		if m, _, _ := pIconic.Call(h); m == 0 {
			pShow.Call(h, 6)
			return
		}
	}
	showWindow(url, pin)
}

func openLink(u string) { exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start() }

func openRoblox(place int64) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", fmt.Sprintf("roblox://experiences/start?placeId=%d", place)).Start()
}

// ---- sending input: ordinary Windows key presses and clicks ----

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }
type mouseInput struct {
	typ, _             uint32
	dx, dy             int32
	data, flags, time_ uint32
	_                  uint32
	extra              uintptr
}
type keyInput struct {
	typ, _       uint32
	vk, scan     uint16
	flags, time_ uint32
	_            uint32
	extra        uintptr
	_            [8]byte
}

type device struct{}

func (device) RobloxFocused() bool { return robloxWindow() != 0 }

func (device) Key(vk uint16, down bool) {
	sc, _, _ := pMapKey.Call(uintptr(vk), 0)
	k := keyInput{typ: 1, scan: uint16(sc), flags: 8}
	if vk >= 0x25 && vk <= 0x28 {
		k.flags |= 1
	}
	if !down {
		k.flags |= 2
	}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&k)), unsafe.Sizeof(k))
}

// pointTo moves the pointer to a spot in the Roblox window.
func pointTo(h uintptr, x, y float64) {
	var r rect
	pClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	p := point{int32(x * float64(r.R)), int32(y * float64(r.B))}
	pToScreen.Call(h, uintptr(unsafe.Pointer(&p)))
	pSetCursor.Call(uintptr(p.X), uintptr(p.Y))
	mouse(1, 1) // nudge so Roblox notices the cursor moved
	mouse(1, -1)
}

func (device) Move(x, y float64) {
	if h := robloxWindow(); h != 0 {
		pointTo(h, x, y)
	}
}

func (device) Turn(dx, dy int) {
	m := mouseInput{flags: 1, dx: int32(dx), dy: int32(dy)}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m))
}

func (device) Scroll(n int) {
	m := mouseInput{flags: 0x800, data: uint32(int32(n * 120))}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m))
}

func mouse(flags uint32, dx int32) {
	m := mouseInput{flags: flags, dx: dx}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m))
}

func (device) Button(btn int, down, at bool, x, y float64) {
	if at {
		h := robloxWindow()
		if h == 0 && down {
			return
		}
		if h != 0 {
			pointTo(h, x, y)
			time.Sleep(10 * time.Millisecond)
		}
	}
	f := uint32(2)
	if btn == 1 {
		f = 8
	}
	if !down {
		f <<= 1
	}
	mouse(f, 0)
}

// ---- recording: hooks exist only while recording, and only Roblox counts ----

type kbHook struct {
	vk, scan, flags, time_ uint32
	extra                  uintptr
}
type msHook struct {
	pt                 point
	data, flags, time_ uint32
	extra              uintptr
}

var kbCb = syscall.NewCallback(func(code int32, wp uintptr, k *kbHook) uintptr {
	if code >= 0 && k.flags&0x10 == 0 {
		if n := keyName(uint16(k.vk)); n != "" && robloxWindow() != 0 {
			down := wp == 0x100 || wp == 0x104
			line := "up " + n
			if down {
				line = "down " + n
			}
			theApp.rec.add(n, down, line)
		}
	}
	r, _, _ := pNextHook.Call(0, uintptr(code), wp, uintptr(unsafe.Pointer(k)))
	return r
})

var msCb = syscall.NewCallback(func(code int32, wp uintptr, m *msHook) uintptr {
	names := map[uintptr]string{0x201: "mdown", 0x202: "mup", 0x204: "rdown", 0x205: "rup"}
	if code >= 0 && wp != 0x200 && m.flags&1 == 0 {
		if wp == 0x20A && robloxWindow() != 0 {
			wheel += int(int16(m.data >> 16))
			theApp.rec.scroll(wheel / 120)
			wheel %= 120
		}
		if n := names[wp]; n != "" {
			if h := robloxWindow(); h != 0 {
				p := m.pt
				var r rect
				pToClient.Call(h, uintptr(unsafe.Pointer(&p)))
				pClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
				up := strings.HasSuffix(n, "up")
				if up || p.X >= 0 && p.Y >= 0 && p.X < r.R && p.Y < r.B {
					p.X, p.Y = max(0, min(p.X, r.R-1)), max(0, min(p.Y, r.B-1))
					theApp.rec.add(n[:1], !up,
						fmt.Sprintf("%s %.4f %.4f", n, float64(p.X)/float64(r.R), float64(p.Y)/float64(r.B)))
				}
			}
		}
	}
	r, _, _ := pNextHook.Call(0, uintptr(code), wp, uintptr(unsafe.Pointer(m)))
	return r
})

var wheel int

// rawMouse asks Windows for how far the mouse itself moves. That's the only way to see the camera
// turning, because Roblox holds the pointer still while you do it.
func rawMouse(hwnd uintptr, on bool) {
	d := struct {
		page, usage uint16
		flags       uint32
		hwnd        uintptr
	}{1, 2, 0x100, hwnd}
	if !on {
		d.flags, d.hwnd = 1, 0
	}
	pRawReg.Call(uintptr(unsafe.Pointer(&d)), 1, unsafe.Sizeof(d))
}

func rawDelta(lp uintptr) (dx, dy int, ok bool) {
	var b struct {
		typ, size    uint32
		dev, wp      uintptr
		flags, _     uint16
		btns, rawBtn uint32
		dx, dy       int32
		extra        uint32
	}
	n := uint32(unsafe.Sizeof(b))
	r, _, _ := pRawData.Call(lp, 0x10000003, uintptr(unsafe.Pointer(&b)), uintptr(unsafe.Pointer(&n)), 24)
	if int32(r) <= 0 || b.typ != 0 || b.flags&1 != 0 || b.dx == 0 && b.dy == 0 {
		return 0, 0, false
	}
	return int(b.dx), int(b.dy), true
}

func rawMove(lp uintptr) {
	dx, dy, ok := rawDelta(lp)
	if !ok {
		return
	}
	h := robloxWindow()
	if h == 0 {
		return
	}
	theApp.rec.motion(dx, dy, func() (float64, float64, bool) {
		var p point
		var r rect
		pCursorPos.Call(uintptr(unsafe.Pointer(&p)))
		pToClient.Call(h, uintptr(unsafe.Pointer(&p)))
		pClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
		if p.X < 0 || p.Y < 0 || p.X >= r.R || p.Y >= r.B {
			return 0, 0, false
		}
		return float64(p.X) / float64(r.R), float64(p.Y) / float64(r.B), true
	})
}

func post(cmd uintptr) { pPostThread.Call(uintptr(uiThread.Load()), cmd, 0, 0) }

func recordHooks(on bool) {
	if on {
		post(cmdRecOn)
	} else {
		post(cmdRecOff)
	}
}

func panicKey(on bool) {
	if on {
		post(cmdPanicOn)
	} else {
		post(cmdPanicOff)
	}
}

// ---- notifications ----

type notifyIcon struct {
	size          uint32
	hwnd          uintptr
	id, flags, cb uint32
	icon          uintptr
	tip           [128]uint16
	state, mask   uint32
	info          [256]uint16
	ver           uint32
	title         [64]uint16
	infoFlags     uint32
	guid          [16]byte
	balloon       uintptr
}

var (
	trayMu sync.Mutex
	tray   notifyIcon
)

func setText(dst []uint16, s string) {
	clear(dst)
	u, _ := syscall.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	copy(dst[:len(dst)-1], u)
}

func notify(title, text string) {
	trayMu.Lock()
	defer trayMu.Unlock()
	if text == "" {
		text = "RoGrind"
	}
	n := tray
	n.flags = 0x10
	n.infoFlags = 1
	setText(n.title[:], title)
	setText(n.info[:], text)
	pNotify.Call(1, uintptr(unsafe.Pointer(&n)))
}

func quitApp() {
	miniWindow(false, false, false)
	closeWindow()
	trayMu.Lock()
	pNotify.Call(2, uintptr(unsafe.Pointer(&tray)))
	os.Exit(0)
}

// ---- main loop ----

type winMsg struct {
	hwnd   uintptr
	msg    uint32
	wp, lp uintptr
	time_  uint32
	pt     point
	_      uint32
}

func runPlatform(a *app) {
	runtime.LockOSThread()
	theApp = a
	pDpi.Call(^uintptr(3)) // per-monitor, so click spots line up
	id, _, _ := pThreadID.Call()
	var m winMsg
	pPeek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // makes the message queue
	uiThread.Store(uint32(id))

	hwnd, _, _ := pCreateWin.Call(0, uintptr(unsafe.Pointer(wstr("Static"))), uintptr(unsafe.Pointer(wstr("RoGrindTray"))), 0, 0, 0, 0, 0, 0, 0, 0, 0)
	mod, _, _ := pModule.Call(0)
	icon, _, _ := pLoadIcon.Call(mod, 1)
	if icon == 0 {
		icon, _, _ = pLoadIcon.Call(0, 32512)
	}
	trayMu.Lock()
	tray = notifyIcon{hwnd: hwnd, id: 1, flags: 2 | 4, icon: icon}
	tray.size = uint32(unsafe.Sizeof(tray))
	setText(tray.tip[:], "RoGrind (F8 to open)")
	pNotify.Call(0, uintptr(unsafe.Pointer(&tray)))
	trayMu.Unlock()

	keys := map[uintptr]string{1: "play", 2: "record", 3: "window", 4: "panic"}
	var taken []string
	for i, vk := range []uintptr{0x75, 0x76, 0x77} { // F6 F7 F8
		if ok, _, _ := pRegHot.Call(0, uintptr(i+1), 0x4000, vk); ok == 0 {
			taken = append(taken, fmt.Sprintf("F%d", i+6))
		}
	}
	if len(taken) > 0 {
		a.mu.Lock()
		a.warn = "Another app is using " + strings.Join(taken, ", ") + ", so it won't work in RoGrind."
		a.mu.Unlock()
	}
	a.mu.Lock()
	pin := a.d.Pin
	a.mu.Unlock()
	closeWindow()
	if len(os.Args) < 2 || os.Args[1] != "--quiet" {
		showWindow(a.url(), pin)
	}

	var kh, mh uintptr
	for {
		r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		switch m.msg {
		case 0x312:
			if k := keys[m.wp]; k != "" {
				go a.hotkey(k)
			}
		case 0xFF:
			rawMove(m.lp)
		case cmdRecOn:
			if kh == 0 {
				kh, _, _ = pSetHook.Call(13, kbCb, mod, 0)
				mh, _, _ = pSetHook.Call(14, msCb, mod, 0)
				wheel = 0
				rawMouse(hwnd, true)
			}
		case cmdRecOff:
			if kh != 0 {
				pUnhook.Call(kh)
			}
			if mh != 0 {
				pUnhook.Call(mh)
			}
			kh, mh = 0, 0
			rawMouse(hwnd, false)
		case cmdPanicOn:
			if ok, _, _ := pRegHot.Call(0, 4, 0x4000, 0x23); ok == 0 { // End
				a.play.halt()
				go notify("Macro stopped", "Another app is using the End key, so the panic key wouldn't work.")
			}
		case cmdPanicOff:
			pUnregHot.Call(0, 4)
		}
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
