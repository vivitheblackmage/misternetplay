package main

import (
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// The boss fight (ROADMAP 6 E2, E3; research/bossfight-mekanik.md): the
// boss's own SNES program (bsxview/battle.s, bsx_battle.bin) from the boss's
// building: a side-view fight with time bars where everyone in it fights the
// same boss on the boss event's HP (bsx_boss.go: netplay sessions and records
// hit it too). The server keeps the fight, driven by the time (step: no
// thread of its own):
//
//   - a player comes into the armory first (the program's first screen):
//     a hero, a weapon, an armour, a charm (bsx_armory.go: the catalog, the
//     shards they buy more with), then into the fight;
//   - a player is in the fight while Main fetches its live channel
//     (battleChannel, four times a second with the player's name); four show
//     on each screen, the player first;
//   - a full bar gives a command, sent back as stream 2 tuned to
//     battleAct + command*8 + target (Main posts it to /bsx/vote): Attack,
//     the spells Fire, Ice, Bolt, Cure and Life, the items Potion, Tonic and
//     Scope (it tells everyone one of the boss's secrets), Guard;
//   - the boss (bsx_bossdef.go) has hidden elements and phases from shares of
//     its HP; it acts every few seconds with its phase's moves: blows (on
//     the one with the most threat), sweeps, charges the party can break by
//     damage before its next move (it staggers), barriers broken by the
//     other kind of hit, poison, silence, slow, a mark (double damage unless
//     guarding), executions; a phase may regenerate (an element sears it),
//     counter, or act twice; its last fifth of the event's time it rages;
//   - what the players find (a weakness by hitting it, a scope) the boss
//     event keeps and the town shows (bossEvent.Found);
//   - a victory gives each one shards by what they did, and to one of them
//     the boss's own item;
//   - every deed goes into a list the program plays back as animations
//     (battleAction), so all screens show the same fight.
const (
	battleChannel = 0x3F43          // in Main's live range $3F40-$3F4F
	battleAct     = 0x2E00          // + command * 8 + target ($2E00-$2E4F)
	battleEquip   = 0x2E80          // + item: wear it (in the armory)
	battleBuy     = 0x2EC0          // + item: buy it and wear it
	battleHero    = 0x2F00          // + hero 0-3
	battleEnter   = 0x2F08          // from the armory into the fight
	battleLeave   = 0x2F09          // from the victory (or an escape) to the armory
	battleCall    = 0x2F10          // + a callout 0-7
	battleLook    = 0x2F20          // + hero * 4 + look (0-15): a hero in its colours
	battleRefine  = 0x2F40          // + item: refine it a step (bsx_refine.go)
	battleATB     = 4 * time.Second // at speed 10
	battleSeen    = 6 * time.Second
	battleSlots   = 4   // party members on a screen
	battleActs    = 6   // deeds in a packet
	battleMusic   = 255 // the radio station that is the boss's music (bsx_radio.go)
	battlePacket  = 506 // the live packet's size
	battleSay     = 4 * time.Second
	battleAfter   = 10 * time.Minute // the victory (or escape) shown to those in the fight; then the wardrobe
)

// commands (the program's menu)
const (
	cmdAttack = iota
	cmdFire
	cmdIce
	cmdBolt
	cmdCure
	cmdLife
	cmdPotion
	cmdDrop
	cmdGuard
	cmdScope
	cmdPhoenix // a Phoenix Down on a friend knocked out
	cmdCount
)

// cmdSlot + k: the spell worn in place k (bsx_spells.go), $2E58-$2E77
const cmdSlot = cmdCount

// spellCmd: the command an old spell is (Fire .. Life), -1 a new one.
func spellCmd(k int) int {
	switch k {
	case spFire:
		return cmdFire
	case spIce:
		return cmdIce
	case spBolt:
		return cmdBolt
	case spCure:
		return cmdCure
	case spLife:
		return cmdLife
	}
	return -1
}

// cmdSpell: the spell a command is, -1 none.
func cmdSpell(cmd int) int {
	for k := 0; k < spCount; k++ {
		if spellCmd(k) == cmd && cmd >= 0 {
			return k
		}
	}
	return -1
}

var cmdMP = [cmdCount]int{0, 8, 8, 8, 6, 14, 0, 0, 0, 0, 0}
var cmdName = [cmdCount]string{"Attack", "Fire", "Ice", "Bolt", "Cure", "Life", "Potion", "Tonic", "Guard", "Scope", "Phoenix Down"}

// deeds in the packet (what the program animates)
const (
	actAttack = 1 + iota
	actFire
	actIce
	actBolt
	actCure
	actLife
	actPotion
	actDrop
	actGuard
	actBoss    // a blow on one
	actBossAll // on all
	actCharge  // it gathers its power (a charge: break it)
	actEnrage  // a new phase (its name)
	actKO      // a friend is knocked out
	actBack    // back on their feet
	actDefeat
	actBarrier // it raises a barrier
	actBreak   // the barrier breaks
	actStagger // the charge broken: it staggers
	actStatus  // a status on whom (flags: stPoison...)
	actScope   // a secret told (its name)
	actHeal    // the boss heals
	actHoly    // the spells (bsx_spells.go): Holy on the boss
	actDrain   // Drain: on the boss, its caster healed (Amount the damage)
	actHex     // Poison, Slow or Silence on the boss (flags: stPoison, stSlow, stSilence)
	actHaste   // Haste on a friend
	actRegen   // Regen on a friend
	actDispel  // Dispel on the boss: its barrier gone, its regeneration stopped
)

// elNone: a spell with no element (Drain): no affinity, no sear, no counter
const elNone = -1

// flags of a deed
const (
	flagCrit   = 1
	flagWeak   = 2
	flagHeal   = 4
	flagResist = 8
	flagImmune = 16
	flagAbsorb = 32
	flagCombo  = 64
	flagMiss   = 128 // a blow that missed (blind); on the boss's sweep: brink (all to 1 HP)
)

// statuses (the party's, and actStatus's flags)
const (
	stPoison  = 1
	stSilence = 2
	stSlow    = 4
	stMark    = 8
	stBlind   = 16
	stHaste   = 32 // (a friend's Haste)
	stRegen   = 64 // (a friend's Regen)
)

//go:embed bsx_battle.bin
var bsxBattle []byte

var callouts = [8]string{"Heal me!", "Guard!", "Break it!", "Magic now!", "Blows now!", "Scope it!", "Nice!", "Thanks!"}

type fighter struct {
	id                     int
	Name                   string
	Hero                   int
	Look                   int  // the hero's colours (0-3)
	In                     bool // in the fight (else in the armory)
	HP, MP                 int
	st                     stats
	Ready                  time.Time // the bar full
	Seen                   time.Time
	KO                     time.Time // zero: up
	Guard                  bool
	Potions, Drops, Scopes int
	Phoenix                int // Phoenix Downs left
	lifeUsed, crestUsed    bool
	poison, silence, slow  time.Time // until
	blind                  time.Time
	haste, regen, regenAt  time.Time // a friend's Haste and Regen (bsx_spells.go)
	poisonAt, mpAt         time.Time
	threat                 int
	dealt, healed          int
}

// battleAction: a deed: who (a fighter's id, -1 the boss), what, on whom
// (ids; 0 the boss), how much.
type battleAction struct {
	Seq     int
	Who     int
	Kind    int
	Targets []int
	Amount  int
	Flags   int
	Name    string
}

type battleReward struct {
	Shards int
	Drop   int // the catalog's index + 1
	XP     int // the XP the fight gave
	Up     int // the levels it brought
}

type battle struct {
	mu        sync.Mutex
	b         *boss
	fast      *fastStore // the boss's look on a channel of its own (bossOut); nil: none
	arm       *armory
	f         map[string]*fighter // voter (name@address)
	byID      map[int]*fighter
	acts      []battleAction
	seq       int
	next      time.Time // the boss's next move
	rng       uint64
	rev       int // the boss event it fights (a new boss: a new fight)
	nextID    int
	view      map[string][battleSlots]int // the party each player saw last (their command's targets)
	now       func() time.Time
	phase     int    // the phase the fight is in (-1 not yet seen)
	charge    string // the charge it gathers, "" none
	chargeOf  int    // damage towards breaking it
	chargeTo  int
	stagger   bool // it loses its next move
	barrier   string
	barHits   int
	exposed   time.Time // its defence halved until
	seared    time.Time // its regeneration stopped until
	marked    int       // a fighter's id
	lastEl    int
	lastElAt  time.Time
	tell      string // a line for everyone a while (a callout, a secret)
	tellAt    time.Time
	won       map[string]battleReward // the victory's, by voter (nil before it)
	queued    string                  // a trigger's move, next
	countered time.Time               // its last counter
	parts     [3]int                  // the phase's parts' HP left (0 broken)
	partsOf   int                     // the phase they are of (-1 none yet)
	stage     int                     // a rush's boss it fights (bsx_rush.go)
	breath    time.Time               // after a brink (all to 1 HP): no move before this, a moment to heal
	runWon    map[string]battleReward // a rush's bosses felled before: what they paid, by voter
	hex       bossHex                 // the spells on it: Poison, Slow, Silence (bsx_spells.go)
}

// bossHex: Poison, Slow and Silence on the boss (the players' spells).
type bossHex struct {
	poison, poisonAt time.Time // until; the last bite
	bite             int       // a bite's damage
	by               *fighter  // whose poison
	slow, silence    time.Time // until
}

func newBattle(b *boss, arm *armory) *battle {
	return &battle{b: b, arm: arm, f: map[string]*fighter{}, byID: map[int]*fighter{}, view: map[string][battleSlots]int{},
		rng: 0x9E3779B97F4A7C15, now: time.Now, phase: -1, partsOf: -1}
}

func (x *battle) roll(lo, hi int) int {
	x.rng ^= x.rng << 13
	x.rng ^= x.rng >> 7
	x.rng ^= x.rng << 17
	return lo + int(x.rng%uint64(hi-lo+1))
}

func (x *battle) deed(a battleAction) {
	x.seq++
	a.Seq = x.seq
	x.acts = append(x.acts, a)
	if len(x.acts) > 16 {
		x.acts = x.acts[len(x.acts)-16:]
	}
}

// say: a line every screen shows a while.
func (x *battle) say(s string, now time.Time) {
	if s != "" {
		x.tell, x.tellAt = s, now
	}
}

// fighter: the voter's fighter, new (in the armory, as they were dressed
// last) on first sight (locked).
func (x *battle) fighter(voter, name string, now time.Time) *fighter {
	f := x.f[voter]
	if f == nil {
		if name == "" {
			name = "Someone"
		}
		x.nextID++
		f = &fighter{id: x.nextID, Name: name, Hero: (x.nextID - 1) % 4}
		even := x.evenLevel()
		x.arm.mu.Lock()
		r := x.arm.record(name)
		if r.HeroOn && r.Hero >= 0 && r.Hero < 4 {
			f.Hero = r.Hero
		}
		r.Hero, r.HeroOn = f.Hero, true
		f.Look = r.Look & 3
		f.st = x.arm.statsOf(r, fightLevel(r, even))
		x.arm.mu.Unlock()
		f.HP, f.MP = f.st.HP, f.st.MP
		x.f[voter], x.byID[f.id] = f, f
	}
	return f
}

func (x *battle) active(f *fighter, t time.Time) bool { return t.Sub(f.Seen) < battleSeen }

// evenLevel: the level everyone fights the boss on (0: their own).
func (x *battle) evenLevel() int {
	if e, _, _ := x.b.snapshot(); e != nil {
		return e.Even
	}
	return 0
}

// fightLevel: a player's level in the fight: the boss's even level, else
// their own.
func fightLevel(r *heroRecord, even int) int {
	if even > 0 {
		return min(even, levelMax)
	}
	return r.level()
}

func (x *battle) reset(rev int) {
	x.f, x.byID, x.view = map[string]*fighter{}, map[int]*fighter{}, map[string][battleSlots]int{}
	x.acts, x.next, x.nextID, x.rev = nil, time.Time{}, 0, rev
	x.phase, x.charge, x.stagger, x.barrier, x.marked, x.won = -1, "", false, "", 0, nil
	x.queued, x.partsOf = "", -1
	x.exposed, x.seared, x.tellAt = time.Time{}, time.Time{}, time.Time{}
	x.stage, x.runWon, x.hex = 0, nil, bossHex{}
	x.breath = time.Time{}
}

// raging: the boss's last fifth of its time.
func raging(e *bossEvent, t time.Time) bool {
	return e != nil && e.End.Sub(t) < e.End.Sub(e.Start)/5
}

// step: the fight up to now (locked): a new boss starts it over, a new
// phase is shown, the knocked out come back, MP comes back, poison bites,
// the boss's moves fall due, a victory pays.
func (x *battle) step(now time.Time) (*bossEvent, string) {
	e, ph, _ := x.b.snapshot()
	if e == nil || e.Rev != x.rev {
		rev := 0
		if e != nil {
			rev = e.Rev
		}
		x.reset(rev)
		if e != nil {
			x.stage = e.Stage
		}
	}
	if e == nil {
		return e, ph
	}
	if e.Stage != x.stage {
		x.nextStage(e, now)
	}
	d := x.b.defOf(e)
	if ph == "defeated" || ph == "escaped" {
		x.reward(e, d, ph == "defeated")
	}
	if ph != "here" {
		return e, ph
	}
	k := d.phaseAt(e.Left, e.HP)
	if x.phase < 0 {
		x.phase = k
	} else if k > x.phase {
		x.phase = k
		p := &d.Phases[k]
		x.deed(battleAction{Who: -1, Kind: actEnrage, Name: p.Name})
		x.say(p.Line, now)
		x.charge, x.barrier, x.stagger, x.queued = "", "", false, ""
	}
	if x.partsOf != x.phase { // the phase's parts, whole (their HP per 1000 of the boss's)
		x.partsOf, x.parts = x.phase, [3]int{}
		for i, pt := range d.Phases[x.phase].Parts {
			x.parts[i] = max(1, pt.HP*e.HP/1000)
		}
	}
	pct := 100
	if e.HP > 0 {
		pct = (e.Left*100 + e.HP - 1) / e.HP
	}
	for _, tr := range d.Phases[x.phase].Triggers { // once in the event: its next move
		if pct <= tr.At && x.queued == "" && x.b.fire(fmt.Sprintf("%d:%d:%s", x.phase, tr.At, tr.Move)) {
			x.queued = tr.Move
		}
	}
	// one life (the user 2026-11-28: "man borde bara ha ett liv"): one knocked
	// out stays down until a friend's Phoenix Down or Life (or their own Life
	// Charm, once); when all in the fight are down, the party has fallen: they
	// are out until the boss comes again, others in town may still fight it
	for _, f := range x.f {
		if !f.In {
			continue
		}
		every := 2 * time.Second
		if f.st.spec["mana"] {
			every = time.Second
		}
		if n := int(now.Sub(f.mpAt) / every); n > 0 { // 2.5 % of their MP each time (1 at least): the same pace on every level
			f.MP = min(f.st.MP, f.MP+n*max(1, f.st.MP/40))
			f.mpAt = f.mpAt.Add(time.Duration(n) * every)
		}
		if now.Sub(f.poisonAt) > 10*time.Second { // (away a while: not a storm of old bites)
			f.poisonAt = now.Add(-2 * time.Second)
		}
		for f.KO.IsZero() && now.Before(f.poison) && now.Sub(f.poisonAt) >= 2*time.Second {
			f.poisonAt = f.poisonAt.Add(2 * time.Second)
			f.HP = max(1, f.HP-max(1, f.st.HP*4/100))
		}
		if now.Sub(f.regenAt) > 10*time.Second {
			f.regenAt = now.Add(-3 * time.Second)
		}
		for f.KO.IsZero() && now.Before(f.regen) && now.Sub(f.regenAt) >= 3*time.Second { // Regen: 3 % every 3 s
			f.regenAt = f.regenAt.Add(3 * time.Second)
			f.HP = min(f.st.HP, f.HP+max(1, f.st.HP*3/100))
		}
	}
	if x.hexBites(e, now) { // the players' poison felled it: the next step pays
		e, ph, _ = x.b.snapshot()
		return e, ph
	}
	if x.next.IsZero() || now.Sub(x.next) > 10*time.Second {
		x.next = now.Add(5 * time.Second) // after a quiet while: a moment first, not a storm of old blows
	}
	for !x.next.After(now) {
		x.bossTurn(e, d, x.next)
		p := &d.Phases[x.phase]
		every := time.Duration(p.Speed * paceOf(x.party(x.next), e.Pace) * float64(time.Second))
		if raging(e, x.next) {
			every = every * 4 / 5
		}
		if x.next.Before(x.hex.slow) { // a player's Slow
			every = every * 13 / 10
		}
		x.next = x.next.Add(every)
		if x.next.Before(x.breath) {
			x.next = x.breath
		}
		if e, _, _ = x.b.snapshot(); e == nil || e.Done != "" {
			break
		}
	}
	return e, ph
}

// up: the fighters the boss can hit at t, by id.
// party: how many are in the fight at t (knocked out too).
// hurtScale: the boss's blows by the party (one life: one alone or two have
// no one, or one, to bring them back): 0.75 alone, 0.9 for two, as they are
// for three or more.
func hurtScale(n int) float64 {
	switch {
	case n <= 1:
		return 0.75
	case n == 2:
		return 0.9
	}
	return 1
}

// brinkBreath: after a brink, the time before the boss's next move
const brinkBreath = 10 * time.Second

func (x *battle) party(t time.Time) int {
	n := 0
	for _, f := range x.f {
		if f.In && x.active(f, t) {
			n++
		}
	}
	return n
}

// paceOf: the boss's time between moves for n in the fight, times its
// phase's (the user 2026-11-27: "attacker är lite täta"): one alone gets
// it 1.6 times slower, four as the phase has it; the admin's pace (1 calm,
// 3 hectic) on that.
func paceOf(n, pace int) float64 {
	k := 1.0
	switch n {
	case 0, 1:
		k = 1.6
	case 2:
		k = 1.3
	case 3:
		k = 1.15
	}
	switch pace {
	case 1:
		k *= 1.25
	case 3:
		k *= 0.8
	}
	return k
}

// toughness: what a hit takes off the boss's HP with n in the fight: as it
// is for one alone, each one more a share less, so a fight lasts about as
// long for a party as for one (3-5 minutes on the HP the admin page
// suggests; the hits' numbers on the screen stay as they are).
func toughness(n int) float64 {
	return 1 + 0.72*float64(max(0, n-1))
}

// healShare: the boss's own healing (regeneration, a healing part, a heal)
// for n in the fight, as the party's hits on its HP grow (toughness): its
// numbers were made for four hitting it in full; a third of them for one.
func healShare(n int) float64 {
	return 0.35 * float64(max(1, n)) / toughness(n)
}

// toPool: v off the boss's HP (a part's) for n in the fight (at least 1).
func toPool(v, n int) int {
	if v <= 0 {
		return v
	}
	return max(1, int(float64(v)/toughness(n)+0.5))
}

func (x *battle) up(t time.Time) []*fighter {
	var out []*fighter
	for _, f := range x.f {
		if f.In && x.active(f, t) && f.KO.IsZero() {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

// bossTurn: the boss acts at t (locked): staggered it does nothing; it
// regenerates; its phase's move (two when it acts twice); threat fades.
func (x *battle) bossTurn(e *bossEvent, d *bossDef, t time.Time) {
	up := x.up(t)
	if len(up) == 0 {
		x.charge = ""
		return
	}
	p := &d.Phases[x.phase]
	if x.stagger {
		x.stagger = false
		return
	}
	if p.Regen > 0 && !t.Before(x.seared) && e.Left < e.HP {
		n := x.b.heal(max(1, int(float64(e.HP*p.Regen)/100*healShare(x.party(t)))))
		x.deed(battleAction{Who: -1, Kind: actHeal, Name: "Regenerate", Targets: []int{0}, Amount: n, Flags: flagHeal})
	}
	for i, pt := range p.Parts { // its parts, while they stand
		if x.parts[i] <= 0 {
			continue
		}
		switch pt.Role {
		case "heal":
			if e2, _, _ := x.b.snapshot(); e2 != nil && e2.Left < e2.HP {
				n := x.b.heal(max(1, int(float64(e2.HP*pt.Power)/100*healShare(x.party(t)))))
				x.deed(battleAction{Who: -1, Kind: actHeal, Name: pt.Name, Targets: []int{0}, Amount: n, Flags: flagHeal})
			}
		case "cast":
			if up = x.up(t); len(up) > 0 {
				total := 0
				for _, m := range pt.Moves {
					total += m.Weight
				}
				if total > 0 {
					r := x.roll(1, total)
					for j := range pt.Moves {
						if r -= pt.Moves[j].Weight; r <= 0 {
							x.bossDo(e, d, p, up, t, &pt.Moves[j])
							break
						}
					}
				}
			}
		}
	}
	moves := 1
	if p.Double && x.party(t) >= 3 { // (one or two: not twice)
		moves = 2
	}
	for i := 0; i < moves; i++ {
		if up = x.up(t); len(up) == 0 {
			break
		}
		x.bossMove(e, d, p, up, t)
		if x.charge != "" || t.Before(x.breath) { // a charge or a brink ends its turn: the party's time to answer
			break
		}
	}
	for _, f := range x.f {
		f.threat = f.threat * 9 / 10
	}
}

// pick: a move of the phase by weight (no second barrier, no second mark).
func (x *battle) pick(p *bossPhase) *bossMove {
	total := 0
	ok := func(m *bossMove) bool {
		return m.Weight > 0 && !(m.Kind == "barrier" && x.barrier != "") && !(m.Kind == "mark" && x.marked != 0) && !(x.silenced() && hexed(m))
	}
	for i := range p.Moves {
		if ok(&p.Moves[i]) {
			total += p.Moves[i].Weight
		}
	}
	if total == 0 {
		return nil
	}
	r := x.roll(1, total)
	for i := range p.Moves {
		if m := &p.Moves[i]; ok(m) {
			if r -= m.Weight; r <= 0 {
				return m
			}
		}
	}
	return nil
}

// target: the one a blow seeks: the marked, the most threat (3 in 5), or any.
func (x *battle) target(up []*fighter) *fighter {
	for _, f := range up {
		if f.id == x.marked {
			return f
		}
	}
	if x.roll(1, 5) <= 3 {
		best := up[0]
		for _, f := range up {
			if f.threat > best.threat {
				best = f
			}
		}
		return best
	}
	return up[x.roll(0, len(up)-1)]
}

// power: the admin's strength (1 weak, 2 normal, 3 strong) on n.
func power(e *bossEvent, n int) int {
	switch e.Power {
	case 1:
		return n * 6 / 10
	case 3:
		return n * 14 / 10
	}
	return n
}

// hurt: a move's damage on f (its defence, guard, the mark, gear), knocked
// out or brought back by a Life Charm (locked).
func (x *battle) hurt(e *bossEvent, d *bossDef, p *bossPhase, m *bossMove, f *fighter, t time.Time) int {
	base := d.Atk
	if m.Magic {
		base = d.Mag
	}
	n := bossBlow(e.level(), base, m.Power, p.Power) * float64(x.roll(90, 110)) / 100 * hurtScale(x.party(t))
	if raging(e, t) {
		n *= 1.15
	}
	def := f.st.Def
	if m.Magic {
		def = f.st.MDef
	}
	n *= defFactor(def)
	v := power(e, int(n+0.5))
	if f.st.spec["firewall"] && m.Elem == "fire" {
		v /= 2
	}
	if f.Guard {
		v /= 2
		if f.st.spec["bulwark"] { // (Cael)
			v = v * 2 / 3
		}
	}
	if x.marked == f.id {
		v *= 2
		x.marked = 0
	}
	if f.st.spec["crest"] && !f.crestUsed {
		v /= 2
		f.crestUsed = true
	}
	v = max(1, v)
	f.HP -= v
	if m.Magic && f.st.spec["mirror"] {
		if back := v / 4; back > 0 {
			x.b.damage(f.Name, toPool(back, x.party(t)))
			f.dealt += back
		}
	}
	if m.Status != "" {
		x.inflict(f, m.Status, t)
	}
	return v
}

// downs: those at 0 HP knocked out (or back up by their Life Charm).
func (x *battle) downs(up []*fighter, t time.Time) {
	for _, f := range up {
		if f.HP > 0 || !f.KO.IsZero() {
			continue
		}
		if f.st.spec["life"] && !f.lifeUsed {
			f.lifeUsed, f.HP = true, max(1, f.st.HP/4)
			x.deed(battleAction{Who: f.id, Kind: actBack, Targets: []int{f.id}, Name: "Life Charm"})
			continue
		}
		f.HP, f.KO, f.Guard = 0, t, false
		f.poison, f.silence, f.slow, f.blind = time.Time{}, time.Time{}, time.Time{}, time.Time{}
		if x.marked == f.id {
			x.marked = 0
		}
		x.deed(battleAction{Who: f.id, Kind: actKO, Targets: []int{f.id}})
	}
}

// inflict: a status on f unless its gear wards it; true when it took.
func (x *battle) inflict(f *fighter, s string, t time.Time) bool {
	if f.st.spec["ribbon"] || s == "slow" && f.st.spec["haste"] {
		return false
	}
	switch s {
	case "poison":
		if !t.Before(f.poison) {
			f.poisonAt = t
		}
		f.poison = t.Add(30 * time.Second) // (4 % a bite every 2 s: 60 % of one's HP)
	case "silence":
		f.silence = t.Add(15 * time.Second)
	case "slow":
		f.slow, f.haste = t.Add(20*time.Second), time.Time{}
	case "blind":
		f.blind = t.Add(20 * time.Second)
	}
	return true
}

var statusBit = map[string]int{"poison": stPoison, "silence": stSilence, "slow": stSlow, "blind": stBlind}

// bossMove: one move of the phase on those up (locked).
func (x *battle) bossMove(e *bossEvent, d *bossDef, p *bossPhase, up []*fighter, t time.Time) {
	var m *bossMove
	if x.queued != "" && x.charge == "" { // a trigger's move
		m, x.queued = p.move(x.queued), ""
	}
	if m == nil && x.charge != "" { // the power it gathered
		if c := p.move(x.charge); c != nil {
			m = p.move(c.Then)
		}
		x.charge = ""
	}
	if m == nil {
		if m = x.pick(p); m == nil {
			return
		}
	}
	x.bossDo(e, d, p, up, t, m)
}

// bossDo: move m on those up (locked).
func (x *battle) bossDo(e *bossEvent, d *bossDef, p *bossPhase, up []*fighter, t time.Time, m *bossMove) {
	switch m.Kind {
	case "strike", "execute":
		f := x.target(up)
		if m.Kind == "execute" {
			for _, g := range up {
				if g.HP*f.st.HP < f.HP*g.st.HP {
					f = g
				}
			}
		}
		x.deed(battleAction{Who: -1, Kind: actBoss, Name: m.Name, Targets: []int{f.id}, Amount: x.hurt(e, d, p, m, f, t)})
		x.downs(up, t)
	case "sweep":
		a := battleAction{Who: -1, Kind: actBossAll, Name: m.Name}
		for _, f := range up {
			a.Targets = append(a.Targets, f.id)
			a.Amount = x.hurt(e, d, p, m, f, t)
		}
		x.deed(a)
		x.downs(up, t)
	case "charge":
		x.charge, x.chargeOf, x.chargeTo = m.Name, 0, m.Break*(len(up)+1)/4*bossHPFor(e.level())/1000 // (the blows grow with the level)
		x.deed(battleAction{Who: -1, Kind: actCharge, Name: m.Name})
	case "barrier": // (its hits by the party, as a charge's break: of 5, 2 for one alone, 5 for four)
		x.barrier, x.barHits = m.Shield, max(1, (m.Hits*(len(up)+1)+3)/(4+1))
		x.deed(battleAction{Who: -1, Kind: actBarrier, Name: m.Name})
	case "status":
		a := battleAction{Who: -1, Kind: actStatus, Name: m.Name, Flags: statusBit[m.Status]}
		who := up
		if !m.All {
			who = []*fighter{x.target(up)}
		}
		for _, f := range who {
			if x.inflict(f, m.Status, t) {
				a.Targets = append(a.Targets, f.id)
			}
		}
		x.deed(a)
	case "mark":
		f := x.target(up)
		x.marked = f.id
		x.deed(battleAction{Who: -1, Kind: actStatus, Name: m.Name, Flags: stMark, Targets: []int{f.id}})
	case "heal":
		n := x.b.heal(max(1, int(float64(e.HP*m.Heal)/100*healShare(x.party(t)))))
		x.deed(battleAction{Who: -1, Kind: actHeal, Name: m.Name, Targets: []int{0}, Amount: n, Flags: flagHeal})
	case "brink": // everyone to 1 HP: heal them, now
		a := battleAction{Who: -1, Kind: actBossAll, Name: m.Name, Flags: flagMiss}
		for _, f := range up {
			a.Targets = append(a.Targets, f.id)
			f.HP = min(f.HP, 1)
		}
		x.deed(a)
		x.breath = t.Add(brinkBreath) // (one life: a sweep right after it took the whole party)
	case "dispel": // guards gone, Life Charms spent
		a := battleAction{Who: -1, Kind: actStatus, Name: m.Name}
		for _, f := range up {
			a.Targets = append(a.Targets, f.id)
			f.Guard, f.lifeUsed = false, true
		}
		x.deed(a)
	}
}

// secret: a secret's words for the players (bossEvent.Found's "phase:what:element").
func secret(s string) string {
	p := strings.Split(s, ":")
	if len(p) < 3 {
		return strings.ToUpper(s)
	}
	el := strings.ToUpper(p[2])
	if el == "PHYSICAL" {
		el = "BLOWS"
	}
	switch p[1] {
	case "weak":
		return "WEAK TO " + el
	case "resist":
		return "RESISTS " + el
	case "immune":
		return "IMMUNE TO " + el
	case "absorb":
		return "ABSORBS " + el
	case "barrier":
		if p[2] == "magic" {
			return "BARRIER VS MAGIC"
		}
		return "BARRIER VS BLOWS"
	case "regen":
		return "REGENERATES: " + el + " SEARS"
	case "counter":
		return "COUNTERS " + el
	case "double":
		return "ACTS TWICE"
	}
	return strings.ToUpper(s)
}

// secrets: phase k's secrets (what a scope can tell).
func secrets(p *bossPhase, k int) []string {
	var out []string
	for el := 0; el < elCount; el++ {
		if a := p.aff[el]; a != affNormal {
			out = append(out, fmt.Sprintf("%d:%s:%s", k, affNames[a], elNames[el]))
		}
	}
	for _, m := range p.Moves {
		if m.Kind == "barrier" {
			out = append(out, fmt.Sprintf("%d:barrier:%s", k, m.Shield))
			break
		}
	}
	if p.Regen > 0 && p.Sear != "" {
		out = append(out, fmt.Sprintf("%d:regen:%s", k, p.Sear))
	}
	if p.Counter != "" {
		out = append(out, fmt.Sprintf("%d:counter:%s", k, p.Counter))
	}
	if p.Double {
		out = append(out, fmt.Sprintf("%d:double:", k))
	}
	return out
}

// discover: a secret found by f: kept by the boss event, told to all, the
// finder's count (locked).
func (x *battle) discover(f *fighter, s string, t time.Time) {
	if !x.b.discover(s, f.Name) {
		return
	}
	x.say(f.Name+": "+secret(s)+"!", t)
	x.arm.mu.Lock()
	x.arm.record(f.Name).Found++
	x.arm.saveHeroes()
	x.arm.mu.Unlock()
}

// partTarget: the deeds' target id of the phase's part i.
const partTarget = 1000

// strike: f's hit on the boss (part: one of its parts, -1 the core) with
// element el (magic: a spell), the base damage and a share of it: crits,
// combos, defence, the barrier and the parts that shield it, its element,
// the charge, counters, searing, sunder (locked).
func (x *battle) strike(e *bossEvent, d *bossDef, f *fighter, a *battleAction, el int, magic bool, base float64, pct int, t time.Time, part int) {
	p := &d.Phases[x.phase]
	r := x.roll(875, 1000) // (the material's 87.5-100 %)
	n := base * float64(r) / 1000 * float64(pct) / 100
	if magic && f.st.spec["focus"] { // (Veyra)
		n *= 1.10
	}
	keen := 0
	if f.st.spec["keen"] { // (Brann)
		keen = 50
	}
	if !magic && x.roll(1, 1000) <= min(300, 75+10*f.st.Lck)+keen {
		n *= 2
		a.Flags |= flagCrit
	}
	if magic {
		if t.Sub(x.lastElAt) < 3*time.Second && (el == elIce && x.lastEl == elBolt || el == elBolt && x.lastEl == elIce) {
			n *= 1.5
			a.Flags |= flagCombo
		}
		x.lastEl, x.lastElAt = el, t
	}
	def := p.Def
	if magic {
		def = p.MDef
	} else if t.Before(x.exposed) {
		def /= 2
	}
	n = n * float64(100-def) / 100
	if part >= 0 && part < len(p.Parts) && x.parts[part] > 0 { // a part: its elements, its HP
		pt := &p.Parts[part]
		aff := affNormal
		if el >= 0 {
			aff = pt.aff[el]
		}
		switch aff {
		case affWeak:
			n *= 2
			a.Flags |= flagWeak
		case affResist:
			n /= 2
			a.Flags |= flagResist
		case affImmune, affAbsorb:
			n = 0
			a.Flags |= flagImmune
		}
		v := int(n + 0.5)
		x.parts[part] -= min(x.parts[part], toPool(v, x.party(t)))
		a.Targets, a.Amount = []int{partTarget + part}, v
		f.dealt += v
		f.threat += v
		x.deed(*a)
		if x.parts[part] <= 0 {
			x.deed(battleAction{Who: f.id, Kind: actBreak, Name: pt.Name + " falls", Targets: []int{partTarget + part}})
			x.say(f.Name+" breaks the "+pt.Name+"!", t)
		}
		return
	}
	kind := "physical"
	if magic {
		kind = "magic"
	}
	for i, pt := range p.Parts { // a part that shields the core
		if x.parts[i] > 0 && (pt.Role == "shield" && !magic || pt.Role == "ward" && magic) {
			n = 0
			a.Flags |= flagImmune
		}
	}
	if x.barrier != "" {
		if x.barrier == kind {
			n = 0
			a.Flags |= flagImmune
			x.discover(f, fmt.Sprintf("%d:barrier:%s", x.phase, kind), t)
		} else if x.barHits--; x.barHits <= 0 {
			x.barrier = ""
			x.deed(battleAction{Who: f.id, Kind: actBreak, Name: "Barrier broken", Targets: []int{0}})
		}
	}
	absorb := false
	if n > 0 && el >= 0 {
		switch p.aff[el] {
		case affWeak:
			n *= 2
			a.Flags |= flagWeak
		case affResist:
			n /= 2
			a.Flags |= flagResist
		case affImmune:
			n = 0
			a.Flags |= flagImmune
		case affAbsorb:
			absorb = true
			a.Flags |= flagAbsorb | flagHeal
		}
		if p.aff[el] != affNormal {
			x.discover(f, fmt.Sprintf("%d:%s:%s", x.phase, affNames[p.aff[el]], elNames[el]), t)
		}
	}
	v := int(n + 0.5)
	a.Targets = []int{0}
	fell := false
	switch {
	case absorb:
		a.Amount = x.b.heal(v)
	case v > 0:
		_, fell = x.b.damage(f.Name, toPool(v, x.party(t)))
		a.Amount = v
		f.dealt += v
		f.threat += v
		if f.st.spec["taunt"] {
			f.threat += v * 2
		}
	}
	x.deed(*a)
	if fell {
		x.deed(battleAction{Who: f.id, Kind: actDefeat, Name: "Defeated!"})
		return
	}
	if x.charge != "" && x.chargeTo > 0 && v > 0 && !absorb {
		if x.chargeOf += v; x.chargeOf >= x.chargeTo {
			x.charge, x.stagger = "", true
			x.deed(battleAction{Who: f.id, Kind: actStagger, Name: "Staggered!", Targets: []int{0}})
		}
	}
	if !magic && f.st.spec["sunder"] && v > 0 {
		x.exposed = t.Add(10 * time.Second)
	}
	if el >= 0 && p.Sear == elNames[el] && p.Regen > 0 {
		x.seared = t.Add(10 * time.Second)
		x.discover(f, fmt.Sprintf("%d:regen:%s", x.phase, p.Sear), t)
	}
	if p.Counter != "" && (el >= 0 && p.Counter == elNames[el] || p.Counter == "physical" && !magic || p.Counter == "magic" && magic || p.Counter == "any") && f.KO.IsZero() &&
		t.Sub(x.countered) >= time.Duration(p.Speed*paceOf(x.party(t), e.Pace)*float64(time.Second))/2 { // (not one for each of a party's blows)
		if x.roll(1, 10) <= 4 {
			x.countered = t
			x.discover(f, fmt.Sprintf("%d:counter:%s", x.phase, p.Counter), t)
			m := bossMove{Name: "Riposte", Kind: "strike", Power: 80}
			if magic {
				m = bossMove{Name: "Counter", Kind: "strike", Power: 90, Magic: true}
			}
			x.deed(battleAction{Who: -1, Kind: actBoss, Name: m.Name, Targets: []int{f.id}, Amount: x.hurt(e, d, p, &m, f, t)})
			x.downs([]*fighter{f}, t)
		}
	}
}

// run: the fight looked at once a minute (main), so a victory or an escape
// pays when nobody has its program open.
func (x *battle) run() {
	for range time.Tick(time.Minute) {
		x.mu.Lock()
		x.step(x.now())
		x.mu.Unlock()
	}
}

// atbOf: f's bar (its speed; slowed half as fast again).
func atbOf(f *fighter, t time.Time) time.Duration {
	d := battleATB * 20 / time.Duration(10+f.st.Spd)
	if t.Before(f.slow) {
		d = d * 3 / 2
	} else if t.Before(f.haste) {
		d = d * 2 / 3
	}
	return d
}

// command: a player's channel (Main's vote post): a fight's command, the
// armory's, a callout.
func (x *battle) command(voter, name string, ch int) (string, error) {
	switch {
	case ch >= battleAct && ch < battleAct+(cmdSlot+spellSlots)*8:
		return x.act(voter, name, (ch-battleAct)/8, (ch-battleAct)%8)
	case ch >= battleEquip && ch < battleEquip+64:
		return x.wear(voter, name, ch-battleEquip, false)
	case ch >= battleRefine && ch < battleRefine+64:
		return x.refine(voter, name, ch-battleRefine)
	case ch >= battleBuy && ch < battleBuy+64:
		return x.wear(voter, name, ch-battleBuy, true)
	case ch >= battleHero && ch < battleHero+4, ch == battleEnter, ch == battleLeave, ch >= battleCall && ch < battleCall+8, ch >= battleLook && ch < battleLook+16:
		return x.armoryCmd(voter, name, ch)
	}
	return "", errors.New("no such command")
}

// isBattleChannel: a channel command takes.
func isBattleChannel(ch int) bool {
	return ch >= battleAct && ch < battleAct+(cmdSlot+spellSlots)*8 || ch >= battleEquip && ch < battleBuy+64 ||
		ch >= battleHero && ch < battleHero+4 || ch == battleEnter || ch == battleLeave || ch >= battleCall && ch < battleCall+8 || ch >= battleLook && ch < battleLook+16 ||
		ch >= battleRefine && ch < battleRefine+64
}

// wear: item i on f (in the armory; buy: pay for it first).
func (x *battle) wear(voter, name string, i int, buy bool) (string, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	now := x.now()
	x.step(now) // (the wardrobe: gear any time, out of the fight)
	f := x.fighter(voter, name, now)
	f.Seen = now
	if f.In {
		return "", errors.New("in the fight: gear is for the armory")
	}
	even := x.evenLevel()
	a := x.arm
	a.mu.Lock()
	defer a.mu.Unlock()
	if k := i - len(a.Gear); k >= 0 && k < spCount { // a spell: on or off (bsx_spells.go)
		r := a.record(f.Name)
		what, err := wearSpell(r, k, buy, f.Name)
		if err != nil {
			return "", err
		}
		return what, a.saveHeroes()
	}
	if i < 0 || i >= len(a.Gear) {
		return "", errors.New("no such item")
	}
	r := a.record(f.Name)
	g := a.Gear[i]
	what := f.Name + " wears " + g.Name
	if !a.owns(r, i) {
		if !buy || g.Price < 0 {
			return "", errors.New("not theirs")
		}
		if r.Shards < g.Price {
			return "", errors.New("not enough shards")
		}
		r.Shards -= g.Price
		r.Owned = append(r.Owned, g.ID)
		what = fmt.Sprintf("%s buys %s for %d", f.Name, g.Name, g.Price)
	}
	for s, n := range slotNames {
		if n == g.Slot {
			r.Gear[s] = g.ID
		}
	}
	f.st = a.statsOf(r, fightLevel(r, even))
	f.HP, f.MP = f.st.HP, f.st.MP
	return what, a.saveHeroes()
}

// armoryCmd: a hero, into the fight, a callout.
func (x *battle) armoryCmd(voter, name string, ch int) (string, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	now := x.now()
	_, ph := x.step(now)
	fight := ch == battleEnter || ch >= battleCall && ch < battleCall+8
	switch {
	case fight && ph == "coming":
		return "", errors.New("it has not come yet")
	case fight && ph != "here":
		return "", errors.New("no boss to fight")
	}
	f := x.fighter(voter, name, now)
	f.Seen = now
	switch {
	case ch == battleLeave: // the victory seen: the armory (the user 2026-11-28: "när man går
		// till bossen efter kommer man bara till victory skärmen hos bossen igen")
		if ph != "defeated" && ph != "escaped" {
			return "", errors.New("no victory to leave")
		}
		f.In = false
		return f.Name + " goes to the armory", nil
	case ch >= battleLook: // (the wardrobe: any time, out of the fight)
		if f.In {
			return "", errors.New("heroes are for the armory")
		}
		f.Hero, f.Look = (ch-battleLook)/4, (ch-battleLook)%4
		even := x.evenLevel()
		x.arm.mu.Lock()
		defer x.arm.mu.Unlock()
		r := x.arm.record(f.Name)
		r.Hero, r.HeroOn, r.Look = f.Hero, true, f.Look
		f.st = x.arm.statsOf(r, fightLevel(r, even)) // (the hero's lean)
		f.HP, f.MP = f.st.HP, f.st.MP
		return fmt.Sprintf("%s takes hero %d in colours %d", f.Name, f.Hero, f.Look+1), x.arm.saveHeroes()
	case ch >= battleCall:
		if !f.In {
			return "", errors.New("not in the fight")
		}
		x.say(f.Name+": "+callouts[ch-battleCall], now)
		return f.Name + " calls " + callouts[ch-battleCall], nil
	case ch == battleEnter:
		if f.In {
			return f.Name + " is in the fight", nil
		}
		even := x.evenLevel()
		x.arm.mu.Lock()
		b := x.arm.Base
		r := x.arm.record(f.Name)
		f.st = x.arm.statsOf(r, fightLevel(r, even))
		x.arm.mu.Unlock()
		f.In, f.HP, f.MP = true, f.st.HP, f.st.MP
		x.b.runJoin(f.Name)
		f.Potions, f.Drops, f.Scopes, f.Phoenix = b.Potions, b.Tonics, b.Scopes, b.Phoenix
		if f.st.spec["scope"] {
			f.Scopes *= 2
		}
		f.Ready, f.mpAt, f.poisonAt = now.Add(atbOf(f, now)/2), now, now
		if f.st.spec["feather"] {
			f.Ready = now
		}
		f.threat, f.KO = 0, time.Time{}
		if f.st.spec["taunt"] {
			f.threat = 50
		}
		return f.Name + " enters the fight", nil
	}
	if f.In {
		return "", errors.New("heroes are for the armory")
	}
	f.Hero = ch - battleHero
	even := x.evenLevel()
	x.arm.mu.Lock()
	defer x.arm.mu.Unlock()
	r := x.arm.record(f.Name)
	r.Hero, r.HeroOn = f.Hero, true
	f.st = x.arm.statsOf(r, fightLevel(r, even))
	f.HP, f.MP = f.st.HP, f.st.MP
	return fmt.Sprintf("%s takes hero %d", f.Name, f.Hero), x.arm.saveHeroes()
}

// act: a player's command on a target (a place in the party they saw last,
// 0-3; anything else: the boss or themselves).
func (x *battle) act(voter, name string, cmd, target int) (string, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	now := x.now()
	e, ph := x.step(now)
	if ph != "here" {
		return "", errors.New("no boss to fight")
	}
	d := x.b.defOf(e)
	f := x.fighter(voter, name, now)
	f.Seen = now
	if cmd < 0 || cmd >= cmdSlot+spellSlots {
		return "", errors.New("no such command")
	}
	// a spell: one worn (its place, cmdSlot + k; or Fire .. Life by their own
	// commands), its MP (bsx_spells.go)
	spell, mp := cmdSpell(cmd), 0
	if cmd < cmdCount {
		mp = cmdMP[cmd]
	}
	if spell >= 0 || cmd >= cmdSlot {
		var worn []int
		if x.arm != nil {
			x.arm.mu.Lock()
			worn = wornSpells(x.arm.record(f.Name))
			x.arm.mu.Unlock()
		}
		if cmd >= cmdSlot {
			if cmd-cmdSlot >= len(worn) {
				return "", errors.New("no spell worn there")
			}
			spell = worn[cmd-cmdSlot]
			if c := spellCmd(spell); c >= 0 {
				cmd = c
			}
		} else if !slices.Contains(worn, spell) {
			return "", errors.New("that spell is not worn")
		}
		mp = spells[spell].MP
	}
	switch {
	case !f.In:
		return "", errors.New("in the armory")
	case !f.KO.IsZero():
		return "", errors.New("knocked out")
	case now.Before(f.Ready):
		return "", errors.New("not ready")
	case f.MP < mp:
		return "", errors.New("not enough MP")
	case spell >= 0 && now.Before(f.silence):
		return "", errors.New("silenced")
	case cmd == cmdPotion && f.Potions == 0, cmd == cmdDrop && f.Drops == 0, cmd == cmdScope && f.Scopes == 0, cmd == cmdPhoenix && f.Phoenix == 0:
		return "", errors.New("none left")
	}
	// the friend Cure, Life, Potion and a Phoenix Down are for: the place the player saw
	var who *fighter
	if cmd == cmdCure || cmd == cmdLife || cmd == cmdPotion || cmd == cmdPhoenix || spell >= 0 && spells[spell].Target == tgFriend {
		v := x.view[voter]
		if target >= 0 && target < battleSlots && v[target] != 0 {
			who = x.byID[v[target]]
		}
		if who == nil || !who.In {
			who = f
		}
		if (cmd == cmdLife || cmd == cmdPhoenix) && who.KO.IsZero() {
			return "", errors.New("not knocked out")
		}
		if cmd != cmdLife && cmd != cmdPhoenix && !who.KO.IsZero() {
			return "", errors.New("knocked out: a Phoenix Down or Life")
		}
	}
	part := -1 // a part of the boss: targets 4-6
	if target >= 4 && target < 7 && x.phase >= 0 && target-4 < len(d.Phases[x.phase].Parts) && x.parts[target-4] > 0 {
		part = target - 4
	}
	f.Guard = false
	f.MP -= mp
	a := battleAction{Who: f.id}
	if cmd < cmdCount {
		a.Name = cmdName[cmd]
	} else {
		a.Name = spells[spell].Name
	}
	heal := func(n int) int {
		if f.st.spec["heal"] {
			n = n * 13 / 10
		}
		if f.st.spec["mend"] { // (Astra)
			n = n * 115 / 100
		}
		n = min(n, who.st.HP-who.HP)
		who.HP += n
		f.healed += n
		f.threat += n / 2
		return n
	}
	switch cmd {
	case cmdAttack:
		hits, pct := 1, 100
		if f.st.spec["twin"] {
			hits, pct = 2, 60
		}
		for i := 0; i < hits; i++ {
			a2 := battleAction{Who: f.id, Name: cmdName[cmd], Kind: actAttack}
			if now.Before(f.blind) && x.roll(1, 2) == 1 { // blind: a miss
				a2.Name, a2.Flags, a2.Targets = "Miss", flagMiss, []int{0}
				if part >= 0 {
					a2.Targets = []int{partTarget + part}
				}
				x.deed(a2)
				continue
			}
			x.strike(e, d, f, &a2, f.st.Elem, false, physDamage(f.st.Level, f.st.Str, f.st.WP), pct, now, part)
			if e, _, _ = x.b.snapshot(); e == nil || e.Done != "" {
				break
			}
			a.Amount += a2.Amount
		}
	case cmdFire, cmdIce, cmdBolt:
		a.Kind = actFire + cmd - cmdFire
		el := []int{elFire, elIce, elBolt}[cmd-cmdFire]
		x.strike(e, d, f, &a, el, true, magicDamage(f.st.Level, f.st.Mag, spellPower(f.st.Level)), 100, now, part)
	case cmdCure:
		a.Kind, a.Targets, a.Flags = actCure, []int{who.id}, flagHeal
		a.Amount = heal(int(magicDamage(f.st.Level, f.st.Mag, 4+spellPower(f.st.Level))*float64(x.roll(875, 1000))/1000 + 0.5))
		who.poison, who.blind = time.Time{}, time.Time{}
		x.deed(a)
	case cmdPotion:
		f.Potions--
		a.Kind, a.Targets, a.Flags = actPotion, []int{who.id}, flagHeal
		a.Amount = heal(max(50, who.st.HP/2))
		who.poison, who.silence, who.slow, who.blind = time.Time{}, time.Time{}, time.Time{}, time.Time{}
		x.deed(a)
	case cmdLife:
		n := who.st.HP / 3
		if f.st.spec["heal"] {
			n = n * 13 / 10
		}
		if f.st.spec["mend"] {
			n = n * 115 / 100
		}
		who.KO, who.HP, who.Ready = time.Time{}, n, now
		f.healed += n
		a.Kind, a.Targets, a.Amount, a.Flags = actLife, []int{who.id}, n, flagHeal
		x.deed(a)
	case cmdPhoenix:
		f.Phoenix--
		n := max(1, who.st.HP/4)
		who.KO, who.HP, who.Ready = time.Time{}, n, now
		f.healed += n
		a.Kind, a.Targets, a.Amount, a.Flags = actLife, []int{who.id}, n, flagHeal
		x.deed(a)
	case cmdDrop:
		n := max(15, f.st.MP/2)
		if f.st.spec["pearl"] {
			n *= 2
		}
		n = min(n, f.st.MP-f.MP)
		f.MP += n
		f.Drops--
		a.Kind, a.Targets, a.Amount, a.Flags = actDrop, []int{f.id}, n, flagHeal
		x.deed(a)
	case cmdGuard:
		f.Guard = true
		if x.marked == f.id {
			x.marked = 0
		}
		f.MP = min(f.st.MP, f.MP+4)
		a.Kind, a.Targets = actGuard, []int{f.id}
		x.deed(a)
	case cmdScope:
		f.Scopes--
		left := []string{}
		for _, s := range secrets(&d.Phases[x.phase], x.phase) {
			if !x.b.found(s) {
				left = append(left, s)
			}
		}
		a.Kind, a.Targets = actScope, []int{0}
		tells := 1
		if f.st.spec["scope"] {
			tells = 2
		}
		var told []string
		for i := 0; i < tells && len(left) > 0; i++ {
			k := x.roll(0, len(left)-1)
			x.discover(f, left[k], now)
			told = append(told, secret(left[k]))
			left = append(left[:k], left[k+1:]...)
		}
		if len(told) == 0 {
			a.Name = "Nothing new"
			x.say(f.Name+": nothing more to find here", now)
		} else {
			a.Name = "Scope"
		}
		x.deed(a)
	default: // the spells after the first five (bsx_spells.go)
		x.cast(e, d, f, who, &a, spell, now, part)
	}
	f.Ready = now.Add(atbOf(f, now))
	what := f.Name + ": " + a.Name
	if a.Amount > 0 {
		what += fmt.Sprintf(" %d", a.Amount)
	}
	return what, nil
}

// reward: the victory's shards and the boss's own item, once (locked); an
// escape gives those who did something a third of a victory's base and
// share, no bonus, no win, no item.
func (x *battle) reward(e *bossEvent, d *bossDef, won bool) {
	if x.won != nil {
		return
	}
	x.won = map[string]battleReward{}
	type one struct {
		voter string
		f     *fighter
		share int
	}
	var all []one
	total := 0
	for v, f := range x.f {
		if !f.In {
			continue
		}
		s := f.dealt + f.healed/2
		if !won && s == 0 {
			continue
		}
		all = append(all, one{v, f, s})
		total += s
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].share > all[j].share || all[i].share == all[j].share && all[i].f.id < all[j].f.id
	})
	a := x.arm
	a.mu.Lock()
	defer a.mu.Unlock()
	b := a.Base
	bonus := []int{10, 5, 3}
	scale := shardScale(e.level())
	for i, o := range all {
		n := b.ShardsWin
		if total > 0 {
			n += b.ShardsShare * o.share / total
		}
		n = int(float64(n)*scale + 0.5)
		if !won {
			n /= 3
		} else if i < len(bonus) {
			n += bonus[i]
		}
		if o.f.st.spec["lucky"] {
			n = n * 3 / 2
		}
		r := a.record(o.f.Name)
		r.Shards += n
		if won {
			r.Wins++
		}
		x.won[o.voter] = battleReward{Shards: n}
	}
	// XP for everyone in it: being there, what they did (by the best one's),
	// a victory; the levels it brings on the news line
	best := 0
	for _, f := range x.f {
		if f.In {
			best = max(best, f.dealt+f.healed/2)
		}
	}
	for v, f := range x.f {
		if !f.In {
			continue
		}
		did := 0.0
		if best > 0 {
			did = float64(f.dealt+f.healed/2) / float64(best)
		}
		r := a.record(f.Name)
		n := fightXP(e.level(), r.level(), did, won)
		up := r.gainXP(n)
		w := x.won[v]
		w.XP, w.Up = n, up
		x.won[v] = w
		if up > 0 && x.b.ticker != nil {
			x.b.ticker.add(fmt.Sprintf("%s reached level %d!", f.Name, r.level()))
		}
	}
	if di := a.item(d.Drop); di >= 0 && won { // its own item: to one who has not got it, by what they did
		weight := 0
		for _, o := range all {
			if !a.owns(a.record(o.f.Name), di) {
				weight += o.share + 1
			}
		}
		if weight > 0 {
			r := x.roll(1, weight)
			for _, o := range all {
				rec := a.record(o.f.Name)
				if a.owns(rec, di) {
					continue
				}
				if r -= o.share + 1; r <= 0 {
					rec.Owned = append(rec.Owned, a.Gear[di].ID)
					rec.Drops = append(rec.Drops, a.Gear[di].Name)
					w := x.won[o.voter]
					w.Drop = di + 1
					x.won[o.voter] = w
					if x.b.ticker != nil {
						x.b.ticker.add(fmt.Sprintf("%s found the %s!", o.f.Name, a.Gear[di].Name))
					}
					break
				}
			}
		}
	}
	if e.Done != "" { // a rush over: with what its bosses before paid
		for v, r := range x.runWon {
			w := x.won[v]
			w.Shards, w.XP, w.Up = w.Shards+r.Shards, w.XP+r.XP, w.Up+r.Up
			if w.Drop == 0 {
				w.Drop = r.Drop
			}
			x.won[v] = w
		}
	}
	a.saveHeroes()
}

// nextStage: a rush's next boss (the last one fell, locked): what that one
// was worth paid, the fight's state for a new boss, everyone in the fight
// a quarter of their HP and MP back (those knocked out on their feet with
// it), statuses gone, the next one's first move after rushPause.
func (x *battle) nextStage(e *bossEvent, now time.Time) {
	if x.stage >= 0 && x.stage < e.Stage && x.stage < len(e.Rush) {
		x.won = nil
		x.reward(e, e.stageDef(x.stage), true)
		if x.runWon == nil {
			x.runWon = map[string]battleReward{}
		}
		for v, w := range x.won {
			r := x.runWon[v]
			r.Shards, r.XP, r.Up = r.Shards+w.Shards, r.XP+w.XP, r.Up+w.Up
			if w.Drop != 0 {
				r.Drop = w.Drop
			}
			x.runWon[v] = r
		}
		x.won = nil
	}
	x.stage = e.Stage
	x.phase, x.partsOf, x.parts = -1, -1, [3]int{}
	x.charge, x.chargeOf, x.chargeTo, x.stagger, x.barrier, x.barHits = "", 0, 0, false, "", 0
	x.hex = bossHex{} // (the spells on the last boss)
	x.marked, x.queued, x.lastEl, x.breath = 0, "", 0, time.Time{}
	x.exposed, x.seared, x.countered = time.Time{}, time.Time{}, time.Time{}
	x.next = now.Add(rushPause)
	for _, f := range x.f {
		f.dealt, f.healed, f.threat = 0, 0, 0
		if !f.In {
			continue
		}
		if f.st.spec["taunt"] {
			f.threat = 50
		}
		if !f.KO.IsZero() {
			f.KO, f.HP = time.Time{}, 0
		}
		f.HP = min(f.st.HP, f.HP+max(1, f.st.HP/4))
		f.MP = min(f.st.MP, f.MP+f.st.MP/4)
		f.poison, f.silence, f.slow, f.blind, f.Guard = time.Time{}, time.Time{}, time.Time{}, time.Time{}, false
		f.Ready = now.Add(rushPause / 3)
	}
	x.say(fmt.Sprintf("Next: %s! (%d of %d)", strings.ToUpper(e.Name), e.Stage+1, len(e.Rush)), now)
}

// intel: what is known of the phase, in two lines of 28.
func intel(found []bossFound, k int) [2]string {
	prefix := fmt.Sprintf("%d:", k)
	var words []string
	for _, f := range found {
		if strings.HasPrefix(f.What, prefix) {
			words = append(words, secret(f.What))
		}
	}
	var out [2]string
	l := 0
	for _, w := range words {
		for l < 2 && len(out[l])+len(w)+2 > 28 && out[l] != "" {
			l++
		}
		if l == 2 {
			break
		}
		if out[l] != "" {
			out[l] += ", "
		}
		out[l] += w
	}
	return out
}

// packet: the fight as one player sees it, on the live channel ("NPB4"):
//
//	0   "NPB4"
//	4   phase: 0 no boss, 1 coming, 2 fighting, 3 defeated, 4 escaped
//	5   the player: 0 in the armory, 1 ready, 2 waiting, 3 knocked out
//	6   the boss's HP as 0-255; 7 flags: 1 raging, 2 gathering power, 4 its
//	    music on the radio's station 255, 8 a barrier against blows, 16
//	    against magic, 32 exposed, 64 regenerating, 128 staggered
//	8   its HP, 12 its HP at the start (32 bits)
//	16  the newest deed's number (16 bits), 18 potions, 19 tonics, 20 scopes,
//	    21 its phase (1-4), 22 of how many, 23 the charge's break (0-255)
//	24  its name (16), 40 its phase's name (14), 54 the barrier's hits left
//	56  the party: 4 x 24: there (0/1), hero, state (1 up, 2 knocked out,
//	    3 guarding, 4 in the armory), the bar (0-255), HP, its most, MP, its
//	    most (16 bits each), statuses (1 poison, 2 silence, 4 slow, 8 marked,
//	    16 blind),
//	    role (1 tank, 2 healer, 3 damage, 4 support), the name (10)
//	152 the deeds: 6 x 20, oldest first: number (16 bits), who (a place in
//	    the party, 6 not shown, 7 the boss), what (act*), on whom (bits 0-3
//	    places, bit 7 the boss), flags (flag*; actStatus: the status), how
//	    much (16 bits), the name (12); flag 128 a miss (blind), on a sweep
//	    the brink (everyone to 1 HP)
//	272 a line for the top window (48; the program scrolls a long one)
//	320 what is known of the phase: 2 lines of 28
//	376 after a victory: the player's damage (32 bits), 380 their place
//	    among the hitters, 381 how many hit it, 382 the shards they won (16
//	    bits), 384 the item they found (the catalog's + 1)
//	385 the armory: the hero, the weapon, the armour, the charm (the
//	    catalog's + 1), 389 the level the player fights on, 390 the player's
//	    shards (16 bits), 392 what
//	    they own (a bit per item, 8 bytes)
//	400 the boss's parts in this phase: their number (0-3), then 3 x 11:
//	    name (8), HP as 0-255 (0 broken), role (0 heals the core, 1 shields
//	    it from blows, 2 from magic, 3 casts), place on its picture (0 left,
//	    1 right, 2 top, 3 bottom); a deed on a part: on whom bits 4-6
//	434 after the fight: the XP the player won (16 bits)
//	487 the spells on the boss: 1 poisoned, 2 slowed, 4 silenced
//	500 the spells the player wears (4: their ids, bsx_spells.go; 255 none)
func (x *battle) packet(name, addr string) []byte {
	x.mu.Lock()
	defer x.mu.Unlock()
	now := x.now()
	e, ph := x.step(now)
	out := make([]byte, battlePacket)
	copy(out, "NPB4")
	text := func(at, n int, s string) {
		s = viewChars(s)
		if len(s) > n {
			s = s[:n]
		}
		for i := 0; i < n; i++ {
			out[at+i] = ' '
		}
		copy(out[at:], s)
	}
	text(24, 16, "")
	text(40, 14, "")
	text(272, 48, "")
	x.bossOut(out, e, ph)
	text(320, 56, "")
	for i := 0; i < battleSlots; i++ {
		text(56+i*24+12, 10, "")
	}
	for i := 0; i < battleActs; i++ {
		text(152+i*20+8, 12, "")
	}
	out[4] = map[string]byte{"coming": 1, "here": 2, "defeated": 3, "escaped": 4}[ph]
	voter := name + "@" + addr
	// the wardrobe: no boss, or not yet, or a fight they were not in: the
	// armory (phase 1), their hero first, their stats on the top line
	if was := x.f[voter]; e == nil || ph == "coming" || (ph == "defeated" || ph == "escaped") && (was == nil || !was.In || now.Sub(e.DoneAt) > battleAfter) {
		me := x.fighter(voter, name, now)
		me.Seen = now
		if !me.In { // its stats as they are now (a level since, gear changed)
			even := x.evenLevel()
			x.arm.mu.Lock()
			r := x.arm.record(me.Name)
			me.st = x.arm.statsOf(r, fightLevel(r, even))
			x.arm.mu.Unlock()
			me.HP, me.MP = me.st.HP, me.st.MP
		}
		out[4] = 1
		s := me.st // the top line (48): when it comes, the stats as far as they go
		line := ""
		if ph == "coming" {
			line = "It comes " + e.Start.Format("Mon 15:04") + ". "
		}
		for i, v := range []string{s.Class, fmt.Sprintf("HP %d", s.HP), fmt.Sprintf("MP %d", s.MP), fmt.Sprintf("STR %d", s.Str), fmt.Sprintf("MAG %d", s.Mag),
			fmt.Sprintf("DEF %d", s.Def), fmt.Sprintf("MDEF %d", s.MDef), fmt.Sprintf("SPD %d", s.Spd)} {
			if i > 0 {
				v = " " + v
			}
			if len(line)+len(v) > 48 {
				break
			}
			line += v
		}
		text(272, 48, line)
		if ph == "coming" { // the boss it will be (no HP: none shown)
			text(24, 16, strings.ToUpper(e.Name))
			binary.LittleEndian.PutUint32(out[8:], uint32(e.HP))
			binary.LittleEndian.PutUint32(out[12:], uint32(e.HP))
			out[6] = 255
		}
		x.slotOut(out, 0, me, now, text)
		x.armoryOut(out, me)
		return out
	}
	d := x.b.defOf(e)
	text(24, 16, strings.ToUpper(e.Name))
	binary.LittleEndian.PutUint32(out[8:], uint32(e.Left))
	binary.LittleEndian.PutUint32(out[12:], uint32(e.HP))
	if e.HP > 0 {
		out[6] = byte((e.Left*255 + e.HP - 1) / e.HP)
	}
	k := max(0, x.phase)
	if x.phase < 0 {
		k = d.phaseAt(e.Left, e.HP)
	}
	out[21], out[22] = byte(k+1), byte(len(d.Phases))
	if e.rush() { // a rush: its boss now (0 the first), of how many
		out[436], out[437] = byte(e.Stage), byte(len(e.Rush))
	}
	text(40, 14, d.Phases[k].Name)
	if raging(e, now) {
		out[7] |= 1
	}
	if x.charge != "" {
		out[7] |= 2
		if x.chargeTo > 0 { // (at least 1: the program knows it can be broken)
			out[23] = byte(max(1, min(255, x.chargeOf*255/x.chargeTo)))
		}
	}
	if m, mark := x.b.music(); m != "" { // its song, and which (a rush's boss with its own: another)
		out[7] |= 4
		out[504] = mark
	}
	switch x.barrier {
	case "physical":
		out[7] |= 8
	case "magic":
		out[7] |= 16
	}
	out[54] = byte(max(0, x.barHits))
	out[487] = x.hexFlags(now) // the players' spells on it (bsx_spells.go)
	if now.Before(x.exposed) {
		out[7] |= 32
	}
	if d.Phases[k].Regen > 0 && !now.Before(x.seared) {
		out[7] |= 64
	}
	if x.stagger {
		out[7] |= 128
	}
	if k == x.partsOf { // its parts: 400 the number; 3 x 11: name (8), HP 0-255, role, place
		ps := d.Phases[k].Parts
		out[400] = byte(len(ps))
		for i, pt := range ps {
			q := 401 + i*11
			text(q, 8, pt.Name)
			if full := max(1, pt.HP*e.HP/1000); pt.HP > 0 && x.parts[i] > 0 { // (its HP per 1000 of the boss's)
				out[q+8] = byte(min(255, max(1, x.parts[i]*255/full)))
			}
			out[q+9] = map[string]byte{"heal": 0, "shield": 1, "ward": 2, "cast": 3}[pt.Role]
			out[q+10] = map[string]byte{"left": 0, "right": 1, "top": 2, "bottom": 3}[pt.Pos]
		}
	}
	il := intel(e.Found, k)
	text(320, 28, il[0])
	text(348, 28, il[1])
	if ph == "escaped" { // its results: the shards and XP an escape gives, the time
		text(272, 48, "It escaped! A: to the armory")
		if w, ok := x.won[voter]; ok {
			binary.LittleEndian.PutUint16(out[382:], uint16(w.Shards))
			binary.LittleEndian.PutUint16(out[434:], uint16(min(w.XP, 65535)))
			fightOver(out, e, w, x.arm, x.f[voter])
		}
		return out
	}
	me := x.f[voter]
	if ph == "here" {
		me = x.fighter(voter, name, now)
		me.Seen = now
	}
	// the party: the player first, then the others (in the fight first)
	var party []*fighter
	if me != nil {
		party = append(party, me)
	}
	var others []*fighter
	for _, f := range x.f {
		if f != me && x.active(f, now) {
			others = append(others, f)
		}
	}
	sort.Slice(others, func(i, j int) bool {
		if others[i].In != others[j].In {
			return others[i].In
		}
		return others[i].id < others[j].id
	})
	party = append(party, others...)
	var view [battleSlots]int
	slot := map[int]int{}
	for i, f := range party {
		if i == battleSlots {
			break
		}
		view[i], slot[f.id] = f.id, i
		x.slotOut(out, i, f, now, text)
	}
	x.view[voter] = view
	// the deeds, in this player's places
	acts := x.acts
	if len(acts) > battleActs {
		acts = acts[len(acts)-battleActs:]
	}
	if len(acts) > 0 {
		binary.LittleEndian.PutUint16(out[16:], uint16(acts[len(acts)-1].Seq))
	}
	for i, a := range acts {
		p := 152 + i*20
		binary.LittleEndian.PutUint16(out[p:], uint16(a.Seq))
		switch s, ok := slot[a.Who]; {
		case a.Who == -1:
			out[p+2] = 7
		case ok:
			out[p+2] = byte(s)
		default:
			out[p+2] = 6
		}
		out[p+3] = byte(a.Kind)
		for _, t := range a.Targets {
			if t == 0 {
				out[p+4] |= 0x80
			} else if t >= partTarget && t < partTarget+3 {
				out[p+4] |= 0x10 << (t - partTarget)
			} else if s, ok := slot[t]; ok {
				out[p+4] |= 1 << s
			}
		}
		out[p+5] = byte(a.Flags)
		binary.LittleEndian.PutUint16(out[p+6:], uint16(min(a.Amount, 65535)))
		label := a.Name
		if f := x.byID[a.Who]; f != nil && (a.Kind == actKO || a.Kind == actBack) && label == "" {
			label = f.Name
		}
		text(p+8, 12, label)
	}
	// the player: state, items, the armory
	line := ""
	if me != nil {
		out[18], out[19], out[20], out[438] = byte(me.Potions), byte(me.Drops), byte(me.Scopes), byte(me.Phoenix)
		switch {
		case !me.In:
			out[5] = 0
			line = d.Hint
		case !me.KO.IsZero():
			out[5] = 3
			line = lineKO
			if len(x.up(now)) == 0 {
				line = lineFallen
			}
		case now.Before(me.Ready):
			out[5] = 2
		default:
			out[5] = 1
		}
		x.armoryOut(out, me)
	}
	if x.charge != "" {
		line = strings.ToUpper(e.Name) + " gathers power!"
		if x.chargeTo > 0 {
			line += fmt.Sprintf(" Break it: %d", max(0, x.chargeTo-x.chargeOf))
		}
	}
	if now.Sub(x.tellAt) < battleSay {
		line = x.tell
	}
	if line == "" && me != nil && me.In && il[0] != "" {
		line = "Known: " + il[0]
		if il[1] != "" {
			line += ", " + il[1]
		}
	}
	if ph == "defeated" {
		line = "VICTORY! A: to the armory"
		_, _, hs := x.b.snapshot()
		for i, h := range hs {
			if me != nil && h.Name == me.Name {
				if h.HP < 65536 { // the damage dealt: 16 bits, or thousands (378 = 1)
					binary.LittleEndian.PutUint16(out[376:], uint16(h.HP))
				} else {
					binary.LittleEndian.PutUint16(out[376:], uint16(min(h.HP/1000, 65535)))
					out[378] = 1
				}
				out[380] = byte(i + 1)
			}
		}
		out[381] = byte(min(255, len(hs)))
		if w, ok := x.won[voter]; ok {
			binary.LittleEndian.PutUint16(out[382:], uint16(w.Shards))
			out[384] = byte(w.Drop)
			binary.LittleEndian.PutUint16(out[434:], uint16(min(w.XP, 65535)))
			fightOver(out, e, w, x.arm, me)
			if w.Up > 0 && me != nil { // a level gained: on the top line
				if r, ok := x.arm.peek(me.Name); ok {
					line = fmt.Sprintf("VICTORY! Level %d! A: to the armory", r.level())
				}
			}
		}
	}
	text(272, 48, line)
	return out
}

// slotOut: a fighter at place i of the packet's party (locked): there, hero
// (its colours in bits 2-3), state, bar, HP, MP, statuses, role, name.
func (x *battle) slotOut(out []byte, i int, f *fighter, now time.Time, text func(at, n int, s string)) {
	p := 56 + i*24
	out[p], out[p+1] = 1, byte(f.Hero|f.Look<<2)
	switch {
	case !f.In:
		out[p+2] = 4
	case !f.KO.IsZero():
		out[p+2] = 2
	case f.Guard:
		out[p+2] = 3
	default:
		out[p+2] = 1
	}
	bar := 255
	if left := f.Ready.Sub(now); left > 0 {
		bar = 255 - int(left*255/atbOf(f, now))
	}
	if !f.KO.IsZero() || !f.In {
		bar = 0
	}
	out[p+3] = byte(max(0, bar))
	binary.LittleEndian.PutUint16(out[p+4:], uint16(max(0, f.HP)))
	binary.LittleEndian.PutUint16(out[p+6:], uint16(f.st.HP))
	binary.LittleEndian.PutUint16(out[p+8:], uint16(max(0, f.MP)))
	binary.LittleEndian.PutUint16(out[p+10:], uint16(f.st.MP))
	st := 0
	if now.Before(f.poison) {
		st |= stPoison
	}
	if now.Before(f.silence) {
		st |= stSilence
	}
	if now.Before(f.slow) {
		st |= stSlow
	}
	if x.marked == f.id {
		st |= stMark
	}
	if now.Before(f.blind) {
		st |= stBlind
	}
	if now.Before(f.haste) {
		st |= stHaste
	}
	if now.Before(f.regen) {
		st |= stRegen
	}
	out[p+12] = byte(st)
	out[p+13] = byte(f.st.role())
	text(p+14, 10, f.Name)
}

// armoryOut: the player's armory in the packet: hero, gear, shards, what
// they own (385-399).
func (x *battle) armoryOut(out []byte, me *fighter) {
	a := x.arm
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.record(me.Name)
	out[385] = byte(me.Hero | me.Look<<2)
	for s, id := range r.Gear {
		if i := a.item(id); i >= 0 {
			out[386+s] = byte(i + 1)
		}
	}
	out[389] = byte(me.st.Level)
	binary.LittleEndian.PutUint16(out[390:], uint16(min(r.Shards, 65535)))
	for i := range a.Gear {
		if i < 64 && a.owns(r, i) {
			out[392+i/8] |= 1 << (i % 8)
			out[440+i/2] |= byte(min(refineMax, r.Refine[a.Gear[i].ID]) << (4 * (i % 2)))
		}
	}
	for k := 0; k < spCount; k++ { // the spells: owned after the gear's bits, the worn ones at 500
		if i := len(a.Gear) + k; i < 64 && ownsSpell(r, k) {
			out[392+i/8] |= 1 << (i % 8)
		}
	}
	for s := 0; s < spellSlots; s++ {
		out[500+s] = 255
	}
	for s, k := range wornSpells(r) {
		out[500+s] = byte(k)
	}
	armoryStats(out, me.st)
	if need := levelNeed(r.level()); need > 0 && r.level() < 99 {
		out[486] = byte(min(100, r.XP*100/need)) // towards the next level, in per cent
	}
}

// fighters: the names in the fight now (the admin page).
func (x *battle) fighters() []string {
	x.mu.Lock()
	defer x.mu.Unlock()
	now := x.now()
	var fs []*fighter
	for _, f := range x.f {
		if x.active(f, now) {
			fs = append(fs, f)
		}
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].id < fs[j].id })
	var out []string
	for _, f := range fs {
		s := fmt.Sprintf("%s HP %d MP %d", f.Name, f.HP, f.MP)
		switch {
		case !f.In:
			s = f.Name + " in the armory"
		case !f.KO.IsZero():
			s = f.Name + " knocked out"
		}
		out = append(out, s)
	}
	return out
}

