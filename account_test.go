package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAccounts(t *testing.T) {
	var save *cloudSave
	dead, checked, refreshes := false, false, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		if strings.HasPrefix(r.URL.Path, "/rest/") && r.Header.Get("Authorization") != "Bearer acc" {
			w.WriteHeader(401)
			return
		}
		switch r.Method + r.URL.Path {
		case "POST/functions/v1/account":
			switch {
			case b["action"] == "start":
				fmt.Fprint(w, `{"claim":"c1","phrase":"grind apple","name":"Carter","id":77}`)
			case b["claim"] != "c1" || b["action"] == "finish" && !checked:
				w.WriteHeader(400)
				fmt.Fprint(w, `{"error":"Check your bio first"}`)
			default:
				checked = true
				fmt.Fprint(w, `{}`)
			}
		case "POST/v1/usernames/users":
			fmt.Fprint(w, `{"data":[{"id":77,"name":"Carter"}]}`)
		case "POST/auth/v1/token":
			if b["email"] != nil && b["email"] != "rbx_77@players.rogrind.invalid" {
				t.Error("wrong email", b["email"])
			}
			if b["password"] == "wrong" || dead {
				w.WriteHeader(400)
				return
			}
			if b["refresh_token"] != nil {
				refreshes++
			}
			fmt.Fprint(w, `{"access_token":"acc","refresh_token":"ref","expires_in":3600,"user":{"id":"u1"}}`)
		case "GET/rest/v1/saves":
			if save == nil {
				fmt.Fprint(w, "[]")
			} else {
				json.NewEncoder(w).Encode([]cloudSave{*save})
			}
		case "POST/rest/v1/saves", "PATCH/rest/v1/saves":
			if r.Method == "PATCH" && r.URL.Query().Get("rev") != fmt.Sprintf("eq.%d", save.Rev) {
				fmt.Fprint(w, "[]")
				return
			}
			save = &cloudSave{int64(b["rev"].(float64)), b["data"].(string)}
			json.NewEncoder(w).Encode([]cloudSave{*save})
		case "PATCH/rest/v1/profiles":
			if b["verified"] != nil {
				t.Error("tried to verify itself")
			}
			fmt.Fprint(w, `[{"username":"Carter","verified":true,"visible":true}]`)
		}
	}))
	defer srv.Close()
	if os.Getenv("ROGRIND_LIVE") != "" {
		t.Skip()
	}
	cloudURL, usersURL = srv.URL, srv.URL
	a, b := testApp(t), testApp(t)
	if e := a.signIn("carter", "wrong"); e == nil || a.me.UID != "" {
		t.Fatal("bad password worked")
	}
	a.d.Phone = Phone{On: true, Topic: "secret-topic"}
	a.do(request{Do: "timerAdd", Name: "PC one", Minutes: 5})
	if e := a.claimStart("carter"); e != nil || a.me.link.Phrase != "grind apple" {
		t.Fatal(e)
	}
	if a.claimFinish("longpassword") == nil || a.me.UID != "" {
		t.Fatal("skipped the bio check")
	}
	if e := a.claimCheck(); e != nil || !a.me.link.Proven {
		t.Fatal(e)
	}
	if e := a.claimFinish("longpassword"); e != nil || a.me.link.Claim != "" || !a.me.Verified || a.me.Username != "Carter" {
		t.Fatal(e, a.accountView())
	}
	if !strings.Contains(save.Data, "PC one") || strings.Contains(save.Data, "secret-topic") || strings.Contains(save.Data, "longpassword") {
		t.Fatal(save.Data)
	}
	if f, _ := os.ReadFile(a.accountFile()); strings.Contains(string(f), "longpassword") {
		t.Fatal("saved a secret")
	}
	b.do(request{Do: "timerAdd", Name: "PC two", Minutes: 5})
	b.signIn("carter", "longpassword")
	if !b.me.conflict || strings.Contains(save.Data, "PC two") {
		t.Fatal("wrote over the online save")
	}
	if e := b.pull(); e != nil || b.d.Timers[0].Name != "PC one" || b.me.conflict {
		t.Fatal(e)
	}
	b.do(request{Do: "timerAdd", Name: "Newer", Minutes: 5})
	b.sync(false)
	if a.sync(false); !a.me.conflict || !strings.Contains(save.Data, "Newer") {
		t.Fatal("lost a newer save")
	}
	if a.sync(true); a.me.conflict || strings.Contains(save.Data, "Newer") {
		t.Fatal("keep this PC didn't work")
	}
	a.me.expires = time.Now()
	if e := a.sync(false); e != nil || refreshes != 1 {
		t.Fatal(e, refreshes)
	}
	dead, a.me.expires = true, time.Now()
	if a.sync(false); a.me.UID != "" || a.me.msg == "" || len(a.d.Timers) != 1 {
		t.Fatal("an ended sign-in should sign out and keep everything")
	}
}

