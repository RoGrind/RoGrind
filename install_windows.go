package main

import (
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	pRegSet     = advapi32.NewProc("RegSetKeyValueW")
	pRegGet     = advapi32.NewProc("RegGetValueW")
	pRegDelVal  = advapi32.NewProc("RegDeleteKeyValueW")
	pRegDelTree = advapi32.NewProc("RegDeleteTreeW")
	pCoInit     = ole32.NewProc("CoInitializeEx")
	pCoUninit   = ole32.NewProc("CoUninitialize")
	pCoCreate   = ole32.NewProc("CoCreateInstance")
	pFolder     = shell32.NewProc("SHGetFolderPathW")
	pWinProps   = shell32.NewProc("SHGetPropertyStoreForWindow")
)

const (
	hkcu   = uintptr(syscall.HKEY_CURRENT_USER)
	runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	unKey  = `Software\Microsoft\Windows\CurrentVersion\Uninstall\RoGrind`
	appID  = "RoGrind.App"
)

func installedExe() string {
	return filepath.Join(os.Getenv("LocalAppData"), "Programs", "RoGrind", "RoGrind.exe")
}

func isInstalled() bool {
	exe, e := os.Executable()
	return e == nil && strings.EqualFold(exe, installedExe())
}

// ---- registry, only ever this user's own settings ----

func ptr(s string) uintptr { return uintptr(unsafe.Pointer(wstr(s))) }

