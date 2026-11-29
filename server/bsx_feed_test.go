package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const testRSS = `<?xml version="1.0"?>
<rss version="2.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><channel><title>Site</title>
<item><title>Older news</title><guid>a1</guid><pubDate>Mon, 16 Nov 2026 10:00:00 +0000</pubDate></item>
<item><title><![CDATA[New core: Neo Geo &amp; more]]></title><link>https://x/2</link><pubDate>Fri, 20 Nov 2026 10:00:00 +0000</pubDate></item>
<item><title>Caf&eacute; &hellip; with   spaces</title><guid>a3</guid><dc:date>2026-11-18T10:00:00Z</dc:date></item>
</channel></rss>`

const testAtom = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom"><title>Releases</title>
<entry><id>tag:github.com,2008:1</id><title>Release 20261101</title><updated>2026-11-01T00:00:00Z</updated></entry>
<entry><id>tag:github.com,2008:2</id><title>Release 20261120</title><updated>2026-11-20T00:00:00Z</updated></entry>
</feed>`

func TestFeedParse(t *testing.T) {
	items, err := parseFeed([]byte(testRSS))
	if err != nil || len(items) != 3 {
		t.Fatalf("rss: %v %d", err, len(items))
	}
	if items[0].Title != "New core: Neo Geo & more" || items[2].Title != "Older news" {
		t.Errorf("rss order/titles: %q, %q", items[0].Title, items[2].Title)
	}
	if items[1].Title != "Café … with spaces" {
		t.Errorf("entities and spaces: %q", items[1].Title)
	}
	atom, err := parseFeed([]byte(testAtom))
	if err != nil || len(atom) != 2 || atom[0].Title != "Release 20261120" {
		t.Fatalf("atom: %v %+v", err, atom)
	}
	if atom[0].ID == atom[1].ID || atom[0].ID == "" {
		t.Error("ids")
	}
	for _, bad := range []string{"<html><body>hi</body></html>", "not xml at all", ""} {
		if _, err := parseFeed([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestFeedPublicIP(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.20.30.40", "192.168.1.1", "172.20.0.1", "169.254.1.1", "::1", "fe80::1", "fd00::1", "0.0.0.0", "224.0.0.1"} {
		if publicIP(net.ParseIP(s)) {
			t.Errorf("%s public", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "140.82.112.3", "2606:4700::1111"} {
		if !publicIP(net.ParseIP(s)) {
			t.Errorf("%s not public", s)
		}
	}
}

// The real client never dials this computer or the home network, also
// through a redirect.
func TestFeedNoPrivate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, testRSS) }))
	defer srv.Close()
	f := newFeeds(t.TempDir(), feedClient(false))
	ctx := context.Background()
	for _, u := range []string{srv.URL, strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)} {
		if _, _, _, _, err := f.get(ctx, u, "", ""); !errors.Is(err, errPrivate) {
			t.Errorf("%s: %v", u, err)
		}
	}
	if _, _, _, _, err := f.get(ctx, "file:///etc/passwd", "", ""); err == nil {
		t.Error("file: accepted")
	}
	if _, _, _, _, err := f.get(ctx, "gopher://x/", "", ""); err == nil {
		t.Error("gopher: accepted")
	}
	if _, err := f.add(ctx, "Local", srv.URL, false); err == nil {
		t.Error("a local feed was added")
	}
}

func TestFeedFetch(t *testing.T) {
	hits := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/rss", func(w http.ResponseWriter, q *http.Request) {
		hits++
		if q.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		fmt.Fprint(w, testRSS)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, q *http.Request) { w.Write(make([]byte, feedMaxBytes+10)) })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, q *http.Request) { http.Redirect(w, q, "/loop", 302) })
	mux.HandleFunc("/gone", func(w http.ResponseWriter, q *http.Request) { http.NotFound(w, q) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	f := newFeeds(t.TempDir(), feedClient(true))
	ctx := context.Background()
	if _, _, _, _, err := f.get(ctx, srv.URL+"/big", "", ""); err == nil {
		t.Error("over 1 MB accepted")
	}
	if _, _, _, _, err := f.get(ctx, srv.URL+"/loop", "", ""); err == nil {
		t.Error("endless redirects accepted")
	}
	if _, _, _, _, err := f.get(ctx, srv.URL+"/gone", "", ""); err == nil {
		t.Error("404 accepted")
	}
	src, err := f.add(ctx, "Site", srv.URL+"/rss", false)
	if err != nil || len(src.Items) != 3 || src.ETag != `"v1"` {
		t.Fatalf("add: %v %+v", err, src)
	}
	base := hits // adding fetched it twice: finding the feed, then reading it
	clock := time.Now()
	f.now = func() time.Time { return clock }
	f.refresh(ctx, src, false) // too soon: no fetch
	if hits != base {
		t.Errorf("fetched again within 15 minutes (%d)", hits-base)
	}
	clock = clock.Add(16 * time.Minute)
	f.refresh(ctx, src, false)
	if hits != base+1 || len(src.Items) != 3 || src.Error != "" {
		t.Errorf("304: hits %d, %d items, %q", hits-base, len(src.Items), src.Error)
	}
	if _, err := f.add(ctx, "site", srv.URL+"/rss", false); err == nil {
		t.Error("a second feed with the same name")
	}
	for _, bad := range []string{"", "x{y}", "a:b", strings.Repeat("n", 41)} {
		if _, err := f.add(ctx, bad, srv.URL+"/rss", false); err == nil {
			t.Errorf("name %q accepted", bad)
		}
	}
	// the feeds survive a restart
	g := newFeeds(f.dir, feedClient(true))
	if len(g.list) != 1 || g.list[0].Name != "Site" || len(g.list[0].Items) != 3 {
		t.Errorf("after a restart: %+v", g.list)
	}
}

func TestFeedDiscover(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/blog", func(w http.ResponseWriter, q *http.Request) {
		fmt.Fprint(w, `<html><head><link rel="stylesheet" href="/s.css"><link type="application/atom+xml" rel="alternate" href="/atom.xml"></head></html>`)
	})
	mux.HandleFunc("/atom.xml", func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, testAtom) })
	mux.HandleFunc("/plain", func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, "<html>nothing</html>") })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	f := newFeeds(t.TempDir(), feedClient(true))
	ctx := context.Background()
	// GitHub: releases, or the commits for a project without releases
	mux.HandleFunc("/MiSTer-devel/WithReleases/releases.atom", func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, testAtom) })
	mux.HandleFunc("/MiSTer-devel/Main_MiSTer/releases.atom", func(w http.ResponseWriter, q *http.Request) {
		fmt.Fprint(w, `<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><title>none</title></feed>`)
	})
	old := githubBase
	githubBase = srv.URL
	defer func() { githubBase = old }()
	cases := map[string]string{
		"https://github.com/MiSTer-devel/WithReleases":             srv.URL + "/MiSTer-devel/WithReleases/releases.atom",
		"https://github.com/MiSTer-devel/Main_MiSTer":              srv.URL + "/MiSTer-devel/Main_MiSTer/commits.atom",
		"github.com/MiSTer-devel/NES_MiSTer/tree/master":           srv.URL + "/MiSTer-devel/NES_MiSTer/commits.atom",
		"https://www.reddit.com/r/fpgagaming":                      "https://www.reddit.com/r/fpgagaming/.rss",
		"https://bsky.app/profile/someone.bsky.social":             "https://bsky.app/profile/someone.bsky.social/rss",
		"https://www.youtube.com/channel/UCabcdefghijklmnopqrstuv": "https://www.youtube.com/feeds/videos.xml?channel_id=UCabcdefghijklmnopqrstuv",
		srv.URL + "/blog":     srv.URL + "/atom.xml",
		srv.URL + "/atom.xml": srv.URL + "/atom.xml",
	}
	for in, want := range cases {
		if got, err := f.discover(ctx, in); err != nil || got != want {
			t.Errorf("%s: %q %v", in, got, err)
		}
	}
	// /plain has no link: the usual addresses are tried, and /atom.xml is a feed
	if got, err := f.discover(ctx, srv.URL+"/plain"); err != nil || got != srv.URL+"/atom.xml" {
		t.Errorf("fallback: %q %v", got, err)
	}
	bare := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, "<html>nothing</html>") }))
	defer bare.Close()
	if _, err := f.discover(ctx, bare.URL+"/"); err == nil {
		t.Error("a site without a feed")
	}
	// a page over 1 MB (YouTube's are about 3 MB) is searched in its first 4 MB
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Write(make([]byte, 1500000))
		fmt.Fprint(w, `<link rel="alternate" type="application/rss+xml" href="/x.rss">`)
		w.Write(make([]byte, 1500000))
	}))
	defer big.Close()
	if got, err := f.discover(ctx, big.URL+"/"); err != nil || got != big.URL+"/x.rss" {
		t.Errorf("big page: %q %v", got, err)
	}
	page := []byte(`<script>var x = {"externalId":"UC0123456789abcdefghijkl","other":1}</script>`)
	if got, ok := youTubeFeed(page); !ok || got != "https://www.youtube.com/feeds/videos.xml?channel_id=UC0123456789abcdefghijkl" {
		t.Errorf("youtube page: %q", got)
	}
	if _, ok := youTubeFeed([]byte("no id here")); ok {
		t.Error("youtube page without an id")
	}
}

func TestFeedApproveAndText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if strings.HasSuffix(q.URL.Path, "atom") {
			fmt.Fprint(w, testAtom)
			return
		}
		fmt.Fprint(w, testRSS)
	}))
	defer srv.Close()
	f := newFeeds(t.TempDir(), feedClient(true))
	ctx := context.Background()
	if _, err := f.add(ctx, "Site", srv.URL+"/rss", true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.add(ctx, "GitHub", srv.URL+"/atom", false); err != nil {
		t.Fatal(err)
	}
	if got := f.fillNews("{news:Site}"); got != "No news." {
		t.Errorf("approve first, nothing approved: %q", got)
	}
	site := f.list[0]
	f.decide("Site", site.Items[0].ID, true)
	f.decide("Site", site.Items[1].ID, false)
	if got := f.fillNews("[{news:site}]"); got != "[New core: Neo Geo & more.]" {
		t.Errorf("one approved: %q", got)
	}
	if got := f.fillNews("{latest}"); got != "Site: New core: Neo Geo & more." {
		t.Errorf("latest: %q", got)
	}
	if got := f.fillNews("{news}"); got != "Site: New core: Neo Geo & more. GitHub: Release 20261120. GitHub: Release 20261101." {
		t.Errorf("news: %q", got)
	}
	if got := f.fillNews("{news:Nobody}"); got != "No news." {
		t.Errorf("unknown feed: %q", got)
	}
	// a refresh keeps the decisions
	f.now = func() time.Time { return time.Now().Add(time.Hour) }
	f.refresh(ctx, site, false)
	if !site.Items[0].Approved || !site.Items[1].Rejected || site.Items[2].Approved {
		t.Errorf("decisions after a refresh: %+v", site.Items)
	}
	// the building's list: the headline's start in the list, the source, day and headline when picked
	if l := f.listing("GitHub"); len(l) != 2 || l[0].Name != "Release 20261120" || l[0].Text != "GitHub 11-20: Release 20261120" {
		t.Errorf("listing %+v", l)
	}
	long := newsText([]newsLine{{"S", strings.Repeat("x", 100), time.Now(), "", "", ""}}, true)
	if len(long) > 90 || !strings.Contains(long, "...") {
		t.Errorf("long headline: %q", long)
	}
	if !f.remove("GitHub") || f.remove("GitHub") {
		t.Error("remove")
	}
}

// The headlines reach the town's broadcast and the admin page.
func TestFeedTownAndAdmin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, testAtom) }))
	defer srv.Close()
	fx := newAdminFixture(t)
	fx.a.bsx.Feeds = newFeeds(fx.a.bsx.Dir, feedClient(true))
	fx.login()
	w := fx.form("/admin/news/add", url.Values{"csrf": {fx.csrf}, "name": {"Rel"}, "url": {srv.URL}}, "")
	if ok, msg := redirectMsg(w); ok == "" {
		t.Fatalf("add: %q", msg)
	}
	page := fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, "Release 20261120") || !strings.Contains(page, `id="news"`) {
		t.Error("the page does not list the feed")
	}
	saveTown(fx.a.bsx.Dir, defaultTownDoc("News: {latest}"))
	_, files, err := bsxCurrent(fx.a.bsx)
	if err != nil || !strings.Contains(string(files[0].Data), "News: Rel: Release 20261120.") {
		t.Errorf("town: %v % q", err, files[0].Data)
	}
	if _, msg := redirectMsg(fx.form("/admin/news/add", url.Values{"csrf": {fx.csrf}, "name": {"Bad"}, "url": {"ftp://x"}}, "")); msg == "" {
		t.Error("ftp accepted")
	}
	if ok, _ := redirectMsg(fx.form("/admin/news/remove", url.Values{"csrf": {fx.csrf}, "name": {"Rel"}}, "")); ok == "" {
		t.Error("remove")
	}
}

// A video's description (YouTube's media:description) and an RSS item's HTML
// description become the item's summary: no tags, links or hashtags; the
// building's list shows it after the headline.
func TestFeedSummary(t *testing.T) {
	yt := `<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom" xmlns:media="http://search.yahoo.com/mrss/" xmlns:yt="http://www.youtube.com/xml/schemas/2015">
