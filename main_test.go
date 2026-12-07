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
	mu      sync.Mutex
	focus   bool
	down    map[uint16]bool
	presses int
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
		p.start(f, "m", ops, 0, 1, time.Second, nil)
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
	w := &logWatcher{dir: t.TempDir()}
	if w.poll() != 0 {
		t.Fatal()
	}
	n := filepath.Join(w.dir, "0.650_2026_Player_AB_last.log")
	add := func(s string) {
		f, _ := os.OpenFile(n, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		f.WriteString(s)
		f.Close()
	}
	add("x\n2026 [FLog::Output] ! Joining game 'ab-12' pla")
	if w.poll() != 0 {
		t.Fatal("half line")
	}
	add("ce 2753915549 at 10.0.0.1\n")
	if p := w.poll(); p != 2753915549 {
		t.Fatal(p)
	}
	add("[FLog::Network] Time to disconnect replication data: 1\n")
	if w.poll() != 0 {
		t.Fatal("still in game")
	}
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
