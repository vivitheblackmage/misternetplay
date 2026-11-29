package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestZZLate (LATE_OUT=dir): the program opened before its boss came, for
// tools/bsx_mesen (the fight's channel). Mesen opens the armory while no boss
// is in town (q0-q1, the program has the drawn seraph); the Abyssal Maw comes
// (q2) and Mesen goes in (q3): the program fetches its look from the
// packet's channel and shows it. It falls (q5); Mesen leaves to the armory
// (q6); a new boss, the seraph, comes (q7) and Mesen goes in again (q8): the
// same run shows its boss, not the victory. The user 2026-11-28: "Bossen blir
// osynlig för en spelare av nån anledning när första joinar".
func TestZZLate(t *testing.T) {
	out := os.Getenv("LATE_OUT")
	if out == "" {
		t.Skip()
	}
	dir := t.TempDir()
	b := newBoss(dir)
	arm := newArmory(dir)
	b.arm = arm
	clock := time.Date(2026, 11, 28, 21, 0, 0, 0, time.Local)
	b.now = func() time.Time { return clock }
	fast := newFastStore()
	x := newBattle(b, arm)
	x.now = b.now
	x.fast = fast
	n := 0
	pkt := func(what string) {
		x.packet("Bo", "2")
		os.WriteFile(fmt.Sprintf("%s/q%d.bin", out, n), x.packet("Mesen", "1"), 0o644)
		t.Logf("q%d: %s", n, what)
		n++
	}
	// the armory with no boss in town: the program the building gives then
	l := b.program()
	if l.View == nil || l.View.Battle == nil || l.View.Battle.Boss != nil {
		t.Fatalf("the armory's program: %+v", l)
	}
	parts, _ := battleFile(l.View.Battle, clock, fast)
	img := make([]byte, 0x8000)
	for _, p := range parts {
		copy(img[p.Off:], p.Data)
	}
	os.WriteFile(out+"/fight3.sfc", img, 0o644)
	pkt("the armory, no boss")
	pkt("the armory, no boss")
	b.set("The Abyssal Maw", 600, clock, 1, nil, "abyssal")
	b.setMech("abyssal")
	x.command("Bo@2", "Bo", battleEnter)
	pkt("the Abyssal Maw is here; Mesen in the armory")
	x.command("Mesen@1", "Mesen", battleEnter)
	pkt("Mesen in the fight: its look fetched")
	clock = clock.Add(3 * time.Second)
	pkt("the fight")
	e, _, _ := b.snapshot()
	b.damage("Server", e.Left)
	clock = clock.Add(time.Second)
	pkt("it falls")
	x.command("Mesen@1", "Mesen", battleLeave)
	clock = clock.Add(2 * time.Second)
	pkt("Mesen back in the armory")
	clock = clock.Add(time.Minute)
	b.set("Seraph Vorn the Fallen", 600, clock, 1, nil, "seraph")
	b.setMech("seraph")
	x.command("Bo@2", "Bo", battleEnter)
	pkt("the seraph is here")
	x.command("Mesen@1", "Mesen", battleEnter)
	pkt("Mesen in its fight: the boss, not the victory")
	clock = clock.Add(3 * time.Second)
	pkt("the second fight")
	// every channel the store holds as the rig's part files
	fast.mu.Lock()
	for ch, g := range fast.byLCI {
		os.WriteFile(fmt.Sprintf("%s/part_%04x.bin", out, ch), g.block(int(ch-g.base)), 0o644)
	}
	fast.mu.Unlock()
	t.Logf("the document's boss %04x", binary.LittleEndian.Uint16(img[battleDocOff+10:]))
}
