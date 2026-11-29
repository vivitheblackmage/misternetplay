package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The TV schedule (SPEC.md 16.8, the channels): a channel's slots by day and
// hours, past midnight, repeated daily, on weekdays and weekly, an overlap
// refused whole, a time gone by refused, a week copied on (overlaps left
// out), removed, kept in tv.json and gone a day after their end.
func TestTV(t *testing.T) {
	defer setBroadcastZone("")
	setBroadcastZone("Europe/Stockholm")
	zone := broadcastZone()
	dir := t.TempDir()
	tv := newTV(dir)
	clock := time.Date(2026, 11, 27, 9, 0, 0, 0, zone) // a Friday
	tv.now = func() time.Time { return clock }
	tv.titleOf = func(f string) string { return map[string]string{"drmario": "Dr Mario"}[f] }

	if _, err := tv.newChannel(""); err == nil {
		t.Error("a channel without a name")
	}
	if _, err := tv.newChannel(strings.Repeat("x", 25)); err == nil {
		t.Error("a name of 25 characters")
	}
	c, err := tv.newChannel("Channel 1")
	if err != nil || len(c.ID) != 12 || !validList("tv:"+c.ID) {
		t.Fatalf("the channel: %+v %v", c, err)
	}
	if _, err := tv.newChannel("channel 1"); err == nil {
		t.Error("the same name twice")
	}
	add := func(a tvAdd) (int, error) { return tv.add(c.ID, a) }
	if n, err := add(tvAdd{Date: "2026-11-27", From: 10 * 60, To: 12 * 60, Program: "drmario"}); n != 1 || err != nil {
		t.Fatalf("once: %d %v", n, err)
	}
	if _, err := add(tvAdd{Date: "2026-11-27", From: 11 * 60, To: 13 * 60, Program: "zelda"}); err == nil ||
		!strings.Contains(err.Error(), "overlaps Dr Mario 10:00-12:00 on Fri 27 Nov") {
		t.Errorf("an overlap: %v", err)
	}
	if _, err := add(tvAdd{Date: "2026-11-26", From: 10 * 60, To: 12 * 60, Program: "zelda"}); err == nil || !strings.Contains(err.Error(), "over") {
		t.Errorf("yesterday: %v", err)
	}
	if n, err := add(tvAdd{Date: "2026-11-27", From: 23 * 60, To: 60, Program: "later"}); n != 1 || err != nil {
		t.Fatalf("past midnight: %d %v", n, err)
	}
	if n, err := add(tvAdd{Date: "2026-11-27", From: 14 * 60, To: 15 * 60, Program: "zelda", Repeat: "daily", Until: "2026-12-03"}); n != 7 || err != nil {
		t.Errorf("daily: %d %v", n, err)
	}
	if n, err := add(tvAdd{Date: "2026-11-27", From: 16 * 60, To: 17 * 60, Program: "tetris", Repeat: "weekdays", Until: "2026-12-04"}); n != 6 || err != nil {
		t.Errorf("weekdays: %d %v", n, err)
	}
	if n, err := add(tvAdd{Date: "2026-11-28", From: 18 * 60, To: 19 * 60, Program: "kart", Repeat: "weekly", Until: "2026-12-25"}); n != 4 || err != nil {
		t.Errorf("weekly: %d %v", n, err)
	}
	if _, err := add(tvAdd{Date: "2026-11-28", From: 9 * 60, To: 10 * 60, Program: "x", Repeat: "daily", Until: "2027-03-30"}); err == nil {
		t.Error("a repeat more than three months on")
	}
	// a repeat with one overlap: nothing added
	if _, err := add(tvAdd{Date: "2026-11-28", From: 14*60 + 30, To: 15*60 + 30, Program: "x", Repeat: "daily", Until: "2026-11-30"}); err == nil {
		t.Error("a repeat over Zelda")
	}
	if ch, _ := tv.channel(c.ID); len(ch.Slots) != 19 {
		t.Errorf("slots: %d", len(ch.Slots))
	}

	// the times: past midnight to the next day; on the air, next
	if st, en, ok := tv.onAir("later", time.Date(2026, 11, 28, 0, 30, 0, 0, zone)); !ok || st.Hour() != 23 || en.Day() != 28 || en.Hour() != 1 {
		t.Errorf("past midnight: %v %v %v", st, en, ok)
	}
	if _, en, ok := tv.onAir("drmario", clock.Add(90*time.Minute)); !ok || en.Hour() != 12 {
		t.Error("Dr Mario at 10:30")
	}
	if _, _, ok := tv.onAir("drmario", clock); ok {
		t.Error("Dr Mario at 9:00")
	}
	if st, _ := tv.next("zelda", time.Date(2026, 11, 27, 15, 0, 0, 0, zone)); !st.Equal(time.Date(2026, 11, 28, 14, 0, 0, 0, zone)) {
		t.Errorf("Zelda next: %v", st)
	}
	if a := tv.airings(c.ID, clock, clock.Add(24*time.Hour)); len(a) != 4 || a[0].Slot.Program != "drmario" || a[3].Slot.Program != "later" {
		t.Errorf("a day's airings: %+v", a)
	}

	// the week of 23 Nov copied to the next two: the ones over others left out
	added, skipped, err := tv.copyWeek(c.ID, "2026-11-23", 2)
	if err != nil || added != 11 || skipped != 3 {
		t.Errorf("copy: %d added, %d skipped, %v", added, skipped, err)
	}
	if _, _, err := tv.copyWeek(c.ID, "2026-11-16", 1); err == nil {
		t.Error("an empty week copied")
	}

	// kept, and a slot gone a day after its end
	tv2 := newTV(dir)
	tv2.now = func() time.Time { return clock }
	ch, _ := tv2.channel(c.ID)
	if len(ch.Slots) != 30 || ch.Name != "Channel 1" {
		t.Fatalf("read back: %d %q", len(ch.Slots), ch.Name)
	}
	if err := tv2.remove(c.ID, ch.Slots[0].ID); err != nil {
		t.Error(err)
	}
	clock = time.Date(2026, 12, 29, 12, 0, 0, 0, zone)
	tv2.now = func() time.Time { return clock }
	tv2.dropProgram("nothing") // (saves)
	if ch, _ := tv2.channel(c.ID); len(ch.Slots) != 0 {
		t.Errorf("a month on: %d slots", len(ch.Slots))
	}
	if tv2.rename(c.ID, "Channel 2") != nil || tv2.removeChannel(c.ID) != nil || len(tv2.channels()) != 0 {
		t.Error("rename and remove")
	}
}

