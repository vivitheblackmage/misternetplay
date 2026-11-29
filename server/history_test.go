package main

import (
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// regAs: a REG with a name at a time (the relay's tests use "p" and now).
func regAs(r *relay, from *net.UDPAddr, room, role, name string, at time.Time) string {
	pkt := ctrlPrefix + strings.Join([]string{"REG", testKey, room, role, name, "10.0.0.1:7845", "NES", md5A, "Contra.nes"}, "\t")
	out := r.control(pkt, from, at)
	if len(out) == 0 {
		return ""
	}
	return strings.TrimPrefix(out[0].msg, ctrlPrefix)
}

func byeAs(r *relay, from *net.UDPAddr, room, role string, at time.Time) {
	r.control(ctrlPrefix+strings.Join([]string{"BYE", testKey, room, role}, "\t"), from, at)
}

// logLines: the month's log as events.
func logLines(t *testing.T, dir string, mon string) []histEvent {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "log", mon+".jsonl"))
	if err != nil {
		return nil
	}
	var out []histEvent
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var e histEvent
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Fatalf("a broken line %q: %v", l, err)
		}
		out = append(out, e)
	}
	return out
}

// The history (SPEC.md 7, History): the relay's matches (player 1 the host,
// player 2 the join; BYE, silence, another join), not a failed connection,
// direct or through the server, the scores; the numbers read back at a new
// start; the hourly limit per host address; old months dropped; a player
// forgotten.
func TestHistory(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 11, 23, 20, 0, 0, 0, time.UTC)
	// 12 months kept: 2025-12 to 2026-11; 2025-11 dropped at the start
	os.MkdirAll(filepath.Join(dir, "log"), 0o700)
	os.WriteFile(filepath.Join(dir, "log", "2025-11.jsonl"), []byte(`{"t":"2025-11-01T00:00:00Z","ev":"match"}`+"\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "log", "2025-12.jsonl"), []byte(`{"t":"2025-12-01T00:00:00Z","ev":"score","p":["Old"],"score":5}`+"\n"), 0o600)
	h := newHistory(dir, 12)
	h.now = func() time.Time { return clock }
	h.prune()
	if _, err := os.Stat(filepath.Join(dir, "log", "2025-11.jsonl")); err == nil {
		t.Error("a month older than 12 kept")
	}
	if _, err := os.Stat(filepath.Join(dir, "log", "2025-12.jsonl")); err != nil {
		t.Error("the 12th month dropped")
	}
	go h.run()
	r := newRelay(testKey, nil)
	r.hist = h

	// Alex hosts, Bo joins: paired; 34 minutes; Bo says BYE
	regAs(r, addr(1), "aaaaaaaa", "host", "Alex", clock)
	if got := regAs(r, addr(2), "aaaaaaaa", "join", "Bo", clock); !strings.Contains(got, "paired") {
		t.Fatalf("join: %q", got)
	}
	r.rooms["aaaaaaaa"].relayed = 100 // (the first seconds through the server)
	byeAs(r, addr(2), "aaaaaaaa", "join", clock.Add(34*time.Minute))
	// (the host's REG every few seconds keeps the room)
	host := func(at time.Time) { regAs(r, addr(1), "aaaaaaaa", "host", "Alex", at) }
	// a failed connection: paired, gone 3 s later
	host(clock.Add(35 * time.Minute))
	regAs(r, addr(3), "aaaaaaaa", "join", "Cy", clock.Add(35*time.Minute))
	byeAs(r, addr(3), "aaaaaaaa", "join", clock.Add(35*time.Minute+3*time.Second))
	// Cy again, all through the server; then Dee takes the place: the match ends ("new")
	host(clock.Add(40 * time.Minute))
	regAs(r, addr(3), "aaaaaaaa", "join", "Cy", clock.Add(40*time.Minute))
	r.rooms["aaaaaaaa"].relayed = 50000
	host(clock.Add(70 * time.Minute))
	regAs(r, addr(4), "aaaaaaaa", "join", "Dee", clock.Add(70*time.Minute))
	// Alex goes silent: the sweep ends Dee's match ("gone")
	r.sweepOnce(clock.Add(70*time.Minute + 16*time.Second))
	h.flush()

	mon := histMonth(clock)
	ev := logLines(t, dir, mon)
	if len(ev) != 3 {
		t.Fatalf("%d events: %+v", len(ev), ev)
	}
	m := ev[0]
	if m.Ev != "match" || m.P[0] != "Alex" || m.P[1] != "Bo" || m.Sec != 34*60 || m.End != "bye" || m.Core != "NES" || m.Game != "Contra.nes" || m.MD5 != md5A {
		t.Errorf("the first match: %+v", m)
	}
	if ev[1].P[1] != "Cy" || ev[1].End != "new" || ev[1].Sec != 30*60 || ev[2].P[1] != "Dee" || ev[2].End != "gone" {
		t.Errorf("the others: %+v %+v", ev[1], ev[2])
	}
	if got := h.matchesText(true); got != "Alex and Dee: Contra, 1 min. Alex and Cy: Contra, 30 min. Alex and Bo: Contra, 34 min." {
		t.Errorf("{matches}: %q", got)
	}
	if got := h.matchesText(false); strings.Contains(got, "Alex") {
		t.Errorf("{matches} without a public page: %q", got)
	}
	ms := h.matches(10)
	if len(ms) != 3 || ms[0].P2 != "Dee" || !ms[2].Direct || ms[1].Direct || ms[2].Minutes != 34 {
		t.Errorf("the pages' matches: %+v", ms)
	}

	// a score from the MiSTers' post
	s, sh, _ := scoreServer(t)
	s.hist = h
	s.now = func() time.Time { return clock }
	w := post(sh, "192.0.2.9", url.Values{"md5": {"00112233445566778899aabbccddeeff"}, "name": {"Bo"}, "score": {"52000"}})
	if w.Code != 200 {
		t.Fatalf("score: %d %s", w.Code, w.Body.String())
	}
	h.flush()

	pl := map[string]histPlayerRow{}
	for _, p := range h.players() {
		pl[p.Name] = p
	}
	if a := pl["Alex"]; a.Matches != 3 || a.Minutes != 34+30 || a.Rival != "Bo" && a.Rival != "Cy" || a.Game != "Contra" {
		t.Errorf("Alex: %+v", a)
	}
	if b := pl["Bo"]; b.Matches != 1 || b.Scores != 1 || b.Rival != "Alex" {
		t.Errorf("Bo: %+v", b)
	}
	if sum := h.summary(); sum.MatchesToday != 3 || sum.Total != 3 || sum.Players != 5 {
		t.Errorf("summary: %+v", sum)
	}

	// a new start: the same numbers from the log, the players from players.json
	h2 := newHistory(dir, 12)
	h2.now = h.now
	go h2.run()
	pl2 := map[string]histPlayerRow{}
	for _, p := range h2.players() {
		pl2[p.Name] = p
	}
	if pl2["Alex"].Matches != 3 || pl2["Bo"].Scores != 1 || pl2["Old"].Scores != 1 || len(h2.matches(10)) != 3 {
		t.Errorf("read back: %+v", pl2)
	}

	// the hourly limit: one host address starts at most 60 matches an hour
	for i := 0; i < histPerHour+5; i++ {
		h2.add(histEvent{T: clock, Ev: "match", P: []string{"Spam", "Bot"}, Start: clock, Sec: 10, from: "198.51.100.7"})
	}
	h2.flush()
	if n := len(logLines(t, dir, mon)); n != 4+histPerHour {
		t.Errorf("%d events after the flood (%d kept)", n, n-4)
	}

	// forget Bo: out of players.json and the scores; the matches keep Alex
	if err := h2.forget("bo"); err != nil {
		t.Fatal(err)
	}
	for _, p := range h2.players() {
		if p.Name == "Bo" {
			t.Error("Bo still a player")
		}
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "log", mon+".jsonl"))
	if strings.Contains(string(raw), `"Bo"`) || !strings.Contains(string(raw), `"Alex"`) {
		t.Errorf("Bo in the log after forget:\n%s", raw)
	}
	if strings.Contains(string(raw), `"ev":"score"`) {
		t.Error("Bo's score kept")
	}
	if a := func() histPlayerRow {
		for _, p := range h2.players() {
			if p.Name == "Alex" {
				return p
			}
		}
		return histPlayerRow{}
	}(); a.Matches != 3 || a.Rival == "Bo" {
		t.Errorf("Alex after Bo was forgotten: %+v", a)
	}
	pj, _ := os.ReadFile(filepath.Join(dir, "players.json"))
	if strings.Contains(strings.ToLower(string(pj)), `"bo"`) {
		t.Errorf("players.json: %s", pj)
	}
}
