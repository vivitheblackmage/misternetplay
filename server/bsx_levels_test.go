package main

import (
	"net/url"
	"strings"
	"testing"
)

// Levels (SPEC.md 16.5, ROADMAP E5b): the XP a fight is worth (more for a
// victory, for what one did, against a boss above, less below, a tenth at
// least), the XP a level takes (one fight on its level at first, ten at the
// top), levels gained, 99 the top; after a fight everyone in it has XP (the
// one who did nothing too), the levels on the news line, in {me}, the
// Member Office and the boss's page.
func TestLevels(t *testing.T) {
	if fightXP(5, 5, 1, true) <= fightXP(5, 5, 1, false) || fightXP(5, 5, 1, false) <= fightXP(5, 5, 0, false) ||
		fightXP(10, 5, 1, true) <= fightXP(5, 5, 1, true) || fightXP(5, 10, 1, true) >= fightXP(5, 5, 1, true) || fightXP(5, 60, 1, true) < 1 {
		t.Error("what a fight is worth")
	}
	for _, c := range []struct{ l, fights float64 }{{1, 1.1}, {10, 2}, {30, 4}, {90, 10}} {
		got := float64(levelNeed(int(c.l))) / float64(fightXP(int(c.l), int(c.l), 1, true))
		if got < c.fights*0.9 || got > c.fights*1.1 {
			t.Errorf("level %v: %.1f fights", c.l, got)
		}
	}
	r := &heroRecord{}
	if r.level() != levelStart || r.gainXP(levelNeed(5)+levelNeed(6)+3) != 2 || r.level() != 7 || r.XP != 3 {
		t.Errorf("two levels from the start (5): %+v", r)
	}
	r.gainXP(1 << 30)
	if r.level() != levelMax || r.XP != 0 || r.levelLine() != "level 99" {
		t.Errorf("the top: %+v", r)
	}
	// a fight: Alex hits it to the end, Bo is in it and does nothing
	ff := newFight(t)
	x, b := ff.x, ff.b
	b.ticker = newTicker(t.TempDir())
	b.set("Seraph", 1000, ff.clock, 1, nil, "seraph")
	b.mu.Lock()
	b.Ev.Level = 10 // (above them: a level for the one who did it all)
	b.mu.Unlock()
	alex, _ := ff.join("Alex", "1"), ff.join("Bo", "2")
	for i := 0; i < 400; i++ {
		if e, ph, _ := b.snapshot(); ph != "here" || e.Left == 0 {
			break
		}
		ff.ready(alex)
		x.act("Alex@1", "Alex", cmdAttack, 7)
	}
	x.packet("Alex", "1")
	ra, _ := ff.arm.peek("Alex")
	rb, _ := ff.arm.peek("Bo")
	if wa := fightXP(10, 5, 1, true); ra.level() < 6 || x.won["Alex@1"].XP != wa || x.won["Alex@1"].Up < 1 {
		t.Errorf("Alex: %+v, the fight %+v (worth %d)", ra, x.won["Alex@1"], wa)
	}
	if wb := fightXP(10, 5, 0, true); x.won["Bo@2"].XP != wb || rb.XP == 0 && rb.level() == levelStart {
		t.Errorf("Bo: %+v, the fight %+v (worth %d)", rb, x.won["Bo@2"], wb)
	}
	var news []string
	for _, it := range b.ticker.recent() {
		news = append(news, it.Text)
	}
	if !strings.Contains(strings.Join(news, "\n"), "Alex reached level") {
		t.Errorf("the news line: %v", news)
	}
	c := bsxConfig{Armory: ff.arm, Boss: b}
	if s := c.meLine(playerID{Name: "Alex"}); !strings.Contains(s, "level ") {
		t.Errorf("{me}: %q", s)
	}
}