// A program on a channel (SPEC.md 16.8, the channels): one only on channels
// is off the air but in its slots; the channel's building lists its slots
// (on now to download, later today at Home to book, another day a line) after
// its week; the off-the-air answer has the slot's start (Main books it); the
// schedule page has the channel's slots; a removed program's slots go.
func TestTVPrograms(t *testing.T) {
	defer setBroadcastZone("")
	setBroadcastZone("Europe/Stockholm")
	zone := broadcastZone()
	dir := t.TempDir()
	ps := newPrograms(dir)
	ps.tv = newTV(dir)
	ps.tv.titleOf = ps.titleOf
	clock := time.Date(2026, 11, 27, 9, 0, 0, 0, zone)
	ps.now = func() time.Time { return clock }
	ps.tv.now = ps.now
	for _, n := range []string{"Dr Mario", "Always"} {
		putFile(t, filepath.Join(ps.dir, n, n+".bs"), []byte("a .bs game "+n))
	}
	ps.setMeta("Dr Mario", programMeta{Sched: true})
	c, _ := ps.tv.newChannel("Games TV")
	ps.tv.add(c.ID, tvAdd{Date: "2026-11-27", From: 10 * 60, To: 12 * 60, Program: "Dr Mario"})
	ps.tv.add(c.ID, tvAdd{Date: "2026-11-28", From: 10 * 60, To: 11 * 60, Program: "Dr Mario"})
	ps.tv.add(c.ID, tvAdd{Date: "2026-11-27", From: 20 * 60, To: 21 * 60, Program: "Always"})
	var dr *bsxProgram
	for _, p := range ps.list() {
		if p.Folder == "Dr Mario" {
			dr = p
		}
	}
	if _, ok := dr.onAir(clock); ok || dr.status(clock) != "Next today 10:00" {
		t.Errorf("before its slot: %q", dr.status(clock))
	}
	if _, ok := dr.onAir(clock.Add(90 * time.Minute)); !ok || dr.status(clock.Add(90*time.Minute)) != "On now, until 12:00" {
		t.Errorf("in its slot: %q", dr.status(clock.Add(90*time.Minute)))
	}

	cfg := bsxConfig{Programs: ps}
	l := cfg.tvList(c.ID, clock)
	if len(l) != 4 || l[0].Name != "Schedule" || l[0].View == nil || !strings.Contains(l[0].View.Body, "10:00-12:00\tTV\tDr Mario") ||
		!strings.Contains(l[0].View.Head, "Games TV") {
		t.Fatalf("the channel's list: %+v", l)
	}
	if e := l[1]; e.Name != "Dr Mario" || !e.Home || e.When == nil || *e.When != (listWhen{11, 27, 10, 0, 12, 0}) || e.Room == nil || e.Room.ID != "play" {
		t.Errorf("later today: %+v", e)
	}
	if e := l[2]; e.Name != "Always" || e.When == nil || e.When.HourStart != 20 {
		t.Errorf("Always at 20:00 on the channel: %+v", e)
	}
	if e := l[3]; e.Name != "Sat 10:00 Dr Mario" || e.Home {
		t.Errorf("tomorrow: %+v", e)
	}
	clock = clock.Add(90 * time.Minute)
	if l := cfg.tvList(c.ID, clock); len(l) < 2 || l[1].Name != "Dr Mario" || !strings.Contains(l[1].Text, "On until 12:00") || l[1].When == nil {
		t.Errorf("on now: %+v", l)
	}
	// the list "programs": Dr Mario on now by its slot
	if e := ps.entries(); len(e) != 2 || e[0].Name != "Always" || e[1].Name != "Dr Mario" || e[1].When == nil {
		t.Errorf("programs: %+v", e)
	}
	// the schedule page: the channel's slots with its name; Dr Mario not always on
	if d := scheduleDoc(cfg.scheduleItems(), cfg.scheduleDated("", clock), clock); !strings.Contains(d.Body, "\x02until 12:00\tTV\tDr Mario (Games TV)") ||
		!strings.Contains(d.Body, "\x02always\tProgram\tAlways\n") || !strings.Contains(d.Body, "\x0220:00-21:00\tTV\tAlways (Games TV)") {
		t.Errorf("the schedule: %s", d.Body)
	}
	// off the air: the next slot's start (Main books it)
	clock = time.Date(2026, 11, 27, 13, 0, 0, 0, zone)
	mux := http.NewServeMux()
	ps.handlers(mux, func(http.ResponseWriter, *http.Request) bool { return true })
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/bsx/program?id="+dr.ID, nil))
	next := time.Date(2026, 11, 28, 10, 0, 0, 0, zone)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "off the air: on Sat 10:00 ("+strconv.FormatInt(next.UnixMilli(), 10)+")") {
		t.Errorf("off the air: %d %q", w.Code, w.Body.String())
	}
	// a removed program's slots go
	ps.tv.dropProgram("Dr Mario")
	if ch, _ := ps.tv.channel(c.ID); len(ch.Slots) != 1 {
		t.Errorf("after removing Dr Mario: %+v", ch.Slots)
	}
}