// TestLiveAccounts runs against the real service. ROGRIND_LIVE is a claim made ahead of time for
// Roblox's own account, whose message is words already in its bio. It deletes the account after.
func TestLiveAccounts(t *testing.T) {
	claim := os.Getenv("ROGRIND_LIVE")
	if claim == "" {
		t.Skip()
	}
	pass := "pw-" + newID() + newID()
	a := testApp(t)
	a.do(request{Do: "timerAdd", Name: "live", Minutes: 5})
	if e := a.claimStart("no such name!"); e == nil {
		t.Error("took a bad name")
	}
	if e := a.claimStart("builderman"); e != nil || a.me.link.ID != 156 || len(strings.Fields(a.me.link.Phrase)) != 7 {
		t.Fatal("start: ", e, a.me.link)
	}
	if e := a.claimCheck(); e == nil || !strings.Contains(e.Error(), "isn't in your bio") {
		t.Error("SECURITY: check: ", e)
	}
	if e := a.claimFinish(pass); e == nil {
		t.Fatal("SECURITY: made an account without proof")
	}
	for _, act := range []string{"signup", "reset"} {
		if _, e := cloud("POST", "/functions/v1/account", "", map[string]string{"action": act, "username": "abc_" + newID()[:8], "password": pass}, nil); e == nil {
			t.Error("SECURITY: old way still works: ", act)
		}
	}
	a.me.link = linkTry{Claim: claim, ID: 1, Name: "Roblox"}
	if e := a.claimFinish(pass); e == nil {
		t.Fatal("SECURITY: finished before checking")
	}
	if e := a.claimCheck(); e != nil {
		t.Fatal("check: ", e)
	}
	if e := a.claimFinish("short"); e == nil {
		t.Error("took a short password")
	}
	if e := a.claimFinish(pass); e != nil {
		t.Fatal("finish: ", e)
	}
	defer func() {
		if e := a.deleteAccount("roblox"); e != nil {
			t.Error("CLEANUP FAILED: ", e)
		} else if a.signIn("Roblox", pass) == nil {
			t.Error("deleted account still works")
		}
	}()
	if a.me.msg != "" || a.me.Rev != 1 || a.me.conflict || a.me.Username != "Roblox" || !a.me.Verified || a.me.Owner {
		t.Fatal("save: ", a.me.msg, a.accountView())
	}
	b := testApp(t)
	b.me.link = linkTry{Claim: claim, ID: 1, Name: "Roblox"}
	if b.claimFinish("hijack-"+pass) == nil {
		t.Error("SECURITY: used a claim twice")
	}
	if b.signIn("Roblox", "nope-"+pass) == nil {
		t.Error("SECURITY: wrong password worked")
	}
	for _, x := range []struct {
		m, p, tok string
		body      any
	}{
		{"PATCH", "/rest/v1/profiles?id=eq." + a.me.UID, a.me.access, map[string]any{"verified": true}},
		{"PATCH", "/rest/v1/profiles?id=eq." + a.me.UID, a.me.access, map[string]any{"owner": true}},
		{"PATCH", "/rest/v1/profiles?id=eq." + a.me.UID, a.me.access, map[string]any{"roblox_id": 2}},
		{"PATCH", "/rest/v1/profiles?id=eq." + a.me.UID, a.me.access, map[string]any{"username": "x_x"}},
		{"GET", "/rest/v1/claims?select=*", a.me.access, nil}, {"GET", "/rest/v1/claims?select=*", "", nil}, {"GET", "/rest/v1/recovery?select=*", a.me.access, nil},
		{"GET", "/rest/v1/links?select=*", a.me.access, nil}, {"GET", "/rest/v1/limits?select=*", a.me.access, nil}, {"GET", "/rest/v1/profiles?select=*", "", nil}, {"GET", "/rest/v1/saves?select=*", "", nil},
		{"POST", "/rest/v1/rpc/end_sessions", a.me.access, map[string]any{"who": a.me.UID}}, {"POST", "/rest/v1/rpc/hit_limit", a.me.access, map[string]any{"k": "x", "most": 1}},
	} {
		if c, e := cloud(x.m, x.p, x.tok, x.body, nil); e == nil {
			t.Error("SECURITY: allowed ", x.m, x.p, c)
		}
	}
	if e := b.signIn("roblox", pass); e != nil || !b.me.conflict {
		t.Fatal("second PC: ", e)
	}
	if e := b.pull(); e != nil || len(b.d.Timers) != 1 {
		t.Fatal("pull: ", e)
	}
	// market, bios, reports
	if e := a.loadMarket(); e != nil || len(a.mk.Items) < 20 {
		t.Error("market: ", e)
	}
	time.Sleep(2 * time.Second)
	if e := a.checkIn(); e != nil || a.mk.Coins < 50 || a.mk.Coins > 60 {
		t.Error("coins: ", e, a.mk.Coins)
	}
	had := a.mk.Coins
	if a.checkIn(); a.mk.Coins != had {
		t.Error("SECURITY: coins for checking in twice")
	}
	if e := a.buy("crown"); e == nil || !strings.Contains(e.Error(), "more coins") {
		t.Error("SECURITY: bought without coins: ", e)
	}
	if e := a.equip("crown", true); e == nil {
		t.Error("SECURITY: wore something it doesn't own")
	}
	for _, x := range []string{"f u c k", "go to evil.com", "call 555 123 4567", "add me on discord", "sh1t", "nig" + "ger"} {
		if a.setBio(x) == nil {
			t.Error("SECURITY: bio allowed: ", x)
		}
	}
	if e := a.setBio("I grind Bee Swarm and I'm class of the assassins."); e != nil {
		t.Error("bio: ", e)
	}
	if e := a.rpc("report", map[string]string{"who": a.me.UID, "why": "bio"}, nil); e == nil {
		t.Error("reported itself")
	}
	if e := a.rpc("mod_list", map[string]any{}, nil); e == nil || !strings.Contains(e.Error(), "owner") {
		t.Error("SECURITY: read reports: ", e)
	}
	if e := a.rpc("mod_act", map[string]string{"who": a.me.UID, "act": "ban"}, nil); e == nil {
		t.Error("SECURITY: moderated")
	}
	for _, x := range []map[string]any{{"coins": 9999}, {"deco": "crown"}, {"bio": "x"}, {"last_coin": nil}, {"suspended_until": nil}} {
		if _, e := cloud("PATCH", "/rest/v1/profiles?id=eq."+a.me.UID, a.me.access, x, nil); e == nil {
			t.Error("SECURITY: changed ", x)
		}
	}
	for _, p := range []string{"profiles?select=coins", "profiles?select=suspended_until", "reports?select=*", "presence?select=*", "coin_days?select=*"} {
		if _, e := cloud("GET", "/rest/v1/"+p, a.me.access, nil, nil); e == nil {
			t.Error("SECURITY: read ", p)
		}
	}
	if e := a.rpc("pay", map[string]any{"u": a.me.UID, "k": "x", "want": 9, "each": 9, "most": 99}, nil); e == nil {
		t.Error("SECURITY: paid itself")
	}
	if _, e := cloud("POST", "/rest/v1/owned", a.me.access, map[string]any{"user_id": a.me.UID, "item": "crown"}, nil); e == nil {
		t.Error("SECURITY: gave itself an item")
	}
	// posting macros
	if _, e := a.sharedMacros(0, "", true); e != nil {
		t.Fatal("macro posting isn't set up: ", e)
	}
	a.do(request{Do: "macroSave", Name: "Test macro", Steps: "# hi fuck\nclick\nkey E\nwait 50", Speed: 1, Place: 920587237})
	a.do(request{Do: "macroSave", Name: "Chat macro", Steps: "key SLASH\nkey H\nkey ENTER", Speed: 1, Place: 920587237})
	a.do(request{Do: "macroSave", Name: "Anywhere", Steps: "click", Speed: 1})
	ms := a.d.Macros
	for _, bad := range []request{{ID: ms[1].ID, Name: "Chat spam"}, {ID: ms[2].ID, Name: "No game"}, {ID: ms[0].ID, Name: "sh1t macro"}, {ID: ms[0].ID, Name: "x"}, {ID: ms[0].ID, Name: "Good name", Steps: "join evil.com"}} {
		if a.postMacro(bad) == nil {
			t.Error("SECURITY: posted ", bad)
		}
	}
	if e := a.postMacro(request{ID: ms[0].ID, Name: "Live test macro", Steps: "It clicks"}); e != nil {
		t.Fatal("post: ", e)
	}
	type sm struct {
		ID                  int64
		Name, Steps, Author string
		Mine                bool
	}
	find := func(x *app) (out []sm) {
		l, e := x.sharedMacros(920587237, "live test", true)
		if e != nil {
			t.Error("find macros: ", e)
		}
		for _, r := range l {
			var m sm
			json.Unmarshal(r, &m)
			out = append(out, m)
		}
		return
	}
	got := find(a)
	if len(got) != 1 || !got[0].Mine || got[0].Author != "Roblox" {
		t.Fatal("shared: ", got)
	}
	if e := a.getMacro(request{ID: fmt.Sprint(got[0].ID), Name: "Copied", Place: 1}); e != nil || a.d.Macros[len(a.d.Macros)-1].Steps != "click\nkey e\nwait 50" {
		t.Error("get: ", e)
	}
	if g := find(testApp(t)); len(g) != 1 || g[0].Mine { // signed out
		t.Error("others can't see it: ", g)
	}
	for _, x := range []string{"add"} {
		if e := a.rpc("macro_act", map[string]any{"m": got[0].ID, "act": x}, nil); e != nil {
			t.Error(x, e)
		}
	}
	for _, x := range []string{"report", "keep", "up", "down"} {
		if a.rpc("macro_act", map[string]any{"m": got[0].ID, "act": x}, nil) == nil {
			t.Error("SECURITY: ", x)
		}
	}
	if a.rpc("macro_mod", map[string]any{}, nil) == nil {
		t.Error("SECURITY: macro reports")
	}
	if _, e := cloud("POST", "/rest/v1/rpc/macro_act", "", map[string]any{"m": got[0].ID, "act": "delete"}, nil); e == nil {
		t.Error("SECURITY: deleted while signed out")
	}
	if _, e := cloud("GET", "/rest/v1/shared?select=*", a.me.access, nil, nil); e == nil {
		t.Error("SECURITY: read shared")
	}
	if e := a.rpc("macro_act", map[string]any{"m": got[0].ID, "act": "delete"}, nil); e != nil || len(find(a)) != 0 {
		t.Error("delete: ", e)
	}
	// pictures
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for i := 0; i < 256*256; i++ {
		img.Set(i%256, i/256, color.RGBA{uint8(i), uint8(i / 256), 120, 255})
	}
	var jb bytes.Buffer
	jpeg.Encode(&jb, img, nil)
	if e := a.setPicture("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jb.Bytes())); e != nil || a.mk.Look.Custom == "" {
		t.Fatal("picture: ", e)
	}
	pu := a.mk.Look.Custom
	if r, e := web.Get(pu); e != nil || r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/jpeg" {
		t.Error("picture isn't public: ", e, r)
	}
	if l, e := a.players("robl"); e != nil || len(l) != 1 || l[0].Pic != pu {
		t.Error("others can't see it: ", e, l)
	}
	for _, x := range []string{"PGh0bWw+", base64.StdEncoding.EncodeToString(append([]byte{0xff, 0xd8, 0xff}, "junk"...))} {
		if a.sendPicture(x) == nil {
			t.Error("SECURITY: took a bad file")
		}
	}
	if c, e := cloud("POST", "/functions/v1/picture", "", map[string]string{"action": "upload"}, nil); e == nil || c != 401 {
		t.Error("SECURITY: picture without sign-in", c)
	}
	if c, e := cloud("POST", "/functions/v1/picture", a.me.access, map[string]string{"action": "purge", "who": a.me.UID}, nil); e == nil || c != 403 {
		t.Error("SECURITY: purged", c)
	}
	if _, e := cloud("POST", "/storage/v1/object/avatars/"+a.me.UID+"/x.jpg", a.me.access, "x", nil); e == nil {
		t.Error("SECURITY: skipped the picture check")
	}
	if _, e := cloud("PATCH", "/rest/v1/profiles?id=eq."+a.me.UID, a.me.access, map[string]any{"pic": "x"}, nil); e == nil {
		t.Error("SECURITY: set its own picture path")
	}
	if e := a.setPicture(""); e != nil || a.mk.Look.Custom != "" {
		t.Error("remove: ", e)
	}
	var c struct{ Online, Accounts int }
	if _, e := cloud("POST", "/rest/v1/rpc/ping", "", map[string]string{"app": randomUUID()}, &c); e != nil || c.Online < 1 || c.Accounts < 1 {
		t.Error("counts: ", e, c)
	}
	if l, e := a.players("robl"); e != nil || len(l) != 1 {
		t.Error("find: ", e, l)
	}
	if e := a.setVisible(false); e != nil {
		t.Error(e)
	}
}

func TestUndoAndProfile(t *testing.T) {
	a := testApp(t)
	a.do(request{Do: "timerAdd", Name: "x", Minutes: 5})
	id := a.d.Timers[0].ID
	a.do(request{Do: "delete", ID: id})
	if len(a.d.Timers) != 0 || a.do(request{Do: "undo"}) != nil || len(a.d.Timers) != 1 || a.d.Timers[0].ID != id {
		t.Fatal(a.d.Timers)
	}
	if a.do(request{Do: "undo"}) == nil {
		t.Error("undid twice")
	}
	a.do(request{Do: "profile", Name: "Carter", Steps: "hi", Mark: "sunset"})
	if a.d.Profile.Name != "Carter" || !a.d.Profile.Ready {
		t.Error(a.d.Profile)
	}
}