func regText(key, name, val string) bool {
	u, _ := syscall.UTF16FromString(val)
	r, _, _ := pRegSet.Call(hkcu, ptr(key), ptr(name), 1, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	return r == 0
}

func regNum(key, name string, v uint32) {
	pRegSet.Call(hkcu, ptr(key), ptr(name), 4, uintptr(unsafe.Pointer(&v)), 4)
}

func startupOn() bool {
	var n uint32
	r, _, _ := pRegGet.Call(hkcu, ptr(runKey), ptr("RoGrind"), 2, 0, 0, uintptr(unsafe.Pointer(&n)))
	return r == 0
}

func setStartup(on bool) error {
	if !on {
		pRegDelVal.Call(hkcu, ptr(runKey), ptr("RoGrind"))
	} else if !isInstalled() || !regText(runKey, "RoGrind", `"`+installedExe()+`" --quiet`) {
		return errors.New("Install RoGrind first")
	}
	return nil
}

// register lists RoGrind in Windows' installed apps.
func register() bool {
	exe := installedExe()
	ok := regText(unKey, "DisplayName", "RoGrind")
	ok = regText(unKey, "UninstallString", `"`+exe+`" --uninstall`) && ok
	regText(unKey, "QuietUninstallString", `"`+exe+`" --uninstall --silent`)
	regText(unKey, "DisplayIcon", exe)
	regText(unKey, "DisplayVersion", version)
	regText(unKey, "Publisher", "RoGrind")
	regText(unKey, "InstallLocation", filepath.Dir(exe))
	regNum(unKey, "NoModify", 1)
	regNum(unKey, "NoRepair", 1)
	return ok
}

// ---- shortcuts ----

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	clsLink     = guid{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidLink     = guid{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidFile     = guid{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidProps    = guid{0x886D8EEB, 0x8CF2, 0x4446, [8]byte{0x8D, 0x02, 0xCD, 0xBA, 0x1D, 0xBD, 0xCF, 0x99}}
	fmtAppModel = guid{0x9F4C2855, 0x9F79, 0x4B39, [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}
)

type comObj struct{ vt *[32]uintptr }

// call runs a COM method by its slot number.
func (o *comObj) call(slot int, args ...uintptr) bool {
	r, _, _ := syscall.SyscallN(o.vt[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return int32(r) >= 0
}

func withCOM(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pCoInit.Call(0, 2); int32(r) >= 0 {
		defer pCoUninit.Call()
	}
	f()
}

func shortcut(path, target string) (ok bool) {
	withCOM(func() {
		var l, f *comObj
		r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsLink)), 0, 1, uintptr(unsafe.Pointer(&iidLink)), uintptr(unsafe.Pointer(&l)))
		if int32(r) < 0 || l == nil {
			return
		}
		defer l.call(2)
		ok = l.call(20, ptr(target)) && l.call(9, ptr(filepath.Dir(target))) && l.call(7, ptr("Grind smarter in Roblox"))
		// give the shortcut the same ID as the window, so the taskbar groups them
		var p *comObj
		if l.call(0, uintptr(unsafe.Pointer(&iidProps)), uintptr(unsafe.Pointer(&p))) && p != nil {
			setProp(p, 5, appID)
			p.call(7)
			p.call(2)
		}
		if !ok || !l.call(0, uintptr(unsafe.Pointer(&iidFile)), uintptr(unsafe.Pointer(&f))) || f == nil {
			ok = false
			return
		}
		ok = f.call(6, ptr(path), 1)
		f.call(2)
	})
	return
}

type propKey struct {
	fmt guid
	id  uint32
}
type propVal struct {
	vt      uint16
	_       [3]uint16
	p, rest uintptr
}

func setProp(o *comObj, id uint32, s string) bool {
	k := propKey{fmtAppModel, id}
	w := wstr(s)
	v := propVal{vt: 31, p: uintptr(unsafe.Pointer(w))}
	ok := o.call(6, uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&v)))
	runtime.KeepAlive(w)
	return ok
}

// brand makes the taskbar show the window as RoGrind instead of the browser.
func brand(h uintptr) {
	exe, e := os.Executable()
	if e != nil {
		return
	}
	withCOM(func() {
		var p *comObj
		r, _, _ := pWinProps.Call(h, uintptr(unsafe.Pointer(&iidProps)), uintptr(unsafe.Pointer(&p)))
		if int32(r) < 0 || p == nil {
			return
		}
		defer p.call(2)
		setProp(p, 2, `"`+exe+`"`)
		setProp(p, 4, "RoGrind")
		setProp(p, 3, exe+",0")
		setProp(p, 5, appID)
		p.call(7)
	})
}

func links() (out []string) {
	for _, id := range []uintptr{0x02, 0x10} { // Start menu, desktop
		var b [260]uint16
		if r, _, _ := pFolder.Call(0, id, 0, 0, uintptr(unsafe.Pointer(&b[0]))); r == 0 {
			out = append(out, filepath.Join(syscall.UTF16ToString(b[:]), "RoGrind.lnk"))
		}
	}
	return
}

// ---- install and uninstall ----

func ask(s string) bool {
	r, _, _ := pMsgBox.Call(0, ptr(s), ptr("RoGrind"), 0x24)
	return r == 6
}

// stopRunning closes an open RoGrind so its file can be replaced.
func stopRunning() bool {
	free := func() bool {
		l, e := net.Listen("tcp", "127.0.0.1:"+port)
		if e == nil {
			l.Close()
		}
		return e == nil
	}
	if free() {
		killOld() // anything left that isn't answering
		return true
	}
	r, _ := http.NewRequest("POST", "http://127.0.0.1:"+port+"/quit", nil)
	r.Header.Set("X-RoGrind", "1")
	if res, e := web.Do(r); e == nil {
		res.Body.Close()
	}
	for i := 0; i < 40; i++ {
		if i == 10 {
			killOld() // older versions don't know how to quit when asked
		}
		time.Sleep(200 * time.Millisecond)
		if free() {
			return true
		}
	}
	return false
}

func isOurs(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, "rogrind") && strings.HasSuffix(name, ".exe")
}

// killOld ends any other RoGrind that's still running.
func killOld() {
	h, e := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return
	}
	defer syscall.CloseHandle(h)
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for e = syscall.Process32First(h, &p); e == nil; e = syscall.Process32Next(h, &p) {
		if int(p.ProcessID) == os.Getpid() || !isOurs(syscall.UTF16ToString(p.ExeFile[:])) {
			continue
		}
		if x, e := os.FindProcess(int(p.ProcessID)); e == nil {
			x.Kill()
		}
	}
}

