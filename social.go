package main

import (
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

// Friends, daily quests and leaderboards. The server decides all of it.

type friend struct {
	player2
	Online bool   `json:"online"`
	Place  int64  `json:"place"` // what they're playing, if they share it
	Game   string `json:"game"`
}

type boardRow struct {
	player2
	Val  int64 `json:"val"`
	Rank int   `json:"rank"`
}

// dlink is the connection to the RoGrind Discord server.
type dlink struct {
	Invite string `json:"invite"`
	Name   string `json:"name"` // your Discord name, once it's connected
	Code   string `json:"code"` // what to type in Discord
	till   time.Time
}

var inviteRe = regexp.MustCompile(`^https://discord\.gg/[\w-]{2,32}$`)

func (a *app) discordInfo() error {
	a.mu.Lock()
	uid := a.me.UID
	a.mu.Unlock()
	var r dlink
	var e error
	if uid != "" {
		e = a.rpc("discord_info", map[string]any{}, &r)
	} else {
		_, e = cloud("POST", "/rest/v1/rpc/discord_info", "", map[string]any{}, &r)
	}
	if e != nil {
		return e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.me.UID != uid {
		return nil
	}
	if !inviteRe.MatchString(r.Invite) {
		r.Invite = ""
	}
	if r.Name == "" && time.Now().Before(a.dlink.till) {
		r.Code, r.till = a.dlink.Code, a.dlink.till
	}
	a.dlink = r
	return nil
}

type quest struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Goal    int    `json:"goal"`
	Now     int    `json:"now"`
	Coins   int    `json:"coins"`
	Claimed bool   `json:"claimed"`
}

type social struct {
	Friends []friend  `json:"friends"`
	Asks    []player2 `json:"asks"`
	Sent    []string  `json:"sent"`
	Quests  []quest   `json:"quests"`
	loaded  bool
}

// syncFriends shares what you're playing with friends (unless that's off) and gets theirs.
func (a *app) syncFriends() error {
	a.mu.Lock()
	uid, place, name := a.me.UID, a.cur.Place, a.cur.Name
	if a.d.HideGame {
		place, name = 0, ""
	}
	a.mu.Unlock()
	if uid == "" {
		return nil
	}
	var r social
	if e := a.rpc("friends_sync", map[string]any{"p": place, "g": name}, &r); e != nil {
		return e
	}
	var ps []*player2
	for i := range r.Friends {
		ps = append(ps, &r.Friends[i].player2)
	}
	for i := range r.Asks {
		ps = append(ps, &r.Asks[i])
	}
	a.faces(ps)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.me.UID != uid {
		return nil
	}
	had := map[string]bool{}
	for _, p := range a.soc.Asks {
		had[p.ID] = true
	}
	for _, p := range r.Asks {
		if a.soc.loaded && !had[p.ID] {
			go notify("Friend request", p.Username+" wants to be friends on RoGrind.")
		}
	}
	r.Quests, r.loaded = a.soc.Quests, true
	a.soc = r
	return nil
}

func (a *app) syncQuests() error {
	a.mu.Lock()
	uid := a.me.UID
	a.mu.Unlock()
	if uid == "" {
		return nil
	}
	var q []quest
	if e := a.rpc("quests_today", map[string]any{}, &q); e != nil {
		return e
	}
	a.mu.Lock()
	if a.me.UID == uid {
		a.soc.Quests = q
	}
	a.mu.Unlock()
	return nil
}

func (a *app) claimQuest(id string) error {
	var r struct{ Coins, Got int }
	if e := a.rpc("quest_claim", map[string]string{"q": id}, &r); e != nil {
		return e
	}
	a.mu.Lock()
	a.mk.Coins, a.mk.Got = r.Coins, r.Got
	a.mk.GotN++
	a.mu.Unlock()
	a.syncQuests()
	return nil
}

func (a *app) leaders(kind string) (out struct {
	Top []boardRow      `json:"top"`
	Me  json.RawMessage `json:"me"`
}, e error) {
	if e = a.rpc("board", map[string]string{"kind": kind}, &out); e != nil {
		return
	}
	var ps []*player2
	for i := range out.Top {
		ps = append(ps, &out.Top[i].player2)
	}
	a.faces(ps)
	return
}

// faces fills in pictures: their own, or else their Roblox one.
func (a *app) faces(ps []*player2) {
	a.mu.Lock()
	if a.heads == nil || len(a.heads) > 5000 {
		a.heads = map[int64]string{}
	}
	var ids []int64
	for _, p := range ps {
		if _, ok := a.heads[p.Roblox]; !ok && p.Roblox > 0 {
			ids = append(ids, p.Roblox)
		}
	}
	a.mu.Unlock()
	got := map[int64]string{}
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
				got[d.ID] = d.URL
			}
		}
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, v := range got {
		a.heads[k] = v
	}
	for _, p := range ps {
		p.Pic = a.heads[p.Roblox]
		if u := picURL(p.Custom); u != "" {
			p.Pic = u
		}
	}
}

func (a *app) socialAction(q request) (bool, error) {
	switch q.Do {
	case "friend":
		if !rbxName.MatchString(q.Name) || q.Code != "add" && q.Code != "remove" {
			return true, errors.New("Type their Roblox username")
		}
		if e := a.rpc("friend_act", map[string]string{"who": q.Name, "act": q.Code}, nil); e != nil {
			return true, e
		}
		return true, a.syncFriends()
	case "dcCode":
		var r dlink
		if e := a.rpc("discord_code", map[string]any{}, &r); e != nil {
			return true, e
		}
		a.mu.Lock()
		a.dlink.Code, a.dlink.till = r.Code, time.Now().Add(10*time.Minute)
		a.mu.Unlock()
		return true, nil
	case "dcCheck":
		return true, a.discordInfo()
	case "dcUnlink":
		if e := a.rpc("discord_unlink", map[string]any{}, nil); e != nil {
			return true, e
		}
		return true, a.discordInfo()
	case "dcJoin":
		a.mu.Lock()
		u := a.dlink.Invite
		a.mu.Unlock()
		if u == "" {
			return true, errors.New("The Discord server isn't open yet")
		}
		openLink(u)
		return true, nil
	case "claim":
		return true, a.claimQuest(q.ID)
	}
	return false, nil
}

func (a *app) socialLoop() {
	time.Sleep(3 * time.Second)
	for n := 0; ; n++ {
		a.syncFriends()
		a.syncQuests()
		a.discordInfo()
		time.Sleep(time.Minute)
	}
}
