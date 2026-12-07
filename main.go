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
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html data/games.json
var files embed.FS

var repo = ""        // owner/name, set by the GitHub build
var version = "dev"  // set by the GitHub build
const port = "47823" // only reachable from this PC

type Timer struct {
	ID       string `json:"id"`
	Place    int64  `json:"place"`
	Game     string `json:"game"`
	Name     string `json:"name"`
	Secs     int64  `json:"secs"`
	EndsAt   int64  `json:"endsAt"`
	Notified bool   `json:"notified"`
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
	Place  int64  `json:"place"`
	Name   string `json:"name"`
	Macros string `json:"macros"` // allowed, not_allowed, unknown
	Codes  []Code `json:"codes"`
}
type Recent struct {
	Place int64  `json:"place"`
	Name  string `json:"name"`
	At    int64  `json:"at"`
}
type Data struct {
	Timers  []Timer           `json:"timers"`
	Goals   []Goal            `json:"goals"`
	Macros  []Macro           `json:"macros"`
	Codes   map[int64][]Code  `json:"codes"`
	Marks   map[string]string `json:"marks"`
	Recent  []Recent          `json:"recent"`
	Active  string            `json:"active"`
	Pin     bool              `json:"pin"`
	AgreeAt int64             `json:"agreeAt"`
}
type GameList struct {
	Updated string `json:"updated"`
	Games   []Game `json:"games"`
}

type app struct {
	mu     sync.Mutex
	d      Data
	list   GameList
	cur    Recent
	path   string
	token  string
	warn   string
	rec    recorder
	draft  string
	draftN int
	play   player
}

func newID() string { b := make([]byte, 8); rand.Read(b); return hex.EncodeToString(b) }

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
	if a.d.Codes == nil {
		a.d.Codes = map[int64][]Code{}
	}
	if a.d.Marks == nil {
		a.d.Marks = map[string]string{}
	}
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

func (a *app) watch(dir string) {
	w := &logWatcher{dir: dir}
	var seen int64
	known := map[int64]Recent{}
	var retry time.Time
	for ; ; time.Sleep(2 * time.Second) {
		place := w.poll()
		if !robloxRunning() {
			place = 0
		}
		if place == 0 {
			if seen != 0 {
				seen = 0
				a.mu.Lock()
				a.cur = Recent{}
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
		a.cur = r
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
	for ; ; time.Sleep(time.Second) {
		now := time.Now().Unix()
		a.mu.Lock()
		for i := range a.d.Timers {
			t := &a.d.Timers[i]
			if t.EndsAt > 0 && t.EndsAt <= now && !t.Notified {
				t.Notified = true
				a.save()
				go notify(t.Name+" is ready", t.Game)
			}
		}
		a.mu.Unlock()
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
		if !a.play.start(device{}, m.Name, ops, m.Loops, m.Speed, 15*time.Second, func() { panicKey(false) }) {
			return errors.New("A macro is already running")
		}
		return nil
	}
	return errors.New("Pick a macro for F6 first")
}

func (a *app) hotkey(k string) {
	if k == "window" {
		a.mu.Lock()
		pin := a.d.Pin
		a.mu.Unlock()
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
		e = a.record(!a.rec.active())
	}
	if e != nil {
		go notify("RoGrind", e.Error())
	}
}

func (a *app) record(on bool) error {
	if on {
		if n, _ := a.play.status(); n != "" {
			return errors.New("Stop the macro first")
		}
		a.rec.begin()
		recordHooks(true)
		return nil
	}
	if a.rec.active() {
		recordHooks(false)
		a.draft = a.rec.finish()
		a.draftN++
	}
	return nil
}

func (a *app) url() string { return "http://127.0.0.1:" + port + "/#" + a.token }

type request struct {
	Do, ID, Name, Code, Mark, Steps string
	Place                           int64
	Minutes, Target, Now, Speed     float64
	Loops                           int
	On                              bool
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
		a.d.Timers = append(a.d.Timers, Timer{ID: newID(), Place: q.Place, Game: a.gameName(q.Place), Name: name, Secs: s, EndsAt: now + s})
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
		a.d.Goals = append(a.d.Goals, Goal{newID(), q.Place, a.gameName(q.Place), name, q.Target, q.Now, now, q.Now, now})
	case "goalSet":
		for i := range a.d.Goals {
			if g := &a.d.Goals[i]; g.ID == q.ID {
				g.Now, g.NowAt = q.Now, now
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
		t, g, m := a.d.Timers[:0], a.d.Goals[:0], a.d.Macros[:0]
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
	case "macroActive":
		a.d.Active = q.ID
	case "macroPlay":
		return a.startMacro(q.ID)
	case "macroStop":
		a.play.halt()
		return nil
	case "agree":
		a.d.AgreeAt = now
	case "record":
		return a.record(q.On)
	case "open":
		if q.Place <= 0 {
			return errors.New("Unknown game")
		}
		openRoblox(q.Place)
		return nil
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

func (a *app) state() map[string]any {
	name, msg := a.play.status()
	a.mu.Lock()
	defer a.mu.Unlock()
	st := map[string]any{"d": a.d, "cur": a.cur, "updated": a.list.Updated, "game": a.game(a.cur.Place),
		"playing": name, "playMsg": msg, "recording": a.rec.active(), "draft": a.draft, "draftN": a.draftN,
		"warn": a.warn, "version": version, "now": time.Now().Unix()}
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
	m.HandleFunc("POST /api/do", auth(func(w http.ResponseWriter, r *http.Request) {
		var q request
		out := map[string]string{}
		if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); e != nil {
			out["error"] = "Check the numbers and try again"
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
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src data:; frame-ancestors 'none'")
		m.ServeHTTP(w, r)
	})
}

func main() {
	ln, e := net.Listen("tcp", "127.0.0.1:"+port)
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
	logs := filepath.Join(dir, "Roblox", "logs")
	dir = filepath.Join(dir, "RoGrind")
	if e := os.MkdirAll(dir, 0o700); e != nil {
		fatal("RoGrind couldn't create its data folder.")
		return
	}
	a := &app{path: filepath.Join(dir, "data.json"), token: newID() + newID()}
	a.load()
	go http.Serve(ln, a.handler())
	go a.refreshList()
	go a.watch(logs)
	go a.tick()
	runPlatform(a)
}
