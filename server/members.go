package main

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Member cards (SPEC.md 7, Members; ROADMAP 6M P2). A MiSTer makes an Ed25519
// key once (netplay/member.key, never sent anywhere); its public key is the
// member, shown as a member number (NP-XXXX-XXXX). It logs in without typing
// anything:
//
//	GET  /hello?key=          -> NPH1 <server id> <nonce> <caps>
//	POST /login?key=          id=<public key> nonce= name= sig=
//	                          -> NPL1 <ticket> <name> <number> <seconds>
//
// The signature is over "NPID1\n<server id>\n<nonce>\n<name>" (the nonce
// once, within 2 minutes: a login is fresh without the MiSTer's clock, which
// may be wrong without the network's time). The ticket goes
// with the MiSTer's requests (t=) and its REG (a 10th field, "t=<ticket>",
// only to a server whose hello said members), for 24 hours. Nothing secret
// crosses the network: a ticket someone sniffs expires, the key never leaves
// the MiSTer, and a login cannot be replayed.
//
// Names: the first key to use a name gets it (as SSH keeps a host's key);
// another key asking for it gets a free variant (Alex2). Without a ticket a
// member's name shows as theirs with "~" (Alex~): nobody can play or vote as
// a member without their card. members=required lets only members in (a
// closed server); members=approve too, and a new card waits until the admin
// approves it; members=off is as before, names as claimed. The admin can also
// make a card for someone (New member): the server makes the key, keeps only
// its public half, and the admin hands the file (member.key) to them.

const (
	memberTicketLife = 24 * time.Hour
	memberNonceLife  = 2 * time.Minute
	memberNonces     = 1024 // waiting at once
	memberTickets    = 4096
	memberPerMinute  = 20    // hellos and logins from one address
	memberPending    = 256   // cards waiting for approval at once
	memberNewPerDay  = 10    // new cards from one address a day
	memberMax        = 20000 // members a server keeps at most
	memberNoncesAddr = 8     // nonces waiting for one address
	memberTicketsKey = 2     // tickets one card holds at once (the newest two)
)

// memberRec: a member in members.json (by public key, hex).
type memberRec struct {
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
	Last    time.Time `json:"last"`
	Blocked bool      `json:"blocked,omitempty"`
	Pending bool      `json:"pending,omitempty"` // members=approve: waits for the admin
}

// memberTicket: a ticket's member and end, kept by the ticket's hash (in
// memory and in tickets.json, so a restart keeps them; the file holds no
// ticket itself, only what it hashes to).
type memberTicket struct {
	Key     string    `json:"key"`
	Expires time.Time `json:"expires"`
}

func ticketHash(t string) string {
	h := sha256.Sum256([]byte("NPT1" + t))
	return hex.EncodeToString(h[:])
}

// ticketID: the id a REG's t2 names a ticket by (H2c): 16 hex digits of a
// hash of the ticket's hash, so the server finds it from what it keeps.
func ticketID(th string) string {
	h := sha256.Sum256([]byte("NPI1" + th))
	return hex.EncodeToString(h[:8])
}

type members struct {
	path     string
	tpath    string // tickets.json
	required bool   // only members play (required, approve)
	approve  bool   // a new card waits for the admin
	now      func() time.Time

	mu                      sync.Mutex
	recs                    map[string]*memberRec // public key (hex) -> member: the card is the whole key
	byName                  map[string]string     // a name (lower case) -> its member's key
	id                      string                // this server's id (data/server.id)
	nonces                  map[string]time.Time  // nonce -> expiry
	nonceAddr               map[string]string     // nonce -> the address that asked (limits.go addrKey)
	tickets                 map[string]memberTicket
	tid                     map[string]string      // a ticket's id (t2) -> its hash (ticketMAC)
	rate                    map[string][]time.Time // address -> hellos and logins in the last minute
	newBy                   map[string][]time.Time // address -> new cards in the last day
	dirtyRecs, dirtyTickets bool                   // to be written (flush, outside mu)

	fileMu sync.Mutex // the files are written under this, never under mu (the relay waits on mu)
}

