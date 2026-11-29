package main

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type duelFixture struct {
	t     *testing.T
	h     *duelHall
	arm   *armory
	clock time.Time
	gone  map[string]bool // their program no longer asks
}

func newDuelFixture(t *testing.T) *duelFixture {
	dir := t.TempDir()
	df := &duelFixture{t: t, arm: newArmory(dir), clock: time.Date(2026, 11, 28, 20, 0, 0, 0, time.Local), gone: map[string]bool{}}
	df.h = newDuelHall(dir, df.arm)
	df.h.now = func() time.Time { return df.clock }
	df.h.rng = rand.New(rand.NewSource(1))
	return df
}

func (df *duelFixture) pkt(name, addr string) []byte { return df.h.packet(name, addr) }

func (df *duelFixture) cmd(name, addr string, ch int) error {
	_, err := df.h.command(name+"@"+addr, name, ch)
	return err
}

// wait: the clock on; the players' programs ask all the while (but the gone)
func (df *duelFixture) wait(d time.Duration) {
	df.clock = df.clock.Add(d)
	for k, v := range df.h.vis {
		if !df.gone[k] {
			v.seen = df.clock
		}
	}
}

// lobbyID: the id of name in p's lobby (-1 none)
func lobbyID(p []byte, name string) int {
	for k := 0; k < duelShown; k++ {
		q := p[176+16*k:]
		if q[0]&1 != 0 && strings.TrimSpace(string(q[8:16])) == name {
			return int(q[1])
		}
	}
	return -1
}

// start: Alex challenges Bo, Bo accepts, the count runs out
func (df *duelFixture) start() {
	df.pkt("Alex", "1")
	p := df.pkt("Bo", "2")
	if id := lobbyID(df.pkt("Alex", "1"), "Bo"); id < 0 {
		df.t.Fatalf("Bo not in Alex's lobby")
	} else if err := df.cmd("Alex", "1", duelChallenge+id); err != nil {
		df.t.Fatal(err)
	}
	_ = p
	if err := df.cmd("Bo", "2", duelAccept); err != nil {
		df.t.Fatal(err)
	}
	df.wait(duelCountFor)
}

