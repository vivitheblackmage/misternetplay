package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The server's own updates (SPEC.md 7, Updates; ROADMAP 5g). A release build
// knows the repository its releases are in and the public half of the key
// their manifests are signed with (tools/make_release.sh: server/build.sh
// with NETPLAY_REPO and NETPLAY_UPDATE_KEY, -ldflags -X). The admin page's
// Updates section asks the latest release for server-manifest.json and its
// signature, at most once a day while the page is opened and when Check now
// is pressed; Install fetches this computer's build from that release,
// checks it against the signed manifest, puts it in place of this program
// (this one kept as .old) and restarts. Never an older or the same version.
var (
	updateRepo = "" // owner/name on GitHub
	updateKey  = "" // base64 of the ed25519 public key
)

const (
	updManifestName = "server-manifest.json"
	updSigName      = "server-manifest.json.sig"
	updManifestMax  = 64 << 10
	updFileMax      = 200 << 20
	updEvery        = 24 * time.Hour
)

// updFiles: the release's server builds by platform.
var updFiles = map[string]string{
	"windows-amd64": "netplay-server.exe",
	"linux-amd64":   "netplay-server-linux-amd64",
	"linux-arm64":   "netplay-server-linux-arm64",
	"linux-armv7":   "netplay-server-linux-armv7",
}

var updVersionRe = regexp.MustCompile(`^v[0-9]{1,4}(\.[0-9]{1,4}){1,3}$`)

type updFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// updManifest: server-manifest.json (make_update_assets.py writes it).
type updManifest struct {
	Format  int                `json:"format"`
	Version string             `json:"version"`
	Files   map[string]updFile `json:"files"`
}

type updater struct {
	mu       sync.Mutex
	base     string // the releases' address: <base>latest/download/<file>, <base>download/<version>/<file>
	pub      ed25519.PublicKey
	version  string // this server's
	platform string
	exe      string // this program's file
	why      string // why it cannot update itself ("": it can)
	client   *http.Client
	now      func() time.Time
	run      func(ctx context.Context, file string) (string, error) // the new file's -version
	restart  func()

	checking bool
	checked  time.Time
	latest   *updManifest
	err      string
	busy     bool
}

// updPlatform: this build's key in the manifest.
func updPlatform() string {
	arch := runtime.GOARCH
	if arch == "arm" {
		arch = "armv7"
	}
	return runtime.GOOS + "-" + arch
}

// newUpdater: this server's updater (always one: why says when it cannot).
func newUpdater() *updater {
	u := &updater{version: serverVersion, platform: updPlatform(), now: time.Now,
		client:  &http.Client{Timeout: 5 * time.Minute},
		run:     runVersion,
		restart: restartSelf}
	if updateRepo != "" {
		u.base = "https://github.com/" + updateRepo + "/releases/"
	}
	if k, err := base64.StdEncoding.DecodeString(updateKey); err == nil && len(k) == ed25519.PublicKeySize {
		u.pub = ed25519.PublicKey(k)
	}
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		u.exe = exe
	}
	u.why = u.cannot()
	return u
}

// cannot: why this server cannot update itself ("" when it can).
func (u *updater) cannot() string {
	switch {
	case !isRelease():
		return "This is a modified build, not an official release: update it the way it was built."
	case u.base == "" || u.pub == nil:
		return "This build does not say where its releases are."
	case updFiles[u.platform] == "":
		return "The releases have no server for " + u.platform + "."
	case u.exe == "":
		return "The server cannot find its own file."
	}
	if _, err := os.Stat("/.dockerenv"); err == nil || os.Getpid() == 1 {
		return "This server runs in a container: update its image."
	}
	return ""
}

// get: url's body, at most max bytes.
func (u *updater) get(ctx context.Context, url string, max int64) ([]byte, error) {
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	q.Header.Set("User-Agent", "netplay-server/"+u.version)
	r, err := u.client.Do(q)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, updStatusErr{url[strings.LastIndex(url, "/")+1:], r.StatusCode, r.Status}
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("an answer larger than a manifest")
	}
	return b, nil
}

// updStatusErr: GitHub answered, but not with the file.
type updStatusErr struct {
	file   string
	code   int
	status string
}

func (e updStatusErr) Error() string { return e.file + ": " + e.status }

