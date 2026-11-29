package main

import (
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"
)

// TestZZDuelRig (DUEL_OUT=dir): the program in its duel mode as a ROM with
// its parts, and the arena's packets for "Mesen" (q0, q1, ..), made by the
// duel itself: the lobby, Bo's challenge, the count, full bars, Bo casting
// (hidden), Bo's Fire on Mesen, Mesen's blow, Reflect, Bo's spell sent
// back, a KO and the results. For tools/bsx_mesen with LCH=16204.
func TestZZDuelRig(t *testing.T) {
	out := os.Getenv("DUEL_OUT")
	if out == "" {
		t.Skip()
	}
	dir := t.TempDir()
	arm := newArmory(dir)
	h := newDuelHall(dir, arm)
	clock := time.Date(2026, 11, 28, 21, 0, 0, 0, time.Local)
	h.now = func() time.Time { return clock }
	h.rng = rand.New(rand.NewSource(3))
	if p := os.Getenv("DUEL_MUSIC"); p != "" { // the arena's battle music (an MP3): the packet's flag
		data, err := os.ReadFile(p)
		if err != nil || h.setMusic(data) != nil {
			t.Fatalf("DUEL_MUSIC: %v", err)
		}
	}
	for _, p := range []struct {
		n    string
		lv   int
		hero int
	}{{"Mesen", 15, 1}, {"Bo", 14, 0}, {"Cy", 9, 2}} {
		arm.setLevel(p.n, p.lv)
		arm.mu.Lock()
		arm.record(p.n).Hero = p.hero
		arm.mu.Unlock()
	}
	arm.mu.Lock() // (Bo's Bolt worn: the first duel's spells by their old commands)
	arm.record("Bo").Spells = []string{"fire", "ice", "bolt", "cure"}
	arm.mu.Unlock()
	n := 0
	q := func(what string) {
		h.packet("Bo", "2")
		h.packet("Cy", "3")
		os.WriteFile(fmt.Sprintf("%s/q%d.bin", out, n), h.packet("Mesen", "1"), 0o644)
		t.Logf("q%d: %s", n, what)
		n++
	}
	step := func(d time.Duration) { // (the players' programs ask all the while)
		for d > 0 {
			k := min(d, time.Second)
			clock = clock.Add(k)
			d -= k
			for _, p := range [][2]string{{"Mesen", "1"}, {"Bo", "2"}, {"Cy", "3"}} {
				h.packet(p[0], p[1])
			}
		}
	}
	cmd := func(name, addr string, ch int) {
		if _, err := h.command(name+"@"+addr, name, ch); err != nil {
			t.Fatalf("%s %x: %v", name, ch, err)
		}
	}
	q("the lobby")
	q("the lobby")
	q("the lobby")
	h.mu.Lock()
	idMesen := h.vis["Mesen@1"].id
	h.mu.Unlock()
	cmd("Bo", "2", duelChallenge+idMesen)
	q("Bo challenges Mesen")
	cmd("Mesen", "1", duelAccept)
	q("the count")
	step(duelCountFor + time.Second)
	q("the duel: bars filling")
	step(4 * time.Second)
	q("full bars")
	cmd("Bo", "2", duelCmd+duelFire)
	step(700 * time.Millisecond)
	q("Bo casts (hidden)")
	step(900 * time.Millisecond)
	q("Bo's Fire on Mesen")
	cmd("Mesen", "1", duelCmd+duelAttack)
	step(250 * time.Millisecond)
	q("Mesen swings (leaps out)")
	step(350 * time.Millisecond)
	q("Mesen's blow")
	step(4 * time.Second)
	cmd("Mesen", "1", duelCmd+duelReflect)
	q("Mesen's Reflect")
	cmd("Bo", "2", duelCmd+duelIce)
	step(1600 * time.Millisecond)
	q("Bo's Ice sent back")
	step(4 * time.Second)
	cmd("Bo", "2", duelCmd+duelProtect)
	q("Bo's Protect")
	cmd("Mesen", "1", duelCmd+duelShell)
	q("Mesen's Shell")
	step(4 * time.Second)
	cmd("Bo", "2", duelCmd+duelGuard)
	q("Bo's Guard")
	step(4 * time.Second) // a burst in one packet: three spells sent back (9 for the queue)
	cmd("Mesen", "1", duelCmd+duelReflect)
	cmd("Bo", "2", duelCmd+duelFire)
	step(1600 * time.Millisecond)
	step(4 * time.Second)
	cmd("Bo", "2", duelCmd+duelReflect)
	cmd("Mesen", "1", duelCmd+duelIce)
	step(1600 * time.Millisecond)
	step(4 * time.Second)
	cmd("Mesen", "1", duelCmd+duelReflect)
	cmd("Bo", "2", duelCmd+duelBolt)
	step(1600 * time.Millisecond)
	q("a burst of six deeds, three spells sent back (9 in a queue of 7: the oldest at once)")
	for k := 0; k < 4; k++ { // a gap: deeds the program never gets a packet of (8: more than a packet holds)
		step(4 * time.Second)
		cmd("Mesen", "1", duelCmd+duelGuard)
		cmd("Bo", "2", duelCmd+duelGuard)
	}
	q("after a gap of eight deeds: the server's state at once")
	h.mu.Lock()
	m := h.vis["Mesen@1"].match
	m.side[0].HP = 1 // (Bo low)
	h.mu.Unlock()
	step(4 * time.Second)
	cmd("Mesen", "1", duelCmd+duelAttack)
	step(600 * time.Millisecond)
	q("Bo knocked out")
	q("the results")
	cmd("Mesen", "1", duelDone) // a second duel at once: its deeds from 1 again
	cmd("Bo", "2", duelDone)
	arm.mu.Lock() // (its spells: Mesen Holy, Slow, Silence and Life; Bo Poison, Haste, Regen and Dispel, a Haste Pin on)
	for _, w := range []struct {
		n    string
		worn []string
	}{{"Mesen", []string{"holy", "slow", "silence", "life"}}, {"Bo", []string{"poison", "haste", "regen", "dispel"}}} {
		r := arm.record(w.n)
		r.Spells = w.worn
		for _, o := range w.worn {
			r.Owned = append(r.Owned, "spell-"+o)
		}
	}
	bo := arm.record("Bo")
	bo.Owned = append(bo.Owned, "hastepin")
	bo.Gear[2] = "hastepin"
	arm.mu.Unlock()
	h.mu.Lock()
	idMesen = h.vis["Mesen@1"].id
	h.mu.Unlock()
	cmd("Bo", "2", duelChallenge+idMesen)
	cmd("Mesen", "1", duelAccept)
	step(duelCountFor + 5*time.Second)
	cmd("Bo", "2", duelCmd+duelAttack)
	step(600 * time.Millisecond)
	q("the second duel: Bo's blow")
	step(4 * time.Second)
	cmd("Bo", "2", duelCmd+duelSlot+0)
	step(1600 * time.Millisecond)
	q("Bo's Poison on Mesen")
	step(5 * time.Second)
	cmd("Bo", "2", duelCmd+duelSlot+1)
	step(1600 * time.Millisecond)
	q("Bo's Haste")
	step(5 * time.Second)
	cmd("Mesen", "1", duelCmd+duelSlot+0)
	step(700 * time.Millisecond)
	q("Mesen casts Holy")
	step(900 * time.Millisecond)
	q("Mesen's Holy")
	step(5 * time.Second)
	cmd("Mesen", "1", duelCmd+duelSlot+1)
	step(1600 * time.Millisecond)
	q("Mesen's Slow: no effect (Bo's Haste Pin)")
	step(5 * time.Second)
	cmd("Bo", "2", duelCmd+duelSlot+2)
	cmd("Mesen", "1", duelCmd+duelSlot+2)
	step(1600 * time.Millisecond)
	q("Bo's Regen, Mesen's Silence")
	step(5 * time.Second)
	q("full bars: Mesen's Magic")
	q("full bars: Mesen's Magic")
	d := &battleDoc{Name: "Arena", Title: "Arena", Gear: arm.catalog(), Duel: true}
	if os.Getenv("FIGHT_SCENE") == "space" { // the built-in starfield
		d.Scene = artFile("scene_space.bin")
	} else if p := os.Getenv("FIGHT_SCENE"); p != "" { // a part from a file (the arena's cave)
		d.Scene, _ = os.ReadFile(p)
	}
	fightROM(t, out, d, clock)
}