// The duel's rules (bsx_duel.go, SPEC.md 16.5 "The arena's duel").
func TestDuel(t *testing.T) {
	df := newDuelFixture(t)
	df.pkt("Alex", "1")
	p := df.pkt("Bo", "2")
	if string(p[:4]) != "NPD1" || len(p) != duelPacket || p[4] != 0 || lobbyID(p, "Alex") < 0 {
		t.Fatalf("the lobby: % x", p[:8])
	}
	// a challenge: the other sees it, may decline; again, accepted: the count
	id := lobbyID(df.pkt("Alex", "1"), "Bo")
	if err := df.cmd("Alex", "1", duelChallenge+id); err != nil {
		t.Fatal(err)
	}
	if p := df.pkt("Bo", "2"); p[4] != 2 || !strings.Contains(pktLine(p), "Alex challenges you") {
		t.Errorf("challenged: state %d %q", p[4], pktLine(p))
	}
	if p := df.pkt("Alex", "1"); p[4] != 1 || p[176+16*0]&8 == 0 {
		t.Errorf("my challenge out: state %d", p[4])
	}
	df.cmd("Bo", "2", duelDecline)
	if p := df.pkt("Alex", "1"); p[4] != 0 {
		t.Errorf("declined: state %d", p[4])
	}
	df.cmd("Alex", "1", duelChallenge+id)
	if err := df.cmd("Bo", "2", duelAccept); err != nil {
		t.Fatal(err)
	}
	if p := df.pkt("Alex", "1"); p[4] != 3 || p[5] != 3 || binary.LittleEndian.Uint16(p[331:]) == 0 {
		t.Errorf("the count: state %d, %d s, id %d", p[4], p[5], binary.LittleEndian.Uint16(p[331:]))
	}
	firstID := binary.LittleEndian.Uint16(df.pkt("Alex", "1")[331:])
	if err := df.cmd("Alex", "1", duelCmd+duelAttack); err == nil {
		t.Error("a command in the count")
	}
	df.wait(duelCountFor)
	p = df.pkt("Alex", "1")
	if p[4] != 4 || p[16] != 1 || p[48] != 1 || p[16+10] == 255 {
		t.Fatalf("the duel: state %d, bar %d", p[4], p[16+10])
	}
	if err := df.cmd("Alex", "1", duelCmd+duelAttack); err == nil {
		t.Error("a command before the bar is full")
	}
	df.wait(4 * time.Second)
	if p := df.pkt("Alex", "1"); p[16+10] != 255 || p[48+10] != 255 {
		t.Errorf("full bars: %d, %d", p[16+10], p[48+10])
	}
	// a spell: its caster sees which, the other only that one comes
	if err := df.cmd("Alex", "1", duelCmd+duelFire); err != nil {
		t.Fatal(err)
	}
	pa, pb := df.pkt("Alex", "1"), df.pkt("Bo", "2")
	if pa[16+11]&dsCasting == 0 || pa[16+13] != duelFire || pb[48+11]&dsCasting == 0 || pb[48+13] != 255 {
		t.Errorf("the cast: mine % x, the other's view % x", pa[16+10:16+14], pb[48+10:48+14])
	}
	if strings.Contains(string(pb), "Fire") { // nothing in Bo's packet names it
		t.Fatal("the spell's name in the other's packet before it lands")
	}
	// Bo reflects it: it lands on Alex
	if err := df.cmd("Bo", "2", duelCmd+duelReflect); err != nil {
		t.Fatal(err)
	}
	hpA := binary.LittleEndian.Uint16(df.pkt("Alex", "1")[18:])
	df.wait(duelCastTime)
	pa = df.pkt("Alex", "1")
	d := pa[80+16*1:] // (the second deed: Reflect was the first)
	if d[3] != dkFire || d[4] != 0 || d[5]&dfReflected == 0 || binary.LittleEndian.Uint16(pa[18:]) >= hpA {
		t.Errorf("reflected: kind %d target %d flags %d, HP %d (was %d)", d[3], d[4], d[5], binary.LittleEndian.Uint16(pa[18:]), hpA)
	}
	// Protect halves a blow, Shell a spell
	df.wait(5 * time.Second)
	df.cmd("Bo", "2", duelCmd+duelProtect)
	df.cmd("Alex", "1", duelCmd+duelAttack)
	df.wait(duelSwing)
	pa = df.pkt("Alex", "1")
	if last := duelLast(pa); last[3] != dkAttack || last[5]&dfHalved == 0 {
		t.Errorf("Protect: kind %d flags %d", last[3], last[5])
	}
	df.wait(5 * time.Second)
	df.cmd("Bo", "2", duelCmd+duelShell)
	df.cmd("Alex", "1", duelCmd+duelIce)
	df.wait(duelCastTime)
	if last := duelLast(df.pkt("Alex", "1")); last[3] != dkIce || last[5]&dfHalved == 0 || last[4] != 1 {
		t.Errorf("Shell: kind %d flags %d target %d", last[3], last[5], last[4])
	}
	// a KO: over, Elo, shards
	m := df.h.vis["Bo@2"].match
	m.side[1].HP = 1
	df.wait(5 * time.Second)
	sh := df.arm.peekShards("Alex")
	df.cmd("Alex", "1", duelCmd+duelAttack)
	df.wait(duelSwing)
	pa, pb = df.pkt("Alex", "1"), df.pkt("Bo", "2")
	if pa[4] != 5 || pa[8] != 1 || pb[8] != 2 || int8(pa[9]) != 16 || int8(pb[9]) != -16 ||
		binary.LittleEndian.Uint16(pa[10:]) != 1016 || binary.LittleEndian.Uint16(pa[12:]) == 0 || df.arm.peekShards("Alex") <= sh {
		t.Errorf("over: state %d, %d/%d, Elo %d/%d, rating %d, shards %d", pa[4], pa[8], pb[8], int8(pa[9]), int8(pb[9]), binary.LittleEndian.Uint16(pa[10:]), binary.LittleEndian.Uint16(pa[12:]))
	}
	if r := df.h.ranking(); len(r) != 2 || r[0].Name != "Alex" || r[0].Wins != 1 || r[1].Losses != 1 {
		t.Errorf("the ranking: %+v", r)
	}
	df.cmd("Alex", "1", duelDone)
	if p := df.pkt("Alex", "1"); p[4] != 0 {
		t.Errorf("the lobby again: state %d", p[4])
	}
	// the one who leaves loses; the time limit
	df.cmd("Bo", "2", duelDone)
	df.start()
	df.gone["Bo@2"] = true // Alex there, Bo gone
	df.wait(duelSeenFor + time.Second)
	delete(df.gone, "Bo@2")
	if p := df.pkt("Alex", "1"); p[4] != 5 || p[8] != 1 {
		t.Errorf("Bo gone: state %d result %d", p[4], p[8])
	}
	kos := 0
	for _, d := range df.h.vis["Alex@1"].match.deeds {
		if d.Kind == dkKO {
			kos++
		}
	}
	if kos != 1 {
		t.Errorf("Bo gone: %d KOs (one)", kos)
	}
	df.cmd("Alex", "1", duelDone)
	df.start()
	if p := df.pkt("Alex", "1"); binary.LittleEndian.Uint16(p[331:]) == firstID || binary.LittleEndian.Uint16(p[331:]) == 0 || binary.LittleEndian.Uint16(p[6:]) != 0 {
		t.Errorf("a new duel: id %d (the first %d), deeds from %d", binary.LittleEndian.Uint16(p[331:]), firstID, binary.LittleEndian.Uint16(p[6:]))
	}
	df.h.vis["Alex@1"].match.side[1].HP-- // (Bo a little hurt)
	for k := 0; k < 70; k++ {
		df.wait(duelLimit / 60)
		df.pkt("Alex", "1")
		df.pkt("Bo", "2")
	}
	if p := df.pkt("Alex", "1"); p[4] != 5 || p[8] != 1 {
		t.Errorf("the time's up: state %d result %d", p[4], p[8])
	}
}