// parseManifest: a signed manifest's text, checked.
func (u *updater) parseManifest(text, sig []byte) (*updManifest, error) {
	if len(sig) != ed25519.SignatureSize || !ed25519.Verify(u.pub, text, sig) {
		return nil, errors.New("the release's manifest is not signed with this server's key: not installed")
	}
	var m updManifest
	if err := json.Unmarshal(text, &m); err != nil {
		return nil, fmt.Errorf("the release's manifest: %v", err)
	}
	if m.Format != 1 || !updVersionRe.MatchString(m.Version) {
		return nil, errors.New("the release's manifest is of another kind")
	}
	for p, f := range m.Files {
		if updFiles[p] != f.Name || f.Size <= 0 || f.Size > updFileMax || len(f.SHA256) != 64 || !isHex(f.SHA256, 64) {
			return nil, fmt.Errorf("the release's manifest has a bad entry for %s", p)
		}
	}
	return &m, nil
}

// check: asks the latest release now.
func (u *updater) check(ctx context.Context) error {
	err := u.checkErr(ctx)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.checked = u.now()
	u.err = ""
	if err != nil {
		u.err = err.Error()
	}
	return err
}

func (u *updater) checkErr(ctx context.Context) error {
	if u.base == "" || u.pub == nil {
		return errors.New(u.cannot())
	}
	text, err := u.get(ctx, u.base+"latest/download/"+updManifestName, updManifestMax)
	if err != nil {
		return friendlyNetErr(err)
	}
	sig, err := u.get(ctx, u.base+"latest/download/"+updSigName, 1024)
	if err != nil {
		return friendlyNetErr(err)
	}
	m, err := u.parseManifest(text, sig)
	if err != nil {
		return err
	}
	u.mu.Lock()
	u.latest = m
	u.mu.Unlock()
	return nil
}

// friendlyNetErr: a failed request as the owner can act on it.
func friendlyNetErr(err error) error {
	var st updStatusErr
	if errors.As(err, &st) {
		if st.code == http.StatusNotFound {
			return errors.New("the latest release on GitHub has no update for servers (" + st.file + "): it is from before updates, or not complete yet")
		}
		return fmt.Errorf("GitHub answered %s for %s", st.status, st.file)
	}
	s := err.Error()
	if strings.Contains(s, "certificate") && strings.Contains(s, "expired or is not yet valid") {
		return errors.New("GitHub's certificate does not fit this computer's clock: set its date and time (a Raspberry Pi without the network at start has none)")
	}
	return fmt.Errorf("could not reach GitHub: %v", err)
}

// maybeCheck: a check in the background when the last is a day old.
func (u *updater) maybeCheck() {
	u.mu.Lock()
	if u.checking || u.base == "" || u.pub == nil || (!u.checked.IsZero() && u.now().Sub(u.checked) < updEvery) {
		u.mu.Unlock()
		return
	}
	u.checking = true
	u.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := u.check(ctx); err != nil {
			log.Printf("update check: %v", err)
		}
		u.mu.Lock()
		u.checking = false
		u.mu.Unlock()
	}()
}

