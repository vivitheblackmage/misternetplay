package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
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

// one deed of a packet, in that player's places
type pktDeed struct {
	seq, who, kind, targets, flags, amount int
	name                                   string
}

func deeds(p []byte) []pktDeed {
	var out []pktDeed
	for i := 0; i < battleActs; i++ {
		q := p[152+i*20:]
		if binary.LittleEndian.Uint16(q) == 0 {
			continue
		}
		out = append(out, pktDeed{int(binary.LittleEndian.Uint16(q)), int(q[2]), int(q[3]), int(q[4]), int(q[5]),
			int(binary.LittleEndian.Uint16(q[6:])), strings.TrimSpace(string(q[8:20]))})
	}
	return out
}

func lastDeed(p []byte) pktDeed {
	d := deeds(p)
	if len(d) == 0 {
		return pktDeed{}
	}
	return d[len(d)-1]
}

func hasDeed(p []byte, kind int) bool {
	for _, d := range deeds(p) {
		if d.kind == kind {
			return true
		}
	}
	return false
}

func partyName(p []byte, slot int) string {
	return strings.TrimSpace(string(p[56+slot*24+14 : 56+slot*24+24]))
}

// wearBolt: Fire, Ice, Bolt and Cure worn (the default has Life for Bolt;
// ROADMAP E7).
func wearBolt(a *armory, names ...string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, n := range names {
		a.record(n).Spells = []string{"fire", "ice", "bolt", "cure"}
	}
}

func pktLine(p []byte) string { return strings.TrimSpace(string(p[272:320])) }

// fightFixture: a boss, its fight, a clock.
type fightFixture struct {
	t     *testing.T
	b     *boss
	arm   *armory
	x     *battle
	clock time.Time
}

func newFight(t *testing.T) *fightFixture {
	dir := t.TempDir()
	ff := &fightFixture{t: t, b: newBoss(dir), arm: newArmory(dir), clock: time.Date(2026, 11, 22, 21, 0, 0, 0, time.Local)}
	ff.b.arm = ff.arm
	ff.b.now = func() time.Time { return ff.clock }
	ff.x = newBattle(ff.b, ff.arm)
	ff.x.now = ff.b.now
	return ff
}

// join: a player from the armory into the fight.
func (ff *fightFixture) join(name, addr string) *fighter {
	ff.x.packet(name, addr)
	if _, err := ff.x.command(name+"@"+addr, name, battleEnter); err != nil {
		ff.t.Fatalf("enter %s: %v", name, err)
	}
	return ff.x.f[name+"@"+addr]
}

// ready: the fighter's bar full, up, its MP back.
func (ff *fightFixture) ready(f *fighter) {
	f.Ready, f.KO, f.MP = ff.clock, time.Time{}, f.st.MP
	if f.HP <= 0 {
		f.HP = f.st.HP
	}
}

