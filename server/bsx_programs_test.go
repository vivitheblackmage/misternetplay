package main

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func putFile(t *testing.T, path string, data []byte) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The broadcast list (SPEC.md 16.8): programs in folders, their files in
// order, the times, the town's list, and the files over HTTP with Range.
func TestPrograms(t *testing.T) {
	dir := t.TempDir()
	s := newPrograms(dir)
	sun := time.Date(2026, 11, 29, 0, 0, 0, 0, time.Local) // a Sunday
	clock := sun.Add(12 * time.Hour)
	s.now = func() time.Time { return clock }
	at := func(h, m int) time.Time { return sun.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute) }

	game := []byte("SNES game: BS Zelda week 1")
	z := filepath.Join(s.dir, "BS Zelda 1")
	putFile(t, filepath.Join(z, "Zelda 1.smc"), game)
	putFile(t, filepath.Join(z, "Zelda 1.msu"), []byte("msu data"))
	for _, n := range []string{"10", "2", "1"} {
		putFile(t, filepath.Join(z, "Zelda 1-"+n+".pcm"), []byte("MSU1 track "+n))
	}
	putFile(t, filepath.Join(z, "manifest.bml"), []byte("not ours"))
	putFile(t, filepath.Join(z, "Other-1.pcm"), []byte("another game's track"))
	putFile(t, filepath.Join(s.dir, "Two games", "a.bs"), []byte("a"))
	putFile(t, filepath.Join(s.dir, "Two games", "b.bs"), []byte("b"))
	os.MkdirAll(filepath.Join(s.dir, "Empty"), 0o755)
	putFile(t, filepath.Join(s.dir, "Dr Mario", "Dr. Mario BS.bs"), []byte("a .bs game"))

	l := s.list()
	if len(l) != 2 || l[0].Folder != "BS Zelda 1" || l[1].Folder != "Dr Mario" {
		t.Fatalf("list: %+v", l)
	}
	p := l[0]
	var names []string
	for _, f := range p.Files {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, ","); got != "Zelda 1.smc,Zelda 1.msu,Zelda 1-1.pcm,Zelda 1-2.pcm,Zelda 1-10.pcm" {
		t.Errorf("files: %s", got)
	}
	h := md5.Sum(game)
	if p.ID != hex.EncodeToString(h[:]) || p.Size != int64(len(game)+8+3*12+1) {
		t.Errorf("id %s size %d", p.ID, p.Size)
	}

	// always on: in the list to pick, with the matchmaker's "play"
	e := s.entries()
	if len(e) != 2 || e[0].Room == nil || e[0].Room.ID != "play" || e[0].Room.Core != "SNES" || e[0].Room.MD5 != p.ID ||
		e[0].Room.Game != "BS_Zelda_1" || !strings.Contains(e[0].Text, "Pick Download") ||
		e[0].View == nil || !strings.Contains(e[0].View.Body, "starts by itself") {
		t.Fatalf("entries: %+v", e)
	}

	// at set times: Sunday 18:00-19:00, a title
	if err := s.setMeta("BS Zelda 1", programMeta{Title: "BS Zelda: week 1\x01", Hours: []radioBlock{{1 << 6, 18 * 60, 19 * 60}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.setMeta("../x", programMeta{}); err == nil {
		t.Error("a folder outside: saved")
	}
	clock = at(17, 0)
	e = s.entries()
	if len(e) != 2 || e[0].Room == nil || e[0].Room.MD5 == p.ID || !e[0].Home || e[0].When != nil || e[1].Name != "BS Zelda: week 1" ||
		!strings.Contains(e[1].Text, "BS Zelda: week 1 is on today 18:00") {
		t.Errorf("before: %+v", e)
	}
	// the one to come: in the BIOS's Home with its day and hours (to book), and
	// picked before its time Main asks and is told when it is on
	if w := e[1].When; e[1].Room == nil || e[1].Room.MD5 != p.ID || e[1].Room.ID != "play" || !e[1].Home || w == nil ||
		*w != (listWhen{Month: 11, Day: 29, HourStart: 18, MinStart: 0, HourEnd: 19, MinEnd: 0}) || e[1].View == nil {
		t.Errorf("the one to come: %+v %+v", e[1], e[1].When)
	}
	if st := s.list()[0].status(clock); st != "Next today 18:00" {
		t.Errorf("status before: %q", st)
	}
	clock = at(18, 30)
	if e = s.entries(); e[0].Room == nil || e[0].Room.MD5 != p.ID || !strings.Contains(e[0].Text, "On until 19:00") {
		t.Errorf("on: %+v", e)
	}
	if s.text() != "BS Zelda: week 1, Dr Mario" {
		t.Errorf("{programs}: %q", s.text())
	}
	// a new store reads the settings back
	s2 := newPrograms(dir)
	if m := s2.metas["BS Zelda 1"]; m.Title != "BS Zelda: week 1" || len(m.Hours) != 1 {
		t.Errorf("read back: %+v", m)
	}

	// over HTTP: the key, the manifest while on, the files with Range
	mux := http.NewServeMux()
	s.handlers(mux, func(w http.ResponseWriter, q *http.Request) bool {
		if q.URL.Query().Get("key") != "k" {
			http.Error(w, "wrong key", http.StatusForbidden)
			return false
		}
		return true
	})
	get := func(path, rng string) *httptest.ResponseRecorder {
		q := httptest.NewRequest("GET", path, nil)
		if rng != "" {
			q.Header.Set("Range", rng)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, q)
		return w
	}
	man := get("/bsx/program?key=k&id="+p.ID, "")
	want := "NPP1\ntitle\tBS Zelda: week 1\nfile\tZelda 1.smc\t26\t"
	if man.Code != 200 || !strings.HasPrefix(man.Body.String(), want) || strings.Count(man.Body.String(), "\nfile\t") != 5 {
		t.Errorf("manifest: %d %q", man.Code, man.Body.String())
	}
	if w := get("/bsx/program?key=x&id="+p.ID, ""); w.Code != http.StatusForbidden {
		t.Errorf("wrong key: %d", w.Code)
	}
	if w := get("/bsx/program?key=k&id=0123", ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown: %d", w.Code)
	}
	file := func(name, rng string) *httptest.ResponseRecorder {
		return get("/bsx/program/file?key=k&id="+p.ID+"&name="+url.QueryEscape(name), rng)
	}
	if w := file("Zelda 1.smc", ""); w.Code != 200 || w.Body.String() != string(game) {
		t.Errorf("game file: %d %q", w.Code, w.Body.String())
	}
	if w := file("Zelda 1-10.pcm", "bytes=5-9"); w.Code != http.StatusPartialContent || w.Body.String() != "track" {
		t.Errorf("range: %d %q", w.Code, w.Body.String())
	}
	for _, n := range []string{"manifest.bml", "Other-1.pcm", "../programs.json", "../../x"} {
		if w := file(n, ""); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", n, w.Code)
		}
	}
	// after the end: no manifest, the files for the grace; then nothing
	clock = at(19, 30)
	if w := get("/bsx/program?key=k&id="+p.ID, ""); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "off the air") {
		t.Errorf("after: %d %q", w.Code, w.Body.String())
	}
	// off the air with its next start, in ms (Main books it): next Sunday 18:00
	next := sun.AddDate(0, 0, 7).Add(18 * time.Hour)
	if w := get("/bsx/program?key=k&id="+p.ID, ""); !strings.Contains(w.Body.String(), "off the air: on Sun 18:00 ("+strconv.FormatInt(next.UnixMilli(), 10)+")") {
		t.Errorf("off the air, its start: %q", w.Body.String())
	}
	// another day's program: a line with its day, not a file at Home
	if e := s.entries(); len(e) < 1 || e[len(e)-1].Name != "Sun 18:00 BS Zelda: " || e[len(e)-1].Home || e[len(e)-1].Room != nil {
		t.Errorf("another day's: %+v", e)
	}
	if w := file("Zelda 1.msu", ""); w.Code != 200 {
		t.Errorf("a file in the grace: %d", w.Code)
	}
	clock = at(22, 30)
	if w := file("Zelda 1.msu", ""); w.Code != http.StatusForbidden {
		t.Errorf("a file after the grace: %d", w.Code)
	}
	// off the list: gone everywhere
	s.setMeta("Dr Mario", programMeta{Off: true})
	for _, x := range s.entries() {
		if strings.Contains(x.Text, "Dr Mario") {
			t.Errorf("off, still listed: %+v", x)
		}
	}
	if w := get("/bsx/program?key=k&id="+s.list()[1].ID, ""); w.Code != http.StatusNotFound {
		t.Errorf("off: %d", w.Code)
	}
	if !validList("programs") {
		t.Error("the list programs is not valid in a building")
	}
	// in a building: the matchmaker's index says "play SNES <id>"
	clock = at(18, 30)
	d := defaultTownDoc("x")
	d.Buildings[0].List = "programs"
	town := d.expand(townFill{List: func(k string) []listEntry {
		if k == "programs" {
			return s.entries()
		}
		return nil
	}})
	files, err := bsxBuild(town)
	if err != nil {
		t.Fatal(err)
	}
	var index string
	for _, f := range files {
		if f.LCI == bsxLCIRooms {
			index = string(f.Data)
		}
	}
	if want := fmt.Sprintf("%04X play SNES %s BS_Zelda_1\n", town.Folders[0].Files[0].LCI, p.ID); index != want {
		t.Errorf("index %q, want %q", index, want)
	}
	if f0 := town.Folders[0].Files[0]; len(f0.Parts) == 0 || f0.Autostart != 2 {
		t.Errorf("the line has no page to download (Error 22): %d parts, autostart %d", len(f0.Parts), f0.Autostart)
	}
}

