package main

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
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

// card: a member card as a MiSTer has it (its key) and logs in with it.
type card struct {
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
}

func newCard() card {
	pub, priv, _ := ed25519.GenerateKey(nil)
	return card{pub, priv}
}

// login: hello, then a signed login (at the time given), as Main does it.
func (c card) login(t *testing.T, h http.Handler, name string, at time.Time, tamper func(url.Values)) (*httptest.ResponseRecorder, []string) {
	t.Helper()
	w := httptest.NewRecorder()
	q := httptest.NewRequest("GET", "/hello?key=k", nil)
	q.RemoteAddr = "192.0.2.5:1000"
	h.ServeHTTP(w, q)
	f := strings.Split(strings.TrimSpace(w.Body.String()), "\t")
	if w.Code != 200 || len(f) != 4 || f[0] != "NPH1" {
		t.Fatalf("hello: %d %q", w.Code, w.Body.String())
	}
	server, nonce := f[1], f[2]
	v := url.Values{"id": {hex.EncodeToString(c.pub)}, "nonce": {nonce}, "name": {name},
		"sig": {hex.EncodeToString(ed25519.Sign(c.priv, loginMessage(server, nonce, name)))}}
	if tamper != nil {
		tamper(v)
	}
	w = httptest.NewRecorder()
	q = httptest.NewRequest("POST", "/login?key=k", strings.NewReader(v.Encode()))
	q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	q.RemoteAddr = "192.0.2.5:1000"
	h.ServeHTTP(w, q)
	return w, strings.Split(strings.TrimSpace(w.Body.String()), "\t")
}

// Member cards (SPEC.md 7, Members): a login with a signature over the
// server's nonce gives a ticket; the first key with a name keeps it, another
// gets a free variant, a member's name without the ticket shows with "~"; a
// nonce once, a clock within 10 minutes, a bad signature, a blocked card; the
// REG's 10th field; members only; a restart keeps the members.
func TestMembers(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 11, 23, 21, 0, 0, 0, time.UTC)
	m := newMembers(dir, "on")
	m.now = func() time.Time { return clock }
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	s := newScores(dir)
	s.members = m
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Members: m, Scores: s}, nil)

	alex := newCard()
	w, f := alex.login(t, h, "Alex", clock, nil)
	if w.Code != 200 || f[0] != "NPL1" || f[2] != "Alex" || !strings.HasPrefix(f[3], "NP-") || f[4] != "86400" {
		t.Fatalf("login: %d %q", w.Code, w.Body.String())
	}
	ticket, number := f[1], f[3]
	if n, ok := m.ticket(ticket); !ok || n != "Alex" {
		t.Errorf("the ticket: %q %v", n, ok)
	}
	// another MiSTer asks for Alex: Alex2
	other := newCard()
	if _, f2 := other.login(t, h, "alex", clock, nil); f2[2] != "alex2" || f2[3] == number {
		t.Errorf("a second Alex: %q", f2)
	}
	// Alex renames to Bo (free), then to Alex2 (taken): stays Bo
	if _, f3 := alex.login(t, h, "Bo", clock, nil); f3[2] != "Bo" || f3[3] != number {
		t.Errorf("rename: %q", f3)
	}
	if _, f4 := alex.login(t, h, "Alex2", clock, nil); f4[2] != "Bo" {
		t.Errorf("a taken name: %q", f4)
	}
	// refused: a signature over another name, another key's signature, a nonce twice
	if w, _ := alex.login(t, h, "Bo", clock, func(v url.Values) { v.Set("name", "Cy") }); w.Code != http.StatusForbidden {
		t.Errorf("a signature over another name: %d", w.Code)
	}
	if w, _ := alex.login(t, h, "Bo", clock, func(v url.Values) { v.Set("id", hex.EncodeToString(other.pub)) }); w.Code != http.StatusForbidden {
		t.Errorf("a signature for another key: %d", w.Code)
	}
	var used url.Values
	alex.login(t, h, "Bo", clock, func(v url.Values) {
		used = url.Values{}
		for k, x := range v {
			used[k] = x
		}
	})
	w = httptest.NewRecorder()
	q := httptest.NewRequest("POST", "/login?key=k", strings.NewReader(used.Encode()))
	q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h.ServeHTTP(w, q)
	if w.Code != http.StatusForbidden {
		t.Errorf("a login replayed: %d", w.Code)
	}

	// names at most 12 characters (SPEC.md 7, Names): cut, also with "~" and a number
	if got := cleanName("Bartholomew the Great"); got != "Bartholomew " && got != "Bartholomew" {
		t.Errorf("a long name: %q", got)
	}
	clock = clock.Add(time.Minute) // (20 logins a minute from one address)
	long := newCard()
	if _, fl := long.login(t, h, "Christopher1", clock, nil); fl[2] != "Christopher1" {
		t.Errorf("a 12-letter name: %q", fl)
	}
	if _, fl := newCard().login(t, h, "Christopher1", clock, nil); len(fl[2]) > 12 || fl[2] != "Christopher2" {
		t.Errorf("a taken 12-letter name: %q", fl)
	}
	if n, _ := m.claim("Christopher1", ""); n != "Christopher~" {
		t.Errorf("a long member's name without a card: %q", n)
	}
	// the names a MiSTer goes by: its ticket's, or with "~" (a member's name, no ticket)
	_, f = alex.login(t, h, "Bo", clock, nil)
	ticket = f[1]
	if n, _ := m.claim("Somebody", ticket); n != "Bo" {
		t.Errorf("claim with the ticket: %q", n)
	}
	if n, _ := m.claim("bo", ""); n != "bo~" {
		t.Errorf("claim of a member's name: %q", n)
	}
	if n, _ := m.claim("Dee", "nonsense"); n != "Dee" {
		t.Errorf("claim of a free name: %q", n)
	}
	// the relay: a carded REG, a bad ticket, a member's name without one
	r := newRelay(testKey, nil)
	r.mem = m
	regT := func(from int, room, role, name, tk string) string {
		f := []string{"REG", testKey, room, role, name, "10.0.0.1:7845", "NES", md5A, "Contra.nes"}
		if tk != "-" {
			f = append(f, "t="+tk)
		}
		out := r.control(ctrlPrefix+strings.Join(f, "\t"), addr(from), clock)
		return strings.TrimPrefix(out[0].msg, ctrlPrefix)
	}
	if got := regT(1, "aaaaaaaa", "host", "whatever", ticket); got != "OK\thost\twaiting\taaaaaaaa\tmember" || r.rooms["aaaaaaaa"].host.name != "Bo" {
		t.Errorf("a carded host: %q as %q", got, r.rooms["aaaaaaaa"].host.name)
	}
	if got := regT(2, "aaaaaaaa", "join", "Bo", "stale"); !strings.HasSuffix(got, "\tlogin") || r.rooms["aaaaaaaa"].join.name != "Bo~" {
		t.Errorf("a stale ticket: %q as %q", got, r.rooms["aaaaaaaa"].join.name)
	}
	if got := regT(3, "bbbbbbbb", "host", "Cy", "-"); got != "OK\thost\twaiting\tbbbbbbbb" {
		t.Errorf("a REG of nine fields: %q", got)
	}

	// block: the ticket stops; unblock; a restart keeps the members
	key := hex.EncodeToString(alex.pub)
	if _, err := m.set(key, "block"); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.ticket(ticket); ok {
		t.Error("a blocked member's ticket works")
	}
	if w, _ := alex.login(t, h, "Bo", clock, nil); w.Code != http.StatusForbidden {
		t.Errorf("a blocked member logs in: %d", w.Code)
	}
	m.set(key, "unblock")
	m2 := newMembers(dir, "required")
	m2.now = m.now
	if l := m2.list(); len(l) != 4 || m2.id != m.id { // Bo, alex2 and the two Christophers
		t.Errorf("after a restart: %d members, id %s / %s", len(l), m2.id, m.id)
	}
	// members only: no name without a card, no room without one
	if _, ok := m2.claim("Dee", ""); ok {
		t.Error("members only: a name without a card")
	}
	r.mem = m2
	if got := regT(4, "cccccccc", "host", "Dee", "-"); !strings.HasPrefix(got, "ERR\tmembers only") {
		t.Errorf("members only, no card: %q", got)
	}
}

