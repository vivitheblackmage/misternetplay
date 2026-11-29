package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Limits (SPEC.md 7, Limits): 10 wrong keys lock an address out for 10
// minutes on HTTP and the relay alike (then not even the right key works);
// an address hosts at most 8 rooms; votes one a second per card (two cards
// behind one address do not hold each other back); scores per hour and a
// game's maxrate=.
func TestLimits(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 11, 24, 1, 0, 0, 0, time.UTC)
	r := newRelay(testKey, nil)
	r.guard.now = func() time.Time { return clock }
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h := lib.serve(testKey, "", true, r, bsxConfig{}, nil)
	get := func(key, from string) int {
		w := httptest.NewRecorder()
		q := httptest.NewRequest("GET", "/rooms?key="+url.QueryEscape(key), nil)
		q.RemoteAddr = from + ":4000"
		h.ServeHTTP(w, q)
		return w.Code
	}
	if c := get(testKey, "198.51.100.7"); c != 200 {
		t.Fatalf("the right key: %d", c)
	}
	// the same wrong key again and again (a MiSTer with an old key) counts once
	for i := 0; i < 3*wrongKeyMax; i++ {
		get("old key", "198.51.100.7")
	}
	if c := get(testKey, "198.51.100.7"); c != 200 {
		t.Errorf("one old key many times locked the address: %d", c)
	}
	for i := 0; i < wrongKeyMax-2; i++ { // with "old key": 9 different
		if c := get(fmt.Sprintf("guess%d", i), "198.51.100.7"); c != http.StatusForbidden {
			t.Fatalf("wrong key %d: %d", i, c)
		}
	}
	if c := get(testKey, "198.51.100.7"); c != 200 {
		t.Errorf("the right key after 9 different wrong ones: %d", c)
	}
	get("guess-last", "198.51.100.7") // the 10th different one
	if c := get(testKey, "198.51.100.7"); c != http.StatusTooManyRequests {
		t.Errorf("locked out, the right key: %d", c)
	}
	if c := get(testKey, "198.51.100.8"); c != 200 {
		t.Errorf("another address: %d", c)
	}
	// IPv6: an address's /64 is one address (it has more than anyone can count)
	for i := 0; i < wrongKeyMax; i++ {
		get(fmt.Sprintf("g6-%d", i), fmt.Sprintf("[2001:db8:1:2::%x]", i+1))
	}
	if c := get(testKey, "[2001:db8:1:2::abcd]"); c != http.StatusTooManyRequests {
		t.Errorf("another address in the same /64: %d", c)
	}
	if c := get(testKey, "[2001:db8:1:3::1]"); c != 200 {
		t.Errorf("another /64: %d", c)
	}
	// the home network is never locked out (a MiSTer there with a wrong key in
	// its netplay.ini asks every second)
	for i := 0; i < 3*wrongKeyMax; i++ {
		get(fmt.Sprintf("home%d", i), "192.168.1.5")
	}
	if c := get(testKey, "192.168.1.5"); c != 200 {
		t.Errorf("the home network locked out: %d", c)
	}
	// the relay locks nothing out (a UDP source can be forged): the locked
	// address still gets its answer, and wrong keys over UDP lock no one
	reg := func(key string, ip net.IP, port int, room string) []outgoing {
		f := []string{"REG", key, room, "host", "Bo", "10.0.0.1:7845", "NES", md5A, "Contra.nes"}
		return r.control(ctrlPrefix+strings.Join(f, "\t"), &net.UDPAddr{IP: ip, Port: port}, clock)
	}
	if out := reg(testKey, net.ParseIP("198.51.100.7"), 5000, "aaaaaaaa"); len(out) == 0 || !strings.Contains(out[0].msg, "OK") {
		t.Errorf("the relay refused an address HTTP locked out: %v", out)
	}
	ip2 := net.ParseIP("198.51.100.9")
	for i := 0; i < 3*wrongKeyMax; i++ {
		if out := reg(fmt.Sprintf("guess%d", i), ip2, 5000, "bbbbbbbb"); len(out) == 0 || !strings.Contains(out[0].msg, "wrong key") {
			t.Fatalf("a wrong key over UDP: %v", out)
		}
	}
	if c := get(testKey, "198.51.100.9"); c != 200 {
		t.Errorf("wrong keys over UDP locked HTTP: %d", c)
	}
	// after 10 minutes: back
	clock = clock.Add(wrongKeyLock + time.Second)
	if c := get(testKey, "198.51.100.7"); c != 200 {
		t.Errorf("after the lockout: %d", c)
	}

	// at most 8 rooms from one address
	ip3 := net.ParseIP("198.51.100.20")
	for i := 0; i < roomsPerAddr; i++ {
		room := fmt.Sprintf("c%07x", i)
		if out := reg(testKey, ip3, 6000+i, room); len(out) == 0 || !strings.Contains(out[0].msg, "OK") {
			t.Fatalf("room %d: %v", i, out)
		}
	}
	if out := reg(testKey, ip3, 7000, "99999999"); len(out) == 0 || !strings.Contains(out[0].msg, "too many rooms") {
		t.Errorf("a 9th room: %v", out)
	}

	// votes: one a second per card; two cards behind one address both count
	m := newMembers(dir, "on")
	p := newPolls(dir)
	p.members = m
	vh := p.voteHandler(func(http.ResponseWriter, *http.Request) bool { return true })
	tk := func(name string) string {
		c := newCard()
		lh := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Members: m}, nil)
		_, f := c.login(t, lh, name, time.Now(), nil)
		return f[1]
	}
	ta, tb := tk("Ann"), tk("Ben")
	vote := func(ticket string) int {
		w := httptest.NewRecorder()
		q := httptest.NewRequest("POST", "/bsx/vote?key=k&ch=1&t="+ticket+"&name=x", nil)
		q.RemoteAddr = "198.51.100.30:5000"
		vh.ServeHTTP(w, q)
		return w.Code
	}
	if a, b := vote(ta), vote(tb); a == http.StatusTooManyRequests || b == http.StatusTooManyRequests {
		t.Errorf("two cards behind one address: %d %d", a, b)
	}
	if c := vote(ta); c != http.StatusTooManyRequests {
		t.Errorf("the same card twice in a second: %d", c)
	}
}

