package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Webhooks (SPEC.md 16.5, Webhooks; ROADMAP 6 step D): news that is sent to
// the server instead of fetched. A webhook is a news source (bsx_feed.go) with
// an address of its own, /hook/<32 hex digits>, and a key (64 hex digits).
// Every call is a POST whose body is signed with the key
// (X-Hub-Signature-256: sha256=<the body's HMAC-SHA256>, as GitHub signs);
// the key itself never travels (the server speaks plain HTTP, and a key in a
// header or the address could be read on the way):
//
//   - generic: JSON {"title", "text"} ("content" or "message" for the text;
//     without a title the text's first line is the title), a form with title
//     and text, or plain text (the first line is the title).
//   - github: GitHub's webhook (Payload URL, Secret): a release published and
//     a push with commits give a headline; a ping is answered, other events
//     are ignored.
//
// The address is the only part of the server reached from the internet
// without the players' key, so:
//
//   - an unknown address, a GET or a missing or wrong signature is 404 and
//     says nothing. No lockout: a sender such as GitHub is shared, and anyone
//     could get it locked out by pointing their own webhooks at wrong
//     addresses here (the address has 128 random bits, the key 256);
//   - the body has to be read before its signature can be checked, so at most
//     hookReaders bodies are read at once (hookReadsEach per webhook), each at
//     most hookMaxBytes within hookReadTime (503 when full);
//   - a body the webhook has had (sent again, or captured on the way and
//     played again) is kept once: the last hookSeenMax are remembered in
//     feeds.json, so a restart does not forget them;
//   - at most hookPerMinute new headlines a minute per webhook (a ping, an
//     ignored event and a body it has had do not count), and at most 10 wait
//     for the admin, so waiting ones never push out the shown;
//   - what comes in is cleaned as a feed's headlines and, unless the admin
//     turned it off, waits for the admin's approval.

const (
	hookMaxBytes  = 1 << 20          // (a GitHub push with many commits is more than 64 KB)
	hookReaders   = 8                // bodies read at once, all webhooks
	hookReadsEach = 2                // ... per webhook
	hookReadTime  = 20 * time.Second // to send a body
	hookPerMinute = 30               // new headlines a minute per webhook
	hookSeenMax   = 256              // bodies remembered per webhook
	hookTitleMax  = 200
)

