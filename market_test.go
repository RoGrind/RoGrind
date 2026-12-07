package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestPicture(t *testing.T) {
	a := testApp(t)
	png := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n0000"))
	if e := a.setPicture(png); e != nil || a.pic != png {
		t.Fatal(e)
	}
	for _, bad := range []string{"data:image/svg+xml;base64,AAAA", "data:text/html;base64,AAAA", "https://x.com/a.png", "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("<script>")), "data:image/png;base64," + strings.Repeat("A", 500000)} {
		if a.setPicture(bad) == nil {
			t.Error("took", bad[:20])
		}
	}
	if a.setPicture(""); a.pic != "" {
		t.Error("didn't clear")
	}
}
