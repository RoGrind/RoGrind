package main

import (
	"strings"
	"testing"
	"time"
)

func TestLive(t *testing.T) {
	a := testApp(t)
	a.d.Uni[5] = 50
	a.found[5] = found{5, 50, "Cool Game"}
	g := func(n int64, up string) []liveGame { return []liveGame{{ID: 50, Playing: n, Visits: 9, Updated: up}} }
	a.applyLive(g(100, "a"), map[int64]int{50: 93}, 1000)
	if e := a.do(request{Do: "fav", Place: 5, On: true}); e != nil || a.d.Favs[0].Name != "Cool Game" || a.d.Favs[0].Seen != "a" {
		t.Fatal(e, a.d.Favs)
	}
	a.applyLive(g(150, "a"), nil, 1000+3600)
	if l := a.live[5]; l.Trend != 50 || l.Like != 93 || a.d.Favs[0].AlertAt != 0 {
		t.Fatal(l, a.d.Favs)
	}
	now := time.Now().Unix()
	a.applyLive(g(150, "b"), nil, now)
	if a.d.Favs[0].AlertAt != now || a.d.Favs[0].Seen != "b" {
		t.Fatal("no update alert")
	}
	a.do(request{Do: "fav", Place: 5})
	if len(a.d.Favs) != 0 {
		t.Error("still a favorite")
	}
}

func TestGameList(t *testing.T) {
	a := testApp(t)
	seen := map[int64]bool{}
	for _, g := range a.list.Games {
		if g.Universe == 0 || seen[g.Place] || len(g.Preset.Macros) < 2 || g.Name == "" || g.Kind == "" {
			t.Error("bad game", g.Name)
		}
		seen[g.Place] = true
	}
	for _, m := range a.list.Library {
		if _, e := parseMacro(m.Steps); e != nil {
			t.Error(m.Name, e)
		}
	}
}

func TestRepeatAndBreak(t *testing.T) {
	a := testApp(t)
	a.do(request{Do: "timerAdd", Name: "x", Minutes: 1, On: true})
	end := a.d.Timers[0].EndsAt
	a.second(time.Unix(end+130, 0), 1)
	if x := a.d.Timers[0]; x.EndsAt != end+180 || x.Notified {
		t.Fatal(x)
	}
	a.d.Break, a.since = 60, 1000
	a.second(time.Unix(1000+3599, 0), 1)
	if a.breaks != 0 {
		t.Error("early")
	}
	a.second(time.Unix(1000+3600, 0), 1)
	if a.breaks != 1 {
		t.Error("no break")
	}
}

func TestRequestAndRestore(t *testing.T) {
	u, e := requestURL("game", "A&B #1", "pls\nadd")
	if e != nil || !strings.Contains(u, "A%26B+%231") {
		t.Error(u, e)
	}
	if _, e := requestURL("evil", "x", ""); e == nil {
		t.Error("bad kind")
	}
	a := testApp(t)
	a.d.Phone = Phone{On: true, Topic: "mine"}
	for _, bad := range []string{"", "{}", "nope", `{"macros":[{"name":"x","steps":"run calc"}]}`} {
		if a.restore(bad) == nil {
			t.Error("restored", bad)
		}
	}
	if e := a.restore(`{"timers":[{"id":"1","name":"T"}],"phone":{"on":true,"topic":"theirs"},"agreeAt":5}`); e != nil || a.d.Phone.Topic != "mine" || a.d.AgreeAt != 0 || a.d.Marks == nil || a.d.Stats.Days == nil {
		t.Error(e, a.d)
	}
}