// members=approve (SPEC.md 7, Members): a new card waits (403, no ticket, in
// the admin's list first), approved it logs in; turned away it is gone; only
// members play; too many waiting are refused. New member: the admin makes a
// card, the file's key logs in as that member with the name given (or a free
// variant), the server keeps only the public half.
func TestMembersApprove(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 11, 23, 22, 0, 0, 0, time.UTC)
	m := newMembers(dir, "approve")
	m.now = func() time.Time { return clock }
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Members: m}, nil)

	kim := newCard()
	w, _ := kim.login(t, h, "Kim", clock, nil)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "waits for the admin's approval") {
		t.Fatalf("a new card under approve: %d %q", w.Code, w.Body.String())
	}
	l := m.list()
	if len(l) != 1 || !l[0].Pending || l[0].Name != "Kim" {
		t.Fatalf("the waiting card: %+v", l)
	}
	if _, ok := m.claim("Kim", ""); ok {
		t.Error("approve: a name without a card plays")
	}
	// again, still waiting (no ticket, the same one record)
	clock = clock.Add(time.Minute)
	if w, _ := kim.login(t, h, "Kim", clock, nil); w.Code != http.StatusForbidden || len(m.list()) != 1 {
		t.Errorf("waiting, again: %d, %d records", w.Code, len(m.list()))
	}
	// another card waits too, listed first with Kim (the waiting ones first)
	old := newCard()
	m.mu.Lock()
	m.recs[hex.EncodeToString(old.pub)] = &memberRec{Name: "Old", Created: clock.Add(-time.Hour), Last: clock}
	m.mu.Unlock()
	if l := m.list(); !l[0].Pending || l[len(l)-1].Pending {
		t.Errorf("the waiting ones are not first: %+v", l)
	}
	// approved: a ticket
	if _, err := m.set(l[0].Key, "approve"); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Minute)
	w, f := kim.login(t, h, "Kim", clock, nil)
	if w.Code != 200 || f[0] != "NPL1" || f[2] != "Kim" {
		t.Fatalf("approved: %d %q", w.Code, w.Body.String())
	}
	if n, ok := m.claim("Kim", f[1]); !ok || n != "Kim" {
		t.Errorf("approved, with the ticket: %q %v", n, ok)
	}
	// turned away: gone, the name free
	bo := newCard()
	bo.login(t, h, "Bo", clock, nil)
	for _, r := range m.list() {
		if r.Name == "Bo" {
			m.set(r.Key, "remove")
		}
	}
	for _, r := range m.list() {
		if r.Name == "Bo" {
			t.Error("a card turned away is still listed")
		}
	}
	// too many waiting: refused without a record
	m.mu.Lock()
	for i := 0; i < memberPending; i++ {
		m.recs[randomHexString(32)] = &memberRec{Name: "w" + strconv.Itoa(i), Pending: true}
	}
	n := len(m.recs)
	m.dirtyRecs = true
	m.mu.Unlock()
	m.flush()
	clock = clock.Add(time.Minute)
	if w, _ := newCard().login(t, h, "Many", clock, nil); w.Code != http.StatusTooManyRequests || len(m.list()) != n {
		t.Errorf("too many waiting: %d, %d records (want %d)", w.Code, len(m.list()), n)
	}
	// a restart keeps the waiting ones waiting
	if m2 := newMembers(dir, "approve"); m2.pending() != memberPending {
		t.Errorf("after a restart: %d waiting", m2.pending())
	}
}

