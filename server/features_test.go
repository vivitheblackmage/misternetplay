package main

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Features (SPEC.md 7): a new server's ini (netplay, games, scores,
// history on; Satellaview off; private), an ini from before them (Satellaview
// on when its town is there), the high scores' folder, the ini changed by the
// admin page (the comment kept, only features, on or off).
func TestFeatures(t *testing.T) {
	dir := t.TempDir()
	ini := filepath.Join(dir, "netplay-server.ini")
	c, err := loadConfig(ini)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(ini)
	for _, want := range []string{"\ngames=on", "\nscores=on", "\nhistory=on", "\nhistory_months=12", "\nmembers=on", "\nbsx=off", "\nevents=off", "\nupdates=on"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the new ini has no %q:\n%s", want, raw)
		}
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(ini); st.Mode().Perm() != filePerm {
			t.Errorf("the ini's mode %v (it has the keys)", st.Mode().Perm())
		}
	}
	if c, err = loadConfig(ini); err != nil || c.BSX.On || !c.Games || !c.Scores || !c.History || c.HistoryMonths != 12 {
		t.Errorf("read back: %+v %v", c, err)
	}
	if got := c.features().line(); got != "netplay, games, scores, history, members, updates (off: bsx, events)" {
		t.Errorf("the log's line: %q", got)
	}

	// an ini from before the features: Satellaview as it was, the scores where they were
	old := filepath.Join(dir, "old.ini")
	os.WriteFile(old, []byte("port=7845\nkey=abc\n"), 0o644)
	c, _ = loadConfig(old)
	if sd := c.settle(old); c.BSX.On || sd != filepath.Join(dir, "data") {
		t.Errorf("no town: bsx %v, scores in %s", c.BSX.On, sd)
	}
	os.MkdirAll(filepath.Join(dir, "bsx", "scores"), 0o755)
	os.WriteFile(filepath.Join(dir, "bsx", "town.json"), []byte("{}"), 0o644)
	c, _ = loadConfig(old)
	if sd := c.settle(old); !c.BSX.On || sd != filepath.Join(dir, "bsx") || c.Events {
		t.Errorf("a town: bsx %v, scores in %s, events %v", c.BSX.On, sd, c.Events)
	}
	// the boss and its events: on where a boss or the armory has been (no events=), as the ini says else
	os.WriteFile(filepath.Join(dir, "bsx", "boss.json"), []byte("{}"), 0o644)
	if c, _ = loadConfig(old); c.settle(old) != "" && !c.Events {
		t.Error("a boss was there: events off")
	}
	os.WriteFile(old, []byte("port=7845\nkey=abc\nevents=off\n"), 0o644)
	if c, _ = loadConfig(old); c.settle(old) != "" && c.Events {
		t.Error("events=off: on")
	}

	// the admin page's change: the comment kept, a later duplicate made a comment, else added
	os.WriteFile(old, []byte("port=7845\nbsx=off            ; Satellaview: the town\nkey=abc\nbsx=on\n"), 0o644)
	if err := setIniValue(old, "bsx", "on"); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(old)
	if string(raw) != "port=7845\nbsx=on             ; Satellaview: the town\nkey=abc\n; bsx=on\n" {
		t.Errorf("set bsx=on:\n%q", raw)
	}
	if err := setIniValue(old, "history", "off"); err != nil || !strings.HasSuffix(readString(old), "\nhistory=off\n") {
		t.Errorf("added: %v %q", err, readString(old))
	}
	for _, bad := range [][2]string{{"key", "on"}, {"admin", "off"}, {"bsx", "maybe"}, {"bsx", "on\nkey=x"}} {
		if setIniValue(old, bad[0], bad[1]) == nil {
			t.Errorf("set %s=%q", bad[0], bad[1])
		}
	}
	if v := iniValues(old); v["key"] != "abc" || v["bsx"] != "on" {
		t.Errorf("after the refusals: %v", v)
	}
}

func readString(p string) string { b, _ := os.ReadFile(p); return string(b) }