// The admin page's TV schedule (SPEC.md 16.8, the channels): a channel made
// and offered as a building's list, a program put on weekly, an overlap
// refused, a week copied, a slot taken off, a program set to only channels,
// the channel removed.
func TestAdminTV(t *testing.T) {
	defer setBroadcastZone("")
	setBroadcastZone("Europe/Stockholm")
	fx := newAdminFixture(t)
	ps := newPrograms(fx.a.bsx.Dir)
	ps.tv = newTV(fx.a.bsx.Dir)
	ps.tv.titleOf = ps.titleOf
	fx.a.bsx.Programs = ps
	putFile(t, filepath.Join(ps.dir, "Dr Mario", "Dr Mario.bs"), []byte("a .bs game"))
	fx.login()
	post := func(path string, v url.Values) (string, string) {
		v.Set("csrf", fx.csrf)
		return redirectMsg(fx.form(path, v, ""))
	}
	if ok, msg := post("/admin/tv/channel", url.Values{"name": {"Games TV"}}); ok == "" {
		t.Fatalf("channel: %q", msg)
	}
	c := ps.tv.channels()[0]
	page := fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `value="tv:`+c.ID+`">TV channel: Games TV</option>`) || !strings.Contains(page, `"name":"Games TV"`) ||
		!strings.Contains(page, `id="tvplan"`) {
		t.Error("the page has no channel")
	}
	day := time.Now().In(broadcastZone()).AddDate(0, 0, 1).Format("2006-01-02")
	until := time.Now().In(broadcastZone()).AddDate(0, 0, 15).Format("2006-01-02")
	ok, msg := post("/admin/tv/add", url.Values{"ch": {c.ID}, "program": {"Dr Mario"}, "date": {day}, "from": {"10:00"}, "to": {"12:00"}, "repeat": {"weekly"}, "until": {until}})
	if ok == "" || !strings.Contains(ok, "Dr Mario is on Games TV at 10:00-12:00 on 3 days") {
		t.Errorf("add: %q %q", ok, msg)
	}
	if ok, msg := post("/admin/tv/add", url.Values{"ch": {c.ID}, "program": {"Dr Mario"}, "date": {day}, "from": {"11:00"}, "to": {"13:00"}}); ok != "" || !strings.Contains(msg, "overlaps") {
		t.Errorf("an overlap: %q %q", ok, msg)
	}
	if ok, msg := post("/admin/tv/add", url.Values{"ch": {c.ID}, "program": {"Nothing"}, "date": {day}, "from": {"14:00"}, "to": {"15:00"}}); ok != "" || msg == "" {
		t.Error("a program not on the server")
	}
	d, _ := time.ParseInLocation("2006-01-02", day, broadcastZone())
	monday := d.AddDate(0, 0, -int((d.Weekday()+6)%7)).Format("2006-01-02")
	if ok, msg := post("/admin/tv/copy", url.Values{"ch": {c.ID}, "week": {monday}, "weeks": {"1"}}); ok == "" || !strings.Contains(ok, "left out") {
		t.Errorf("copy (the next week has it): %q %q", ok, msg)
	}
	slot := ps.tv.channels()[0].Slots[0]
	if ok, _ := post("/admin/tv/del", url.Values{"ch": {c.ID}, "slot": {slot.ID}}); ok == "" || len(ps.tv.channels()[0].Slots) != 2 {
		t.Error("take one off")
	}
	if ok, _ := post("/admin/programs/save", url.Values{"folder": {"Dr Mario"}, "mode": {"sched"}}); ok == "" || !ps.list()[0].Sched {
		t.Error("only on channels")
	}
	page = fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `value="sched" checked`) {
		t.Error("the program's form: only on channels not ticked")
	}
	if ok, _ := post("/admin/tv/remove", url.Values{"ch": {c.ID}}); ok == "" || len(ps.tv.channels()) != 0 {
		t.Error("remove the channel")
	}
}