// The classic fight (the default, as it was): the armory first (the hint in
// the top line), each player first in their own party, the commands' numbers
// (Attack 10-16 or a critical, spells 20-30, twice on the admin's
// weakness), its secrets found by hitting, the boss's moves (Power up a
// warning, then Cataclysm), enraged below half (its second phase), knocked
// out and Life, items, Guard, Scope, commands over /bsx/vote, victory with
// each player's damage, place and shards.
func TestBattle(t *testing.T) {
	noTraits(t) // (the formulas: every hero alike)
	ff := newFight(t)
	x, b := ff.x, ff.b
	// no boss: the wardrobe (the armory, phase 1), the player's hero first,
	// their stats on the top line
	if p := x.packet("Alex", "1"); p[4] != 1 || !strings.HasPrefix(pktLine(p), "Hybrid HP ") || partyName(p, 0) != "Alex" || p[389] != levelStart {
		t.Fatalf("no boss: % x %q", p[:8], pktLine(p))
	}
	b.set("Mecha Kong", 4000, ff.clock, 1, nil)
	b.setFight(2, cmdFire)
	pa := x.packet("Alex", "1")
	if pa[4] != 2 || pa[5] != 0 || !strings.Contains(pktLine(pa), "guard when it gathers power") || pa[56+2] != 4 {
		t.Fatalf("the armory: % x %q state %d", pa[:8], pktLine(pa), pa[58])
	}
	if _, err := x.act("Alex@1", "Alex", cmdAttack, 7); err == nil {
		t.Error("acted from the armory")
	}
	alex, bo := ff.join("Alex", "1"), ff.join("Bo", "2")
	pa = x.packet("Alex", "1")
	pb := x.packet("Bo", "2")
	if pa[5] != 1 && pa[5] != 2 || pa[6] != 255 || strings.TrimSpace(string(pa[24:40])) != "MECHA KONG" ||
		partyName(pa, 0) != "Alex" || partyName(pa, 1) != "Bo" || partyName(pb, 0) != "Bo" || pa[21] != 1 || pa[22] != 2 ||
		strings.TrimSpace(string(pa[40:54])) != "Awake" {
		t.Fatalf("joined: % x %q %q / %q phase %d/%d %q", pa[:8], partyName(pa, 0), partyName(pa, 1), partyName(pb, 0), pa[21], pa[22], pa[40:54])
	}
	if alex.HP != 120 || alex.MP != 30 || binary.LittleEndian.Uint16(pa[56+6:]) != 120 || pa[389] != levelStart {
		t.Errorf("level 5's stats (a Hybrid): HP %d MP %d, level %d", alex.HP, alex.MP, pa[389])
	}
	// Attack on level 5: 13-15 (10 + 25 x 34 / 256 x 1.5 at 87.5-100 %; a
	// critical twice), the deed: who 0 (Alex in his own view), on the boss
	for i := 0; i < 30; i++ {
		ff.ready(alex)
		e0, _, _ := b.snapshot()
		if _, err := x.act("Alex@1", "Alex", cmdAttack, 7); err != nil {
			t.Fatal(err)
		}
		e, _, _ := b.snapshot()
		d := lastDeed(x.packet("Alex", "1"))
		took := e0.Left - e.Left
		// (two in the fight: the boss's HP takes a share of the hit, toughness)
		if d.kind != actAttack || d.who != 0 || d.targets != 0x80 || toPool(d.amount, 2) != took || d.amount < 13 || d.amount > 15 && (d.flags&flagCrit == 0 || d.amount > 30) {
			t.Fatalf("attack: %+v took %d", d, took)
		}
	}
	if pb2 := x.packet("Bo", "2"); lastDeed(pb2).who != 1 {
		t.Errorf("Bo sees Alex at place 1: %+v", lastDeed(pb2))
	}
	if _, err := x.act("Alex@1", "Alex", cmdAttack, 7); err == nil {
		t.Error("twice without a full bar")
	}
	// Bo: Fire on a boss weak to fire: twice (4 x 5.5 + 5 x 11 x 5.5 / 32 =
	// 31.5 at 87.5-100 %: 55-63), the weak flag, the secret found and told
	ff.ready(bo)
	e0, _, _ := b.snapshot()
	x.act("Bo@2", "Bo", cmdFire, 7)
	e, _, _ := b.snapshot()
	pa = x.packet("Alex", "1")
	d := lastDeed(pa)
	if d.kind != actFire || d.flags&flagWeak == 0 || d.amount < 54 || d.amount > 63 || e0.Left-e.Left != toPool(d.amount, 2) || bo.MP != bo.st.MP-8 {
		t.Errorf("fire: %+v took %d", d, e0.Left-e.Left)
	}
	if !b.found("0:weak:fire") || !strings.Contains(pktLine(pa), "Bo: WEAK TO FIRE") || !strings.Contains(string(pa[320:376]), "WEAK TO FIRE") {
		t.Errorf("the secret: %q %q", pktLine(pa), pa[320:376])
	}
	ff.arm.mu.Lock()
	if ff.arm.record("Bo").Found != 1 {
		t.Error("Bo's find not counted")
	}
	ff.arm.mu.Unlock()
	// the boss: its first move 5 s after the fight began, then every 6.5 s
	// (two in the fight: 5 s times 1.3); Power up (a warning that cannot be
	// broken), then Cataclysm on all
	ff.clock = ff.clock.Add(5500 * time.Millisecond)
	x.packet("Alex", "1")
	x.packet("Bo", "2")
	if alex.HP == alex.st.HP && bo.HP == bo.st.HP {
		t.Error("the boss did nothing")
	}
	var kinds []int
	for i := 0; i < 40; i++ {
		ff.clock = ff.clock.Add(5 * time.Second)
		alex.HP, bo.HP = alex.st.HP, bo.st.HP
		pa = x.packet("Alex", "1")
		x.packet("Bo", "2")
		kinds = append(kinds, lastDeed(pa).kind)
		if lastDeed(pa).kind == actCharge {
			if pa[7]&2 == 0 || !strings.Contains(pktLine(pa), "gathers power") || strings.Contains(pktLine(pa), "Break") {
				t.Errorf("charging: % x %q", pa[7], pktLine(pa))
			}
		}
	}
	found := false
	for i, k := range kinds {
		if k == actCharge && i+1 < len(kinds) && kinds[i+1] == actBossAll {
			found = true
		}
	}
	if !found {
		t.Errorf("no Cataclysm after gathering power: %v", kinds)
	}
	// its second phase below half: "Enraged", every 4 s
	e, _, _ = b.snapshot()
	b.damage("Server", e.Left-1900)
	pa = x.packet("Alex", "1")
	if pa[21] != 2 || !hasDeed(pa, actEnrage) || strings.TrimSpace(string(pa[40:54])) != "Enraged" {
		t.Errorf("enraged: phase %d %q", pa[21], pa[40:54])
	}
	// knocked out, and Life from Bo on Alex (Alex is place 1 in Bo's view)
	ff.clock = ff.clock.Add(battleSay) // (after the phase's line)
	alex.HP, alex.KO = 0, ff.clock
	pa = x.packet("Alex", "1")
	if pa[5] != 3 || pa[58] != 2 || !strings.HasPrefix(pktLine(pa), "Knocked out") {
		t.Errorf("KO: %d %d %q", pa[5], pa[58], pktLine(pa))
	}
	if _, err := x.act("Alex@1", "Alex", cmdAttack, 7); err == nil {
		t.Error("acted knocked out")
	}
	ff.ready(bo)
	bo.HP = bo.st.HP
	x.packet("Bo", "2")                                                                                 // the view Bo targets from
	if what, err := x.act("Bo@2", "Bo", cmdLife, 1); err != nil || !alex.KO.IsZero() || alex.HP != 40 { // (a third of 120)
		t.Fatalf("Life: %q %v HP %d", what, err, alex.HP)
	}
	if d := lastDeed(x.packet("Alex", "1")); d.kind != actLife || d.targets != 1 || d.who != 1 {
		t.Errorf("Alex sees Life on himself (place 0) from Bo (place 1): %+v", d)
	}
	// Cure from Bo on Alex (it ends poison), Potion, Tonic, Guard, Scope
	ff.ready(bo)
	x.inflict(alex, "poison", ff.clock)
	x.packet("Bo", "2")
	x.act("Bo@2", "Bo", cmdCure, 1)
	if alex.HP < 40+47 || !alex.poison.IsZero() { // (4 x 9.5 + 5 x 11 x 9.5 / 32 at 87.5 % at least)
		t.Errorf("Cure: HP %d poison %v", alex.HP, alex.poison)
	}
	ff.ready(alex)
	alex.HP = 20
	x.act("Alex@1", "Alex", cmdPotion, 0)
	if alex.HP != 80 || alex.Potions != 2 { // (half of 120)
		t.Errorf("potion: %d %d", alex.HP, alex.Potions)
	}
	ff.ready(alex)
	alex.MP = 0
	x.act("Alex@1", "Alex", cmdDrop, 7)
	if alex.MP != 15 || alex.Drops != 1 { // (half of 30)
		t.Errorf("tonic: %d %d", alex.MP, alex.Drops)
	}
	ff.ready(alex)
	x.act("Alex@1", "Alex", cmdGuard, 7)
	if !alex.Guard {
		t.Error("guard")
	}
	ff.ready(alex)
	if _, err := x.act("Alex@1", "Alex", cmdScope, 7); err != nil || alex.Scopes != 0 {
		t.Errorf("scope: %v %d", err, alex.Scopes)
	}
	ff.ready(alex)
	if _, err := x.act("Alex@1", "Alex", cmdScope, 7); err == nil {
		t.Error("a second scope")
	}
	// commands over /bsx/vote: Cy into the fight, a callout, Attack twice (the second too soon)
	p2 := newPolls(t.TempDir())
	p2.battle, p2.now = x, b.now
	h := p2.voteHandler(func(http.ResponseWriter, *http.Request) bool { return true })
	vote := func(ch int) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/bsx/vote?ch="+strconv.Itoa(ch)+"&name=Cy", nil)
		r.RemoteAddr = "10.0.0.3:5"
		h(w, r)
		ff.clock = ff.clock.Add(1500 * time.Millisecond)
		return w.Code
	}
	x.packet("Cy", "10.0.0.3")
	for _, c := range []struct{ ch, code int }{{battleEnter, 200}, {battleCall + 2, 200}, {battleAct + cmdAttack*8 + 7, 200}, {battleAct + cmdAttack*8 + 7, 409}} {
		if got := vote(c.ch); got != c.code {
			t.Errorf("vote %x: %d, want %d", c.ch, got, c.code)
		}
	}
	ch := bsxChannelHandler(bsxConfig{On: true, Battle: x}, func(http.ResponseWriter, *http.Request) bool { return true })
	w := httptest.NewRecorder()
	ch(w, httptest.NewRequest("GET", "/bsx/ch?lci="+strconv.Itoa(battleChannel)+"&name=Cy", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "NPB4") || w.Body.Len() < battlePacket {
		t.Errorf("live channel %d %d", w.Code, w.Body.Len())
	}
	// victory: each player's damage, place and shards
	for i := 0; i < 400; i++ {
		ff.ready(alex)
		x.act("Alex@1", "Alex", cmdAttack, 7)
		if e, _, _ = b.snapshot(); e.Done != "" {
			break
		}
	}
	pa = x.packet("Alex", "1")
	if pa[4] != 3 || !strings.HasPrefix(pktLine(pa), "VICTORY!") || binary.LittleEndian.Uint32(pa[376:]) == 0 || pa[380] == 0 ||
		pa[381] < 2 || binary.LittleEndian.Uint16(pa[382:]) < 10 {
		t.Errorf("victory: % x %q dmg %d place %d of %d shards %d", pa[:8], pktLine(pa), binary.LittleEndian.Uint32(pa[376:]), pa[380], pa[381], binary.LittleEndian.Uint16(pa[382:]))
	}
	if !hasDeed(pa, actDefeat) {
		t.Error("no defeat deed")
	}
	ff.arm.mu.Lock()
	ra := ff.arm.record("Alex")
	if ra.Shards == 0 || ra.Wins != 1 || binary.LittleEndian.Uint16(pa[390:]) != uint16(ra.Shards) {
		t.Errorf("Alex's shards %d wins %d", ra.Shards, ra.Wins)
	}
	ff.arm.mu.Unlock()
	// the boss's list: its page and the fight; the program with its parts
	b.set("Seraph", 300, ff.clock, 1, nil)
	l := b.entry()
	if len(l) != 2 || l[1].View.Battle == nil || !bossFramesValid(l[1].View.Battle.Boss) || !picValid(l[0].View.Lead) {
		t.Fatalf("%+v", l)
	}
	fast := newFastStore()
	fast.now = b.now
	parts, size := battleFile(l[1].View.Battle, ff.clock, fast)
	img := parts[0].Data
	full := make([]byte, size)
	for _, p := range parts {
		copy(full[p.Off:], p.Data)
	}
	base := binary.LittleEndian.Uint16(full[battleDocOff+4:])
	if size != 0x8000 || string(full[battleDocOff:battleDocOff+4]) != "NPB3" || base < fastFirst || full[battleDocOff+6] != 7 ||
		len(parts) != 2 || len(img) < viewMinFirst+0x800 || parts[1].Off != battleDocOff || len(parts[1].Data) != 0x80 {
		t.Fatalf("file %d % x, %d parts", size, full[battleDocOff:battleDocOff+8], len(parts))
	}
	for i, m := range []string{"NPS1", "NPH1", "NPA1", "NPX1", "NPX1", "NPF1", "NPE1"} {
		if p := fast.get(base + uint16(i)); len(p) < 16 || string(p[:4]) != m || len(p) > 0x7FE0 && m != "NPA1" || len(p) > 0xFFE0 {
			t.Errorf("part %d: %d bytes", i, len(p))
		}
	}
	if string(fast.get(base+5)) != string(artFile("boss_seraph.bin")) {
		t.Error("not the seraph (no look given)")
	}
	if c := fast.get(base + 6); int(c[4]) != len(defaultGear)+spCount || strings.TrimSpace(string(c[16:26])) != "Iron Sword" {
		t.Errorf("the catalog: %d items, %q", c[4], c[16:26])
	}
	// the bosses drawn for it: two frames each, in BG1's tiles
	for _, a := range bossArts {
		b.set("Boss", 300, ff.clock, 1, nil, a.Key)
		f := b.entry()[1].View.Battle.Boss
		if !bossFramesValid(f) || f[4] != 2 {
			t.Errorf("%s: % x", a.Key, f[:8])
		}
		off := int(binary.LittleEndian.Uint16(f[6:]))
		if f[off+8] > bossFightPal || int(f[off+4])*8 > bossFightW || int(f[off+5])*8 > bossFightH {
			t.Errorf("%s: %dx%d tiles, %d palettes", a.Key, f[off+4], f[off+5], f[off+8])
		}
	}
	// a picture of its own: one frame, clear around it
	png := testPNG(t, 120, 90)
	if err := b.set("Pic", 300, ff.clock, 1, png, "seraph"); err != nil {
		t.Fatal(err)
	}
	if f := b.entry()[1].View.Battle.Boss; string(f) != string(artFile("boss_seraph.bin")) {
		t.Error("the look picked: not the seraph")
	}
	if err := b.set("Pic", 300, ff.clock, 1, png); err != nil {
		t.Fatal(err)
	}
	f := b.entry()[1].View.Battle.Boss
	if !bossFramesValid(f) || f[4] != 1 {
		t.Fatalf("its picture: % x", f[:8])
	}
	pic := f[16:]
	empty := 0
	for i := 0; i < int(pic[4])*int(pic[5]); i++ {
		if binary.LittleEndian.Uint16(pic[picHead+int(pic[8])*32+i*2:]) == 0 {
			empty++
		}
	}
	if pic[8] > bossFightPal || int(pic[4])*8 > bossFightW || int(pic[5])*8 > bossFightH || empty == 0 {
		t.Errorf("its picture: %dx%d tiles, %d palettes, %d empty", pic[4], pic[5], pic[8], empty)
	}
	// a new boss: a new fight
	x.packet("Bo", "2")
	if len(x.f) != 1 || x.f["Bo@2"].In {
		t.Errorf("a new fight: %d fighters", len(x.f))
	}
}

