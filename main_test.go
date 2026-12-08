package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	ops, e := parseMacro("# hi\nclick\nwait 100\nkey e\nhold W 2000\nclick 0.5 0.5\nmdown 0.1 0.2\nmup 0.3 0.4")
	if e != nil || len(ops) != 3+1+3+3+3+2 {
		t.Fatal(len(ops), e)
	}
	for _, s := range []string{"", "run calc.exe", "key WIN", "key ALT", "wait -1", "wait x", "click 2 0", "click NaN 0", "hold W"} {
		if _, e := parseMacro(s); e == nil {
			t.Error("accepted", s)
		}
	}
}

type fake struct {
	mu            sync.Mutex
	focus         bool
	down          map[uint16]bool
	presses       int
	x             float64
	dx, dy, wheel int
}

func (f *fake) Key(vk uint16, d bool) {
	f.mu.Lock()
	f.down[vk] = d
	if d {
		f.presses++
	}
	f.mu.Unlock()
}
func (f *fake) held() bool                               { f.mu.Lock(); defer f.mu.Unlock(); return f.down['W'] }
func (f *fake) Button(int, bool, bool, float64, float64) {}
func (f *fake) Move(x, y float64)                        { f.mu.Lock(); f.x = x; f.mu.Unlock() }
func (f *fake) Turn(dx, dy int)                          { f.mu.Lock(); f.dx += dx; f.dy += dy; f.mu.Unlock() }
func (f *fake) Scroll(n int)                             { f.mu.Lock(); f.wheel += n; f.mu.Unlock() }
func (f *fake) RobloxFocused() bool                      { f.mu.Lock(); defer f.mu.Unlock(); return f.focus }

