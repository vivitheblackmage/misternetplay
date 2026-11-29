package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// hookServer: a server with the town and news on (no webhooks yet).
func hookServer(t *testing.T) (*feeds, http.Handler, string) {
	dir := t.TempDir()
	f := newFeeds(dir, feedClient(true))
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	return f, lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Feeds: f}, nil), dir
}

func hookPost(h http.Handler, path, from, ctype string, body []byte, hdr map[string]string) *httptest.ResponseRecorder {
	q := httptest.NewRequest("POST", path, bytes.NewReader(body))
	if ctype != "" {
		q.Header.Set("Content-Type", ctype)
	}
	for k, v := range hdr {
		q.Header.Set(k, v)
	}
	q.RemoteAddr = from + ":5000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	return w
}

func hubSig(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func hookTitles(f *feeds, i int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, it := range f.list[i].Items {
		out = append(out, it.Title)
	}
	return out
}

// A generic webhook: a signed body as JSON, a form or plain text; a headline
// waits for approval (the default), then reaches {latest}; the same body
// again is one headline; no title and no text is 400; turned away with 404
// and nothing said (no signature, a wrong one, the key itself in a header or
// the address, the players' key, an unknown address, not an address, a GET),
// on the card and once in the admin's log; the webhook's key is not the
// players' key; too big; 30 new headlines a minute (a body it has had does
// not count); waiting ones never push out a shown one; the bodies it has had
// and the webhook kept after a restart, in a file only the owner reads; never
// fetched; Remove leaves no key in feeds.json.bak.
func TestHookGeneric(t *testing.T) {
	f, h, dir := hookServer(t)
	var audit []string
	f.audit = func(ip, what string) { audit = append(audit, ip+" "+what) }
	src, err := f.addHook("Pi", "generic", true)
	if err != nil {
		t.Fatal(err)
	}
	if !reHookID.MatchString(src.HookID) || len(src.Secret) != 64 {
		t.Fatalf("address %q key %q", src.HookID, src.Secret)
	}
	path, ip := "/hook/"+src.HookID, "198.51.100.50"
	post := func(from, ctype, body string) *httptest.ResponseRecorder {
		return hookPost(h, path, from, ctype, []byte(body), map[string]string{"X-Hub-Signature-256": hubSig(src.Secret, []byte(body))})
	}

	first := `{"title":"Server <b>restart</b> at 20:00 https://example.com/x","text":"Back in ten minutes.\n\nhttps://example.com/x"}`
	if w := post(ip, "application/json", first); w.Code != 200 || !strings.Contains(w.Body.String(), "waits") {
		t.Fatalf("signed JSON: %d %q", w.Code, w.Body.String())
	}
	if l := f.headlines("", 5); len(l) != 0 {
		t.Errorf("shown before the approval: %+v", l)
	}
	f.mu.Lock()
	it := f.list[0].Items[0]
	f.mu.Unlock()
	if it.Title != "Server restart at 20:00" || it.Text != "Back in ten minutes." {
		t.Errorf("not cleaned (HTML, links): %+v", it)
	}
	if !f.decide("Pi", it.ID, true) {
		t.Fatal("decide")
	}
	if got := f.fillNews("{latest}"); got != "Pi: Server restart at 20:00." {
		t.Errorf("{latest}: %q", got)
	}
	if w := post(ip, "application/json", first); w.Code != 200 || !strings.Contains(w.Body.String(), "came before") {
		t.Errorf("the same body again: %d %q", w.Code, w.Body.String())
	}
	if w := post(ip, "application/x-www-form-urlencoded", "title=Form+title&text=Form+text"); w.Code != 200 {
		t.Errorf("a form: %d %q", w.Code, w.Body.String())
	}
	if w := post(ip, "text/plain", "Plain first line\nthe rest"); w.Code != 200 {
		t.Errorf("plain text: %d %q", w.Code, w.Body.String())
	}
	got := strings.Join(hookTitles(f, 0), "|")
	if got != "Plain first line|Form title|Server restart at 20:00" {
		t.Errorf("headlines: %q", got)
	}
	if w := post(ip, "application/json", `{"text":"   "}`); w.Code != http.StatusBadRequest {
		t.Errorf("no title and no text: %d", w.Code)
	}

	// turned away: 404, nothing said
	body := []byte(`{"title":"Intruder"}`)
	for _, c := range []struct {
		name string
		w    *httptest.ResponseRecorder
	}{
		{"no signature", hookPost(h, path, ip, "application/json", body, nil)},
		{"a wrong signature", hookPost(h, path, ip, "application/json", body, map[string]string{"X-Hub-Signature-256": hubSig("nope", body)})},
		{"another body's signature", hookPost(h, path, ip, "application/json", body, map[string]string{"X-Hub-Signature-256": hubSig(src.Secret, []byte(first))})},
		{"the key in a header", hookPost(h, path, ip, "application/json", body, map[string]string{"X-Hook-Secret": src.Secret})},
		{"the key in the address", hookPost(h, path+"?secret="+src.Secret, ip, "application/json", body, nil)},
		{"the players' key", hookPost(h, path+"?key=k", ip, "application/json", body, nil)},
		{"an unknown address", hookPost(h, "/hook/"+strings.Repeat("ab", 16), ip, "application/json", body, map[string]string{"X-Hub-Signature-256": hubSig(src.Secret, body)})},
		{"not an address", hookPost(h, "/hook/not-a-hook", ip, "application/json", body, nil)},
	} {
		if c.w.Code != 404 || strings.Contains(strings.ToLower(c.w.Body.String()), "key") || strings.Contains(c.w.Body.String(), "sign") {
			t.Errorf("%s: %d %q", c.name, c.w.Code, c.w.Body.String())
		}
	}
	q := httptest.NewRequest("GET", path, nil)
	q.RemoteAddr = ip + ":5000"
	gw := httptest.NewRecorder()
	h.ServeHTTP(gw, q)
	if gw.Code != 404 {
		t.Errorf("GET: %d", gw.Code)
	}
	if strings.Contains(strings.Join(hookTitles(f, 0), "|"), "Intruder") {
		t.Error("a call turned away left a headline")
	}
	f.mu.Lock()
	refused := f.list[0].Refused
	f.mu.Unlock()
	if !strings.Contains(refused, ip) || !strings.Contains(refused, "signature") {
		t.Errorf("the card: %q", refused)
	}
	if len(audit) != 1 || !strings.Contains(audit[0], "webhook Pi turned away") {
		t.Errorf("the admin's log (once a minute): %q", audit)
	}
	rq := httptest.NewRequest("GET", "/rooms?key="+src.Secret, nil)
	rq.RemoteAddr = "198.51.100.51:5000"
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, rq)
	if rw.Code != http.StatusForbidden {
		t.Errorf("a webhook's key as the players' key: %d", rw.Code)
	}

	// too big
	big := append([]byte(`{"title":"big","text":"`), bytes.Repeat([]byte("a"), hookMaxBytes)...)
	if w := hookPost(h, path, ip, "application/json", big, map[string]string{"X-Hub-Signature-256": hubSig(src.Secret, big)}); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("too big: %d", w.Code)
	}

	// 30 new headlines a minute; a body it has had does not count; the waiting
	// ones (approve first) never push out the shown one
	clock := time.Now()
	f.rate.now = func() time.Time { return clock }
	limited := 0
	for i := 0; i < hookPerMinute+1; i++ {
		if w := post("198.51.100.52", "text/plain", fmt.Sprintf("Burst %d", i)); w.Code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited == 0 {
		t.Error("no limit a minute")
	}
	if w := post(ip, "application/json", first); w.Code != 200 || !strings.Contains(w.Body.String(), "came before") {
		t.Errorf("a body it has had, over the limit: %d %q", w.Code, w.Body.String())
	}
	clock = clock.Add(time.Minute + time.Second)
	if w := post("198.51.100.52", "text/plain", "After a minute"); w.Code != 200 {
		t.Errorf("after a minute: %d", w.Code)
	}
	f.mu.Lock()
	waiting, shown := 0, 0
	for _, it := range f.list[0].Items {
		if it.Approved {
			shown++
		} else if !it.Rejected {
			waiting++
		}
	}
	f.mu.Unlock()
	if shown != 1 || waiting != feedItemsKept {
		t.Errorf("shown %d (want 1), waiting %d (want %d)", shown, waiting, feedItemsKept)
	}

	// after a restart: the webhook, the bodies it has had; feeds.json 0600; never fetched
	f2 := newFeeds(dir, feedClient(true))
	if name, kind, secret, ok := f2.hookByID(src.HookID); !ok || name != "Pi" || kind != "generic" || secret != src.Secret {
		t.Errorf("after a restart: %v %q %q", ok, name, kind)
	}
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h2 := lib.serve("k", "", true, nil, bsxConfig{On: true, Dir: dir, Feeds: f2}, nil)
	if w := hookPost(h2, path, ip, "application/json", []byte(first), map[string]string{"X-Hub-Signature-256": hubSig(src.Secret, []byte(first))}); !strings.Contains(w.Body.String(), "came before") {
		t.Errorf("a body played again after a restart: %d %q", w.Code, w.Body.String())
	}
	if st, err := os.Stat(filepath.Join(dir, "feeds.json")); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("feeds.json: %v %v", err, st)
	}
	f2.refresh(context.Background(), f2.list[0], true)
	if f2.list[0].Error != "" || !f2.list[0].Fetched.IsZero() {
		t.Errorf("a webhook fetched: %q", f2.list[0].Error)
	}
	if !f2.remove("Pi") {
		t.Fatal("remove")
	}
	for _, p := range []string{"feeds.json", "feeds.json.bak"} {
		if b, _ := os.ReadFile(filepath.Join(dir, p)); bytes.Contains(b, []byte(src.Secret)) {
			t.Errorf("%s still holds the removed webhook's key", p)
		}
	}
}

