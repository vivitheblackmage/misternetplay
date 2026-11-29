package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testDef = "game=Test Game\ncore=NES\nmd5=00112233445566778899aabbccddeeff\naddr=0x0010,0x0011\nformat=bcd\nmultiply=10\nmax=99990\n"

func TestScoreDefParse(t *testing.T) {
	d, err := parseScoreDef(testDef)
	if err != nil || d.Game != "Test Game" || d.Core != "NES" || len(d.Addr) != 2 || d.Addr[1] != 0x11 || d.Multiply != 10 || d.Max != 99990 {
		t.Fatalf("%+v %v", d, err)
	}
	for _, bad := range []string{
		strings.Replace(testDef, "md5=", "x=", 1),
		strings.Replace(testDef, "core=NES", "core=N64", 1),
		strings.Replace(testDef, "format=bcd", "format=float", 1),
		strings.Replace(testDef, "addr=0x0010,0x0011", "addr=0x1,0x2,0x3,0x4,0x5,0x6,0x7,0x8,0x9", 1),
		strings.Replace(testDef, "addr=0x0010,0x0011", "addr=zz", 1),
		strings.Replace(testDef, "max=99990", "max=0", 1),
	} {
		if _, err := parseScoreDef(bad); err == nil {
			t.Errorf("accepted:\n%s", bad)
		}
	}
	for i, b := range builtinScoreDefs {
		if _, err := parseScoreDef(b); err != nil {
			t.Errorf("built in %d: %v", i, err)
		}
	}
}

func scoreServer(t *testing.T) (*scores, http.Handler, string) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "scores"), 0o755)
	os.WriteFile(filepath.Join(dir, "scores", "test.ini"), []byte(testDef), 0o644)
	s := newScores(dir)
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Scores: s}, nil)
	return s, h, dir
}

func post(h http.Handler, ip string, v url.Values) *httptest.ResponseRecorder {
	q := httptest.NewRequest("POST", "/score?key=k", strings.NewReader(v.Encode()))
	q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	q.RemoteAddr = ip
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	return w
}

func TestScoreHTTP(t *testing.T) {
	s, h, _ := scoreServer(t)
	clock := time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	if w := get("/scoredef?key=k&md5=00112233445566778899AABBCCDDEEFF"); w.Code != 200 || !strings.Contains(w.Body.String(), "format=bcd") {
		t.Errorf("scoredef: %d %q", w.Code, w.Body.String())
	}
	if w := get("/scoredef?key=k&md5=ffff"); w.Code != 404 {
		t.Errorf("unknown md5: %d", w.Code)
	}
	if w := get("/scoredef?key=bad&md5=00112233445566778899aabbccddeeff"); w.Code != 403 {
		t.Errorf("wrong key: %d", w.Code)
	}
	if w := get("/score?key=k&md5=00112233445566778899aabbccddeeff&score=10"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /score: %d", w.Code)
	}
	md5 := "00112233445566778899aabbccddeeff"
	ok := func(ip, name string, score int64) string {
		clock = clock.Add(2 * time.Second)
		w := post(h, ip, url.Values{"md5": {md5}, "name": {name}, "score": {fmt.Sprint(score)}})
		if w.Code != 200 {
			t.Fatalf("post %s %d: %d %s", name, score, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if r := ok("1.2.3.4:1", "Alex", 1200); !strings.Contains(r, "record=true") {
		t.Errorf("first score is the record: %q", r)
	}
	if w := post(h, "1.2.3.4:1", url.Values{"md5": {md5}, "name": {"Alex"}, "score": {"1300"}}); w.Code != http.StatusTooManyRequests {
		t.Errorf("twice in a second: %d", w.Code)
	}
	if r := ok("1.2.3.4:1", "Alex", 900); !strings.Contains(r, "best=false") {
		t.Errorf("lower than own best: %q", r)
	}
	if r := ok("5.6.7.8:1", "Bo", 1000); !strings.Contains(r, "best=true record=false") {
		t.Errorf("second place: %q", r)
	}
	if r := ok("5.6.7.8:1", "Bo", 5000); !strings.Contains(r, "record=true") {
		t.Errorf("new record: %q", r)
	}
	for _, bad := range []url.Values{
		{"md5": {"ffff"}, "name": {"x"}, "score": {"10"}},
		{"md5": {md5}, "name": {"x"}, "score": {"0"}},
		{"md5": {md5}, "name": {"x"}, "score": {"99991"}},
		{"md5": {md5}, "name": {"x"}, "score": {"abc"}},
	} {
		clock = clock.Add(2 * time.Second)
		if w := post(h, "9.9.9.9:1", bad); w.Code == 200 {
			t.Errorf("accepted %v", bad)
		}
	}
	if got := s.scoresText(); got != "Test Game: Bo 5000, Alex 1200." {
		t.Errorf("scores %q", got)
	}
	if got := s.recordText(); got != "Bo beat the Test Game high score: 5000!" {
		t.Errorf("record %q", got)
	}
	for i := 0; i < 12; i++ {
		ok("10.0.0.1:1", fmt.Sprintf("P%d", i), int64(100+i))
	}
	if n := len(s.load().Games["Test Game"]); n != scoresKept {
		t.Errorf("%d kept", n)
	}
	clock = clock.Add(25 * time.Hour)
	if got := s.recordText(); got != "No new records today." {
		t.Errorf("old record %q", got)
	}
	ok("1.2.3.4:1", "Ålex<b>", 6000)
	if got := s.scoresText(); strings.Contains(got, "<") {
		t.Errorf("name not cleaned: %q", got)
	}
}

// {scores} and {record} reach the town's broadcast.
func TestScoreTown(t *testing.T) {
	s, _, dir := scoreServer(t)
	s.add("Test Game", "Alex", "", 1200)
	saveTown(dir, defaultTownDoc("Top: {scores} {record}"))
	_, files, err := bsxCurrent(bsxConfig{On: true, Dir: dir, Scores: s})
	if err != nil || !strings.Contains(string(files[0].Data), "Top: Test Game: Alex 1200. Alex beat the Test Game high score: 1200!") {
		t.Errorf("%v % q", err, files[0].Data)
	}
}