// The admin page: a boss sent with a look, the look changed while its fight
// goes on (its HP and its fight kept).
func TestAdminBossLook(t *testing.T) {
	dir := t.TempDir()
	lib := &library{dir: filepath.Join(dir, "roms"), cache: map[string]romInfo{}}
	bsx := bsxConfig{On: true, Dir: filepath.Join(dir, "bsx"), Rooms: func() []roomInfo { return nil }}
	os.MkdirAll(bsx.Dir, 0o755)
	bsx.Boss = newBoss(bsx.Dir)
	a := newAdmin("s3cret", "lan", bsx, lib)
	f := &adminFixture{t: t, a: a, h: lib.serve("k", "", true, nil, bsx, a), dir: dir}
	f.login()
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `<option value="abyssal">Abyssal Throne`) {
		t.Fatal("no looks on the page")
	}
	w := f.form("/admin/boss/set", url.Values{"csrf": {f.csrf}, "name": {"Vorn"}, "hp": {"300"}, "minutes": {"0"}, "hours": {"2"}, "art": {"abyssal"}, "power": {"2"}, "weak": {"0"}}, "")
	if ok, msg := redirectMsg(w); ok == "" {
		t.Fatalf("set: %q", msg)
	}
	b := bsx.Boss
	b.damage("Server", 40)
	if e, _, _ := b.snapshot(); e.Art != "abyssal" || string(b.frames(e)) != string(artFile("boss_abyssal.bin")) {
		t.Fatalf("look %q", e.Art)
	}
	page = f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `<option value="abyssal" selected>`) {
		t.Error("the look now not picked on the page")
	}
	rev := b.Ev.Rev
	w = f.form("/admin/boss/fight", url.Values{"csrf": {f.csrf}, "look": {"seraph"}, "power": {"3"}, "weak": {"1"}}, "")
	if ok, msg := redirectMsg(w); ok == "" {
		t.Fatalf("fight: %q", msg)
	}
	e, _, _ := b.snapshot()
	if e.Art != "seraph" || e.Rev != rev || e.Left != 260 || e.Power != 3 || e.Weak != 1 {
		t.Errorf("after: %+v", e)
	}
	if _, msg := redirectMsg(f.form("/admin/boss/fight", url.Values{"csrf": {f.csrf}, "look": {"nobody"}, "power": {"2"}}, "")); msg == "" {
		t.Error("an unknown look taken")
	}
}