func TestNewMember(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 11, 23, 22, 0, 0, 0, time.UTC)
	m := newMembers(dir, "approve")
	m.now = func() time.Time { return clock }
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Members: m}, nil)
	if _, _, _, err := m.create("  "); err == nil {
		t.Error("a card without a name")
	}
	seed, name, number, err := m.create("Sam")
	if err != nil || len(seed) != 64 || name != "Sam" || !strings.HasPrefix(number, "NP-") {
		t.Fatalf("create: %q %q %q %v", seed, name, number, err)
	}
	// the file's key logs in as Sam (approved, under approve)
	raw, _ := hex.DecodeString(seed)
	priv := ed25519.NewKeyFromSeed(raw)
	sam := card{priv.Public().(ed25519.PublicKey), priv}
	w, f := sam.login(t, h, "Sam", clock, nil)
	if w.Code != 200 || f[2] != "Sam" || f[3] != number {
		t.Fatalf("the made card: %d %q", w.Code, w.Body.String())
	}
	// another card for the same name: a free variant
	if _, name2, _, _ := m.create("Sam"); name2 != "Sam2" {
		t.Errorf("a second Sam: %q", name2)
	}
	// a card without a name (or nothing of it a name): one of its own, not "player"
	m.approve, m.required = false, false
	nameless, other := newCard(), newCard()
	_, f1 := nameless.login(t, h, "", clock, nil)
	_, f2 := other.login(t, h, "%%%", clock, nil)
	if len(f1) < 5 || len(f2) < 5 || !strings.HasPrefix(f1[2], "MiSTer-") || f1[2] == f2[2] || len(f1[2]) != 11 {
		t.Errorf("nameless cards: %q %q", f1, f2)
	}
	if _, f3 := newCard().login(t, h, "player", clock, nil); len(f3) < 5 || f3[2] == "player" {
		t.Errorf("a card got the reserved name player: %q", f3)
	}
	// only the public half is kept
	raw2, _ := os.ReadFile(filepath.Join(dir, "members.json"))
	if strings.Contains(string(raw2), seed) || strings.Contains(string(raw2), hex.EncodeToString(priv)) {
		t.Error("the key's secret half is in members.json")
	}
}

// The admin page: Approve, Turn away and New member (a download of member.key).
func TestAdminMembers(t *testing.T) {
	f := newAdminFixture(t)
	f.login()
	m := newMembers(f.dir, "approve")
	f.a.members = m
	w := f.form("/admin/members/new", url.Values{"csrf": {f.csrf}, "name": {"Pat"}}, "")
	body := w.Body.String()
	if w.Code != 200 || w.Header().Get("Content-Disposition") != `attachment; filename="member.key"` || len(body) != 65 || body[64] != '\n' {
		t.Fatalf("New member: %d %q %q", w.Code, w.Header().Get("Content-Disposition"), body)
	}
	if l := m.list(); len(l) != 1 || l[0].Name != "Pat" || l[0].Pending {
		t.Fatalf("the made member: %+v", l)
	}
	// without the page's token: no card
	if w := f.form("/admin/members/new", url.Values{"name": {"Eve"}}, ""); w.Code != http.StatusForbidden || len(m.list()) != 1 {
		t.Errorf("New member without the token: %d, %d members", w.Code, len(m.list()))
	}
	// no name: back to the page with why
	if _, msg := redirectMsg(f.form("/admin/members/new", url.Values{"csrf": {f.csrf}, "name": {""}}, "")); msg == "" {
		t.Error("New member without a name: no message")
	}
	// a waiting card: listed with Approve and Turn away; approved
	m.mu.Lock()
	m.recs[randomHexString(32)] = &memberRec{Name: "Wait", Pending: true}
	m.mu.Unlock()
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, "Waits for approval") || !strings.Contains(page, `value="approve">Approve`) || !strings.Contains(page, "Turn away") || !strings.Contains(page, "Closed server, you approve") {
		t.Error("the page shows no waiting card")
	}
	var key string
	for _, r := range m.list() {
		if r.Pending {
			key = r.Key
		}
	}
	if ok, _ := redirectMsg(f.form("/admin/members", url.Values{"csrf": {f.csrf}, "key": {key}, "what": {"approve"}}, "")); !strings.Contains(ok, "approved") {
		t.Errorf("approve: %q", ok)
	}
	if m.pending() != 0 {
		t.Error("still waiting after Approve")
	}
	// Remove and forget: the card, and the player's scores and matches (with the history on)
	f.a.hist = newHistory(f.dir, 12)
	go f.a.hist.run()
	var patKey string
	for _, r := range m.list() {
		if r.Name == "Pat" {
			patKey = r.Key
		}
	}
	page = f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, "Remove and forget") {
		t.Error("no Remove and forget with the history on")
	}
	if ok, _ := redirectMsg(f.form("/admin/members", url.Values{"csrf": {f.csrf}, "key": {patKey}, "what": {"forget"}}, "")); !strings.Contains(ok, "Pat's card is gone, and so are") {
		t.Errorf("Remove and forget: %q", ok)
	}
	for _, r := range m.list() {
		if r.Name == "Pat" {
			t.Error("Pat's card after Remove and forget")
		}
	}
}

