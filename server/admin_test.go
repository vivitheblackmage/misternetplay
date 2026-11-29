package main

import (
	"archive/zip"
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestAdminLocal(t *testing.T) {
	for _, a := range []string{"127.0.0.1:1", "10.1.2.3:1", "192.168.0.9:1", "172.16.5.5:1", "172.31.255.1:1", "[::1]:1", "[fd12::1]:1"} {
		if !adminLocal(a) {
			t.Errorf("%s not local", a)
		}
	}
	for _, a := range []string{"8.8.8.8:1", "172.32.0.1:1", "192.0.2.1:1234", "[2001:db8::1]:1", "nonsense"} {
		if adminLocal(a) {
			t.Errorf("%s local", a)
		}
	}
}

type adminFixture struct {
	t      *testing.T
	a      *admin
	h      http.Handler
	dir    string
	cookie *http.Cookie
	csrf   string
}

func newAdminFixture(t *testing.T) *adminFixture {
	dir := t.TempDir()
	lib := &library{dir: filepath.Join(dir, "roms"), cache: map[string]romInfo{}}
	bsx := bsxConfig{On: true, Welcome: "ini welcome", Dir: filepath.Join(dir, "bsx"),
		Rooms: func() []roomInfo { return []roomInfo{{core: "SNES", host: "Alex", game: "F-Zero.sfc"}} }, Public: true}
	os.MkdirAll(bsx.Dir, 0o755)
	a := newAdmin("s3cret", "lan", bsx, lib)
	return &adminFixture{t: t, a: a, h: lib.serve("k", "", true, nil, bsx, a), dir: dir}
}

func (f *adminFixture) do(method, path, remote string, body *bytes.Buffer, ctype string, origin string) *httptest.ResponseRecorder {
	var q *http.Request
	if body != nil {
		q = httptest.NewRequest(method, path, body)
		q.Header.Set("Content-Type", ctype)
	} else {
		q = httptest.NewRequest(method, path, nil)
	}
	q.RemoteAddr = remote
	if origin != "" {
		q.Header.Set("Origin", origin)
	}
	if f.cookie != nil {
		q.AddCookie(f.cookie)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, q)
	return w
}

func (f *adminFixture) form(path string, v url.Values, origin string) *httptest.ResponseRecorder {
	return f.do("POST", path, "127.0.0.1:5000", bytes.NewBufferString(v.Encode()), "application/x-www-form-urlencoded", origin)
}

func (f *adminFixture) login() {
	w := f.form("/admin/login", url.Values{"password": {"s3cret"}}, "")
	if w.Code != http.StatusSeeOther {
		f.t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == "netplay_admin" {
			f.cookie = c
		}
	}
	if f.cookie == nil || !f.cookie.HttpOnly || f.cookie.SameSite != http.SameSiteStrictMode {
		f.t.Fatalf("cookie %+v", f.cookie)
	}
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	i := strings.Index(page, `name="csrf" value="`)
	if i < 0 {
		f.t.Fatalf("no csrf in the page")
	}
	rest := page[i+len(`name="csrf" value="`):]
	f.csrf = rest[:strings.Index(rest, `"`)]
}

func (f *adminFixture) multipart(path string, fields map[string]string, files map[string][]byte) *httptest.ResponseRecorder {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	for name, data := range files {
		fw, _ := mw.CreateFormFile("files", name)
		fw.Write(data)
	}
	mw.Close()
	return f.do("POST", path, "127.0.0.1:5000", &b, mw.FormDataContentType(), "")
}

func redirectMsg(w *httptest.ResponseRecorder) (ok, msg string) {
	u, _ := url.Parse(w.Header().Get("Location"))
	return u.Query().Get("ok"), u.Query().Get("err")
}

// From the internet the page never answers, not even with the password or a
// session, and nothing shows it is there: the same 404 as a page that is not.
func TestAdminOnlyLocal(t *testing.T) {
	f := newAdminFixture(t)
	none := f.do("GET", "/no-such-page", "8.8.8.8:999", nil, "", "")
	for _, p := range []string{"/admin", "/admin/", "/admin/login"} {
		w := f.do("GET", p, "8.8.8.8:999", nil, "", "")
		if w.Code != http.StatusNotFound || w.Body.String() != none.Body.String() {
			t.Errorf("public GET %s: %d %q (a page that is not there: %d %q)", p, w.Code, w.Body.String(), none.Code, none.Body.String())
		}
	}
	w := f.do("POST", "/admin/login", "8.8.8.8:999", bytes.NewBufferString("password=s3cret"), "application/x-www-form-urlencoded", "")
	if w.Code != http.StatusNotFound || len(w.Result().Cookies()) != 0 {
		t.Errorf("public login: %d", w.Code)
	}
	f.login()
	v := url.Values{"csrf": {f.csrf}, "source": {"town"}, "welcome": {"from outside"}}
	w = f.do("POST", "/admin/town", "8.8.8.8:999", bytes.NewBufferString(v.Encode()), "application/x-www-form-urlencoded", "")
	if w.Code != http.StatusNotFound {
		t.Errorf("public POST with a session: %d", w.Code)
	}
	if _, have, _ := loadTown(f.a.bsx.Dir); have {
		t.Error("the town changed from outside")
	}
	off := newAdmin("x", "off", f.a.bsx, f.a.lib)
	w2 := httptest.NewRecorder()
	q := httptest.NewRequest("GET", "/admin", nil)
	q.RemoteAddr = "127.0.0.1:1"
	off.ServeHTTP(w2, q)
	if w2.Code != http.StatusNotFound {
		t.Errorf("admin=off: %d", w2.Code)
	}
}

func TestAdminLogin(t *testing.T) {
	f := newAdminFixture(t)
	if page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String(); !strings.Contains(page, "Admin password") || strings.Contains(page, "The BS-X town") {
		t.Error("not logged in: no login page")
	}
	for i := 0; i < adminFailsFree; i++ {
		w := f.form("/admin/login", url.Values{"password": {"nope"}}, "")
		if !strings.Contains(w.Body.String(), "Wrong password") {
			t.Fatalf("wrong password %d: %d", i, w.Code)
		}
	}
	if w := f.form("/admin/login", url.Values{"password": {"s3cret"}}, ""); w.Code != http.StatusTooManyRequests {
		t.Errorf("after %d wrong: %d", adminFailsFree, w.Code)
	}
	f2 := newAdminFixture(t)
	if w := f2.form("/admin/login", url.Values{"password": {"  s3cret ; its password"}}, ""); w.Code != http.StatusSeeOther {
		t.Errorf("password with spaces and the ini comment: %d", w.Code)
	}
	f3 := newAdminFixture(t)
	if w := f3.form("/admin/login", url.Values{"password": {"admin_key=s3cret"}}, ""); w.Code != http.StatusSeeOther {
		t.Errorf("the whole ini line: %d", w.Code)
	}
	f3.a.players = "playerkey"
	if w := f3.form("/admin/login", url.Values{"password": {"playerkey"}}, ""); !strings.Contains(w.Body.String(), "players&#39; key") {
		t.Errorf("no hint for the players' key: %s", w.Body.String()[:200])
	}
	// as a browser sends the page's own form: Origin is this server
	f4 := newAdminFixture(t)
	if w := f4.form("/admin/login", url.Values{"password": {"s3cret"}}, "http://example.com"); w.Code != http.StatusSeeOther {
		t.Errorf("login with this server's Origin: %d", w.Code)
	}
	page4 := f4.do("GET", "/admin", "127.0.0.1:5000", nil, "", "")
	if rp := page4.Header().Get("Referrer-Policy"); rp != "same-origin" || strings.Contains(page4.Body.String(), "no-referrer") {
		t.Errorf("Referrer-Policy %q: a browser would send Origin: null", rp)
	}
	// Origin: null (what no-referrer makes a browser send) is refused, but is
	// not counted as a wrong password
	f5 := newAdminFixture(t)
	for i := 0; i < adminFailsFree+1; i++ {
		if w := f5.form("/admin/login", url.Values{"password": {"s3cret"}}, "null"); !strings.Contains(w.Body.String(), "another page") {
			t.Fatalf("Origin null: %d", w.Code)
		}
	}
	if w := f5.form("/admin/login", url.Values{"password": {"s3cret"}}, "http://example.com"); w.Code != http.StatusSeeOther {
		t.Errorf("refused forms counted as wrong passwords: %d", w.Code)
	}
	f6 := newAdminFixture(t)
	f6.a.key = "5c65aa"
	if w := f6.form("/admin/login", url.Values{"password": {"\ufeff5c65\u200baa\u00a0"}}, ""); w.Code != http.StatusSeeOther {
		t.Errorf("invisible characters around a hex key: %d", w.Code)
	}
	f6.form("/admin/login", url.Values{"password": {"5c65ab x"}}, "")
	audit, _ := os.ReadFile(filepath.Join(f6.a.bsx.Dir, "audit.log"))
	if !strings.Contains(string(audit), "8 characters, the password has 6, not letters or digits: U+0020") || strings.Contains(string(audit), "5c65ab") {
		t.Errorf("audit of a wrong password: %q", audit)
	}
	if w := newAdminFixture(t).form("/admin/login", url.Values{"password": {"http://localhost:7845/admin/login"}}, ""); !strings.Contains(w.Body.String(), "web address") {
		t.Error("no hint for a pasted address")
	}
	real := time.Now
	f.a.now = func() time.Time { return real().Add(2 * time.Minute) }
	f.login() // the wait is over
	if w := f.form("/admin/login", url.Values{"password": {"s3cret"}}, "http://evil.example"); w.Code == http.StatusSeeOther {
		t.Error("login from another site's form")
	}
	f.a.now = func() time.Time { return real().Add(13 * time.Hour) }
	if page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String(); !strings.Contains(page, "Admin password") {
		t.Error("session alive after 12 h")
	}
}

func TestAdminTown(t *testing.T) {
	f := newAdminFixture(t)
	f.login()
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, "ini welcome") || !strings.Contains(page, "Rooms now: Alex hosts F-Zero.") && !strings.Contains(page, "Rooms now: {rooms}") {
		t.Errorf("page without the default town")
	}
	v := url.Values{"source": {"town"}, "welcome": {"Hi {players}"}, "season": {"3"}, "month": {"12"}, "people": {"1", "39"},
		"b0_present": {"1"}, "b0_building": {"6"}, "b0_name": {"Beach"}, "b0_message": {"Sun"}, "b0_face": {"2"}, "b0_shop": {"on"},
		"b1_present": {"1"}, "b1_building": {"8"}, "b1_name": {"Old"}, "b1_remove": {"on"},
		"b2_present": {"1"}, "b2_new": {"1"}, "b2_building": {"0"}, "b2_name": {""}, "b2_message": {""}}
	if w := f.form("/admin/town", v, ""); w.Code != http.StatusForbidden {
		t.Errorf("no csrf: %d", w.Code)
	}
	v.Set("csrf", f.csrf)
	if w := f.form("/admin/town", v, "http://evil.example"); w.Code != http.StatusForbidden {
		t.Errorf("other origin: %d", w.Code)
	}
	w := f.form("/admin/town", v, "http://example.com")
	if ok, msg := redirectMsg(w); ok == "" {
		t.Fatalf("publish: %q", msg)
	}
	d, have, err := loadTown(f.a.bsx.Dir)
	if !have || err != nil || d.Welcome != "Hi {players}" || len(d.Buildings) != 1 || d.Buildings[0].Building != 6 ||
		!d.Buildings[0].Shop || d.Season != 3 || d.Month != 12 || len(d.People) != 2 {
		t.Errorf("saved %+v %v", d, err)
	}
	v.Set("welcome", "second")
	f.form("/admin/town", v, "")
	if w := f.form("/admin/undo", url.Values{"csrf": {f.csrf}}, ""); w.Code != http.StatusSeeOther {
		t.Errorf("undo %d", w.Code)
	}
	if d, _, _ := loadTown(f.a.bsx.Dir); d.Welcome != "Hi {players}" {
		t.Errorf("after undo %q", d.Welcome)
	}
	v.Set("source", "satdata")
	if _, msg := redirectMsg(f.form("/admin/town", v, "")); !strings.Contains(msg, "import one first") {
		t.Errorf("satdata without import: %q", msg)
	}
	v.Set("season", "9")
	v.Set("source", "town")
	if _, msg := redirectMsg(f.form("/admin/town", v, "")); msg == "" {
		t.Error("bad season accepted")
	}
	audit, _ := os.ReadFile(filepath.Join(f.a.bsx.Dir, "audit.log"))
	if !strings.Contains(string(audit), "logged in") || !strings.Contains(string(audit), "published the town") || !strings.Contains(string(audit), "undo town") {
		t.Errorf("audit log %q", audit)
	}
}

