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
	"strconv"
	"strings"
	"time"
)

// RoGrind finds the current game from Roblox's own log files. It only keeps
// the place ID and ignores everything else in the log.
var joinRe = regexp.MustCompile(`! Joining game '[^']*' place (\d+)`)

type logWatcher struct {
	dir, file string
	off       int64
	rest      []byte
	place     int64
}

func (w *logWatcher) line(b []byte) {
	if m := joinRe.FindSubmatch(b); m != nil {
		w.place, _ = strconv.ParseInt(string(m[1]), 10, 64)
	} else if bytes.Contains(b, []byte("[FLog::Network] Time to disconnect replication data")) ||
		bytes.Contains(b, []byte("leaveUGCGameInternal")) {
		w.place = 0
	}
}

func (w *logWatcher) poll() int64 {
	names, _ := filepath.Glob(filepath.Join(w.dir, "*Player*.log"))
	var newest string
	var when time.Time
	for _, n := range names {
		if st, e := os.Stat(n); e == nil && st.ModTime().After(when) {
			newest, when = n, st.ModTime()
		}
	}
	if newest == "" {
		return 0
	}
	if newest != w.file {
		w.file, w.off, w.rest, w.place = newest, 0, nil, 0
	}
	f, e := os.Open(newest)
	if e != nil {
		return w.place
	}
	defer f.Close()
	if st, e := f.Stat(); e == nil && st.Size() < w.off {
		w.off, w.rest = 0, nil
	}
	buf := make([]byte, 256<<10)
	for {
		n, e := f.ReadAt(buf, w.off)
		w.off += int64(n)
		w.rest = append(w.rest, buf[:n]...)
		for {
			i := bytes.IndexByte(w.rest, '\n')
			if i < 0 {
				break
			}
			w.line(w.rest[:i])
			w.rest = w.rest[i+1:]
		}
		if len(w.rest) > 1<<20 {
			w.rest = nil
		}
		if e != nil || n == 0 {
			return w.place
		}
	}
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