var reHookID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// hookRandom: n random bytes as hex; an error rather than a weak key.
func hookRandom(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// addHook: a new webhook (the admin's News tab), its address and key made here.
func (f *feeds) addHook(name, kind string, approve bool) (*feedSource, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 40 || strings.ContainsAny(name, "{}:") {
		return nil, errors.New("Give the webhook a name (at most 40 characters, no { } or :).")
	}
	if kind != "generic" && kind != "github" {
		return nil, errors.New("A webhook is generic or GitHub.")
	}
	id, err := hookRandom(16)
	secret, err2 := hookRandom(32)
	if err != nil || err2 != nil {
		return nil, errors.New("The computer gave no random numbers for the key: try again.")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.list) >= feedMax {
		return nil, fmt.Errorf("At most %d feeds and webhooks.", feedMax)
	}
	for _, s := range f.list {
		if strings.EqualFold(s.Name, name) {
			return nil, fmt.Errorf("There is already a feed called %s.", name)
		}
	}
	src := &feedSource{Name: name, Hook: kind, HookID: id, Secret: secret, Approve: approve}
	f.list = append(f.list, src)
	return src, f.save()
}

// hookByID: the webhook at that address: what a call needs of it.
func (f *feeds) hookByID(id string) (name, kind, secret string, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.list {
		if s.Hook != "" && subtle.ConstantTimeCompare([]byte(s.HookID), []byte(id)) == 1 {
			return s.Name, s.Hook, s.Secret, true
		}
	}
	return "", "", "", false
}

// hookEnter: a body may be read now (hookReaders in all, hookReadsEach per
// webhook); hookLeave when it is read.
func (f *feeds) hookEnter(id string) bool {
	f.hookMu.Lock()
	defer f.hookMu.Unlock()
	if f.reading == nil {
		f.reading = map[string]int{}
	}
	if f.readingAll >= hookReaders || f.reading[id] >= hookReadsEach {
		return false
	}
	f.reading[id]++
	f.readingAll++
	return true
}

func (f *feeds) hookLeave(id string) {
	f.hookMu.Lock()
	defer f.hookMu.Unlock()
	f.readingAll--
	if f.reading[id]--; f.reading[id] <= 0 {
		delete(f.reading, id)
	}
}

// hookHad: the webhook has had a body with this id.
func (f *feeds) hookHad(id, itemID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.list {
		if s.Hook != "" && s.HookID == id {
			for _, x := range s.Seen {
				if x == itemID {
					return true
				}
			}
		}
	}
	return false
}

// hookHeard: a call taken that adds nothing (a ping, an ignored event, a body
// it has had): the webhook's last call, written at most once a minute.
func (f *feeds) hookHeard(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	for _, s := range f.list {
		if s.Hook != "" && s.HookID == id {
			s.Heard = now
			if now.Sub(s.heardSaved) >= time.Minute {
				s.heardSaved = now
				f.save()
			}
		}
	}
}

// hookItem: a new headline from a webhook, newest first, its body's id
// remembered. dup: the webhook had it after all (two calls with one body at
// once); ok: false when the webhook is gone.
func (f *feeds) hookItem(id string, it feedItem) (waits, dup, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.list {
		if s.Hook == "" || s.HookID != id {
			continue
		}
		now := f.now()
		s.Heard = now
		for _, x := range s.Seen {
			if x == it.ID {
				return false, true, true
			}
		}
		s.Seen = append(s.Seen, it.ID)
		if len(s.Seen) > hookSeenMax {
			s.Seen = s.Seen[len(s.Seen)-hookSeenMax:]
		}
		it.Approved = !s.Approve
		s.Items = keepHookItems(append([]feedItem{it}, s.Items...))
		s.heardSaved = now
		f.save()
		return !it.Approved, false, true
	}
	return false, false, false
}

// keepHookItems: of a webhook's headlines, newest first, the feedItemsKept
// newest decided (shown or rejected) and the feedItemsKept newest waiting for
// the admin: waiting ones never push out the shown.
func keepHookItems(items []feedItem) []feedItem {
	var kept []feedItem
	decided, waiting := 0, 0
	for _, x := range items {
		n := &decided
		if !x.Approved && !x.Rejected {
			n = &waiting
		}
		if *n == feedItemsKept {
			continue
		}
		*n++
		kept = append(kept, x)
	}
	return kept
}

// testHook: the admin's "Send a test": a headline the same way as a call's.
func (f *feeds) testHook(name string) (waits bool, err error) {
	f.mu.Lock()
	id := ""
	for _, s := range f.list {
		if s.Hook != "" && s.Name == name {
			id = s.HookID
		}
	}
	f.mu.Unlock()
	if id == "" {
		return false, fmt.Errorf("No webhook called %s.", name)
	}
	it, _ := hookFeedItem("Test from the admin page", "If this shows in the town, the webhook works.")
	it.ID, it.When = randomHex(8), f.now()
	waits, _, _ = f.hookItem(id, it)
	return waits, nil
}

// refusedHook: a call to a webhook turned away (no signature or a wrong one):
// on the webhook's card in the admin page, in the admin's log and the
// server's (once a minute per webhook: a flood writes little).
func (f *feeds) refusedHook(id, ip, why string) {
	f.mu.Lock()
	now, name := f.now(), ""
	for _, s := range f.list {
		if s.Hook != "" && s.HookID == id {
			name = s.Name
			s.Refused = fmt.Sprintf("%s from %s: %s", now.Format("2006-01-02 15:04"), ip, why)
		}
	}
	if f.said == nil {
		f.said = map[string]time.Time{}
	}
	quiet := now.Sub(f.said[id]) < time.Minute
	if !quiet {
		f.said[id] = now
		pruneTimes(f.said, now, time.Minute)
		f.save()
	}
	audit := f.audit
	f.mu.Unlock()
	if quiet || name == "" {
		return
	}
	log.Printf("hook %s from %s: turned away, %s", name, ip, why)
	if audit != nil {
		audit(ip, fmt.Sprintf("webhook %s turned away: %s", name, why))
	}
}

// hookHandler: POST /hook/<id>, without the players' key: the body signed
// with the webhook's.
func (f *feeds) hookHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		ip := clientIP(q.RemoteAddr)
		id := strings.TrimPrefix(q.URL.Path, "/hook/")
		name, kind, secret, ok := "", "", "", false
		if reHookID.MatchString(id) {
			name, kind, secret, ok = f.hookByID(id)
		}
		if !ok || q.Method != http.MethodPost {
			http.NotFound(w, q)
			return
		}
		if !f.hookEnter(id) {
			http.Error(w, "busy: try again in a moment", http.StatusServiceUnavailable)
			return
		}
		defer f.hookLeave(id)
		http.NewResponseController(w).SetReadDeadline(time.Now().Add(hookReadTime)) // (a test's recorder has none)
		body, err := io.ReadAll(http.MaxBytesReader(w, q.Body, hookMaxBytes))
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				http.Error(w, "too big", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "the body did not come", http.StatusBadRequest)
			}
			return
		}
		if !hookSigned(q, body, secret) {
			f.refusedHook(id, ip, "no signature or a wrong one")
			http.NotFound(w, q)
			return
		}
		var it feedItem
		answer := ""
		if kind == "github" {
			it, answer, err = githubItem(q.Header.Get("X-GitHub-Event"), body)
		} else {
			it, err = genericItem(q.Header.Get("Content-Type"), body)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if it.Title == "" { // a ping, an ignored event
			f.hookHeard(id)
			fmt.Fprintln(w, answer)
			return
		}
		h := sha256.New()
		h.Write([]byte(id + "\x00"))
		h.Write(body)
		it.ID, it.When = hex.EncodeToString(h.Sum(nil)[:8]), f.now()
		if f.hookHad(id, it.ID) { // sent again, or played again
			f.hookHeard(id)
			fmt.Fprintln(w, "ok: it came before")
			return
		}
		if !f.rate.allow(id) {
			http.Error(w, fmt.Sprintf("at most %d new headlines a minute", hookPerMinute), http.StatusTooManyRequests)
			return
		}
		waits, dup, ok := f.hookItem(id, it)
		switch {
		case !ok:
			http.NotFound(w, q) // (removed meanwhile)
		case dup:
			fmt.Fprintln(w, "ok: it came before")
		case waits:
			log.Printf("hook %s from %s: %q waits for approval", name, ip, it.Title)
			fmt.Fprintln(w, "ok: it waits for the admin's approval")
		default:
			log.Printf("hook %s from %s: %q", name, ip, it.Title)
			fmt.Fprintln(w, "ok")
		}
	}
}

