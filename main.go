// RoGrind: codes, timers, goals and macros for Roblox.
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html data/games.json
var files embed.FS

var repo = "RoGrind/RoGrind" // where updates and codes come from
var version = "dev"          // set by the GitHub build
const port = "47823"         // only reachable from this PC

type Timer struct {
	ID       string `json:"id"`
	Place    int64  `json:"place"`
	Game     string `json:"game"`
	Name     string `json:"name"`
	Secs     int64  `json:"secs"`
	EndsAt   int64  `json:"endsAt"`
	Notified bool   `json:"notified"`
	Repeat   bool   `json:"repeat"`
}
type Goal struct {
	ID      string  `json:"id"`
	Place   int64   `json:"place"`
	Game    string  `json:"game"`
	Name    string  `json:"name"`
	Target  float64 `json:"target"`
	Start   float64 `json:"start"`
	StartAt int64   `json:"startAt"`
	Now     float64 `json:"now"`
	NowAt   int64   `json:"nowAt"`
	// seconds actually spent in the game: total, and at the last update
	Played   int64 `json:"played"`
	PlayedAt int64 `json:"playedAt"`
	Hit      bool  `json:"hit"`
	Guessed  bool  `json:"guessed"`
}

// guess estimates progress from how fast it grew per second played.
func (g *Goal) guess() float64 {
	if g.PlayedAt < 30 || g.Now <= g.Start {
		return g.Now
	}
	return g.Now + (g.Now-g.Start)/float64(g.PlayedAt)*float64(g.Played-g.PlayedAt)
}

type ReadyMacro struct {
	Name  string `json:"name"`
	Note  string `json:"note"`
	Loops int    `json:"loops"`
	Steps string `json:"steps"`
}

type Preset struct {
	Note   string `json:"note"`
	Timers []struct {
		Name string  `json:"name"`
		Mins float64 `json:"mins"`
	} `json:"timers"`
	Goals []struct {
		Name   string  `json:"name"`
		Target float64 `json:"target"`
	} `json:"goals"`
	Macros []ReadyMacro `json:"macros"`
}
type Macro struct {
	ID    string  `json:"id"`
	Place int64   `json:"place"` // 0 = any game
	Name  string  `json:"name"`
	Loops int     `json:"loops"`
	Speed float64 `json:"speed"`
	Steps string  `json:"steps"`
}
type Code struct {
	Code   string `json:"code"`
	Reward string `json:"reward"`
}
type Game struct {
	Place    int64  `json:"place"`
	Name     string `json:"name"`
	Macros   string `json:"macros"` // allowed, not_allowed, unknown
	Universe int64  `json:"universe"`
	Codes    []Code `json:"codes"`
	Kind     string `json:"kind"`
	Preset   Preset `json:"preset"`
}
type Recent struct {
	Place int64  `json:"place"`
	Name  string `json:"name"`
	At    int64  `json:"at"`
}
type Data struct {
	Timers   []Timer           `json:"timers"`
	Goals    []Goal            `json:"goals"`
	Macros   []Macro           `json:"macros"`
	Codes    map[int64][]Code  `json:"codes"`
	Marks    map[string]string `json:"marks"`
	Recent   []Recent          `json:"recent"`
	Active   string            `json:"active"`
	Pin      bool              `json:"pin"`
	AgreeAt  int64             `json:"agreeAt"`
	Stats    Stats             `json:"stats"`
	Phone    Phone             `json:"phone"`
	Favs     []Fav             `json:"favs"`
	Uni      map[int64]int64   `json:"uni"`
	Accent   string            `json:"accent"`
	Theme    string            `json:"theme"`
	NoAuto   bool              `json:"noAuto"`
	Motion   bool              `json:"motion"`
	Profile  Profile           `json:"profile"`
	Break    float64           `json:"break"`
	HideGame bool              `json:"hideGame"`
	Discord  bool              `json:"discord"`
}
type GameList struct {
	Updated   string            `json:"updated"`
	Games     []Game            `json:"games"`
	Kinds     map[string]Preset `json:"kinds"`
	Library   []ReadyMacro      `json:"library"`
	Community bool              `json:"community"`
	Discord   string            `json:"discord"` // RoGrind's Discord app, for showing your game there
}

