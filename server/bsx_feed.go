package main

// News in the BS-X town (ROADMAP 6 step D, research/satellaview-nyheter.md):
// the server reads RSS and Atom feeds the admin picked, every 30 minutes, and
// the town's texts show their headlines: {news} (the newest from all feeds),
// {news:Name} (one feed), {latest} (the newest one). Only headlines and the
// source's name; the server only fetches, nothing comes in from outside.
//
// Fetching is limited: http and https only, never an address on this
// computer or the home network (checked on the address actually dialled,
// after DNS and redirects), at most 1 MB, 10 s and 3 redirects per fetch, at
// most one fetch per feed per 15 minutes, and If-None-Match/If-Modified-Since.

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	feedMaxBytes  = 1 << 20
	pageMaxBytes  = 4 << 20 // a web page searched for its feed: only its first 4 MB (a YouTube channel page is ~3 MB)
	feedTimeout   = 10 * time.Second
	feedEvery     = 30 * time.Minute
	feedMinGap    = 15 * time.Minute
	feedMax       = 50
	feedItemsKept = 10
)

type feedItem struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Summary  string    `json:"summary,omitempty"` // what the item is about (feedSummary), one line
	Text     string    `json:"text,omitempty"`    // its whole text (a video's description) without HTML and links
	Thumb    string    `json:"thumb,omitempty"`   // its picture (a video's thumbnail): the address, fetched into bsx/thumbs
	When     time.Time `json:"when"`
	Approved bool      `json:"approved"`
	Rejected bool      `json:"rejected,omitempty"`
}

type feedSource struct {
	Name       string     `json:"name"`
	URL        string     `json:"url"`
	Approve    bool       `json:"approve"`           // headlines wait for the admin's approval
	Hook       string     `json:"hook,omitempty"`    // a webhook (bsx_hook.go): "generic" or "github"; "": a feed
	HookID     string     `json:"hook_id,omitempty"` // a webhook's address: /hook/<this>
	Secret     string     `json:"secret,omitempty"`  // a webhook's key (feeds.json is the owner's only)
	Heard      time.Time  `json:"heard,omitempty"`   // a webhook's last call it took
	Refused    string     `json:"refused,omitempty"` // a webhook's last call turned away: when, from where, why
	Seen       []string   `json:"seen,omitempty"`    // a webhook: the ids of the bodies it has had, newest last (bsx_hook.go)
	heardSaved time.Time  // a webhook: its last call written to feeds.json
	ETag       string     `json:"etag,omitempty"`
	Modified   string     `json:"modified,omitempty"`
	Fetched    time.Time  `json:"fetched"`
	Error      string     `json:"error,omitempty"`
	Items      []feedItem `json:"items"`
}

type feeds struct {
	dir        string
	mu         sync.Mutex
	list       []*feedSource
	client     *http.Client
	now        func() time.Time
	rate       *rateLimiter          // calls a minute per webhook
	said       map[string]time.Time  // a webhook's call turned away, last written to the logs
	audit      func(ip, what string) // the admin's log (main.go); nil: the server's only
	hookMu     sync.Mutex            // the bodies being read now (bsx_hook.go)
	reading    map[string]int        // ... per webhook
	readingAll int
}

// errPrivate: an address on this computer or the home network.
var errPrivate = errors.New("that address is on this computer or the home network")

func publicIP(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast())
}

// feedClient: an HTTP client that dials only public addresses. allowPrivate
// is for the tests (their servers are on 127.0.0.1).
func feedClient(allowPrivate bool) *http.Client {
	d := &net.Dialer{Timeout: feedTimeout}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if !allowPrivate && !publicIP(ip.IP) {
					continue
				}
				return d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			}
			return nil, errPrivate
		},
		TLSHandshakeTimeout:   feedTimeout,
		ResponseHeaderTimeout: feedTimeout,
		MaxIdleConns:          4,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   feedTimeout,
		CheckRedirect: func(q *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("more than 3 redirects")
			}
			if q.URL.Scheme != "http" && q.URL.Scheme != "https" {
				return errors.New("redirect to something other than http or https")
			}
			return nil
		},
	}
}

