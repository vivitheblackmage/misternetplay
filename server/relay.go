package main

// Lobby and relay (SPEC.md 7, "Server and lobby").
//
// A host opens a room (its own random id) with a game; a join picks a room from
// the list, or asks for "*" to get the oldest waiting room with the same game.
// Once a room has both, the server sends each side the other's name, public and
// local address and a random token (PEER), and they try to reach each other
// directly (UDP hole punching). Session packets sent to the server are relayed
// to the other side of the room, so play works even when hole punching fails.
//
// Control packets: "NPS1 " + fields separated by tabs.
//   REG  key room role name local core md5 game  -> OK role state room | ERR text
//   BYE  key room role
//   server -> client: PEER name public local token
//
// ao486 rooms (and only those) are different: up to eight members on one
// virtual LAN with the server as their switch (ethswitch.go, SPEC.md 15.6).

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	ctrlPrefix  = "NPS1 "
	peerTimeout = 15 * time.Second // a place is free again after this much silence
	maxRooms    = 256
)

type member struct {
	addr  *net.UDPAddr
	seen  time.Time
	name  string
	local string // the client's own idea of its address (LAN)
	card  string // its member number when its REG had a good ticket (the history follows the card)
}

func (m *member) live(now time.Time) bool { return m.addr != nil && now.Sub(m.seen) < peerTimeout }

type room struct {
	id, core, md5, game string
	created             time.Time
	host, join          member
	token               string     // set when host and join are paired
	sw                  *ethSwitch // ao486: the room's switch and its members (host and join unused but host)
	paired              time.Time  // when the match began (the history); zero: no match
	relayed             int        // packets the server relayed in it
}

type binding struct {
	room *room
	host bool
}

type relay struct {
	key   string
	nonce []byte   // the secret h1's nonces come from (tlsport.go), new at each start
	udp   *udpConn // answers each player from the address it asked (udp_local.go)
	mu    sync.Mutex
	rooms map[string]*room
	by    map[string]binding // addr -> room/role
	hist  *history           // the match log (SPEC.md 7, History); nil: none
	mem   *members           // member cards (SPEC.md 7, Members); nil: names as they come
	guard *keyGuard          // wrong keys per address (limits.go): HTTP's; the relay gives it its own table
	said  *rateLimiter       // a source's wrong key in the log once in 10 minutes
}

// endMatch: a paired room's match is over (locked): to the history, which
// only queues it.
func (r *relay) endMatch(rm *room, why string, now time.Time) {
	if rm.paired.IsZero() {
		return
	}
	if r.hist != nil {
		from := ""
		if rm.host.addr != nil {
			from = rm.host.addr.IP.String()
		}
		ev := histEvent{T: now, Ev: "match", Core: rm.core, MD5: rm.md5, Game: rm.game,
			P: []string{rm.host.name, rm.join.name}, Start: rm.paired, Sec: int(now.Sub(rm.paired) / time.Second),
			Relay: rm.relayed, End: why, from: from}
		if rm.host.card != "" || rm.join.card != "" {
			ev.M = []string{rm.host.card, rm.join.card}
		}
		r.hist.add(ev)
	}
	rm.paired, rm.relayed = time.Time{}, 0
}

type outgoing struct {
	to  *net.UDPAddr
	msg string
}

func newRelay(key string, conn *net.UDPConn) *relay {
	n := make([]byte, 32)
	if _, err := rand.Read(n); err != nil {
		panic("no random numbers: " + err.Error())
	}
	return &relay{key: key, nonce: n, udp: newUDPConn(conn), rooms: map[string]*room{}, by: map[string]binding{}, guard: newKeyGuard(),
		said: newRateLimiter(1, wrongKeyWindow)}
}

// ctrlText: a control answer as SPEC 7 has it, fields apart by tabs: "ERR"
// is a field of its own and the reason the next ("ERR\tno room with this
// game"); Main and Mesen read it so (it went "ERR no room ..." until
// 2026-11-24, and neither showed the reason).
func ctrlText(text string) string {
	if strings.HasPrefix(text, "ERR ") {
		return "ERR\t" + text[4:]
	}
	return text
}