// detection is what game detection can see, for the report in Settings.
type detection struct {
	Open  bool  `json:"open"`
	Logs  int   `json:"logs"`
	Joins int   `json:"joins"`
	Place int64 `json:"place"`
}

type app struct {
	dc       string // how the Discord status is going
	dlink    dlink
	soc      social
	heads    map[int64]string
	mini     bool // the window is small, at the side
	seen     detection
	mu       sync.Mutex
	d        Data
	list     GameList
	cur      Recent
	path     string
	token    string
	warn     string
	rec      recorder
	draftN   int
	play     player
	icons    map[int64]string
	newTag   string
	live     map[int64]Live
	samples  map[int64][]sample
	found    map[int64]found
	breaks   int64
	me       session
	cloudMu  sync.Mutex // one online thing at a time
	trash    func()
	mk       market
	pic      string
	picN     int
	updating bool
	since    int64 // when this session started
}

func newID() string { b := make([]byte, 8); rand.Read(b); return hex.EncodeToString(b) }

// fill makes sure nothing in the saved data is missing.
func (a *app) fill() {
	if a.d.Codes == nil {
		a.d.Codes = map[int64][]Code{}
	}
	if a.d.Marks == nil {
		a.d.Marks = map[string]string{}
	}
	if a.d.Stats.Days == nil {
		a.d.Stats.Days = map[string]map[int64]int64{}
	}
	if a.d.Stats.Total == nil {
		a.d.Stats.Total = map[int64]int64{}
	}
	if a.d.Stats.Names == nil {
		a.d.Stats.Names = map[int64]string{}
	}
	if a.d.Uni == nil {
		a.d.Uni = map[int64]int64{}
	}
}

func (a *app) load() {
	b, e := os.ReadFile(a.path)
	if e == nil {
		if e := json.Unmarshal(b, &a.d); e != nil {
			os.Rename(a.path, a.path+".broken") // keep it, start clean
			a.d = Data{}
		}
	} else {
		a.d.Pin = true
	}
	a.fill()
	a.live, a.samples, a.found = map[int64]Live{}, map[int64][]sample{}, map[int64]found{}
	a.icons = map[int64]string{}
	b, _ = files.ReadFile("data/games.json")
	json.Unmarshal(b, &a.list)
}

func (a *app) save() {
	b, _ := json.MarshalIndent(a.d, "", " ")
	if e := os.WriteFile(a.path+".tmp", b, 0o600); e == nil {
		e = os.Rename(a.path+".tmp", a.path)
		if e == nil {
			return
		}
	}
	a.warn = "RoGrind couldn't save your changes."
}

func (a *app) refreshList() {
	if repo == "" {
		return
	}
	var l GameList
	if getJSON("https://raw.githubusercontent.com/"+repo+"/main/data/games.json", &l) == nil && len(l.Games) > 0 {
		a.mu.Lock()
		a.list = l
		a.mu.Unlock()
	}
}

func (a *app) game(place int64) *Game {
	for i := range a.list.Games {
		if a.list.Games[i].Place == place {
			return &a.list.Games[i]
		}
	}
	return nil
}

func (a *app) watch(local string) {
	w := &logWatcher{}
	var looked time.Time
	var seen int64
	known := map[int64]Recent{}
	var retry time.Time
	for ; ; time.Sleep(2 * time.Second) {
		if time.Since(looked) > 30*time.Second {
			w.dirs, looked = logDirs(local), time.Now()
		}
		place, open := w.poll(), robloxRunning()
		a.mu.Lock()
		a.seen = detection{Open: open, Logs: w.files, Joins: w.joins, Place: place}
		a.mu.Unlock()
		if !open {
			place = 0
			// Roblox crashed or was killed, so nothing in the old logs is still being played
			for _, l := range w.logs {
				l.place = 0
			}
		}
		if place == 0 {
			if seen != 0 {
				seen = 0
				a.mu.Lock()
				a.cur, a.since = Recent{}, 0
				a.mu.Unlock()
			}
			continue
		}
		if place == seen && time.Now().Before(retry) {
			continue
		}
		seen = place
		retry = time.Now().Add(24 * time.Hour)
		r, ok := known[place]
		if !ok {
			root, name, e := lookup(place)
			if e != nil {
				root, name = place, fmt.Sprintf("Game %d", place)
				retry = time.Now().Add(30 * time.Second)
			}
			r = Recent{Place: root, Name: name}
			if e == nil {
				known[place] = r
			}
		}
		r.At = time.Now().Unix()
		a.mu.Lock()
		if g := a.game(r.Place); g != nil {
			r.Name = g.Name
		}
		if a.cur.Place != r.Place {
			a.since = r.At
			a.d.Stats.Sessions++
		}
		a.cur = r
		a.d.Stats.Names[r.Place] = r.Name
		list := []Recent{r}
		for _, x := range a.d.Recent {
			if x.Place != r.Place && len(list) < 12 {
				list = append(list, x)
			}
		}
		a.d.Recent = list
		a.save()
		a.mu.Unlock()
	}
}