// The tickets survive a restart (tickets.json keeps their hashes, never the
// tickets); a blocked or removed member's go; names with "~" are no players
// of their own in the history (a restart dropped the ticket, the name showed
// as Bo~ and became a second player).
func TestMemberTicketsKept(t *testing.T) {
	dir := t.TempDir()
	m := newMembers(dir, "on")
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Members: m}, nil)
	bo := newCard()
	w, f := bo.login(t, h, "Bo", time.Now(), nil)
	if w.Code != 200 {
		t.Fatalf("login: %d", w.Code)
	}
	ticket := f[1]
	raw, _ := os.ReadFile(filepath.Join(dir, "tickets.json"))
	if len(raw) == 0 || strings.Contains(string(raw), ticket) {
		t.Fatalf("tickets.json: %q", raw)
	}
	m2 := newMembers(dir, "on")
	if n, ok := m2.ticket(ticket); !ok || n != "Bo" {
		t.Errorf("after a restart the ticket: %q %v", n, ok)
	}
	if n, _ := m2.claim("Bo", ticket); n != "Bo" {
		t.Errorf("after a restart Bo shows as %q", n)
	}
	// blocked: the ticket goes, also after a restart
	key := hex.EncodeToString(bo.pub)
	m2.set(key, "block")
	if _, ok := newMembers(dir, "on").ticket(ticket); ok {
		t.Error("a blocked member's ticket after a restart")
	}

	// the history: Bo~ is not a player of its own (and an old one is dropped)
	hd := t.TempDir()
	os.WriteFile(filepath.Join(hd, "players.json"), []byte(`{"bo":{"name":"Bo"},"bo~":{"name":"Bo~"}}`), 0o600)
	hist := newHistory(hd, 12)
	go hist.run()
	hist.seen("Bo~", "")
	for i := 0; i < 50; i++ { // visits make no guests (anyone with the key could add names without end)
		hist.seen(fmt.Sprintf("Visitor%d", i), "")
	}
	hist.add(histEvent{Ev: "match", T: time.Now(), Start: time.Now().Add(-time.Minute), P: []string{"Bo~", "Al"}, Core: "NES", Game: "x", Sec: 60})
	hist.flush()
	for _, p := range hist.players() {
		if strings.HasSuffix(p.Name, "~") {
			t.Errorf("a player with ~: %+v", p)
		}
		if strings.HasPrefix(p.Name, "Visitor") {
			t.Errorf("a visit made a guest: %+v", p)
		}
	}
}