// battleDoc: the boss's program, the boss's frames ("NPF1") and the
// armory's catalog ("NPE1").
type battleDoc struct {
	Name   string
	Title  string   // the program's name in the BIOS ("": "Fight " + Name)
	Stages [][]byte // a rush: each boss's "NPF1", parts 7 on (battle.s nextboss)
	Scene  []byte   // the battlefield ("NPS1", bsx_bossart.go), nil: the drawn one
	Duel   bool     // the arena's duel (bsx_duel.go): the program in its duel mode
	Stage  int      // the rush's boss Boss is
	Boss   []byte   // "NPF1" (bossFight), nil: the seraph
	Gear   []byte   // "NPE1" (armory.catalog), nil: the default one
}

const (
	battleDocOff = 0x7F80 // the document ($80:FF80, battle.s DOC), the header after it
	bossFightW   = 200    // the boss on the left of the fight
	bossFightH   = 136
	bossFightPal = 4 // BG palettes 1-4 (5-6 the battlefield, 7 the marble)
)

// The fight's graphics (bsxview/battle_art.py from concept art):
// the program fetches them from fast channels when it starts (about 75 KB/s;
// in the program's file they would take half a minute at the BIOS's pace).
//
//go:embed bsxview/art/scene.bin bsxview/art/scene_space.bin bsxview/art/scene_cave.bin bsxview/art/scene_seraph.bin bsxview/art/scene_abyssal.bin bsxview/art/heroes.bin bsxview/art/fx1.bin bsxview/art/fx2.bin bsxview/art/sound.bin
//go:embed bsxview/art/boss_seraph.bin bsxview/art/boss_abyssal.bin
var battleArt embed.FS

