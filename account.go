package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Accounts are optional. Your Roblox account is your RoGrind account: you prove it's yours by
// putting a message in your Roblox bio, then pick a RoGrind password. Supabase stores and
// checks that password; RoGrind never saves it, and never sees your Roblox password.

var (
	cloudURL = "https://bkqosppdcyycvwgpomvd.supabase.co"
	cloudKey = "sb_publishable_s7C-GRYNuym2RT0HPn_Qtg_P7jlqPdg" // meant to be public
)

type Profile struct {
	Name     string `json:"name"`
	Bio      string `json:"bio"`
	Banner   string `json:"banner"`
	Roblox   string `json:"roblox"`
	RobloxID int64  `json:"robloxId"`
	Avatar   string `json:"avatar"`
	Ready    bool   `json:"ready"` // finished or skipped the welcome
}

// account lives in its own file so backups and online saves never include it.
type account struct {
	Refresh  string `json:"refresh"` // locked to this Windows user
	UID      string `json:"uid"`
	Username string `json:"username"`
	Verified bool   `json:"verified"`
	Hidden   bool   `json:"hidden"`
	Owner    bool   `json:"owner"`
	Rev      int64  `json:"rev"`
	Hash     string `json:"hash"`
	Saved    int64  `json:"saved"`
	// what the server has already been told about, for coins
	Counted              bool
	Goals, Timers, Codes int64
}

// linkTry is someone proving a Roblox account is theirs.
type linkTry struct {
	Claim  string `json:"claim"`
	Phrase string `json:"phrase"`
	Name   string `json:"name"`
	ID     int64  `json:"id"`
	Proven bool   `json:"proven"`
}

type session struct {
	account
	access   string
	expires  time.Time
	gen      int
	conflict bool // there's an online save this PC hasn't seen
	busy     bool
	msg      string
	link     linkTry
}

func (a *app) accountFile() string { return filepath.Join(filepath.Dir(a.path), "account.json") }

func (a *app) loadAccount() {
	if b, e := os.ReadFile(a.accountFile()); e == nil {
		json.Unmarshal(b, &a.me.account)
	}
}

func (a *app) saveAccount() {
	b, _ := json.Marshal(a.me.account)
	if os.WriteFile(a.accountFile()+".tmp", b, 0o600) == nil {
		os.Rename(a.accountFile()+".tmp", a.accountFile())
	}
}

func (a *app) accountView() map[string]any {
	m := &a.me
	return map[string]any{"on": m.UID != "", "uid": m.UID, "username": m.Username, "verified": m.UID != "" && m.Verified, "hidden": m.Hidden, "saved": m.Saved,
		"conflict": m.conflict, "busy": m.busy, "msg": m.msg, "link": map[string]any{"phrase": m.link.Phrase, "name": m.link.Name, "proven": m.link.Proven}, "owner": m.UID != "" && m.Owner}
}

var (
	errSignedOut = errors.New("Your sign-in ended. Sign in again")
	errOffline   = errors.New("Couldn't reach RoGrind online. Check your internet and try again")
)