// The history follows the card (SPEC 7, History): a member's matches under any
// name are one player (the latest name shown); a name's older matches (no
// number) are the member's who has the name; Name~ is no player; forget by
// the member's key takes all of theirs. The Member Office (SPEC 16.5): each
// player's broadcast has their own card (and its own version); a guest's says
// how to get one; {me}.
func TestHistoryByCard(t *testing.T) {
	dir := t.TempDir()
	m := newMembers(dir, "on")
	seed, _, _, _ := m.create("Bo")
	num := cardOfSeed(seed) // (the card: the whole public key)
	h := newHistory(dir, 12)
	h.attach(m.owns, m.cardOfNumber)
	go h.run()
	now := time.Now()
	ev := func(p []string, card []string, game string, ago time.Duration) histEvent {
		return histEvent{Ev: "match", T: now.Add(-ago), Start: now.Add(-ago - time.Minute), P: p, M: card, Core: "NES", Game: game, Sec: 60}
	}
	h.add(ev([]string{"Bo", "Al"}, nil, "Old.nes", 3*time.Hour))                     // before the card: the name's
	h.add(ev([]string{"Bo", "Al"}, []string{num, ""}, "Contra.nes", time.Hour))      // with the card
	h.add(ev([]string{"Bobby", "Al"}, []string{num, ""}, "Contra.nes", time.Minute)) // a new name, the same card
	h.add(ev([]string{"Bo~", "Al"}, nil, "Fake.nes", 2*time.Minute))                 // someone with Bo's name, no card
	h.flush()
	var bo histPlayerRow
	rows := 0
	for _, r := range h.players() {
		if strings.HasSuffix(r.Name, "~") {
			t.Errorf("a player with ~: %+v", r)
		}
		if r.Member == num {
			bo = r
			rows++
		}
	}
	if rows != 1 || bo.Matches != 3 || bo.Name != "Bobby" || bo.Key != "#"+num {
		t.Errorf("the card's player: %d rows, %+v", rows, bo)
	}
	if r, ok := h.card(num); !ok || r.Matches != 3 {
		t.Errorf("card(): %+v %v", r, ok)
	}
	// a name only seen (no match) before the card: its row becomes the member's
	d2 := t.TempDir()
	m2 := newMembers(d2, "on")
	seed2, _, _, _ := m2.create("Kim")
	num2 := cardOfSeed(seed2)
	first := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	os.WriteFile(filepath.Join(d2, "players.json"), []byte(`{"kim":{"name":"Kim","first":"`+first.Format(time.RFC3339)+`","last":"`+first.Format(time.RFC3339)+`"}}`), 0o600)
	h2 := newHistory(d2, 12)
	h2.attach(m2.owns, m2.cardOfNumber)
	if r, ok := h2.card(num2); !ok || !r.First.Equal(first) || r.Name != "Kim" {
		t.Errorf("a seen name's row to the card: %+v %v", r, ok)
	}
	// forget the card: all three of theirs go (the old one by the name too)
	if err := h.forget("#" + num); err != nil {
		t.Fatal(err)
	}
	if r, ok := h.card(num); ok && r.Matches > 0 {
		t.Errorf("after forget: %+v", r)
	}
	for _, mt := range h.matches(10) {
		if mt.P1 == "Bo" || mt.P1 == "Bobby" {
			t.Errorf("a forgotten name in a match: %+v", mt)
		}
	}
}

func TestMemberOffice(t *testing.T) {
	dir := t.TempDir()
	m := newMembers(dir, "on")
	seedB, _, number, _ := m.create("Bo")
	num := cardOfSeed(seedB)
	h := newHistory(dir, 12)
	h.attach(m.owns, m.cardOfNumber)
	go h.run()
	now := time.Now()
	h.add(histEvent{Ev: "match", T: now, Start: now.Add(-30 * time.Minute), P: []string{"Bo", "Al"}, M: []string{num, ""}, Core: "NES", Game: "Contra.nes", Sec: 1800})
	h.flush()
	if err := saveTown(dir, townDoc{Source: "town", Welcome: "Hello {me}.", Buildings: []townBuilding{{Building: 3, Name: "Member Office", Message: "Your card.", List: "member", Face: 1}}}); err != nil {
		t.Fatal(err)
	}
	c := bsxConfig{On: true, Dir: dir, Members: m, Hist: h}
	has := func(files []bsxFile, s string) bool {
		for _, f := range files {
			if strings.Contains(string(f.Data), s) {
				return true
			}
		}
		return false
	}
	vb, fb, err := bsxCurrentFor(c, playerID{"Bo", num})
	if err != nil {
		t.Fatal(err)
	}
	if !has(fb, "Bo, member "+number) || !has(fb, "1 match, 30 min of play") || !has(fb, "Hello Bo ("+number+"): 1 match.") {
		t.Error("Bo's broadcast has no card of theirs")
	}
	vg, fg, _ := bsxCurrentFor(c, playerID{"Guest", ""})
	if !has(fg, "Guest, you have no member card here yet") || has(fg, number) {
		t.Error("the guest's broadcast")
	}
	vn, fn, _ := bsxCurrent(c)
	if vb == vg || vb == vn || has(fn, number) {
		t.Errorf("versions %d %d %d, or the card in nobody's broadcast", vb, vg, vn)
	}
}

// Every line of a building's list has something behind it: a file (the text
// viewer) or a room to start; an empty file is the BIOS's Error 22 when the
// line is downloaded (the Member Office, the high scores, the game of the
// week, a Game Boy game).
func TestListLinesHaveFiles(t *testing.T) {
	dir := t.TempDir()
	m := newMembers(dir, "on")
	seedL, _, _, _ := m.create("Bo")
	num := cardOfSeed(seedL)
	s := newScores(dir)
	os.MkdirAll(filepath.Join(dir, "scores"), 0o755)
	if err := saveTown(dir, townDoc{Source: "town", Welcome: "Hi", Buildings: []townBuilding{
		{Building: 3, Name: "Member Office", List: "member", Face: 1},
		{Building: 4, Name: "Scores", List: "scores", Face: 1},
		{Building: 5, Name: "Games", List: "games", Face: 1}}}); err != nil {
		t.Fatal(err)
	}
	s.add("Contra", "Bo", "", 1200)
	c := bsxConfig{On: true, Dir: dir, Members: m, Scores: s,
		Games: func() map[string][]string { return map[string][]string{"GB2P": {"Tetris.gb"}, "NES": {"Contra.nes"}} }}
	doc, _, _ := loadTown(dir)
	tw := doc.expand(c.fillFor(playerID{"Bo", num}))
	n := 0
	for _, folder := range tw.Folders {
		for _, f := range folder.Files {
			n++
			if f.Size == 0 && f.Room == nil {
				t.Errorf("%q: a line with nothing behind it (Error 22)", f.Name)
			}
		}
	}
	if n < 6 {
		t.Errorf("only %d lines", n)
	}
}

