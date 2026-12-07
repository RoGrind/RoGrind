package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T) *app {
	a := &app{path: filepath.Join(t.TempDir(), "d.json")}
	a.load()
	return a
}

func TestStats(t *testing.T) {
	a := testApp(t)
	now := time.Date(2026, 12, 7, 20, 0, 0, 0, time.Local)
	s := &a.d.Stats
	for _, back := range []int{1, 2, 3, 5} {
		s.add(now.AddDate(0, 0, -back), 5, 600)
	}
	v := s.view(now)
	if v["streak"] != 3 || v["best"] != 3 || v["all"] != int64(2400) {
		t.Fatal(v)
	}
	s.add(now, 6, 120)
	if v = s.view(now); v["streak"] != 4 || v["today"] != int64(120) || v["games"] != 2 {
		t.Fatal(v)
	}
}

func TestGoalGuessAndPhone(t *testing.T) {
	got := make(chan string, 9)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- string(b)
	}))
	defer srv.Close()
	phoneURL = srv.URL
	a := testApp(t)
	a.cur = Recent{Place: 5, Name: "G"}
	a.do(request{Do: "phoneOn"})
	a.do(request{Do: "goalAdd", Name: "Coins", Target: 1000, Place: 5})
	a.mu.Lock()
	a.d.Goals[0].Played = 100
	a.mu.Unlock()
	id := a.d.Goals[0].ID
	a.do(request{Do: "goalSet", ID: id, Now: 500})
	want := func(s string) {
		t.Helper()
		select {
		case g := <-got:
			if !strings.Contains(g, s) || !strings.Contains(g, a.d.Phone.Topic) {
				t.Fatal(g)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("phone got nothing for", s)
		}
	}
	a.mu.Lock()
	a.second(time.Now(), 90)
	if a.d.Goals[0].Guessed {
		t.Error("too early")
	}
	a.second(time.Now(), 10)
	a.second(time.Now(), 10)
	a.mu.Unlock()
	want("probably reached")
	a.do(request{Do: "goalSet", ID: id, Now: 1000})
	want("Goal reached")
	a.do(request{Do: "phoneSkip", Name: "goals", On: false})
	a.do(request{Do: "goalSet", ID: id, Now: 1})
	a.do(request{Do: "goalSet", ID: id, Now: 1000})
	time.Sleep(100 * time.Millisecond)
	if len(got) != 0 {
		t.Error("sent a muted or repeated alert")
	}
}

func TestPresets(t *testing.T) {
	a := testApp(t)
	for _, g := range a.list.Games {
		for _, m := range g.Preset.Macros {
			if _, e := parseMacro(m.Steps); e != nil {
				t.Error(g.Name, m.Name, e)
			}
		}
		if e := a.do(request{Do: "preset", Place: g.Place}); e != nil {
			t.Error(g.Name, e)
		}
		if a.do(request{Do: "preset", Place: g.Place}) == nil {
			t.Error(g.Name, "added twice")
		}
	}
	for k := range a.list.Kinds {
		if e := a.do(request{Do: "preset", Place: 99, Name: k}); e != nil {
			t.Error(k, e)
		}
	}
	if len(a.list.Kinds) == 0 {
		t.Error("no general presets")
	}
}

func TestQR(t *testing.T) {
	q := qrCode("https://ntfy.sh/" + newTopic())
	if len(q) != 29 {
		t.Fatal()
	}
	if f := os.Getenv("QR_OUT"); f != "" {
		os.WriteFile(f, []byte(strings.Join(qrCode("https://ntfy.sh/rogrind-abcdefghjkmnpq"), "\n")), 0o600)
	}
}
