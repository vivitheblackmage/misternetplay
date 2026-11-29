package main

import (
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

// The broadcast's clock (SPEC.md 16.5, the clock; ROADMAP 5d P3): its time
// zone (bsx_tz=, set on the admin page; none: the server's own), /bsx/clock
// for the MiSTers (the time in ms and the zone's offset from UTC, which Main
// gives the core's RTC), and the radio's and the programs' hours in that zone.
func TestBroadcastClock(t *testing.T) {
	defer setBroadcastZone("")
	if err := setBroadcastZone("Mars/Olympus"); err == nil {
		t.Error("an unknown zone was taken")
	}
	if err := setBroadcastZone("Asia/Tokyo"); err != nil || broadcastZone().String() != "Asia/Tokyo" {
		t.Fatalf("Asia/Tokyo: %v %v", err, broadcastZone())
	}
	// /bsx/clock: with the key only
	h := clockHandler(func(w http.ResponseWriter, q *http.Request) bool {
		if q.URL.Query().Get("key") != "k" {
			http.Error(w, "key", http.StatusForbidden)
			return false
		}
		return true
	})
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/bsx/clock", nil))
	if w.Code != http.StatusForbidden {
		t.Errorf("without the key: %d", w.Code)
	}
	w = httptest.NewRecorder()
	before := time.Now().UnixMilli()
	h(w, httptest.NewRequest("GET", "/bsx/clock?key=k", nil))
	f := strings.Split(strings.TrimSuffix(w.Body.String(), "\n"), "\t")
	ms, _ := strconv.ParseInt(f[min(1, len(f)-1)], 10, 64)
	if w.Code != 200 || len(f) != 4 || f[0] != "NPCK1" || ms < before || ms > time.Now().UnixMilli() || f[2] != "32400" || f[3] != "Asia/Tokyo" {
		t.Errorf("/bsx/clock: %d %q", w.Code, w.Body.String())
	}
	// the hours in the zone: Monday 10:00-11:00 Tokyo is 01:00-02:00 UTC
	mon := []radioBlock{{Days: 1, From: 600, To: 660}}
	in := time.Date(2026, 11, 30, 1, 30, 0, 0, time.UTC) // a Monday
	if st, _, on := blocksOnAir(mon, in); !on || !st.Equal(time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC)) {
		t.Errorf("Tokyo's 10:00 block at 01:30 UTC: %v %v", on, st)
	}
	setBroadcastZone("UTC")
	if _, _, on := blocksOnAir(mon, in); on {
		t.Error("in UTC the block is at 10:00 UTC")
	}

	// the admin page sets it, in the ini too; a wrong one is refused
	fx := newAdminFixture(t)
	ini := filepath.Join(fx.dir, "netplay-server.ini")
	os.WriteFile(ini, []byte("port=7845\nbsx=on\n"), 0o600)
	fx.a.ini = ini
	fx.login()
	if ok, msg := redirectMsg(fx.form("/admin/clock", url.Values{"csrf": {fx.csrf}, "zone": {"Mars/Olympus"}}, "")); ok != "" || !strings.Contains(msg, "zone") {
		t.Errorf("a wrong zone: %q %q", ok, msg)
	}
	if ok, msg := redirectMsg(fx.form("/admin/clock", url.Values{"csrf": {fx.csrf}, "zone": {"Europe/Stockholm"}}, "")); ok == "" || broadcastZone().String() != "Europe/Stockholm" {
		t.Errorf("Europe/Stockholm: %q %q %v", ok, msg, broadcastZone())
	}
	if raw, _ := os.ReadFile(ini); !strings.Contains(string(raw), "bsx_tz=Europe/Stockholm") {
		t.Errorf("the ini: %q", raw)
	}
	page := fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `name="zone" value="Europe/Stockholm"`) {
		t.Error("the page does not show the zone")
	}
	if ok, _ := redirectMsg(fx.form("/admin/clock", url.Values{"csrf": {fx.csrf}, "zone": {""}}, "")); ok == "" || broadcastZone() != time.Local {
		t.Errorf("empty: the server's own zone (%v)", broadcastZone())
	}
	if raw, _ := os.ReadFile(ini); !strings.Contains(string(raw), "bsx_tz=\n") && !strings.HasSuffix(string(raw), "bsx_tz=") {
		t.Errorf("the ini after empty: %q", raw)
	}
	if c, err := loadConfig(writeTemp(t, "bsx_tz=Asia/Tokyo\n")); err != nil || c.BSXZone != "Asia/Tokyo" {
		t.Errorf("bsx_tz= read: %q %v", c.BSXZone, err)
	}
}

func writeTemp(t *testing.T, text string) string {
	p := filepath.Join(t.TempDir(), "netplay-server.ini")
	os.WriteFile(p, []byte(text), 0o600)
	return p
}