// /whoami: a good ticket's name and number; a forgotten one (blocked, or the
// tickets gone) is "unknown ticket", so the MiSTer logs in again.
func TestWhoami(t *testing.T) {
	dir := t.TempDir()
	m := newMembers(dir, "on")
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Members: m}, nil)
	bo := newCard()
	_, f := bo.login(t, h, "Bo", time.Now(), nil)
	who := func(ticket string) (int, string) {
		w := httptest.NewRecorder()
		q := httptest.NewRequest("GET", "/whoami?key=k&t="+ticket, nil)
		q.RemoteAddr = "192.0.2.77:1000"
		h.ServeHTTP(w, q)
		return w.Code, w.Body.String()
	}
	if c, b := who(f[1]); c != 200 || b != "NPW1\tBo\t"+f[3]+"\n" {
		t.Errorf("a good ticket: %d %q", c, b)
	}
	if c, b := who("0123456789abcdef0123456789abcdef"); c != http.StatusForbidden || !strings.Contains(b, "unknown ticket") {
		t.Errorf("an unknown ticket: %d %q", c, b)
	}
	m.set(hex.EncodeToString(bo.pub), "block")
	if c, _ := who(f[1]); c != http.StatusForbidden {
		t.Errorf("a blocked member's ticket: %d", c)
	}
}

// The armory's records follow the card (ROADMAP E5a): a name's record moves
// to its member's card once; a new name of the member finds the same record;
// a guest's stays by name; Name~ is a guest of its own.
func TestArmoryByCard(t *testing.T) {
	dir := t.TempDir()
	m := newMembers(dir, "on")
	seedA, _, _, _ := m.create("Bo")
	num := cardOfSeed(seedA)
	os.WriteFile(filepath.Join(dir, "heroes.json"), []byte(`{"bo":{"shards":40,"hero":2,"wins":3},"al":{"shards":5}}`), 0o600)
	a := newArmory(dir)
	a.attach(m.owns)
	a.mu.Lock()
	r := a.heroes["#"+num]
	_, still := a.heroes["bo"]
	a.mu.Unlock()
	if r == nil || r.Shards != 40 || r.Wins != 3 || still {
		t.Fatalf("Bo's record to the card: %+v, by name still %v", r, still)
	}
	// Bo goes by another name: the same record
	m.mu.Lock()
	m.rename(num, "Bobby")
	m.mu.Unlock()
	if got, ok := a.peek("Bobby"); !ok || got.Shards != 40 {
		t.Errorf("the new name's record: %+v %v", got, ok)
	}
	a.mu.Lock()
	if a.record("Bobby").Name != "Bobby" {
		t.Error("the record keeps no latest name")
	}
	a.mu.Unlock()
	if got, ok := a.peek("Al"); !ok || got.Shards != 5 {
		t.Errorf("a guest's record: %+v %v", got, ok)
	}
	if _, ok := a.peek("Bobby~"); ok {
		t.Error("Name~ has the member's record")
	}
	// a restart keeps it by card
	b := newArmory(dir)
	b.attach(m.owns)
	if got, ok := b.peek("Bobby"); !ok || got.Shards != 40 {
		t.Errorf("after a restart: %+v %v", got, ok)
	}
	for _, row := range b.list() {
		if strings.HasPrefix(row.Name, "#") {
			t.Errorf("the admin list shows a number for a name: %+v", row)
		}
	}
}

// cardOfSeed: the card (public key, hex) of a key file's seed (create's).
func cardOfSeed(seed string) string {
	raw, _ := hex.DecodeString(seed)
	return hex.EncodeToString(ed25519.NewKeyFromSeed(raw).Public().(ed25519.PublicKey))
}