func zipOf(files map[string][]byte) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for n, d := range files {
		w, _ := zw.Create(n)
		w.Write(d)
	}
	zw.Close()
	return b.Bytes()
}

func TestAdminSatData(t *testing.T) {
	f := newAdminFixture(t)
	f.login()
	if _, msg := redirectMsg(f.multipart("/admin/satdata", map[string]string{"csrf": f.csrf}, map[string][]byte{"BSX0121-0.bin": {1}})); !strings.Contains(msg, "BSX0124-0.bin") {
		t.Errorf("no map: %q", msg)
	}
	w := f.multipart("/admin/satdata", map[string]string{"csrf": f.csrf, "use": "on"},
		map[string][]byte{"../BSX0124-0.bin": {4}, "bsx0121-0.bin": {1}, "export.xml": {9}})
	if ok, msg := redirectMsg(w); ok == "" {
		t.Fatalf("import: %q", msg)
	}
	files, ok, _ := bsxFromFolder(f.a.bsx.Dir)
	if !ok || len(files) != 2 || files[0].LCI != 0x0121 {
		t.Errorf("SatData %d files", len(files))
	}
	if d, _, _ := loadTown(f.a.bsx.Dir); d.Source != "satdata" {
		t.Error("\"send it right away\" did not switch the broadcast")
	}
	if _, err := os.Stat(filepath.Join(f.dir, "BSX0124-0.bin")); err == nil {
		t.Error("../ in a file name escaped the folder")
	}
	z := zipOf(map[string][]byte{"export/BSX0124-0.bin": {7}, "export/BSX0130-0.bin": {8, 8}, "export/readme.txt": {1}})
	if ok, msg := redirectMsg(f.multipart("/admin/satdata", map[string]string{"csrf": f.csrf}, map[string][]byte{"wave.zip": z})); ok == "" {
		t.Fatalf("zip: %q", msg)
	}
	files, _, _ = bsxFromFolder(f.a.bsx.Dir)
	if len(files) != 2 || files[1].LCI != 0x0130 || len(files[1].Data) != 2 {
		t.Errorf("zip import: %d files", len(files))
	}
	big := map[string][]byte{"BSX0124-0.bin": {1}, "BSX0125-0.bin": make([]byte, bsxFileMax+1)}
	if _, msg := redirectMsg(f.multipart("/admin/satdata", map[string]string{"csrf": f.csrf}, big)); msg == "" {
		t.Error("too large a file accepted")
	}
	if w := f.form("/admin/satdata/remove", url.Values{"csrf": {f.csrf}}, ""); w.Code != http.StatusSeeOther {
		t.Errorf("remove %d", w.Code)
	}
	if _, ok, _ := bsxFromFolder(f.a.bsx.Dir); ok {
		t.Error("SatData still there")
	}
	if d, _, _ := loadTown(f.a.bsx.Dir); d.Source != "town" {
		t.Error("source still satdata after removing it")
	}
}