// A GitHub webhook: a ping is answered and makes no headline; a release
// published and a push give headlines (not a draft, an edit, a push without
// commits or another event); a delivery sent again under a new delivery id
// (GitHub's redelivery, or a call played again) is one headline; GitHub's
// form content type works too; the release's notes go to the viewer; events
// it ignores do not count against the minute's limit; no bare key.
func TestHookGitHub(t *testing.T) {
	f, h, _ := hookServer(t)
	src, err := f.addHook("Core", "github", false)
	if err != nil {
		t.Fatal(err)
	}
	path := "/hook/" + src.HookID
	gh := func(event, delivery string, body []byte) *httptest.ResponseRecorder {
		return hookPost(h, path, "140.82.115.1", "application/json", body, map[string]string{"X-GitHub-Event": event, "X-GitHub-Delivery": delivery, "X-Hub-Signature-256": hubSig(src.Secret, body)})
	}
	if w := gh("ping", "d0", []byte(`{"zen":"Keep it logically awesome.","hook_id":1}`)); w.Code != 200 || !strings.Contains(w.Body.String(), "pong") {
		t.Errorf("ping: %d %q", w.Code, w.Body.String())
	}
	f.mu.Lock()
	heard, n := f.list[0].Heard, len(f.list[0].Items)
	f.mu.Unlock()
	if heard.IsZero() || n != 0 {
		t.Errorf("after the ping: heard %v, %d headlines", heard, n)
	}
	rel := []byte(`{"action":"published","release":{"tag_name":"v1.2","name":"Netplay 1.2","body":"## Changes\r\n- Faster rooms\r\n- Fixes","draft":false},"repository":{"name":"NES_MiSTer","full_name":"x/NES_MiSTer"}}`)
	for i, d := range []string{"d1", "d1-again", "d1-forged"} {
		if w := gh("release", d, rel); w.Code != 200 {
			t.Fatalf("release %d: %d %q", i, w.Code, w.Body.String())
		}
	}
	gh("push", "d2", []byte(`{"ref":"refs/heads/main","commits":[{"message":"Fix the lobby\n\nlong text"},{"message":"Tidy"}],"head_commit":{"message":"Tidy"},"repository":{"name":"Main_MiSTer"}}`))
	gh("release", "d3", []byte(`{"action":"published","release":{"tag_name":"v2","draft":true},"repository":{"name":"NES_MiSTer"}}`))
	gh("release", "d4", []byte(`{"action":"edited","release":{"tag_name":"v1.2"},"repository":{"name":"NES_MiSTer"}}`))
	gh("push", "d5", []byte(`{"ref":"refs/tags/v3","commits":[],"head_commit":null,"repository":{"name":"NES_MiSTer"}}`))
	if w := gh("issues", "d6", []byte(`{"action":"opened"}`)); w.Code != 200 || !strings.Contains(w.Body.String(), "ignored") {
		t.Errorf("another event: %d %q", w.Code, w.Body.String())
	}
	form := []byte("payload=" + url.QueryEscape(`{"action":"published","release":{"tag_name":"v1.3"},"repository":{"name":"SNES_MiSTer"}}`))
	if w := hookPost(h, path, "140.82.115.1", "application/x-www-form-urlencoded", form, map[string]string{"X-GitHub-Event": "release", "X-GitHub-Delivery": "d7", "X-Hub-Signature-256": hubSig(src.Secret, form)}); w.Code != 200 {
		t.Errorf("the form content type: %d %q", w.Code, w.Body.String())
	}
	want := "SNES_MiSTer v1.3|Main_MiSTer main: Tidy (and 1 more)|NES_MiSTer v1.2: Netplay 1.2"
	if got := strings.Join(hookTitles(f, 0), "|"); got != want {
		t.Errorf("headlines %q, want %q", got, want)
	}
	if l := f.headlines("Core", 5); len(l) != 3 {
		t.Errorf("shown at once (approve off): %d", len(l))
	}
	f.mu.Lock()
	text := f.list[0].Items[2].Text
	f.mu.Unlock()
	if !strings.Contains(text, "Faster rooms") {
		t.Errorf("the release's notes: %q", text)
	}
	// a burst of events it ignores (a project sending "everything") does not
	// use up the minute's limit
	for i := 0; i < 3*hookPerMinute; i++ {
		gh("check_run", fmt.Sprintf("c%d", i), []byte(fmt.Sprintf(`{"action":"completed","n":%d}`, i)))
	}
	if w := gh("release", "d8", []byte(`{"action":"published","release":{"tag_name":"v1.4"},"repository":{"name":"NES_MiSTer"}}`)); w.Code != 200 {
		t.Errorf("a release after many ignored events: %d %q", w.Code, w.Body.String())
	}
	// GitHub's kind takes only a signature
	if w := hookPost(h, path, "140.82.115.1", "application/json", rel, map[string]string{"X-GitHub-Event": "release", "X-Hook-Secret": src.Secret}); w.Code != 404 {
		t.Errorf("a bare key on a GitHub webhook: %d", w.Code)
	}
}

