package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tinyMOD: a ProTracker module (M.K.) with one looped square-wave sample and
// one pattern of 64 rows: 7.68 s at speed 6 and 125 BPM.
func tinyMOD(title string) []byte {
	b := make([]byte, 20)
	copy(b, title)
	for i := 0; i < 31; i++ {
		s := make([]byte, 30)
		if i == 0 {
			copy(s, "square")
			binary.BigEndian.PutUint16(s[22:], 16) // 32 bytes
			s[25] = 64                             // volume
			binary.BigEndian.PutUint16(s[28:], 16) // looped whole
		}
		b = append(b, s...)
	}
	b = append(b, 1, 127)
	b = append(b, make([]byte, 128)...)
	b = append(b, "M.K."...)
	pat := make([]byte, 64*4*4)
	for row := 0; row < 64; row += 8 { // C-2 with sample 1 on channel 1, every 8 rows
		o := row * 16
		pat[o], pat[o+1], pat[o+2] = 0x01, 0xAC, 0x10
	}
	b = append(b, pat...)
	for i := 0; i < 32; i++ {
		if i < 16 {
			b = append(b, 0x40)
		} else {
			b = append(b, 0xC0)
		}
	}
	return b
}

// tinyPSID: a PSID v2 file whose init and play do nothing (silence).
func tinyPSID(name, author string) []byte {
	h := make([]byte, 0x7C)
	copy(h, "PSID")
	binary.BigEndian.PutUint16(h[4:], 2)
	binary.BigEndian.PutUint16(h[6:], 0x7C)
	binary.BigEndian.PutUint16(h[0xA:], 0x1000)
	binary.BigEndian.PutUint16(h[0xC:], 0x1003)
	binary.BigEndian.PutUint16(h[0xE:], 1)
	binary.BigEndian.PutUint16(h[0x10:], 1)
	copy(h[0x16:], name)
	copy(h[0x36:], author)
	copy(h[0x56:], "2026")
	return append(h, 0x00, 0x10, 0x60, 0xEA, 0xEA, 0x60) // at $1000: RTS; $1003: RTS
}

// fakeTool: a shell script standing in for a program; what it was called
// with goes into <name>.args.
func fakeTool(t *testing.T, dir, name, body string) string {
	p := filepath.Join(dir, name)
	script := "#!/bin/sh\necho \"$@\" > \"" + p + ".args\"\n" + body + "\n"
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// Songs in other formats with stand-in programs: a module's title, a SID's
// name and author, the original kept and tidied with its MP3, the same
// module twice one song; missing programs, a program that fails, one that
// takes too long; what the admin page says and accepts.
func TestRadioConvert(t *testing.T) {
	dir := t.TempDir()
	tools := t.TempDir()
	mp3, err := os.ReadFile("testdata/radio_a.mp3")
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(tools, "fixture.mp3")
	os.WriteFile(fixture, mp3, 0o644)
	// openmpt123 ... -o <wav> <in>; sidplayfp ... -w<wav> <in>; lame ... <wav> <mp3>
	openmpt := fakeTool(t, tools, "openmpt123", `while [ $# -gt 0 ]; do [ "$1" = -o ] && { echo wav > "$2"; }; shift; done`)
	sidplay := fakeTool(t, tools, "sidplayfp", `for a in "$@"; do case "$a" in -w*) echo wav > "${a#-w}";; esac; done`)
	lame := fakeTool(t, tools, "lame", `for a in "$@"; do last="$a"; done; cp "`+fixture+`" "$last"`)
	r := newRadio(dir)
	r.tools = radioTools{openmpt: openmpt, sidplay: sidplay, lame: lame}

	xm := append([]byte("Extended Module: Space Dust Remix    \x1aFastTracker v2.00   "), make([]byte, 300)...)
	tr, err := r.upload(0, xm, "spacedust.xm")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Title != "Space Dust Remix" || tr.Ms <= 0 {
		t.Errorf("the module's track: %+v", tr)
	}
	args, _ := os.ReadFile(openmpt + ".args")
	for _, want := range []string{"--batch", "--samplerate 44100", "--end-time 1200", "-o "} {
		if !strings.Contains(string(args), want) {
			t.Errorf("openmpt123 without %q: %s", want, args)
		}
	}
	src := filepath.Join(dir, "radio", "src", strings.TrimSuffix(tr.File, ".mp3")+".xm")
	if b, err := os.ReadFile(src); err != nil || string(b) != string(xm) {
		t.Errorf("the original not kept: %v", err)
	}
	if tr2, err := r.upload(0, xm, "again.xm"); err != nil || tr2.File != tr.File || len(r.Library) != 1 {
		t.Errorf("the same module twice: %v %+v, %d songs", err, tr2, len(r.Library))
	}

	sid := tinyPSID("Commando", "Rob Hubbard")
	ts, err := r.upload(0, sid, "commando.sid")
	if err != nil {
		t.Fatal(err)
	}
	if ts.Title != "Commando" || ts.Artist != "Rob Hubbard" {
		t.Errorf("the SID's track: %+v", ts)
	}
	sargs, _ := os.ReadFile(sidplay + ".args")
	if !strings.Contains(string(sargs), "-t3:00") || !strings.Contains(string(sargs), "-w") {
		t.Errorf("sidplayfp called with: %s", sargs)
	}

	if err := r.libraryDelete(tr.File); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); err == nil {
		t.Error("the original stayed after the song was deleted")
	}

	// what the page says and takes
	if have, missing := r.tools.formats(); !strings.Contains(have, "MOD") || !strings.Contains(have, "SID") || !strings.Contains(missing, "ffmpeg") {
		t.Errorf("formats: %q / %q", have, missing)
	}
	if a := r.tools.accept(); !strings.Contains(a, ".xm") || !strings.Contains(a, ".sid") || strings.Contains(a, ".flac") {
		t.Errorf("accept: %q", a)
	}

	// no programs; not a song at all
	r.tools = radioTools{}
	if _, err := r.upload(0, xm, "x.xm"); err == nil || !strings.Contains(err.Error(), "openmpt123") {
		t.Errorf("a module without openmpt123: %v", err)
	}
	if _, err := r.upload(0, []byte("hello"), "notes.txt"); err == nil || !strings.Contains(err.Error(), "not an MP3") {
		t.Errorf("a text file: %v", err)
	}
	if a := r.tools.accept(); a != ".mp3,audio/mpeg" {
		t.Errorf("accept with no programs: %q", a)
	}

	// a program that fails says what it said; one that takes too long is stopped
	r.tools = radioTools{openmpt: fakeTool(t, tools, "bad", `echo "loading..." >&2; echo "Bad module header" >&2; exit 1`), lame: lame}
	// (an XM libxmp does not read: a module it reads plays as it is, bsx_radio_modules.go)
	if _, err := r.upload(0, xm, "bad.xm"); err == nil || !strings.Contains(err.Error(), "Bad module header") {
		t.Errorf("a failing program: %v", err)
	}
	old := radioConvertTime
	radioConvertTime = 300 * time.Millisecond
	defer func() { radioConvertTime = old }()
	r.tools = radioTools{openmpt: fakeTool(t, tools, "slow", `sleep 30`), lame: lame}
	start := time.Now() // (stopped long before its 30 s; what it started is waited for 2 s at most)
	if _, err := r.upload(0, xm, "slow.xm"); err == nil || !strings.Contains(err.Error(), "took more than") || time.Since(start) > 10*time.Second {
		t.Errorf("a slow program: %v after %v", err, time.Since(start))
	}
}