// cloud calls Supabase. It returns the status so callers can tell refusals from outages.
func cloud(method, path, token string, body, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	r, e := http.NewRequest(method, cloudURL+path, rd)
	if e != nil {
		return 0, e
	}
	r.Header.Set("apikey", cloudKey)
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if strings.HasPrefix(path, "/rest/") && method != "GET" {
		r.Header.Set("Prefer", "return=representation")
	}
	res, e := web.Do(r)
	if e != nil {
		return 0, errOffline
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if e != nil {
		return 0, errOffline
	}
	if res.StatusCode/100 != 2 {
		var x struct {
			Error   string `json:"error"`
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		json.Unmarshal(b, &x)
		if strings.HasPrefix(path, "/rest/v1/rpc/") && x.Code == "P0001" {
			return res.StatusCode, errors.New(x.Message)
		}
		if strings.HasPrefix(path, "/functions/") && x.Error != "" {
			return res.StatusCode, errors.New(x.Error)
		}
		return res.StatusCode, errOffline
	}
	if out != nil && json.Unmarshal(b, out) != nil {
		return 0, errOffline
	}
	return res.StatusCode, nil
}

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expires int    `json:"expires_in"`
	User    struct {
		ID string `json:"id"`
	} `json:"user"`
}

// keep stores new tokens. a.mu must be held.
func (a *app) keep(t tokens) error {
	b, e := seal([]byte(t.Refresh))
	if e != nil {
		return errors.New("Windows couldn't store your sign-in safely")
	}
	a.me.Refresh = base64.StdEncoding.EncodeToString(b)
	a.me.access, a.me.expires = t.Access, time.Now().Add(time.Duration(t.Expires-60)*time.Second)
	a.me.UID = t.User.ID
	a.saveAccount()
	return nil
}

// cloudToken returns a working sign-in, renewing it when it's old. a.cloudMu must be held.
func (a *app) cloudToken() (string, error) {
	a.mu.Lock()
	m := a.me
	a.mu.Unlock()
	if m.UID == "" {
		return "", errors.New("Sign in first")
	}
	if m.access != "" && time.Now().Before(m.expires) {
		return m.access, nil
	}
	b, e := base64.StdEncoding.DecodeString(m.Refresh)
	if e == nil {
		b, e = unseal(b)
	}
	if e != nil {
		return "", errSignedOut
	}
	var t tokens
	if code, e := cloud("POST", "/auth/v1/token?grant_type=refresh_token", "", map[string]string{"refresh_token": string(b)}, &t); e != nil {
		if code == 400 || code == 401 || code == 403 {
			return "", errSignedOut
		}
		return "", e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.me.gen != m.gen {
		return "", errSignedOut
	}
	return t.Access, a.keep(t)
}

// claimStart gets a message to put in a Roblox bio.
func (a *app) claimStart(name string) error {
	var l linkTry
	if _, e := cloud("POST", "/functions/v1/account", "", map[string]string{"action": "start", "name": name}, &l); e != nil {
		return e
	}
	a.mu.Lock()
	a.me.link = linkTry{Claim: l.Claim, Phrase: l.Phrase, Name: l.Name, ID: l.ID}
	a.mu.Unlock()
	return nil
}

func (a *app) claimCheck() error {
	a.mu.Lock()
	l := a.me.link
	a.mu.Unlock()
	if _, e := cloud("POST", "/functions/v1/account", "", map[string]string{"action": "check", "claim": l.Claim}, nil); e != nil {
		return e
	}
	a.mu.Lock()
	if a.me.link.Claim == l.Claim {
		a.me.link.Proven = true
	}
	a.mu.Unlock()
	return nil
}

// claimFinish makes the account, or sets a new password if there already is one.
func (a *app) claimFinish(pass string) error {
	a.mu.Lock()
	l := a.me.link
	a.mu.Unlock()
	if _, e := cloud("POST", "/functions/v1/account", "", map[string]string{"action": "finish", "claim": l.Claim, "password": pass}, nil); e != nil {
		return e
	}
	a.mu.Lock()
	a.me.link = linkTry{}
	a.mu.Unlock()
	return a.signInID(l.ID, l.Name, pass)
}

var errNoMatch = errors.New("That username and password don't match")

func (a *app) signIn(name, pass string) error {
	if !rbxName.MatchString(name) || pass == "" {
		return errNoMatch
	}
	id, real, e := robloxUser(name)
	if e != nil {
		return e
	}
	return a.signInID(id, real, pass)
}

// signInID signs in by Roblox ID, which stays the same if the name changes.
func (a *app) signInID(id int64, name, pass string) error {
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	var t tokens
	if code, e := cloud("POST", "/auth/v1/token?grant_type=password", "", map[string]string{"email": fmt.Sprintf("rbx_%d@players.rogrind.invalid", id), "password": pass}, &t); e != nil {
		switch code {
		case 400, 401, 403, 422:
			return errNoMatch
		case 429:
			return errors.New("Too many tries. Wait a minute and try again")
		}
		return e
	}
	if t.Access == "" || t.Refresh == "" || t.User.ID == "" {
		return errOffline
	}
	a.mu.Lock()
	a.me = session{gen: a.me.gen + 1}
	a.me.Username = name
	e := a.keep(t)
	a.mu.Unlock()
	if e != nil {
		return e
	}
	a.linkRoblox(name)
	go func() { a.loadMarket(); a.checkIn() }()
	a.syncNow(false) // the sign-in worked either way; problems show in settings
	return nil
}

func (a *app) signOut() {
	a.mu.Lock()
	tok := a.me.access
	a.me = session{gen: a.me.gen + 1}
	a.mk.Owned, a.mk.Look, a.mk.Coins = nil, Look{}, 0
	os.Remove(a.accountFile())
	a.mu.Unlock()
	if tok != "" {
		go cloud("POST", "/auth/v1/logout?scope=local", tok, nil, nil)
	}
}

func (a *app) deleteAccount(name string) error {
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	tok, e := a.cloudToken()
	if e != nil {
		return e
	}
	if _, e := cloud("POST", "/functions/v1/account", tok, map[string]string{"action": "delete", "username": name}, nil); e != nil {
		return e
	}
	a.signOut()
	return nil
}

// ---- online saves ----

type cloudSave struct {
	Rev  int64  `json:"rev"`
	Data string `json:"data"`
}

// snapshot is what gets saved online: everything but the private phone link.
func (a *app) snapshot() ([]byte, string) {
	d := a.d
	d.Phone = Phone{}
	b, _ := json.Marshal(d)
	h := sha256.Sum256(b)
	return b, hex.EncodeToString(h[:])
}

func (a *app) sync(force bool) error {
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	return a.syncNow(force)
}

// syncNow saves online. It won't write over a save this PC hasn't seen unless forced. a.cloudMu must be held.
func (a *app) syncNow(force bool) error {
	a.mu.Lock()
	a.me.busy = true
	gen := a.me.gen
	a.mu.Unlock()
	e := a.push(force)
	if errors.Is(e, errSignedOut) {
		a.signOut()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.me.gen == gen || errors.Is(e, errSignedOut) {
		a.me.busy, a.me.msg = false, ""
		if e != nil {
			a.me.msg = e.Error()
		}
	}
	return e
}

func (a *app) push(force bool) error {
	tok, e := a.cloudToken()
	if e != nil {
		return e
	}
	a.mu.Lock()
	uid, rev := a.me.UID, a.me.Rev
	b, hash := a.snapshot()
	st := a.d.Stats.view(time.Now())
	banner := a.d.Profile.Banner
	a.mu.Unlock()
	if len(b) > 1000000 {
		return errors.New("Your save is too big to keep online")
	}
	var have []cloudSave
	if _, e := cloud("GET", "/rest/v1/saves?select=rev&user_id=eq."+uid, tok, nil, &have); e != nil {
		return e
	}
	var got []cloudSave
	next := map[string]any{"data": string(b), "updated_at": time.Now().UTC().Format(time.RFC3339)}
	if len(have) == 0 {
		next["rev"] = 1
		_, e = cloud("POST", "/rest/v1/saves?select=rev", tok, next, &got)
	} else {
		if force {
			rev = have[0].Rev
		}
		next["rev"] = rev + 1
		// only matches if nobody saved since we last looked
		_, e = cloud("PATCH", fmt.Sprintf("/rest/v1/saves?select=rev&user_id=eq.%s&rev=eq.%d", uid, rev), tok, next, &got)
	}
	if e != nil {
		return e
	}
	// keep the public profile current, and see if it's verified
	pub := map[string]any{"level": min(st["level"].(int64), 1000), "hours": min(st["all"].(int64)/3600, 100000), "streak": st["streak"], "badges": st["earned"]}
	if banner != "" {
		pub["banner"] = banner
	}
	var me []struct {
		Username string `json:"username"`
		Verified bool   `json:"verified"`
		Visible  bool   `json:"visible"`
		Owner    bool   `json:"owner"`
	}
	cloud("PATCH", "/rest/v1/profiles?select=username,verified,visible,owner&id=eq."+uid, tok, pub, &me)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.me.UID != uid {
		return nil
	}
	if len(me) == 1 {
		a.me.Username, a.me.Verified, a.me.Hidden = me[0].Username, me[0].Verified, !me[0].Visible
		a.me.Owner = me[0].Owner
	}
	if len(got) == 1 {
		a.me.Rev, a.me.Hash, a.me.Saved, a.me.conflict = got[0].Rev, hash, time.Now().Unix(), false
	} else {
		a.me.conflict = true
	}
	a.saveAccount()
	return nil
}

// pull replaces what's on this PC with the online save.
func (a *app) pull() error {
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	tok, e := a.cloudToken()
	if e != nil {
		return e
	}
	a.mu.Lock()
	uid := a.me.UID
	a.mu.Unlock()
	var s []cloudSave
	if _, e := cloud("GET", "/rest/v1/saves?select=rev,data&user_id=eq."+uid, tok, nil, &s); e != nil {
		return e
	}
	if len(s) != 1 {
		return errors.New("You don't have an online save yet")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if e := a.restore(s[0].Data); e != nil {
		return errors.New("Your online save is damaged, so RoGrind kept what's on this PC")
	}
	a.save()
	_, a.me.Hash = a.snapshot()
	a.me.Rev, a.me.Saved, a.me.conflict = s[0].Rev, time.Now().Unix(), false
	a.saveAccount()
	return nil
}

func (a *app) syncLoop() {
	for {
		time.Sleep(2 * time.Minute)
		a.mu.Lock()
		_, h := a.snapshot()
		due := a.me.UID != "" && !a.me.conflict && h != a.me.Hash
		a.mu.Unlock()
		if due {
			a.sync(false)
		}
	}
}

// ---- other players ----

type player2 struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Banner   string `json:"banner"`
	Level    int    `json:"level"`
	Hours    int    `json:"hours"`
	Streak   int    `json:"streak"`
	Badges   int    `json:"badges"`
	Verified bool   `json:"verified"`
	Owner    bool   `json:"owner"`
	Roblox   int64  `json:"roblox_id"`
	Seen     string `json:"last_seen"`
	Look
	Pic string `json:"show"`
}

func (a *app) players(q string) ([]player2, error) {
	a.cloudMu.Lock()
	tok, e := a.cloudToken()
	a.cloudMu.Unlock()
	if e != nil {
		return nil, e
	}
	path := "/rest/v1/profiles?select=id,username,banner,level,hours,streak,badges,verified,owner,roblox_id,last_seen,bio,deco,effect,name_style,bg,border,pic&visible=is.true&order=level.desc,hours.desc&limit=30"
	if q = strings.TrimPrefix(strings.TrimSpace(q), "@"); q != "" {
		if !regexp.MustCompile(`^\w{1,20}$`).MatchString(q) {
			return []player2{}, nil
		}
		path += "&username=ilike." + url.QueryEscape(strings.ReplaceAll(q, "_", `\_`)+"*")
	}
	out := []player2{}
	if _, e = cloud("GET", path, tok, nil, &out); e != nil {
		return out, e
	}
	// without a picture of their own, use their Roblox one
	var ids []int64
	for _, p := range out {
		if p.Roblox > 0 {
			ids = append(ids, p.Roblox)
		}
	}
	pics := map[int64]string{}
	chunks(ids, 50, func(s string) {
		var r struct {
			Data []struct {
				ID  int64  `json:"targetId"`
				URL string `json:"imageUrl"`
			} `json:"data"`
		}
		getJSON("https://thumbnails.roblox.com/v1/users/avatar-headshot?size=150x150&format=Png&userIds="+s, &r)
		for _, d := range r.Data {
			if rbxImage(d.URL) {
				pics[d.ID] = d.URL
			}
		}
	})
	for i := range out {
		out[i].Pic = pics[out[i].Roblox]
		if u := picURL(out[i].Custom); u != "" {
			out[i].Pic = u
		}
	}
	return out, nil
}

func (a *app) setVisible(on bool) error {
	a.cloudMu.Lock()
	defer a.cloudMu.Unlock()
	tok, e := a.cloudToken()
	if e != nil {
		return e
	}
	a.mu.Lock()
	uid := a.me.UID
	a.mu.Unlock()
	if _, e := cloud("PATCH", "/rest/v1/profiles?select=id&id=eq."+uid, tok, map[string]any{"visible": on}, nil); e != nil {
		return e
	}
	a.mu.Lock()
	a.me.Hidden = !on
	a.saveAccount()
	a.mu.Unlock()
	return nil
}

// ---- Roblox profile picture, from a public username ----

var rbxName = regexp.MustCompile(`^\w{3,20}$`)

var usersURL = "https://users.roblox.com"

func robloxUser(name string) (int64, string, error) {
	var u struct {
		Data []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	b, _ := json.Marshal(map[string]any{"usernames": []string{name}, "excludeBannedUsers": true})
	r, e := web.Post(usersURL+"/v1/usernames/users", "application/json", bytes.NewReader(b))
	if e != nil {
		return 0, "", errors.New("Couldn't reach Roblox. Try again")
	}
	defer r.Body.Close()
	if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&u) != nil {
		return 0, "", errors.New("Couldn't reach Roblox. Try again")
	}
	if len(u.Data) == 0 {
		return 0, "", errors.New("Roblox doesn't have a player with that name")
	}
	return u.Data[0].ID, u.Data[0].Name, nil
}

func (a *app) linkRoblox(name string) error {
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if name == "" {
		a.mu.Lock()
		a.d.Profile.Roblox, a.d.Profile.RobloxID, a.d.Profile.Avatar = "", 0, ""
		a.save()
		a.mu.Unlock()
		return nil
	}
	if !rbxName.MatchString(name) {
		return errors.New("That isn't a Roblox username")
	}
	id, real, e := robloxUser(name)
	if e != nil {
		return e
	}
	var t struct {
		Data []struct {
			URL string `json:"imageUrl"`
		} `json:"data"`
	}
	getJSON(fmt.Sprintf("https://thumbnails.roblox.com/v1/users/avatar-headshot?size=150x150&format=Png&userIds=%d", id), &t)
	a.mu.Lock()
	defer a.mu.Unlock()
	p := &a.d.Profile
	p.Roblox, p.RobloxID, p.Avatar = real, id, ""
	if len(t.Data) > 0 && rbxImage(t.Data[0].URL) {
		p.Avatar = t.Data[0].URL
	}
	if p.Name == "" {
		p.Name = p.Roblox
	}
	a.save()
	return nil
}

// account handles actions that talk to the internet, so they can't hold the lock.
func (a *app) account(q request) (bool, error) {
	if done, e := a.marketAction(q); done {
		return true, e
	}
	name := strings.TrimPrefix(strings.TrimSpace(q.Name), "@")
	switch q.Do {
	case "signIn":
		return true, a.signIn(name, q.Password)
	case "claimStart":
		return true, a.claimStart(name)
	case "claimCheck":
		return true, a.claimCheck()
	case "claimFinish":
		return true, a.claimFinish(q.Password)
	case "claimCancel":
		a.mu.Lock()
		a.me.link = linkTry{}
		a.mu.Unlock()
	case "claimOpen":
		a.mu.Lock()
		id := a.me.link.ID
		a.mu.Unlock()
		openLink(fmt.Sprintf("https://www.roblox.com/users/%d/profile", id))
	case "signOut":
		a.signOut()
	case "deleteAccount":
		return true, a.deleteAccount(name)
	case "visible":
		return true, a.setVisible(q.On)
	case "sync":
		return true, a.sync(false)
	case "useCloud":
		return true, a.pull()
	case "usePC":
		return true, a.sync(true)
	case "roblox":
		return true, a.linkRoblox(q.Name)
	case "update":
		return true, a.update()
	case "updateCheck":
		a.refreshList()
		return true, a.checkUpdate()
	default:
		return false, nil
	}
	return true, nil
}