func duelLast(p []byte) []byte {
	best, at := -1, 0
	for k := 0; k < 6; k++ {
		if s := int(binary.LittleEndian.Uint16(p[80+16*k:])); s > best {
			best, at = s, k
		}
	}
	return p[80+16*at:]
}

// duelBot: a simulated player: when its bar is full, after a moment in the
// menus (0.3-1.2 s), it acts: Cure or a Potion when low, a defence now and
// then against the other's cast or blow (Reflect, Shell or Guard), a spell
// when its magic is the better, else a blow.
func duelBot(h *duelHall, m *duelMatch, i int, now time.Time, rng *rand.Rand, think map[int]time.Time) {
	d, o := m.side[i], m.side[1-i]
	if d.cast >= 0 || now.Before(d.Ready) {
		delete(think, i)
		return
	}
	at, ok := think[i]
	if !ok {
		think[i] = now.Add(time.Duration(300+rng.Intn(900)) * time.Millisecond)
		return
	}
	if now.Before(at) {
		return
	}
	delete(think, i)
	cmd := duelAttack
	switch {
	case d.HP < d.st.HP*35/100 && d.MP >= duelCost(duelCure, d.st.Level):
		cmd = duelCure
	case d.HP < d.st.HP*35/100 && d.potions > 0:
		cmd = duelPotion
	case o.cast > duelAttack && rng.Intn(3) == 0 && d.MP >= duelCost(duelReflect, d.st.Level):
		cmd = duelReflect
	case o.cast > duelAttack && rng.Intn(4) == 0 && d.MP >= duelCost(duelShell, d.st.Level):
		cmd = duelShell
	case o.cast == duelAttack && rng.Intn(3) == 0:
		cmd = duelGuard
	case lastKind(m, 1-i) == dkAttack && !now.Before(d.protect) && rng.Intn(3) == 0 && d.MP >= duelCost(duelProtect, d.st.Level):
		cmd = duelProtect
	case lastKind(m, 1-i) >= dkFire && lastKind(m, 1-i) <= dkBolt && !now.Before(d.shell) && rng.Intn(3) == 0 && d.MP >= duelCost(duelShell, d.st.Level):
		cmd = duelShell
	case d.MP < duelCost(duelFire, d.st.Level) && d.tonics > 0 && rng.Intn(2) == 0:
		cmd = duelTonic
	case d.MP >= duelCost(duelFire, d.st.Level) && magicDamage(d.st.Level, d.st.Mag, spellPower(d.st.Level))*spellScale(d.st.Level)*defFactor(o.st.MDef) > physDamage(d.st.Level, d.st.Str, d.st.WP)*duelScale(d.st.Level)*defFactor(o.st.Def):
		cmd = duelFire + rng.Intn(2) // (Fire or Ice: the default four's, ROADMAP E7)
	}
	h.act(m, i, cmd, now)
}

