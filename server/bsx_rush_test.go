package main

import (
	"encoding/binary"
	"net/url"
	"strings"
	"testing"
	"time"
)

// The boss rush (SPEC.md 16.5, ROADMAP E5c): three bosses in a row on one
// level and HP; when one falls the next comes at once (its name, look and
// mechanics, all its HP, its secrets not found), the fight keeps its
// players with a quarter of their HP and MP back (one knocked out on their
// feet), statuses gone, its first move after rushPause; each boss pays as
// it falls, the victory shows the rush's sum; the run scores 1000 a boss
// less 2 a second and goes into the ranking (members only once there are
// cards); an escape scores the bosses felled to the last fall; coming back
// starts from the first boss; the program has every boss as a part.
func TestBossRush(t *testing.T) {
	ff := newFight(t)
	x, b, arm := ff.x, ff.b, ff.arm
	b.ticker = newTicker(t.TempDir())
	if err := b.set("Seraph Vorn", 1000, ff.clock, 2, nil, "seraph"); err != nil {
		t.Fatal(err)
	}
	b.setMech("seraph")
	if b.setRush([]string{"warden", "abyssal"}) == nil || b.setRush([]string{"seraph", "abyssal", "seraph", "abyssal", "seraph"}) == nil {
		t.Error("a boss it does not know, or more than five")
	}
	if err := b.setRush([]string{"abyssal", "", "seraph"}); err != nil {
		t.Fatal(err)
	}
	// the program: every boss a part after its seven, the one now in the document
	l := b.entry()
	if len(l) != 2 || !strings.Contains(l[1].Text, "A boss rush: 3 bosses") || len(l[1].View.Battle.Stages) != 3 {
		t.Fatalf("its program: %+v", l)
	}
	fast := newFastStore()
	parts, _ := battleFile(l[1].View.Battle, ff.clock, fast)
	if doc := parts[1].Data; doc[6] != 10 || doc[7] != 0 {
		t.Errorf("the document: %d parts, boss %d", doc[6], doc[7])
	}
	alex, bo := ff.join("Alex", "1"), ff.join("Bo", "2")
	e, _, _ := b.snapshot()
	if e.RunAt.IsZero() || !e.RunBy["Alex"] || !e.RunBy["Bo"] {
		t.Fatalf("the run: %v %v", e.RunAt, e.RunBy)
	}
	start := ff.clock
	// the seraph falls 2 minutes on: the abyssal, the fight kept
	ff.clock = ff.clock.Add(2 * time.Minute)
	b.damage("Alex", 990)
	shards := arm.record("Alex").Shards
	ff.ready(alex)
	if _, err := x.act("Alex@1", "Alex", cmdAttack, 7); err != nil {
		t.Fatal(err)
	}
	alex.HP, alex.MP, bo.KO, bo.HP = 20, 0, ff.clock, 0 // (as they are when it falls)
	alex.poison, alex.poisonAt = ff.clock.Add(time.Minute), ff.clock
	e, ph, _ := b.snapshot()
	if ph != "here" || e.Stage != 1 || e.Name != "Abyssal Throne" || e.Art != "abyssal" || e.Mech != "abyssal" || e.Left != 1000 || e.Done != "" || e.Found != nil {
		t.Fatalf("the abyssal: %s stage %d %q %s %s left %d %q", ph, e.Stage, e.Name, e.Art, e.Mech, e.Left, e.Done)
	}
	p := x.packet("Alex", "1")
	if p[436] != 1 || p[437] != 3 || !strings.HasPrefix(pktLine(p), "Next: ABYSSAL THRONE! (2 of 3)") || strings.TrimSpace(string(p[24:40])) != "ABYSSAL THRONE" {
		t.Errorf("the packet: stage %d of %d %q", p[436], p[437], pktLine(p))
	}
	if x.stage != 1 || alex.HP != 20+alex.st.HP/4 || alex.MP != alex.st.MP/4 || !alex.poison.IsZero() || !bo.KO.IsZero() || bo.HP != bo.st.HP/4 ||
		x.next.Sub(ff.clock) != rushPause || arm.record("Alex").Shards <= shards {
		t.Errorf("between bosses: Alex %d HP %d MP, Bo %d HP, its move in %v, shards %d -> %d", alex.HP, alex.MP, bo.HP, x.next.Sub(ff.clock), shards, arm.record("Alex").Shards)
	}
	if !strings.Contains(bossNews(b), "Next in the boss rush: Abyssal Throne (2 of 3)") {
		t.Errorf("the news: %q", bossNews(b))
	}
	// the abyssal and the seraph fall: the rush won, 5 minutes in all
	ff.clock = start.Add(4 * time.Minute)
	b.damage("Bo", 1000)
	x.packet("Alex", "1")
	ff.clock = start.Add(5 * time.Minute)
	b.damage("Alex", 1000)
	e, ph, _ = b.snapshot()
	if ph != "defeated" || e.Stage != 2 || e.Name != "Seraph Vorn" {
		t.Fatalf("won: %s stage %d %q", ph, e.Stage, e.Name)
	}
	p = x.packet("Alex", "1")
	won := binary.LittleEndian.Uint16(p[382:])
	if p[4] != 3 || int(won) < arm.record("Alex").Shards-shards-1 && won < 3*10 {
		t.Errorf("the victory: phase %d, %d shards", p[4], won)
	}
	runs := b.runs()
	if len(runs) != 1 || runs[0].Bosses != 3 || runs[0].Of != 3 || runs[0].Secs != 300 || runs[0].Score != 3000-600 || strings.Join(runs[0].Who, ",") != "Alex,Bo" || runs[0].Rush != "Seraph Vorn" {
		t.Fatalf("the run: %+v", runs)
	}
	if r := b.ranking(); len(r) != 2 || r[0].Score != 2400 {
		t.Errorf("the ranking: %+v", r)
	}
	if l := b.rushList(); len(l) != 1 || !strings.Contains(l[0].View.Body, "1. Alex 2400 (3 of 3, 5:00)") {
		t.Errorf("the town's list: %+v", l)
	}
	// coming back: from its first boss, a new run
	b.mu.Lock()
	b.comeBack(ff.clock.Add(time.Hour), 2*time.Hour, false)
	b.mu.Unlock()
	if e, ph, _ := b.snapshot(); ph != "coming" || e.Stage != 0 || e.Name != "Seraph Vorn" || e.Mech != "seraph" || !e.RunAt.IsZero() {
		t.Fatalf("back: %s stage %d %q", ph, e.Stage, e.Name)
	}
	// with cards: members only; an escape after one boss: to its fall
	arm.attach(func(n string) string {
		if strings.EqualFold(n, "Cy") {
			return "NP-7"
		}
		return ""
	})
	ff.clock = ff.clock.Add(time.Hour)
	ff.join("Cy", "3")
	ff.join("Dee", "4")
	ff.clock = ff.clock.Add(3 * time.Minute)
	b.damage("Cy", 1000)
	ff.clock = ff.clock.Add(3 * time.Hour)
	if _, ph, _ := b.snapshot(); ph != "escaped" {
		t.Fatalf("escaped: %s", ph)
	}
	runs = b.runs()
	if len(runs) != 2 || runs[1].Bosses != 1 || runs[1].Secs != 180 || runs[1].Score != 1000-360 || strings.Join(runs[1].Who, ",") != "Cy" {
		t.Errorf("the escape: %+v", runs[len(runs)-1])
	}
	if err := b.clearRanking(); err != nil || len(b.ranking()) != 0 {
		t.Errorf("cleared: %v", err)
	}
}