// roomsFrom: the rooms an address hosts now (locked; an IPv6 address by its
// /64, limits.go), ao486's switch rooms too.
func (r *relay) roomsFrom(from *net.UDPAddr, now time.Time) int {
	a := addrKey(from.IP.String())
	n := 0
	for _, o := range r.rooms {
		if o.host.live(now) && addrKey(o.host.addr.IP.String()) == a {
			n++
		}
	}
	return n
}

// cleanField keeps printable ASCII without tabs, at most max bytes.
func cleanField(s string, max int) string {
	var b strings.Builder
	for i := 0; i < len(s) && b.Len() < max; i++ {
		if c := s[i]; c >= 0x20 && c < 0x7f {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// nameMax: a player's name, at most (SPEC.md 7, "Names"): what the pages,
// the town and the boss fight's windows show whole.
const nameMax = 12

// cleanName: letters, digits, space and -_. ; at most nameMax (SPEC.md 7, "Names").
func cleanName(s string) string {
	var b strings.Builder
	for i := 0; i < len(s) && b.Len() < nameMax; i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(" -_.", c) >= 0 {
			b.WriteByte(c)
		}
	}
	n := strings.TrimSpace(b.String())
	if n == "" {
		return "player"
	}
	return n
}

func isHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func newToken() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (r *relay) peerMsg(other *member, token string) string {
	return ctrlPrefix + strings.Join([]string{"PEER", other.name, other.addr.String(), other.local, token}, "\t")
}

func (r *relay) bind(k string, rm *room, host bool) {
	if old, ok := r.by[k]; ok && (old.room != rm || old.host != host) {
		r.release(k, old)
	}
	r.by[k] = binding{rm, host}
}

// release frees a member's place (k: its address). A host leaving closes the
// room; in an ao486 room only the last member leaving does, and the others
// hear who is left.
func (r *relay) release(k string, b binding) []outgoing {
	rm := b.room
	if rm.sw != nil {
		delete(r.by, k)
		rm.sw.remove(k)
		if len(rm.sw.members) == 0 {
			delete(r.rooms, rm.id)
			return nil
		}
		if rm.host.addr != nil && rm.host.addr.String() == k { // the oldest member leads the room's listing
			var first *swMember
			for _, m := range rm.sw.members {
				if first == nil || m.joined < first.joined {
					first = m
				}
			}
			rm.host = member{first.addr, first.seen, first.name, "", ""}
		}
		return rm.sw.roster()
	}
	if b.host {
		r.endMatch(rm, "closed", time.Now())
		if rm.join.addr != nil {
			delete(r.by, rm.join.addr.String())
		}
		if rm.host.addr != nil {
			delete(r.by, rm.host.addr.String())
		}
		delete(r.rooms, rm.id)
		return nil
	}
	r.endMatch(rm, "bye", time.Now())
	if rm.join.addr != nil {
		delete(r.by, rm.join.addr.String())
	}
	rm.join = member{}
	rm.token = ""
	return nil
}

func (r *relay) control(pkt string, from *net.UDPAddr, now time.Time) []outgoing {
	reply := func(text string) []outgoing { return []outgoing{{from, ctrlPrefix + ctrlText(text)}} }
	f := strings.Split(strings.TrimRight(pkt[len(ctrlPrefix):], "\r\n"), "\t")
	if len(f) < 4 || (f[0] != "REG" && f[0] != "BYE") {
		return reply("ERR bad request")
	}
	// a wrong key over UDP locks nothing out (its source can be forged, and a
	// lockout could be aimed at someone else; limits.go); said once a while
	ip := from.IP.String()
	clear := subtle.ConstantTimeCompare([]byte(f[1]), []byte(r.key)) == 1 // (the key itself: an older MiSTer, Mesen)
	inClear := map[bool]string{true: " (the key in clear)", false: ""}[clear]
	keyOK, stale := r.regKey(f, ip, now) // the key, or h1: its HMAC with this address's nonce (tlsport.go)
	if stale {
		return reply("ERR nonce " + r.nonceFor(ip, now)) // (the MiSTer takes it and asks again)
	}
	if !keyOK {
		if r.said.allow(addrKey(ip)) {
			log.Printf("udp %s: wrong key", from)
		}
		return reply("ERR wrong key")
	}
	id, role := f[2], f[3]
	if role != "host" && role != "join" {
		return reply("ERR bad role")
	}
	k := from.String()

	if f[0] == "BYE" {
		if b, ok := r.by[k]; ok && b.room.id == id && b.room.sw != nil {
			if m, in := b.room.sw.members[k]; in {
				log.Printf("room %s: %s left", id, m.name)
			}
			return r.release(k, b)
		}
		if b, ok := r.by[k]; ok && b.room.id == id && b.host == (role == "host") {
			log.Printf("room %s: %s %s left", id, role, b.room.memberName(b.host))
			if b.host {
				r.endMatch(b.room, "closed", now)
			} else {
				r.endMatch(b.room, "bye", now)
			}
			r.release(k, b)
		}
		return nil
	}
	if len(f) != 9 && len(f) != 10 {
		return reply("ERR bad request")
	}
	// a member's REG has a 10th field, t=<ticket> (only to a server whose
	// hello said members): the member's own name; without it a member's name
	// shows with "~"; members only: no room without a card
	name, local := cleanName(f[4]), cleanField(f[5], 48)
	// the ticket as t=<ticket> (older MiSTers: in clear), or t2=<id>:<mac>
	// (H2c): its MAC keyed with the ticket's hash over the h1 nonce and the
	// packet without its key and ticket fields; only with h1 (the nonce comes
	// from there, so a t2 played again from elsewhere is told a nonce first)
	th, carded := "", len(f) == 10
	if carded {
		if strings.HasPrefix(f[9], "t2=") {
			if p := strings.Split(f[1], ":"); len(p) == 3 && p[0] == "h1" && r.mem != nil {
				if id, mac, ok := strings.Cut(f[9][3:], ":"); ok {
					th, _ = r.mem.ticketMAC(id, mac, p[1]+"\tNPS1 REG\t"+strings.Join(f[2:9], "\t"))
				}
			}
		} else if t := strings.TrimPrefix(f[9], "t="); t != "" {
			th = ticketHash(t)
			inClear += " (the ticket in clear)"
		}
	}
	card := ""
	if r.mem != nil {
		n, ok := r.mem.claimH(name, th)
		if !ok {
			if carded { // a card whose ticket the server does not know (a day gone): log in again
				return reply("ERR login: log in again (this server does not know the ticket)")
			}
			return reply("ERR members only: this server needs a member card")
		}
		name = n
		_, card, _ = r.mem.ticketMemberH(th)
	}
	// a carded REG's OK says whether the ticket was good: member, or login
	// (the MiSTer logs in again: the server started anew, or a day went by)
	answer := ""
	if carded {
		answer = "\tlogin"
		if card != "" {
			answer = "\tmember"
		}
	}
	core := cleanField(f[6], 16)
	sum := strings.ToLower(f[7])
	nameMax := 80
	if strings.EqualFold(core, "GB2P") {
		nameMax = 170 // "<game 1> + <game 2>", each up to 80 (SPEC.md 11.5)
	}
	game := cleanField(f[8], nameMax)
	// Game Boy 2P with two games: rom_md5 + rom2_md5, 64 hex digits (SPEC.md 11.5)
	if !(isHex(sum, 32) || (isHex(sum, 64) && strings.EqualFold(core, "GB2P"))) || core == "" {
		return reply("ERR bad request")
	}
	if isSwitchCore(core) {
		return r.controlSwitch(id, role, name, local, core, answer, from, now)
	}

	var rm *room
	if role == "host" {
		if !isHex(id, 8) {
			return reply("ERR bad room")
		}
		rm = r.rooms[id]
		if rm == nil {
			if len(r.rooms) >= maxRooms {
				return reply("ERR server full")
			}
			if r.roomsFrom(from, now) >= roomsPerAddr {
				return reply("ERR too many rooms from your address")
			}
			rm = &room{id: id, created: now}
			r.rooms[id] = rm
			log.Printf("room %s: %s opens it with %s (%s)%s", id, name, game, core, inClear)
		} else if rm.sw != nil {
			return reply("ERR room " + id + " already has a host")
		} else if rm.host.live(now) && rm.host.addr.String() != k {
			return reply("ERR room " + id + " already has a host")
		}
		rm.core, rm.md5, rm.game = core, sum, game
		if rm.host.addr != nil && rm.host.addr.String() != k {
			delete(r.by, rm.host.addr.String()) // the old host's address no longer speaks for the room
		}
		rm.host = member{from, now, name, local, card}
	} else {
		if id == "*" {
			if b, ok := r.by[k]; ok && !b.host {
				rm = b.room // already matched
			} else {
				var n int
				rm, n = r.match(core, sum, now)
				if n > 1 {
					// a join without a room goes only where there is no choice:
					// with several waiting rooms the player picks one (SPEC.md 7)
					return reply(fmt.Sprintf("ERR %d rooms with this game: pick one", n))
				}
			}
			if rm == nil {
				return reply("ERR no room with this game")
			}
		} else if rm = r.rooms[id]; rm == nil || rm.sw != nil || !rm.host.live(now) {
			return reply("ERR room is gone")
		}
		if rm.core != core || (rm.md5 != sum && !anyGame(core)) {
			return reply("ERR not the room's game")
		}
		if rm.join.live(now) && rm.join.addr.String() != k {
			return reply("ERR room is full")
		}
		if rm.join.addr == nil || rm.join.addr.String() != k {
			log.Printf("room %s: %s joins %s%s", rm.id, name, rm.host.name, inClear)
			r.endMatch(rm, "new", now)
			if rm.join.addr != nil {
				delete(r.by, rm.join.addr.String())
			}
			rm.token = ""
		}
		rm.join = member{from, now, name, local, card}
	}
	r.bind(k, rm, role == "host")

	me, other := &rm.host, &rm.join
	if role == "join" {
		me, other = other, me
	}
	if !other.live(now) {
		return reply(strings.Join([]string{"OK", role, "waiting", rm.id}, "\t") + answer)
	}
	out := reply(strings.Join([]string{"OK", role, "paired", rm.id}, "\t") + answer)
	if rm.token == "" {
		rm.token = newToken()
		rm.paired, rm.relayed = now, 0
		r.hist.seen(rm.host.name, rm.host.card)
		r.hist.seen(rm.join.name, rm.join.card)
		out = append(out, outgoing{other.addr, r.peerMsg(me, rm.token)}) // tell the waiting side now
	}
	return append(out, outgoing{from, r.peerMsg(other, rm.token)})
}

func (rm *room) memberName(host bool) string {
	if host {
		return rm.host.name
	}
	return rm.join.name
}

// anyGame: a core whose players need not run the same game. GBA with the
// wireless adapter (SPEC.md 13.5) is not lockstep: FireRed and LeafGreen talk.
// ao486 with its network card (SPEC.md 15.4): the room is a LAN, each player
// runs whatever PC software they like.
func anyGame(core string) bool {
	return strings.EqualFold(core, "GBA") || strings.EqualFold(core, "AO486")
}

// match: the oldest waiting room with this game, and how many are waiting.
func (r *relay) match(core, sum string, now time.Time) (*room, int) {
	var best *room
	n := 0
	for _, rm := range r.rooms {
		if rm.core == core && (rm.md5 == sum || anyGame(core)) && rm.host.live(now) && !rm.join.live(now) {
			n++
			if best == nil || rm.created.Before(best.created) {
				best = rm
			}
		}
	}
	return best, n
}

func (r *relay) run() {
	buf := make([]byte, 2048)
	for {
		n, from, err := r.udp.read(buf, time.Now())
		if err != nil {
			log.Printf("udp: %v", err)
			continue
		}
		now := time.Now()
		pkt := buf[:n]
		r.mu.Lock()
		if strings.HasPrefix(string(pkt), ctrlPrefix) {
			out := r.control(string(pkt), from, now)
			r.mu.Unlock()
			for _, o := range out {
				r.udp.write([]byte(o.msg), o.to)
			}
			continue
		}
		b, ok := r.by[from.String()]
		if ok && b.room.sw != nil {
			out := b.room.sw.packet(from.String(), pkt, now)
			r.mu.Unlock()
			for _, o := range out {
				r.udp.write([]byte(o.msg), o.to)
			}
			continue
		}
		var to *net.UDPAddr
		if ok {
			me, other := &b.room.host, &b.room.join
			if !b.host {
				me, other = other, me
			}
			me.seen = now
			if other.live(now) {
				to = other.addr
				b.room.relayed++
			}
		}
		r.mu.Unlock()
		if to != nil {
			r.udp.write(pkt, to)
		}
	}
}

func (r *relay) sweep() {
	for range time.Tick(5 * time.Second) {
		r.sweepOnce(time.Now())
	}
}

// sweepOnce frees the places of members silent for peerTimeout.
func (r *relay) sweepOnce(now time.Time) {
	r.mu.Lock()
	var out []outgoing
	for _, rm := range r.rooms {
		if rm.sw != nil {
			for k, m := range rm.sw.members {
				if now.Sub(m.seen) > peerTimeout {
					log.Printf("room %s: %s gone", rm.id, m.name)
					out = append(out, r.release(k, binding{rm, false})...)
				}
			}
			continue
		}
		if rm.join.addr != nil && now.Sub(rm.join.seen) > peerTimeout {
			log.Printf("room %s: %s gone", rm.id, rm.join.name)
			r.endMatch(rm, "gone", now)
			r.release(rm.join.addr.String(), binding{rm, false})
		}
		if now.Sub(rm.host.seen) > peerTimeout {
			log.Printf("room %s: closed (%s gone)", rm.id, rm.host.name)
			r.endMatch(rm, "gone", now)
			r.release(rm.host.addr.String(), binding{rm, true})
		}
	}
	r.mu.Unlock()
	for _, o := range out {
		r.udp.write([]byte(o.msg), o.to)
	}
	r.udp.sweep(now, 2*peerTimeout)
}

type roomInfo struct {
	id, state, core, md5, host, game, join string
}

// list: rooms with a live host, oldest first; core "" = all.
func (r *relay) list(core string) []roomInfo {
	now := time.Now()
	r.mu.Lock()
	var rs []*room
	for _, rm := range r.rooms {
		if (rm.host.live(now) || (rm.sw != nil && rm.sw.live(now) > 0)) && (core == "" || strings.EqualFold(core, rm.core)) {
			rs = append(rs, rm)
		}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].created.Before(rs[j].created) })
	out := make([]roomInfo, 0, len(rs))
	for _, rm := range rs {
		ri := roomInfo{rm.id, "waiting", rm.core, rm.md5, rm.host.name, rm.game, ""}
		if rm.sw != nil {
			names := rm.sw.names()
			if len(names) > 0 {
				ri.host = names[0]
			}
			if len(names) > 1 { // still open: up to eight
				ri.join = strings.Join(names[1:], ", ")
			}
			out = append(out, ri)
			continue
		}
		if rm.join.live(now) {
			ri.state, ri.join = "playing", rm.join.name
		}
		out = append(out, ri)
	}
	r.mu.Unlock()
	return out
}

func (ri roomInfo) line() string {
	return fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s\n", ri.id, ri.state, ri.core, ri.md5, ri.host, ri.game, ri.join)
}