// The duel's pace and fairness: simulated duels between every pair of heroes
// on levels 5, 20 and 50, their gear the free one that suits them (Cael and
// Brann the sword and leather, Veyra and Astra the staff and tunic): about one to three
// minutes, and no hero far ahead (each one's wins 30-70 % against the
// others). NP_DUEL_SIM=1 shows the numbers.
func TestDuelPace(t *testing.T) {
	runs := 10
	if os.Getenv("NP_DUEL_SIM") != "" {
		runs = 20
	}
	for _, level := range []int{5, 20, 50} {
		wins, games := [4]int{}, [4]int{}
		var total time.Duration
		n := 0
		for a := 0; a < 4; a++ {
			for b := 0; b < 4; b++ {
				if a == b {
					continue
				}
				for k := 0; k < runs; k++ {
					df := newDuelFixture(t)
					df.h.rng = rand.New(rand.NewSource(int64(1000*level + 100*a + 10*b + k)))
					for _, p := range []struct {
						n string
						h int
					}{{"Alex", a}, {"Bo", b}} {
						df.arm.setLevel(p.n, level)
						df.arm.mu.Lock()
						r := df.arm.record(p.n)
						r.Hero = p.h
						if p.h == 1 || p.h == 3 { // the casters with the free staff and tunic (a Mage)
							r.Gear = [slotCount]string{"staff", "tunic", "trinket"}
						}
						df.arm.mu.Unlock()
					}
					df.start()
					m := df.h.vis["Alex@1"].match
					rng := rand.New(rand.NewSource(int64(k + 7*a + 13*b + level)))
					think := map[int]time.Time{}
					for !m.over {
						df.wait(100 * time.Millisecond)
						df.h.mu.Lock()
						df.h.step(m, df.clock)
						if !m.over {
							duelBot(df.h, m, 0, df.clock, rng, think)
							duelBot(df.h, m, 1, df.clock, rng, think)
						}
						df.h.mu.Unlock()
					}
					total += m.ended.Sub(m.start)
					n++
					games[a]++
					games[b]++
					switch m.winner {
					case 0:
						wins[a]++
					case 1:
						wins[b]++
					}
				}
			}
		}
		avg := total / time.Duration(n)
		line := fmt.Sprintf("level %d: %v a duel; wins Cael %d/%d, Veyra %d/%d, Brann %d/%d, Astra %d/%d", level, avg.Round(time.Second),
			wins[0], games[0], wins[1], games[1], wins[2], games[2], wins[3], games[3])
		if os.Getenv("NP_DUEL_SIM") != "" {
			t.Log(line)
		}
		if avg < 45*time.Second || avg > 3*time.Minute {
			t.Error("the pace: " + line)
		}
		for h := 0; h < 4; h++ {
			if r := float64(wins[h]) / float64(games[h]); r < 0.3 || r > 0.7 {
				t.Errorf("hero %d wins %.0f %%: %s", h, 100*r, line)
			}
		}
	}
}

func (a *armory) peekShards(name string) int {
	r, _ := a.peek(name)
	return r.Shards
}

// lastKind: what side i did last (dkNone: nothing yet)
func lastKind(m *duelMatch, i int) int {
	for k := len(m.deeds) - 1; k >= 0; k-- {
		if m.deeds[k].Who == i && m.deeds[k].Kind != dkKO {
			return m.deeds[k].Kind
		}
	}
	return dkNone
}

// The duels' ids: one more each duel, kept across a restart (a program that
// missed the lobby in between never takes the next duel for the last).
func TestDuelIDs(t *testing.T) {
	df := newDuelFixture(t)
	df.start()
	first := df.h.vis["Alex@1"].match.id
	again := newDuelHall(df.h.dir, df.arm)
	if again.Matches != df.h.Matches || again.Matches == 0 {
		t.Fatalf("after a restart: %d, was %d", again.Matches, df.h.Matches)
	}
	again.now = df.h.now
	df.h = again
	df.cmd("Alex", "1", duelDone)
	df.cmd("Bo", "2", duelDone)
	df.start()
	if id := df.h.vis["Alex@1"].match.id; id == first || id != first%65535+1 {
		t.Errorf("the next duel's id %d after %d", id, first)
	}
}

