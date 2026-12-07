package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAccounts(t *testing.T) {
	var save *cloudSave
	dead, refreshes := false, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		if strings.HasPrefix(r.URL.Path, "/rest/") && r.Header.Get("Authorization") != "Bearer acc" {
			w.WriteHeader(401)
			return
		}
		switch r.Method + r.URL.Path {
		case "POST/functions/v1/account":
			if b["username"] == "taken" {
				w.WriteHeader(400)
				fmt.Fprint(w, `{"error":"That username is taken"}`)
				return
			}
			fmt.Fprint(w, `{"recovery":"AAAAA-BBBBB"}`)
		case "POST/auth/v1/token":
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
	cloudURL = srv.URL
	a, b := testApp(t), testApp(t)
	if e := a.signUp("taken", "longpassword"); e == nil || e.Error() != "That username is taken" {
		t.Fatal(e)
	}
	if e := a.signIn("carter", "wrong"); e == nil || a.me.UID != "" {
		t.Fatal("bad password worked")
	}
	a.d.Phone = Phone{On: true, Topic: "secret-topic"}
	a.do(request{Do: "timerAdd", Name: "PC one", Minutes: 5})
	if e := a.signUp("carter", "longpassword"); e != nil || a.me.recovery == "" || !a.me.Verified || a.me.Username != "Carter" {
		t.Fatal(e, a.accountView())
	}
	if !strings.Contains(save.Data, "PC one") || strings.Contains(save.Data, "secret-topic") || strings.Contains(save.Data, "longpassword") {
		t.Fatal(save.Data)
	}
	if f, _ := os.ReadFile(a.accountFile()); strings.Contains(string(f), "longpassword") || strings.Contains(string(f), "AAAAA-BBBBB") {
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

// TestLiveAccounts runs against the real service with a throwaway account. Only runs when asked.
func TestLiveAccounts(t *testing.T) {
	if os.Getenv("ROGRIND_LIVE") == "" {
		t.Skip()
	}
	name, pass := "t_"+newID(), "pw-"+newID()+newID()
	name = name[:18]
	a := testApp(t)
	a.do(request{Do: "timerAdd", Name: "live", Minutes: 5})
	if e := a.signUp(name, "short"); e == nil {
		t.Error("took a short password")
	}
	if e := a.signUp("admin", pass); e == nil {
		t.Error("took a reserved name")
	}
	if e := a.signUp(name, pass); e != nil {
		t.Fatal("sign up: ", e)
	}
	defer func() {
		if e := a.deleteAccount(name); e != nil {
			t.Error("CLEANUP FAILED for ", name, ": ", e)
		} else if a.signIn(name, pass+"2") == nil {
			t.Error("deleted account still works")
		}
	}()
	code := a.me.recovery
	if a.me.msg != "" || a.me.Rev != 1 || a.me.conflict || a.me.Username != name {
		t.Fatal("save: ", a.me.msg, a.me.Rev, a.me.Username)
	}
	if e := testApp(t).signUp(strings.ToUpper(name), pass); e == nil {
		t.Error("name taken twice")
	}
	// nobody can verify themselves, read secrets, or get in without signing in
	for _, x := range []struct{ m, p, tok string }{
		{"PATCH", "/rest/v1/profiles?id=eq." + a.me.UID, a.me.access}, {"GET", "/rest/v1/recovery?select=*", a.me.access}, {"GET", "/rest/v1/limits?select=*", a.me.access},
		{"GET", "/rest/v1/profiles?select=*", ""}, {"GET", "/rest/v1/saves?select=*", ""}, {"POST", "/rest/v1/rpc/end_sessions", a.me.access}, {"POST", "/rest/v1/rpc/hit_limit", a.me.access}} {
		body := any(map[string]any{"verified": true})
		if strings.Contains(x.p, "end_sessions") {
			body = map[string]any{"who": a.me.UID}
		} else if strings.Contains(x.p, "hit_limit") {
			body = map[string]any{"k": "x", "most": 1}
		}
		if x.m == "GET" {
			body = nil
		}
		if c, e := cloud(x.m, x.p, x.tok, body, nil); e == nil {
			t.Error("SECURITY: allowed ", x.m, x.p, c)
		}
	}
	var all []cloudSave
	if _, e := cloud("GET", "/rest/v1/saves?select=rev", a.me.access, nil, &all); e != nil || len(all) != 1 {
		t.Error("SECURITY: saw other saves", e, len(all))
	}
	b := testApp(t)
	if e := b.signIn(strings.ToUpper(name), pass); e != nil || !b.me.conflict {
		t.Fatal("second PC: ", e)
	}
	if e := b.pull(); e != nil || len(b.d.Timers) != 1 {
		t.Fatal("pull: ", e)
	}
	if l, e := a.players(name); e != nil || len(l) != 1 {
		t.Error("find: ", e, l)
	}
	if e := a.setVisible(false); e != nil {
		t.Error(e)
	}
	if e := b.resetPassword(name, "AAAAA-AAAAA-AAAAA-AAAAA", pass+"2"); e == nil {
		t.Error("SECURITY: wrong recovery code worked")
	}
	if e := b.resetPassword(name, code, pass+"2"); e != nil || b.me.recovery == code {
		t.Fatal("reset: ", e)
	}
	a.me.expires = time.Now()
	if a.sync(false); a.me.UID != "" {
		t.Error("SECURITY: old sign-in lived through a reset")
	}
	if a.signIn(name, pass) == nil {
		t.Error("SECURITY: old password still works")
	}
	if e := a.signIn(name, pass+"2"); e != nil {
		t.Fatal("new password: ", e)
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