<entry><id>yt:video:abc</id><title>MiSTer news &amp; more</title><published>2026-11-20T18:00:00+00:00</published>
<media:group><media:title>MiSTer news</media:title><media:description>New cores this week!
Patreon: https://www.patreon.com/x  #MiSTer #FPGA
Sony ZN and X68000 updates.</media:description></media:group></entry></feed>`
	items, err := parseFeed([]byte(yt))
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	if want := "New cores this week! Patreon: Sony ZN and X68000 updates."; items[0].Summary != want {
		t.Errorf("youtube summary %q, want %q", items[0].Summary, want)
	}
	rss := `<?xml version="1.0"?><rss version="2.0"><channel><item><title>Post</title><guid>p1</guid>
<description><![CDATA[<p>Hello <b>MiSTer</b> &amp; friends. <a href="https://x.y/z">read</a></p>]]></description></item></channel></rss>`
	if items, _ := parseFeed([]byte(rss)); len(items) != 1 || items[0].Summary != "Hello MiSTer & friends. read" {
		t.Errorf("rss summary %+v", items)
	}
	if s := feedSummary(strings.Repeat("word ", 200)); len([]rune(s)) != summaryMax || !strings.HasSuffix(s, "...") {
		t.Errorf("long summary %d %q", len([]rune(s)), s[len(s)-10:])
	}
	f := &feeds{list: []*feedSource{{Name: "PCN", Items: []feedItem{{ID: "1", Title: "MiSTer news", Summary: "New cores.", When: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), Approved: true}}}}}
	if l := f.listing(""); len(l) != 1 || l[0].Text != "PCN 11-20: MiSTer news. New cores." {
		t.Errorf("listing %+v", l)
	}
}

// A video's description opens with offers and thanks: the summary is its
// chapter list, else its paragraph about the video.
func TestFeedSummaryContent(t *testing.T) {
	news := `USE CODE "Ninja" for 10% OFF
