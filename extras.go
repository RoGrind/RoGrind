package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ---- stats ----

type Stats struct {
	Days     map[string]map[int64]int64 `json:"days"`  // date -> game -> seconds
	Total    map[int64]int64            `json:"total"` // game -> seconds
	Names    map[int64]string           `json:"names"`
	Sessions int64                      `json:"sessions"`
	Longest  int64                      `json:"longest"`
	Runs     int64                      `json:"runs"`
	Presses  int64                      `json:"presses"`
	Codes    int64                      `json:"codes"`
	Timers   int64                      `json:"timers"`
	Goals    int64                      `json:"goals"`
}

const dayFmt = "2006-01-02"

func (s *Stats) add(t time.Time, place, secs int64) {
	if place == 0 || secs <= 0 {
		return
	}
	d := t.Format(dayFmt)
	if s.Days[d] == nil {
		s.Days[d] = map[int64]int64{}
		old := t.AddDate(0, 0, -400).Format(dayFmt)
		for k := range s.Days {
			if k < old {
				delete(s.Days, k)
			}
		}
	}
	s.Days[d][place] += secs
	s.Total[place] += secs
}

func (s *Stats) day(t time.Time) (n int64) {
	for _, v := range s.Days[t.Format(dayFmt)] {
		n += v
	}
	return
}

type dayStat struct {
	Day  string `json:"day"`
	Secs int64  `json:"secs"`
}
type gameStat struct {
	Place int64  `json:"place"`
	Name  string `json:"name"`
	Secs  int64  `json:"secs"`
}

func (s *Stats) view(now time.Time) map[string]any {
	noon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	var week []dayStat
	var sum, last, all int64
	for i := 13; i >= 0; i-- {
		t := noon.AddDate(0, 0, -i)
		n := s.day(t)
		if i < 7 {
			week = append(week, dayStat{t.Format("Mon"), n})
			sum += n
		} else {
			last += n
		}
	}
	// a day counts after one minute; today doesn't break a streak until it's over
	streak, best, run := 0, 0, 0
	for i := 400; i >= 0; i-- {
		if s.day(noon.AddDate(0, 0, -i)) >= 60 {
			run++
			best = max(best, run)
		} else if i > 0 {
			run = 0
		}
	}
	streak = run
	top := []gameStat{}
	for p, n := range s.Total {
		all += n
		top = append(top, gameStat{p, s.Names[p], n})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].Secs > top[j].Secs })
	games := len(top)
	if len(top) > 6 {
		top = top[:6]
	}
	xp := all/60 + s.Goals*50 + s.Timers*5 + s.Codes*2
	lvl := int64(1)
	for 25*lvl*lvl <= xp {
		lvl++
	}
	type badge struct {
		Name string `json:"name"`
		Desc string `json:"desc"`
		Now  int64  `json:"now"`
		Goal int64  `json:"goal"`
	}
	badges := []badge{{"Warming up", "Play for 1 hour", all / 3600, 1}, {"Grinder", "Play for 50 hours", all / 3600, 50}, {"No life", "Play for 250 hours", all / 3600, 250},
		{"On a roll", "Reach a 3-day streak", int64(best), 3}, {"Unstoppable", "Reach a 30-day streak", int64(best), 30}, {"Explorer", "Play 10 games", int64(games), 10},
		{"Goal getter", "Reach 5 goals", s.Goals, 5}, {"On time", "Finish 25 timers", s.Timers, 25}, {"Code hunter", "Use 20 codes", s.Codes, 20}, {"Robot arm", "10K macro presses", s.Presses, 10000}}
	earned := 0
	for _, b := range badges {
		if b.Now >= b.Goal {
			earned++
		}
	}
	return map[string]any{"earned": earned, "xp": xp, "level": lvl, "from": 25 * (lvl - 1) * (lvl - 1), "to": 25 * lvl * lvl, "badges": badges, "today": s.day(noon), "week": week, "weekSecs": sum, "lastWeek": last,
		"streak": streak, "best": best, "all": all, "games": games, "top": top}
}