func (a *app) tick() {
	last := time.Now()
	for n := 1; ; n++ {
		time.Sleep(time.Second)
		t := time.Now()
		gap := int64(t.Sub(last).Round(time.Second) / time.Second)
		last = t
		if gap > 10 {
			gap = 0 // the PC was asleep
		}
		a.mu.Lock()
		a.second(t, gap)
		if n%60 == 0 && a.cur.Place != 0 {
			a.save()
		}
		a.mu.Unlock()
	}
}

// second moves everything forward. a.mu must be held.
func (a *app) second(t time.Time, gap int64) {
	a.d.Stats.add(t, a.cur.Place, gap)
	if a.since > 0 {
		a.d.Stats.Longest = max(a.d.Stats.Longest, t.Unix()-a.since)
	}
	if a.since == 0 {
		a.breaks = 0
	} else if b := int64(a.d.Break * 60); b > 0 && (t.Unix()-a.since)/b > a.breaks {
		a.breaks = (t.Unix() - a.since) / b
		a.alert("breaks", "Time for a break", fmt.Sprintf("You've been playing for %d minutes.", (t.Unix()-a.since)/60))
	}
	for i := range a.d.Timers {
		x := &a.d.Timers[i]
		if x.EndsAt > 0 && x.EndsAt <= t.Unix() && !x.Notified {
			x.Notified = true
			if x.Repeat && x.Secs > 0 {
				x.EndsAt += ((t.Unix()-x.EndsAt)/x.Secs + 1) * x.Secs
				x.Notified = false
			}
			a.d.Stats.Timers++
			a.save()
			a.alert("timers", x.Name+" is ready", x.Game)
		}
	}
	for i := range a.d.Goals {
		g := &a.d.Goals[i]
		if a.cur.Place == 0 || (g.Place != 0 && g.Place != a.cur.Place) {
			continue
		}
		g.Played += gap
		if !g.Hit && !g.Guessed && g.guess() >= g.Target {
			g.Guessed = true
			a.save()
			a.alert("goals", "You probably reached "+g.Name, "At your pace you should be there. Check in "+g.Game+".")
		}
	}
}

func (a *app) macroEnded(name string) func(string, int64) {
	return func(end string, presses int64) {
		panicKey(false)
		a.mu.Lock()
		defer a.mu.Unlock()
		if !a.rec.active() {
			a.small(false, false)
		}
		if presses > 0 {
			a.d.Stats.Runs++
			a.d.Stats.Presses += presses
			a.save()
		}
		if end != "Stopped" {
			a.alert("macros", name+" ended", end)
		}
	}
}

// startMacro must be called with a.mu held.
func (a *app) startMacro(id string) error {
	for _, m := range a.d.Macros {
		if m.ID != id {
			continue
		}
		if a.d.AgreeAt == 0 {
			return errors.New("Open the Macros tab and read the ban warning first")
		}
		if a.rec.active() {
			return errors.New("Stop recording first")
		}
		if n, _ := a.play.status(); n != "" {
			return errors.New("A macro is already running")
		}
		if a.cur.Place == 0 {
			return errors.New("Join a Roblox game first")
		}
		if m.Place != 0 && m.Place != a.cur.Place {
			return errors.New("This macro is for a different game")
		}
		if g := a.game(a.cur.Place); g != nil && g.Macros == "not_allowed" {
			return errors.New(g.Name + " doesn't allow macros, so they're turned off here")
		}
		ops, e := parseMacro(m.Steps)
		if e != nil {
			return e
		}
		panicKey(true)
		if !a.play.start(device{}, m.Name, ops, m.Loops, m.Speed, 15*time.Second, a.macroEnded(m.Name)) {
			return errors.New("A macro is already running")
		}
		return nil
	}
	return errors.New("Pick a macro for F6 first")
}