func bossNews(b *boss) string {
	var out []string
	for _, it := range b.ticker.recent() {
		out = append(out, it.Text)
	}
	return strings.Join(out, "\n")
}

// The admin page: a rush sent with Then, its card, the ranking's tab,
// Clear; the town's list Boss rush.
func TestAdminBossRush(t *testing.T) {
	f := newAdminFixture(t)
	f.a.bsx.Boss = newBoss(f.a.bsx.Dir)
	b := f.a.bsx.Boss
	f.login()
	form := func(path string, v url.Values) (string, string) {
		v.Set("csrf", f.csrf)
		return magMsg(f.form(path, v, ""))
	}
	if ok, msg := form("/admin/boss/set", url.Values{"name": {"Seraph Vorn"}, "hp": {"1000"}, "hours": {"2"}, "art": {"seraph"}, "mech": {"seraph"}, "then": {"abyssal", "", "seraph", ""}}); ok != "ok" || !strings.Contains(msg, "A boss rush of 3 is in town now") {
		t.Fatalf("sent: %s %s", ok, msg)
	}
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, "Boss rush, boss 1 of 3: Seraph Vorn, Abyssal Throne, Seraph Vorn.") || !strings.Contains(page, `href="#events/rush"`) ||
		!strings.Contains(page, `name="then"`) || !strings.Contains(page, "No runs yet.") || !strings.Contains(page, `<option value="rush"`) {
		t.Error("the page: the card's rush, the tab, Then, the list")
	}
	b.mu.Lock()
	b.inRun("Alex", b.now())
	b.mu.Unlock()
	for i := 0; i < 3; i++ {
		b.damage("Alex", 1000)
	}
	page = f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, "<td>Alex</td><td class=\"num\">3000</td><td class=\"num\">3 of 3</td>") {
		t.Error("the ranking's row")
	}
	if ok, _ := form("/admin/boss/rushclear", url.Values{}); ok != "ok" || len(b.ranking()) != 0 {
		t.Error("cleared")
	}
	if ok, _ := form("/admin/boss/set", url.Values{"name": {"Alone"}, "hp": {"1000"}, "hours": {"2"}}); ok != "ok" {
		t.Fatal("a boss alone")
	}
	if e, _, _ := b.snapshot(); e.rush() {
		t.Error("a boss alone after a rush: no rush")
	}
}

