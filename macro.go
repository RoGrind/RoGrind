package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A macro is plain text, one step per line. It can only press keys, move the
// mouse, click, scroll and wait, so a shared macro can never run a program or touch files.
type op struct {
	kind   string // key, btn, wait, move, turn, scroll
	vk     uint16
	btn    int // 0 left, 1 right
	down   bool
	at     bool // use x,y (0..1 inside the Roblox window)
	x, y   float64
	ms     int
	dx, dy int // camera turns, or dy for scrolling
}

const (
	maxSteps = 60000
	maxText  = 120000 // how long a macro can be, in letters
)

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
	if len(src) > maxText {
		return nil, errors.New("That macro is too long")
	}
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
		case "move", "turn":
			if len(f) != 3 && len(f) != 4 {
				return nil, bad("write it like: move 0.5 0.5, or turn 100 0")
			}
			ms := 0
			if len(f) == 4 {
				var e error
				if ms, e = num(f[3]); e != nil {
					return nil, e
				}
			}
			if cmd == "move" {
				x, e1 := strconv.ParseFloat(f[1], 64)
				y, e2 := strconv.ParseFloat(f[2], 64)
				if e1 != nil || e2 != nil || !(x >= 0 && x <= 1 && y >= 0 && y <= 1) {
					return nil, bad("mouse spots go from 0 to 1, so the middle is: move 0.5 0.5")
				}
				if ms > 0 {
					out = append(out, op{kind: "wait", ms: ms})
				}
				out = append(out, op{kind: "move", x: x, y: y})
				break
			}
			dx, e1 := strconv.Atoi(f[1])
			dy, e2 := strconv.Atoi(f[2])
			if e1 != nil || e2 != nil || max(dx, -dx, dy, -dy) > 9999 {
				return nil, bad("write it like: turn 100 0")
			}
			// spread the turn out so the camera moves smoothly
			if ms > 50 {
				out = append(out, op{kind: "wait", ms: ms - 40})
				ms = 40
			}
			k := max(1, ms/10)
			for j := 0; j < k; j++ {
				if ms > 0 {
					out = append(out, op{kind: "wait", ms: ms*(j+1)/k - ms*j/k})
				}
				out = append(out, op{kind: "turn", dx: dx*(j+1)/k - dx*j/k, dy: dy*(j+1)/k - dy*j/k})
			}
		case "scroll":
			n, e := 0, error(nil)
			if len(f) == 2 {
				n, e = strconv.Atoi(f[1])
			}
			if e != nil || n == 0 || n < -50 || n > 50 {
				return nil, bad("write it like: scroll 1, or scroll -1")
			}
			out = append(out, op{kind: "scroll", dy: n})
		default:
			return nil, bad("“" + f[0] + "” isn't a step. Use click, rclick, key, hold, move, turn, scroll or wait")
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

const leftRoblox = "Stopped because you left Roblox"

type inputDev interface {
	Key(vk uint16, down bool)
	Button(btn int, down, at bool, x, y float64)
	Move(x, y float64)
	Turn(dx, dy int)
	Scroll(n int)
	RobloxFocused() bool
}

type player struct {
	mu      sync.Mutex
	stop    chan struct{}
	name    string
	msg     string
	n       int64 // presses and clicks in this run
	forever bool  // keep repeating until stopped
	round   int   // which time through this is
}

func (p *player) status() (string, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.name, p.msg
}

// loop turns repeating on or off, even while a macro is playing.
func (p *player) loop(on bool) { p.mu.Lock(); p.forever = on; p.mu.Unlock() }

func (p *player) rounds() (int, bool) { p.mu.Lock(); defer p.mu.Unlock(); return p.round, p.forever }

