package main

// The admin page (SPEC 16.5): http://<server>:<port>/admin. It answers only
// on this computer and the home network (loopback and private addresses),
// never from the internet, and needs admin_key from netplay-server.ini (not
// the players' key). From there: the BS-X town (welcome text, buildings,
// people, season; publish and undo), a SatellaWave export, and the games the
// server hands out. Sessions are a random cookie (HttpOnly, SameSite=Strict,
// 12 h); every change is a POST with the session's CSRF token and a matching
// Origin; after 5 wrong passwords from one address it waits, longer each time.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	adminSessionLife = 12 * time.Hour
	adminFailsFree   = 5
	adminUploadMax   = 64 << 20
)

type adminSession struct {
	csrf    string
	expires time.Time
}

type adminFail struct {
	n     int
	until time.Time
}

type admin struct {
	key      string
	players  string // the players' key: a hint when someone tries it here
	mode     string // "lan" or "off"
	bsx      bsxConfig
	lib      *library
	hist     *history // the history (SPEC.md 7, History); nil: off
	members  *members // member cards (SPEC.md 7, Members); nil: off
	ini      string   // netplay-server.ini (Features changes it)
	data     string   // the data folder (the history, the backup)
	feat     features // what runs now (SPEC.md 7, Features)
	tlsPrint string   // the TLS certificate's fingerprint ("": no TLS; tlsport.go)
	upd      *updater // the server's own updates (update.go); main.go sets it
	mu       sync.Mutex
	sessions map[string]adminSession
	fails    map[string]*adminFail
	now      func() time.Time
}

func newAdmin(key, mode string, bsx bsxConfig, lib *library) *admin { // (tlsPrint: main.go sets it)
	return &admin{key: key, mode: mode, bsx: bsx, lib: lib,
		feat:     features{Games: true, Scores: true, BSX: bsx.On, Admin: mode != "off"},
		sessions: map[string]adminSession{}, fails: map[string]*adminFail{}, now: time.Now}
}