// testPNG: a w x h PNG, a disc of colours on a clear background.
func testPNG(t *testing.T, w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := x-w/2, y-h/2
			if dx*dx*h*h+dy*dy*w*w < w*w*h*h/4 {
				img.Set(x, y, color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), 160, 255})
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// The presets' mechanics: each is valid; Seraph Vorn absorbs fire (it heals),
// its charge is broken by damage (it staggers and loses its move), its
// second phase's barrier stops magic until blows break it, silence stops
// spells, its mark doubles a blow unless guarded, its trigger at 15 % comes
// once and brings everyone to 1 HP; the Abyssal Throne's coils: one shields
// the core from blows, one heals it, both broken by their own weaknesses;
// blind makes blows miss; the Warden's dispel and counters; secrets by scope.
func TestBossMechanics(t *testing.T) {
	for _, k := range bossPresetOrder {
		if d := bossPreset(k.Key); d == nil || d.prepare() != nil {
			t.Fatalf("%s: %v", k.Key, d.prepare())
		}
	}
	if _, err := parseBossDef(`{"key":"x","hint":"h","atk":20,"mag":20,"phases":[{"at":100,"name":"A","speed":5,"power":100,"moves":[{"name":"Hit","kind":"strike","power":100,"weight":1}]}]}`); err != nil {
		t.Errorf("a small one: %v", err)
	}
	for _, bad := range []string{`{}`, `{"atk":20,"mag":20,"phases":[{"at":90,"name":"A","speed":5,"power":100,"moves":[{"name":"H","kind":"strike","weight":1}]}]}`,
		`{"atk":20,"mag":20,"phases":[{"at":100,"name":"A","speed":5,"power":100,"moves":[{"name":"H","kind":"hug","weight":1}]}]}`,
		`{"atk":20,"mag":20,"phases":[{"at":100,"name":"A","speed":5,"power":100,"aff":{"fire":"loves"},"moves":[{"name":"H","kind":"strike","weight":1}]}]}`} {
		if _, err := parseBossDef(bad); err == nil {
			t.Errorf("taken: %s", bad)
		}
	}
	ff := newFight(t)
	x, b := ff.x, ff.b
	b.set("Seraph Vorn", 6000, ff.clock, 2, nil, "seraph")
	if err := b.setMech("seraph"); err != nil {
		t.Fatal(err)
	}
	wearBolt(ff.arm, "Alex", "Bo")
	alex, bo := ff.join("Alex", "1"), ff.join("Bo", "2")
	d := b.defOf(func() *bossEvent { e, _, _ := b.snapshot(); return e }())
	force := func(name string) {
		e, _, _ := b.snapshot()
		p := &d.Phases[x.phase]
		x.bossDo(e, d, p, x.up(ff.clock), ff.clock, p.move(name))
	}
	left := func() int { e, _, _ := b.snapshot(); return e.Left }
	// fire is absorbed: the boss heals
	b.damage("Server", 500)
	l0 := left()
	ff.ready(bo)
	x.act("Bo@2", "Bo", cmdFire, 7)
	if dd := lastDeed(x.packet("Bo", "2")); left() <= l0 || dd.flags&flagAbsorb == 0 || !b.found("0:absorb:fire") {
		t.Errorf("absorb: %d -> %d %+v", l0, left(), dd)
	}
	// a charge broken: it staggers, its next move lost
	force("Gather Light")
	if x.charge == "" || x.chargeTo != 80*3/4 {
		t.Fatalf("charge: %q %d", x.charge, x.chargeTo)
	}
	for i := 0; i < 10 && x.charge != ""; i++ {
		ff.ready(alex)
		x.act("Alex@1", "Alex", cmdIce, 7)
	}
	pa := x.packet("Alex", "1")
	if x.charge != "" || !x.stagger || !hasDeed(pa, actStagger) {
		t.Errorf("not staggered: %q %v", x.charge, x.stagger)
	}
	e, _, _ := b.snapshot()
	hp := alex.HP + bo.HP
	x.bossTurn(e, d, ff.clock)
	if x.stagger || alex.HP+bo.HP != hp {
		t.Error("the staggered move happened")
	}
	// the mark: double unless guarded
	force("Judgement")
	marked := x.byID[x.marked]
	if marked == nil || x.packet("Alex", "1")[56+12]&stMark == 0 && x.packet("Bo", "2")[56+12]&stMark == 0 {
		t.Fatal("no mark")
	}
	ff.ready(marked)
	x.act(map[bool]string{true: "Alex@1", false: "Bo@2"}[marked == alex], marked.Name, cmdGuard, 7)
	if x.marked != 0 {
		t.Error("guarding kept the mark")
	}
	// phase 2: its barrier stops magic until four blows
	b.damage("Server", left()-6000*59/100)
	x.packet("Alex", "1")
	if x.phase != 1 {
		t.Fatalf("phase %d", x.phase)
	}
	force("Radiance")
	l0 = left()
	ff.ready(alex)
	x.act("Alex@1", "Alex", cmdBolt, 7)
	if left() != l0 || lastDeed(x.packet("Alex", "1")).flags&flagImmune == 0 || !b.found("1:barrier:magic") {
		t.Errorf("the barrier let magic through: %d -> %d", l0, left())
	}
	for i := 0; i < 4; i++ {
		ff.ready(alex)
		x.act("Alex@1", "Alex", cmdAttack, 7)
	}
	if x.barrier != "" || !hasDeed(x.packet("Alex", "1"), actBreak) {
		t.Error("four blows did not break it")
	}
	// silence: no spells; a potion ends it
	force("Hush")
	ff.ready(bo)
	if _, err := x.act("Bo@2", "Bo", cmdFire, 7); err == nil {
		t.Error("a spell while silenced")
	}
	ff.ready(bo)
	x.act("Bo@2", "Bo", cmdPotion, 0)
	ff.ready(bo)
	if _, err := x.act("Bo@2", "Bo", cmdIce, 7); err != nil {
		t.Errorf("silenced after a potion: %v", err)
	}
	// phase 3: its trigger at 15 % (once): a charge, then Last Light (all to 1 HP)
	b.damage("Server", left()-6000*14/100)
	x.packet("Alex", "1")
	if x.phase != 2 {
		t.Fatalf("phase %d", x.phase)
	}
	e, _, _ = b.snapshot()
	x.bossTurn(e, d, ff.clock)
	if x.charge != "Dusk Falls" {
		t.Fatalf("the trigger: %q", x.charge)
	}
	x.chargeTo = 1 << 30 // (not broken)
	alex.HP, bo.HP = alex.st.HP, bo.st.HP
	e, _, _ = b.snapshot()
	x.bossTurn(e, d, ff.clock)
	if alex.HP > 1 && bo.HP > 1 && !(alex.HP < alex.st.HP || bo.HP < bo.st.HP) {
		t.Errorf("Last Light: %d %d", alex.HP, bo.HP)
	}
	x.packet("Alex", "1")
	x.bossTurn(e, d, ff.clock)
	if x.charge == "Dusk Falls" {
		t.Error("the trigger came twice")
	}
	// the Abyssal Throne: its coils
	ff2 := newFight(t)
	x, b = ff2.x, ff2.b
	b.set("Abyssal", 8000, ff2.clock, 2, nil, "abyssal")
	b.setMech("abyssal")
	wearBolt(ff2.arm, "Cy")
	cy := ff2.join("Cy", "3")
	b.damage("Server", 8000-8000*54/100)
	pc := x.packet("Cy", "3")
	if x.phase != 1 || pc[400] != 2 || strings.TrimSpace(string(pc[401:409])) != "L.Coil" || pc[401+8] != 255 || pc[401+10] != 0 || pc[412+10] != 1 {
		t.Fatalf("the coils: phase %d % x", x.phase, pc[400:424])
	}
	l0 = func() int { e, _, _ := b.snapshot(); return e.Left }()
	ff2.ready(cy)
	x.act("Cy@3", "Cy", cmdAttack, 7) // the core: the left coil shields it from blows
	if l1 := func() int { e, _, _ := b.snapshot(); return e.Left }(); l1 != l0 || lastDeed(x.packet("Cy", "3")).flags&flagImmune == 0 {
		t.Errorf("the shield let a blow through: %d -> %d", l0, l1)
	}
	for i := 0; i < 40 && x.parts[0] > 0; i++ { // bolts on the left coil (its weakness)
		ff2.ready(cy)
		x.act("Cy@3", "Cy", cmdBolt, 4)
	}
	pc = x.packet("Cy", "3")
	if x.parts[0] != 0 || pc[401+8] != 0 || !hasDeed(pc, actBreak) {
		t.Errorf("the left coil stands: %d", x.parts[0])
	}
	d2 := lastDeed(pc)
	if d2.kind == actBreak && d2.targets != 0x10 {
		t.Errorf("its deed's target: %x", d2.targets)
	}
	e, _, _ = b.snapshot()
	l0 = e.Left
	x.bossTurn(e, b.defOf(e), ff2.clock) // the right coil heals the core (and its regeneration)
	if e2, _, _ := b.snapshot(); e2.Left <= l0 {
		t.Errorf("the right coil did not heal: %d -> %d", l0, e2.Left)
	}
	// blind: blows miss about half the time
	x.inflict(cy, "blind", ff2.clock)
	miss := 0
	for i := 0; i < 40; i++ {
		ff2.ready(cy)
		x.act("Cy@3", "Cy", cmdAttack, 5)
		if dd := lastDeed(x.packet("Cy", "3")); dd.flags&flagMiss != 0 {
			miss++
		}
	}
	if miss < 8 || miss > 32 {
		t.Errorf("blind: %d misses of 40", miss)
	}
	// the Warden: its dispel takes guards and spends Life Charms
	ff3 := newFight(t)
	x, b = ff3.x, ff3.b
	b.set("Warden", 5000, ff3.clock, 2, nil, "seraph")
	b.setMech("warden")
	dee := ff3.join("Dee", "4")
	b.damage("Server", 5000-5000*49/100)
	x.packet("Dee", "4")
	dee.Guard = true
	e, _, _ = b.snapshot()
	d3 := b.defOf(e)
	x.bossDo(e, d3, &d3.Phases[x.phase], x.up(ff3.clock), ff3.clock, d3.Phases[x.phase].move("Break Spirit"))
	if dee.Guard || !dee.lifeUsed {
		t.Error("dispel")
	}
	// scope: a secret of the phase, told
	ff3.ready(dee)
	x.act("Dee@4", "Dee", cmdScope, 7)
	e, _, _ = b.snapshot()
	if len(e.Found) == 0 || !strings.HasPrefix(e.Found[0].What, "1:") || e.Found[0].By != "Dee" {
		t.Errorf("scope: %+v", e.Found)
	}
}

