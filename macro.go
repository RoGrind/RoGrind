package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A macro is plain text, one step per line. It can only press keys, click and
// wait, so a shared macro can never run a program or touch files.
type op struct {
	kind string // key, btn, wait
	vk   uint16
	btn  int // 0 left, 1 right
	down bool
	at   bool // use x,y (0..1 inside the Roblox window)
	x, y float64
	ms   int
}

const maxSteps = 4000

var keyCodes = func() map[string]uint16 {
	m := map[string]uint16{"SPACE": 0x20, "ENTER": 0x0D, "TAB": 0x09, "SHIFT": 0x10, "CTRL": 0x11,
		"BACKSPACE": 0x08, "LEFT": 0x25, "UP": 0x26, "RIGHT": 0x27, "DOWN": 0x28, "SLASH": 0xBF}
	for c := 'A'; c <= 'Z'; c++ {
		m[string(c)] = uint16(c)
	}
	for c := '0'; c <= '9'; c++ {
		m[string(c)] = uint16(c)
	}
	return m
}()

func keyName(vk uint16) string {
	switch vk {
	case 0xA0, 0xA1:
		return "SHIFT"
	case 0xA2, 0xA3:
		return "CTRL"
	}
	for n, v := range keyCodes {
		if v == vk {
			return n
		}
	}
	return ""
}

func parseMacro(src string) ([]op, error) {
	var out []op
	for i, line := range strings.Split(src, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		bad := func(msg string) error { return fmt.Errorf("Line %d: %s", i+1, msg) }
		num := func(s string) (int, error) {
			n, e := strconv.Atoi(s)
			if e != nil || n < 0 || n > 3600000 {
				return 0, bad("“" + s + "” should be milliseconds, like 500 for half a second")
			}
			return n, nil
		}
		switch cmd := strings.ToLower(f[0]); cmd {
		case "wait":
			if len(f) != 2 {
				return nil, bad("write it like: wait 500")
			}
			n, e := num(f[1])
			if e != nil {
				return nil, e
			}
			out = append(out, op{kind: "wait", ms: n})
		case "key", "hold", "down", "up":
			want := 2
			if cmd == "hold" {
				want = 3
			}
			if len(f) != want {
				return nil, bad("write it like: key E, or hold W 2000")
			}
			vk, ok := keyCodes[strings.ToUpper(f[1])]
			if !ok {
				return nil, bad("RoGrind doesn't know the key “" + f[1] + "”")
			}
			ms := 40
			if cmd == "hold" {
				var e error
				if ms, e = num(f[2]); e != nil {
					return nil, e
				}
			}
			if cmd != "up" {
				out = append(out, op{kind: "key", vk: vk, down: true})
			}
			if cmd == "key" || cmd == "hold" {
				out = append(out, op{kind: "wait", ms: ms})
			}
			if cmd != "down" {
				out = append(out, op{kind: "key", vk: vk})
			}
		case "click", "rclick", "mdown", "mup", "rdown", "rup":
			o := op{kind: "btn"}
			if cmd[0] == 'r' {
				o.btn = 1
			}
			if len(f) == 3 {
				x, e1 := strconv.ParseFloat(f[1], 64)
				y, e2 := strconv.ParseFloat(f[2], 64)
				if e1 != nil || e2 != nil || !(x >= 0 && x <= 1 && y >= 0 && y <= 1) {
					return nil, bad("click spots go from 0 to 1, so the middle is: click 0.5 0.5")
				}
				o.at, o.x, o.y = true, x, y
			} else if len(f) != 1 {
				return nil, bad("write it like: click, or click 0.5 0.5")
			}
			if !strings.HasSuffix(cmd, "up") {
				o.down = true
				out = append(out, o)
			}
			if strings.HasSuffix(cmd, "click") {
				out = append(out, op{kind: "wait", ms: 30})
			}
			if !strings.HasSuffix(cmd, "down") {
				o.down = false
				out = append(out, o)
			}
		default:
			return nil, bad("“" + f[0] + "” isn't a step. Use click, rclick, key, hold or wait")
		}
		if len(out) > maxSteps {
			return nil, errors.New("That macro is too long")
		}
	}
	if len(out) == 0 {
		return nil, errors.New("Add at least one step")
	}
	return out, nil
}

type inputDev interface {
	Key(vk uint16, down bool)
	Button(btn int, down, at bool, x, y float64)
	RobloxFocused() bool
}

