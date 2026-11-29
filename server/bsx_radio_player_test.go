package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The music player's server side (research/musikspelaren.md): the stream's
// clock (X-Radio-At), the song at a time (/bsx/radio/at), the tracker rows
// (/bsx/radio/rows) and their making when a module is added (only when they
// end with the MP3).
func TestRadioPlayer(t *testing.T) {
	dir := t.TempDir()
	r := newRadio(dir)
	clock := r.Epoch.Add(1500 * time.Millisecond)
	r.now = func() time.Time { return clock }
	r.addStation("Netplay FM")
	r.addStation("Empty")
	a, b := readMP3(t, "radio_a.mp3"), readMP3(t, "radio_b.mp3")
	ta, err := r.upload(1, a, "a.mp3")
	if err != nil {
		t.Fatal(err)
	}
	tb, _ := r.upload(1, b, "b.mp3")
	yes := func(http.ResponseWriter, *http.Request) bool { return true }

	// the stream says where it starts on the station's clock
	h := r.streamHandler(yes)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/bsx/radio?st=1", nil).WithContext(ctx))
	if got := w.Header().Get("X-Radio-At"); got != strconv.FormatInt(clock.UnixMilli(), 10) {
		t.Errorf("X-Radio-At %q, want %d", got, clock.UnixMilli())
	}

	// the song at a time: a from the epoch, b after it
	at := r.atHandler(yes)
	ask := func(q string) (int, string) {
		w := httptest.NewRecorder()
		at(w, httptest.NewRequest("GET", "/bsx/radio/at?"+q, nil))
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	code, body := ask(fmt.Sprintf("st=1&t=%d", clock.UnixMilli()))
	want := fmt.Sprintf("NPRS1\t%s\t%d\t%d\tSine Song\tTest Band\t-", ta.File, r.Epoch.UnixMilli(), ta.Ms)
	if code != 200 || body != want {
		t.Errorf("at 1.5 s: %d %q, want %q", code, body, want)
	}
	code, body = ask(fmt.Sprintf("st=1&t=%d", r.Epoch.UnixMilli()+ta.Ms+100))
	if f := strings.Split(body, "\t"); code != 200 || len(f) != 7 || f[1] != tb.File || f[2] != strconv.FormatInt(r.Epoch.UnixMilli()+ta.Ms, 10) {
		t.Errorf("after a: %d %q", code, body)
	}
	if code, _ := ask(fmt.Sprintf("st=2&t=%d", clock.UnixMilli())); code != 404 {
		t.Errorf("an empty station: %d", code)
	}
	if code, _ := ask("st=1&t=soon"); code != 400 {
		t.Errorf("a bad time: %d", code)
	}

	// the rows: served for a song that has them, "rows" in its at line
	rows := r.rowsHandler(yes)
	get := func(q string) (int, string) {
		w := httptest.NewRecorder()
		rows(w, httptest.NewRequest("GET", "/bsx/radio/rows?"+q, nil))
		return w.Code, w.Body.String()
	}
	if code, _ := get("file=" + ta.File); code != 404 {
		t.Errorf("rows of an MP3: %d", code)
	}
	os.MkdirAll(filepath.Join(r.fileDir(), "src"), 0o755)
	os.WriteFile(r.rowsPath(ta.File), []byte("NPMR-test"), 0o644)
	if code, data := get("file=" + ta.File); code != 200 || data != "NPMR-test" {
		t.Errorf("rows: %d %q", code, data)
	}
	if _, body := ask(fmt.Sprintf("st=1&t=%d", clock.UnixMilli())); !strings.HasSuffix(body, "\trows") {
		t.Errorf("at with rows: %q", body)
	}
	for _, bad := range []string{"file=../radio.json", "file=0123456789abcdef.mp3", "file=" + strings.Repeat("g", 16) + ".mp3"} {
		if code, _ := get(bad); code != 400 && code != 404 {
			t.Errorf("%s: %d", bad, code)
		}
	}

	// a module libxmp reads is a song as it is (bsx_radio_modules.go): no MP3,
	// no rows on the server (the MiSTer has them from its player), "mod" in
	// its at line; libxmp's length (tinyMOD: 64 rows, 7.68 s)
	tm, err := r.upload(1, tinyMOD("square tune"), "tune.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !tm.Module || !strings.HasSuffix(tm.File, ".xmp") || tm.Ms < 7600 || tm.Ms > 7800 || tm.Title != "square tune" || r.hasRows(tm.File) {
		t.Errorf("a module: %+v, rows %v", tm, r.hasRows(tm.File))
	}
	if b, err := os.ReadFile(filepath.Join(r.fileDir(), tm.File)); err != nil || string(b) != string(tinyMOD("square tune")) {
		t.Errorf("the module's file: %v", err)
	}
	if _, body := ask(fmt.Sprintf("st=1&t=%d", r.Epoch.UnixMilli()+ta.Ms+tb.Ms+100)); !strings.HasSuffix(body, "\tmod") || !strings.Contains(body, tm.File) {
		t.Errorf("at for a module: %q", body)
	}
}