func TestAdminGames(t *testing.T) {
	f := newAdminFixture(t)
	f.login()
	w := f.multipart("/admin/games/upload", map[string]string{"csrf": f.csrf, "core": "SNES"},
		map[string][]byte{"BS Zelda.bs": {1, 2}, "../../Mario.sfc": {3}})
	if ok, msg := redirectMsg(w); ok == "" {
		t.Fatalf("upload: %q", msg)
	}
	for _, n := range []string{"BS Zelda.bs", "Mario.sfc"} {
		if _, err := os.Stat(filepath.Join(f.a.lib.dir, "SNES", n)); err != nil {
			t.Errorf("%s not in roms/SNES", n)
		}
	}
	if _, msg := redirectMsg(f.multipart("/admin/games/upload", map[string]string{"csrf": f.csrf, "core": "SNES"}, map[string][]byte{"tool.exe": {1}})); msg == "" {
		t.Error(".exe accepted")
	}
	if _, msg := redirectMsg(f.multipart("/admin/games/upload", map[string]string{"csrf": f.csrf, "core": "SNES"}, map[string][]byte{"Mario.sfc": {9}})); !strings.Contains(msg, "already there") {
		t.Errorf("duplicate: %q", msg)
	}
	if _, msg := redirectMsg(f.multipart("/admin/games/upload", map[string]string{"csrf": f.csrf, "core": "N64"}, map[string][]byte{"a.z64": {1}})); msg == "" {
		t.Error("unknown core accepted")
	}
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, "BS Zelda.bs") {
		t.Error("the page does not list the game")
	}
	if _, msg := redirectMsg(f.form("/admin/games/delete", url.Values{"csrf": {f.csrf}, "core": {"SNES"}, "name": {"../../main.go"}}, "")); msg == "" {
		t.Error("deleting outside roms accepted")
	}
	if ok, msg := redirectMsg(f.form("/admin/games/delete", url.Values{"csrf": {f.csrf}, "core": {"SNES"}, "name": {"Mario.sfc"}}, "")); ok == "" {
		t.Errorf("delete: %q", msg)
	}
	if _, err := os.Stat(filepath.Join(f.a.lib.dir, "SNES", "Mario.sfc")); err == nil {
		t.Error("Mario.sfc still there")
	}
}