// No lockout for webhooks: a sender's address that called many unknown
// webhook addresses, and even one locked out of the players' requests for
// wrong keys, still delivers a signed call (anyone could otherwise get a
// shared sender such as GitHub locked out).
func TestHookNoLockout(t *testing.T) {
	f, h, _ := hookServer(t)
	src, _ := f.addHook("Pi", "generic", false)
	from := "203.0.113.70"
	for i := 0; i < 3*wrongKeyMax; i++ {
		hookPost(h, fmt.Sprintf("/hook/%032x", i), from, "text/plain", []byte("x"), nil)
		q := httptest.NewRequest("GET", fmt.Sprintf("/rooms?key=wrong%d", i), nil)
		q.RemoteAddr = from + ":5000"
		h.ServeHTTP(httptest.NewRecorder(), q)
	}
	q := httptest.NewRequest("GET", "/rooms?key=k", nil)
	q.RemoteAddr = from + ":5000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("the players' requests not locked out: %d", w.Code)
	}
	body := []byte("Hello from GitHub's address")
	if w := hookPost(h, "/hook/"+src.HookID, from, "text/plain", body, map[string]string{"X-Hub-Signature-256": hubSig(src.Secret, body)}); w.Code != 200 {
		t.Errorf("a signed call from that address: %d %q", w.Code, w.Body.String())
	}
}