https://shop.example/

EARLY ACCESS TO NEWS VIDEOS AND OTHER EXCLUSIVES
https://www.patreon.com/x

Special thanks to channel Patreon's

Silver Ninja's - Ann, Bob, Cid, Dee, Eve, Fay

News Team
@someone
#MiSTerFPGA #FPGA

Timestamps (assisted by AI) - NOT ALWAYS AVAILABLE

0:00  - Mega Man 9 Native MiSTer Port
02:11 - Galactic Storm – MiSTer
1:03:32 - Double Axle (Taito, 1991) – MiSTer`
	if s, want := feedSummary(news), "Mega Man 9 Native MiSTer Port / Galactic Storm – MiSTer / Double Axle (Taito, 1991) – MiSTer"; s != want {
		t.Errorf("chapters %q, want %q", s, want)
	}
	prose := `Ways to Support the Channel (some affiliate links)

Buy a Fightstick
USE CODE "Ninja" for 10% OFF
https://shop.example/

Silver Ninja's - Ann, Bob, Cid, Dee, Eve, Fay, Gus, Hal, Ian, Joy

Thank you all for your support.

Enjoying the content? Then please support the channel by liking the video and subscribing.

Socials
YouTube - https://www.youtube.com/x

The Analogue Pocket gets Namco System 11, with Tekken 2 and Soul Blade. The impossible is becoming possible!

#RetroGaming #Tekken2`
	if s, want := feedSummary(prose), "The Analogue Pocket gets Namco System 11, with Tekken 2 and Soul Blade. The impossible is becoming possible!"; s != want {
		t.Errorf("prose %q, want %q", s, want)
	}
	html := `<p>Buy our merch at <a href="https://x.y">the shop</a>.</p><p>A new core for <b>MiSTer</b> runs the whole Taito F3 library at full speed.</p>`
	if s, want := feedSummary(html), "A new core for MiSTer runs the whole Taito F3 library at full speed."; s != want {
		t.Errorf("html %q, want %q", s, want)
	}
}

// Words that only sound like an offer ("widescreen support", "source code")
// keep a paragraph about the video.
func TestFeedSummaryNotPromo(t *testing.T) {
	d := `Please support the channel and subscribe.

Smash TV gets a PC recompilation with widescreen support and ray tracing. The source code is on GitHub.

Get it here https://example.org/x`
	if s, want := feedSummary(d), "Smash TV gets a PC recompilation with widescreen support and ray tracing. The source code is on GitHub."; s != want {
		t.Errorf("%q, want %q", s, want)
	}
}
