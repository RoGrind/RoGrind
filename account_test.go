package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSignInAndSave(t *testing.T) {
	var content, rev string
	n, polls := 0, 0
	bump := func(r *http.Request) {
		var b struct {
			Files  map[string]struct{ Content string }
			Public *bool
		}
		json.NewDecoder(r.Body).Decode(&b)
		if b.Public != nil && *b.Public {
			t.Error("made a public save")
		}
		content = b.Files[saveName].Content
		n++
		rev = fmt.Sprint("r", n)
	}
	show := func(w http.ResponseWriter) {
		json.NewEncoder(w).Encode(map[string]any{"id": "abcdef1234", "files": map[string]any{saveName: map[string]any{"content": content}}, "history": []any{map[string]string{"version": rev}}})
	}
	dead := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/gists") || r.URL.Path == "/user" {
			if dead || r.Header.Get("Authorization") != "Bearer tok" {
				w.WriteHeader(401)
				return
			}
		}
		switch r.Method + r.URL.Path {
		case "POST/login/device/code":
			fmt.Fprint(w, `{"device_code":"d","user_code":"AB-CD","expires_in":20,"interval":1}`)
		case "POST/login/oauth/access_token":
			if polls++; polls < 2 {
				fmt.Fprint(w, `{"error":"authorization_pending"}`)
			} else {
				fmt.Fprint(w, `{"access_token":"tok"}`)
			}
		case "GET/user":
			fmt.Fprint(w, `{"id":42,"login":"carter","avatar_url":"https://evil.com/x"}`)
		case "GET/gists":
			if n == 0 {
				fmt.Fprint(w, `[]`)
			} else {
				fmt.Fprintf(w, `[{"id":"abcdef1234","files":{"%s":{}}}]`, saveName)
			}
		case "POST/gists", "PATCH/gists/abcdef1234":
			bump(r)
			show(w)
		case "GET/gists/abcdef1234":
			show(w)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	ghAPI, ghSite = srv.URL, srv.URL
	mk := func() *app { a := testApp(t); a.list.Client, a.list.Verified = "c", []int64{42}; return a }
	login := func(a *app) {
		t.Helper()
		if e := a.signIn(); e != nil {
			t.Fatal(e)
		}
		for i := 0; i < 60; i++ {
			time.Sleep(100 * time.Millisecond)
			a.mu.Lock()
			done := a.me.Login != "" && a.me.code == "" && !a.me.busy
			a.mu.Unlock()
			if done {
				return
			}
		}
		t.Fatal("never signed in")
	}
	a := mk()
	a.d.Phone = Phone{On: true, Topic: "secret-topic"}
	a.do(request{Do: "timerAdd", Name: "From PC one", Minutes: 5})
	login(a)
	if !strings.Contains(content, "From PC one") || strings.Contains(content, "secret-topic") || a.me.Avatar != "" || a.accountView()["verified"] != true {
		t.Fatal(content, a.accountView())
	}
	// a second PC must not wipe the first one's save
	b := mk()
	b.do(request{Do: "timerAdd", Name: "From PC two", Minutes: 5})
	login(b)
	if !b.me.conflict || strings.Contains(content, "PC two") {
		t.Fatal("overwrote the cloud save")
	}
	if e := b.pull(); e != nil || len(b.d.Timers) != 1 || b.d.Timers[0].Name != "From PC one" || b.me.conflict {
		t.Fatal(e, b.d.Timers)
	}
	b.do(request{Do: "timerAdd", Name: "Newer", Minutes: 5})
	if e := b.sync(false); e != nil || !strings.Contains(content, "Newer") {
		t.Fatal(e)
	}
	// now the first PC is behind
	a.sync(false)
	if !a.me.conflict || !strings.Contains(content, "Newer") {
		t.Fatal("lost newer save")
	}
	a.sync(true)
	if a.me.conflict || strings.Contains(content, "Newer") {
		t.Fatal("keep this PC didn't work")
	}
	dead = true
	if a.sync(false); a.me.Login != "" || len(a.d.Timers) != 1 {
		t.Fatal("ended sign-in should sign out but keep everything")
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
