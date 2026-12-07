package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestUpdate(t *testing.T) {
	body, sum := "MZnew", fmt.Sprintf("%x *RoGrind.exe\n", sha256.Sum256([]byte("MZnew")))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases/latest":
			fmt.Fprint(w, `{"tag_name":"v1.2.10"}`)
		case "/o/r/releases/download/v1.2.10/RoGrind.exe":
			fmt.Fprint(w, body)
		case "/o/r/releases/download/v1.2.10/SHA256SUMS.txt":
			fmt.Fprint(w, sum)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	apiBase, siteBase, repo, version = srv.URL, srv.URL, "o/r", "1.2.9"
	if tag, e := findUpdate(); tag != "v1.2.10" || e != nil {
		t.Fatal(tag, e)
	}
	version = "1.2.10"
	if tag, _ := findUpdate(); tag != "" {
		t.Error("same version offered")
	}
	version = "dev"
	if tag, _ := findUpdate(); tag != "" {
		t.Error("dev build offered an update")
	}
	exe := filepath.Join(t.TempDir(), "RoGrind.exe")
	os.WriteFile(exe, []byte("MZold"), 0o755)
	is := func(want string) {
		t.Helper()
		if b, _ := os.ReadFile(exe); string(b) != want {
			t.Fatalf("%s", b)
		}
	}
	body = "MZtampered"
	if installUpdate("v1.2.10", exe) == nil {
		t.Error("installed a bad file")
	}
	is("MZold")
	for _, bad := range []string{"v9.9.9", "../x", ""} {
		if installUpdate(bad, exe) == nil {
			t.Error("installed", bad)
		}
	}
	is("MZold")
	body = "MZnew"
	if e := installUpdate("v1.2.10", exe); e != nil {
		t.Fatal(e)
	}
	is("MZnew")
}