// The warden's look is gone (the user 2026-11-28: "ta bort den där
// skitfula bossen"): a boss kept with it, and a rush's boss, take the
// seraph's; its mechanics stay.
func TestNoWarden(t *testing.T) {
	dir := t.TempDir()
	b := newBoss(dir)
	b.set("Old", 1000, time.Now(), 2, nil, "seraph")
	b.setRush([]string{"abyssal"})
	b.mu.Lock()
	b.Ev.Art, b.Ev.Mech, b.Ev.Rush[1].Art = "warden", "warden", "warden"
	b.save()
	b.mu.Unlock()
	n := newBoss(dir)
	if e, _, _ := n.snapshot(); e.Art != "seraph" || e.Rush[1].Art != "seraph" || e.Mech != "warden" || bossArt("warden") != nil {
		t.Errorf("art %q, the rush's %q, mechanics %q", e.Art, e.Rush[1].Art, e.Mech)
	}
	for _, a := range bossArts {
		if a.Key == "warden" {
			t.Error("still a look")
		}
	}
}

// TestRushArena: a rush's next boss on its own arena (the user 2026-11-29:
// "fixa så den byter arena med"): the program's document has the first
// boss's battlefield (its id at 12-13); the packet the boss's now (496-497)
// and a channel with it (498-499), the next one's once it comes.
func TestRushArena(t *testing.T) {
	dir := t.TempDir()
	b := newBoss(dir)
	arm := newArmory(dir)
	b.arm = arm
	clock := time.Now()
	b.now = func() time.Time { return clock }
	b.set("Seraph Vorn", 600, clock, 1, nil, "seraph")
	b.setMech("seraph")
	b.setRush([]string{"abyssal"})
	fast := newFastStore()
	x := newBattle(b, arm)
	x.now = b.now
	x.fast = fast
	scene := func(p []byte) ([]byte, uint16) {
		id := binary.LittleEndian.Uint16(p[496:])
		return fast.get(binary.LittleEndian.Uint16(p[498:])), id
	}
	s0, id0 := scene(x.packet("Mesen", "1"))
	ser, aby := artFile("scene_seraph.bin"), artFile("scene_abyssal.bin")
	if string(s0) != string(ser) || id0 != bossArtID(ser) {
		t.Fatal("the first boss: not the seraph's arena")
	}
	l := b.program()
	parts, size := battleFile(l.View.Battle, clock, fast)
	full := make([]byte, size)
	for _, p := range parts {
		copy(full[p.Off:], p.Data)
	}
	if binary.LittleEndian.Uint16(full[battleDocOff+12:]) != id0 {
		t.Error("the document's battlefield is not the seraph's arena")
	}
	b.mu.Lock()
	b.rushFell("Mesen", clock)
	b.mu.Unlock()
	s1, id1 := scene(x.packet("Mesen", "1"))
	if string(s1) != string(aby) || id1 != bossArtID(aby) || id1 == id0 {
		t.Error("the next boss: not the abyssal's arena")
	}
}
