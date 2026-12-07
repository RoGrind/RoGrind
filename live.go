package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// ---- live player counts, visits and pictures, from Roblox's public pages ----

type Live struct {
	Playing int64  `json:"playing"`
	Visits  int64  `json:"visits"`
	Favs    int64  `json:"favs"`
	Like    int    `json:"like"`  // percent, -1 unknown
	Trend   int    `json:"trend"` // percent change over about an hour
	Updated string `json:"updated"`
	Cover   string `json:"cover"`
}
type Fav struct {
	Place   int64  `json:"place"`
	Name    string `json:"name"`
	Seen    string `json:"seen"`
	AlertAt int64  `json:"alertAt"`
}
type sample struct{ at, n int64 }

func rbxImage(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && strings.HasSuffix(u.Host, ".rbxcdn.com")
}

// wanted lists games worth checking. a.mu must be held.
func (a *app) wanted() map[int64]bool {
	ids := map[int64]bool{}
	for _, g := range a.list.Games {
		ids[g.Place] = true
		if g.Universe != 0 {
			a.d.Uni[g.Place] = g.Universe
		}
	}
	for _, r := range a.d.Recent {
		ids[r.Place] = true
	}
	for _, f := range a.d.Favs {
		ids[f.Place] = true
	}
	for p := range a.found {
		ids[p] = true
	}
	delete(ids, 0)
	return ids
}

func (a *app) liveLoop() {
	for {
		a.mu.Lock()
		var all, missing, noCover []int64
		for p := range a.wanted() {
			if u := a.d.Uni[p]; u != 0 {
				all = append(all, u)
				if a.live[p].Cover == "" {
					noCover = append(noCover, u)
				}
			} else {
				missing = append(missing, p)
			}
		}
		a.mu.Unlock()
		for _, p := range missing {
			var u struct {
				ID int64 `json:"universeId"`
			}
			if getJSON(fmt.Sprintf("https://apis.roblox.com/universes/v1/places/%d/universe", p), &u) == nil && u.ID != 0 {
				a.mu.Lock()
				a.d.Uni[p] = u.ID
				a.mu.Unlock()
				all, noCover = append(all, u.ID), append(noCover, u.ID)
			}
		}
		chunks(all, 50, func(ids string) { a.fetchLive(ids) })
		chunks(noCover, 30, func(ids string) { a.fetchCovers(ids) })
		time.Sleep(90 * time.Second)
	}
}

func chunks(ids []int64, n int, f func(string)) {
	for len(ids) > 0 {
		k := min(n, len(ids))
		var s []string
		for _, i := range ids[:k] {
			s = append(s, fmt.Sprint(i))
		}
		f(strings.Join(s, ","))
		ids = ids[k:]
	}
}

type liveGame struct {
	ID      int64  `json:"id"`
	Playing int64  `json:"playing"`
	Visits  int64  `json:"visits"`
	Favs    int64  `json:"favoritedCount"`
	Updated string `json:"updated"`
}

func (a *app) fetchLive(ids string) {
	var g struct {
		Data []liveGame `json:"data"`
	}
	var v struct {
		Data []struct{ ID, UpVotes, DownVotes int64 } `json:"data"`
	}
	if getJSON("https://games.roblox.com/v1/games?universeIds="+ids, &g) != nil {
		return
	}
	getJSON("https://games.roblox.com/v1/games/votes?universeIds="+ids, &v)
	like := map[int64]int{}
	for _, x := range v.Data {
		if n := x.UpVotes + x.DownVotes; n > 0 {
			like[x.ID] = int(x.UpVotes * 100 / n)
		}
	}
	a.mu.Lock()
	a.applyLive(g.Data, like, time.Now().Unix())
	a.mu.Unlock()
}

// applyLive stores new numbers and spots favorites that updated. a.mu must be held.
func (a *app) applyLive(data []liveGame, like map[int64]int, now int64) {
	place := map[int64]int64{}
	for p, u := range a.d.Uni {
		place[u] = p
	}
	for _, x := range data {
		p := place[x.ID]
		if p == 0 {
			continue
		}
		l := a.live[p]
		l.Playing, l.Visits, l.Favs, l.Updated, l.Trend = x.Playing, x.Visits, x.Favs, x.Updated, 0
		if n, ok := like[x.ID]; ok {
			l.Like = n
		} else if l.Like == 0 {
			l.Like = -1
		}
		s := append(a.samples[p], sample{now, x.Playing})
		for len(s) > 1 && s[1].at <= now-3600 {
			s = s[1:]
		}
		a.samples[p] = s
		if s[0].n > 0 && now-s[0].at >= 1800 {
			l.Trend = int((x.Playing - s[0].n) * 100 / s[0].n)
		}
		a.live[p] = l
		for i := range a.d.Favs {
			f := &a.d.Favs[i]
			if f.Place != p || f.Seen == x.Updated || x.Updated == "" {
				continue
			}
			if f.Seen != "" && now-f.AlertAt > 6*3600 {
				f.AlertAt = now
				a.alert("updates", f.Name+" just updated", "Jump in and check what's new.")
			}
			f.Seen = x.Updated
			a.save()
		}
	}
}