// verLess: a older than b (both vX.Y[.Z]; anything else is not older).
func verLess(a, b string) bool {
	if !updVersionRe.MatchString(a) || !updVersionRe.MatchString(b) {
		return false
	}
	pa, pb := strings.Split(a[1:], "."), strings.Split(b[1:], ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// updState: the Updates section.
type updState struct {
	Version, Platform string
	Why               string // cannot update itself
	Checked           string // "" never
	Latest            string // the latest release's version
	Newer             bool
	Err               string
	ReleaseURL        string
	Busy              bool
}

func (u *updater) state() updState {
	u.mu.Lock()
	defer u.mu.Unlock()
	s := updState{Version: u.version, Platform: u.platform, Why: u.why, Err: u.err, Busy: u.busy}
	if !u.checked.IsZero() {
		s.Checked = u.checked.In(time.Local).Format("2 Jan 15:04")
	}
	if u.latest != nil {
		s.Latest = u.latest.Version
		s.Newer = verLess(u.version, u.latest.Version) && u.latest.Files[u.platform].Name != ""
		s.ReleaseURL = u.base + "tag/" + u.latest.Version
	}
	return s
}

// install: the latest release's build for this computer in place of this
// program; the caller restarts it (u.restart) once the page has its answer.
func (u *updater) install(ctx context.Context) (string, error) {
	u.mu.Lock()
	if u.why != "" {
		u.mu.Unlock()
		return "", errors.New(u.why)
	}
	if u.busy {
		u.mu.Unlock()
		return "", errors.New("An update is being installed already.")
	}
	m := u.latest
	if m == nil || !verLess(u.version, m.Version) || m.Files[u.platform].Name == "" {
		u.mu.Unlock()
		return "", errors.New("No newer release to install: Check now first.")
	}
	u.busy = true
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		u.busy = false
		u.mu.Unlock()
	}()
	f := m.Files[u.platform]
	dir := filepath.Dir(u.exe)
	tmp := filepath.Join(dir, ".netplay-server.new")
	if runtime.GOOS == "windows" {
		tmp = filepath.Join(dir, "netplay-server-new.exe")
	}
	if err := u.fetch(ctx, u.base+"download/"+m.Version+"/"+f.Name, tmp, f); err != nil {
		os.Remove(tmp)
		if errors.Is(err, os.ErrPermission) {
			return "", fmt.Errorf("The server may not write in its folder (%s): update it by hand, or let its user write there.", dir)
		}
		return "", err
	}
	// it runs on this computer and is the version the manifest says
	rctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	out, err := u.run(rctx, tmp)
	cancel()
	if want := "netplay-server " + m.Version + " release"; err != nil || strings.TrimSpace(out) != want {
		os.Remove(tmp)
		return "", fmt.Errorf("The new server did not start on this computer (%q, %v): not installed.", strings.TrimSpace(out), err)
	}
	old := u.exe + ".old"
	os.Remove(old)
	if err := os.Rename(u.exe, old); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("Could not move this server aside: %v", err)
	}
	if err := os.Rename(tmp, u.exe); err != nil {
		os.Rename(old, u.exe)
		os.Remove(tmp)
		return "", fmt.Errorf("Could not put the new server in place: %v", err)
	}
	log.Printf("update: %s installed in place of %s (kept as %s); restarting", m.Version, u.version, filepath.Base(old))
	return fmt.Sprintf("netplay-server %s is installed: the server restarts now, reload this page in a few seconds. The old one is kept as %s.", m.Version, filepath.Base(old)), nil
}

// fetch: url into path, checked against f as it comes.
func (u *updater) fetch(ctx context.Context, url, path string, f updFile) error {
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	q.Header.Set("User-Agent", "netplay-server/"+u.version)
	r, err := u.client.Do(q)
	if err != nil {
		return friendlyNetErr(err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("The release's %s: %s", f.Name, r.Status)
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(r.Body, f.Size+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("Fetching %s: %v", f.Name, err)
	}
	if n != f.Size || hex.EncodeToString(h.Sum(nil)) != strings.ToLower(f.SHA256) {
		return fmt.Errorf("%s is not the file the signed manifest names: not installed", f.Name)
	}
	return nil
}

// runVersion: file -version.
func runVersion(ctx context.Context, file string) (string, error) {
	var b bytes.Buffer
	c := exec.CommandContext(ctx, file, "-version")
	c.Stdout = &b
	err := c.Run()
	return b.String(), err
}

// restartSelf: this program's file is the new one: start it. Under systemd
// (install-linux.sh: Restart=always) the service starts it when this one
// ends; otherwise it is started here with the same arguments and this one
// ends (the new one waits for the ports: NETPLAY_RESTARTED).
func restartSelf() {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("update: %v: start the server again by hand", err)
		return
	}
	if os.Getenv("INVOCATION_ID") != "" {
		log.Printf("update: ending for systemd to start the new version")
		os.Exit(0)
	}
	c := exec.Command(exe, os.Args[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	c.Env = append(os.Environ(), "NETPLAY_RESTARTED=1")
	if err := c.Start(); err != nil {
		log.Printf("update: could not start the new version (%v): start the server again by hand", err)
		return
	}
	log.Printf("update: the new version is starting (pid %d)", c.Process.Pid)
	os.Exit(0)
}

// retryListen: after an update's restart the old server may still hold the
// port for a moment: try again for up to 20 s.
func retryListen[T any](open func() (T, error)) (T, error) {
	v, err := open()
	if err == nil || os.Getenv("NETPLAY_RESTARTED") == "" {
		return v, err
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); {
		time.Sleep(250 * time.Millisecond)
		if v, err = open(); err == nil {
			return v, nil
		}
	}
	return v, err
}