// From the review (2026-11-24): a taken name is never given out (past
// name999 a card gets MiSTer-...); a card holds two tickets and pushes only
// its own out; ten new cards from an address a day; eight nonces waiting for
// an address; reserved names.
func TestMemberProtections(t *testing.T) {
	dir := t.TempDir()
	m := newMembers(dir, "on")
	// Alex and Alex2 ... Alex999 all taken
	m.mu.Lock()
	for i := 1; i < 1000; i++ {
		k := randomHexString(32)
		m.recs[k] = &memberRec{}
		n := "Alex"
		if i > 1 {
			n = "Alex" + strconv.Itoa(i)
		}
		m.rename(k, n)
	}
	k := randomHexString(32)
	got := m.freeName("Alex", k)
	m.mu.Unlock()
	if key, _ := m.owner(got); key != "" || !strings.HasPrefix(got, "MiSTer-") {
		t.Errorf("past Alex999: %q (taken by %q)", got, key)
	}
	for _, n := range []string{"player", "Someone", "guest"} {
		m.mu.Lock()
		f := m.freeName(n, randomHexString(32))
		m.mu.Unlock()
		if strings.EqualFold(f, n) {
			t.Errorf("the reserved name %q given out", n)
		}
	}

	// two tickets a card; another card's stay
	d2 := t.TempDir()
	m2 := newMembers(d2, "on")
	lib := &library{dir: d2, cache: map[string]romInfo{}}
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: d2, Members: m2}, nil)
	other := newCard()
	_, fo := other.login(t, h, "Other", time.Now(), nil)
	bo := newCard()
	var last []string
	for i := 0; i < 5; i++ {
		_, f := bo.login(t, h, "Bo", time.Now(), nil)
		last = append(last, f[1])
	}
	key := hex.EncodeToString(bo.pub)
	n := 0
	m2.mu.Lock()
	for _, v := range m2.tickets {
		if v.Key == key {
			n++
		}
	}
	m2.mu.Unlock()
	if n != memberTicketsKey {
		t.Errorf("Bo holds %d tickets", n)
	}
	if _, ok := m2.ticket(last[4]); !ok {
		t.Error("the newest ticket was pushed out")
	}
	if _, ok := m2.ticket(last[0]); ok {
		t.Error("the oldest of five tickets still works")
	}
	if _, ok := m2.ticket(fo[1]); !ok {
		t.Error("another card's ticket was pushed out")
	}

	// ten new cards from one address a day (the login helper's address)
	d3 := t.TempDir()
	m3 := newMembers(d3, "on")
	h3 := (&library{dir: d3, cache: map[string]romInfo{}}).serve("k", "", true, nil, bsxConfig{On: true, Dir: d3, Members: m3}, nil)
	clock := time.Now()
	m3.now = func() time.Time { return clock }
	for i := 0; i < memberNewPerDay; i++ {
		clock = clock.Add(7 * time.Second) // (a hello and a login each: under the 20 a minute)
		if w, _ := newCard().login(t, h3, fmt.Sprintf("New%d", i), clock, nil); w.Code != 200 {
			t.Fatalf("new card %d: %d", i, w.Code)
		}
	}
	clock = clock.Add(7 * time.Second)
	if w, _ := newCard().login(t, h3, "OneTooMany", clock, nil); w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), "too many new member cards") {
		t.Errorf("the 11th new card from one address: %d %q", w.Code, w.Body.String())
	}

	// eight nonces waiting for one address
	d4 := t.TempDir()
	m4 := newMembers(d4, "on")
	for i := 0; i < memberNoncesAddr; i++ {
		if _, err := m4.hello("203.0.113.9"); err != nil {
			t.Fatalf("hello %d: %v", i, err)
		}
	}
	if _, err := m4.hello("203.0.113.9"); err == nil {
		t.Error("a ninth nonce for one address")
	}
	if _, err := m4.hello("203.0.113.10"); err != nil {
		t.Errorf("another address's hello: %v", err)
	}
}

// A closed server: a REG with a ticket it does not know is told to log in
// again ("ERR\tlogin: ..."), not just refused, so the MiSTer logs in at once;
// ao486's switch rooms answer a card like the others (the 5th field).
func TestClosedServerLogin(t *testing.T) {
	dir := t.TempDir()
	m := newMembers(dir, "required")
	r := newRelay(testKey, nil)
	r.mem = m
	regC := func(core, tk string) string {
		f := []string{"REG", testKey, "dddddddd", "host", "Bo", "10.0.0.1:7845", core, md5A, "x", "t=" + tk}
		out := r.control(ctrlPrefix+strings.Join(f, "\t"), addr(31), time.Now())
		return strings.TrimPrefix(out[0].msg, ctrlPrefix)
	}
	if got := regC("NES", "0123456789abcdef0123456789abcdef"); !strings.HasPrefix(got, "ERR\tlogin") {
		t.Errorf("a stale ticket on a closed server: %q", got)
	}
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Members: m}, nil)
	_, f := newCard().login(t, h, "Bo", time.Now(), nil)
	if got := regC("AO486", f[1]); !strings.HasSuffix(got, "\tmember") || !strings.HasPrefix(got, "OK") {
		t.Errorf("an ao486 room's answer to a card: %q", got)
	}
}