// TestArenaScene: the arena's duels on its own battlefield, the cave,
// whatever the boss's is (the user 2026-11-28: "den vill jag ha i pvp").
func TestArenaScene(t *testing.T) {
	dir := t.TempDir()
	b := newBoss(dir)
	arm := newArmory(dir)
	h := newDuelHall(dir, arm)
	cave := artFile("scene_cave.bin")
	if h2, ok := sceneParse(cave); !ok || h2.tiles > sceneTilesMax {
		t.Fatalf("the cave's part: %+v %v", h2, ok)
	}
	for _, kind := range []string{"", "space"} {
		if err := b.setSceneKind(kind); err != nil {
			t.Fatal(err)
		}
		l := h.list(b)
		if len(l) == 0 || l[0].View == nil || l[0].View.Battle == nil || !l[0].View.Battle.Duel || string(l[0].View.Battle.Scene) != string(cave) {
			t.Errorf("the boss's battlefield %q: the arena's is not the cave", kind)
		}
	}
}

// TestDuelArrive: a player whose MiSTer fetches the arena's parts (with their
// name, as Main does now) is in the lobby at once: the others see them while
// their program still loads (the user 2026-11-29: "det kan ta en stund innan
// man ser varandra i den lobbyn"). Without asking for the arena's packet they
// stay duelEnterFor, then go; asking keeps them. A part without a name, or
// another program's, counts no one in. With members required a part without
// a name or ticket is refused (as before; Main sends them now).
func TestDuelArrive(t *testing.T) {
	dir := t.TempDir()
	arm := newArmory(dir)
	h := newDuelHall(dir, arm)
	clock := time.Date(2026, 11, 29, 2, 0, 0, 0, time.Local)
	h.now = func() time.Time { return clock }
	fast := newFastStore()
	base := func(d *battleDoc) uint16 {
		parts, size := battleFile(d, clock, fast)
		full := make([]byte, size)
		for _, p := range parts {
			copy(full[p.Off:], p.Data)
		}
		return binary.LittleEndian.Uint16(full[battleDocOff+4:])
	}
	arena, fight := base(&battleDoc{Name: "Arena", Duel: true}), base(&battleDoc{Name: "Fight"})
	if arena == fight || arena == 0 || fight == 0 {
		t.Fatalf("the arena's parts %x, the fight's %x", arena, fight)
	}
	var mem *members
	ch := func(lci uint16, name string) int {
		w := httptest.NewRecorder()
		q := fmt.Sprintf("/bsx/ch?lci=%d", lci)
		if name != "" {
			q += "&name=" + name
		}
		r := httptest.NewRequest("GET", q, nil)
		r.RemoteAddr = "10.9.8.7:5000"
		bsxChannelHandler(bsxConfig{On: true, Duel: h, Fast: fast, Members: mem}, func(http.ResponseWriter, *http.Request) bool { return true })(w, r)
		return w.Code
	}
	lobby := func() []string { // the names in Bo's lobby (Bo asks all the while)
		p := h.packet("Bo", "10.1.1.1")
		var out []string
		for k := 0; k < duelShown; k++ {
			if r := p[176+16*k:]; r[0]&1 != 0 {
				out = append(out, strings.TrimSpace(string(r[8:16])))
			}
		}
		return out
	}
	if ch(fight, "Ann") != 200 || ch(arena+2, "") != 200 || len(lobby()) != 0 {
		t.Fatalf("counted in from another program's part or without a name: %v", lobby())
	}
	if ch(arena, "Ann") != 200 || fmt.Sprint(lobby()) != "[Ann]" {
		t.Fatalf("the arena's first part: not in the lobby at once: %v", lobby())
	}
	clock = clock.Add(duelEnterFor - time.Second) // loading, no packet asked
	if fmt.Sprint(lobby()) != "[Ann]" {
		t.Errorf("gone while loading: %v", lobby())
	}
	clock = clock.Add(2 * time.Second)
	if len(lobby()) != 0 {
		t.Errorf("still there after %v without asking: %v", duelEnterFor, lobby())
	}
	ch(arena+1, "Ann") // in again, then asking: kept
	for i := 0; i < 20; i++ {
		clock = clock.Add(2 * time.Second)
		h.packet("Ann", "10.9.8.7")
	}
	if fmt.Sprint(lobby()) != "[Ann]" {
		t.Errorf("asking: gone %v", lobby())
	}
	h.mu.Lock()
	n := len(h.vis)
	h.mu.Unlock()
	if n != 2 {
		t.Errorf("visitors %d: the part's and the packet's are not one", n)
	}
	mem = newMembers(t.TempDir(), "required")
	if c := ch(arena, ""); c != http.StatusForbidden {
		t.Errorf("members required, a part without a name: %d", c)
	}
}