// The armory: everyone starts with the free gear (the fight as it was),
// buys with shards, wears it (its stats in the fight), the catalog part,
// the admin's catalog checked; a victory's shards and the boss's own item.
func TestArmory(t *testing.T) {
	noTraits(t) // (the formulas: every hero alike)
	ff := newFight(t)
	x, b, a := ff.x, ff.b, ff.arm
	// before it comes: the armory already (gear and heroes; not into the fight)
	b.set("Seraph", 3000, ff.clock.Add(time.Hour), 2, nil, "seraph")
	b.setMech("seraph")
	a.give("Robin", 40)
	pc := x.packet("Robin", "4")
	frost := a.item("frostlance")
	if pc[4] != 1 || pc[5] != 0 || binary.LittleEndian.Uint16(pc[390:]) != 40 || pc[386] == 0 {
		t.Errorf("coming: phase %d me %d shards %d weapon %d", pc[4], pc[5], binary.LittleEndian.Uint16(pc[390:]), pc[386])
	}
	if _, err := x.command("Robin@4", "Robin", battleBuy+frost); err != nil {
		t.Errorf("buy before it comes: %v", err)
	}
	if _, err := x.command("Robin@4", "Robin", battleHero+3); err != nil {
		t.Errorf("a hero before it comes: %v", err)
	}
	if _, err := x.command("Robin@4", "Robin", battleEnter); err == nil {
		t.Error("into the fight before it comes")
	}
	pc = x.packet("Robin", "4")
	if pc[386] != byte(frost+1) || pc[385] != 3 || binary.LittleEndian.Uint16(pc[390:]) != 10 {
		t.Errorf("coming, after: weapon %d hero %d shards %d", pc[386], pc[385], binary.LittleEndian.Uint16(pc[390:]))
	}
	ff.clock = ff.clock.Add(time.Hour)
	if pc = x.packet("Robin", "4"); pc[4] != 2 || pc[5] != 0 || pc[386] != byte(frost+1) || pc[56+1] != 3 {
		t.Errorf("here: phase %d me %d weapon %d hero %d", pc[4], pc[5], pc[386], pc[57])
	}
	ff.clock = ff.clock.Add(-time.Hour)
	b.set("Seraph", 3000, ff.clock, 2, nil, "seraph")
	b.setMech("seraph")
	pa := x.packet("Alex", "1")
	sword, plate := a.item("sword"), a.item("plate")
	if pa[386] != byte(sword+1) || pa[392+sword/8]&(1<<(sword%8)) == 0 || pa[392+plate/8]&(1<<(plate%8)) != 0 {
		t.Errorf("the free gear: weapon %d owned % x", pa[386], pa[392:400])
	}
	if _, err := x.command("Alex@1", "Alex", battleBuy+plate); err == nil {
		t.Error("bought with no shards")
	}
	a.give("Alex", 50)
	if what, err := x.command("Alex@1", "Alex", battleBuy+plate); err != nil || !strings.Contains(what, "buys Plate Mail") {
		t.Fatalf("buy: %q %v", what, err)
	}
	pa = x.packet("Alex", "1")
	if binary.LittleEndian.Uint16(pa[390:]) != 15 || pa[387] != byte(plate+1) || pa[392+plate/8]&(1<<(plate%8)) == 0 {
		t.Errorf("after buying: shards %d armour %d", binary.LittleEndian.Uint16(pa[390:]), pa[387])
	}
	if _, err := x.command("Alex@1", "Alex", battleEquip+a.item("seraphwing")); err == nil {
		t.Error("wore a boss's own item")
	}
	x.command("Alex@1", "Alex", battleHero+2)
	alex := ff.join("Alex", "1")
	if alex.st.Def != 17 || alex.st.Spd != 8 || alex.Hero != 2 {
		t.Errorf("plate: DEF %d SPD %d hero %d", alex.st.Def, alex.st.Spd, alex.Hero)
	}
	if _, err := x.command("Alex@1", "Alex", battleEquip+sword); err == nil {
		t.Error("changed gear in the fight")
	}
	if what, err := x.command("Alex@1", "Alex", battleCall+0); err != nil || !strings.Contains(pktLine(x.packet("Alex", "1")), "Alex: Heal me!") {
		t.Errorf("callout: %q %v %q", what, err, pktLine(x.packet("Alex", "1")))
	}
	// the catalog part, the admin's catalog
	c := a.catalog()
	if string(c[:4]) != "NPE1" || int(c[4]) != len(defaultGear)+spCount || int(c[5]) != len(defaultGear) || c[16+32*plate+18] != slotArmor || binary.LittleEndian.Uint16(c[16+32*plate+19:]) != 35 {
		t.Errorf("catalog % x", c[:24])
	}
	for _, bad := range []string{`{"base":{"hp":150},"gear":[]}`, `{"base":` + `{"hp":5}` + `,"gear":[{"id":"a","name":"A","slot":"weapon"}]}`} {
		if a.setGear([]byte(bad)) == nil {
			t.Errorf("taken: %s", bad)
		}
	}
	if err := a.setGear([]byte(a.gearJSON())); err != nil {
		t.Errorf("its own JSON: %v", err)
	}
	// a victory: shards, and the boss's own item to one of them
	bo := ff.join("Bo", "2")
	for i := 0; i < 2000; i++ {
		if e, _, _ := b.snapshot(); e.Done != "" {
			break
		}
		ff.ready(alex)
		x.act("Alex@1", "Alex", cmdIce, 7)
		ff.ready(bo)
		x.act("Bo@2", "Bo", cmdAttack, 7)
		ff.clock = ff.clock.Add(time.Second)
		x.packet("Alex", "1")
		x.packet("Bo", "2")
		b.damage("Server", 20)
	}
	pa, pb := x.packet("Alex", "1"), x.packet("Bo", "2")
	if pa[4] != 3 || binary.LittleEndian.Uint16(pa[382:]) == 0 || binary.LittleEndian.Uint16(pb[382:]) == 0 {
		t.Fatalf("victory: % x", pa[376:390])
	}
	wing := a.item("seraphwing")
	if (pa[384] == byte(wing+1)) == (pb[384] == byte(wing+1)) {
		t.Errorf("the seraph's wing to one: %d %d", pa[384], pb[384])
	}
}