func artFile(name string) []byte {
	b, _ := battleArt.ReadFile("bsxview/art/" + name)
	return b
}

// bossArts: the bosses the admin can pick (their "NPF1": idle, attack).
var bossArts = []struct{ Key, Label string }{
	{"seraph", "Seraph Vorn (winged)"},
	{"abyssal", "Abyssal Throne (tentacles)"},
}

func bossArt(key string) []byte {
	for _, a := range bossArts {
		if a.Key == key {
			return artFile("boss_" + key + ".bin")
		}
	}
	return nil
}

// bossFrames: an "NPF1" of one frame from an uploaded picture (transparent
// where a PNG is).
func bossFrames(src []byte) ([]byte, error) {
	b, err := snesSprite(src, bossFightW, bossFightH, bossFightPal)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 16, 16+len(b))
	copy(out, "NPF1")
	out[4] = 1
	out[6], out[7] = 16, 0
	return append(out, b...), nil
}

// bossFrame: frame f of an "NPF1" (its "NPI2"), nil when there is none.
func bossFrame(b []byte, f int) []byte {
	if len(b) < 16 || string(b[:4]) != "NPF1" || f >= int(b[4]) || f > 1 {
		return nil
	}
	off, end := int(binary.LittleEndian.Uint16(b[6+f*2:])), len(b)
	if f+1 < int(b[4]) {
		end = int(binary.LittleEndian.Uint16(b[8+f*2:]))
	}
	if off < 16 || off > end || end > len(b) {
		return nil
	}
	return b[off:end]
}