// small shrinks RoGrind's window to the side of the screen, or puts it back. a.mu must be held.
func (a *app) small(on, focus bool) {
	if on != a.mini || focus {
		a.mini = on
		go miniWindow(on, a.d.Pin, focus)
	}
}

func (a *app) hotkey(k string) {
	if k == "window" {
		a.mu.Lock()
		pin, mini := a.d.Pin, a.mini
		a.small(false, false)
		a.mu.Unlock()
		if mini {
			time.Sleep(100 * time.Millisecond)
			showWindow(a.url(), pin)
			return
		}
		toggleWindow(a.url(), pin)
		return
	}
	if k == "panic" {
		a.play.halt()
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var e error
	if k == "play" {
		if n, _ := a.play.status(); n != "" {
			a.play.halt()
		} else {
			e = a.startMacro(a.d.Active)
		}
	} else if k == "record" {
		on := !a.rec.active()
		if e = a.record(on, true); e == nil && on {
			go notify("Recording", "Play normally. Press F7 again when you're done.")
		}
	}
	if e != nil {
		go notify("RoGrind", e.Error())
	}
}

// record starts or stops recording. When it stops, the macro is saved and set to F6, and if
// play is on it starts repeating right away. Call it with a.mu held.
func (a *app) record(on, play bool) error {
	if on {
		if a.d.AgreeAt == 0 {
			return errors.New("Open Macros in RoGrind and read the ban warning first")
		}
		if n, _ := a.play.status(); n != "" {
			return errors.New("Stop the macro first")
		}
		if a.rec.active() {
			return nil
		}
		began := a.rec.begin()
		a.small(true, true)
		recordHooks(true)
		time.AfterFunc(recMost, func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.rec.active() && a.rec.since() == began.Unix() && a.record(false, false) == nil {
				go notify("Recording stopped", "Recordings can be 5 minutes long. Press F6 to play it.")
			}
		})
		return nil
	}
	if !a.rec.active() {
		return nil
	}
	recordHooks(false)
	steps := a.rec.finish()
	saved := false
	defer func() {
		if !play || !saved {
			a.small(false, false)
		}
	}()
	if _, e := parseMacro(steps); e != nil {
		return errors.New("Nothing was recorded. Press keys or move inside Roblox")
	}
	total := len(steps)
	for _, m := range a.d.Macros {
		total += len(m.Steps)
	}
	if total > 600000 {
		return errors.New("Your macros are full. Delete one first")
	}
	base := "My macro"
	if a.cur.Place != 0 {
		base = clip(a.gameName(a.cur.Place), 40) + " macro"
	}
	name := base
	for n := 2; ; n++ {
		used := false
		for _, m := range a.d.Macros {
			used = used || m.Name == name
		}
		if !used {
			break
		}
		name = fmt.Sprintf("%s %d", base, n)
	}
	m := Macro{newID(), a.cur.Place, name, 0, 1, steps}
	a.d.Macros = append(a.d.Macros, m)
	a.d.Active = m.ID
	saved = true
	a.draftN++
	a.save()
	if play {
		time.AfterFunc(700*time.Millisecond, func() {
			a.mu.Lock()
			e := a.startMacro(m.ID)
			a.small(e == nil, e == nil)
			a.mu.Unlock()
			if e != nil {
				notify("Macro saved", e.Error())
			} else {
				notify("Macro saved and repeating", "Press F6 to stop or start it.")
			}
		})
	}
	return nil
}

func (a *app) url() string { return "http://127.0.0.1:" + port + "/#" + a.token }

type request struct {
	Do, ID, Name, Code, Mark, Steps, Raw, Password string
	Place                                          int64
	Minutes, Target, Now, Speed                    float64
	Loops                                          int
	On                                             bool
}

