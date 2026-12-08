package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// RoGrind finds the current game from Roblox's own log files. It only keeps
// the place ID and ignores everything else in the log.
var (
	joinRe  = regexp.MustCompile(`(?i)joining game '[^']*' place (\d{3,19})`)
	loadRe  = regexp.MustCompile(`(?i)game_?join_?loadtime.*?placeid:\s*(\d{3,19})`)
	stampRe = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z`)
	leaves  = [][]byte{[]byte("Time to disconnect replication data"), []byte("leaveUGCGameInternal"), []byte("handleGameWillClose")}
)

// oneLog follows a single log file. Roblox can have several open at once.
type oneLog struct {
	off   int64
	rest  []byte
	place int64
	at    time.Time // when the last join or leave happened
	last  time.Time // the newest time seen in the log
}

type logWatcher struct {
	dirs []string
	logs map[string]*oneLog
	// for the detection report
	files  int
	newest time.Time
	joins  int
}

// logDirs lists the places Roblox keeps its logs. The Xbox / Microsoft Store version can't write to the
// normal place, so Windows gives it a private folder. Which part of it has changed over time, so look through it.
func logDirs(local string) []string {
	d := []string{filepath.Join(local, "Roblox", "logs")}
	pkgs, _ := os.ReadDir(filepath.Join(local, "Packages"))
	for _, p := range pkgs {
		if strings.Contains(strings.ToLower(p.Name()), "roblox") {
			n := 0
			findLogs(filepath.Join(local, "Packages", p.Name()), 6, &n, &d)
		}
	}
	return d
}

func findLogs(dir string, deep int, n *int, out *[]string) {
	list, _ := os.ReadDir(dir)
	for _, f := range list {
		if *n++; *n > 4000 || len(*out) > 20 {
			return
		}
		if !f.IsDir() {
			continue
		}
		p := filepath.Join(dir, f.Name())
		if strings.EqualFold(f.Name(), "logs") {
			*out = append(*out, p)
		} else if deep > 0 {
			findLogs(p, deep-1, n, out)
		}
	}
}

func (w *logWatcher) line(l *oneLog, b []byte) {
	if m := stampRe.Find(b); m != nil {
		if t, e := time.Parse(time.RFC3339Nano, string(m)); e == nil {
			l.last = t
		}
	}
	m := joinRe.FindSubmatch(b)
	if m == nil && bytes.Contains(bytes.ToLower(b), []byte("loadtime")) {
		m = loadRe.FindSubmatch(b)
	}
	if m != nil {
		l.place, _ = strconv.ParseInt(string(m[1]), 10, 64)
		l.at = l.last
		w.joins++
		return
	}
	for _, x := range leaves {
		if bytes.Contains(b, x) {
			l.place, l.at = 0, l.last
		}
	}
}

func (w *logWatcher) read(name string, l *oneLog) {
	f, e := os.Open(name)
	if e != nil {
		return
	}
	defer f.Close()
	if st, e := f.Stat(); e == nil && st.Size() < l.off {
		*l = oneLog{}
	}
	buf := make([]byte, 256<<10)
	for {
		n, e := f.ReadAt(buf, l.off)
		l.off += int64(n)
		l.rest = append(l.rest, buf[:n]...)
		for {
			i := bytes.IndexByte(l.rest, '\n')
			if i < 0 {
				break
			}
			w.line(l, l.rest[:i])
			l.rest = l.rest[i+1:]
		}
		if len(l.rest) > 1<<20 {
			l.rest = nil
		}
		if e != nil || n == 0 {
			return
		}
	}
}

// poll returns the place being played. It reads every recent log, because Windows can be slow to
// update file times, so the newest-looking log isn't always the one in use.
func (w *logWatcher) poll() int64 {
	if w.logs == nil {
		w.logs = map[string]*oneLog{}
	}
	type file struct {
		name string
		t    time.Time
	}
	var all []file
	for _, d := range w.dirs {
		names, _ := filepath.Glob(filepath.Join(d, "*.log"))
		for _, n := range names {
			b := strings.ToLower(filepath.Base(n))
			if strings.Contains(b, "studio") || strings.Contains(b, "installer") {
				continue
			}
			if st, e := os.Stat(n); e == nil && time.Since(st.ModTime()) < 36*time.Hour {
				all = append(all, file{n, st.ModTime()})
			}
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].t.After(all[j].t) })
	if len(all) > 8 {
		all = all[:8]
	}
	w.files = len(all)
	keep := map[string]*oneLog{}
	var place int64
	var at time.Time
	for i, f := range all {
		l := w.logs[f.name]
		if l == nil {
			l = &oneLog{last: f.t.UTC()}
		}
		keep[f.name] = l
		w.read(f.name, l)
		if i == 0 {
			w.newest = f.t
		}
		if !l.at.IsZero() && l.at.After(at) {
			place, at = l.place, l.at
		}
	}
	w.logs = keep
	return place
}

var web = &http.Client{Timeout: 10 * time.Second}

func getJSON(url string, v any) error {
	r, e := web.Get(url)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return errors.New(r.Status)
	}
	return json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(v)
}

// lookup turns any place in a game into the game's main place and name.
func lookup(place int64) (int64, string, error) {
	var u struct {
		UniverseID int64 `json:"universeId"`
	}
	if e := getJSON(fmt.Sprintf("https://apis.roblox.com/universes/v1/places/%d/universe", place), &u); e != nil {
		return 0, "", e
	}
	var g struct {
		Data []struct {
			Name string `json:"name"`
			Root int64  `json:"rootPlaceId"`
		} `json:"data"`
	}
	if e := getJSON(fmt.Sprintf("https://games.roblox.com/v1/games?universeIds=%d", u.UniverseID), &g); e != nil {
		return 0, "", e
	}
	if len(g.Data) == 0 || g.Data[0].Root == 0 {
		return 0, "", errors.New("game not found")
	}
	return g.Data[0].Root, strings.TrimSpace(g.Data[0].Name), nil
}