// At most 8 bodies are read at once, 2 per webhook.
func TestHookBusy(t *testing.T) {
	f, _, _ := hookServer(t)
	if !f.hookEnter("a") || !f.hookEnter("a") || f.hookEnter("a") {
		t.Error("2 per webhook")
	}
	for i := 0; i < hookReaders-2; i++ {
		if !f.hookEnter(fmt.Sprintf("b%d", i)) {
			t.Fatalf("enter %d", i)
		}
	}
	if f.hookEnter("c") {
		t.Error("a 9th at once")
	}
	f.hookLeave("a")
	if !f.hookEnter("c") {
		t.Error("after one left")
	}
}

// The admin's News tab: a webhook added shows its kind, address and key (a
// generic one a signed example with them); Send a test lands a headline that
// waits; a strange kind and a taken name are refused; Remove ends the address.
func TestHookAdmin(t *testing.T) {
	fx := newAdminFixture(t)
	fx.a.bsx.Feeds = newFeeds(fx.a.bsx.Dir, feedClient(true))
	fx.login()
	for _, add := range []url.Values{
		{"csrf": {fx.csrf}, "name": {"Builds"}, "kind": {"github"}, "approve": {"1"}},
		{"csrf": {fx.csrf}, "name": {"Script"}, "kind": {"generic"}},
	} {
		if ok, msg := redirectMsg(fx.form("/admin/news/hook", add, "")); ok == "" {
			t.Fatalf("add: %q", msg)
		}
	}
	f := fx.a.bsx.Feeds
	f.mu.Lock()
	gh, gen := *f.list[0], *f.list[1]
	f.mu.Unlock()
	page := fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	for _, want := range []string{"/hook/" + gh.HookID, gh.Secret, "GitHub webhook", "/hook/" + gen.HookID, "-hmac '" + gen.Secret + "'", "X-Hub-Signature-256"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if ok, msg := redirectMsg(fx.form("/admin/news/hooktest", url.Values{"csrf": {fx.csrf}, "name": {"Builds"}}, "")); !strings.Contains(ok, "waits") {
		t.Errorf("Send a test: %q %q", ok, msg)
	}
	if page = fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String(); !strings.Contains(page, "Test from the admin page") {
		t.Error("the test headline is not on the page")
	}
	if _, msg := redirectMsg(fx.form("/admin/news/hook", url.Values{"csrf": {fx.csrf}, "name": {"X"}, "kind": {"ftp"}}, "")); msg == "" {
		t.Error("a strange kind accepted")
	}
	if _, msg := redirectMsg(fx.form("/admin/news/hook", url.Values{"csrf": {fx.csrf}, "name": {"builds"}, "kind": {"generic"}}, "")); msg == "" {
		t.Error("a taken name accepted")
	}
	if ok, _ := redirectMsg(fx.form("/admin/news/remove", url.Values{"csrf": {fx.csrf}, "name": {"Builds"}}, "")); ok == "" {
		t.Error("remove")
	}
	if _, _, _, ok := f.hookByID(gh.HookID); ok {
		t.Error("the address still works after Remove")
	}
}