// The fight's numbers by level (SPEC.md 16.5, the user's material): the
// table's HP and MP between its points, the classes, a blow and a spell on
// known levels, the boss's blow on its level, the HP suggested for a level
// (to 100000), the stats on level 5 and 30, and a fight on everyone's even
// level.
func TestLevelNumbers(t *testing.T) {
	noTraits(t) // (the formulas: every hero alike)
	if tableAt(levelHP, 5) != 120 || tableAt(levelHP, 15) != 465 || tableAt(levelMP, 99) != 999 || tableAt(levelHP, 120) != 9999 {
		t.Error("the table")
	}
	if v := physDamage(5, 12, weaponPower); v < 14.9 || v > 15.0 {
		t.Errorf("a blow on 5: %.2f", v)
	}
	if v := physDamage(50, 30, weaponPower); v < 1035 || v > 1036 {
		t.Errorf("a blow on 50: %.2f", v)
	}
	if v := magicDamage(10, 50, 80); v != 1570 { // (the material's example)
		t.Errorf("the material's spell: %.1f", v)
	}
	if v := bossBlow(5, 25, 100, 100); v < 19.1 || v > 19.3 {
		t.Errorf("a boss's blow on 5: %.2f (16 %% of 120)", v)
	}
	if bossHPFor(5) != 1000 || bossHPFor(20) != 11300 || bossHPFor(99) != 100000 {
		t.Errorf("the suggested HP: %d %d %d", bossHPFor(5), bossHPFor(20), bossHPFor(99))
	}
	if defFactor(10) < 0.87 || defFactor(10) > 0.88 || defFactor(200) != 15.0/256 {
		t.Error("defence")
	}
	a := newArmory(t.TempDir())
	a.mu.Lock()
	r := a.record("Alex")
	if s := a.statsOf(r, 5); s.HP != 120 || s.MP != 30 || s.Class != "Hybrid" || s.Level != 5 {
		t.Errorf("level 5: %+v", s)
	}
	r.Owned = append(r.Owned, "guardgem")
	r.Gear[slotCharm] = "guardgem"
	if s := a.statsOf(r, 30); s.Class != "Knight" || s.HP != 1750 || s.MP != 105 {
		t.Errorf("a Knight on 30: %+v", s)
	}
	a.mu.Unlock()
	// everyone on level 30
	ff := newFight(t)
	ff.b.set("Seraph", 23000, ff.clock, 1, nil, "seraph")
	ff.b.setLevels(30, 30)
	f := ff.join("Bo", "2")
	if f.st.Level != 30 || f.HP != 1250 {
		t.Errorf("on even level 30: level %d HP %d", f.st.Level, f.HP)
	}
	if p := ff.x.packet("Bo", "2"); p[389] != 30 {
		t.Errorf("the packet's level: %d", p[389])
	}
	if ff.b.setLevels(0, 0) == nil || ff.b.setLevels(5, 100) == nil {
		t.Error("levels out of range")
	}
}

// The admin page: a boss sent on a level with everyone's level, its card
// with the HP for its level, its fight's level changed, a player's level
// set.
func TestAdminLevels(t *testing.T) {
	f := newAdminFixture(t)
	f.a.bsx.Boss = newBoss(f.a.bsx.Dir)
	f.a.bsx.Armory = newArmory(f.a.bsx.Dir)
	b := f.a.bsx.Boss
	f.login()
	form := func(path string, v url.Values) (string, string) {
		v.Set("csrf", f.csrf)
		return magMsg(f.form(path, v, ""))
	}
	if ok, msg := form("/admin/boss/set", url.Values{"name": {"Seraph"}, "level": {"20"}, "hp": {"11300"}, "even": {"10"}, "hours": {"2"}}); ok != "ok" {
		t.Fatalf("sent: %s", msg)
	}
	if e, _, _ := b.snapshot(); e.Level != 20 || e.Even != 10 || e.HP != 11300 {
		t.Errorf("its levels: %d %d HP %d", e.Level, e.Even, e.HP)
	}
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, "On level 20 about 11300 HP") || !strings.Contains(page, `data-hpfor="bs-hp"`) {
		t.Error("the card's HP for its level, the send form's HP from the level")
	}
	if ok, _ := form("/admin/boss/fight", url.Values{"level": {"30"}, "even": {""}, "power": {"2"}, "weak": {"0"}, "pace": {"2"}}); ok != "ok" {
		t.Error("its fight's level")
	}
	if e, _, _ := b.snapshot(); e.Level != 30 || e.Even != 0 {
		t.Errorf("changed: %d %d", e.Level, e.Even)
	}
	if ok, _ := form("/admin/boss/fight", url.Values{"level": {"0"}, "power": {"2"}, "weak": {"0"}}); ok != "err" {
		t.Error("level 0")
	}
	if ok, _ := form("/admin/armory/level", url.Values{"name": {"Alex"}, "level": {"12"}}); ok != "ok" {
		t.Error("a player's level")
	}
	if r, _ := f.a.bsx.Armory.peek("Alex"); r.level() != 12 || r.XP != 0 {
		t.Errorf("Alex: %+v", r)
	}
	if ok, _ := form("/admin/armory/level", url.Values{"name": {"Alex"}, "level": {"3"}}); ok != "err" {
		t.Error("below the start")
	}
	if page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String(); !strings.Contains(page, "<th>Level</th>") {
		t.Error("the players' levels")
	}
}