func newFeeds(dir string, client *http.Client) *feeds {
	f := &feeds{dir: dir, client: client, now: time.Now, rate: newRateLimiter(hookPerMinute, time.Minute)}
	readDoc(f.path(), func(b []byte) error {
		var l []*feedSource
		if err := json.Unmarshal(b, &l); err != nil {
			return err
		}
		f.list = l
		return nil
	})
	return f
}

func (f *feeds) path() string { return filepath.Join(f.dir, "feeds.json") }

func (f *feeds) save() error {
	b, _ := json.MarshalIndent(f.list, "", "  ")
	return writeDoc(f.path(), append(b, '\n'))
}

// get fetches a feed with the limits; status 304 gives no body.
func (f *feeds) get(ctx context.Context, u, etag, modified string) (body []byte, status int, newETag, newModified string, err error) {
	return f.fetch(ctx, u, etag, modified, feedMaxBytes, false)
}

// page fetches a web page to look for its feed: its first 4 MB, more is cut.
func (f *feeds) page(ctx context.Context, u string) ([]byte, error) {
	b, _, _, _, err := f.fetch(ctx, u, "", "", pageMaxBytes, true)
	return b, err
}

func (f *feeds) fetch(ctx context.Context, u, etag, modified string, limit int, cut bool) (body []byte, status int, newETag, newModified string, err error) {
	pu, err := url.Parse(u)
	if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
		return nil, 0, "", "", errors.New("not an http or https address")
	}
	q, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	q.Header.Set("User-Agent", "netplay-server (BS-X town news)")
	q.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml, text/html;q=0.8, */*;q=0.5")
	if etag != "" {
		q.Header.Set("If-None-Match", etag)
	}
	if modified != "" {
		q.Header.Set("If-Modified-Since", modified)
	}
	res, err := f.client.Do(q)
	if err != nil {
		if errors.Is(err, errPrivate) {
			return nil, 0, "", "", errPrivate
		}
		return nil, 0, "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified {
		return nil, 304, etag, modified, nil
	}
	if res.StatusCode != 200 {
		return nil, res.StatusCode, "", "", fmt.Errorf("the site answered %d", res.StatusCode)
	}
	body, err = io.ReadAll(io.LimitReader(res.Body, int64(limit)+1))
	if err != nil {
		return nil, 0, "", "", err
	}
	if len(body) > limit {
		if !cut {
			return nil, 0, "", "", fmt.Errorf("larger than %d MB", limit>>20)
		}
		body = body[:limit]
	}
	return body, 200, res.Header.Get("ETag"), res.Header.Get("Last-Modified"), nil
}

// parseFeed reads RSS 2.0 or Atom: the items' titles, ids and times, newest first.
func parseFeed(b []byte) ([]feedItem, error) {
	var doc struct {
		XMLName xml.Name
		Channel struct {
			Items []struct {
				Title   string `xml:"title"`
				Link    string `xml:"link"`
				GUID    string `xml:"guid"`
				PubDate string `xml:"pubDate"`
				Date    string `xml:"http://purl.org/dc/elements/1.1/ date"`
				Desc    string `xml:"description"`
				Thumb   struct {
					URL string `xml:"url,attr"`
				} `xml:"http://search.yahoo.com/mrss/ thumbnail"`
				Encl []struct {
					URL  string `xml:"url,attr"`
					Type string `xml:"type,attr"`
				} `xml:"enclosure"`
			} `xml:"item"`
		} `xml:"channel"`
		Entries []struct {
			Title     string `xml:"title"`
			ID        string `xml:"id"`
			Updated   string `xml:"updated"`
			Published string `xml:"published"`
			Summary   string `xml:"summary"`
			Content   string `xml:"content"`
			Media     struct {
				Desc  string `xml:"http://search.yahoo.com/mrss/ description"`
				Thumb struct {
					URL string `xml:"url,attr"`
				} `xml:"http://search.yahoo.com/mrss/ thumbnail"`
			} `xml:"http://search.yahoo.com/mrss/ group"`
		} `xml:"entry"`
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	if err := d.Decode(&doc); err != nil {
		return nil, fmt.Errorf("not RSS or Atom (%v)", err)
	}
	var items []feedItem
	add := func(title, id, date, text, thumb string) {
		// titles in CDATA often carry HTML entities (&amp;) as text
		title = strings.Join(strings.Fields(html.UnescapeString(title)), " ")
		if title == "" {
			return
		}
		if id == "" {
			id = title
		}
		h := sha1.Sum([]byte(id))
		items = append(items, feedItem{ID: hex.EncodeToString(h[:8]), Title: title, Summary: feedSummary(text), Text: feedText(text), Thumb: feedThumbURL(thumb), When: parseFeedTime(date)})
	}
	switch strings.ToLower(doc.XMLName.Local) {
	case "rss", "rdf":
		for _, it := range doc.Channel.Items {
			id := it.GUID
			if id == "" {
				id = it.Link
			}
			date := it.PubDate
			if date == "" {
				date = it.Date
			}
			thumb := it.Thumb.URL
			for _, e := range it.Encl {
				if thumb == "" && strings.HasPrefix(e.Type, "image/") {
					thumb = e.URL
				}
			}
			add(it.Title, id, date, it.Desc, thumb)
		}
	case "feed":
		for _, e := range doc.Entries {
			date := e.Published
			if date == "" {
				date = e.Updated
			}
			text := e.Media.Desc
			if text == "" {
				text = e.Summary
			}
			if text == "" {
				text = e.Content
			}
			add(e.Title, e.ID, date, text, e.Media.Thumb.URL)
		}
	default:
		return nil, errors.New("not RSS or Atom")
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].When.After(items[j].When) })
	return items, nil
}

var (
	reTag     = regexp.MustCompile(`<[^>]*>`)
	rePara    = regexp.MustCompile(`(?i)</p>|<p[\s>/]|<br\s*/?>\s*<br\s*/?>`)
	reBreak   = regexp.MustCompile(`(?i)<br\s*/?>|</li>|</h\d>`)
	reURL     = regexp.MustCompile(`(?i)\b(https?://|www\.)\S+`)
	reHashtag = regexp.MustCompile(`(^|\s)#\w+`)
	reHandle  = regexp.MustCompile(`(^|\s)@\w+`)
	reBlank   = regexp.MustCompile(`\n\s*\n`)
	reChapter = regexp.MustCompile(`^\(?(\d{1,2}:)?\d{1,2}:\d{2}\)?\s*[-–—:|.)]*\s*(.+)$`)
	// paragraphs that ask for money, follows or thanks, not about the item
	rePromo = regexp.MustCompile(`(?i)\b((use|promo|coupon|discount) code|code "|affiliate|patreon|discord|sponsor\w*|subscrib\w*|merch|donat\w*|\d+% off|follow (me|us)|thank(s| you)|your support|support (the|this|my|our|us)\b)`)
)