// bsxAdminPath: a form of Satellaview's sections (refused while it is off,
// so nothing of it is written then).
func bsxAdminPath(path string) bool {
	if path == "/town" || path == "/undo" || path == "/live" {
		return true
	}
	for _, p := range []string{"/satdata", "/news/", "/articles/", "/polls/", "/radio/", "/boss/", "/armory/", "/ticker/", "/board/", "/programs/", "/tv/", "/magazines/"} {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// auditPath: the admin's log: in the data folder, or where a server had it.
func (a *admin) auditPath() string {
	old := filepath.Join(a.bsx.Dir, "audit.log")
	if a.data == "" {
		return old
	}
	if _, err := os.Stat(old); err == nil {
		return old
	}
	return filepath.Join(a.data, "audit.log")
}

// randomHex: n random bytes as hex. No random numbers is a panic (net/http
// ends that request) rather than a guessable session, token or key.
func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("no random numbers: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// adminLocal: loopback or a private address (10/8, 172.16/12, 192.168/16,
// fc00::/7). The address is the connection's own; no header is trusted.
func adminLocal(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

func alnum(s string) bool {
	return s != "" && keepAlnum(s) == s
}

func keepAlnum(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 && (r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// describe: what a wrong password looked like, for the log, without its
// letters: its length (the key's), and any character that is not a letter or
// a digit.
func describe(s string, want int) string {
	var odd []string
	for _, r := range s {
		if !(r < 0x80 && (r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')) {
			odd = append(odd, fmt.Sprintf("U+%04X", r))
		}
	}
	d := fmt.Sprintf("%d characters, the password has %d", len([]rune(s)), want)
	if len(odd) > 0 {
		if len(odd) > 8 {
			odd = append(odd[:8], "...")
		}
		d += ", not letters or digits: " + strings.Join(odd, " ")
	}
	return d
}

func portOf(host string) string {
	if _, p, err := net.SplitHostPort(host); err == nil {
		return p
	}
	return "7845"
}

func clientIP(remote string) string {
	if host, _, err := net.SplitHostPort(remote); err == nil {
		return host
	}
	return remote
}

func (a *admin) audit(q *http.Request, what string) {
	a.auditIP(clientIP(q.RemoteAddr), what)
	log.Printf("admin %s: %s", clientIP(q.RemoteAddr), what)
}

// auditIP: a line in the admin's log (also what the server turns away on its
// own: a webhook's wrong key).
func (a *admin) auditIP(ip, what string) {
	line := fmt.Sprintf("%s %s %s\n", a.now().Format("2006-01-02 15:04:05"), ip, what)
	p := a.auditPath()
	if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 { // at most 1 MB, and the one before it
		os.Rename(p, p+".1")
	}
	os.MkdirAll(filepath.Dir(p), dirPerm)
	if f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, filePerm); err == nil {
		f.WriteString(line)
		f.Close()
	}
}

// hookBase: the start of a webhook's address as the admin should give it out:
// the server's address on the internet (which the server cannot know: the
// admin page is only reached from home) and the port the page came on.
func hookBase(q *http.Request) string {
	if _, port, err := net.SplitHostPort(q.Host); err == nil && port != "" {
		return "http://YOUR-SERVER:" + port
	}
	return "http://YOUR-SERVER"
}

func (a *admin) session(q *http.Request) (string, adminSession, bool) {
	c, err := q.Cookie("netplay_admin")
	if err != nil {
		return "", adminSession{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[c.Value]
	if !ok || a.now().After(s.expires) {
		delete(a.sessions, c.Value)
		return "", adminSession{}, false
	}
	return c.Value, s, true
}

// sameOrigin: a browser sends Origin with a POST; it must be this server.
func sameOrigin(q *http.Request) bool {
	o := q.Header.Get("Origin")
	if o == "" {
		return true // not a browser's cross-site form (those always send it)
	}
	u, err := url.Parse(o)
	return err == nil && u.Host == q.Host
}

func (a *admin) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// same-origin, not no-referrer: with no-referrer a browser sends
	// "Origin: null" on the page's own forms, and sameOrigin refuses that
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if a.mode == "off" {
		http.NotFound(w, q)
		return
	}
	if !adminLocal(q.RemoteAddr) {
		// the same 404 as a page that is not there: from the internet nothing
		// shows that there is an admin page (the log says it)
		log.Printf("admin %s: refused, not this computer or the home network", clientIP(q.RemoteAddr))
		http.NotFound(w, q)
		return
	}
	path := strings.TrimPrefix(q.URL.Path, "/admin")
	if path == "/login" && q.Method == http.MethodPost {
		a.login(w, q)
		return
	}
	token, s, ok := a.session(q)
	if !ok {
		if q.Method == http.MethodPost {
			http.Error(w, "Not logged in.", http.StatusForbidden)
			return
		}
		a.page(w, q, "", "", "")
		return
	}
	if q.Method == http.MethodGet && (path == "" || path == "/") {
		a.page(w, q, s.csrf, q.URL.Query().Get("ok"), q.URL.Query().Get("err"))
		return
	}
	if q.Method == http.MethodGet && !a.feat.BSX && (path == "/live" || strings.HasSuffix(path, "/picture")) {
		http.NotFound(w, q)
		return
	}
	if q.Method == http.MethodGet && path == "/live" && a.bsx.Polls != nil {
		// the live quiz's state for the admin page (it asks every 2 seconds)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.bsx.Polls.liveStatus())
		return
	}
	if q.Method == http.MethodGet && path == "/radio/queue" && a.bsx.Radio != nil {
		// the songs being made into MP3, for the page (it asks every 2 seconds)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.bsx.Radio.queueStatus())
		return
	}
	if q.Method == http.MethodGet && path == "/radio/now" && a.bsx.Radio != nil {
		// what each station plays, for the page's clock (it counts on by
		// itself and asks again at a song's end)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.bsx.Radio.nowStatus())
		return
	}
	if q.Method == http.MethodGet && path == "/boss/picture" && a.bsx.Boss != nil {
		raw, _ := os.ReadFile(a.bsx.Boss.picPath())
		b, err := picPNG(raw)
		if err != nil {
			http.NotFound(w, q)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(b)
		return
	}
	if q.Method == http.MethodGet && path == "/boss/own/art" && a.bsx.Boss != nil {
		// an own boss's look: its idle frame (its attack with f=attack)
		o, ok := a.bsx.Boss.own(q.URL.Query().Get("k"))
		i := 0
		if q.URL.Query().Get("f") == "attack" {
			i = 1
		}
		var b []byte
		var err error
		if ok {
			b, err = spritePNG(bossFrame(a.bsx.Boss.libFrames(o), i))
		}
		if !ok || err != nil {
			http.NotFound(w, q)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
		return
	}
	if q.Method == http.MethodGet && path == "/boss/art" && a.bsx.Boss != nil {
		// the fight's art as PNG: the boss's frames, the battlefield, both together
		b, name, err := a.bsx.Boss.artPNG(q.URL.Query().Get("f"))
		if err != nil {
			http.NotFound(w, q)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		if q.URL.Query().Get("dl") != "" {
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		}
		w.Write(b)
		return
	}
	if q.Method == http.MethodGet && path == "/articles/picture" && a.bsx.Articles != nil {
		// an article's picture as the SNES shows it (size a: above the text, s: full screen)
		b, err := picPNG(a.bsx.Articles.picture(q.URL.Query().Get("id"), q.URL.Query().Get("size")))
		if err != nil {
			http.NotFound(w, q)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(b)
		return
	}
	if q.Method == http.MethodGet && a.feat.BSX && a.magGet(w, q, path) {
		return
	}
	if q.Method != http.MethodPost {
		http.NotFound(w, q)
		return
	}
	if path == "/magazines/upload" {
		// (read as it comes: a magazine is up to 2 GB, not the forms' 64 MB)
		a.magUpload(w, q, s.csrf)
		return
	}
	q.Body = http.MaxBytesReader(w, q.Body, adminUploadMax)
	if err := q.ParseMultipartForm(8 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		http.Error(w, "The upload is too large (at most 64 MB at a time).", http.StatusRequestEntityTooLarge)
		return
	}
	if subtle.ConstantTimeCompare([]byte(q.FormValue("csrf")), []byte(s.csrf)) != 1 || !sameOrigin(q) {
		a.audit(q, "refused a form without this page's token")
		http.Error(w, "The form is from another page; reload the admin page.", http.StatusForbidden)
		return
	}
	if !a.feat.BSX && bsxAdminPath(path) {
		http.Redirect(w, q, "/admin?"+url.Values{"err": {"Satellaview is off on this server: turn it on under Features."}}.Encode(), http.StatusSeeOther)
		return
	}
	if path == "/backup" {
		a.backup(w, q)
		return
	}
	if path == "/members/new" {
		a.newMember(w, q)
		return
	}
	var msg string
	var err error
	switch path {
	case "/features":
		msg, err = a.postFeature(q)
	case "/members":
		if a.members == nil {
			err = errors.New("Member cards are off on this server.")
			break
		}
		what := q.FormValue("what")
		var name string
		set := what
		if what == "forget" { // Remove and forget: the card, and the player's history and scores
			set = "remove"
			// (first: while the card is there its name's older matches are theirs too)
			if a.hist != nil && isHex(q.FormValue("key"), 64) {
				if e := a.hist.forget("#" + strings.ToLower(q.FormValue("key"))); e != nil {
					log.Printf("admin: forget %s: %v", memberNumber(q.FormValue("key")), e)
				}
			}
		}
		if name, err = a.members.set(q.FormValue("key"), set); err == nil {
			if what == "forget" && a.bsx.Scores != nil { // the high score lists too (their card's places)
				if e := a.bsx.Scores.forget(strings.ToLower(q.FormValue("key")), name); e != nil {
					log.Printf("admin: forget %s's scores: %v", name, e)
				}
			}
			msg = map[string]string{"block": name + " is blocked: their card no longer works here.", "unblock": name + " can play again.",
				"approve": name + "'s card is approved: they can play (their MiSTer logs in within a minute).",
				"remove":  name + "'s card is gone: the name is free, and a MiSTer with that key becomes a new member.",
				"forget":  name + "'s card is gone, and so are their scores and their name in the matches."}[what]
			a.audit(q, what+" the member "+name)
		}
	case "/history/forget":
		if a.hist == nil {
			err = errors.New("The history is off on this server.")
			break
		}
		name, key := strings.TrimSpace(q.FormValue("name")), strings.TrimSpace(q.FormValue("key"))
		if key == "" {
			key = name
		}
		if err = a.hist.forget(key); err == nil {
			if a.bsx.Scores != nil && name != "" { // the high score lists too (a member's by card)
				card := ""
				if strings.HasPrefix(key, "#") {
					card = key[1:]
				}
				if e := a.bsx.Scores.forget(card, name); e != nil {
					log.Printf("admin: forget %s's scores: %v", name, e)
				}
			}
			msg = name + " is forgotten: out of the players and the scores, and their name out of the matches."
			a.audit(q, "forgot the player "+name)
		}
	case "/logout":
		a.mu.Lock()
		delete(a.sessions, token)
		a.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "netplay_admin", Value: "", Path: "/admin", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		a.audit(q, "logged out")
		http.Redirect(w, q, "/admin", http.StatusSeeOther)
		return
	case "/town":
		msg, err = a.postTown(q)
	case "/undo":
		if err = undoTown(a.bsx.Dir); err == nil {
			msg = "The town before the last publish is back."
			a.audit(q, "undo town")
		}
	case "/satdata":
		msg, err = a.postSatData(q)
	case "/satdata/remove":
		if err = os.RemoveAll(filepath.Join(a.bsx.Dir, "SatData")); err == nil {
			msg = "The SatellaWave broadcast is removed."
			a.audit(q, "removed SatData")
			if d, have, _ := loadTown(a.bsx.Dir); have && d.Source == "satdata" {
				d.Source = "town"
				saveTown(a.bsx.Dir, d)
			}
		}
	case "/news/add", "/news/remove", "/news/decide", "/news/refresh", "/news/hook", "/news/hooktest":
		msg, err = a.postNews(q, path)
	case "/week/start", "/week/stop":
		if a.bsx.Scores == nil {
			err = errors.New("No high scores on this server.")
			break
		}
		if path == "/week/stop" {
			if a.bsx.Scores.stopWeek() {
				msg = "The week is over: its winner is on the news line."
			} else {
				err = errors.New("No game of the week runs.")
			}
			break
		}
		days, _ := strconv.Atoi(q.FormValue("days"))
		if err = a.bsx.Scores.startWeek(q.FormValue("game"), days, q.FormValue("again") != ""); err == nil {
			msg = "The game of the week is " + q.FormValue("game") + "."
			a.audit(q, "started the game of the week "+q.FormValue("game"))
		}
	case "/radio/station", "/radio/rename", "/radio/remove", "/radio/upload", "/radio/track", "/radio/add", "/radio/song", "/radio/hours", "/radio/look":
		msg, err = a.postRadio(q, path)
	case "/magazines/save", "/magazines/remove", "/magazines/retry", "/magazines/mark", "/magazines/unmark", "/magazines/ocr":
		msg, err = a.postMags(q, path)
	case "/programs/save", "/programs/upload", "/programs/remove":
		msg, err = a.postPrograms(q, path)
	case "/tv/channel", "/tv/rename", "/tv/remove", "/tv/add", "/tv/del", "/tv/copy":
		msg, err = a.postTV(q, path)
	case "/boss/set", "/boss/remove", "/boss/hit", "/boss/fight", "/boss/mech", "/boss/forget", "/boss/again", "/boss/repeat", "/boss/rushclear", "/boss/sprites", "/boss/scene", "/boss/scenekind",
		"/boss/own/add", "/boss/own/save", "/boss/own/frames", "/boss/own/music", "/boss/own/remove":
		msg, err = a.postBoss(q, path)
	case "/arena/music":
		msg, err = a.postArenaMusic(q)
	case "/armory/gear", "/armory/reset", "/armory/give", "/armory/level", "/armory/forget":
		msg, err = a.postArmory(q, path)
	case "/ticker/clear":
		a.bsx.Ticker.clear()
		msg = "The news line is empty."
		a.audit(q, "cleared the news line")
	case "/board/remove", "/board/clear":
		if a.bsx.Board == nil {
			err = errors.New("No board on this server.")
			break
		}
		if path == "/board/clear" {
			a.bsx.Board.clearMessages()
			msg = "The messages are gone."
		} else if n, _ := strconv.Atoi(q.FormValue("n")); a.bsx.Board.remove(n) {
			msg = "The challenge is gone."
		} else {
			err = errors.New("That challenge is gone.")
		}
		a.audit(q, "tidied the challenge board")
	case "/polls/save", "/polls/remove", "/polls/reset", "/polls/live", "/polls/stoplive", "/polls/publish":
		msg, err = a.postPoll(q, path)
	case "/articles/save", "/articles/remove", "/articles/publish":
		msg, err = a.postArticle(q, path)
	case "/clock":
		msg, err = a.postClock(q)
	case "/schedule/page":
		msg, err = a.postSchedulePage(q)
	case "/look", "/look/remove":
		msg, err = a.postLook(q, path)
	case "/games/upload":
		msg, err = a.postGames(q)
	case "/games/delete":
		msg, err = a.deleteGame(q)
	case "/update/check":
		msg, err = a.postUpdateCheck(q)
	case "/update/install":
		if msg, err = a.postUpdateInstall(q); err == nil {
			defer func() { // once the page has its answer
				go func() {
					time.Sleep(time.Second)
					a.upd.restart()
				}()
			}()
		}
	default:
		http.NotFound(w, q)
		return
	}
	v := url.Values{}
	if err != nil {
		v.Set("err", err.Error())
	} else {
		v.Set("ok", msg)
		a.bsx.Hold.changed() // (the town shows it at once: bsx_hold.go)
	}
	http.Redirect(w, q, "/admin?"+v.Encode(), http.StatusSeeOther)
}

func (a *admin) login(w http.ResponseWriter, q *http.Request) {
	ip := clientIP(q.RemoteAddr)
	a.mu.Lock()
	f := a.fails[ip]
	if f != nil && a.now().Before(f.until) {
		wait := f.until.Sub(a.now()).Round(time.Second)
		a.mu.Unlock()
		http.Error(w, fmt.Sprintf("Too many wrong passwords: try again in %s.", wait), http.StatusTooManyRequests)
		return
	}
	a.mu.Unlock()
	q.Body = http.MaxBytesReader(w, q.Body, 4096)
	if !sameOrigin(q) {
		a.audit(q, "refused a login form from another page")
		a.page(w, q, "", "", "The login form came from another page. Open http://localhost:"+portOf(q.Host)+"/admin and try again.")
		return
	}
	// as copied from the ini: the whole line, spaces, a "; comment" after it
	pw, _, _ := strings.Cut(q.FormValue("password"), ";")
	pw = strings.TrimSpace(pw)
	if k, v, ok := strings.Cut(pw, "="); ok && strings.EqualFold(strings.TrimSpace(k), "admin_key") {
		pw = strings.TrimSpace(v)
	}
	typed := pw
	if alnum(a.key) {
		// copying from a viewer can bring invisible characters (a no-break
		// space, a zero-width space, a byte order mark): a key of letters and
		// digits is compared on its letters and digits
		pw = keepAlnum(pw)
	}
	if subtle.ConstantTimeCompare([]byte(pw), []byte(a.key)) != 1 {
		a.mu.Lock()
		if f == nil {
			f = &adminFail{}
			a.fails[ip] = f
		}
		f.n++
		if f.n >= adminFailsFree {
			f.until = a.now().Add(time.Minute << uint(min(f.n-adminFailsFree, 6)))
		}
		a.mu.Unlock()
		a.audit(q, "wrong password ("+describe(typed, len(a.key))+")")
		hint := "Wrong password. It is what comes after admin_key= in netplay-server.ini."
		if strings.Contains(typed, "://") || strings.HasPrefix(strings.ToLower(typed), "localhost") {
			hint = "That looks like a web address, not the password. Copy what comes after admin_key= in netplay-server.ini."
		} else if a.players != "" && subtle.ConstantTimeCompare([]byte(pw), []byte(a.players)) == 1 {
			hint = "That is the players' key (key=, the one the MiSTers use). The admin password is admin_key= in netplay-server.ini, further down."
		}
		a.page(w, q, "", "", hint)
		return
	}
	token, csrf := randomHex(24), randomHex(24)
	a.mu.Lock()
	delete(a.fails, ip)
	for t, s := range a.sessions { // drop old ones
		if a.now().After(s.expires) {
			delete(a.sessions, t)
		}
	}
	a.sessions[token] = adminSession{csrf: csrf, expires: a.now().Add(adminSessionLife)}
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "netplay_admin", Value: token, Path: "/admin", MaxAge: int(adminSessionLife.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteStrictMode})
	a.audit(q, "logged in")
	http.Redirect(w, q, "/admin", http.StatusSeeOther)
}

// ---------------------------------------------------------------- the town

func (a *admin) postTown(q *http.Request) (string, error) {
	d := townDoc{Source: q.FormValue("source"), Welcome: q.FormValue("welcome"), PeopleOnline: q.FormValue("people_online") != ""}
	d.Season, _ = strconv.Atoi(q.FormValue("season"))
	d.Month, _ = strconv.Atoi(q.FormValue("month"))
	d.Music, _ = strconv.Atoi(q.FormValue("music"))
	d.Music &= 3
	for _, p := range q.Form["people"] {
		if n, err := strconv.Atoi(p); err == nil {
			d.People = append(d.People, n)
		}
	}
	for i := 0; i < bsxBuildingsMax+1; i++ {
		k := strconv.Itoa(i)
		if q.FormValue("b"+k+"_present") == "" || q.FormValue("b"+k+"_remove") != "" {
			continue
		}
		name, message := q.FormValue("b"+k+"_name"), q.FormValue("b"+k+"_message")
		if q.FormValue("b"+k+"_new") != "" && strings.TrimSpace(name) == "" && strings.TrimSpace(message) == "" {
			continue // the empty "add a building" row
		}
		b := townBuilding{Name: name, Message: message, Shop: q.FormValue("b"+k+"_shop") != "", List: q.FormValue("b" + k + "_list")}
		b.Building, _ = strconv.Atoi(q.FormValue("b" + k + "_building"))
		b.Face, _ = strconv.Atoi(q.FormValue("b" + k + "_face"))
		d.Buildings = append(d.Buildings, b)
	}
	if d.Source == "satdata" {
		if _, ok, _ := bsxFromFolder(a.bsx.Dir); !ok {
			return "", errors.New("There is no SatellaWave broadcast yet: import one first.")
		}
	}
	if err := saveTown(a.bsx.Dir, d); err != nil {
		return "", err
	}
	a.audit(q, fmt.Sprintf("published the town (%s, %d buildings)", d.Source, len(d.Buildings)))
	return "Published. The MiSTers get it within 30 seconds.", nil
}

// ---------------------------------------------------------------- SatellaWave

type upload struct {
	name string
	data []byte
}

// satdataFiles: the BSXhhhh-N.bin files of an upload (files, or one zip).
func satdataFiles(parts []upload) ([]upload, error) {
	var out []upload
	add := func(name string, data []byte) error {
		up := strings.ToUpper(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
		norm := strings.TrimSuffix(up, ".BIN") + ".bin" // Snes9x's spelling: BSX0124-0.bin
		if !strings.HasSuffix(up, ".BIN") || !bsxFileName.MatchString(norm) {
			return nil // other files in an export folder (the .xml) are skipped
		}
		if len(data) == 0 || len(data) > bsxFileMax {
			return fmt.Errorf("%s: %d bytes (1 to %d)", norm, len(data), bsxFileMax)
		}
		out = append(out, upload{norm, data})
		return nil
	}
	for _, p := range parts {
		if strings.EqualFold(filepath.Ext(p.name), ".zip") {
			zr, err := zip.NewReader(bytes.NewReader(p.data), int64(len(p.data)))
			if err != nil {
				return nil, fmt.Errorf("%s: not a zip file", p.name)
			}
			for _, zf := range zr.File {
				if zf.FileInfo().IsDir() || zf.UncompressedSize64 > bsxFileMax {
					if zf.UncompressedSize64 > bsxFileMax && strings.HasPrefix(strings.ToUpper(filepath.Base(zf.Name)), "BSX") {
						return nil, fmt.Errorf("%s: larger than %d bytes", zf.Name, bsxFileMax)
					}
					continue
				}
				rc, err := zf.Open()
				if err != nil {
					return nil, err
				}
				data, err := io.ReadAll(io.LimitReader(rc, bsxFileMax+1))
				rc.Close()
				if err != nil {
					return nil, err
				}
				if err := add(zf.Name, data); err != nil {
					return nil, err
				}
			}
			continue
		}
		if err := add(p.name, p.data); err != nil {
			return nil, err
		}
	}
	total, haveMap := 0, false
	for _, f := range out {
		total += len(f.data)
		haveMap = haveMap || f.name == "BSX0124-0.bin"
	}
	if !haveMap {
		return nil, errors.New("No BSX0124-0.bin (the channel map) in the upload: pick all files of the SatellaWave export, or a zip of them.")
	}
	if total > bsxTotalMax {
		return nil, fmt.Errorf("The broadcast is larger than %d MB.", bsxTotalMax>>20)
	}
	return out, nil
}

// musicForm: a fight's music from a form: the MP3 picked in "music", or nil
// with "nomusic" ticked.
func musicForm(q *http.Request) ([]byte, error) {
	if q.FormValue("nomusic") != "" {
		return nil, nil
	}
	up, err := formFiles(q, "music")
	if err != nil || len(up[0].data) == 0 {
		return nil, errors.New("Pick the music (an MP3), or tick None.")
	}
	return up[0].data, nil
}

// postArenaMusic: the arena's duels' battle music.
func (a *admin) postArenaMusic(q *http.Request) (string, error) {
	h := a.bsx.Duel
	if h == nil {
		return "", errors.New("The arena is off (Boss and events under Features).")
	}
	data, err := musicForm(q)
	if err != nil {
		return "", err
	}
	if err := h.setMusic(data); err != nil {
		return "", err
	}
	if data == nil {
		a.audit(q, "took the arena's music off")
		return "The duels are silent now.", nil
	}
	a.audit(q, "gave the arena its battle music")
	return "The arena's battle music is set: duels started from now on play it.", nil
}

func formFiles(q *http.Request, field string) ([]upload, error) {
	if q.MultipartForm == nil {
		return nil, errors.New("No files picked.")
	}
	var out []upload
	for _, fh := range q.MultipartForm.File[field] {
		f, err := fh.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, adminUploadMax))
		f.Close()
		if err != nil {
			return nil, err
		}
		out = append(out, upload{fh.Filename, data})
	}
	if len(out) == 0 {
		return nil, errors.New("No files picked.")
	}
	return out, nil
}

func (a *admin) postSatData(q *http.Request) (string, error) {
	parts, err := formFiles(q, "files")
	if err != nil {
		return "", err
	}
	files, err := satdataFiles(parts)
	if err != nil {
		return "", err
	}
	tmp := filepath.Join(a.bsx.Dir, "SatData.new")
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, dirPerm); err != nil {
		return "", err
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(tmp, f.name), f.data, 0o644); err != nil {
			return "", err
		}
	}
	dst := filepath.Join(a.bsx.Dir, "SatData")
	os.RemoveAll(dst)
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	a.audit(q, fmt.Sprintf("imported a SatellaWave broadcast (%d files)", len(files)))
	if q.FormValue("use") != "" {
		d, have, _ := loadTown(a.bsx.Dir)
		if !have {
			d = defaultTownDoc(a.bsx.Welcome)
		}
		d.Source = "satdata"
		if err := saveTown(a.bsx.Dir, d); err != nil {
			return "", err
		}
		return fmt.Sprintf("Imported %d files; the MiSTers get this broadcast within 30 seconds.", len(files)), nil
	}
	return fmt.Sprintf("Imported %d files. Pick \"SatellaWave broadcast\" under Town to send it.", len(files)), nil
}

// ---------------------------------------------------------------- games

var gameCores = []struct{ Key, Dir, Label, Exts, Tab string }{
	{"NES", "NES", "NES", ".nes", "NES"},
	{"SNES", "SNES", "SNES (also Satellaview .bs)", ".sfc .smc .bs", "SNES"},
	{"GB2P", "GB", "Game Boy 2P", ".gb .gbc", "Game Boy 2P"},
}

func gameCore(key string) (dir, exts string, ok bool) {
	for _, c := range gameCores {
		if c.Key == key {
			return c.Dir, c.Exts, true
		}
	}
	return "", "", false
}

// cleanGameName: the file's own name, without folders or characters that are
// trouble on a Windows or FAT drive.
func cleanGameName(name string) (string, error) {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if base == "." || base == "/" || strings.HasPrefix(base, ".") || len(base) > 120 {
		return "", fmt.Errorf("%q: not a usable file name", name)
	}
	for _, r := range base {
		if r < 0x20 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return "", fmt.Errorf("%q: not a usable file name", name)
		}
	}
	return base, nil
}

func (a *admin) postGames(q *http.Request) (string, error) {
	dir, exts, ok := gameCore(q.FormValue("core"))
	if !ok {
		return "", errors.New("Pick a core.")
	}
	parts, err := formFiles(q, "files")
	if err != nil {
		return "", err
	}
	folder := filepath.Join(a.lib.dir, dir)
	if err := os.MkdirAll(folder, dirPerm); err != nil {
		return "", err
	}
	var added []string
	for _, p := range parts {
		name, err := cleanGameName(p.name)
		if err != nil {
			return "", err
		}
		if !strings.Contains(" "+exts+" ", " "+strings.ToLower(filepath.Ext(name))+" ") {
			return "", fmt.Errorf("%s: %s games are %s", name, q.FormValue("core"), exts)
		}
		if len(p.data) == 0 || len(p.data) > maxRomSize {
			return "", fmt.Errorf("%s: %d bytes (at most %d MB)", name, len(p.data), maxRomSize>>20)
		}
		path := filepath.Join(folder, name)
		if _, err := os.Stat(path); err == nil {
			return "", fmt.Errorf("%s is already there; delete it first to replace it.", name)
		}
		if err := writeAtomic(path, p.data, 0o644); err != nil {
			return "", err
		}
		added = append(added, name)
	}
	a.audit(q, fmt.Sprintf("added games to roms/%s: %s", dir, strings.Join(added, ", ")))
	return fmt.Sprintf("Added %d game(s) to roms/%s.", len(added), dir), nil
}

func (a *admin) deleteGame(q *http.Request) (string, error) {
	dir, _, ok := gameCore(q.FormValue("core"))
	if !ok {
		return "", errors.New("Unknown core.")
	}
	name := q.FormValue("name")
	for _, ri := range a.lib.listOne(filepath.Join(a.lib.dir, dir)) {
		if ri.name == name {
			if err := os.Remove(ri.path); err != nil {
				return "", err
			}
			a.audit(q, fmt.Sprintf("deleted roms/%s/%s", dir, name))
			return fmt.Sprintf("Deleted %s.", name), nil
		}
	}
	return "", fmt.Errorf("%s is not in roms/%s.", name, dir)
}

// ---------------------------------------------------------------- news

func (a *admin) postNews(q *http.Request, path string) (string, error) {
	f := a.bsx.Feeds
	if f == nil {
		return "", errors.New("News is off on this server.")
	}
	name := q.FormValue("name")
	switch path {
	case "/news/add":
		ctx, cancel := context.WithTimeout(q.Context(), 30*time.Second)
		defer cancel()
		src, err := f.add(ctx, name, q.FormValue("url"), q.FormValue("approve") != "")
		if err != nil {
			return "", err
		}
		a.audit(q, fmt.Sprintf("added the feed %s (%s)", src.Name, src.URL))
		return fmt.Sprintf("Added %s: %d headlines from %s.", src.Name, len(src.Items), src.URL), nil
	case "/news/hook":
		src, err := f.addHook(name, q.FormValue("kind"), q.FormValue("approve") != "")
		if err != nil {
			return "", err
		}
		a.audit(q, fmt.Sprintf("added the %s webhook %s", src.Hook, src.Name))
		return fmt.Sprintf("Added the webhook %s: its address and key are on its card below.", src.Name), nil
	case "/news/hooktest":
		waits, err := f.testHook(name)
		if err != nil {
			return "", err
		}
		if waits {
			return "A test headline came in from " + name + ": it waits for your approval below.", nil
		}
		return "A test headline came in from " + name + ": it is in the town.", nil
	case "/news/remove":
		if !f.remove(name) {
			return "", fmt.Errorf("No feed called %s.", name)
		}
		a.audit(q, "removed the feed "+name)
		return "Removed " + name + ".", nil
	case "/news/decide":
		ok := q.FormValue("ok") != ""
		if !f.decide(name, q.FormValue("id"), ok) {
			return "", errors.New("That headline is gone.")
		}
		a.audit(q, fmt.Sprintf("%s a headline from %s", map[bool]string{true: "approved", false: "rejected"}[ok], name))
		return map[bool]string{true: "Approved.", false: "Rejected."}[ok], nil
	default: // refresh
		f.mu.Lock()
		list := append([]*feedSource(nil), f.list...)
		f.mu.Unlock()
		for _, s := range list {
			f.refresh(q.Context(), s, false)
		}
		return "Feeds fetched again (each at most every 15 minutes).", nil
	}
}

func (a *admin) postArticle(q *http.Request, path string) (string, error) {
	ar := a.bsx.Articles
	if ar == nil {
		return "", errors.New("Articles are off on this server.")
	}
	id := q.FormValue("id")
	if path == "/articles/publish" {
		draft := q.FormValue("draft") != ""
		if !ar.setDraft(id, draft) {
			return "", errors.New("That article is gone.")
		}
		if draft {
			a.audit(q, "took an article out of the town")
			return "Taken out of the town (kept as a draft).", nil
		}
		a.audit(q, "published an article")
		return "Published: it is in the town's lists.", nil
	}
	if path == "/articles/remove" {
		if !ar.remove(id) {
			return "", errors.New("That article is gone.")
		}
		a.audit(q, "removed an article")
		return "The article is removed.", nil
	}
	in := articleInput{ID: id, Title: q.FormValue("title"), Text: q.FormValue("text"), Category: q.FormValue("category"),
		Show: q.FormValue("show"), Captions: map[string]string{}, Drop: map[string]bool{}, Order: map[string]int{}, Draft: q.FormValue("draft") != ""}
	in.Seconds, _ = strconv.Atoi(q.FormValue("seconds"))
	in.Transition, _ = strconv.Atoi(q.FormValue("transition"))
	if q.FormValue("colours") != "" {
		in.Colours = &articleColours{BG: q.FormValue("col_bg"), Text: q.FormValue("col_text"), Head: q.FormValue("col_head"), Foot: q.FormValue("col_foot")}
	}
	if q.MultipartForm != nil {
		for _, fh := range q.MultipartForm.File["pictures"] {
			f, err := fh.Open()
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(f, articleImageMax+1))
			f.Close()
			if len(b) > 0 {
				in.New = append(in.New, b)
			}
		}
	}
	in.NewCaptions = strings.Split(strings.ReplaceAll(q.FormValue("captions"), "\r\n", "\n"), "\n")
	for k, v := range q.Form {
		switch {
		case strings.HasPrefix(k, "cap_"):
			in.Captions[k[4:]] = v[0]
		case strings.HasPrefix(k, "del_"):
			in.Drop[k[4:]] = true
		case strings.HasPrefix(k, "ord_"):
			in.Order[k[4:]], _ = strconv.Atoi(v[0])
		}
	}
	it, err := ar.put(in)
	if err != nil {
		return "", err
	}
	a.audit(q, "saved the article "+it.Title)
	if it.Draft {
		return "Saved as a draft: " + it.Title + ". Publish it when it is ready.", nil
	}
	return "Saved: " + it.Title + ". Put a building's list on Articles to show it in the town.", nil
}

func (a *admin) postPoll(q *http.Request, path string) (string, error) {
	p := a.bsx.Polls
	if p == nil {
		return "", errors.New("Polls are off on this server.")
	}
	id := q.FormValue("id")
	switch path {
	case "/polls/publish":
		draft := q.FormValue("draft") != ""
		if !p.setDraft(id, draft) {
			return "", errors.New("That poll is gone.")
		}
		if draft {
			a.audit(q, "took a poll out of the town")
			return "Taken out of the town (kept as a draft).", nil
		}
		a.audit(q, "published a poll")
		return "Published: it is in the town's list of polls.", nil
	case "/polls/live":
		mins, _ := strconv.Atoi(q.FormValue("minutes"))
		secs, _ := strconv.Atoi(q.FormValue("seconds"))
		if err := p.goLive(id, time.Duration(mins)*time.Minute, secs); err != nil {
			return "", err
		}
		a.audit(q, "started a live quiz")
		if mins == 0 {
			return "The live quiz runs now. Players join from the town's list of polls.", nil
		}
		return fmt.Sprintf("The live quiz starts in %d minutes. Players join from the town's list of polls.", mins), nil
	case "/polls/stoplive":
		if !p.stopLive() {
			return "", errors.New("No live quiz runs.")
		}
		a.audit(q, "stopped the live quiz")
		return "The live quiz is stopped.", nil
	case "/polls/remove":
		if !p.remove(id) {
			return "", errors.New("That poll is gone.")
		}
		a.audit(q, "removed a poll")
		return "Removed.", nil
	case "/polls/reset":
		if !p.reset(id) {
			return "", errors.New("That poll is gone.")
		}
		a.audit(q, "started a poll's votes again")
		return "The votes start again.", nil
	}
	e, err := p.put(id, q.FormValue("kind"), q.FormValue("title"), q.FormValue("questions"), q.FormValue("draft") != "")
	if err != nil {
		return "", err
	}
	a.audit(q, "saved the "+e.Kind+" "+e.Title)
	if e.Draft {
		return "Saved as a draft: " + e.Title + ". Publish it when it is ready.", nil
	}
	return "Saved: " + e.Title + ". Put a building's list on Polls and quizzes to show it in the town.", nil
}

type adminArticle struct {
	article
	Date    string
	Preview string // the text as the viewer shows it, 28 characters a line
	Pics    []adminArticlePic
}

type adminArticlePic struct {
	articlePic
	N       int
	Preview string // the caption as the viewer shows it
}

type adminWeek struct {
	Game, Until string
	Top         []string
	Again       bool
}

type adminChallenge struct {
	N         int
	Line, Who string
}

type adminListOption struct{ Value, Label string }

type adminFeedItem struct {
	ID, Title, When    string
	Approved, Rejected bool
}

type adminFeed struct {
	Name, URL, Fetched, Error string
	Approve                   bool
	Items                     []adminFeedItem
	Hook, HookURL, Secret     string // a webhook: its kind, address and key
	Heard, Refused            string // a webhook: its last call, the last one turned away
}

// weekView: the game of the week and the weeks before it, for the page.
func (a *admin) weekView(v *adminView) {
	s := a.bsx.Scores
	if s == nil || a.lib.noScores {
		return
	}
	v.WeekGames = scoreGames(s.dir)
	b := s.board()
	if w := b.Week; w != nil {
		aw := &adminWeek{Game: w.Game, Until: w.End.Format("Mon 2 Jan 15:04"), Again: w.Again}
		for i, e := range w.Top {
			aw.Top = append(aw.Top, fmt.Sprintf("%d. %s %d", i+1, e.Name, e.Score))
		}
		v.Week = aw
	}
	for _, r := range b.Weeks {
		line := r.End.Format("2 Jan") + " " + r.Game + ": "
		if r.Name == "" {
			line += "no scores"
		} else {
			line += fmt.Sprintf("%s %d", r.Name, r.Score)
		}
		v.Weeks = append(v.Weeks, line)
	}
}

// ---------------------------------------------------------------- the page

type adminGameFile struct {
	Name string
	Size int64
}

type adminGames struct {
	Key, Label, Exts, Dir, Tab string // Tab: the label on its tab
	Files                      []adminGameFile
}

type adminView struct {
	LoggedIn            bool
	CSRF, OK, Err       string
	Town                townDoc
	Rows                []townBuilding
	NewRow              int
	Buildings, Faces    []string
	People              []string
	PeopleOn            map[int]bool
	PeopleOnline        bool
	Months, Seasons     []string
	SatData             []bsxFile
	Feeds               []adminFeed
	TLSPrint            string // the certificate's fingerprint, in groups of four ("": no TLS)
	NewsOn              bool
	Articles            []adminArticle
	ArticlesOn          bool
	Polls               []pollView
	PollsOn             bool
	Live                liveStatus
	Challenges          []adminChallenge
	Messages            []string
	WeekGames           []string
	Week                *adminWeek
	Weeks               []string
	Ticker              []string
	BossOn              bool
	BossArts            []struct{ Key, Label string }
	RushKinds           []struct{ Key, Name string }
	Rush                []adminRushRow // the rush ranking
	BossRepeats         []struct{ Key, Label string }
	Mechs               []struct{ Key, Label string }
	ArmoryOn            bool
	ArenaOn, ArenaMusic bool // the arena's duels, and their battle music (bsx_duel.go)
	GearJSON            string
	Heroes              []heroRow
	Boss                *adminBoss
	OwnScene            bool   // an own battlefield (bsx_bossart.go)
	SceneKind           string // the built-in battlefield picked ("" the drawn one, "space")
	SceneKinds          []struct{ Key, Label string }
	OwnBosses           []adminOwnBoss // the library (bsx_ownboss.go)
	OwnTempers          []struct{ Key, Label string }
	OwnElems            []struct{ Key, Label string }
	ArtV                int64 // the fight's art's version (its pictures fetched again)
	RadioOn             bool
	ProgramsOn          bool
	Programs            []adminProgram
	TV                  adminTV // the channels' schedules (bsx_tv.go)
	ProgramsDir         string  // where big programs go on the server
	MagsOn              bool
	MagsInbox           string // where a magazine's file can be dropped on the server
	Mags                []adminMag
	MagsReady           int          // made whole: on the shelf, and in the marks editor
	MagsJS              []adminMagJS // those, with their marks, for the marks editor's script
	MagsBusy            bool         // one is being made: the page asks how far
	MagsNow             string       // ... which, and how far
	MagsPct             int
	MagsAccept          string
	MagsOCR             bool // Tesseract is on the server
	MagsLangs           []string
	MagsOCRHelp         string
	ServerTime          string // the server's clock and zone, for the times
	RadioPlain          bool   // the town's radio is the viewer's page, not its program
	Radio               []adminRadio
	RadioLib            []adminRadioSong
	RadioAccept         string          // the song inputs' accept list (bsx_radio_convert.go)
	RadioFormats        string          // what the server takes besides MP3
	RadioNoTools        string          // what is missing for the other formats
	RadioSlow           string          // the built-in converter is slow here (radioTools.slow)
	RadioQueue          radioQueueState // songs being made into MP3 (bsx_radio_queue.go)
	Lists               []adminListOption
	Games               []adminGames
	NowWelcome, NowRoom string
	Version             uint32
	Audit               []string
	Max                 int
	BSXOn               bool // Satellaview runs (its sections show)
	HistoryOn           bool
	MembersOn           bool
	MembersMode         string // on, required, approve
	Members             []memberRow
	Features            []adminFeature
	HPlayers            []histPlayerRow
	HMatches            []histMatchRow
	HSum                histSummary
	RoomsNow            int
	Ini                 string
	Look                lookState     // the logo and the heading font (look.go)
	Zone, ZoneOwn       string        // the broadcast's time zone ("" the server's own) and the server's (bsx_clock.go)
	ServerVersion       string        // the server's version (version.go)
	Release             bool          // an official release build
	SchedHTML           template.HTML // the town's week (schedule_page.go)
	SchedPublic         bool          // /schedule is for everyone
	UpdatesOn           bool          // the Updates section (update.go)
	Upd                 updState
	LookDir             string // where they are kept
}

func (a *admin) page(w http.ResponseWriter, q *http.Request, csrf, ok, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	v := adminView{LoggedIn: csrf != "", CSRF: csrf, OK: ok, Err: msg, Max: bsxMessageMax,
		Buildings: bsxBuildings, Faces: bsxFaces, People: bsxPeople, Months: bsxMonths, Seasons: bsxSeasons,
		BSXOn: a.feat.BSX, HistoryOn: a.hist != nil, Ini: filepath.Base(a.ini), Look: a.adminLook().state(),
		Zone: broadcastZoneName(), ZoneOwn: time.Now().In(time.Local).Format("MST"),
		ServerTime: time.Now().In(broadcastZone()).Format("Mon 15:04 MST")}
	v.ServerVersion, v.Release = serverVersion, isRelease()
	if v.LoggedIn && a.feat.BSX {
		v.SchedHTML, v.SchedPublic = template.HTML(schedHTML(a.bsx.scheduleWeek(time.Now()))), schedulePublic()
	}
	if l := a.adminLook(); l.dir != "" {
		v.LookDir = l.dir
		if rel, err := filepath.Rel(filepath.Dir(a.ini), l.dir); err == nil && !strings.HasPrefix(rel, "..") {
			v.LookDir = rel // (next to the settings file: shorter)
		}
	}
	if v.LoggedIn && a.feat.Updates && a.upd != nil {
		a.upd.maybeCheck()
		v.UpdatesOn, v.Upd = true, a.upd.state()
	}
	if v.LoggedIn {
		v.Features = a.adminFeatures()
		v.TLSPrint = printGroups(a.tlsPrint)
		v.MembersOn, v.Members = a.members != nil, a.members.list()
		if a.members != nil {
			v.MembersMode = map[bool]string{false: "on", true: "required"}[a.members.required]
			if a.members.approve {
				v.MembersMode = "approve"
			}
		}
		if a.hist != nil {
			v.HPlayers, v.HMatches, v.HSum = a.hist.players(), a.hist.matches(50), a.hist.summary()
		}
		if a.bsx.Rooms != nil {
			v.RoomsNow = len(a.bsx.Rooms())
		}
	}
	if v.LoggedIn && !a.feat.BSX {
		for _, c := range gameCores {
			var files []adminGameFile
			for _, ri := range a.lib.listOne(filepath.Join(a.lib.dir, c.Dir)) {
				files = append(files, adminGameFile{ri.name, ri.size})
			}
			sort.Slice(files, func(i, j int) bool { return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name) })
			v.Games = append(v.Games, adminGames{c.Key, c.Label, c.Exts, c.Dir, c.Tab, files})
		}
		if b, err := os.ReadFile(a.auditPath()); err == nil {
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			for i := len(lines) - 1; i >= 0 && len(v.Audit) < 30; i-- {
				v.Audit = append(v.Audit, lines[i])
			}
		}
		a.weekView(&v)
	}
	if v.LoggedIn && a.feat.BSX {
		d, have, err := loadTown(a.bsx.Dir)
		if err != nil && v.Err == "" {
			v.Err = err.Error()
		}
		if !have {
			d = defaultTownDoc(a.bsx.Welcome)
		}
		v.Town, v.Rows, v.NewRow = d, d.Buildings, len(d.Buildings)
		v.PeopleOn = map[int]bool{}
		v.PeopleOnline = d.PeopleOnline
		for _, p := range d.People {
			v.PeopleOn[p] = true
		}
		v.SatData, _, _ = bsxFromFolder(a.bsx.Dir)
		for _, c := range gameCores {
			var files []adminGameFile
			for _, ri := range a.lib.listOne(filepath.Join(a.lib.dir, c.Dir)) {
				files = append(files, adminGameFile{ri.name, ri.size})
			}
			sort.Slice(files, func(i, j int) bool { return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name) })
			v.Games = append(v.Games, adminGames{c.Key, c.Label, c.Exts, c.Dir, c.Tab, files})
		}
		a.weekView(&v)
		for _, it := range a.bsx.Ticker.recent() {
			v.Ticker = append(v.Ticker, it.When.Format("15:04")+" "+it.Text)
		}
		t := d.expand(a.bsx.fill())
		v.NowWelcome = string(bsxText(t.Welcome, true))
		if len(t.Folders) > 0 {
			v.NowRoom = string(bsxText(t.Folders[0].Message, true))
		}
		v.Version, _, _ = bsxCurrent(a.bsx)
		v.Lists = []adminListOption{{"", "No list"}, {"rooms", "Rooms with someone waiting (pick one to join)"}, {"games", "The server's games"}, {"scores", "High scores"}, {"rxtest", "Receiver test (diagnostic)"}}
		if a.members != nil {
			v.Lists = append(v.Lists, adminListOption{"member", "Member Office (each player's own card, matches and scores)"})
		}
		if ar := a.bsx.Articles; ar != nil {
			v.ArticlesOn = true
			v.Lists = append(v.Lists, adminListOption{"articles", "Articles (all)"})
			for _, c := range ar.categories() {
				v.Lists = append(v.Lists, adminListOption{"articles:" + c, "Articles: " + c})
			}
			for _, c := range ar.categories() {
				v.Lists = append(v.Lists, adminListOption{"magazine:" + c, "Magazine: " + c + " (one line, its articles as pages)"})
			}
			v.Lists = append(v.Lists, adminListOption{"daily", "Daily paper (rooms, records, scores, the week's articles, the day's news)"})
			for _, x := range ar.all() {
				_, lines := viewLines(viewDoc{Title: x.Title, Body: x.Text})
				aa := adminArticle{x, x.When.Format("2006-01-02 15:04"), viewUTF8(strings.Join(lines, "\n")), nil}
				for i, p := range x.Pictures {
					aa.Pics = append(aa.Pics, adminArticlePic{p, i + 1, picLines(p.Caption)})
				}
				v.Articles = append(v.Articles, aa)
			}
		}
		if p := a.bsx.Polls; p != nil {
			v.PollsOn = true
			v.Polls = p.all()
			v.Live = p.liveStatus()
			v.Lists = append(v.Lists, adminListOption{"polls", "Polls and quizzes"})
		}
		if r := a.bsx.Radio; r != nil {
			v.RadioOn = true
			v.Lists = append(v.Lists, adminListOption{"radio", "Radio (the stations, what plays)"})
			now := map[int]radioNow{}
			for _, n := range r.nowPlaying() {
				now[n.ID] = n
			}
			r.mu.Lock()
			where := map[string][]string{}
			for _, st := range r.Stations {
				for _, t := range st.Tracks {
					where[t.File] = append(where[t.File], st.Name)
				}
			}
			for _, st := range r.Stations {
				ar := adminRadio{ID: st.ID, Name: st.Name, Shuffle: st.Shuffle}
				n := now[st.ID]
				if n.On {
					ar.Now = onAirText(n)
					ar.Elapsed = mss(n.Elapsed) + " / " + mss(n.Length)
					if n.Length > 0 {
						ar.Pct = int(n.Elapsed * 100 / n.Length)
					}
				}
				var total, on time.Duration
				has := map[string]bool{}
				for i, t := range st.Tracks {
					d := time.Duration(t.Ms) * time.Millisecond
					total += d
					if !t.Off {
						on += d
						ar.NOn++
					}
					has[t.File] = true
					ar.Tracks = append(ar.Tracks, adminRadioTrack{i, t.Title, t.Artist, mss(d), n.On && i == n.Song, t.Off})
				}
				ar.Total, ar.On = mss(total), mss(on)
				ar.Timed = len(st.Hours) > 0
				ar.Hours = hoursRows(st.Hours)
				switch {
				case !ar.Timed:
					ar.Status = "On the air all the time"
				case n.Off && !n.Back.IsZero():
					ar.Status = "Off the air: back " + n.Back.Format("Mon 2 Jan 15:04")
				case n.Off:
					ar.Status = "Off the air"
				default:
					ar.Status = "On the air until " + n.Until.Format("Mon 15:04")
				}
				for _, t := range r.Library {
					if !has[t.File] {
						ar.Missing = append(ar.Missing, adminRadioSong{t.File, t.Title, t.Artist, mss(time.Duration(t.Ms) * time.Millisecond), ""})
					}
				}
				v.Radio = append(v.Radio, ar)
			}
			for _, t := range r.Library {
				w := strings.Join(where[t.File], ", ")
				if w == "" {
					w = "no station"
				}
				v.RadioLib = append(v.RadioLib, adminRadioSong{t.File, t.Title, t.Artist, mss(time.Duration(t.Ms) * time.Millisecond), w})
			}
			v.RadioAccept = r.tools.accept()
			v.RadioFormats, v.RadioNoTools = r.tools.formats()
			v.RadioSlow = r.tools.slow()
			v.RadioQueue = r.queueStatus()
			v.RadioPlain = r.Look == "plain"
			r.mu.Unlock()
		}
		if a.bsx.Mags != nil {
			v.MagsOn = true
			v.MagsInbox, _ = filepath.Abs(filepath.Join(a.bsx.Mags.dir, "inbox"))
			a.magsView(&v)
			v.Lists = append(v.Lists, adminListOption{"magazines", "Magazines (the shelf of scanned magazines)"})
		}
		v.Lists = append(v.Lists, adminListOption{"schedule", "Schedule (the town's week: programs, radio, TV, the boss, quizzes, challenges)"})
		if ps := a.bsx.Programs; ps != nil {
			v.ProgramsOn = true
			v.Lists = append(v.Lists, adminListOption{"programs", "Programs (the broadcast list: on now, and later)"})
			if ps.tv != nil {
				v.TV = a.tvView(ps)
				for _, c := range v.TV.Channels {
					v.Lists = append(v.Lists, adminListOption{"tv:" + c.ID, "TV channel: " + c.Name})
				}
			}
			now := ps.now()
			v.ProgramsDir, _ = filepath.Abs(ps.dir)
			v.ServerTime = now.In(broadcastZone()).Format("Mon 15:04 MST")
			for _, p := range ps.list() {
				ap := adminProgram{Folder: p.Folder, Title: p.Title, Status: p.status(now), Size: programMB(p.Size), ID: p.ID,
					Files: len(p.Files), Off: p.Off, Timed: len(p.Hours) > 0 && !p.Sched, Sched: p.Sched, Hours: hoursRows(p.Hours), Kind: "SNES game"}
				switch {
				case strings.EqualFold(filepath.Ext(p.Files[0].Name), ".bs"):
					ap.Kind = "Satellaview (.bs)"
				case len(p.Files) > 1:
					ap.Kind = "SNES game with MSU-1"
				}
				for _, f := range p.Files[1:] {
					if strings.EqualFold(filepath.Ext(f.Name), ".pcm") {
						ap.Tracks++
					}
				}
				v.Programs = append(v.Programs, ap)
			}
		}
		if bo := a.bsx.Boss; bo != nil {
			v.BossOn = true
			v.BossArts = bossArts
			v.BossRepeats = bossRepeats
			v.RushKinds = rushKinds
			for i, r := range bo.ranking() {
				v.Rush = append(v.Rush, adminRushRow{i + 1, r.Name, r.Score, r.Bosses, r.Of, mmss(r.Secs), r.At.In(broadcastZone()).Format("Mon 2 Jan 15:04"), r.Rush})
			}
			v.Mechs = bossPresetOrder
			if ar := a.bsx.Armory; ar != nil {
				v.ArmoryOn, v.GearJSON, v.Heroes = true, ar.gearJSON(), ar.list()
				if h := a.bsx.Duel; h != nil {
					v.ArenaOn, v.ArenaMusic = true, h.hasMusic()
				}
			}
			v.Lists = append(v.Lists, adminListOption{"boss", "Boss event (its page; the fight while it is in town, else the armory)"}, adminListOption{"fight", "Boss fight only (an arena; the armory between fights)"}, adminListOption{"rush", "Boss rush: the best runs"}, adminListOption{"arena", "The arena: duels between players and their ranking"})
			v.OwnScene, v.ArtV = bo.ownScene(), bo.artVersion()
			v.SceneKind, v.SceneKinds = bo.sceneKind(), sceneKinds
			v.RushKinds, v.OwnTempers, v.OwnElems = bo.rushChoices(), ownTempers, ownElemLabels
			for _, o := range bo.ownList() {
				v.OwnBosses = append(v.OwnBosses, adminOwn(bo, o))
			}
			if e, ph, hs := bo.snapshot(); e != nil {
				ab := &adminBoss{Name: e.Name, Phase: ph, Start: e.Start.Format("Mon 2 Jan 15:04"), End: e.End.Format("Mon 2 Jan 15:04"), Left: e.Left, HP: e.HP, Rev: e.Rev}
				if e.HP > 0 {
					ab.Pct = e.Left * 100 / e.HP
				}
				for i, h := range hs {
					if i == 10 {
						break
					}
					ab.Hitters = append(ab.Hitters, fmt.Sprintf("%d. %s %d", i+1, h.Name, h.HP))
				}
				_, err := os.Stat(bo.picPath())
				ab.Pic = err == nil
				ab.Power, ab.Weak, ab.Pace, ab.Music, ab.Art, ab.OwnPic = e.Power, e.Weak, e.Pace, bo.hasMusic(), e.Art, bo.ownFrames()
				ab.Repeat, ab.Hide, ab.Hours = e.Repeat, e.Hide, max(1, int(e.End.Sub(e.Start).Hours()+0.5))
				ab.Level, ab.Even, ab.SuggestHP = e.level(), e.Even, bossHPFor(e.level())
				if e.rush() {
					ab.RushNow, ab.RushOf = e.Stage+1, len(e.Rush)
					for _, st := range e.Rush {
						ab.RushNames = append(ab.RushNames, st.Name)
					}
				}
				if n := e.next(bo.now()); !n.IsZero() {
					ab.Next = n.In(broadcastZone()).Format("Mon 2 Jan 15:04")
				}
				if ab.Art == "" && !ab.OwnPic {
					ab.Art = "seraph" // (what it shows)
				}
				if a.bsx.Battle != nil {
					ab.Fighters = a.bsx.Battle.fighters()
				}
				d := bo.defOf(e)
				ab.Mech, ab.DefJSON = e.Mech, bossDefJSON(d)
				if ab.Mech == "" {
					ab.Mech = "classic"
				}
				k := d.phaseAt(e.Left, e.HP)
				ab.PhaseNow = fmt.Sprintf("%s (phase %d of %d)", d.Phases[k].Name, k+1, len(d.Phases))
				for _, f := range e.Found {
					ab.Found = append(ab.Found, strings.ToLower(secret(f.What))+" ("+f.By+")")
				}
				ab.Attack = bossFrame(bo.curFrames(), 1) != nil
				v.Boss = ab
			}
		}
		if b := a.bsx.Board; b != nil {
			v.Lists = append(v.Lists, adminListOption{"board", "Challenge board (challenges and quick messages)"})
			cs, ms := b.snapshot()
			now := time.Now()
			for _, c := range cs {
				v.Challenges = append(v.Challenges, adminChallenge{c.N, challengeLine(c, now), strings.Join(c.In, ", ")})
			}
			for _, m := range ms {
				v.Messages = append(v.Messages, m.When.Format("15:04")+" "+m.Who+": "+m.Text)
			}
		}
		if a.bsx.Feeds != nil {
			v.Lists = append(v.Lists, adminListOption{"news", "News from all feeds"})
			a.bsx.Feeds.mu.Lock()
			for _, s := range a.bsx.Feeds.list {
				v.Lists = append(v.Lists, adminListOption{"news:" + s.Name, "News: " + s.Name})
			}
			a.bsx.Feeds.mu.Unlock()
		}
		if f := a.bsx.Feeds; f != nil {
			v.NewsOn = true
			f.mu.Lock()
			for _, s := range f.list {
				af := adminFeed{Name: s.Name, URL: s.URL, Error: s.Error, Approve: s.Approve, Hook: s.Hook, Secret: s.Secret, Refused: s.Refused}
				if !s.Fetched.IsZero() {
					af.Fetched = s.Fetched.Format("2006-01-02 15:04")
				}
				if s.Hook != "" {
					af.HookURL = hookBase(q) + "/hook/" + s.HookID
					if !s.Heard.IsZero() {
						af.Heard = s.Heard.Format("2006-01-02 15:04")
					}
				}
				for _, it := range s.Items {
					w := ""
					if !it.When.IsZero() {
						w = it.When.Format("2006-01-02")
					}
					af.Items = append(af.Items, adminFeedItem{it.ID, it.Title, w, it.Approved, it.Rejected})
				}
				v.Feeds = append(v.Feeds, af)
			}
			f.mu.Unlock()
		}
		if b, err := os.ReadFile(a.auditPath()); err == nil {
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			for i := len(lines) - 1; i >= 0 && len(v.Audit) < 30; i-- {
				v.Audit = append(v.Audit, lines[i])
			}
		}
	}
	if err := adminTmpl.Execute(w, v); err != nil {
		log.Printf("admin page: %v", err)
	}
}

var adminTmpl = template.Must(template.New("admin").Funcs(template.FuncMap{
	"sel":      func(a, b int) bool { return a == b },
	"defcol":   func() articleColours { return defaultColours },
	"weeksN":   func() []int { return []int{1, 2, 3, 4, 5, 6, 7, 8} },
	"add":      func(a, b int) int { return a + b },
	"seq":      func(n int) []int { return make([]int, n) },
	"hex":      func(v uint16) string { return fmt.Sprintf("%04X", v) },
	"kb":       func(n int64) string { return fmt.Sprintf("%.0f kB", float64(n)/1024) },
	"font":     func() string { return adminFontB64 },
	"uicss":    func() template.CSS { return template.CSS(uiCSS + schedCSS) },
	"lookface": func(l lookState) template.CSS { return template.CSS(lookFace(l)) },
	"key":      func(i int) string { return string("ABXY"[i&3]) },
	"when":     func(t time.Time) string { return t.Local().Format("Mon 2 Jan 15:04") },
	"day":      func(t time.Time) string { return t.Local().Format("2 Jan 2006") },
	"hours": func(min int) string {
		if min < 60 {
			return fmt.Sprintf("%d min", min)
		}
		return fmt.Sprintf("%d h %02d", min/60, min%60)
	},
}).Parse(adminHTML))

// ---------------------------------------------------------------- the boss

func (a *admin) postBoss(q *http.Request, path string) (string, error) {
	b := a.bsx.Boss
	if b == nil {
		return "", errors.New("No boss on this server.")
	}
	switch path {
	case "/boss/remove":
		if !b.remove() {
			return "", errors.New("There is no boss.")
		}
		a.audit(q, "removed the boss")
		return "The boss is gone.", nil
	case "/boss/rushclear":
		if err := b.clearRanking(); err != nil {
			return "", err
		}
		a.audit(q, "cleared the boss rush ranking")
		return "The boss rush ranking is empty.", nil
	case "/boss/hit":
		if err := b.testHit(10); err != nil {
			return "", err
		}
		return "Hit it for 10 HP (as Server).", nil
	case "/boss/fight":
		return "The fight is set.", a.bossFight(q)
	case "/boss/sprites":
		idle, err := formFiles(q, "idle")
		if err != nil {
			return "", errors.New("Pick its idle frame (a PNG).")
		}
		var attack []byte
		if at, err := formFiles(q, "attack"); err == nil && len(at[0].data) > 0 {
			attack = at[0].data
		}
		if err := b.setSprites(idle[0].data, attack); err != nil {
			return "", fmt.Errorf("Its frames: %v", err)
		}
		a.audit(q, "gave the boss its own frames")
		return "Its own frames are set; the fight going on shows them.", nil
	case "/boss/own/add", "/boss/own/save":
		o := ownBoss{Key: q.FormValue("key"), Name: q.FormValue("name"), Base: q.FormValue("base"), Look: q.FormValue("look"),
			Weak: q.FormValue("weak"), Strong: q.FormValue("strong"), Temper: q.FormValue("temper"), Hint: q.FormValue("hint")}
		if o.Look == "own" {
			o.Look = ""
		}
		if path == "/boss/own/add" {
			o.Key = ""
		} else { // its names: phase.<a phase's name in its base>, name.<a move's>, line.<a phase's>
			old, ok := b.own(o.Key)
			if !ok {
				return "", errors.New("No such boss of your own.")
			}
			if o.Base == old.Base {
				o.Phases, o.Names, o.Lines = map[string]string{}, map[string]string{}, map[string]string{}
				for k, v := range q.PostForm {
					if n, ok := strings.CutPrefix(k, "phase."); ok && strings.TrimSpace(v[0]) != "" && strings.TrimSpace(v[0]) != n {
						o.Phases[n] = strings.TrimSpace(v[0])
					}
					if n, ok := strings.CutPrefix(k, "name."); ok && strings.TrimSpace(v[0]) != "" && strings.TrimSpace(v[0]) != n {
						o.Names[n] = strings.TrimSpace(v[0])
					}
					if n, ok := strings.CutPrefix(k, "line."); ok && strings.TrimSpace(v[0]) != "" {
						o.Lines[n] = strings.TrimSpace(v[0])
					}
				}
			}
		}
		key, err := b.ownPut(o)
		if err != nil {
			return "", err
		}
		a.audit(q, "saved a boss of its own: "+strings.TrimSpace(o.Name))
		if path == "/boss/own/add" {
			return strings.TrimSpace(o.Name) + " is in your bosses (" + key + "): send it under A new boss, or name its moves on its card.", nil
		}
		return strings.TrimSpace(o.Name) + " is saved; fights started from now on have it so.", nil
	case "/boss/own/frames":
		idle, err := formFiles(q, "idle")
		if err != nil {
			return "", errors.New("Pick its idle frame (a PNG).")
		}
		var attack []byte
		if at, err := formFiles(q, "attack"); err == nil && len(at[0].data) > 0 {
			attack = at[0].data
		}
		if err := b.ownFramesSet(q.FormValue("key"), idle[0].data, attack); err != nil {
			return "", fmt.Errorf("Its frames: %v", err)
		}
		a.audit(q, "gave a boss of its own its frames")
		return "Its own frames are set.", nil
	case "/boss/own/music":
		data, err := musicForm(q)
		if err != nil {
			return "", err
		}
		if err := b.ownMusicSet(q.FormValue("key"), data); err != nil {
			return "", err
		}
		if data == nil {
			a.audit(q, "took a boss of its own's music off")
			return "It has no music of its own now: its fights play the music sent with it.", nil
		}
		a.audit(q, "gave a boss of its own its battle music")
		return "Its battle music is set: its fights play it, and a boss rush when it comes.", nil
	case "/boss/own/remove":
		if err := b.ownRemove(q.FormValue("key")); err != nil {
			return "", err
		}
		a.audit(q, "removed a boss of its own")
		return "It is gone from your bosses.", nil
	case "/boss/scenekind":
		if err := b.setSceneKind(q.FormValue("kind")); err != nil {
			return "", err
		}
		a.audit(q, "picked the built-in battlefield "+q.FormValue("kind"))
		if b.ownScene() {
			return "The built-in battlefield is picked; the own picture still comes before it.", nil
		}
		return "The battlefield is picked; fights started from now on show it.", nil
	case "/boss/scene":
		if q.FormValue("drawn") != "" {
			if err := b.setScene(nil); err != nil {
				return "", err
			}
			a.audit(q, "set the built-in battlefield back")
			return "The built-in battlefield is back.", nil
		}
		pic, err := formFiles(q, "scene")
		if err != nil {
			return "", errors.New("Pick a picture for the battlefield (a PNG).")
		}
		if err := b.setScene(pic[0].data); err != nil {
			return "", fmt.Errorf("The battlefield: %v", err)
		}
		a.audit(q, "set an own battlefield")
		return "The battlefield is set; fights started from now on show it.", nil
	case "/boss/mech":
		if raw := strings.TrimSpace(q.FormValue("json")); raw != "" && q.FormValue("use") == "json" {
			if err := b.setDef(raw); err != nil {
				return "", err
			}
			a.audit(q, "set the boss's own mechanics")
			return "Its own mechanics are set.", nil
		}
		if err := b.setMech(q.FormValue("mech")); err != nil {
			return "", err
		}
		a.audit(q, "set the boss's mechanics "+q.FormValue("mech"))
		return "Its mechanics are set.", nil
	case "/boss/forget":
		if err := b.forgetFound(); err != nil {
			return "", err
		}
		a.audit(q, "forgot the boss's secrets")
		return "Its secrets are hidden again.", nil
	case "/boss/again":
		mins, err := strconv.Atoi(strings.TrimSpace(q.FormValue("minutes")))
		hours, _ := strconv.Atoi(strings.TrimSpace(q.FormValue("hours")))
		if err != nil {
			return "", errors.New("Start in 0 to 10080 minutes.")
		}
		if err := b.again(mins, hours, q.FormValue("hide") != ""); err != nil {
			return "", err
		}
		e, _, _ := b.snapshot()
		a.audit(q, "brought the boss back: "+e.Name)
		if mins == 0 {
			return e.Name + " is back in town with all its HP.", nil
		}
		return fmt.Sprintf("%s comes back in %d minutes with all its HP.", e.Name, mins), nil
	case "/boss/repeat":
		if err := b.setRepeat(q.FormValue("repeat"), q.FormValue("hide") != ""); err != nil {
			return "", err
		}
		e, _, _ := b.snapshot()
		a.audit(q, "set how the boss comes back: "+q.FormValue("repeat"))
		switch e.Repeat {
		case "daily":
			return e.Name + " comes back every day at " + e.Start.In(broadcastZone()).Format("15:04") + ".", nil
		case "weekly":
			return e.Name + " comes back every " + e.Start.In(broadcastZone()).Format("Monday 15:04") + ".", nil
		}
		return e.Name + " comes once.", nil
	}
	hp, _ := strconv.Atoi(strings.TrimSpace(q.FormValue("hp")))
	hours, _ := strconv.Atoi(strings.TrimSpace(q.FormValue("hours")))
	// when it comes: a day and hour on the broadcast's clock (as given), or
	// minutes from now
	mins, err := strconv.Atoi(strings.TrimSpace(q.FormValue("minutes")))
	start := time.Now().Add(time.Duration(mins) * time.Minute)
	if at := strings.TrimSpace(q.FormValue("at")); at != "" {
		t, e := time.ParseInLocation("2006-01-02T15:04", at, broadcastZone())
		mins, err, start = int(time.Until(t).Minutes()), e, t
		if mins < 0 && mins > -2 { // (this minute: now)
			mins, start = 0, time.Now()
		}
	} else if strings.TrimSpace(q.FormValue("minutes")) == "" {
		mins, err, start = 0, nil, time.Now()
	}
	if err != nil || mins < 0 || mins > 7*24*60 {
		return "", errors.New("It comes from now to a week on.")
	}
	var pic []byte
	if q.MultipartForm != nil {
		for _, fh := range q.MultipartForm.File["picture"] {
			if f, err := fh.Open(); err == nil {
				pic, _ = io.ReadAll(io.LimitReader(f, articleImageMax+1))
				f.Close()
			}
		}
	}
	if len(pic) > articleImageMax {
		return "", errors.New("The picture is too large.")
	}
	name := q.FormValue("name")
	art := q.FormValue("art")
	own := q.FormValue("own")
	if own != "" {
		o, ok := b.own(own)
		if !ok {
			return "", errors.New("No such boss of your own.")
		}
		if strings.TrimSpace(name) == "" {
			name = o.Name
		}
	}
	if len(pic) > 0 {
		art = "" // a picture of its own
	}
	if err := b.set(name, hp, start, hours, pic, art); err != nil {
		return "", err
	}
	if m := q.FormValue("mech"); own == "" && m != "" && m != "classic" {
		if err := b.setMech(m); err != nil {
			return "", err
		}
	}
	if own != "" { // one of yours: its look and mechanics
		if err := b.useOwn(own); err != nil {
			return "", err
		}
	}
	if err := a.bossFight(q); err != nil {
		return "", err
	}
	if err := b.setRepeat(q.FormValue("repeat"), q.FormValue("hide") != ""); err != nil {
		return "", err
	}
	if err := b.setRush(q.Form["then"]); err != nil {
		return "", err
	}
	a.audit(q, "set the boss "+strings.TrimSpace(name))
	if e, _, _ := b.snapshot(); e.rush() {
		if mins == 0 {
			return fmt.Sprintf("A boss rush of %d is in town now, %s first.", len(e.Rush), strings.TrimSpace(name)), nil
		}
		return fmt.Sprintf("A boss rush of %d comes %s, %s first.", len(e.Rush), e.Start.In(broadcastZone()).Format("Mon 2 Jan 15:04"), strings.TrimSpace(name)), nil
	}
	if mins == 0 {
		return strings.TrimSpace(name) + " is in town now.", nil
	}
	e, _, _ := b.snapshot()
	return fmt.Sprintf("%s comes %s.", strings.TrimSpace(name), e.Start.In(broadcastZone()).Format("Mon 2 Jan 15:04")), nil
}

// bossFight: the fight's strength, weakness and music from a form.
func (a *admin) bossFight(q *http.Request) error {
	b := a.bsx.Boss
	power, _ := strconv.Atoi(q.FormValue("power"))
	weak, _ := strconv.Atoi(q.FormValue("weak"))
	pace, _ := strconv.Atoi(q.FormValue("pace"))
	if err := b.setFight(power, weak, pace); err != nil {
		return err
	}
	if lv := strings.TrimSpace(q.FormValue("level")); lv != "" { // its level, and everyone's (empty: their own)
		level, err := strconv.Atoi(lv)
		if err != nil {
			return errors.New("Its level: a number.")
		}
		even := 0
		if ev := strings.TrimSpace(q.FormValue("even")); ev != "" {
			if even, err = strconv.Atoi(ev); err != nil {
				return errors.New("Everyone's level: a number, or empty.")
			}
		}
		if err := b.setLevels(level, even); err != nil {
			return err
		}
	}
	if look := q.Form["look"]; len(look) > 0 { // (the card's form: the boss's look now)
		if err := b.setLook(look[0]); err != nil {
			return err
		}
	}
	if q.FormValue("nomusic") != "" {
		b.setMusic(nil)
	}
	if q.MultipartForm != nil {
		for _, fh := range q.MultipartForm.File["music"] {
			f, err := fh.Open()
			if err != nil {
				continue
			}
			data, _ := io.ReadAll(io.LimitReader(f, radioFileMax+1))
			f.Close()
			if err := b.setMusic(data); err != nil {
				return err
			}
		}
	}
	return nil
}

type adminBoss struct {
	Mech, DefJSON           string
	Found                   []string
	PhaseNow                string
	Name, Phase, Start, End string
	Left, HP, Pct           int
	Hitters                 []string
	Pic                     bool
	Rev                     int
	Power, Weak, Pace       int
	Level, Even, SuggestHP  int // its level, everyone's (0 their own), the HP for about 4 minutes on it
	Music                   bool
	Fighters                []string
	Art                     string
	OwnPic                  bool
	Attack                  bool     // its frames have an attack one
	Repeat                  string   // it comes back: "", "daily", "weekly"
	Hide                    bool     // its secrets hidden again each time
	Next                    string   // its next coming (repeating)
	Hours                   int      // its time
	RushNow, RushOf         int      // a rush: its boss now (1 the first), of how many (0: no rush)
	RushNames               []string // its bosses
}

// adminRushRow: a line of the rush ranking.
type adminRushRow struct {
	Rank           int
	Name           string
	Score          int
	Bosses, Of     int
	Time, At, Rush string
}

// ---------------------------------------------------------------- the armory

func (a *admin) postArmory(q *http.Request, path string) (string, error) {
	ar := a.bsx.Armory
	if ar == nil {
		return "", errors.New("No armory on this server.")
	}
	switch path {
	case "/armory/gear":
		if err := ar.setGear([]byte(q.FormValue("json"))); err != nil {
			return "", err
		}
		a.audit(q, "set the armory's gear")
		return "The armory is set.", nil
	case "/armory/reset":
		if err := ar.resetGear(); err != nil {
			return "", err
		}
		a.audit(q, "reset the armory's gear")
		return "The armory is as it came.", nil
	case "/armory/give":
		n, err := strconv.Atoi(strings.TrimSpace(q.FormValue("shards")))
		if err != nil || n < -99999 || n > 99999 {
			return "", errors.New("Shards: a number.")
		}
		if err := ar.give(q.FormValue("name"), n); err != nil {
			return "", err
		}
		a.audit(q, fmt.Sprintf("gave %s %d shards", q.FormValue("name"), n))
		return fmt.Sprintf("%s got %d shards.", q.FormValue("name"), n), nil
	case "/armory/level":
		n, err := strconv.Atoi(strings.TrimSpace(q.FormValue("level")))
		if err != nil {
			return "", errors.New("Level: a number.")
		}
		if err := ar.setLevel(q.FormValue("name"), n); err != nil {
			return "", err
		}
		a.audit(q, fmt.Sprintf("set %s's level to %d", q.FormValue("name"), n))
		return fmt.Sprintf("%s is level %d.", q.FormValue("name"), n), nil
	case "/armory/forget":
		if err := ar.forget(q.FormValue("name")); err != nil {
			return "", err
		}
		a.audit(q, "started "+q.FormValue("name")+" over")
		return q.FormValue("name") + " starts over.", nil
	}
	return "", errors.New("No such page.")
}

// ---------------------------------------------------------------- the radio

func (a *admin) postRadio(q *http.Request, path string) (string, error) {
	r := a.bsx.Radio
	if r == nil {
		return "", errors.New("No radio on this server.")
	}
	id, _ := strconv.Atoi(q.FormValue("st"))
	switch path {
	case "/radio/station":
		n, err := r.addStation(q.FormValue("name"))
		if err != nil {
			return "", err
		}
		a.audit(q, "added the radio station "+q.FormValue("name"))
		return fmt.Sprintf("Station %d is on the air: add songs to it.", n), nil
	case "/radio/rename":
		return "Renamed.", r.renameStation(id, q.FormValue("name"))
	case "/radio/look":
		look := q.FormValue("look")
		if err := r.setLook(look); err != nil {
			return "", err
		}
		a.audit(q, "set the radio's look in the town to "+look)
		if look == "plain" {
			return "The town's radio is the plain page from the next broadcast.", nil
		}
		return "The town's radio is its own program from the next broadcast.", nil
	case "/radio/remove":
		a.audit(q, "removed a radio station")
		return "The station is gone (its songs stay in the library).", r.removeStation(id)
	case "/radio/track":
		i, _ := strconv.Atoi(q.FormValue("i"))
		return "", r.trackAction(id, i, q.FormValue("do"))
	case "/radio/add":
		n := 0
		for _, f := range q.Form["file"] {
			if err := r.addFromLibrary(id, f); err != nil {
				return "", err
			}
			n++
		}
		return fmt.Sprintf("Added %d songs to the list.", n), nil
	case "/radio/hours":
		hours, err := formHours(q)
		if err != nil {
			return "", err
		}
		if err := r.setHours(id, hours); err != nil {
			return "", err
		}
		a.audit(q, "set a radio station's times")
		if len(hours) == 0 {
			return "On the air all the time.", nil
		}
		return "The times are saved.", nil
	case "/radio/song":
		if q.FormValue("do") == "delete" {
			a.audit(q, "deleted a song from the radio's library")
			return "The song is gone.", r.libraryDelete(q.FormValue("file"))
		}
		return "Saved.", r.libraryEdit(q.FormValue("file"), q.FormValue("title"), q.FormValue("artist"))
	}
	if q.MultipartForm == nil || len(q.MultipartForm.File["songs"]) == 0 {
		return "", errors.New("Pick one or more songs.")
	}
	var added, errs []string
	queued := 0
	for _, fh := range q.MultipartForm.File["songs"] {
		f, err := fh.Open()
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(f, radioFileMax+1))
		f.Close()
		// an MP3 at once, and a module libxmp reads (it plays as it is on the
		// MiSTers, bsx_radio_modules.go); another format in the background
		// (bsx_radio_queue.go)
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		_, isMod := radioXmpInfo(context.Background(), b)
		if ext != ".mp3" && !(radioModuleExt[ext] && isMod) {
			if err := r.enqueue(id, b, fh.Filename); err != nil {
				errs = append(errs, err.Error())
			} else {
				queued++
			}
			continue
		}
		t, err := r.upload(id, b, fh.Filename)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		added = append(added, t.Title)
	}
	if len(added)+queued > 0 {
		a.audit(q, fmt.Sprintf("added %d songs to the radio, %d to be made into MP3", len(added), queued))
	}
	msg := fmt.Sprintf("Added %d songs.", len(added))
	if queued > 0 {
		msg = fmt.Sprintf("Added %d. %d more are being made into MP3: they come on the station when they are ready (a long module takes a while on a Raspberry Pi; reload this page to see).", len(added), queued)
	}
	if len(errs) > 0 {
		log.Printf("admin: radio upload: %s", strings.Join(errs, " "))
		return "", fmt.Errorf("%s %s", msg, strings.Join(errs, " "))
	}
	return msg, nil
}

type adminRadio struct {
	ID        int
	Name, Now string
	Elapsed   string
	Pct       int
	Tracks    []adminRadioTrack
	On, Total string
	Shuffle   bool
	NOn       int
	Missing   []adminRadioSong // library songs not on this list
	Hours     []adminRadioHours
	Timed     bool
	Status    string
}

// hhmm: "18:30" as minutes after midnight ("24:00" the end of the day).
func hhmm(s string) (int, bool) {
	var h, m int
	if n, _ := fmt.Sscanf(strings.TrimSpace(s), "%d:%d", &h, &m); n != 2 || h < 0 || m < 0 || m > 59 || h*60+m > 1440 {
		return 0, false
	}
	return h*60 + m, true
}

type adminRadioHours struct {
	N        int
	Days     [7]bool
	From, To string
}

// hoursRows: blocks of hours as the page's rows, with two empty ones to add
// to (the radio's stations and the programs).
func hoursRows(hours []radioBlock) []adminRadioHours {
	var out []adminRadioHours
	for i, b := range hours {
		h := adminRadioHours{N: i, From: fmt.Sprintf("%02d:%02d", b.From/60, b.From%60), To: fmt.Sprintf("%02d:%02d", b.To/60, b.To%60)}
		for d := 0; d < 7; d++ {
			h.Days[d] = b.Days&(1<<d) != 0
		}
		out = append(out, h)
	}
	for i := len(out); i < len(hours)+2; i++ {
		out = append(out, adminRadioHours{N: i})
	}
	return out
}

// formHours: the hours form ("mode" always or times, days_N, from_N, to_N):
// none for always.
func formHours(q *http.Request) ([]radioBlock, error) {
	var hours []radioBlock
	if q.FormValue("mode") != "times" {
		return nil, nil
	}
	for n := 0; n < 26; n++ {
		k := strconv.Itoa(n)
		var days uint8
		for _, d := range q.Form["days_"+k] {
			if v, err := strconv.Atoi(d); err == nil && v >= 0 && v < 7 {
				days |= 1 << v
			}
		}
		from, okf := hhmm(q.FormValue("from_" + k))
		to, okt := hhmm(q.FormValue("to_" + k))
		if days == 0 && !okf && !okt {
			continue // an empty row
		}
		if days == 0 || !okf || !okt {
			return nil, errors.New("Each time needs its days, a start and an end.")
		}
		hours = append(hours, radioBlock{days, from, to})
	}
	if len(hours) == 0 {
		return nil, errors.New("Add a time, or pick Always.")
	}
	return hours, nil
}

// adminProgram: a program of the broadcast list on the page.
type adminProgram struct {
	Folder, Title, Status, Size, Kind, ID string
	Files, Tracks                         int
	Off, Timed, Sched                     bool
	Hours                                 []adminRadioHours
}

// postPrograms: the broadcast list's forms.
func (a *admin) postPrograms(q *http.Request, path string) (string, error) {
	ps := a.bsx.Programs
	if ps == nil {
		return "", errors.New("No broadcast list on this server.")
	}
	folder := q.FormValue("folder")
	switch path {
	case "/programs/save":
		hours, err := formHours(q)
		if err != nil {
			return "", err
		}
		m := programMeta{Title: q.FormValue("title"), Hours: hours, Off: q.FormValue("off") != "", Sched: q.FormValue("mode") == "sched"}
		if err := ps.setMeta(folder, m); err != nil {
			return "", err
		}
		a.audit(q, "saved the program "+folder)
		return "Saved.", nil
	case "/programs/upload":
		files, err := formFiles(q, "files")
		if err != nil {
			return "", err
		}
		in := map[string][]byte{}
		for _, f := range files {
			in[filepath.Base(f.name)] = f.data
		}
		got, err := ps.add(folder, in)
		if err != nil {
			return "", err
		}
		a.audit(q, "added files to the program "+got)
		return fmt.Sprintf("%d files in %s.", len(files), got), nil
	case "/programs/remove":
		if err := ps.remove(folder); err != nil {
			return "", err
		}
		if ps.tv != nil {
			ps.tv.dropProgram(folder)
		}
		a.audit(q, "removed the program "+folder)
		return "The program and its files are gone.", nil
	}
	return "", errors.New("unknown form")
}

type adminRadioTrack struct {
	I                   int
	Title, Artist, Time string
	Playing, Off        bool
}

type adminRadioSong struct {
	File, Title, Artist, Time, Where string
}

func mss(d time.Duration) string {
	s := int(d / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// adminTV: the TV schedule's tab (bsx_tv.go): the channels and their slots
// for the page's script, the programs to pick, and the broadcast's day.
type adminTV struct {
	Channels []adminTVChannel `json:"channels"`
	Programs []adminTVProgram `json:"programs"`
	Today    string           `json:"today"` // the broadcast's day (2006-01-02)
	Now      int              `json:"now"`   // minutes into it
}

type adminTVChannel struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Where []string      `json:"where"` // the buildings that show it
	Slots []adminTVSlot `json:"slots"`
}

type adminTVSlot struct {
	ID      string `json:"id"`
	Date    string `json:"date"`
	From    int    `json:"from"`
	To      int    `json:"to"`
	Program string `json:"program"`
	Title   string `json:"title"`
}

type adminTVProgram struct {
	Folder string `json:"folder"`
	Title  string `json:"title"`
	Sched  bool   `json:"sched"` // only on channels
}

func (a *admin) tvView(ps *programStore) adminTV {
	now := ps.now().In(broadcastZone())
	v := adminTV{Today: now.Format("2006-01-02"), Now: now.Hour()*60 + now.Minute(), Channels: []adminTVChannel{}, Programs: []adminTVProgram{}}
	titles := map[string]string{}
	for _, p := range ps.list() {
		titles[p.Folder] = p.title()
		v.Programs = append(v.Programs, adminTVProgram{p.Folder, p.title(), p.Sched})
	}
	town, _, _ := loadTown(a.bsx.Dir)
	for _, c := range ps.tv.channels() {
		ac := adminTVChannel{ID: c.ID, Name: c.Name, Where: []string{}, Slots: []adminTVSlot{}}
		for _, b := range town.Buildings {
			if b.List == "tv:"+c.ID {
				n := b.Name
				if n == "" && b.Building >= 0 && b.Building < len(bsxBuildings) {
					n = bsxBuildings[b.Building]
				}
				ac.Where = append(ac.Where, n)
			}
		}
		for _, sl := range c.Slots {
			t, ok := titles[sl.Program]
			if !ok {
				t = sl.Program + " (not on the server)"
			}
			ac.Slots = append(ac.Slots, adminTVSlot{sl.ID, sl.Date, sl.From, sl.To, sl.Program, t})
		}
		v.Channels = append(v.Channels, ac)
	}
	return v
}

// postTV: the TV schedule's forms.
func (a *admin) postTV(q *http.Request, path string) (string, error) {
	ps := a.bsx.Programs
	if ps == nil || ps.tv == nil {
		return "", errors.New("No TV schedule on this server.")
	}
	tv, ch := ps.tv, q.FormValue("ch")
	name := func() string {
		if c, ok := tv.channel(ch); ok {
			return c.Name
		}
		return "the channel"
	}
	switch path {
	case "/tv/channel":
		c, err := tv.newChannel(q.FormValue("name"))
		if err != nil {
			return "", err
		}
		a.audit(q, "made the TV channel "+c.Name)
		return c.Name + " is made. Put a building's list on it under Town to show it in the town.", nil
	case "/tv/rename":
		if err := tv.rename(ch, q.FormValue("name")); err != nil {
			return "", err
		}
		a.audit(q, "renamed a TV channel to "+q.FormValue("name"))
		return "Renamed.", nil
	case "/tv/remove":
		n := name()
		if err := tv.removeChannel(ch); err != nil {
			return "", err
		}
		a.audit(q, "removed the TV channel "+n)
		return n + " and its schedule are gone.", nil
	case "/tv/add":
		prog := q.FormValue("program")
		var p *bsxProgram
		for _, x := range ps.list() {
			if x.Folder == prog {
				p = x
			}
		}
		if p == nil {
			return "", errors.New("Pick a program.")
		}
		from, okf := hhmm(q.FormValue("from"))
		to, okt := hhmm(q.FormValue("to"))
		if !okf || !okt {
			return "", errors.New("Give it a start and an end.")
		}
		n, err := tv.add(ch, tvAdd{Date: q.FormValue("date"), From: from, To: to, Program: prog, Repeat: q.FormValue("repeat"), Until: q.FormValue("until")})
		if err != nil {
			return "", err
		}
		a.audit(q, fmt.Sprintf("put %s on %s (%d)", p.title(), name(), n))
		day, _ := time.ParseInLocation("2006-01-02", q.FormValue("date"), broadcastZone())
		msg := fmt.Sprintf("%s is on %s, %s %s-%s", p.title(), name(), day.Format("Mon 2 Jan"), hm(from), hm(to))
		if n > 1 {
			msg = fmt.Sprintf("%s is on %s at %s-%s on %d days from %s", p.title(), name(), hm(from), hm(to), n, day.Format("Mon 2 Jan"))
		}
		if p.Off {
			msg += ". It is off the list: turn it on under Programs, or the town leaves it out"
		}
		return msg + ".", nil
	case "/tv/del":
		if err := tv.remove(ch, q.FormValue("slot")); err != nil {
			return "", err
		}
		a.audit(q, "took a program off "+name())
		return "Taken off the schedule.", nil
	case "/tv/copy":
		weeks, _ := strconv.Atoi(q.FormValue("weeks"))
		added, skipped, err := tv.copyWeek(ch, q.FormValue("week"), weeks)
		if err != nil {
			return "", err
		}
		a.audit(q, fmt.Sprintf("copied a week of %s to %d weeks", name(), weeks))
		msg := fmt.Sprintf("Copied: %d programs on the next %d weeks.", added, weeks)
		if weeks == 1 {
			msg = fmt.Sprintf("Copied: %d programs on the next week.", added)
		}
		if skipped > 0 {
			msg += fmt.Sprintf(" %d left out: they overlapped something there.", skipped)
		}
		return msg, nil
	}
	return "", errors.New("unknown form")
}

// adminOwnBoss: a boss of the library on the admin page.
type adminOwnBoss struct {
	ownBoss
	BaseLabel, LookLabel, Riddle string
	OwnFrames, HasMusic          bool
	Phases, Moves                []adminOwnName
}

// adminOwnName: a name of its base and its own (and a phase's line).
type adminOwnName struct{ Base, Now, Line string }

func adminOwn(b *boss, o ownBoss) adminOwnBoss {
	v := adminOwnBoss{ownBoss: o, BaseLabel: o.Base, LookLabel: "Its own frames"}
	for _, p := range bossPresetOrder {
		if p.Key == o.Base {
			v.BaseLabel = p.Label
		}
	}
	for _, a := range bossArts {
		if a.Key == o.Look {
			v.LookLabel = a.Label
		}
	}
	if raw, err := os.ReadFile(b.ownFramesPath(o.Key)); err == nil && bossFramesValid(raw) {
		v.OwnFrames = true
	}
	v.HasMusic = fileThere(b.ownMusicPath(o.Key))
	if o.Look == "" && !v.OwnFrames {
		v.LookLabel = "Its own frames (none yet: the seraph's)"
	}
	if d, err := o.def(); err == nil {
		v.Riddle = d.Hint
	}
	phases, moves := ownNames(o.Base)
	for _, n := range phases {
		v.Phases = append(v.Phases, adminOwnName{n, o.Phases[n], o.Lines[n]})
	}
	for _, n := range moves {
		v.Moves = append(v.Moves, adminOwnName{Base: n, Now: o.Names[n]})
	}
	return v
}
