package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// a release on a fake GitHub: the manifest, its signature and the builds
type fakeRelease struct {
	priv     ed25519.PrivateKey
	manifest []byte
	sig      []byte
	files    map[string][]byte // download/<version>/<name>
	asked    atomic.Int32
}

func (r *fakeRelease) publish(t *testing.T, version string, builds map[string][]byte, signer ed25519.PrivateKey) {
	m := updManifest{Format: 1, Version: version, Files: map[string]updFile{}}
	r.files = map[string][]byte{}
	for p, b := range builds {
		h := sha256.Sum256(b)
		m.Files[p] = updFile{Name: updFiles[p], Size: int64(len(b)), SHA256: hex.EncodeToString(h[:])}
		r.files[version+"/"+updFiles[p]] = b
	}
	var err error
	if r.manifest, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	r.sig = ed25519.Sign(signer, r.manifest)
}

func (r *fakeRelease) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	r.asked.Add(1)
	switch p := q.URL.Path; {
	case p == "/releases/latest/download/"+updManifestName:
		w.Write(r.manifest)
	case p == "/releases/latest/download/"+updSigName:
		w.Write(r.sig)
	case strings.HasPrefix(p, "/releases/download/"):
		if b, ok := r.files[strings.TrimPrefix(p, "/releases/download/")]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, q)
	default:
		http.NotFound(w, q)
	}
}

func newFakeUpdater(t *testing.T) (*updater, *fakeRelease, string) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	rel := &fakeRelease{priv: priv}
	srv := httptest.NewServer(rel)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	exe := filepath.Join(dir, "netplay-server")
	os.WriteFile(exe, []byte("the old server"), 0o755)
	u := &updater{base: srv.URL + "/releases/", pub: pub, version: "v0.8", platform: "linux-amd64", exe: exe,
		client: srv.Client(), now: time.Now, restart: func() {},
		run: func(ctx context.Context, file string) (string, error) {
			b, _ := os.ReadFile(file)
			if strings.HasPrefix(string(b), "server ") { // "server v0.9": what its -version says
				return "netplay-server " + strings.TrimPrefix(string(b), "server ") + " release\n", nil
			}
			return "", os.ErrInvalid
		}}
	return u, rel, exe
}

// Updates (SPEC.md 7, Updates): a newer signed release is found and
// installed, this one kept as .old; a manifest not signed with the key, a
// build not as the manifest says, one that does not start as that version,
// an older or the same version: nothing changes.
func TestUpdate(t *testing.T) {
	ctx := context.Background()
	u, rel, exe := newFakeUpdater(t)
	build := []byte("server v0.9")
	rel.publish(t, "v0.9", map[string][]byte{"linux-amd64": build, "windows-amd64": []byte("server v0.9")}, rel.priv)
	if err := u.check(ctx); err != nil {
		t.Fatal(err)
	}
	if s := u.state(); !s.Newer || s.Latest != "v0.9" || s.Checked == "" || s.Err != "" || !strings.HasSuffix(s.ReleaseURL, "/releases/tag/v0.9") {
		t.Fatalf("state %+v", s)
	}

	// another key, or the manifest changed after signing: refused, the last good one kept
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	rel.publish(t, "v0.10", map[string][]byte{"linux-amd64": build}, other)
	if err := u.check(ctx); err == nil || !strings.Contains(err.Error(), "not signed") {
		t.Errorf("another key: %v", err)
	}
	rel.publish(t, "v0.10", map[string][]byte{"linux-amd64": build}, rel.priv)
	rel.manifest = []byte(strings.Replace(string(rel.manifest), "v0.10", "v0.11", 1))
	if err := u.check(ctx); err == nil || u.state().Latest != "v0.9" || u.state().Err == "" {
		t.Errorf("changed after signing: %v %+v", err, u.state())
	}

	// a bad entry in a signed manifest: a name that is not a server build
	m := updManifest{Format: 1, Version: "v0.9", Files: map[string]updFile{"linux-amd64": {Name: "../x", Size: 3, SHA256: strings.Repeat("a", 64)}}}
	rel.manifest, _ = json.Marshal(m)
	rel.sig = ed25519.Sign(rel.priv, rel.manifest)
	if err := u.check(ctx); err == nil {
		t.Error("a bad entry taken")
	}

	// the build is not the manifest's: not installed, nothing left behind
	rel.publish(t, "v0.9", map[string][]byte{"linux-amd64": build}, rel.priv)
	if err := u.check(ctx); err != nil {
		t.Fatal(err)
	}
	rel.files["v0.9/netplay-server-linux-amd64"] = []byte("server v0.6")
	if _, err := u.install(ctx); err == nil || !strings.Contains(err.Error(), "not the file") {
		t.Errorf("another file: %v", err)
	}
	// it does not say it is that version: not installed
	rel.publish(t, "v0.9", map[string][]byte{"linux-amd64": []byte("junk")}, rel.priv)
	u.check(ctx)
	if _, err := u.install(ctx); err == nil || !strings.Contains(err.Error(), "did not start") {
		t.Errorf("a build that does not start: %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "the old server" {
		t.Fatalf("this server changed: %q", b)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".netplay-server.new")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}

	// installed: the new file in place, the old one kept
	rel.publish(t, "v0.9", map[string][]byte{"linux-amd64": build}, rel.priv)
	u.check(ctx)
	msg, err := u.install(ctx)
	if err != nil || !strings.Contains(msg, "v0.9 is installed") {
		t.Fatalf("install: %q %v", msg, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(build) {
		t.Errorf("the new server: %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "the old server" {
		t.Errorf("the old one kept: %q", b)
	}

	// never older or the same; no build for this computer: none to install
	for _, v := range []string{"v0.7", "v0.8"} {
		rel.publish(t, v, map[string][]byte{"linux-amd64": []byte("server " + v)}, rel.priv)
		u.check(ctx)
		if s := u.state(); s.Newer {
			t.Errorf("%s offered", v)
		}
		if _, err := u.install(ctx); err == nil {
			t.Errorf("%s installed", v)
		}
	}
	rel.publish(t, "v0.9", map[string][]byte{"windows-amd64": build}, rel.priv)
	u.check(ctx)
	if u.state().Newer {
		t.Error("offered without a build for this computer")
	}

	// a latest release without the manifest (one from before the updates)
	rel.manifest = nil
	saved := rel.files
	rel.files = nil
	srvNoManifest := httptest.NewServer(http.NotFoundHandler())
	defer srvNoManifest.Close()
	u.base = srvNoManifest.URL + "/releases/"
	if err := u.check(ctx); err == nil || !strings.Contains(err.Error(), "no update for servers") {
		t.Errorf("no manifest: %v", err)
	}
	rel.files = saved

	// a modified build, or one without its releases' address: it says why
	u2 := &updater{now: time.Now}
	if u2.cannot() == "" {
		t.Error("a dev build may update itself")
	}
	if err := u2.check(ctx); err == nil {
		t.Error("checked without an address")
	}
}

func TestUpdateVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		less bool
	}{{"v0.8", "v0.9", true}, {"v0.9", "v0.10", true}, {"v0.10", "v0.9", false}, {"v0.99", "v1.0", true},
		{"v0.8", "v0.8", false}, {"v0.8", "v0.8.1", true}, {"v0.8.0", "v0.8", false}, {"dev", "v0.9", false},
		{"v0.8", "v0.9-rc1", false}, {"v0.8", "0.9", false}} {
		if got := verLess(c.a, c.b); got != c.less {
			t.Errorf("verLess(%s, %s) = %v", c.a, c.b, got)
		}
	}
	if p := updPlatform(); updFiles[p] == "" && runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		t.Errorf("platform %s", p)
	}
}