// The admin page without Satellaview: its sections gone, its forms refused
// (nothing of it written); Features changes the ini; Players and the backup
// (the data and Satellaview folders, never the ini).
func TestAdminFeatures(t *testing.T) {
	dir := t.TempDir()
	ini := filepath.Join(dir, "netplay-server.ini")
	c, _ := loadConfig(ini)
	lib := &library{dir: filepath.Join(dir, "roms"), cache: map[string]romInfo{}}
	bsx := bsxConfig{Welcome: "hi", Dir: filepath.Join(dir, "bsx"), Rooms: func() []roomInfo { return nil }}
	h := newHistory(filepath.Join(dir, "data"), 12)
	go h.run()
	a := newAdmin("s3cret", "lan", bsx, lib)
	a.hist, a.ini, a.data, a.feat = h, ini, filepath.Join(dir, "data"), c.features()
	f := &adminFixture{t: t, a: a, h: lib.serve("k", "", true, nil, bsx, a), dir: dir}
	f.login()
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	for _, gone := range []string{`id="town"`, `id="events"`, `id="satellawave"`, "ON AIR"} {
		if strings.Contains(page, gone) {
			t.Errorf("Satellaview off, but the page has %s", gone)
		}
	}
	for _, want := range []string{`id="features"`, `id="players"`, `value="bsx"`, "Netplay server"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s", want)
		}
	}
	w := f.form("/admin/town", url.Values{"csrf": {f.csrf}, "welcome": {"x"}}, "")
	if _, msg := redirectMsg(w); !strings.Contains(msg, "Satellaview is off") {
		t.Errorf("a town form with Satellaview off: %q", msg)
	}
	if _, err := os.Stat(bsx.Dir); err == nil {
		t.Error("the Satellaview folder made while it is off")
	}
	w = f.form("/admin/features", url.Values{"csrf": {f.csrf}, "feature": {"bsx"}, "value": {"on"}}, "")
	if ok, msg := redirectMsg(w); !strings.Contains(ok, "restart") || msg != "" {
		t.Errorf("turn bsx on: %q %q", ok, msg)
	}
	if v := iniValues(ini); v["bsx"] != "on" {
		t.Errorf("the ini after Features: %v", v)
	}
	if page = f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String(); !strings.Contains(page, "on after a restart") {
		t.Error("no restart badge")
	}
	w = f.form("/admin/features", url.Values{"csrf": {f.csrf}, "feature": {"key"}, "value": {"on"}}, "")
	if _, msg := redirectMsg(w); msg == "" {
		t.Error("the key changed through Features")
	}

	// a match and a backup
	h.add(histEvent{T: time.Now(), Ev: "match", Core: "NES", Game: "Contra.nes", P: []string{"Alex", "Bo"}, Start: time.Now().Add(-time.Hour), Sec: 3600})
	h.flush()
	if page = f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String(); !strings.Contains(page, "<b>Alex</b>") || !strings.Contains(page, "Contra") {
		t.Error("the match is not under Players")
	}
	w = f.form("/admin/backup", url.Values{"csrf": {f.csrf}}, "")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("backup: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, zf := range zr.File {
		names[zf.Name] = true
		if strings.Contains(zf.Name, ".ini") || strings.Contains(zf.Name, "..") {
			t.Errorf("the backup has %s", zf.Name)
		}
	}
	if !names["data/players.json"] || !names["data/log/"+histMonth(time.Now())+".jsonl"] || !names["data/audit.log"] {
		t.Errorf("the backup: %v", names)
	}
	// without the page's token: no backup
	if w = f.form("/admin/backup", url.Values{"csrf": {"wrong"}}, ""); w.Code == http.StatusOK {
		t.Error("a backup without the token")
	}
	// forget
	w = f.form("/admin/history/forget", url.Values{"csrf": {f.csrf}, "name": {"Bo"}}, "")
	if ok, _ := redirectMsg(w); !strings.Contains(ok, "forgotten") {
		t.Errorf("forget: %q", ok)
	}
}