// maxrate=: a score more than the game can give since the player's last one
// is refused; the hour's limit.
func TestScoreMaxRate(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 11, 24, 1, 0, 0, 0, time.UTC)
	s := newScores(dir)
	s.now = func() time.Time { return clock }
	os.MkdirAll(filepath.Join(dir, "scores"), 0o755)
	os.WriteFile(filepath.Join(dir, "scores", "t.ini"), []byte("game=Rate Test\ncore=NES\nmd5=00112233445566778899aabbccddeeff\naddr=0x10\nformat=le\nmultiply=1\nmax=999999\nmaxrate=100\n"), 0o644)
	mux := http.NewServeMux()
	s.handlers(mux, func(http.ResponseWriter, *http.Request) bool { return true }, true)
	post := func(score string) int {
		w := httptest.NewRecorder()
		q := httptest.NewRequest("POST", "/score?key=k", strings.NewReader("md5=00112233445566778899aabbccddeeff&name=Bo&score="+score))
		q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		q.RemoteAddr = "198.51.100.40:5000"
		mux.ServeHTTP(w, q)
		return w.Code
	}
	if c := post("500"); c != 200 {
		t.Fatalf("the first score: %d", c)
	}
	clock = clock.Add(10 * time.Second) // up to 100 a second (+5 s slack): 1500 more at most
	if c := post("2000"); c != 200 {
		t.Errorf("within maxrate: %d", c)
	}
	clock = clock.Add(2 * time.Second)
	if c := post("9000"); c != http.StatusBadRequest {
		t.Errorf("faster than maxrate: %d", c)
	}
	// the hour's limit
	for i := 0; i < scoresPerHour; i++ {
		clock = clock.Add(2 * time.Second)
		post("1")
	}
	clock = clock.Add(2 * time.Second)
	if c := post("1"); c != http.StatusTooManyRequests {
		t.Errorf("over the hour's limit: %d", c)
	}
}

// forget: a name out of the high score lists, the record and the weeks.
func TestScoresForget(t *testing.T) {
	dir := t.TempDir()
	s := newScores(dir)
	s.add("Contra", "Bo", "", 1200)
	s.add("Contra", "Al", "", 900)
	s.add("Kung Fu", "bo", "", 300)
	if err := s.forget("", "BO"); err != nil {
		t.Fatal(err)
	}
	b := s.load()
	for g, list := range b.Games {
		for _, e := range list {
			if strings.EqualFold(e.Name, "bo") {
				t.Errorf("%s still has Bo: %+v", g, e)
			}
		}
	}
	if len(b.Games["Contra"]) != 1 || b.Games["Contra"][0].Name != "Al" {
		t.Errorf("Al's score went too: %+v", b.Games["Contra"])
	}
	if b.Record != nil && strings.EqualFold(b.Record.Name, "bo") {
		t.Errorf("the record is still Bo's: %+v", b.Record)
	}
}

// The places follow the card: a member who changes their name keeps one
// place (under the new name); a guest with their old name is someone else;
// bestOf and forget by card.
func TestScoresByCard(t *testing.T) {
	dir := t.TempDir()
	s := newScores(dir)
	card := strings.Repeat("ab", 32)
	s.add("Contra", "Bo", card, 1000)
	s.add("Contra", "Bobby", card, 1500) // the same card, a new name
	s.add("Contra", "Bo", "", 1200)      // a guest with the old name
	b := s.load()
	if len(b.Games["Contra"]) != 2 {
		t.Fatalf("Contra: %+v", b.Games["Contra"])
	}
	for _, e := range b.Games["Contra"] {
		if e.Card == card && (e.Name != "Bobby" || e.Score != 1500) {
			t.Errorf("the card's place: %+v", e)
		}
		if e.Card == "" && (e.Name != "Bo" || e.Score != 1200) {
			t.Errorf("the guest's place: %+v", e)
		}
	}
	if got := s.bestOf(card, "Bobby"); len(got) != 1 || !strings.Contains(got[0], "1500") {
		t.Errorf("bestOf by card: %q", got)
	}
	// an entry from before cards under the member's name is theirs
	s.add("Kung Fu", "Bobby", "", 300)
	if got := s.bestOf(card, "Bobby"); len(got) != 2 {
		t.Errorf("an old entry under the member's name: %q", got)
	}
	// a better score takes both places (one row, by card); a lower one under a
	// new name renames the place
	s.add("Kung Fu", "Bobby", card, 500)
	if l := s.load().Games["Kung Fu"]; len(l) != 1 || l[0].Card != card || l[0].Score != 500 {
		t.Errorf("Kung Fu after a better score: %+v", l)
	}
	s.add("Contra", "Robert", card, 10)
	for _, e := range s.load().Games["Contra"] {
		if e.Card == card && (e.Name != "Robert" || e.Score != 1500) {
			t.Errorf("the place after a lower score under a new name: %+v", e)
		}
	}
	s.forget(card, "Robert")
	if got := s.bestOf(card, "Robert"); len(got) != 0 {
		t.Errorf("after forget: %q", got)
	}
	if got := s.bestOf("", "Bo"); len(got) != 1 {
		t.Errorf("the guest's place went too: %q", got)
	}
}