// ---- phone alerts, through the free ntfy app ----

type Phone struct {
	On    bool            `json:"on"`
	Topic string          `json:"topic"`
	Skip  map[string]bool `json:"skip"`
}

// newTopic makes a hard-to-guess name: anyone who knows it can read the alerts.
func newTopic() string {
	const abc = "abcdefghjkmnpqrstuvwxyz23456789"
	var out []byte
	for len(out) < 14 {
		b := make([]byte, 1)
		rand.Read(b)
		if int(b[0]) < 256/len(abc)*len(abc) {
			out = append(out, abc[int(b[0])%len(abc)])
		}
	}
	return "rogrind-" + string(out)
}

var phoneURL = "https://ntfy.sh/"

func sendPhone(topic, title, text string) error {
	b, _ := json.Marshal(map[string]any{"topic": topic, "title": title, "message": text})
	r, e := web.Post(phoneURL, "application/json", bytes.NewReader(b))
	if e != nil {
		return e
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		return errors.New(r.Status)
	}
	return nil
}

// alert tells the PC, and the phone if it's connected. a.mu must be held.
func (a *app) alert(kind, title, text string) {
	p := a.d.Phone
	phone := p.On && !p.Skip[kind]
	go func() {
		notify(title, text)
		if phone && sendPhone(p.Topic, title, text) != nil {
			time.Sleep(5 * time.Second)
			sendPhone(p.Topic, title, text)
		}
	}()
}

// ---- presets ----

func (a *app) addPreset(place int64, kind string) error {
	var p Preset
	if g := a.game(place); g != nil && kind == "" {
		p = g.Preset
	} else if k, ok := a.list.Kinds[kind]; ok && place != 0 {
		p = k
	} else {
		return errors.New("Join a game first, then pick a preset")
	}
	name, now, n := a.gameName(place), time.Now().Unix(), 0
	have := map[string]bool{}
	for _, x := range a.d.Timers {
		have[fmt.Sprint("t", x.Place, x.Name)] = true
	}
	for _, x := range a.d.Goals {
		have[fmt.Sprint("g", x.Place, x.Name)] = true
	}
	for _, x := range a.d.Macros {
		have[fmt.Sprint("m", x.Place, x.Name)] = true
	}
	for _, x := range p.Timers {
		if !have[fmt.Sprint("t", place, x.Name)] && x.Mins > 0 {
			a.d.Timers = append(a.d.Timers, Timer{ID: newID(), Place: place, Game: name, Name: clip(x.Name, 60), Secs: int64(x.Mins * 60)})
			n++
		}
	}
	for _, x := range p.Goals {
		if !have[fmt.Sprint("g", place, x.Name)] && x.Target > 0 {
			a.d.Goals = append(a.d.Goals, Goal{ID: newID(), Place: place, Game: name, Name: clip(x.Name, 60), Target: x.Target, StartAt: now, NowAt: now})
			n++
		}
	}
	for _, x := range p.Macros {
		if _, e := parseMacro(x.Steps); e == nil && !have[fmt.Sprint("m", place, x.Name)] {
			m := Macro{newID(), place, clip(x.Name, 60), max(0, x.Loops), 1, x.Steps}
			a.d.Macros = append(a.d.Macros, m)
			if a.d.Active == "" {
				a.d.Active = m.ID
			}
			n++
		}
	}
	if n == 0 {
		return errors.New("You already have everything in this preset")
	}
	return nil
}

// ---- game pictures ----

func (a *app) loadIcons() {
	for {
		a.mu.Lock()
		ids := a.wanted()
		var want []string
		for id := range ids {
			if a.icons[id] == "" && len(want) < 50 {
				want = append(want, fmt.Sprint(id))
			}
		}
		a.mu.Unlock()
		if len(want) > 0 {
			var r struct {
				Data []struct {
					ID  int64  `json:"targetId"`
					URL string `json:"imageUrl"`
				} `json:"data"`
			}
			if getJSON("https://thumbnails.roblox.com/v1/places/gameicons?size=150x150&format=Png&isCircular=false&placeIds="+strings.Join(want, ","), &r) == nil {
				a.mu.Lock()
				for _, d := range r.Data {
					if rbxImage(d.URL) {
						a.icons[d.ID] = d.URL
					}
				}
				a.mu.Unlock()
			}
		}
		time.Sleep(10 * time.Second)
	}
}