// feedSummary: an item's text for the building's list, one line of at most
// summaryMax characters with no HTML, links, hashtags or handles. A video's
// description mostly opens with offers and thanks, so it picks what the item
// is about: its chapter list (the titles after the timestamps), else the
// longest paragraph that is not an offer or thanks, else the whole text.
func feedSummary(s string) string {
	s = feedPlain(s)
	if c := feedContent(s); c != "" {
		s = c
	}
	s = reURL.ReplaceAllString(s, " ")
	s = reHashtag.ReplaceAllString(s, " ")
	s = reHandle.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > summaryMax {
		s = strings.TrimSpace(string(r[:summaryMax-3])) + "..."
	}
	return s
}

const summaryMax = 400

// feedThumbURL: a thumbnail's address if it is http(s) (the fetch checks the
// rest: public addresses only, the size).
func feedThumbURL(s string) string {
	s = strings.TrimSpace(s)
	if u, err := url.Parse(s); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(s) > 500 {
		return ""
	}
	return s
}

// feedPlain: an item's text without HTML, paragraphs and line breaks kept.
func feedPlain(s string) string {
	s = html.UnescapeString(s)
	s = rePara.ReplaceAllString(s, "\n\n")
	s = reBreak.ReplaceAllString(s, "\n")
	s = html.UnescapeString(reTag.ReplaceAllString(s, " "))
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// feedText: an item's whole text for the text viewer (bsx_view.go): no HTML
// or links (a line that held only links goes), lines trimmed, at most one
// empty line in a row, at most textMax characters.
func feedText(s string) string {
	var out []string
	for _, l := range strings.Split(feedPlain(s), "\n") {
		t := strings.Join(strings.Fields(reURL.ReplaceAllString(l, " ")), " ")
		if t == "" && strings.TrimSpace(l) != "" {
			continue // only a link
		}
		if t == "" && (len(out) == 0 || out[len(out)-1] == "") {
			continue
		}
		out = append(out, t)
	}
	s = strings.TrimSpace(strings.Join(out, "\n"))
	if r := []rune(s); len(r) > textMax {
		s = strings.TrimSpace(string(r[:textMax-3])) + "..."
	}
	return s
}

const textMax = 6000

// feedContent: the chapter titles of a description (at least two lines that
// start with a timestamp), else its longest paragraph with no link that is not
// an offer or thanks and reads as a sentence; "" when there is neither.
func feedContent(s string) string {
	var chapters []string
	for _, l := range strings.Split(s, "\n") {
		if m := reChapter.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			chapters = append(chapters, strings.TrimSpace(m[2]))
		}
	}
	if len(chapters) >= 2 {
		return strings.Join(chapters, " / ")
	}
	best := ""
	for _, p := range reBlank.Split(s, -1) {
		p = strings.TrimSpace(p)
		if p == "" || reURL.MatchString(p) || rePromo.MatchString(p) {
			continue
		}
		if t := strings.TrimSpace(reHashtag.ReplaceAllString(p, " ")); t == "" ||
			!strings.ContainsAny(t[len(t)-1:], ".!?") || len(strings.Fields(t)) < 6 {
			continue // hashtags only, a heading or a list of names
		}
		if len(p) > len(best) {
			best = p
		}
	}
	return best
}

func parseFeedTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339, time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST", "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// githubBase: GitHub's address (the tests point it at their own server).
var githubBase = "https://github.com"

var (
	reYouTubeID  = regexp.MustCompile(`"(?:channelId|externalId)"\s*:\s*"(UC[0-9A-Za-z_-]{22})"`)
	reYouTubeURL = regexp.MustCompile(`youtube\.com/channel/(UC[0-9A-Za-z_-]{22})`)
	reAltLink    = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	reAttr       = regexp.MustCompile(`(?is)\b(rel|type|href)\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
)

// youTubeFeed: the feed of the channel a YouTube page (an @name page, for
// example) belongs to, from the channel id in the page.
func youTubeFeed(page []byte) (string, bool) {
	if m := reYouTubeID.FindSubmatch(page); m != nil {
		return "https://www.youtube.com/feeds/videos.xml?channel_id=" + string(m[1]), true
	}
	if m := reYouTubeURL.FindSubmatch(page); m != nil {
		return "https://www.youtube.com/feeds/videos.xml?channel_id=" + string(m[1]), true
	}
	return "", false
}

// discover turns an ordinary address (a YouTube channel, a GitHub project, a
// subreddit, a Bluesky profile, a web site) into its feed's address.
func (f *feeds) discover(ctx context.Context, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("not an http or https address")
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case host == "youtube.com" || host == "m.youtube.com":
		if strings.HasPrefix(u.Path, "/feeds/") {
			return raw, nil
		}
		if len(parts) >= 2 && parts[0] == "channel" && strings.HasPrefix(parts[1], "UC") {
			return "https://www.youtube.com/feeds/videos.xml?channel_id=" + parts[1], nil
		}
		body, err := f.page(ctx, raw)
		if err != nil {
			return "", err
		}
		if feed, ok := youTubeFeed(body); ok {
			return feed, nil
		}
		return "", errors.New("no channel id on that YouTube page")
	case host == "github.com" && len(parts) >= 2 && !strings.HasSuffix(u.Path, ".atom"):
		// releases, or the commits for a project without releases (MiSTer-devel
		// puts new builds in the repository, not in releases)
		rel := githubBase + "/" + parts[0] + "/" + parts[1] + "/releases.atom"
		if b, _, _, _, err := f.get(ctx, rel, "", ""); err == nil {
			if items, err := parseFeed(b); err == nil && len(items) > 0 {
				return rel, nil
			}
		}
		return githubBase + "/" + parts[0] + "/" + parts[1] + "/commits.atom", nil
	case (host == "reddit.com" || host == "old.reddit.com") && len(parts) >= 2 && parts[0] == "r" && !strings.HasSuffix(u.Path, ".rss"):
		return "https://www.reddit.com/r/" + parts[1] + "/.rss", nil
	case host == "bsky.app" && len(parts) >= 2 && parts[0] == "profile" && (len(parts) == 2):
		return "https://bsky.app/profile/" + parts[1] + "/rss", nil
	}
	body, err := f.page(ctx, raw)
	if err != nil {
		return "", err
	}
	if _, err := parseFeed(body); err == nil {
		return raw, nil // it is a feed already
	}
	for _, tag := range reAltLink.FindAll(body, -1) {
		attrs := map[string]string{}
		for _, a := range reAttr.FindAllSubmatch(tag, -1) {
			attrs[strings.ToLower(string(a[1]))] = strings.Trim(string(a[2]), `"'`)
		}
		t := strings.ToLower(attrs["type"])
		if strings.Contains(strings.ToLower(attrs["rel"]), "alternate") &&
			(strings.Contains(t, "rss+xml") || strings.Contains(t, "atom+xml")) && attrs["href"] != "" {
			if ref, err := u.Parse(attrs["href"]); err == nil {
				return ref.String(), nil
			}
		}
	}
	for _, p := range []string{"/feed", "/rss", "/atom.xml", "/index.xml", "/feed/"} {
		cand := u.Scheme + "://" + u.Host + p
		if b, _, _, _, err := f.get(ctx, cand, "", ""); err == nil {
			if _, err := parseFeed(b); err == nil {
				return cand, nil
			}
		}
	}
	return "", errors.New("found no feed on that page")
}

