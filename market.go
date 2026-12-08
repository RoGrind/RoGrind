package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Coins, the market, reports and the online count. The server keeps the coins and
// checks every purchase, so the app can't give itself anything.

type Item struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	About string `json:"about"`
	Price int    `json:"price"`
}

type Look struct {
	Bio    string `json:"bio"`
	Deco   string `json:"deco"`
	Effect string `json:"effect"`
	Name   string `json:"name_style"`
	BG     string `json:"bg"`
	Border string `json:"border"`
	Custom string `json:"pic"`
}

type market struct {
	Items    []Item          `json:"items"`
	Owned    map[string]bool `json:"owned"`
	Look     Look            `json:"look"`
	Coins    int             `json:"coins"`
	Online   int             `json:"online"`
	Accounts int             `json:"accounts"`
	Got      int             `json:"got"` // coins from the last check-in
	GotN     int             `json:"gotN"`
}

func randomUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&15|64, b[8]&63|128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// rpc runs one of the server's actions as the signed-in player.
func (a *app) rpc(name string, body, out any) error {
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	tok, e := a.cloudToken()
	if e != nil {
		return e
	}
	_, e = cloud("POST", "/rest/v1/rpc/"+name, tok, body, out)
	return e
}

func (a *app) loadMarket() error {
	var items []Item
	if _, e := cloud("GET", "/rest/v1/items?select=*&order=price", "", nil, &items); e != nil {
		return e
	}
	a.mu.Lock()
	a.mk.Items = items
	uid := a.me.UID
	a.mu.Unlock()
	if uid == "" {
		return nil
	}
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	tok, e := a.cloudToken()
	if e != nil {
		return e
	}
	var own []struct {
		Item string `json:"item"`
	}
	var look []Look
	if _, e := cloud("GET", "/rest/v1/owned?select=item", tok, nil, &own); e != nil {
		return e
	}
	if _, e := cloud("GET", "/rest/v1/profiles?select=bio,deco,effect,name_style,bg,border,pic&id=eq."+uid, tok, nil, &look); e != nil {
		return e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.me.UID != uid {
		return nil
	}
	a.mk.Owned = map[string]bool{}
	for _, o := range own {
		a.mk.Owned[o.Item] = true
	}
	if len(look) == 1 {
		if a.mk.Look.Custom != "" && look[0].Custom == "" && a.pic != "" {
			// it was taken down, so stop showing it here too
			os.Remove(a.picFile())
			a.pic = ""
			a.picN++
		}
		look[0].Custom = picURL(look[0].Custom)
		a.mk.Look = look[0]
		a.d.Profile.Bio = look[0].Bio
	}
	return nil
}

// checkIn tells the server the app is open and reports what got done since last time.
func (a *app) checkIn() error {
	a.mu.Lock()
	if a.me.UID == "" {
		a.mu.Unlock()
		return nil
	}
	s, m := &a.d.Stats, &a.me
	uid := m.UID
	if !m.Counted { // only count things done while signed in
		m.Goals, m.Timers, m.Codes, m.Counted = s.Goals, s.Timers, s.Codes, true
		a.saveAccount()
	}
	g, t, c := s.Goals, s.Timers, s.Codes
	body := map[string]any{"in_game": a.cur.Place != 0, "goals": min(max(0, g-m.Goals), 100), "timers": min(max(0, t-m.Timers), 100), "codes": min(max(0, c-m.Codes), 100)}
	a.mu.Unlock()
	var r struct{ Coins, Got int }
	if e := a.rpc("beat", body, &r); e != nil {
		return e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.me.UID != uid {
		return nil
	}
	a.mk.Coins = r.Coins
	if r.Got > 0 { // a check-in that came too soon pays nothing, so try those again next time
		a.me.Goals, a.me.Timers, a.me.Codes = g, t, c
		a.mk.Got = r.Got
		a.mk.GotN++
		a.saveAccount()
	} else if g < a.me.Goals || t < a.me.Timers || c < a.me.Codes {
		a.me.Goals, a.me.Timers, a.me.Codes = g, t, c // loaded an older save
	}
	return nil
}

func (a *app) marketLoop() {
	id := randomUUID() // new every time the app opens
	for n := 0; ; n++ {
		var c struct{ Online, Accounts int }
		if _, e := cloud("POST", "/rest/v1/rpc/ping", "", map[string]string{"app": id}, &c); e == nil {
			a.mu.Lock()
			a.mk.Online, a.mk.Accounts = c.Online, c.Accounts
			a.mu.Unlock()
		}
		if n%10 == 0 {
			a.loadMarket()
		}
		a.checkIn()
		time.Sleep(time.Minute)
	}
}

func (a *app) item(id string) *Item {
	for i := range a.mk.Items {
		if a.mk.Items[i].ID == id {
			return &a.mk.Items[i]
		}
	}
	return nil
}

func (a *app) buy(id string) error {
	var r struct{ Coins int }
	if e := a.rpc("buy", map[string]string{"want": id}, &r); e != nil {
		return e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.mk.Coins = r.Coins
	if a.mk.Owned == nil {
		a.mk.Owned = map[string]bool{}
	}
	a.mk.Owned[id] = true
	return nil
}

func (a *app) equip(id string, on bool) error {
	a.mu.Lock()
	i := a.item(id)
	a.mu.Unlock()
	if i == nil {
		return errors.New("That item isn't for sale")
	}
	var want any
	val := ""
	if on {
		want, val = id, id
	}
	if e := a.rpc("equip", map[string]any{"slot": i.Kind, "want": want}, nil); e != nil {
		return e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	l := &a.mk.Look
	switch i.Kind {
	case "deco":
		l.Deco = val
	case "effect":
		l.Effect = val
	case "name":
		l.Name = val
	case "bg":
		l.BG = val
	case "border":
		l.Border = val
	}
	return nil
}

func (a *app) setBio(t string) error {
	a.mu.Lock()
	on, same := a.me.UID != "", a.mk.Look.Bio == strings.TrimSpace(t)
	a.mu.Unlock()
	if !on || same {
		return nil // signed out, it only shows on this PC
	}
	var r struct{ Bio string }
	if e := a.rpc("set_bio", map[string]string{"t": t}, &r); e != nil {
		return e
	}
	a.mu.Lock()
	a.mk.Look.Bio, a.d.Profile.Bio = r.Bio, r.Bio
	a.mu.Unlock()
	return nil
}

// ---- your own picture: checked by the server before anyone else sees it ----

var picPath = regexp.MustCompile(`^[0-9a-f-]{36}/[0-9a-f-]{36}\.jpg$`)

func picURL(p string) string {
	if !picPath.MatchString(p) {
		return ""
	}
	return cloudURL + "/storage/v1/object/public/avatars/" + p
}

// sendPicture puts a picture online, or takes it down if it's empty.
func (a *app) sendPicture(b64 string) error {
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	tok, e := a.cloudToken()
	if e != nil {
		return e
	}
	body := map[string]string{"action": "upload", "image": b64}
	if b64 == "" {
		body = map[string]string{"action": "remove"}
	}
	var r struct{ Pic string }
	if _, e := cloud("POST", "/functions/v1/picture", tok, body, &r); e != nil {
		return e
	}
	a.mu.Lock()
	a.mk.Look.Custom = picURL(r.Pic)
	a.mu.Unlock()
	return nil
}

var picRe = regexp.MustCompile(`^data:image/(png|jpeg|webp);base64,([A-Za-z0-9+/]+=*)$`)

func (a *app) picFile() string { return filepath.Join(filepath.Dir(a.path), "picture.txt") }

func (a *app) setPicture(s string) error {
	a.mu.Lock()
	on := a.me.UID != ""
	a.mu.Unlock()
	if s == "" {
		if on {
			if e := a.sendPicture(""); e != nil {
				return e
			}
		}
		os.Remove(a.picFile())
	} else {
		m := picRe.FindStringSubmatch(s)
		if m == nil || len(s) > 400000 {
			return errors.New("Pick a picture (PNG, JPG or WebP)")
		}
		b, e := base64.StdEncoding.DecodeString(m[2])
		if e != nil || !strings.HasPrefix(http.DetectContentType(b), "image/"+m[1]) {
			return errors.New("That picture didn't load")
		}
		if on {
			if m[1] != "jpeg" {
				return errors.New("That picture didn't load")
			}
			if e := a.sendPicture(m[2]); e != nil {
				return e
			}
		}
		if os.WriteFile(a.picFile(), []byte(s), 0o600) != nil {
			return errors.New("Couldn't save your picture")
		}
	}
	a.mu.Lock()
	a.pic = s
	a.picN++
	a.mu.Unlock()
	return nil
}

// ---- macros people post ----

func (a *app) sharedMacros(place int64, q string, newest bool) ([]json.RawMessage, error) {
	body := map[string]any{"p": place, "q": clip(q, 40), "newest": newest}
	out := []json.RawMessage{}
	a.mu.Lock()
	on := a.me.UID != ""
	a.mu.Unlock()
	if on {
		return out, a.rpc("macro_find", body, &out)
	}
	_, e := cloud("POST", "/rest/v1/rpc/macro_find", "", body, &out)
	return out, e
}

// getMacro copies a posted macro to yours.
func (a *app) getMacro(q request) error {
	n, e := strconv.ParseInt(q.ID, 10, 64)
	if e != nil {
		return errors.New("That macro is gone")
	}
	var out *struct{ Steps string }
	a.mu.Lock()
	on := a.me.UID != ""
	a.mu.Unlock()
	if on {
		e = a.rpc("macro_get", map[string]any{"m": n}, &out)
	} else {
		_, e = cloud("POST", "/rest/v1/rpc/macro_get", "", map[string]any{"m": n}, &out)
	}
	if e != nil {
		return e
	}
	if out == nil {
		return errors.New("That macro is gone")
	}
	if e := a.do(request{Do: "macroSave", Name: q.Name, Steps: out.Steps, Loops: q.Loops, Speed: 1, Place: q.Place}); e != nil {
		return e
	}
	a.mu.Lock()
	if l := len(a.d.Macros); l > 0 {
		a.d.Active = a.d.Macros[l-1].ID
		a.save()
	}
	a.mu.Unlock()
	if on {
		a.rpc("macro_act", map[string]any{"m": n, "act": "add"}, nil)
	}
	return nil
}

func (a *app) postMacro(q request) error {
	a.mu.Lock()
	var m *Macro
	for i := range a.d.Macros {
		if a.d.Macros[i].ID == q.ID {
			c := a.d.Macros[i]
			m = &c
		}
	}
	game := ""
	if m != nil {
		game = a.gameName(m.Place)
	}
	a.mu.Unlock()
	if m == nil {
		return errors.New("That macro is gone")
	}
	if m.Place == 0 {
		return errors.New("Pick a game for it first")
	}
	if _, e := parseMacro(m.Steps); e != nil {
		return e
	}
	return a.rpc("macro_post", map[string]any{"p": m.Place, "game": game, "name": q.Name, "about": q.Steps, "steps": m.Steps, "loops": m.Loops}, nil)
}

// marketAction handles market, report and moderation actions.
func (a *app) marketAction(q request) (bool, error) {
	switch q.Do {
	case "macroPost":
		return true, a.postMacro(q)
	case "macroGet":
		return true, a.getMacro(q)
	case "macroDo":
		n, e := strconv.ParseInt(q.ID, 10, 64)
		if e != nil {
			return true, errors.New("That macro is gone")
		}
		return true, a.rpc("macro_act", map[string]any{"m": n, "act": q.Code}, nil)
	case "buy":
		return true, a.buy(q.ID)
	case "equip":
		return true, a.equip(q.ID, q.On)
	case "bio":
		return true, a.setBio(q.Steps)
	case "picture":
		return true, a.setPicture(q.Raw)
	case "report":
		return true, a.rpc("report", map[string]string{"who": q.ID, "why": q.Code}, nil)
	case "mod":
		if e := a.rpc("mod_act", map[string]string{"who": q.ID, "act": q.Code}, nil); e != nil {
			return true, e
		}
		if q.Code == "pic" || q.Code == "day" || q.Code == "week" || q.Code == "ban" {
			a.cloudMu.Lock()
			defer a.cloudMu.Unlock()
			tok, e := a.cloudToken()
			if e == nil {
				_, e = cloud("POST", "/functions/v1/picture", tok, map[string]string{"action": "purge", "who": q.ID}, nil)
			}
			return true, e
		}
		return true, nil
	case "site":
		u, e := url.Parse("https://www.roblox.com/users/" + url.PathEscape(q.ID) + "/profile")
		if e != nil || !regexp.MustCompile(`^\d{1,15}$`).MatchString(q.ID) {
			return true, errors.New("Unknown player")
		}
		openLink(u.String())
		return true, nil
	}
	return false, nil
}