// The names in the files' headers.
func TestModuleTitles(t *testing.T) {
	s3m := make([]byte, 96)
	copy(s3m, "Second Reality")
	copy(s3m[44:], "SCRM")
	it := append([]byte("IMPM"), []byte("Unreal ][\x00junk")...)
	it = append(it, make([]byte, 40)...)
	for _, c := range []struct {
		b    []byte
		ext  string
		want string
	}{
		{tinyMOD("  enigma \x01 "), ".mod", "enigma"},
		{s3m, ".s3m", "Second Reality"},
		{it, ".it", "Unreal ]["},
		{it, ".mptm", "Unreal ]["},
		{[]byte("not a module"), ".xm", ""},
		{[]byte("short"), ".mod", ""},
	} {
		if got := moduleTitle(c.b, c.ext); got != c.want {
			t.Errorf("%s: %q, want %q", c.ext, got, c.want)
		}
	}
	if ti, ar := sidTitle(tinyPSID("Lightforce", "Rob\xe9 Hubbard")); ti != "Lightforce" || ar != "Robé Hubbard" {
		t.Errorf("sid: %q %q", ti, ar)
	}
	if ti, _ := sidTitle([]byte("PSID")); ti != "" {
		t.Errorf("a short sid: %q", ti)
	}
}

// With the real programs (the image with openmpt123, sidplayfp and lame):
// a ProTracker module becomes 7.7 s of MP3, a SID its set length.
func TestRadioConvertReal(t *testing.T) {
	tools := findRadioTools()
	if tools.openmpt == "" || tools.sidplay == "" || !tools.encoder() {
		t.Skip("openmpt123, sidplayfp and lame are not on this computer")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no shell")
	}
	mp3, title, _, err := tools.convert(tinyMOD("tiny tune"), "tiny.mod")
	if err != nil {
		t.Fatal(err)
	}
	x, err := mp3Scan(mp3)
	if err != nil || title != "tiny tune" {
		t.Fatalf("the module's MP3: %v %q", err, title)
	}
	if ms := x.ms(); ms < 7000 || ms > 8500 {
		t.Errorf("the module's MP3 is %d ms, not about 7680", ms)
	}
	old := radioSIDLength
	radioSIDLength = "0:10" // (sidplayfp rounds short lengths up: 0:03 gives 4 s, 0:10 gives 10 s)
	defer func() { radioSIDLength = old }()
	mp3, title, artist, err := tools.convert(tinyPSID("Silence", "Nobody"), "quiet.sid")
	if err != nil {
		t.Fatal(err)
	}
	x, err = mp3Scan(mp3)
	if err != nil {
		t.Fatalf("the SID's MP3: %v", err)
	}
	if ms := x.ms(); ms < 9500 || ms > 10800 || title != "Silence" || artist != "Nobody" {
		t.Errorf("the SID's MP3: %d ms %q %q", ms, title, artist)
	}
}

