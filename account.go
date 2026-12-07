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
	"slices"
	"strings"
	"time"
)

// Signing in is optional. It uses GitHub, and saves your stuff to a secret
// gist on your own GitHub account, so RoGrind doesn't run a server.

var (
	ghAPI    = "https://api.github.com"
	ghSite   = "https://github.com"
	saveName = "rogrind-save.json"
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

// account lives in its own file so backups and cloud saves never include it.
type account struct {
	Token  string `json:"token"` // locked to this Windows user
	ID     int64  `json:"id"`
	Login  string `json:"login"`
	Avatar string `json:"avatar"`
	Gist   string `json:"gist"`
	Rev    string `json:"rev"`
	Hash   string `json:"hash"`
	Saved  int64  `json:"saved"`
}

type session struct {
	account
	code     string // shown while signing in
	try      int
	conflict bool // the cloud has a save this PC hasn't seen
	busy     bool
	msg      string
}

func (a *app) accountFile() string { return filepath.Join(filepath.Dir(a.path), "account.json") }

func (a *app) loadAccount() {
	if b, e := os.ReadFile(a.accountFile()); e == nil {
		json.Unmarshal(b, &a.me.account)
	}
}

func (a *app) saveAccount() {
	b, _ := json.Marshal(a.me.account)
	os.WriteFile(a.accountFile(), b, 0o600)
}

func (a *app) accountView() map[string]any {
	m := &a.me
	return map[string]any{"on": m.Login != "", "login": m.Login, "avatar": m.Avatar, "saved": m.Saved, "code": m.code, "conflict": m.conflict, "busy": m.busy,
		"msg": m.msg, "ready": a.list.Client != "", "verified": m.ID != 0 && slices.Contains(a.list.Verified, m.ID)}
}

var errSignedOut = errors.New("Your sign-in ended. Sign in again")

func gh(method, u, token string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	r, e := http.NewRequest(method, u, rd)
	if e != nil {
		return e
	}
	r.Header.Set("Accept", "application/vnd.github+json")
	r.Header.Set("Authorization", "Bearer "+token)
	res, e := web.Do(r)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		return errSignedOut
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("GitHub said %s", res.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
}

func postForm(u string, v url.Values, out any) error {
	r, e := http.NewRequest("POST", u, strings.NewReader(v.Encode()))
	if e != nil {
		return e
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, e := web.Do(r)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

func (a *app) signIn() error {
	a.mu.Lock()
	client := a.list.Client
	a.me.try++
	try := a.me.try
	a.mu.Unlock()
	if client == "" {
		return errors.New("Sign-in isn't turned on yet")
	}
	var d struct {
		Device   string `json:"device_code"`
		Code     string `json:"user_code"`
		Expires  int    `json:"expires_in"`
		Interval int    `json:"interval"`
	}
	if postForm(ghSite+"/login/device/code", url.Values{"client_id": {client}, "scope": {"gist"}}, &d) != nil || d.Code == "" {
		return errors.New("Couldn't reach GitHub. Try again")
	}
	a.mu.Lock()
	a.me.code, a.me.msg = d.Code, ""
	a.mu.Unlock()
	openLink(ghSite + "/login/device")
	go func() {
		e := a.waitForSignIn(client, d.Device, try, time.Duration(max(1, d.Interval))*time.Second, time.Now().Add(time.Duration(d.Expires)*time.Second))
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.me.try == try {
			a.me.code = ""
			if e != nil {
				a.me.msg = e.Error()
			}
		}
	}()
	return nil
}

func (a *app) waitForSignIn(client, device string, try int, every time.Duration, until time.Time) error {
	for time.Now().Before(until) {
		time.Sleep(every)
		a.mu.Lock()
		old := a.me.try != try
		a.mu.Unlock()
		if old {
			return nil
		}
		var t struct {
			Token string `json:"access_token"`
			Error string `json:"error"`
		}
		if postForm(ghSite+"/login/oauth/access_token", url.Values{"client_id": {client}, "device_code": {device}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}, &t) != nil {
			continue
		}
		switch {
		case t.Token != "":
			return a.signedIn(t.Token, try)
		case t.Error == "slow_down":
			every += 5 * time.Second
		case t.Error == "authorization_pending":
		case t.Error == "access_denied":
			return errors.New("You canceled the sign-in")
		default:
			return errors.New("That sign-in didn't work. Try again")
		}
	}
	return errors.New("The code ran out. Try again")
}

func (a *app) signedIn(token string, try int) error {
	var u struct {
		ID     int64  `json:"id"`
		Login  string `json:"login"`
		Avatar string `json:"avatar_url"`
	}
	if e := gh("GET", ghAPI+"/user", token, nil, &u); e != nil || u.ID == 0 {
		return errors.New("Couldn't finish signing in. Try again")
	}
	b, e := seal([]byte(token))
	if e != nil {
		return errors.New("Windows couldn't store your sign-in safely")
	}
	if p, e := url.Parse(u.Avatar); e != nil || p.Host != "avatars.githubusercontent.com" {
		u.Avatar = ""
	}
	a.mu.Lock()
	if a.me.try != try {
		a.mu.Unlock()
		return nil
	}
	a.me.account = account{Token: base64.StdEncoding.EncodeToString(b), ID: u.ID, Login: u.Login, Avatar: u.Avatar}
	a.saveAccount()
	a.mu.Unlock()
	return a.sync(false)
}

func (a *app) signOut() {
	a.mu.Lock()
	a.me = session{try: a.me.try + 1}
	os.Remove(a.accountFile())
	a.mu.Unlock()
}

type gist struct {
	ID    string `json:"id"`
	Files map[string]struct {
		Content   string `json:"content"`
		Truncated bool   `json:"truncated"`
	} `json:"files"`
	History []struct {
		Version string `json:"version"`
	} `json:"history"`
}

func (g gist) rev() string {
	if len(g.History) > 0 {
		return g.History[0].Version
	}
	return ""
}

func (a *app) cloudToken() (string, error) {
	a.mu.Lock()
	t := a.me.Token
	a.mu.Unlock()
	if t == "" {
		return "", errors.New("Sign in first")
	}
	b, e := base64.StdEncoding.DecodeString(t)
	if e == nil {
		b, e = unseal(b)
	}
	if e != nil {
		return "", errSignedOut
	}
	return string(b), nil
}

var gistID = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

func (a *app) cloudGist(tok string) (*gist, error) {
	a.mu.Lock()
	id := a.me.Gist
	a.mu.Unlock()
	if id == "" {
		var all []gist
		if e := gh("GET", ghAPI+"/gists?per_page=100", tok, nil, &all); e != nil {
			return nil, e
		}
		for _, g := range all {
			if _, ok := g.Files[saveName]; ok && gistID.MatchString(g.ID) {
				id = g.ID
				break
			}
		}
		if id == "" {
			return nil, nil
		}
	}
	var g gist
	if e := gh("GET", ghAPI+"/gists/"+id, tok, nil, &g); e != nil {
		return nil, e
	}
	return &g, nil
}

// snapshot is what goes to the cloud: everything but the private phone link.
func (a *app) snapshot() ([]byte, string) {
	d := a.d
	d.Phone = Phone{}
	b, _ := json.Marshal(d)
	h := sha256.Sum256(b)
	return b, hex.EncodeToString(h[:])
}

// sync saves to the cloud. It won't write over a save this PC hasn't seen unless forced.
func (a *app) sync(force bool) error {
	a.mu.Lock()
	if a.me.busy || a.me.Login == "" {
		a.mu.Unlock()
		return nil
	}
	a.me.busy = true
	try := a.me.try
	a.mu.Unlock()
	e := a.push(force)
	a.mu.Lock()
	if a.me.try == try {
		a.me.busy, a.me.msg = false, ""
	}
	a.mu.Unlock()
	return a.syncErr(e)
}

func (a *app) syncErr(e error) error {
	if e == nil {
		return nil
	}
	if errors.Is(e, errSignedOut) {
		a.signOut()
	} else {
		e = errors.New("Couldn't reach your cloud save. RoGrind will try again")
	}
	a.mu.Lock()
	a.me.msg = e.Error()
	a.mu.Unlock()
	return e
}

func (a *app) push(force bool) error {
	tok, e := a.cloudToken()
	if e != nil {
		return e
	}
	g, e := a.cloudGist(tok)
	if e != nil {
		return e
	}
	a.mu.Lock()
	if g != nil && !force && g.rev() != a.me.Rev {
		a.me.conflict = true
		a.mu.Unlock()
		return nil
	}
	b, hash := a.snapshot()
	a.mu.Unlock()
	body := map[string]any{"files": map[string]any{saveName: map[string]string{"content": string(b)}}}
	var out gist
	if g == nil {
		body["description"], body["public"] = "RoGrind save", false
		e = gh("POST", ghAPI+"/gists", tok, body, &out)
	} else {
		e = gh("PATCH", ghAPI+"/gists/"+g.ID, tok, body, &out)
	}
	if e != nil {
		return e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.me.Login != "" {
		a.me.Gist, a.me.Rev, a.me.Hash, a.me.Saved, a.me.conflict = out.ID, out.rev(), hash, time.Now().Unix(), false
		a.saveAccount()
	}
	return nil
}

// pull replaces what's on this PC with the cloud save.
func (a *app) pull() error {
	tok, e := a.cloudToken()
	if e != nil {
		return a.syncErr(e)
	}
	g, e := a.cloudGist(tok)
	if e != nil {
		return a.syncErr(e)
	}
	if g == nil || g.Files[saveName].Truncated {
		return errors.New("Couldn't read your cloud save")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if e := a.restore(g.Files[saveName].Content); e != nil {
		return errors.New("Your cloud save is damaged, so RoGrind kept what's on this PC")
	}
	a.save()
	_, a.me.Hash = a.snapshot()
	a.me.Gist, a.me.Rev, a.me.Saved, a.me.conflict = g.ID, g.rev(), time.Now().Unix(), false
	a.saveAccount()
	return nil
}

func (a *app) syncLoop() {
	for {
		time.Sleep(2 * time.Minute)
		a.mu.Lock()
		_, h := a.snapshot()
		due := a.me.Login != "" && !a.me.conflict && h != a.me.Hash
		a.mu.Unlock()
		if due {
			a.sync(false)
		}
	}
}

// ---- Roblox profile picture, from a public username ----

var rbxName = regexp.MustCompile(`^\w{3,20}$`)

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
	var u struct {
		Data []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	b, _ := json.Marshal(map[string]any{"usernames": []string{name}, "excludeBannedUsers": true})
	r, e := web.Post("https://users.roblox.com/v1/usernames/users", "application/json", bytes.NewReader(b))
	if e != nil {
		return errors.New("Couldn't reach Roblox. Try again")
	}
	defer r.Body.Close()
	if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&u) != nil {
		return errors.New("Couldn't reach Roblox. Try again")
	}
	if len(u.Data) == 0 {
		return errors.New("Roblox doesn't have a player with that name")
	}
	var t struct {
		Data []struct {
			URL string `json:"imageUrl"`
		} `json:"data"`
	}
	getJSON(fmt.Sprintf("https://thumbnails.roblox.com/v1/users/avatar-headshot?size=150x150&format=Png&userIds=%d", u.Data[0].ID), &t)
	a.mu.Lock()
	defer a.mu.Unlock()
	p := &a.d.Profile
	p.Roblox, p.RobloxID, p.Avatar = u.Data[0].Name, u.Data[0].ID, ""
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
	switch q.Do {
	case "signIn":
		return true, a.signIn()
	case "signCancel":
		a.mu.Lock()
		a.me.try++
		a.me.code = ""
		a.mu.Unlock()
	case "signOut":
		a.signOut()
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