func wait(t *testing.T, p *player) string {
	for i := 0; i < 200; i++ {
		if n, m := p.status(); n == "" {
			return m
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never ended")
	return ""
}

func TestPlayer(t *testing.T) {
	ops, _ := parseMacro("hold W 5000")
	run := func(act func(*fake, *player)) (*fake, string) {
		f, p := &fake{focus: true, down: map[uint16]bool{}}, &player{}
		p.start(f, "m", ops, 1, 1, time.Second, nil)
		if p.start(f, "m2", ops, 0, 1, time.Second, nil) {
			t.Error("two macros at once")
		}
		time.Sleep(80 * time.Millisecond)
		if !f.held() {
			t.Error("W not held")
		}
		act(f, p)
		m := wait(t, p)
		if f.held() {
			t.Error("W stuck down")
		}
		return f, m
	}
	if _, m := run(func(f *fake, p *player) { p.halt(); p.halt() }); m != "Stopped" {
		t.Error(m)
	}
	if _, m := run(func(f *fake, p *player) { f.mu.Lock(); f.focus = false; f.mu.Unlock() }); !strings.Contains(m, "left Roblox") {
		t.Error(m)
	}
	f, p := &fake{down: map[uint16]bool{}}, &player{}
	p.start(f, "m", ops, 1, 1, 100*time.Millisecond, nil)
	if wait(t, p); f.presses != 0 {
		t.Error("typed outside Roblox")
	}
	f.focus = true
	tap, _ := parseMacro("key E")
	p.start(f, "m", tap, 3, 4, time.Second, nil)
	if m := wait(t, p); m != "Finished" || f.presses != 3 {
		t.Error(m, f.presses)
	}
}

func TestLog(t *testing.T) {
	local := t.TempDir()
	dir := filepath.Join(local, "Roblox", "logs")
	store := filepath.Join(local, "Packages", "ROBLOXCORPORATION.ROBLOX_55nm5eh3cm0pr", "LocalCache", "Local", "Roblox", "logs")
	os.MkdirAll(dir, 0o700)
	os.MkdirAll(store, 0o700)
	w := &logWatcher{dirs: logDirs(local)}
	if len(w.dirs) != 2 || w.poll() != 0 {
		t.Fatal(w.dirs)
	}
	add := func(n, s string) {
		f, _ := os.OpenFile(n, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		f.WriteString(s)
		f.Close()
	}
	want := func(p int64) {
		t.Helper()
		if g := w.poll(); g != p {
			t.Fatal(g, "want", p)
		}
	}
	ts := func(m int) string {
		return time.Now().UTC().Add(time.Duration(m) * time.Minute).Format("2006-01-02T15:04:05.000Z")
	}
	main := filepath.Join(dir, "0.700.0_20261208T2100Z_Player_AB_last.log")
	add(main, ts(-30)+",1,2,6 [FLog::Output] ! Joining game 'ab-12' pla")
	want(0)
	add(main, "ce 2753915549 at 10.0.0.1\r\n")
	want(2753915549)
	// a short-lived second log that looks newer must not hide the game
	add(filepath.Join(dir, "0.700.0_20261208T2105Z_Player_CD_last.log"), ts(-25)+",1,2,6 [FLog::Output] starting\n")
	future := time.Now().Add(time.Minute)
	os.Chtimes(filepath.Join(dir, "0.700.0_20261208T2105Z_Player_CD_last.log"), future, future)
	want(2753915549)
	add(filepath.Join(dir, "0.700.0_20261208T2105Z_Studio_XX_last.log"), ts(0)+",1,2,6 [FLog::Output] ! Joining game 'x' place 99999 at 1\n")
	want(2753915549)
	add(main, ts(-20)+",1 [FLog::Network] Time to disconnect replication data: 1\n")
	want(0)
	add(main, ts(-19)+",1,2,6 [FLog::GameJoinLoadTime] Report game_join_loadtime: placeid:920587237, universeid:1, userid:5\n")
	want(920587237)
	add(filepath.Join(store, "1_Player_EF.log"), ts(-5)+",1,2,6 [FLog::Output] ! Joining game 'q' place 142823291 at 1\n")
	want(142823291)
	add(filepath.Join(store, "1_Player_EF.log"), ts(-4)+",1 [FLog::SingleSurfaceApp] leaveUGCGameInternal\n")
	want(0)
}

func TestRecorderRoundTrip(t *testing.T) {
	var r recorder
	r.begin()
	r.add("W", true, "down W")
	r.add("W", true, "down W") // key repeat
	time.Sleep(5 * time.Millisecond)
	r.add("W", false, "up W")
	r.add("F7", false, "up Q") // release with no press
	s := r.finish()
	if strings.Count(s, "down W") != 1 || strings.Contains(s, "Q") {
		t.Fatal(s)
	}
	if _, e := parseMacro(s); e != nil {
		t.Fatal(e)
	}
}

func TestRecordMouse(t *testing.T) {
	var r recorder
	r.begin()
	x, y := .5, .5
	at := func() (float64, float64, bool) { return x, y, true }
	nap := func() { time.Sleep((sampleMs + 5) * time.Millisecond) }
	r.motion(5, 5, at)
	nap()
	x = .6
	r.motion(50, 0, at)
	r.add("r", true, "rdown 0.6000 0.5000")
	nap()
	r.motion(101, -7, at) // camera
	r.motion(9, 0, at)    // not sampled yet, but the release must still write it
	r.add("r", false, "rup 0.6000 0.5000")
	nap()
	r.motion(30, 0, at) // pointer held still by the game
	r.scroll(-2)
	r.add("W", true, "down W")
	s := r.finish()
	ops, e := parseMacro(s)
	if e != nil || !strings.Contains(s, "move 0.6000") || strings.Count(s, "turn") != 3 || !strings.HasSuffix(s, "up W") {
		t.Fatal(e, s)
	}
	f, p := &fake{focus: true, down: map[uint16]bool{}}, &player{}
	p.start(f, "m", ops, 2, 1, time.Second, nil)
	wait(t, p)
	if f.dx != 280 || f.dy != -14 || f.wheel != -4 || f.x != .6 || f.held() {
		t.Fatal(f, s)
	}
	// a long recording stays in time
	ops, _ = parseMacro(strings.Repeat("turn 10 3 20\n", 50))
	began := time.Now()
	p.start(f, "m", ops, 1, 1, time.Second, nil)
	wait(t, p)
	if d := time.Since(began); d < 950*time.Millisecond || d > 1250*time.Millisecond {
		t.Error("took", d)
	}
	for _, bad := range []string{"move 2 0", "move .5", "turn a b", "turn 99999 0", "scroll 0", "scroll", "turn 1 1 -5"} {
		if _, e := parseMacro(bad); e == nil {
			t.Error(bad)
		}
	}
}

func TestRecordSaves(t *testing.T) {
	a := testApp(t)
	if a.record(true, false) == nil {
		t.Fatal("recorded before the warning")
	}
	a.d.AgreeAt = 1
	for i := 0; i < 2; i++ {
		if e := a.record(true, false); e != nil {
			t.Fatal(e)
		}
		a.rec.add("W", true, "down W")
		a.rec.add("W", false, "up W")
		if e := a.record(false, false); e != nil {
			t.Fatal(e)
		}
	}
	m := a.d.Macros
	if len(m) != 2 || m[0].Name == m[1].Name || a.d.Active != m[1].ID || m[1].Loops != 0 {
		t.Fatal(m)
	}
	a.record(true, false)
	if a.record(false, false) == nil || len(a.d.Macros) != 2 {
		t.Fatal("saved nothing")
	}
}

func TestKeepRepeating(t *testing.T) {
	ops, _ := parseMacro("hold W 30")
	f, p := &fake{focus: true, down: map[uint16]bool{}}, &player{}
	focus := func(on bool) { f.mu.Lock(); f.focus = on; f.mu.Unlock() }
	until := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 300; i++ {
			if ok() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		_, m := p.status()
		t.Fatal(what, m)
	}
	p.start(f, "m", ops, 0, 1, time.Second, nil)
	until("repeat", func() bool { n, _ := p.rounds(); return n >= 3 })
	focus(false)
	until("pause", func() bool { _, m := p.status(); return strings.HasPrefix(m, "Paused") && !f.held() })
	n, _ := p.rounds()
	focus(true)
	until("resume", func() bool { x, _ := p.rounds(); return x > n+1 })
	p.loop(false) // finishes this time, then stops
	if e := wait(t, p); e != "Finished" || f.held() {
		t.Fatal(e)
	}
	// turning it on while it plays once
	p.start(f, "m", ops, 1, 1, time.Second, nil)
	p.loop(true)
	until("turned on", func() bool { x, _ := p.rounds(); return x >= 3 })
	focus(false)
	until("pause", func() bool { _, m := p.status(); return strings.HasPrefix(m, "Paused") })
	p.halt()
	if e := wait(t, p); e != "Stopped" {
		t.Fatal(e)
	}
}

func TestLocked(t *testing.T) {
	a := &app{token: "good", path: filepath.Join(t.TempDir(), "d.json")}
	a.load()
	for _, c := range []struct {
		host, tok string
		want      int
	}{{"127.0.0.1:" + port, "good", 200}, {"127.0.0.1:" + port, "bad", 403}, {"127.0.0.1:" + port, "", 403}, {"evil.com", "good", 403}} {
		r := httptest.NewRequest("GET", "/api/state", nil)
		r.Host = c.host
		r.Header.Set("X-RoGrind", c.tok)
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		if w.Code != c.want {
			t.Error(c, w.Code)
		}
	}
}

func TestMacroRules(t *testing.T) {
	a := &app{path: filepath.Join(t.TempDir(), "d.json")}
	a.load()
	if e := a.do(request{Do: "macroSave", Name: "x", Steps: "key E", Speed: 1, Loops: 1, Place: 5}); e != nil {
		t.Fatal(e)
	}
	play := func() string {
		e := a.do(request{Do: "macroPlay", ID: a.d.Macros[0].ID})
		if e == nil {
			return ""
		}
		return e.Error()
	}
	if !strings.Contains(play(), "warning") {
		t.Error("ran before warning")
	}
	a.do(request{Do: "agree"})
	if !strings.Contains(play(), "Join") {
		t.Error("ran with no game")
	}
	a.cur = Recent{Place: 6}
	if !strings.Contains(play(), "different") {
		t.Error("ran in wrong game")
	}
	a.cur.Place = 5
	a.list.Games = []Game{{Place: 5, Name: "G", Macros: "not_allowed"}}
	if !strings.Contains(play(), "doesn't allow") {
		t.Error("ran where banned")
	}
}