// hookSigned: the body is signed with the webhook's key (X-Hub-Signature-256:
// sha256=<hex HMAC-SHA256>, as GitHub signs). The key itself is never taken:
// on plain HTTP it could be read on the way.
func hookSigned(q *http.Request, body []byte, secret string) bool {
	sig := strings.ToLower(strings.TrimSpace(q.Header.Get("X-Hub-Signature-256")))
	if secret == "" || sig == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal([]byte(sig), []byte("sha256="+hex.EncodeToString(mac.Sum(nil))))
}

// hookFeedItem: a headline as a feed's: the title without HTML or links on
// one line (at most hookTitleMax characters), the summary and the whole text
// as a feed item's.
func hookFeedItem(title, text string) (feedItem, error) {
	title = strings.Join(strings.Fields(reURL.ReplaceAllString(feedPlain(title), " ")), " ")
	if r := []rune(title); len(r) > hookTitleMax {
		title = strings.TrimSpace(string(r[:hookTitleMax-3])) + "..."
	}
	if title == "" {
		return feedItem{}, errors.New("no title and no text")
	}
	return feedItem{Title: title, Summary: feedSummary(text), Text: feedText(text)}, nil
}

// genericItem: a generic webhook's headline: JSON {"title", "text"}
// ("content" or "message" for the text; without a title the text's first line
// is the title), a form with title and text, or plain text.
func genericItem(ctype string, body []byte) (feedItem, error) {
	mt, _, _ := mime.ParseMediaType(ctype)
	trimmed := bytes.TrimSpace(body)
	var title, text string
	switch {
	case mt == "application/json" || (mt != "application/x-www-form-urlencoded" && len(trimmed) > 0 && trimmed[0] == '{'):
		var m map[string]any
		if err := json.Unmarshal(body, &m); err != nil {
			return feedItem{}, errors.New("not JSON")
		}
		str := func(k string) string {
			s, _ := m[k].(string)
			return s
		}
		title, text = str("title"), str("text")
		for _, k := range []string{"content", "message"} {
			if text == "" {
				text = str(k)
			}
		}
	case mt == "application/x-www-form-urlencoded":
		v, err := url.ParseQuery(string(body))
		if err != nil {
			return feedItem{}, errors.New("not a form")
		}
		title, text = v.Get("title"), v.Get("text")
	default:
		text = string(body)
	}
	if strings.TrimSpace(title) == "" { // the text's first line
		t := strings.TrimSpace(feedPlain(text))
		if i := strings.IndexByte(t, '\n'); i >= 0 {
			title, text = t[:i], t[i+1:]
		} else {
			title, text = t, ""
		}
	}
	return hookFeedItem(title, text)
}