// newMembers: mode is members=: on, required or approve.
func newMembers(dir string, mode string) *members {
	m := &members{path: filepath.Join(dir, "members.json"), tpath: filepath.Join(dir, "tickets.json"), required: mode == "required" || mode == "approve", approve: mode == "approve", now: time.Now,
		recs: map[string]*memberRec{}, byName: map[string]string{}, nonces: map[string]time.Time{}, nonceAddr: map[string]string{},
		tickets: map[string]memberTicket{}, rate: map[string][]time.Time{}, newBy: map[string][]time.Time{}}
	readDoc(m.path, func(b []byte) error {
		r := map[string]*memberRec{}
		if err := json.Unmarshal(b, &r); err != nil {
			return err
		}
		m.recs = r
		return nil
	})
	if m.recs == nil {
		m.recs = map[string]*memberRec{}
	}
	for k, r := range m.recs {
		if len(k) != 64 || r == nil {
			delete(m.recs, k)
			continue
		}
		m.byName[strings.ToLower(r.Name)] = k
	}
	// the tickets given before a restart still work (the ones that ended go)
	readDoc(m.tpath, func(b []byte) error {
		t := map[string]memberTicket{}
		if err := json.Unmarshal(b, &t); err != nil {
			return err
		}
		now := time.Now()
		for h, v := range t {
			if len(h) == 64 && now.Before(v.Expires) && m.recs[v.Key] != nil {
				m.tickets[h] = v
				m.tid = nil // (the t2 index is made again: ticketMAC)
			}
		}
		return nil
	})
	idPath := filepath.Join(dir, "server.id")
	if b, err := os.ReadFile(idPath); err == nil && len(strings.TrimSpace(string(b))) == 32 {
		m.id = strings.TrimSpace(string(b))
	} else {
		m.id = randomHexString(16)
		writeAtomic(idPath, []byte(m.id+"\n"), filePerm)
	}
	return m
}