func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func (a *app) gameName(p int64) string {
	if a.cur.Place == p {
		return a.cur.Name
	}
	for _, r := range a.d.Recent {
		if r.Place == p {
			return r.Name
		}
	}
	if g := a.game(p); g != nil {
		return g.Name
	}
	for _, f := range a.d.Favs {
		if f.Place == p {
			return f.Name
		}
	}
	if f, ok := a.found[p]; ok {
		return f.Name
	}
	return "Any game"
}

func (a *app) do(q request) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().Unix()
	name := clip(q.Name, 60)
	needName := func() error {
		if name == "" {
			return errors.New("Give it a name")
		}
		return nil
	}
	switch q.Do {
	case "timerAdd":
		if e := needName(); e != nil {
			return e
		}
		if !(q.Minutes > 0 && q.Minutes <= 60*24*30) {
			return errors.New("Pick a time longer than zero")
		}
		s := int64(q.Minutes * 60)
		a.d.Timers = append(a.d.Timers, Timer{ID: newID(), Place: q.Place, Game: a.gameName(q.Place), Name: name, Secs: s, EndsAt: now + s, Repeat: q.On})
	case "timerStart":
		for i := range a.d.Timers {
			if t := &a.d.Timers[i]; t.ID == q.ID {
				t.EndsAt, t.Notified = now+t.Secs, false
			}
		}
	case "goalAdd":
		if e := needName(); e != nil {
			return e
		}
		if !(q.Target > q.Now) {
			return errors.New("The goal has to be bigger than what you have now")
		}
		a.d.Goals = append(a.d.Goals, Goal{ID: newID(), Place: q.Place, Game: a.gameName(q.Place), Name: name, Target: q.Target, Start: q.Now, StartAt: now, Now: q.Now, NowAt: now})
	case "goalSet":
		for i := range a.d.Goals {
			if g := &a.d.Goals[i]; g.ID == q.ID {
				if g.NowAt == g.StartAt && g.Now == 0 && g.Start == 0 && g.Played < 30 {
					g.Start = q.Now // first number after adding a preset
					g.Played = 0
				}
				g.Now, g.NowAt, g.PlayedAt, g.Guessed = q.Now, now, g.Played, false
				if g.Now < g.Target {
					g.Hit = false
				} else if !g.Hit {
					g.Hit = true
					a.d.Stats.Goals++
					a.alert("goals", "Goal reached: "+g.Name, g.Game)
				}
			}
		}
	case "codeAdd":
		c := clip(q.Code, 80)
		if c == "" || q.Place == 0 {
			return errors.New("Join a game, then type a code")
		}
		for _, x := range a.d.Codes[q.Place] {
			if x.Code == c {
				return errors.New("You already added that code")
			}
		}
		a.d.Codes[q.Place] = append(a.d.Codes[q.Place], Code{c, "Added by you"})
	case "codeMark":
		k := fmt.Sprintf("%d:%s", q.Place, q.Code)
		if q.Mark == "used" || q.Mark == "dead" {
			if q.Mark == "used" && a.d.Marks[k] != "used" {
				a.d.Stats.Codes++
			}
			a.d.Marks[k] = q.Mark
		} else {
			delete(a.d.Marks, k)
		}
	case "macroSave":
		if e := needName(); e != nil {
			return e
		}
		if _, e := parseMacro(q.Steps); e != nil {
			return e
		}
		if q.Loops < 0 || q.Loops > 1000000 {
			return errors.New("Pick how many times to repeat")
		}
		if !(q.Speed >= .25 && q.Speed <= 4) {
			q.Speed = 1
		}
		m := Macro{q.ID, q.Place, name, q.Loops, q.Speed, q.Steps}
		found := false
		for i := range a.d.Macros {
			if a.d.Macros[i].ID == q.ID {
				a.d.Macros[i], found = m, true
			}
		}
		if !found {
			m.ID = newID()
			a.d.Macros = append(a.d.Macros, m)
			if a.d.Active == "" {
				a.d.Active = m.ID
			}
		}
	case "delete":
		ot, og, om, oa := a.d.Timers, a.d.Goals, a.d.Macros, a.d.Active
		id := q.ID
		a.trash = func() { a.undelete(id, ot, og, om, oa) }
		t, g, m := []Timer{}, []Goal{}, []Macro{}
		for _, x := range a.d.Timers {
			if x.ID != q.ID {
				t = append(t, x)
			}
		}
		for _, x := range a.d.Goals {
			if x.ID != q.ID {
				g = append(g, x)
			}
		}
		for _, x := range a.d.Macros {
			if x.ID != q.ID {
				m = append(m, x)
			}
		}
		a.d.Timers, a.d.Goals, a.d.Macros = t, g, m
		if a.d.Active == q.ID {
			a.d.Active = ""
		}
	case "preset":
		if e := a.addPreset(q.Place, q.Name); e != nil {
			return e
		}
	case "phoneOn":
		if a.d.Phone.Topic == "" {
			a.d.Phone.Topic = newTopic()
		}
		a.d.Phone.On = true
	case "phoneOff":
		a.d.Phone = Phone{}
	case "phoneSkip":
		if a.d.Phone.Skip == nil {
			a.d.Phone.Skip = map[string]bool{}
		}
		a.d.Phone.Skip[clip(q.Name, 20)] = !q.On
	case "phoneTest":
		if !a.d.Phone.On {
			return errors.New("Connect your phone first")
		}
		topic := a.d.Phone.Topic
		a.mu.Unlock()
		e := sendPhone(topic, "RoGrind is connected", "You'll get your alerts here.")
		a.mu.Lock()
		if e != nil {
			return errors.New("Couldn't send it. Check your internet and try again")
		}
		return nil
	case "macroActive":
		a.d.Active = q.ID
	case "macroPlay":
		if e := a.startMacro(q.ID); e != nil {
			return e
		}
		a.small(true, true)
		a.d.Active = q.ID
	case "macroLoop":
		for i := range a.d.Macros {
			if a.d.Macros[i].ID == q.ID {
				a.d.Macros[i].Loops = 1
				if q.On {
					a.d.Macros[i].Loops = 0
				}
				if n, _ := a.play.status(); n == a.d.Macros[i].Name {
					a.play.loop(q.On)
				}
			}
		}
	case "macroStop":
		a.play.halt()
		return nil
	case "agree":
		a.d.AgreeAt = now
	case "record":
		if q.On && !robloxReady() {
			return errors.New("Open Roblox and join a game first")
		}
		return a.record(q.On, true)
	case "big":
		a.small(false, false)
		return nil
	case "hideGame":
		a.d.HideGame = q.On
	case "discord":
		a.d.Discord = q.On
	case "open":
		if q.Place <= 0 {
			return errors.New("Unknown game")
		}
		openRoblox(q.Place)
		return nil
	case "fav":
		keep := []Fav{}
		for _, f := range a.d.Favs {
			if f.Place != q.Place {
				keep = append(keep, f)
			}
		}
		if q.On && q.Place > 0 {
			keep = append(keep, Fav{Place: q.Place, Name: a.gameName(q.Place), Seen: a.live[q.Place].Updated})
		}
		a.d.Favs = keep
	case "timerRepeat":
		for i := range a.d.Timers {
			if a.d.Timers[i].ID == q.ID {
				a.d.Timers[i].Repeat = q.On
			}
		}
	case "auto":
		a.d.NoAuto = !q.On
	case "motion":
		a.d.Motion = q.On
	case "theme":
		a.d.Theme = clip(q.Name, 12)
	case "accent":
		a.d.Accent = clip(q.Name, 10)
	case "break":
		if !(q.Minutes >= 0 && q.Minutes <= 1440) {
			return errors.New("Pick a time up to 24 hours")
		}
		a.d.Break, a.breaks = q.Minutes, 0
		if a.d.Break > 0 && a.since > 0 {
			a.breaks = (now - a.since) / max(1, int64(a.d.Break*60))
		}
	case "request":
		u, e := requestURL(q.Code, clip(q.Name, 100), clip(q.Steps, 1500))
		if e != nil {
			return e
		}
		openLink(u)
		return nil
	case "requests":
		openLink("https://github.com/" + repo + "/issues")
		return nil
	case "restore":
		if e := a.restore(q.Raw); e != nil {
			return e
		}
	case "undo":
		if a.trash == nil {
			return errors.New("There's nothing to undo")
		}
		a.trash()
		a.trash = nil
	case "profile":
		p := &a.d.Profile
		p.Name, p.Bio, p.Banner, p.Ready = clip(q.Name, 30), clip(q.Steps, 160), clip(q.Mark, 12), true
	case "welcomed":
		a.d.Profile.Ready = true
	case "startup":
		return setStartup(q.On)
	case "pin":
		a.d.Pin = q.On
		pinWindow(q.On)
	case "quit":
		a.play.halt()
		go func() { time.Sleep(400 * time.Millisecond); quitApp() }()
		return nil
	default:
		return errors.New("Unknown action")
	}
	a.save()
	return nil
}