// The admin page's part: upload a program, add its MSU-1 files, title and
// times, remove it.
func TestAdminPrograms(t *testing.T) {
	f := newAdminFixture(t)
	f.a.bsx.Programs = newPrograms(f.a.bsx.Dir)
	f.login()
	up := func(fields map[string]string, files map[string][]byte) (string, string) {
		fields["csrf"] = f.csrf
		return redirectMsg(f.multipart("/admin/programs/upload", fields, files))
	}
	if ok, msg := up(map[string]string{}, map[string][]byte{"Dr. Mario BS.bs": []byte("bs game")}); ok == "" {
		t.Fatalf("upload: %q", msg)
	}
	if _, err := os.Stat(filepath.Join(f.a.bsx.Dir, "programs", "Dr. Mario BS", "Dr. Mario BS.bs")); err != nil {
		t.Fatal(err)
	}
	if ok, msg := up(map[string]string{"folder": "Dr. Mario BS"}, map[string][]byte{"Dr. Mario BS.msu": []byte("msu"), "Dr. Mario BS-1.pcm": []byte("track")}); ok == "" {
		t.Errorf("MSU files: %q", msg)
	}
	if ok, _ := up(map[string]string{}, map[string][]byte{"x.msu": []byte("msu")}); ok != "" {
		t.Error("MSU files with no program: taken")
	}
	if ok, _ := up(map[string]string{}, map[string][]byte{"notes.txt": []byte("x")}); ok != "" {
		t.Error("a text file: taken")
	}
	if ok, _ := up(map[string]string{}, map[string][]byte{"Dr. Mario BS.bs": []byte("again")}); ok != "" {
		t.Error("the same program twice: taken")
	}
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `id="programs"`) || !strings.Contains(page, "Satellaview (.bs), 1 track") || !strings.Contains(page, `value="programs"`) {
		t.Errorf("the page has no program")
	}
	v := url.Values{"csrf": {f.csrf}, "folder": {"Dr. Mario BS"}, "title": {"Dr. Mario"}, "mode": {"times"},
		"days_0": {"5", "6"}, "from_0": {"18:00"}, "to_0": {"20:00"}}
	if ok, msg := redirectMsg(f.form("/admin/programs/save", v, "")); ok == "" {
		t.Fatalf("save: %q", msg)
	}
	p := f.a.bsx.Programs.list()[0]
	if p.Title != "Dr. Mario" || len(p.Hours) != 1 || p.Hours[0] != (radioBlock{0x60, 18 * 60, 20 * 60}) {
		t.Errorf("saved: %+v", p.programMeta)
	}
	v.Set("to_0", "")
	if ok, _ := redirectMsg(f.form("/admin/programs/save", v, "")); ok != "" {
		t.Error("a time without its end: saved")
	}
	if ok, msg := redirectMsg(f.form("/admin/programs/remove", url.Values{"csrf": {f.csrf}, "folder": {"Dr. Mario BS"}}, "")); ok == "" {
		t.Errorf("remove: %q", msg)
	}
	if len(f.a.bsx.Programs.list()) != 0 {
		t.Error("removed, still there")
	}
	if ok, _ := redirectMsg(f.form("/admin/programs/remove", url.Values{"csrf": {f.csrf}, "folder": {".."}}, "")); ok != "" {
		t.Error("removed ..")
	}
}