// tinySPC: an SPC file's header with an ID666 tag in the text form (the
// rest of a real SPC, the sound chip's RAM, is not read here).
func tinySPC(song, game, artist, secs, fade string) []byte {
	b := make([]byte, 0x100+0x10000)
	copy(b, "SNES-SPC700 Sound File Data v0.30")
	b[0x21], b[0x22], b[0x23], b[0x24] = 0x1A, 0x1A, 0x1A, 30
	copy(b[0x2E:], song)
	copy(b[0x4E:], game)
	copy(b[0xA9:], secs)
	copy(b[0xAC:], fade)
	copy(b[0xB1:], artist)
	return b
}

// Game music through ffmpeg with libgme: an SPC's names and length (its
// seconds and fade) from its tag, ffmpeg asked for that long; NSF's and GBS's
// names; an SPC without a length plays radioGameLength; without libgme the
// page neither offers nor takes them.
func TestRadioGameMusic(t *testing.T) {
	dir := t.TempDir()
	tools := t.TempDir()
	mp3, _ := os.ReadFile("testdata/radio_a.mp3")
	fixture := filepath.Join(tools, "fixture.mp3")
	os.WriteFile(fixture, mp3, 0o644)
	ffmpeg := fakeTool(t, tools, "ffmpeg", `for a in "$@"; do last="$a"; done; cp "`+fixture+`" "$last"`)
	r := newRadio(dir)
	r.tools = radioTools{ffmpeg: ffmpeg, gme: true}

	tr, err := r.upload(0, tinySPC("Wind Scene", "Chrono Trigger", "Yasunori Mitsuda", "120", "5000"), "wind.spc")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Title != "Wind Scene" || tr.Artist != "Yasunori Mitsuda (Chrono Trigger)" {
		t.Errorf("the SPC's track: %+v", tr)
	}
	args, _ := os.ReadFile(ffmpeg + ".args")
	if !strings.Contains(string(args), "-t 125 ") || !strings.Contains(string(args), "libmp3lame") {
		t.Errorf("ffmpeg called with: %s", args)
	}
	if _, err := r.upload(0, tinySPC("", "Super Metroid", "", "", ""), "brinstar.spc"); err != nil {
		t.Fatal(err)
	}
	args, _ = os.ReadFile(ffmpeg + ".args")
	if !strings.Contains(string(args), fmt.Sprintf("-t %d ", radioGameLength)) {
		t.Errorf("an SPC without a length: %s", args)
	}
	if r.Library[1].Title != "Super Metroid" {
		t.Errorf("an SPC without a song name: %+v", r.Library[1])
	}

	nsf := make([]byte, 0x80)
	copy(nsf, "NESM\x1a")
	copy(nsf[0x0E:], "Mega Man 2")
	copy(nsf[0x2E:], "Takashi Tateishi")
	if ti, ar, _ := gameTags(nsf, ".nsf"); ti != "Mega Man 2" || ar != "Takashi Tateishi" {
		t.Errorf("nsf: %q %q", ti, ar)
	}
	gbs := make([]byte, 0x70)
	copy(gbs, "GBS\x01")
	copy(gbs[0x10:], "Tetris")
	copy(gbs[0x30:], "Hirokazu Tanaka")
	if ti, ar, _ := gameTags(gbs, ".gbs"); ti != "Tetris" || ar != "Hirokazu Tanaka" {
		t.Errorf("gbs: %q %q", ti, ar)
	}
	if ti, _, s := gameTags([]byte("not an spc"), ".spc"); ti != "" || s != 0 {
		t.Errorf("not an SPC: %q %d", ti, s)
	}

	have, _ := r.tools.formats()
	if !strings.Contains(have, "SNES (SPC)") || !strings.Contains(r.tools.accept(), ".spc") || !strings.Contains(r.tools.accept(), ".nsf") {
		t.Errorf("with libgme: %q / %q", have, r.tools.accept())
	}
	r.tools.gme = false
	if _, missing := r.tools.formats(); !strings.Contains(missing, "libgme") || strings.Contains(r.tools.accept(), ".spc") {
		t.Errorf("without libgme: %q / %q", missing, r.tools.accept())
	}
	if _, err := r.upload(0, tinySPC("x", "y", "z", "60", "0"), "x.spc"); err == nil || !strings.Contains(err.Error(), "libgme") {
		t.Errorf("an SPC without libgme: %v", err)
	}
}