type player struct {
	mu   sync.Mutex
	stop chan struct{}
	name string
	msg  string
	n    int64 // presses and clicks in this run
}

func (p *player) status() (string, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.name, p.msg
}

func (p *player) say(s string) { p.mu.Lock(); p.msg = s; p.mu.Unlock() }

func (p *player) halt() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stop != nil {
		close(p.stop)
		p.stop = nil
	}
}

// start plays ops. loops 0 means until stopped. done runs after it ends.
func (p *player) start(d inputDev, name string, ops []op, loops int, speed float64, focusWait time.Duration, done func(end string, presses int64)) bool {
	p.mu.Lock()
	if p.name != "" {
		p.mu.Unlock()
		return false
	}
	stop := make(chan struct{})
	p.stop, p.name, p.msg, p.n = stop, name, "Click into Roblox to start", 0
	p.mu.Unlock()
	go func() {
		end := p.run(d, stop, ops, loops, speed, focusWait)
		p.mu.Lock()
		if p.stop == stop {
			p.stop = nil
		}
		n := p.n
		p.name, p.msg = "", end
		p.mu.Unlock()
		if done != nil {
			done(end, n)
		}
	}()
	return true
}

func (p *player) run(d inputDev, stop chan struct{}, ops []op, loops int, speed float64, focusWait time.Duration) string {
	stopped := func() bool {
		select {
		case <-stop:
			return true
		default:
			return false
		}
	}
	for t := time.Now(); !d.RobloxFocused(); time.Sleep(50 * time.Millisecond) {
		if stopped() {
			return "Stopped"
		}
		if time.Since(t) > focusWait {
			return "Stopped because Roblox wasn't open in front"
		}
	}
	p.say("Running")
	keys, btns := map[uint16]bool{}, map[int]bool{}
	defer func() { // never leave a key or button stuck down
		for k := range keys {
			d.Key(k, false)
		}
		for b := range btns {
			d.Button(b, false, false, 0, 0)
		}
	}()
	// rest returns a reason to stop, or "".
	rest := func(dur time.Duration) string {
		for end := time.Now().Add(dur); ; {
			if stopped() {
				return "Stopped"
			}
			if !d.RobloxFocused() {
				return "Stopped because you left Roblox"
			}
			left := time.Until(end)
			if left <= 0 {
				return ""
			}
			time.Sleep(min(left, 30*time.Millisecond))
		}
	}
	for n := 0; loops == 0 || n < loops; n++ {
		for _, o := range ops {
			dur := 2 * time.Millisecond
			if o.kind == "wait" {
				dur = time.Duration(float64(o.ms) / speed * float64(time.Millisecond))
			}
			if why := rest(dur); why != "" {
				return why
			}
			if o.kind != "wait" && o.down {
				p.mu.Lock()
				p.n++
				p.mu.Unlock()
			}
			switch o.kind {
			case "key":
				d.Key(o.vk, o.down)
				if o.down {
					keys[o.vk] = true
				} else {
					delete(keys, o.vk)
				}
			case "btn":
				d.Button(o.btn, o.down, o.at, o.x, o.y)
				if o.down {
					btns[o.btn] = true
				} else {
					delete(btns, o.btn)
				}
			}
		}
		if why := rest(15 * time.Millisecond); why != "" {
			return why
		}
	}
	return "Finished"
}

// recorder turns real input into macro text.
type recorder struct {
	mu    sync.Mutex
	on    bool
	last  time.Time
	lines []string
	held  map[string]bool
}

func (r *recorder) begin() {
	r.mu.Lock()
	r.on, r.last, r.lines, r.held = true, time.Time{}, nil, map[string]bool{}
	r.mu.Unlock()
}

func (r *recorder) active() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.on }

// add records one press or release. id names the key or button.
func (r *recorder) add(id string, down bool, line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.on || r.held[id] == down || len(r.lines) >= maxSteps/2 {
		return
	}
	now := time.Now()
	if !r.last.IsZero() {
		if ms := now.Sub(r.last).Milliseconds(); ms > 0 {
			r.lines = append(r.lines, fmt.Sprintf("wait %d", ms))
		}
	}
	r.last = now
	if down {
		r.held[id] = true
	} else {
		delete(r.held, id)
	}
	r.lines = append(r.lines, line)
}

func (r *recorder) finish() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.on = false
	return strings.Join(r.lines, "\n")
}
