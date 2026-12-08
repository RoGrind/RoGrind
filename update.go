package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	apiBase  = "https://api.github.com"
	siteBase = "https://github.com"
	tagRe    = regexp.MustCompile(`^v(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)
	slowWeb  = &http.Client{Timeout: 5 * time.Minute}
)

func newer(tag, than string) bool {
	x, y := tagRe.FindStringSubmatch(tag), tagRe.FindStringSubmatch("v"+than)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i < 4; i++ {
		p, _ := strconv.Atoi(x[i])
		q, _ := strconv.Atoi(y[i])
		if p != q {
			return p > q
		}
	}
	return false
}

// findUpdate returns the newest release's tag if it's newer than this app, or "".
func findUpdate() (string, error) {
	var r struct {
		Tag string `json:"tag_name"`
	}
	if e := getJSON(apiBase+"/repos/"+repo+"/releases/latest", &r); e != nil {
		return "", e
	}
	if newer(r.Tag, version) {
		return r.Tag, nil
	}
	return "", nil
}

func download(url string, limit int64) ([]byte, error) {
	r, e := slowWeb.Get(url)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, errors.New(r.Status)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if e == nil && int64(len(b)) > limit {
		e = errors.New("too big")
	}
	return b, e
}

// installUpdate downloads a release, checks it, and swaps it in for exe.
func installUpdate(tag, exe string) error {
	if !tagRe.MatchString(tag) {
		return errors.New("That update isn't valid")
	}
	base := siteBase + "/" + repo + "/releases/download/" + tag + "/"
	sums, e := download(base+"SHA256SUMS.txt", 1<<16)
	if e != nil {
		return errors.New("Couldn't download the update. Try again later")
	}
	b, e := download(base+"RoGrind.exe", 64<<20)
	if e != nil {
		return errors.New("Couldn't download the update. Try again later")
	}
	h := sha256.Sum256(b)
	f := strings.Fields(string(sums))
	if len(f) == 0 || f[0] != hex.EncodeToString(h[:]) || !bytes.HasPrefix(b, []byte("MZ")) {
		return errors.New("The update didn't download correctly, so RoGrind didn't install it")
	}
	blocked := errors.New("RoGrind can't update in this folder. Move RoGrind.exe to your Desktop and try again")
	if os.WriteFile(exe+".new", b, 0o755) != nil {
		return blocked
	}
	os.Remove(exe + ".old")
	// Windows lets a running program be renamed, but not overwritten
	if os.Rename(exe, exe+".old") != nil {
		os.Remove(exe + ".new")
		return blocked
	}
	if os.Rename(exe+".new", exe) != nil {
		os.Rename(exe+".old", exe)
		os.Remove(exe + ".new")
		return blocked
	}
	return nil
}

func (a *app) checkUpdate() error {
	tag, e := findUpdate()
	if e != nil {
		return errors.New("Couldn't check for updates. Try again later")
	}
	a.mu.Lock()
	a.newTag = tag
	a.mu.Unlock()
	return nil
}

func (a *app) update() error {
	a.mu.Lock()
	tag := a.newTag
	if tag == "" || a.updating {
		a.mu.Unlock()
		return errors.New("There's nothing to update right now")
	}
	a.updating = true
	if a.rec.active() {
		a.record(false, false)
	}
	a.mu.Unlock()
	a.play.halt()
	fail := func(e error) error {
		a.mu.Lock()
		a.updating = false
		a.mu.Unlock()
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return fail(e)
	}
	if e := installUpdate(tag, exe); e != nil {
		return fail(e)
	}
	a.mu.Lock()
	a.save()
	a.mu.Unlock()
	go func() {
		time.Sleep(600 * time.Millisecond)
		a.play.halt()
		time.Sleep(200 * time.Millisecond) // let held keys go
		if e := restart(exe); e != nil {
			// put the working version back
			os.Remove(exe + ".new")
			if os.Rename(exe, exe+".new") == nil || !exists(exe) {
				os.Rename(exe+".old", exe)
			}
			os.Remove(exe + ".new")
			fail(e)
			fatal("The update couldn't open, so RoGrind kept your old version. Your antivirus may have blocked it.")
			return
		}
		quitApp()
	}()
	return nil
}

func exists(p string) bool { _, e := os.Stat(p); return e == nil }

// autoUpdate installs a new version right after RoGrind opens. It only tries each version
// once an hour, so a bad update can't make it restart forever.
func (a *app) autoUpdate() {
	a.mu.Lock()
	tag, off := a.newTag, a.d.NoAuto
	a.mu.Unlock()
	if n, _ := a.play.status(); tag == "" || off || n != "" || a.rec.active() {
		return
	}
	f := filepath.Join(filepath.Dir(a.path), "tried.txt")
	if b, e := os.ReadFile(f); e == nil && string(b) == tag {
		if st, e := os.Stat(f); e == nil && time.Since(st.ModTime()) < time.Hour {
			return
		}
	}
	if os.WriteFile(f, []byte(tag), 0o600) == nil {
		a.update()
	}
}

func (a *app) updateLoop() {
	if exe, e := os.Executable(); e == nil {
		time.Sleep(3 * time.Second)
		os.Remove(exe + ".old")
	}
	for n := 1; ; n++ {
		a.checkUpdate()
		if n == 1 {
			a.autoUpdate()
		}
		time.Sleep(15 * time.Minute)
		if n%12 == 0 {
			a.refreshList()
		}
	}
}