func randomHexString(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// memberNumber: a public key as people read it: NP- and 8 characters of its
// hash in base32 (40 bits).
func memberNumber(key string) string {
	raw, err := hex.DecodeString(key)
	if err != nil {
		return "NP-?"
	}
	h := sha256.Sum256(raw)
	s := base32.StdEncoding.EncodeToString(h[:5])
	return "NP-" + s[:4] + "-" + s[4:8]
}

// flush: what changed to the files: the copy is made under mu, the writing
// outside it (under fileMu), so the relay never waits on the card's disk.
func (m *members) flush() error {
	m.mu.Lock()
	var recs, tickets []byte
	if m.dirtyRecs {
		recs, _ = json.MarshalIndent(m.recs, "", "  ")
		m.dirtyRecs = false
	}
	if m.dirtyTickets {
		tickets, _ = json.Marshal(m.tickets)
		m.dirtyTickets = false
	}
	m.mu.Unlock()
	m.fileMu.Lock()
	defer m.fileMu.Unlock()
	var err error
	if recs != nil {
		if e := writeDoc(m.path, append(recs, '\n')); e != nil {
			err = e
			log.Printf("members: %v", e)
		}
	}
	if tickets != nil {
		if e := writeDoc(m.tpath, append(tickets, '\n')); e != nil && err == nil {
			err = e
			log.Printf("members: %v", e)
		}
	}
	return err
}

// owner: the member with a name (any case), locked.
func (m *members) owner(name string) (string, *memberRec) {
	key := m.byName[strings.ToLower(name)]
	if key == "" {
		return "", nil
	}
	return key, m.recs[key]
}

// rename: a member's name, and the names' index (locked).
func (m *members) rename(key, name string) {
	r := m.recs[key]
	if r == nil {
		return
	}
	if old := strings.ToLower(r.Name); m.byName[old] == key {
		delete(m.byName, old)
	}
	r.Name = name
	m.byName[strings.ToLower(name)] = key
}

// reservedName: names no card gets: the ones the server gives the nameless.
func reservedName(n string) bool {
	switch strings.ToLower(strings.TrimSpace(n)) {
	case "player", "someone", "guest", "admin":
		return true
	}
	return false
}

// pending: the cards waiting for approval (locked).
func (m *members) pending() int {
	n := 0
	for _, r := range m.recs {
		if r.Pending {
			n++
		}
	}
	return n
}

// freeName: name, or the first of name2, name3 ... no other member has
// (nameMax characters at most), locked. Never a name another member has:
// past name999 MiSTer- and letters of the card's number, then random ones.
func (m *members) freeName(name, me string) string {
	free := func(n string) bool {
		key, _ := m.owner(n)
		return (key == "" || key == me) && !reservedName(n)
	}
	for i := 1; i < 1000; i++ {
		n := name
		if i > 1 {
			suf := strconv.Itoa(i)
			n = strings.TrimSpace(name[:min(len(name), nameMax-len(suf))]) + suf
		}
		if free(n) {
			return n
		}
	}
	num := strings.ToLower(strings.ReplaceAll(memberNumber(me), "-", ""))[2:] // 8 letters
	for _, n := range []string{"MiSTer-" + num[:4], "MiSTer-" + num[4:8]} {
		if free(n) {
			return n
		}
	}
	for {
		if n := "MiSTer-" + randomHexString(2); free(n) {
			return n
		}
	}
}

// limit: at most memberPerMinute hellos and logins a minute from an address
// (locked).
func (m *members) limit(ip string, now time.Time) bool {
	ip = addrKey(ip) // (an IPv6 address by its /64, limits.go)
	var kept []time.Time
	for _, t := range m.rate[ip] {
		if now.Sub(t) < time.Minute {
			kept = append(kept, t)
		}
	}
	if len(kept) >= memberPerMinute {
		m.rate[ip] = kept
		return false
	}
	m.rate[ip] = append(kept, now)
	pruneHits(m.rate, now, time.Minute) // (a full table: the old ones go, never all at once)
	return true
}

// hello: a nonce for a login (at most memberNoncesAddr waiting for one
// address, so a few addresses cannot fill the table).
func (m *members) hello(ip string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if !m.limit(ip, now) {
		return "", errors.New("too many logins")
	}
	a := addrKey(ip)
	mine := 0
	for n, t := range m.nonces {
		if now.After(t) {
			delete(m.nonces, n)
			delete(m.nonceAddr, n)
		} else if m.nonceAddr[n] == a {
			mine++
		}
	}
	if mine >= memberNoncesAddr {
		return "", errors.New("too many logins")
	}
	if len(m.nonces) >= memberNonces {
		return "", errors.New("busy")
	}
	n := randomHexString(16)
	m.nonces[n] = now.Add(memberNonceLife)
	m.nonceAddr[n] = a
	return n, nil
}

// loginMessage: what a member signs.
func loginMessage(server, nonce, name string) []byte {
	return []byte("NPID1\n" + server + "\n" + nonce + "\n" + name)
}

// login checks a signed login and gives a ticket, the member's name and
// number. A new key becomes a member with the name (or a free variant).
func (m *members) login(ip, key, nonce, name, sig string) (ticket, got, number string, err error) {
	ticket, got, number, err = m.loginLocked(ip, key, nonce, name, sig)
	m.flush()
	return
}

func (m *members) loginLocked(ip, key, nonce, name, sig string) (ticket, got, number string, err error) {
	pub, err1 := hex.DecodeString(key)
	s, err2 := hex.DecodeString(sig)
	if err1 != nil || err2 != nil || len(pub) != ed25519.PublicKeySize || len(s) != ed25519.SignatureSize || len(name) > 64 {
		return "", "", "", errors.New("bad login")
	}
	key = strings.ToLower(key)
	clean := cleanName(name)
	// no name (or nothing of it a name): one of its own, not everyone "player"
	if clean == "player" && !strings.EqualFold(strings.TrimSpace(name), "player") {
		clean = "MiSTer-" + strings.ToLower(memberNumber(key)[3:7])
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if !m.limit(ip, now) {
		return "", "", "", errors.New("too many logins")
	}
	exp, ok := m.nonces[nonce]
	if !ok || now.After(exp) {
		return "", "", "", errors.New("no such hello (ask again)")
	}
	delete(m.nonces, nonce) // once
	delete(m.nonceAddr, nonce)
	if !ed25519.Verify(ed25519.PublicKey(pub), loginMessage(m.id, nonce, name), s) {
		return "", "", "", errors.New("bad signature")
	}
	r := m.recs[key]
	changed := false
	switch {
	case r == nil:
		if m.approve && m.pending() >= memberPending {
			return "", "", "", errors.New("too many member cards wait for approval")
		}
		if len(m.recs) >= memberMax {
			return "", "", "", errors.New("this server has all the members it takes")
		}
		// at most memberNewPerDay new cards from one address a day
		a := addrKey(ip)
		var kept []time.Time
		for _, t := range m.newBy[a] {
			if now.Sub(t) < 24*time.Hour {
				kept = append(kept, t)
			}
		}
		if len(kept) >= memberNewPerDay {
			m.newBy[a] = kept
			return "", "", "", errors.New("too many new member cards from your address today")
		}
		m.newBy[a] = append(kept, now)
		pruneHits(m.newBy, now, 24*time.Hour)
		r = &memberRec{Created: now, Pending: m.approve}
		m.recs[key] = r
		m.rename(key, m.freeName(clean, key))
		changed = true
		if r.Pending {
			log.Printf("members: %s waits for approval, %s", r.Name, memberNumber(key))
		} else {
			log.Printf("members: %s is a new member, %s", r.Name, memberNumber(key))
		}
	case r.Blocked:
		return "", "", "", errors.New("this member card is blocked on this server")
	case clean != r.Name:
		if n := m.freeName(clean, key); n == clean { // a new name, when nobody else has it
			log.Printf("members: %s is now %s (%s)", r.Name, clean, memberNumber(key))
			m.rename(key, clean)
			changed = true
		}
	}
	if now.Sub(r.Last) >= time.Minute {
		r.Last, changed = now, true
	}
	if changed {
		m.dirtyRecs = true
	}
	if r.Pending {
		return "", "", "", errors.New("this member card waits for the admin's approval")
	}
	for tk, v := range m.tickets {
		if now.After(v.Expires) {
			delete(m.tickets, tk)
			m.tid = nil // (the t2 index is made again: ticketMAC)
		}
	}
	// a card holds its newest memberTicketsKey tickets (logging in again and
	// again pushes only its own out, never anyone else's)
	for {
		var mine []string
		for tk, v := range m.tickets {
			if v.Key == key {
				mine = append(mine, tk)
			}
		}
		if len(mine) < memberTicketsKey {
			break
		}
		oldest := mine[0]
		for _, tk := range mine {
			if m.tickets[tk].Expires.Before(m.tickets[oldest].Expires) {
				oldest = tk
			}
		}
		delete(m.tickets, oldest)
		m.tid = nil // (the t2 index is made again: ticketMAC)
	}
	if len(m.tickets) >= memberTickets {
		return "", "", "", errors.New("busy")
	}
	ticket = randomHexString(16)
	m.tickets[ticketHash(ticket)] = memberTicket{key, now.Add(memberTicketLife)}
	m.tid = nil // (the t2 index is made again: ticketMAC)
	m.dirtyTickets = true
	return ticket, r.Name, memberNumber(key), nil
}

// ticket: the member a ticket is for (its name), when it is valid.
func (m *members) ticket(t string) (string, bool) {
	if t == "" {
		return "", false
	}
	return m.ticketH(ticketHash(t))
}

// ticketH: as ticket, by the ticket's hash (a REG's t2 gives no ticket).
func (m *members) ticketH(th string) (string, bool) {
	if m == nil || th == "" {
		return "", false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.tickets[th]
	if !ok || m.now().After(v.Expires) {
		return "", false
	}
	r := m.recs[v.Key]
	if r == nil || r.Blocked {
		return "", false
	}
	return r.Name, true
}

// ticketMember: a valid ticket's member: their name and member number.
// (the card is the whole public key: the member number is for people to read,
// and 40 bits are too few to be anyone's identity)
func (m *members) ticketMember(t string) (name, card string, ok bool) {
	if t == "" {
		return "", "", false
	}
	return m.ticketMemberH(ticketHash(t))
}

// ticketMemberH: as ticketMember, by the ticket's hash.
func (m *members) ticketMemberH(th string) (name, card string, ok bool) {
	if m == nil || th == "" {
		return "", "", false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v, found := m.tickets[th]
	if !found || m.now().After(v.Expires) {
		return "", "", false
	}
	r := m.recs[v.Key]
	if r == nil || r.Blocked {
		return "", "", false
	}
	return r.Name, v.Key, true
}

// owns: the card (public key) of the member with a name ("" none): the
// history gives a name's older matches (before member cards) to its owner.
func (m *members) owns(name string) string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if key, r := m.owner(name); key != "" && !r.Pending {
		return key
	}
	return ""
}

// cardOfNumber: the card with a member number ("" none): the history and the
// armory kept numbers for a day (2026-11-23), read once at the start.
func (m *members) cardOfNumber(number string) string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.recs {
		if memberNumber(k) == number {
			return k
		}
	}
	return ""
}

// memberInfo: what the Member Office shows of a member (by card).
type memberInfo struct {
	Name, Number   string
	Created, Last  time.Time
	Blocked, Found bool
}

func (m *members) info(card string) memberInfo {
	if m == nil || card == "" {
		return memberInfo{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.recs[card]; r != nil {
		return memberInfo{r.Name, memberNumber(card), r.Created, r.Last, r.Blocked, true}
	}
	return memberInfo{}
}

// claim: the name a client goes by: a valid ticket's member; else the name it
// says, with "~" when a member has it; "" when only members may play here.
func (m *members) claim(name, ticket string) (string, bool) {
	th := ""
	if ticket != "" {
		th = ticketHash(ticket)
	}
	return m.claimH(name, th)
}

// claimH: as claim, by the ticket's hash ("" no ticket).
func (m *members) claimH(name, th string) (string, bool) {
	if m == nil {
		return name, true
	}
	if n, ok := m.ticketH(th); ok {
		return n, true
	}
	if m.required {
		return "", false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if key, _ := m.owner(name); key != "" {
		return strings.TrimSpace(name[:min(len(name), nameMax-1)]) + "~", true
	}
	return name, true
}

// playerCard: the card (public key) behind a request's ticket ("" a guest).
func playerCard(m *members, q *http.Request) string {
	_, n, _ := m.ticketMember(q.FormValue("t"))
	return n
}

// playerName: the name a request of a MiSTer goes by (name= and t=, see
// claim); false: refused (members only).
func playerName(m *members, q *http.Request) (string, bool) {
	name := cleanName(q.FormValue("name"))
	if q.FormValue("name") == "" {
		name = ""
	}
	if name == "" && m != nil {
		if n, ok := m.ticket(q.FormValue("t")); ok {
			return n, true
		}
	}
	if name == "" {
		return "", !(m != nil && m.required)
	}
	return m.claim(name, q.FormValue("t"))
}

// orName: a name, or the lobby's "player" for none (cleanName's).
func orName(n string) string {
	if n == "" {
		return "player"
	}
	return n
}

// caps: what hello tells a MiSTer (t2: a REG may carry its ticket's MAC
// instead of the ticket, H2c).
func (m *members) caps() string {
	if m.required {
		return "members,required,t2"
	}
	return "members,t2"
}

// ticketMAC: a REG's t2 (H2c): the ticket the id names, when mac is the first
// 16 bytes of HMAC-SHA256 keyed with the ticket's hash (as hex) over msg (the
// h1 nonce, a tab and the packet without its key and ticket fields), and the
// ticket still good; its hash. The ticket itself never travels.
func (m *members) ticketMAC(id, mac, msg string) (string, bool) {
	if m == nil || len(id) != 16 || len(mac) != 32 {
		return "", false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tid == nil { // the index, made again after every change of the tickets
		m.tid = make(map[string]string, len(m.tickets))
		for th := range m.tickets {
			m.tid[ticketID(th)] = th
		}
	}
	th := m.tid[id]
	v, ok := m.tickets[th]
	if th == "" || !ok || m.now().After(v.Expires) {
		return "", false
	}
	h := hmac.New(sha256.New, []byte(th))
	h.Write([]byte(msg))
	if !hmac.Equal([]byte(mac), []byte(hex.EncodeToString(h.Sum(nil)[:16]))) {
		return "", false
	}
	return th, true
}

// handlers: /hello and /login (both need the players' key).
func (m *members) handlers(mux *http.ServeMux, ok func(http.ResponseWriter, *http.Request) bool) {
	mux.HandleFunc("/hello", func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		n, err := m.hello(clientIP(q.RemoteAddr))
		if err != nil {
			http.Error(w, err.Error(), http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "NPH1\t%s\t%s\t%s\n", m.id, n, m.caps())
	})
	// whoami: is this ticket still the server's? A MiSTer asks now and then
	// (every 10 minutes), so a ticket the server forgot (a block, a lost
	// tickets.json) is noticed without a netplay session's REG.
	mux.HandleFunc("/whoami", func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		m.mu.Lock()
		allowed := m.limit(clientIP(q.RemoteAddr), m.now())
		m.mu.Unlock()
		if !allowed {
			http.Error(w, "too many logins", http.StatusTooManyRequests)
			return
		}
		name, number, good := m.ticketMember(q.FormValue("t"))
		w.Header().Set("Cache-Control", "no-store")
		if !good {
			http.Error(w, "unknown ticket (log in again)", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "NPW1\t%s\t%s\n", name, memberNumber(number))
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, q *http.Request) {
		if q.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		if !ok(w, q) {
			return
		}
		q.Body = http.MaxBytesReader(w, q.Body, 4096)
		t, name, num, err := m.login(clientIP(q.RemoteAddr), q.FormValue("id"), q.FormValue("nonce"), q.FormValue("name"), q.FormValue("sig"))
		if err != nil {
			log.Printf("http %s: login: %v", q.RemoteAddr, err)
			code := http.StatusForbidden
			if strings.HasPrefix(err.Error(), "too many") {
				code = http.StatusTooManyRequests
			}
			http.Error(w, err.Error(), code)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "NPL1\t%s\t%s\t%s\t%d\n", t, name, num, int(memberTicketLife/time.Second))
	})
}

// ---------------------------------------------------------------- the admin page

// memberRow: a member for the admin page.
type memberRow struct {
	Key, Number, Name string
	Created, Last     time.Time
	Blocked, Pending  bool
}

func (m *members) list() []memberRow {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []memberRow
	for k, r := range m.recs {
		out = append(out, memberRow{k, memberNumber(k), r.Name, r.Created, r.Last, r.Blocked, r.Pending})
	}
	// the ones waiting for approval first, then the last login first
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pending != out[j].Pending {
			return out[i].Pending
		}
		return out[i].Last.After(out[j].Last)
	})
	return out
}

// set: approve, block, unblock or remove a member (by public key); a removed
// member's name is free and their tickets end.
func (m *members) set(key, what string) (string, error) {
	name, err := m.setLocked(key, what)
	if err != nil {
		return name, err
	}
	return name, m.flush()
}

func (m *members) setLocked(key, what string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.recs[key]
	if r == nil {
		return "", errors.New("No such member.")
	}
	switch what {
	case "approve":
		r.Pending = false
	case "block":
		r.Blocked = true
	case "unblock":
		r.Blocked = false
	case "remove":
		if old := strings.ToLower(r.Name); m.byName[old] == key {
			delete(m.byName, old)
		}
		delete(m.recs, key)
	default:
		return "", errors.New("No such change.")
	}
	if what != "unblock" && what != "approve" {
		for tk, v := range m.tickets {
			if subtle.ConstantTimeCompare([]byte(v.Key), []byte(key)) == 1 {
				delete(m.tickets, tk)
				m.tid = nil // (the t2 index is made again: ticketMAC)
			}
		}
		m.dirtyTickets = true
	}
	m.dirtyRecs = true
	return r.Name, nil
}

// create: a member card the admin makes for someone (New member): a new key,
// the member with the name (or a free variant), approved; the key's seed for
// the file member.key (64 hex digits, as Main keeps it) is given once and not
// kept here.
func (m *members) create(name string) (seed, got, number string, err error) {
	clean := cleanName(name)
	if strings.TrimSpace(name) == "" || clean == "" {
		return "", "", "", errors.New("A name for the card, please.")
	}
	raw := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(raw); err != nil {
		return "", "", "", errors.New("No random numbers for a key.")
	}
	pub := ed25519.NewKeyFromSeed(raw).Public().(ed25519.PublicKey)
	key := hex.EncodeToString(pub)
	m.mu.Lock()
	if len(m.recs) >= memberMax {
		m.mu.Unlock()
		return "", "", "", errors.New("This server has all the members it takes.")
	}
	r := &memberRec{Created: m.now()}
	m.recs[key] = r
	m.rename(key, m.freeName(clean, key))
	m.dirtyRecs = true
	got = r.Name
	m.mu.Unlock()
	if err := m.flush(); err != nil {
		return "", "", "", err
	}
	log.Printf("members: %s is a new member (a card made by the admin), %s", got, memberNumber(key))
	return hex.EncodeToString(raw), got, memberNumber(key), nil
}