// undelete puts back one thing that was just deleted.
func (a *app) undelete(id string, t []Timer, g []Goal, m []Macro, active string) {
	for _, x := range t {
		if x.ID == id {
			a.d.Timers = append(a.d.Timers, x)
		}
	}
	for _, x := range g {
		if x.ID == id {
			a.d.Goals = append(a.d.Goals, x)
		}
	}
	for _, x := range m {
		if x.ID == id {
			a.d.Macros = append(a.d.Macros, x)
			if active == id {
				a.d.Active = id
			}
		}
	}
}

func (a *app) state() map[string]any {
	name, msg := a.play.status()
	round, _ := a.play.rounds()
	a.mu.Lock()
	defer a.mu.Unlock()
	d := a.d // recordings can be long, so the page asks for the steps only when it needs them
	d.Macros = append([]Macro{}, a.d.Macros...)
	for i := range d.Macros {
		d.Macros[i].Steps = ""
	}
	st := map[string]any{"d": d, "soc": a.soc, "dc": a.dc, "dlink": a.dlink, "mini": a.mini, "cur": a.cur, "updated": a.list.Updated, "game": a.game(a.cur.Place),
		"playing": name, "playMsg": msg, "round": round, "recording": a.rec.active(), "recAt": a.rec.since(), "draftN": a.draftN,
		"warn": a.warn, "version": version, "now": time.Now().Unix(),
		"list": a.list, "icons": a.icons, "seen": a.seen, "me": a.accountView(), "mk": a.mk, "picN": a.picN, "picBase": cloudURL + "/storage/v1/object/public/avatars/", "live": a.live, "since": a.since, "newTag": a.newTag, "installed": isInstalled(), "startup": startupOn(), "updating": a.updating, "stats": a.d.Stats.view(time.Now())}
	if a.d.Phone.On {
		st["qr"] = qrCode("https://ntfy.sh/" + a.d.Phone.Topic)
	}
	// copy through JSON now, while nothing else can change it
	b, _ := json.Marshal(st)
	return map[string]any{"raw": json.RawMessage(b)}
}