func doInstall() error {
	if !stopRunning() {
		return errors.New("RoGrind couldn't close the old version. Restart your PC, then run this again before opening RoGrind.")
	}
	self, e := os.Executable()
	if e != nil {
		return e
	}
	b, e := os.ReadFile(self)
	if e != nil {
		return e
	}
	exe := installedExe()
	if e := os.MkdirAll(filepath.Dir(exe), 0o755); e != nil {
		return errors.New("Couldn't create RoGrind's folder.")
	}
	if e := os.WriteFile(exe+".new", b, 0o755); e != nil {
		return errors.New("Couldn't copy RoGrind.")
	}
	os.Remove(exe + ".old")
	os.Rename(exe, exe+".old")
	if e := os.Rename(exe+".new", exe); e != nil {
		os.Rename(exe+".old", exe)
		return errors.New("Couldn't copy RoGrind. Close it and try again.")
	}
	if !register() {
		return errors.New("Couldn't add RoGrind to your apps list.")
	}
	for _, l := range links() {
		if !shortcut(l, exe) {
			return errors.New("RoGrind is installed, but a shortcut couldn't be made.")
		}
	}
	return exec.Command(exe, "--updated").Start()
}

func doUninstall(wipe bool) error {
	if !stopRunning() {
		return errors.New("RoGrind is still open. Quit it, then try again.")
	}
	for _, l := range links() {
		os.Remove(l)
	}
	setStartup(false)
	pRegDelTree.Call(hkcu, ptr(unKey))
	if wipe {
		time.Sleep(time.Second) // let its window finish closing
		os.RemoveAll(filepath.Join(os.Getenv("LocalAppData"), "RoGrind"))
	}
	// a running program can't delete itself, so move it to Temp for Windows to clean up
	exe := installedExe()
	gone := filepath.Join(os.TempDir(), "RoGrind-removed-"+newID()+".tmp")
	if os.Rename(exe, gone) != nil {
		return errors.New("Almost done. Delete this file to finish: " + exe)
	}
	os.Remove(gone) // works unless it's the copy running right now
	os.Remove(exe + ".old")
	os.Remove(filepath.Dir(exe))
	return nil
}

// setup handles installing and uninstalling. It returns true if the app shouldn't start.
func setup() bool {
	has := func(f string) bool {
		for _, a := range os.Args[1:] {
			if a == f {
				return true
			}
		}
		return false
	}
	exe, _ := os.Executable()
	silent := has("--silent")
	end := func(e error) {
		if e == nil {
			return
		}
		if silent {
			os.Exit(1)
		}
		fatal(e.Error())
	}
	switch {
	case has("--uninstall"):
		if silent {
			end(doUninstall(false))
		} else if ask("Uninstall RoGrind?") {
			end(doUninstall(ask("Also delete your saved timers, goals, macros and stats?")))
		}
		return true
	case has("--install") || strings.HasPrefix(strings.ToLower(filepath.Base(exe)), "rogrind-setup"):
		if silent || ask("Install RoGrind?\n\nIt adds RoGrind to your Start menu and desktop. You don't need an admin password.") {
			end(doInstall())
		}
		return true
	}
	if in := installedExe(); !isInstalled() && exists(in) {
		// an old download was opened: use the installed app instead
		stopRunning()
		if exec.Command(in, "--updated").Start() == nil {
			return true
		}
	}
	if isInstalled() {
		register() // keeps the version right after an update
	}
	return false
}

// ---- keeping the sign-in safe: only this Windows user can unlock it ----

var (
	crypt32    = syscall.NewLazyDLL("crypt32.dll")
	pProtect   = crypt32.NewProc("CryptProtectData")
	pUnprotect = crypt32.NewProc("CryptUnprotectData")
)

type blob struct {
	n uint32
	p *byte
}

func dpapi(p *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, errors.New("empty")
	}
	b, out := blob{uint32(len(in)), &in[0]}, blob{}
	if r, _, e := p.Call(uintptr(unsafe.Pointer(&b)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out))); r == 0 {
		return nil, e
	}
	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(out.p)))
	return append([]byte{}, unsafe.Slice(out.p, out.n)...), nil
}

func seal(b []byte) ([]byte, error)   { return dpapi(pProtect, b) }
func unseal(b []byte) ([]byte, error) { return dpapi(pUnprotect, b) }