// No form inside another anywhere on the page: a browser ends the outer one
// at the inner one's </form>, and what follows (the town's buildings and its
// Publish button, once the news line had a Clear form inside the town's form)
// is in no form at all.
func TestAdminNoNestedForms(t *testing.T) {
	f := newAdminFixture(t)
	f.a.bsx.Ticker = newTicker(f.a.bsx.Dir)
	f.a.bsx.Ticker.add("Bo set a new Contra record: 52000!")
	f.login()
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	depth, n := 0, 0
	for _, m := range regexp.MustCompile(`<form[\s>]|</form>`).FindAllStringIndex(page, -1) {
		if page[m[0]+1] == '/' {
			depth--
			continue
		}
		n++
		if depth > 0 {
			t.Errorf("a form inside another at %d: %.120s", m[0], page[m[0]:])
		}
		depth++
	}
	if n < 5 || depth != 0 || !strings.Contains(page, `form="tickerclear"`) {
		t.Errorf("%d forms, depth %d at the end", n, depth)
	}
}

// The admin page's Help (the user's rule, 2026-11-27: it is updated with every
// change): every section is linked from it, so a new one fails here until
// Help says what it is.
func TestAdminHelp(t *testing.T) {
	f := newAdminFixture(t)
	d := f.a.bsx.Dir
	f.a.bsx.Articles, f.a.bsx.Polls, f.a.bsx.Radio = newArticles(d), newPolls(d), newRadio(d)
	f.a.bsx.Programs, f.a.bsx.Boss, f.a.bsx.Feeds = newPrograms(d), newBoss(d), newFeeds(d, nil)
	f.a.bsx.Programs.tv = newTV(d)
	f.a.bsx.Mags = newMags(d)
	f.a.hist, f.a.members = newHistory(filepath.Join(f.dir, "hist"), 12), newMembers(filepath.Join(f.dir, "mem"), "on")
	f.a.feat.Updates, f.a.upd = true, newUpdater()
	f.login()
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	i := strings.Index(page, `<section id="help">`)
	if i < 0 || !strings.Contains(page, `<a href="#help" data-sec="help">Help</a>`) {
		t.Fatal("no Help section")
	}
	help := page[i:]
	help = help[:strings.Index(help, "</section>")]
	secs := regexp.MustCompile(`<section id="([a-z]+)"`).FindAllStringSubmatch(page, -1)
	if len(secs) < 15 {
		t.Errorf("only %d sections on the page: not all turned on", len(secs))
	}
	for _, m := range secs {
		if id := m[1]; id != "help" && !strings.Contains(help, `href="#`+id+`"`) && !strings.Contains(help, `href="#`+id+`/`) {
			t.Errorf("Help does not link the section %s", id)
		}
	}
}