// handler only answers this PC, and only RoGrind's own page knows the token,
// so a website can't reach in and run macros.
func (a *app) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		b, _ := files.ReadFile("web/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	})
	m.HandleFunc("POST /show", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-RoGrind") == "" {
			http.Error(w, "no", 403)
			return
		}
		a.mu.Lock()
		pin := a.d.Pin
		a.mu.Unlock()
		showWindow(a.url(), pin)
	})
	// used by the installer; a website can't send this header here
	m.HandleFunc("POST /quit", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-RoGrind") == "" {
			http.Error(w, "no", 403)
			return
		}
		a.play.halt()
		go func() { time.Sleep(300 * time.Millisecond); quitApp() }()
	})
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-RoGrind") != a.token {
				http.Error(w, "no", 403)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			h(w, r)
		}
	}
	m.HandleFunc("GET /api/state", auth(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(a.state()["raw"])
	}))
	m.HandleFunc("GET /api/data", auth(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		b, _ := json.Marshal(a.d)
		a.mu.Unlock()
		w.Write(b)
	}))
	m.HandleFunc("GET /api/board", auth(func(w http.ResponseWriter, r *http.Request) {
		l, e := a.leaders(r.URL.Query().Get("kind"))
		out := map[string]any{"top": l.Top, "me": l.Me}
		if e != nil {
			out = map[string]any{"error": e.Error()}
		}
		json.NewEncoder(w).Encode(out)
	}))
	m.HandleFunc("GET /api/search", auth(func(w http.ResponseWriter, r *http.Request) {
		l, e := a.search(r.URL.Query().Get("q"))
		out := map[string]any{"games": l}
		if e != nil {
			out["error"] = e.Error()
		}
		json.NewEncoder(w).Encode(out)
	}))
	m.HandleFunc("GET /api/pic", auth(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		p := a.pic
		a.mu.Unlock()
		json.NewEncoder(w).Encode(p)
	}))
	m.HandleFunc("GET /api/reports", auth(func(w http.ResponseWriter, r *http.Request) {
		var l json.RawMessage
		out := map[string]any{}
		if e := a.rpc("mod_list", map[string]any{}, &l); e != nil {
			out["error"] = e.Error()
		} else {
			out["list"] = l
			var mm json.RawMessage
			if a.rpc("macro_mod", map[string]any{}, &mm) == nil {
				out["macros"] = mm
			}
		}
		json.NewEncoder(w).Encode(out)
	}))
	m.HandleFunc("GET /api/shared", auth(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		place, _ := strconv.ParseInt(q.Get("place"), 10, 64)
		l, e := a.sharedMacros(place, q.Get("q"), q.Get("new") == "1")
		out := map[string]any{"macros": l}
		if e != nil {
			out["error"] = e.Error()
		}
		json.NewEncoder(w).Encode(out)
	}))
	m.HandleFunc("GET /api/players", auth(func(w http.ResponseWriter, r *http.Request) {
		l, e := a.players(r.URL.Query().Get("q"))
		out := map[string]any{"players": l}
		if e != nil {
			out["error"] = e.Error()
		}
		json.NewEncoder(w).Encode(out)
	}))
	m.HandleFunc("POST /api/do", auth(func(w http.ResponseWriter, r *http.Request) {
		var q request
		out := map[string]string{}
		if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&q); e != nil {
			out["error"] = "Check the numbers and try again"
		} else if done, e := a.account(q); done {
			if e != nil {
				out["error"] = e.Error()
			}
		} else if e := a.do(q); e != nil {
			out["error"] = e.Error()
		}
		json.NewEncoder(w).Encode(out)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "127.0.0.1:"+port {
			http.Error(w, "no", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src data: https://*.rbxcdn.com "+cloudURL+"/storage/; frame-ancestors 'none'")
		m.ServeHTTP(w, r)
	})
}

func main() {
	if setup() {
		return
	}
	ln, e := net.Listen("tcp", "127.0.0.1:"+port)
	if len(os.Args) > 1 && os.Args[1] == "--updated" {
		for i := 0; e != nil && i < 60; i++ { // the old version is still closing
			time.Sleep(250 * time.Millisecond)
			ln, e = net.Listen("tcp", "127.0.0.1:"+port)
		}
	}
	if e != nil { // already running: bring that one up
		r, _ := http.NewRequest("POST", "http://127.0.0.1:"+port+"/show", nil)
		r.Header.Set("X-RoGrind", "1")
		res, e := web.Do(r)
		if e != nil || res.StatusCode != 200 {
			fatal("RoGrind couldn't start because another program is using its port (" + port + ").")
		}
		return
	}
	dir, e := os.UserCacheDir()
	if e != nil {
		fatal("RoGrind couldn't find a place to save your data.")
		return
	}
	local := dir
	dir = filepath.Join(dir, "RoGrind")
	if e := os.MkdirAll(dir, 0o700); e != nil {
		fatal("RoGrind couldn't create its data folder.")
		return
	}
	a := &app{path: filepath.Join(dir, "data.json"), token: newID() + newID()}
	a.load()
	a.loadAccount()
	if b, e := os.ReadFile(a.picFile()); e == nil && picRe.Match(b) {
		a.pic, a.picN = string(b), 1
	}
	go http.Serve(ln, a.handler())
	go func() { a.refreshList(); a.loadIcons() }()
	go a.watch(local)
	go a.tick()
	go a.marketLoop()
	go a.socialLoop()
	go a.discordLoop()
	go a.syncLoop()
	go a.liveLoop()
	go a.updateLoop()
	runPlatform(a)
}