// githubItem: GitHub's events: a release published (not a draft) and a push
// with commits give a headline; a ping is answered ("pong"), the rest
// ignored. A webhook GitHub sends as a form (its other content type) carries
// the JSON in "payload".
func githubItem(event string, body []byte) (feedItem, string, error) {
	if bytes.HasPrefix(body, []byte("payload=")) {
		if v, err := url.ParseQuery(string(body)); err == nil {
			body = []byte(v.Get("payload"))
		}
	}
	var p struct {
		Action  string `json:"action"`
		Release struct {
			Tag   string `json:"tag_name"`
			Name  string `json:"name"`
			Body  string `json:"body"`
			Draft bool   `json:"draft"`
		} `json:"release"`
		Repo struct {
			Name string `json:"name"`
		} `json:"repository"`
		Ref     string `json:"ref"`
		Commits []struct {
			Message string `json:"message"`
		} `json:"commits"`
		Head *struct {
			Message string `json:"message"`
		} `json:"head_commit"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return feedItem{}, "", errors.New("not JSON")
	}
	firstLine := func(s string) string {
		s = strings.TrimSpace(s)
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
		return s
	}
	switch event {
	case "ping":
		return feedItem{}, "pong", nil
	case "release":
		if p.Action != "published" || p.Release.Draft {
			return feedItem{}, "ignored: release " + p.Action, nil
		}
		title := strings.TrimSpace(p.Repo.Name + " " + p.Release.Tag)
		if n := strings.TrimSpace(p.Release.Name); n != "" && n != p.Release.Tag {
			title += ": " + n
		}
		it, err := hookFeedItem(title, p.Release.Body)
		return it, "", err
	case "push":
		if len(p.Commits) == 0 || p.Head == nil {
			return feedItem{}, "ignored: a push without commits", nil
		}
		title := fmt.Sprintf("%s %s: %s", p.Repo.Name, strings.TrimPrefix(p.Ref, "refs/heads/"), firstLine(p.Head.Message))
		if n := len(p.Commits); n > 1 {
			title += fmt.Sprintf(" (and %d more)", n-1)
		}
		var lines []string
		for i, c := range p.Commits {
			if i == 20 {
				break
			}
			lines = append(lines, "- "+firstLine(c.Message))
		}
		it, err := hookFeedItem(title, strings.Join(lines, "\n"))
		return it, "", err
	}
	return feedItem{}, "ignored: " + event, nil
}