// again says whether to go around again after n times.
func (p *player) again(n, loops int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.forever && n >= max(1, loops) {
		return false
	}
	p.round = n + 1
	return true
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
	p.forever, p.round = loops == 0, 1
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
	letGo := func() { // never leave a key or button stuck down
		for k := range keys {
			d.Key(k, false)
		}
		for b := range btns {
			d.Button(b, false, false, 0, 0)
		}
		clear(keys)
		clear(btns)
	}
	defer letGo()
	// rest returns a reason to stop, or "".
	// It keeps to a timetable, so small delays don't add up over a long recording.
	next := time.Now()
	rest := func(dur time.Duration) string {
		next = next.Add(dur)
		if n := time.Now(); n.Sub(next) > 200*time.Millisecond {
			next = n
		}
		for end := next; ; {
			if stopped() {
				return "Stopped"
			}
			if !d.RobloxFocused() {
				return leftRoblox
			}
			left := time.Until(end)
			if left <= 0 {
				return ""
			}
			time.Sleep(min(left, 30*time.Millisecond))
		}
	}
	// back waits for Roblox to be in front again, if the macro keeps repeating.
	back := func(why string) string {
		if _, on := p.rounds(); why != leftRoblox || !on {
			return why
		}
		letGo()
		p.say("Paused. Click back into Roblox")
		for ok, t := 0, time.Now(); ok < 20; time.Sleep(50 * time.Millisecond) { // a second in front, so it doesn't jump in too soon
			if stopped() {
				return "Stopped"
			}
			if time.Since(t) > 30*time.Minute {
				return leftRoblox
			}
			if ok++; !d.RobloxFocused() {
				ok = 0
			}
		}
		p.say("Running")
		next = time.Now()
		return ""
	}
rounds:
	for n := 0; p.again(n, loops); n++ {
		for _, o := range ops {
			dur := time.Duration(0)
			if o.kind == "key" || o.kind == "btn" {
				dur = 2 * time.Millisecond
			}
			if o.kind == "wait" {
				dur = time.Duration(float64(o.ms) / speed * float64(time.Millisecond))
			}
			if why := rest(dur); why != "" {
				if why = back(why); why != "" {
					return why
				}
				n--
				continue rounds // start this time over
			}
			if o.down {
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
			case "move":
				d.Move(o.x, o.y)
			case "turn":
				d.Turn(o.dx, o.dy)
			case "scroll":
				d.Scroll(o.dy)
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
			if why = back(why); why != "" {
				return why
			}
		}
	}
	return "Finished"
}

// recorder turns real input into macro text.
type recorder struct {
	mu    sync.Mutex
	on    bool
	began time.Time
	last  time.Time // when the last line was written
	lines []string
	size  int
	held  map[string]bool
	// mouse movement that isn't written down yet
	dx, dy int
	x, y   float64
	px, py float64 // the last spot written down
	inside bool
	seen   bool
	sample time.Time
}

const (
	recMost  = 5 * time.Minute
	sampleMs = 40
)

func (r *recorder) begin() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.on, r.began = true, time.Now()
	r.last, r.lines, r.size, r.held = time.Time{}, nil, 0, map[string]bool{}
	r.dx, r.dy, r.seen, r.inside, r.sample = 0, 0, false, false, time.Time{}
	return r.began
}

func (r *recorder) active() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.on }

func (r *recorder) since() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.on {
		return 0
	}
	return r.began.Unix()
}

func (r *recorder) full() bool { return r.size > maxText-4000 }

// gap is how long since the last line, in milliseconds.
func (r *recorder) gap() int64 {
	now := time.Now()
	defer func() { r.last = now }()
	if r.last.IsZero() {
		return 0
	}
	return now.Sub(r.last).Milliseconds()
}

func (r *recorder) write(s string) {
	r.lines = append(r.lines, s)
	r.size += len(s) + 1
}

// add records one press or release. id names the key or button.
func (r *recorder) add(id string, down bool, line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.on || r.held[id] == down || r.full() && down {
		return
	}
	r.flush()
	if ms := r.gap(); ms > 0 {
		r.write(fmt.Sprintf("wait %d", ms))
	}
	if down {
		r.held[id] = true
	} else {
		delete(r.held, id)
	}
	r.write(line)
}

func (r *recorder) scroll(n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.on || n == 0 || r.full() {
		return
	}
	r.flush()
	if ms := r.gap(); ms > 0 {
		r.write(fmt.Sprintf("wait %d", ms))
	}
	r.write(fmt.Sprintf("scroll %d", max(-50, min(50, n))))
}

// motion records mouse movement: how far the mouse itself moved, and where the pointer is in the window.
func (r *recorder) motion(dx, dy int, where func() (x, y float64, inside bool)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.on || r.full() {
		return
	}
	r.dx += dx
	r.dy += dy
	if time.Since(r.sample) < sampleMs*time.Millisecond {
		return
	}
	r.sample = time.Now()
	r.x, r.y, r.inside = where()
	r.flush()
}

func abs[T int | float64](a T) T { return max(a, -a) }

// flush writes down movement so far. While Roblox holds the pointer still (turning the camera),
// what counts is how far the mouse moved. Otherwise it's where the pointer is.
func (r *recorder) flush() {
	if !r.inside || r.dx == 0 && r.dy == 0 {
		return
	}
	still := r.seen && abs(r.x-r.px) < .002 && abs(r.y-r.py) < .003
	edge := r.x < .004 || r.x > .996 || r.y < .004 || r.y > .996
	switch {
	case r.held["r"] || still && !edge && abs(r.dx)+abs(r.dy) >= 4:
		r.write(fmt.Sprintf("turn %d %d %d", max(-9999, min(9999, r.dx)), max(-9999, min(9999, r.dy)), r.gap()))
	case !r.seen || !still:
		r.write(fmt.Sprintf("move %.4f %.4f %d", r.x, r.y, r.gap()))
	case edge:
	default:
		return // too small to tell yet, so keep adding up
	}
	r.dx, r.dy, r.px, r.py, r.seen = 0, 0, r.x, r.y, true
}

// finish ends the recording. Only mouse wiggles with no presses still count.
func (r *recorder) finish() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.on = false
	if len(r.lines) == 0 {
		return ""
	}
	if ms := r.gap(); ms > 0 {
		r.write(fmt.Sprintf("wait %d", min(ms, 1000)))
	}
	for k := range r.held { // let go of anything still held, so it repeats cleanly
		switch k {
		case "m":
			r.write("mup")
		case "r":
			r.write("rup")
		default:
			r.write("up " + k)
		}
	}
	r.held = map[string]bool{}
	return strings.Join(r.lines, "\n")
}