func (a *app) fetchCovers(ids string) {
	var r struct {
		Data []struct {
			U int64 `json:"universeId"`
			T []struct {
				URL string `json:"imageUrl"`
			} `json:"thumbnails"`
		} `json:"data"`
	}
	if getJSON("https://thumbnails.roblox.com/v1/games/multiget/thumbnails?size=480x270&format=Png&countPerUniverse=1&universeIds="+ids, &r) != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for p, u := range a.d.Uni {
		for _, x := range r.Data {
			if x.U == u && len(x.T) > 0 && rbxImage(x.T[0].URL) {
				l := a.live[p]
				l.Cover = x.T[0].URL
				a.live[p] = l
			}
		}
	}
}

// ---- search all of Roblox ----

type found struct {
	Place    int64  `json:"place"`
	Universe int64  `json:"-"`
	Name     string `json:"name"`
}

func (a *app) search(q string) ([]found, error) {
	q = clip(q, 60)
	if q == "" {
		return nil, errors.New("Type a game to search for")
	}
	var r struct {
		Results []struct {
			Contents []struct {
				U    int64  `json:"universeId"`
				P    int64  `json:"rootPlaceId"`
				Name string `json:"name"`
				Ad   bool   `json:"isSponsored"`
				N    int64  `json:"playerCount"`
			} `json:"contents"`
		} `json:"searchResults"`
	}
	if getJSON("https://apis.roblox.com/search-api/omni-search?sessionId=rogrind&pageType=all&searchQuery="+url.QueryEscape(q), &r) != nil {
		return nil, errors.New("Couldn't search Roblox. Try again")
	}
	out := []found{}
	var us []int64
	seen := map[int64]bool{}
	a.mu.Lock()
	for _, g := range r.Results {
		for _, c := range g.Contents {
			if c.Ad || c.P == 0 || c.U == 0 || seen[c.P] || len(out) >= 12 {
				continue
			}
			seen[c.P] = true
			f := found{c.P, c.U, clip(c.Name, 100)}
			out, us = append(out, f), append(us, c.U)
			if len(a.found) > 200 {
				a.found = map[int64]found{}
			}
			a.found[c.P], a.d.Uni[c.P] = f, c.U
			if a.live[c.P].Playing == 0 {
				l := a.live[c.P]
				l.Playing, l.Like = c.N, -1
				a.live[c.P] = l
			}
		}
	}
	a.mu.Unlock()
	go func() {
		chunks(us, 50, func(ids string) { a.fetchLive(ids); a.fetchCovers(ids) })
	}()
	return out, nil
}

// ---- requests go to RoGrind's GitHub page ----

func requestURL(kind, title, text string) (string, error) {
	kinds := map[string]string{"game": "Game preset", "macro": "Macro", "code": "Code", "idea": "Idea", "bug": "Bug"}
	k, ok := kinds[kind]
	if !ok || title == "" {
		return "", errors.New("Say what you want first")
	}
	v := url.Values{"title": {k + ": " + title}, "body": {text + "\n\nSent from RoGrind " + version}}
	return "https://github.com/" + repo + "/issues/new?" + v.Encode(), nil
}

// ---- backup ----

// restore loads a backup, but keeps this PC's phone link and ban-warning choice.
func (a *app) restore(raw string) error {
	var d Data
	if json.Unmarshal([]byte(raw), &d) != nil || (d.Stats.Days == nil && d.Timers == nil && d.Macros == nil) {
		return errors.New("That isn't a RoGrind backup")
	}
	if len(d.Macros) > 500 || len(d.Timers) > 500 || len(d.Goals) > 500 || len(d.Favs) > 500 {
		return errors.New("That backup is too big")
	}
	for i := range d.Macros {
		m := &d.Macros[i]
		if _, e := parseMacro(m.Steps); e != nil {
			return errors.New("A macro in that backup doesn't work: " + m.Name)
		}
		if !(m.Speed >= .25 && m.Speed <= 4) {
			m.Speed = 1
		}
		m.Loops = max(0, m.Loops)
	}
	d.Phone, d.AgreeAt = a.d.Phone, a.d.AgreeAt
	a.d = d
	a.fill()
	return nil
}