// refresh fetches one feed (if 15 minutes have passed, or force for a new
// one), then the thumbnails it does not have yet.
func (f *feeds) refresh(ctx context.Context, src *feedSource, force bool) {
	f.refreshFeed(ctx, src, force)
	f.fetchThumbs(ctx)
}

func (f *feeds) refreshFeed(ctx context.Context, src *feedSource, force bool) {
	f.mu.Lock()
	if src.Hook != "" || (!force && f.now().Sub(src.Fetched) < feedMinGap) { // (a webhook's come to it)
		f.mu.Unlock()
		return
	}
	u, etag, mod := src.URL, src.ETag, src.Modified
	f.mu.Unlock()
	body, status, newETag, newMod, err := f.get(ctx, u, etag, mod)
	f.mu.Lock()
	defer f.mu.Unlock()
	src.Fetched = f.now()
	if err != nil {
		src.Error = err.Error()
		f.save()
		return
	}
	src.Error = ""
	if status == 304 {
		f.save()
		return
	}
	items, err := parseFeed(body)
	if err != nil {
		src.Error = err.Error()
		f.save()
		return
	}
	src.ETag, src.Modified = newETag, newMod
	old := map[string]feedItem{}
	for _, it := range src.Items {
		old[it.ID] = it
	}
	var kept []feedItem
	for _, it := range items {
		if len(kept) == feedItemsKept {
			break
		}
		if o, ok := old[it.ID]; ok {
			it.Approved, it.Rejected = o.Approved, o.Rejected
		} else {
			it.Approved = !src.Approve
		}
		kept = append(kept, it)
	}
	src.Items = kept
	f.save()
}