// ---- QR code: version 3, level L, up to 53 bytes ----

func gfMul(a, b int) int {
	r := 0
	for ; b > 0; b >>= 1 {
		if b&1 == 1 {
			r ^= a
		}
		a <<= 1
		if a&256 != 0 {
			a ^= 0x11D
		}
	}
	return r
}

func qrCode(s string) []string {
	const size, nData, nEC = 29, 55, 15
	if len(s) > 53 {
		return nil
	}
	var bits []int
	put := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, v>>i&1)
		}
	}
	put(4, 4)
	put(len(s), 8)
	for _, c := range []byte(s) {
		put(int(c), 8)
	}
	put(0, 4)
	var cw []int
	for i := 0; i < len(bits); i += 8 {
		v := 0
		for _, b := range bits[i : i+8] {
			v = v<<1 | b
		}
		cw = append(cw, v)
	}
	for pad := 0xEC; len(cw) < nData; pad ^= 0xEC ^ 0x11 {
		cw = append(cw, pad)
	}
	gen := []int{1}
	for i, root := 0, 1; i < nEC; i++ {
		next := make([]int, len(gen)+1)
		for j, g := range gen {
			next[j] ^= g
			next[j+1] ^= gfMul(g, root)
		}
		gen, root = next, gfMul(root, 2)
	}
	rem := append(append([]int{}, cw...), make([]int, nEC)...)
	for i := 0; i < nData; i++ {
		if f := rem[i]; f != 0 {
			for j, g := range gen {
				rem[i+j] ^= gfMul(g, f)
			}
		}
	}
	cw = append(cw, rem[nData:]...)
	var m, used [size][size]bool // [row][col]
	set := func(r, c int, v bool) {
		if r >= 0 && c >= 0 && r < size && c < size {
			m[r][c], used[r][c] = v, true
		}
	}
	for _, f := range [][2]int{{0, 0}, {0, size - 7}, {size - 7, 0}} {
		for r := -1; r < 8; r++ {
			for c := -1; c < 8; c++ {
				ring := max(max(3-r, r-3), max(3-c, c-3))
				set(f[0]+r, f[1]+c, ring != 2 && ring < 4)
			}
		}
	}
	for r := -2; r <= 2; r++ {
		for c := -2; c <= 2; c++ {
			set(22+r, 22+c, max(max(r, -r), max(c, -c)) != 1)
		}
	}
	for i := 8; i < size-8; i++ {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}
	const format = 0x77C4 // level L, mask 0
	for i := 0; i < 15; i++ {
		v := format>>i&1 == 1
		switch { // beside the top-left corner
		case i < 6:
			set(i, 8, v)
		case i < 8:
			set(i+1, 8, v)
		case i == 8:
			set(8, 7, v)
		default:
			set(8, 14-i, v)
		}
		if i < 8 { // the second copy
			set(8, size-1-i, v)
		} else {
			set(size-15+i, 8, v)
		}
	}
	set(size-8, 8, true)
	n := 0
	for right := size - 1; right > 0; right -= 2 {
		if right == 6 {
			right--
		}
		up := (right+1)&2 == 0
		for k := 0; k < size; k++ {
			r := k
			if up {
				r = size - 1 - k
			}
			for c := right; c > right-2; c-- {
				if used[r][c] {
					continue
				}
				v := n < len(cw)*8 && cw[n/8]>>(7-n%8)&1 == 1
				n++
				m[r][c] = v != ((r+c)%2 == 0)
			}
		}
	}
	out := make([]string, size)
	for r := range m {
		for _, v := range m[r] {
			if v {
				out[r] += "1"
			} else {
				out[r] += "0"
			}
		}
	}
	return out
}