// the new file's -version as the server runs it, on a real file
func TestUpdateRunVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	f := filepath.Join(t.TempDir(), "s")
	os.WriteFile(f, []byte("#!/bin/sh\n[ \"$1\" = -version ] && echo 'netplay-server v0.9 release'\n"), 0o755)
	out, err := runVersion(context.Background(), f)
	if err != nil || strings.TrimSpace(out) != "netplay-server v0.9 release" {
		t.Errorf("%q %v", out, err)
	}
}

// after a restart the new server waits for the port the old one held
func TestUpdateRetryListen(t *testing.T) {
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := held.Addr().String()
	open := func() (net.Listener, error) { return net.Listen("tcp", addr) }
	if _, err := retryListen(open); err == nil {
		t.Fatal("bound a held port")
	}
	t.Setenv("NETPLAY_RESTARTED", "1")
	go func() { time.Sleep(400 * time.Millisecond); held.Close() }()
	ln, err := retryListen(open)
	if err != nil {
		t.Fatalf("after a restart: %v", err)
	}
	ln.Close()
}

// the admin page: Updates with the release, Install and the restart after
// the answer; off under Features: no section, the forms refused
func TestAdminUpdates(t *testing.T) {
	f := newAdminFixture(t)
	u, rel, _ := newFakeUpdater(t)
	restarted := make(chan bool, 1)
	u.restart = func() { restarted <- true }
	rel.publish(t, "v0.9", map[string][]byte{"linux-amd64": []byte("server v0.9")}, rel.priv)
	f.a.upd = u
	f.login()
	if page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String(); strings.Contains(page, `id="updates"`) {
		t.Error("Updates shown while off")
	}
	if w := f.form("/admin/update/check", url.Values{"csrf": {f.csrf}}, ""); !strings.Contains(w.Header().Get("Location"), "off") {
		t.Errorf("checked while off: %s", w.Header().Get("Location"))
	}
	f.a.feat.Updates = true
	w := f.form("/admin/update/check", url.Values{"csrf": {f.csrf}}, "")
	if loc, _ := url.QueryUnescape(w.Header().Get("Location")); !strings.Contains(loc, "v0.9 is out") {
		t.Fatalf("check: %s", loc)
	}
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	for _, s := range []string{`<section id="updates">`, `Install v0.9 and restart`, `<a href="#updates">v0.9 is out</a>`, `href="#updates"`, "The 1 room open now ends"} {
		if !strings.Contains(page, s) {
			t.Errorf("the page has no %q", s)
		}
	}
	w = f.form("/admin/update/install", url.Values{"csrf": {f.csrf}}, "")
	if loc, _ := url.QueryUnescape(w.Header().Get("Location")); !strings.Contains(loc, "v0.9 is installed") {
		t.Fatalf("install: %s", loc)
	}
	select {
	case <-restarted:
	case <-time.After(3 * time.Second):
		t.Error("not restarted after the answer")
	}
	if log, _ := os.ReadFile(f.a.auditPath()); !strings.Contains(string(log), "installed v0.9") {
		t.Errorf("the log: %s", log)
	}
}
