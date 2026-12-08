package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDiscord(t *testing.T) {
	var in, out bytes.Buffer
	discordSend(&in, 1, map[string]string{"evt": "READY"})
	discordSend(&in, 1, map[string]string{"cmd": "SET_ACTIVITY"})
	discordSend(&in, 1, map[string]string{"evt": "ERROR"})
	c := struct {
		*bytes.Buffer
		w *bytes.Buffer
	}{&in, &out}
	rw := &pipe{c.Buffer, c.w}
	if e := discordHello(rw, "123"); e != nil {
		t.Fatal(e)
	}
	if e := discordStatus(rw, discordCard{"Blox Fruits", "https://tr.rbxcdn.com/x", 5, 8, 10}); e != nil {
		t.Fatal(e)
	}
	if discordStatus(rw, discordCard{since: 1}) == nil {
		t.Fatal("missed an error")
	}
	if s := out.String(); !strings.Contains(s, `"client_id":"123"`) || !strings.Contains(s, `"details":"Blox Fruits"`) || !strings.Contains(s, `"large_image":"https://tr.rbxcdn.com/x"`) || !strings.Contains(s, `"state":"Level 8, 10-day streak"`) || out.Bytes()[0] != 0 {
		t.Fatal(s)
	}
}

type pipe struct{ r, w *bytes.Buffer }

func (p *pipe) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipe) Write(b []byte) (int, error) { return p.w.Write(b) }