// H2c (SPEC.md 7, Encryption): a member's REG over h1 carries t2, the
// ticket's MAC keyed with the ticket's hash over the nonce and the packet,
// never the ticket. A MAC over other fields or another nonce, an unknown
// ticket's, a lapsed ticket's or one without h1 is no ticket ("login"; members
// only: refused); a ticket that came after the index was made is found; the
// ticket in clear still goes (older MiSTers) and the log says so.
func TestRegTicketMAC(t *testing.T) {
	// the vector Main's test has too (test_tls.cpp)
	if th := ticketHash("0123456789abcdef0123456789abcdef"); ticketID(th) != "aabb3651bc9b4409" {
		t.Errorf("the ticket's id: %s", ticketID(th))
	}
	dir := t.TempDir()
	clock := time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC)
	m := newMembers(dir, "on")
	m.now = func() time.Time { return clock }
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	s := newScores(dir)
	s.members = m
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Members: m, Scores: s}, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/hello?key=k", nil))
	if f := strings.Split(strings.TrimSpace(w.Body.String()), "\t"); len(f) != 4 || f[3] != "members,t2" {
		t.Errorf("hello: %q", w.Body.String())
	}
	w, f := newCard().login(t, h, "Bo", clock, nil)
	if w.Code != 200 {
		t.Fatalf("login: %d %q", w.Code, w.Body.String())
	}
	ticket := f[1]

	r := newRelay(testKey, nil)
	r.mem = m
	var logged strings.Builder
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	send := func(f []string, from int) string {
		out := r.control(ctrlPrefix+strings.Join(f, "\t"), addr(from), clock)
		if len(out) == 0 {
			return ""
		}
		return strings.TrimPrefix(out[0].msg, ctrlPrefix)
	}
	t2 := func(f []string, tk, nonce string) string {
		th := ticketHash(tk)
		mac := hmac.New(sha256.New, []byte(th))
		mac.Write([]byte(nonce + "\tNPS1 REG\t" + strings.Join(f[2:9], "\t")))
		return "t2=" + ticketID(th) + ":" + hex.EncodeToString(mac.Sum(nil)[:16])
	}
	reg := func(room string) []string {
		return []string{"REG", "", room, "host", "whatever", "10.0.0.1:7845", "NES", md5A, "Contra.nes", ""}
	}
	f0 := reg("aaaaaaaa")
	f0[1] = regMAC(f0[:9], testKey, "0000000000000000")
	n := strings.TrimPrefix(send(f0[:9], 1), "ERR\tnonce ")
	if !isHex(n, 16) {
		t.Fatalf("no nonce: %q", n)
	}
	sign := func(f []string) []string { f[1] = regMAC(f, testKey, n); return f }

	f1 := reg("aaaaaaaa")
	f1[9] = t2(f1, ticket, n)
	if got := send(sign(f1), 1); got != "OK\thost\twaiting\taaaaaaaa\tmember" || r.rooms["aaaaaaaa"].host.name != "Bo" {
		t.Errorf("a t2 REG: %q as %q", got, r.rooms["aaaaaaaa"].host.name)
	}
	if strings.Contains(logged.String(), "in clear") || !strings.Contains(logged.String(), "Bo opens it") {
		t.Errorf("the log of a t2 REG: %q", logged.String())
	}
	if strings.Contains(strings.Join(f1, "\t"), ticket) {
		t.Error("the ticket in the packet")
	}

	// each of these is no ticket: a guest's name and "login"
	other := reg("bbbbbbbb")
	other[9] = t2(reg("cccccccc"), ticket, n) // (over another room)
	stale := reg("dddddddd")
	stale[9] = t2(stale, ticket, "0000000000000000")
	unknown := reg("eeeeeeee")
	unknown[9] = t2(unknown, "0123456789abcdef0123456789abcdef", n)
	garbled := reg("ffffffff")
	garbled[9] = "t2=" + strings.Repeat("z", 16) + ":" + strings.Repeat("0", 32)
	for i, c := range [][]string{other, stale, unknown, garbled} {
		if got := send(sign(c), 2+i); !strings.HasSuffix(got, "\tlogin") || r.rooms[c[2]].host.name != "whatever" {
			t.Errorf("case %d: %q as %q", i, got, r.rooms[c[2]].host.name)
		}
	}
	plain := reg("abababab")
	plain[9] = t2(plain, ticket, n)
	plain[1] = testKey // (t2 needs h1: its nonce)
	if got := send(plain, 7); !strings.HasSuffix(got, "\tlogin") {
		t.Errorf("t2 with the key itself: %q", got)
	}

	// a ticket made after the index: found
	w, f = newCard().login(t, h, "Cy", clock, nil)
	cy := reg("cdcdcdcd")
	cy[9] = t2(cy, f[1], n)
	if got := send(sign(cy), 8); !strings.HasSuffix(got, "\tmember") || r.rooms["cdcdcdcd"].host.name != "Cy" {
		t.Errorf("a newer ticket: %d %q as %q", w.Code, got, r.rooms["cdcdcdcd"].host.name)
	}

	// the ticket in clear: still a member, and the log says it
	logged.Reset()
	clr := reg("efefefef")
	clr[9] = "t=" + ticket
	if got := send(sign(clr), 9); !strings.HasSuffix(got, "\tmember") || !strings.Contains(logged.String(), "(the ticket in clear)") {
		t.Errorf("the ticket in clear: %q, log %q", got, logged.String())
	}

	// members only: a bad t2 is refused; a lapsed ticket's MAC is no ticket
	m.required = true
	bad := reg("12121212")
	bad[9] = t2(bad, ticket, "0000000000000000")
	if got := send(sign(bad), 10); !strings.HasPrefix(got, "ERR\tlogin") {
		t.Errorf("members only, a bad t2: %q", got)
	}
	th := ticketHash(ticket)
	msg := n + "\tNPS1 REG\t" + strings.Join(f1[2:9], "\t")
	mac := strings.SplitN(f1[9], ":", 2)[1]
	if _, ok := m.ticketMAC(ticketID(th), mac, msg); !ok {
		t.Error("ticketMAC refuses the good one")
	}
	m.now = func() time.Time { return clock.Add(memberTicketLife + time.Minute) }
	if _, ok := m.ticketMAC(ticketID(th), mac, msg); ok {
		t.Error("a lapsed ticket's MAC")
	}
}