func (f *feeds) thumbPath(id string) string { return filepath.Join(f.dir, "thumbs", id+".bin") }

// thumb: an item's thumbnail block for the viewer (bsx_thumb.go), nil if none.
func (f *feeds) thumb(id string) []byte {
	if !reFeedID.MatchString(id) {
		return nil
	}
	b, err := os.ReadFile(f.thumbPath(id))
	if err != nil {
		return nil
	}
	if picValid(b) {
		return b
	}
	return picFromNPIM(b) // fetched before the pictures had more palettes
}

var reFeedID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// fetchThumbs fetches and converts the thumbnails the items lack (with the
// feeds' fetch: public addresses only, 1 MB, 10 s) and removes the ones no
// item has any more. A thumbnail that fails is tried again at the next refresh.
func (f *feeds) fetchThumbs(ctx context.Context) {
	type job struct{ id, url string }
	var jobs []job
	keep := map[string]bool{}
	f.mu.Lock()
	for _, s := range f.list {
		for _, it := range s.Items {
			if it.Thumb == "" || !reFeedID.MatchString(it.ID) {
				continue
			}
			keep[it.ID+".bin"] = true
			if _, err := os.Stat(f.thumbPath(it.ID)); err != nil {
				jobs = append(jobs, job{it.ID, it.Thumb})
			}
		}
	}
	f.mu.Unlock()
	os.MkdirAll(filepath.Join(f.dir, "thumbs"), 0o755)
	for _, j := range jobs {
		body, status, _, _, err := f.get(ctx, j.url, "", "")
		if err != nil || status != 200 {
			continue
		}
		blk, err := snesPicture(body, picArticleW, picArticleH)
		if err != nil {
			continue
		}
		writeAtomic(f.thumbPath(j.id), blk, 0o644)
	}
	if ents, err := os.ReadDir(filepath.Join(f.dir, "thumbs")); err == nil {
		for _, e := range ents {
			if !keep[e.Name()] {
				os.Remove(filepath.Join(f.dir, "thumbs", e.Name()))
			}
		}
	}
}

// run refreshes every feed every 30 minutes.
func (f *feeds) run() {
	for {
		f.mu.Lock()
		list := append([]*feedSource(nil), f.list...)
		f.mu.Unlock()
		for _, s := range list {
			f.refresh(context.Background(), s, false)
		}
		time.Sleep(feedEvery)
	}
}

func (f *feeds) add(ctx context.Context, name, raw string, approve bool) (*feedSource, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 40 || strings.ContainsAny(name, "{}:") {
		return nil, errors.New("Give the feed a name (at most 40 characters, no { } or :).")
	}
	f.mu.Lock()
	n := len(f.list)
	for _, s := range f.list {
		if strings.EqualFold(s.Name, name) {
			f.mu.Unlock()
			return nil, fmt.Errorf("There is already a feed called %s.", name)
		}
	}
	f.mu.Unlock()
	if n >= feedMax {
		return nil, fmt.Errorf("At most %d feeds.", feedMax)
	}
	u, err := f.discover(ctx, raw)
	if err != nil {
		return nil, err
	}
	src := &feedSource{Name: name, URL: u, Approve: approve}
	f.refreshFeed(ctx, src, true)
	if src.Error != "" {
		return nil, fmt.Errorf("%s: %s", u, src.Error)
	}
	f.mu.Lock()
	f.list = append(f.list, src)
	err = f.save()
	f.mu.Unlock()
	f.fetchThumbs(ctx)
	return src, err
}

