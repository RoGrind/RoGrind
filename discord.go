package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"
)

// Discord status: tells the Discord app on this PC what you're playing. It's off unless you turn it on.

var discordID = regexp.MustCompile(`^\d{15,22}$`)

func discordSend(w io.Writer, op uint32, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	h := make([]byte, 8, 8+len(b))
	binary.LittleEndian.PutUint32(h, op)
	binary.LittleEndian.PutUint32(h[4:], uint32(len(b)))
	_, e = w.Write(append(h, b...))
	return e
}

func discordRead(r io.Reader) error {
	var h [8]byte
	if _, e := io.ReadFull(r, h[:]); e != nil {
		return e
	}
	n := binary.LittleEndian.Uint32(h[4:])
	if n > 1<<20 {
		return errors.New("too big")
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(r, b); e != nil {
		return e
	}
	var m struct{ Evt string }
	json.Unmarshal(b, &m)
	if binary.LittleEndian.Uint32(h[:]) == 2 || m.Evt == "ERROR" {
		return fmt.Errorf("discord: %s", b)
	}
	return nil
}

func discordHello(c io.ReadWriter, id string) error {
	if e := discordSend(c, 0, map[string]any{"v": 1, "client_id": id}); e != nil {
		return e
	}
	return discordRead(c)
}

type discordCard struct {
	game, icon    string
	since         int64
	level, streak int64
}

const discordLogo = "https://raw.githubusercontent.com/RoGrind/RoGrind/main/data/logo.png"

func discordStatus(c io.ReadWriter, d discordCard) error {
	act := map[string]any{"timestamps": map[string]int64{"start": d.since}}
	art := map[string]string{"large_image": discordLogo, "large_text": "RoGrind"}
	if act["details"] = "Picking a game"; d.game != "" {
		act["details"] = clip(d.game, 120)
		if d.icon != "" && len(d.icon) < 256 {
			art = map[string]string{"large_image": d.icon, "large_text": clip(d.game, 120), "small_image": discordLogo, "small_text": "RoGrind"}
		}
	}
	act["assets"] = art
	act["state"] = fmt.Sprintf("Level %d", d.level)
	if d.streak > 1 {
		act["state"] = fmt.Sprintf("Level %d, %d-day streak", d.level, d.streak)
	}
	if repo != "" {
		act["buttons"] = []map[string]string{{"label": "Get RoGrind", "url": "https://github.com/" + repo + "/releases/latest"}}
	}
	if e := discordSend(c, 1, map[string]any{"cmd": "SET_ACTIVITY", "nonce": newID(), "args": map[string]any{"pid": os.Getpid(), "activity": act}}); e != nil {
		return e
	}
	return discordRead(c)
}

func (a *app) discordLoop() {
	var c io.ReadWriteCloser
	using, shown := "", ""
	began := time.Now().Unix()
	say := func(s string) { a.mu.Lock(); a.dc = s; a.mu.Unlock() }
	for ; ; time.Sleep(15 * time.Second) {
		a.mu.Lock()
		id, game, since, icon := a.list.Discord, a.cur.Name, a.since, a.icons[a.cur.Place]
		st := a.d.Stats.view(time.Now())
		if a.cur.Place == 0 || since == 0 {
			game, since = "", began
		}
		on := a.d.Discord && discordID.MatchString(id)
		a.mu.Unlock()
		if c != nil && (!on || id != using) {
			c.Close() // hanging up clears the status
			c, shown = nil, ""
		}
		if !on {
			say("")
			continue
		}
		if c == nil {
			found := false
			for i := 0; i < 10 && c == nil; i++ {
				if f, e := discordOpen(i); e == nil {
					found = true
					if discordHello(f, id) == nil {
						c, using = f, id
					} else {
						f.Close()
					}
				}
			}
			if c == nil && found {
				say("Discord didn't answer. Restart Discord.")
			} else if c == nil {
				say("Can't find Discord. Open the Discord app on this PC.")
			}
		}
		var level, streak int64
		fmt.Sscan(fmt.Sprint(st["level"], " ", st["streak"]), &level, &streak)
		card := discordCard{game, icon, since, level, streak}
		if want := fmt.Sprint(card); c != nil && want != shown {
			if discordStatus(c, card) != nil {
				c.Close()
				c, shown = nil, ""
				say("Discord turned it down. Trying again.")
			} else {
				shown = want
				say("Connected. It shows on your Discord profile.")
			}
		}
	}
}