// The programs in the BIOS's Home (ROADMAP 5d P6): the directory's files "at
// home" with their hours (the BIOS shows them beside the name, in a building
// and in Home's "Receive Program"); one past midnight to 24-26 as St.GIGA's
// schedule; another day's line not at home.
func TestProgramsHome(t *testing.T) {
	defer setBroadcastZone("")
	setBroadcastZone("Europe/Stockholm")
	zone := broadcastZone()
	if w := fileWhen(time.Date(2026, 11, 26, 23, 52, 0, 0, zone), time.Date(2026, 11, 27, 0, 52, 0, 0, zone)); *w != (listWhen{11, 26, 23, 52, 24, 52}) {
		t.Errorf("past midnight: %+v", *w)
	}
	if w := fileWhen(time.Date(2026, 11, 26, 18, 0, 0, 0, zone), time.Date(2026, 11, 26, 19, 30, 0, 0, zone)); *w != (listWhen{11, 26, 18, 0, 19, 30}) {
		t.Errorf("in the day: %+v", *w)
	}
	dir := t.TempDir()
	ps := newPrograms(dir)
	clock := time.Date(2026, 11, 26, 22, 30, 0, 0, zone) // a Thursday
	ps.now = func() time.Time { return clock }
	for _, n := range []string{"Always", "Now", "Later", "Sunday"} {
		putFile(t, filepath.Join(ps.dir, n, n+".bs"), []byte("a .bs game "+n))
	}
	ps.setMeta("Now", programMeta{Hours: []radioBlock{{1 << 3, 22 * 60, 23*60 + 56}}})
	ps.setMeta("Later", programMeta{Hours: []radioBlock{{1 << 3, 23*60 + 52, 52}}})
	ps.setMeta("Sunday", programMeta{Hours: []radioBlock{{1 << 6, 18 * 60, 19 * 60}}})
	d := townDoc{Source: "town", Buildings: []townBuilding{{Building: 2, Name: "Programs", List: "programs"}}}
	town := d.expand(townFill{Now: clock, List: func(k string) []listEntry {
		if k == "programs" {
			return ps.entries()
		}
		return nil
	}})
	got := map[string]bsxFolderFile{}
	for _, f := range town.Folders[0].Files {
		got[f.Name] = f
	}
	type want struct {
		home                bool
		day, hs, ms, he, me byte
	}
	for name, w := range map[string]want{
		"Always": {true, 26, 0, 0, 23, 59}, "Now": {true, 26, 22, 0, 23, 56}, "Later": {true, 26, 23, 52, 24, 52},
		"Sun 18:00 Sunday": {false, 26, 0, 0, 23, 59}} {
		f, ok := got[name]
		if !ok || f.AtHome != w.home || f.Month != 11 || f.Day != w.day || f.HourStart != w.hs || f.MinStart != w.ms || f.HourEnd != w.he || f.MinEnd != w.me {
			t.Errorf("%s: %+v (have %v)", name, f, ok)
		}
	}
	if f := got["Later"]; f.Room == nil || f.Room.ID != "play" {
		t.Error("the one later today: picking it books it (a play line)")
	}
	// the directory's flags: at home without bit 2
	raw, err := bsxDirectory(1, []bsxFolder{{Name: "P", Files: []bsxFolderFile{{ID: 1, Name: "a", AtHome: true}, {ID: 2, Name: "b"}}}})
	if err != nil || bytes.Count(raw, []byte{0x04}) == 0 {
		t.Errorf("the directory: %v", err)
	}
}