// bossFramesValid: an "NPF1" of one or two pictures, at most 25 x 18 tiles
// (battle.s places them on BG1) and 511 tiles together.
func bossFramesValid(b []byte) bool {
	if len(b) < 16 || string(b[:4]) != "NPF1" || b[4] < 1 || b[4] > 2 {
		return false
	}
	tiles := 0
	for f := 0; f < int(b[4]); f++ {
		p := bossFrame(b, f)
		if !picValid(p) || int(p[4])*8 > bossFightW || int(p[5])*8 > bossFightH+8 {
			return false
		}
		tiles += int(binary.LittleEndian.Uint16(p[6:]))
	}
	return tiles <= 511
}

// battleFile: the program (32 KiB): "NPB3", the first of its seven fast
// channels (the battlefield, the heroes, the sound (battle_sound.py: the
// SPC700 driver and its samples, up to 64 KB), two parts of effects, the
// boss, the armory's catalog) and their number at DOC; the code to its end
// (at least the BIOS's least), then the document and the header.
func battleFile(d *battleDoc, now time.Time, fast *fastStore) ([]bsxPart, int) {
	img := make([]byte, len(bsxBattle))
	copy(img, bsxBattle)
	boss := d.Boss
	if !bossFramesValid(boss) {
		boss = artFile("boss_seraph.bin")
	}
	gear := d.Gear
	if len(gear) < 16 || string(gear[:4]) != "NPE1" {
		gear = (&armory{Gear: defaultGear}).catalog()
	}
	heroes := artFile("heroes.bin")
	if n := 16 + 384*32; len(heroes) >= n+128 { // the heroes in their four colours each, after the part (the wardrobe)
		heroes = append(append([]byte(nil), heroes...), heroLooks(heroes[n:n+128])...)
	}
	scene := d.Scene
	if !sceneValid(scene) {
		scene = artFile("scene.bin")
	}
	fx2 := artFile("fx2.bin")
	if d.Duel { // the duel's own effects in its place (bsx_duelfx.go; main checks them at the start)
		f, err := duelFX()
		if err != nil {
			panic("the duel's effects: " + err.Error())
		}
		fx2 = f
	}
	parts := [][]byte{scene, heroes, artFile("sound.bin"), artFile("fx1.bin"), fx2, boss, gear}
	for _, s := range d.Stages {
		if !bossFramesValid(s) {
			s = artFile("boss_seraph.bin")
		}
		parts = append(parts, s)
	}
	key := "" // (the parts' own: put makes it)
	if d.Duel {
		key = duelPartsKey + blocksKey(parts) // the arena's: a player fetching them is in its lobby (duelHall.arrive)
	}
	base := fast.put(key, parts)
	doc := img[battleDocOff:]
	copy(doc, "NPB3")
	binary.LittleEndian.PutUint16(doc[4:], base)
	doc[6], doc[7] = byte(len(parts)), byte(d.Stage)
	if d.Duel {
		doc[8] = 1 // the duel's mode (battle.s DOC + 8)
	}
	binary.LittleEndian.PutUint16(doc[10:], bossArtID(boss))  // the boss it has (battle.s BOSSID)
	binary.LittleEndian.PutUint16(doc[12:], bossArtID(scene)) // its battlefield (battle.s SCENEID)
	end := battleDocOff
	for end > 0 && img[end-1] == 0 {
		end--
	}
	end = max(viewMinFirst+0x800, (end+15)&^15) // the BIOS's race: not too short a download
	title := d.Title
	if title == "" {
		title = "Fight " + d.Name
	}
	bsxProgramHeader(img, title, now)
	return []bsxPart{{0, img[:end]}, {battleDocOff, img[battleDocOff:]}}, len(img)
}