func (f *feeds) remove(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, s := range f.list {
		if s.Name == name {
			f.list = append(f.list[:i], f.list[i+1:]...)
			f.save()
			if s.Hook != "" { // again: feeds.json.bak (and the backup zip) no longer hold its key either
				f.save()
			}
			return true
		}
	}
	return false
}

// decide approves or rejects a waiting headline.
func (f *feeds) decide(name, id string, approve bool) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.list {
		if s.Name != name {
			continue
		}
		for i := range s.Items {
			if s.Items[i].ID == id {
				s.Items[i].Approved, s.Items[i].Rejected = approve, !approve
				f.save()
				return true
			}
		}
	}
	return false
}

type newsLine struct {
	Source, Title string
	When          time.Time
	Summary, Text string
	ID            string
}

// headlines: approved headlines, newest first; name "" for every feed.
func (f *feeds) headlines(name string, n int) []newsLine {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []newsLine
	for _, s := range f.list {
		if name != "" && !strings.EqualFold(s.Name, name) {
			continue
		}
		for _, it := range s.Items {
			if it.Approved && !it.Rejected {
				out = append(out, newsLine{s.Name, it.Title, it.When, it.Summary, it.Text, it.ID})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// newsText: "Source: title. Source: title." (the names left out for one feed)
func newsText(lines []newsLine, withSource bool) string {
	if len(lines) == 0 {
		return "No news."
	}
	var parts []string
	for _, l := range lines {
		t := l.Title
		if len(t) > 80 {
			t = t[:77] + "..."
		}
		if withSource {
			t = l.Source + ": " + t
		}
		if !strings.HasSuffix(t, ".") && !strings.HasSuffix(t, "!") && !strings.HasSuffix(t, "?") {
			t += "."
		}
		parts = append(parts, t)
	}
	return strings.Join(parts, " ")
}

// listing: a building's list of headlines (name "" for every feed): the
// start of the headline in the list (its first 20 characters), the source,
// the day, the whole headline and the start of its text (a video's
// description) when picked (254 bytes in all: bsxBuild cuts it).
func (f *feeds) listing(name string) []listEntry {
	var out []listEntry
	for _, l := range f.headlines(name, listMax) {
		text := l.Source + ": " + l.Title
		if !l.When.IsZero() {
			text = fmt.Sprintf("%s %02d-%02d: %s", l.Source, int(l.When.Month()), l.When.Day(), l.Title)
		}
		if l.Summary != "" {
			if !strings.HasSuffix(text, ".") && !strings.HasSuffix(text, "!") && !strings.HasSuffix(text, "?") {
				text += "."
			}
			text += " " + l.Summary
		}
		var view *viewDoc
		if l.Text != "" {
			head := l.Source
			if !l.When.IsZero() {
				head = fmt.Sprintf("%s %d-%02d-%02d", l.Source, l.When.Year(), int(l.When.Month()), l.When.Day())
			}
			view = &viewDoc{Title: l.Title, Head: head, Body: l.Text, Lead: f.thumb(l.ID), Key: "feed:" + l.ID}
		}
		out = append(out, listEntry{Name: l.Title, Text: text, Room: nil, View: view})
	}
	return out
}

var reNewsOne = regexp.MustCompile(`\{news:([^{}:]{1,40})\}`)

// fillNews replaces {news}, {news:Name} and {latest} in a text.
func (f *feeds) fillNews(s string) string {
	if f == nil || !strings.Contains(s, "{") {
		return s
	}
	s = reNewsOne.ReplaceAllStringFunc(s, func(m string) string {
		return newsText(f.headlines(reNewsOne.FindStringSubmatch(m)[1], 3), false)
	})
	if strings.Contains(s, "{news}") {
		s = strings.ReplaceAll(s, "{news}", newsText(f.headlines("", 3), true))
	}
	if strings.Contains(s, "{latest}") {
		s = strings.ReplaceAll(s, "{latest}", newsText(f.headlines("", 1), true))
	}
	return s
}