// The top line for one knocked out, and for a party that has fallen (the
// packet's line holds 48 characters: TestOneLife checks them whole).
const (
	lineKO     = "Knocked out: a Phoenix Down or Life revives you."
	lineFallen = "The party has fallen. Fight it when it returns."
)

// bossArtID: a boss's look ("NPF1"), or a battlefield ("NPS1"), as 16 bits
// (never 0): the program compares the one it has (its document's bytes
// 10-11, 12-13) with the fight's (the packet's 492-493, 496-497).
func bossArtID(f []byte) uint16 {
	h := fnv.New32a()
	h.Write(f)
	v := h.Sum32()
	id := uint16(v ^ v>>16)
	if id == 0 {
		id = 1
	}
	return id
}

// bossOut: the boss the fight shows now (the packet's 492-495): its look's
// id and a fast channel with it alone, so a program that has another (one
// opened before the boss came, or for another boss) fetches it (battle.s
// stagenew, nextboss); none (0) when there is no boss, or no channel.
func (x *battle) bossOut(out []byte, e *bossEvent, ph string) {
	if e == nil || x.b == nil || ph == "" {
		return
	}
	f := x.b.frames(e)
	if !bossFramesValid(f) {
		f = artFile("boss_seraph.bin")
	}
	id := bossArtID(f)
	binary.LittleEndian.PutUint16(out[492:], id)
	binary.LittleEndian.PutUint16(out[494:], x.fast.put(fmt.Sprintf("bossart:%04x:%d", id, len(f)), [][]byte{f}))
	// its battlefield (496-499: its id, a channel with it): a rush's next
	// boss on its own arena (the user 2026-11-29: "fixa så den byter arena
	// med"), a program opened before its boss came on its boss's
	s := x.b.sceneFor(e)
	sid := bossArtID(s)
	binary.LittleEndian.PutUint16(out[496:], sid)
	binary.LittleEndian.PutUint16(out[498:], x.fast.put(fmt.Sprintf("scene:%04x:%d", sid, len(s)), [][]byte{s}))
}
