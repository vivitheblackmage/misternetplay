package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Songs in other formats for the radio (ROADMAP 6K I8,
// research/satellaview-video-och-ljud.md). The server makes an MP3 of each
// once, when the admin adds it, with programs it finds on the computer; the
// MiSTers get the MP3 as before. Modules and WAV need none: without
// openmpt123 or lame the server's built-in converter does them (libopenmpt
// and LAME in radio_conv.wasm, bsx_radio_builtin.go). The tools:
//
//	mod, xm, s3m, it, mptm and the other module formats: openmpt123 (libopenmpt)
//	sid (C64): sidplayfp; the file has no length, so radioSIDLength of its
//	  default tune
//	ogg, flac, m4a, opus, aac: ffmpeg
//	game music, ffmpeg built with libgme (Game Music Emu): SNES (spc), NES
//	  (nsf, nsfe), Game Boy (gbs), Sega (vgm, vgz, gym), PC Engine (hes),
//	  MSX (kss), Spectrum/CPC (ay), Atari (sap); the length from an SPC's
//	  ID666 tag (its seconds and fade), else radioGameLength; a file of
//	  several tunes gives its first
//	the MP3 of a WAV: lame, or ffmpeg without it (wav itself needs only that)
//
// They are looked for on the PATH and next to the server's own program (on
// Windows: openmpt123.exe, sidplayfp.exe, lame.exe in its folder). The admin
// page says which formats this server takes. The original file is kept next
// to its MP3 (radio/src/<the MP3's name without .mp3><ext>), for the music
// player's data later (the notes of a module). Only the admin adds songs
// (this computer and the home network); each tool runs without a shell, on
// files with names the server made, in a folder of its own, for at most
// radioConvertTime.

var (
	radioConvertTime = 3 * time.Minute
	radioSIDLength   = "3:00"
	radioModuleMax   = 20 * 60 // seconds of a module at most (one that never ends)
	radioGameLength  = 180     // seconds of game music without a length in its file
)

// radioGameExt: game music ffmpeg reads with libgme.
var radioGameExt = map[string]bool{
	".spc": true, ".nsf": true, ".nsfe": true, ".gbs": true, ".vgm": true, ".vgz": true, ".gym": true,
	".hes": true, ".kss": true, ".ay": true, ".sap": true,
}

// radioModuleExt: what openmpt123 plays.
var radioModuleExt = map[string]bool{
	".mod": true, ".xm": true, ".s3m": true, ".it": true, ".mptm": true, ".669": true, ".amf": true,
	".ams": true, ".dbm": true, ".dmf": true, ".dsm": true, ".far": true, ".imf": true, ".mdl": true,
	".med": true, ".mo3": true, ".mt2": true, ".mtm": true, ".okt": true, ".plm": true, ".psm": true,
	".ptm": true, ".stm": true, ".ult": true, ".umx": true,
}

// radioFFmpegExt: what ffmpeg makes MP3 of directly.
var radioFFmpegExt = map[string]bool{".ogg": true, ".oga": true, ".flac": true, ".m4a": true, ".opus": true, ".aac": true}

type radioTools struct {
	openmpt, sidplay, lame, ffmpeg string // the programs' paths, "" when there is none
	gme                            bool   // ffmpeg reads game music (built with libgme)
	builtin                        bool   // the built-in converter (bsx_radio_builtin.go): modules and WAV
}

// findRadioTools: the programs on the PATH or next to the server's program.
func findRadioTools() radioTools {
	look := func(name string) string {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
		for _, n := range []string{name, name + ".exe"} {
			p := filepath.Join(exeDir(), n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
		return ""
	}
	t := radioTools{openmpt: look("openmpt123"), sidplay: look("sidplayfp"), lame: look("lame"), ffmpeg: look("ffmpeg"), builtin: true}
	if t.ffmpeg != "" {
		// does this ffmpeg read game music? (its demuxers list libgme)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		out, err := exec.CommandContext(ctx, t.ffmpeg, "-hide_banner", "-demuxers").Output()
		cancel()
		t.gme = err == nil && bytes.Contains(out, []byte("libgme"))
	}
	return t
}

// encoder: an MP3 can be made of a WAV.
func (t radioTools) encoder() bool { return t.lame != "" || t.ffmpeg != "" }

// takes: the server can make an MP3 of a file with this extension.
func (t radioTools) takes(ext string) bool {
	ext = strings.ToLower(ext)
	switch {
	case ext == ".mp3":
		return true
	case radioModuleExt[ext]:
		return t.openmpt != "" && t.encoder() || t.builtin
	case ext == ".sid":
		return t.sidplay != "" && t.encoder()
	case ext == ".wav":
		return t.encoder() || t.builtin
	case radioFFmpegExt[ext]:
		return t.ffmpeg != ""
	case radioGameExt[ext]:
		return t.ffmpeg != "" && t.gme
	}
	return false
}

// formats: what the server takes besides MP3, for the admin page
// ("MOD, XM, S3M, IT and other modules, SID, WAV"), and what is missing for
// the rest.
func (t radioTools) formats() (have, missing string) {
	var h, m []string
	if t.takes(".mod") {
		h = append(h, "MOD, XM, S3M, IT and other modules")
	} else {
		m = append(m, "modules: openmpt123")
	}
	if t.sidplay != "" && t.encoder() {
		h = append(h, "SID")
	} else {
		m = append(m, "SID: sidplayfp")
	}
	if t.ffmpeg != "" {
		h = append(h, "OGG, FLAC, M4A, OPUS")
	} else {
		m = append(m, "OGG, FLAC: ffmpeg")
	}
	if t.ffmpeg != "" && t.gme {
		h = append(h, "SNES (SPC), NES (NSF), Game Boy (GBS), Sega (VGM) and other game music")
	} else {
		m = append(m, "SNES, NES and Game Boy music: ffmpeg built with libgme")
	}
	if t.takes(".wav") {
		h = append(h, "WAV")
	} else {
		m = append(m, "an MP3 encoder: lame")
	}
	return strings.Join(h, ", "), strings.Join(m, "; ")
}

// external: the computer's own programs make this one (faster than the
// built-in converter, which does it otherwise).
func (t radioTools) external(ext string) bool {
	switch {
	case radioModuleExt[ext]:
		return t.openmpt != "" && t.encoder()
	case ext == ".wav":
		return t.encoder()
	}
	return true
}

// slow: what the admin page says when the built-in converter is slow here
// (32-bit ARM interprets it) and the programs that would be fast are missing.
func (t radioTools) slow() string {
	if !t.builtin || radioWasmFast() || t.external(".mod") {
		return ""
	}
	return "This computer (32-bit ARM) makes MP3s of modules slowly by itself, minutes for each song: with openmpt123 and lame installed it is fast."
}

// radioConvertTimeFor: how long one file may take: the built-in converter
// interpreted (32-bit ARM) gets ten times as long.
func radioConvertTimeFor(builtin bool) time.Duration {
	if builtin && !radioWasmFast() {
		return 10 * radioConvertTime
	}
	return radioConvertTime
}

// accept: the file input's accept list.
func (t radioTools) accept() string {
	exts := []string{".mp3"}
	add := func(m map[string]bool) {
		var e []string
		for k := range m {
			e = append(e, k)
		}
		sort.Strings(e)
		exts = append(exts, e...)
	}
	if t.takes(".mod") {
		add(radioModuleExt)
	}
	if t.takes(".sid") {
		exts = append(exts, ".sid")
	}
	if t.takes(".wav") {
		exts = append(exts, ".wav")
	}
	if t.ffmpeg != "" {
		add(radioFFmpegExt)
	}
	if t.ffmpeg != "" && t.gme {
		add(radioGameExt)
	}
	return strings.Join(exts, ",") + ",audio/mpeg"
}

// convert: an MP3 of a song in another format, and the title and artist its
// file has (a module's name, a SID's name and author).
func (t radioTools) convert(data []byte, name string) (mp3 []byte, title, artist string, err error) {
	return t.convertP(data, name, nil)
}

// convertP: convert, telling progress the seconds made so far (the built-in
// converter only; nil: nothing told).
func (t radioTools) convertP(data []byte, name string, progress func(sec float64)) (mp3 []byte, title, artist string, err error) {
	ext := strings.ToLower(filepath.Ext(name))
	if !t.takes(ext) {
		have, missing := t.formats()
		if radioModuleExt[ext] || ext == ".sid" || ext == ".wav" || radioFFmpegExt[ext] || radioGameExt[ext] {
			return nil, "", "", fmt.Errorf("this server has no program for %s files (missing: %s)", strings.ToUpper(ext[1:]), missing)
		}
		if have == "" {
			return nil, "", "", errors.New("not an MP3 file")
		}
		return nil, "", "", fmt.Errorf("not an MP3 file, nor one of %s", have)
	}
	if !t.external(ext) {
		ctx, cancel := context.WithTimeout(context.Background(), radioConvertTimeFor(true))
		defer cancel()
		if radioModuleExt[ext] {
			mp3, err = radioWasmModule(ctx, data, radioModuleMax, progress)
			return mp3, moduleTitle(data, ext), "", err
		}
		mp3, err = radioWasmWAV(ctx, data, progress)
		return mp3, "", "", err
	}
	tmp, err := os.MkdirTemp("", "netplay-radio-")
	if err != nil {
		return nil, "", "", err
	}
	defer os.RemoveAll(tmp)
	in := filepath.Join(tmp, "in"+ext)
	wav := filepath.Join(tmp, "out.wav")
	out := filepath.Join(tmp, "out.mp3")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, "", "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), radioConvertTime)
	defer cancel()
	switch {
	case radioModuleExt[ext]:
		title = moduleTitle(data, ext)
		if err := runTool(ctx, t.openmpt, "--batch", "--quiet", "--force", "--samplerate", "44100", "--channels", "2",
			"--end-time", fmt.Sprint(radioModuleMax), "-o", wav, in); err != nil {
			return nil, "", "", err
		}
	case ext == ".sid":
		title, artist = sidTitle(data)
		if err := runTool(ctx, t.sidplay, "-q", "-f44100", "-t"+radioSIDLength, "-w"+wav, in); err != nil {
			return nil, "", "", err
		}
	case ext == ".wav":
		wav = in
	case radioFFmpegExt[ext]:
		if err := runTool(ctx, t.ffmpeg, "-nostdin", "-y", "-loglevel", "error", "-i", in, "-vn", "-ar", "44100",
			"-c:a", "libmp3lame", "-b:a", "128k", out); err != nil {
			return nil, "", "", err
		}
	case radioGameExt[ext]:
		var secs int
		title, artist, secs = gameTags(data, ext)
		if secs <= 0 || secs > radioModuleMax {
			secs = radioGameLength
		}
		if err := runTool(ctx, t.ffmpeg, "-nostdin", "-y", "-loglevel", "error", "-i", in, "-t", fmt.Sprint(secs),
			"-vn", "-ar", "44100", "-ac", "2", "-c:a", "libmp3lame", "-b:a", "128k", out); err != nil {
			return nil, "", "", err
		}
	}
	if !radioFFmpegExt[ext] && !radioGameExt[ext] {
		if t.lame != "" {
			err = runTool(ctx, t.lame, "--quiet", "--cbr", "-b", "128", wav, out)
		} else {
			err = runTool(ctx, t.ffmpeg, "-nostdin", "-y", "-loglevel", "error", "-i", wav, "-ar", "44100",
				"-c:a", "libmp3lame", "-b:a", "128k", out)
		}
		if err != nil {
			return nil, "", "", err
		}
	}
	mp3, err = os.ReadFile(out)
	if err != nil {
		return nil, "", "", errors.New("the program made no MP3")
	}
	if len(mp3) > radioFileMax {
		return nil, "", "", fmt.Errorf("its MP3 is larger than %d MB", radioFileMax>>20)
	}
	return mp3, title, artist, nil
}

// runTool: a program with its arguments (no shell), its last words when it
// fails.
func runTool(ctx context.Context, prog string, args ...string) error {
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.WaitDelay = 2 * time.Second // (killed: stop waiting for what it started, holding its output)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("%s took more than %v", filepath.Base(prog), radioConvertTime)
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
			msg = strings.TrimSpace(msg[i+1:])
		}
		if r := []rune(msg); len(r) > 160 {
			msg = string(r[:160])
		}
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s could not read it: %s", strings.TrimSuffix(filepath.Base(prog), ".exe"), msg)
	}
	return nil
}

// moduleTitle: the song's name in a module's header (MOD, XM, S3M, IT/MPTM),
// "" when it has none or the format is another.
func moduleTitle(b []byte, ext string) string {
	field := func(off, n int) string {
		if len(b) < off+n {
			return ""
		}
		return cleanTitle(b[off : off+n])
	}
	switch ext {
	case ".mod":
		return field(0, 20)
	case ".xm":
		if bytes.HasPrefix(b, []byte("Extended Module: ")) {
			return field(17, 20)
		}
	case ".s3m":
		if len(b) >= 48 && string(b[44:48]) == "SCRM" {
			return field(0, 28)
		}
	case ".it", ".mptm":
		if bytes.HasPrefix(b, []byte("IMPM")) {
			return field(4, 26)
		}
	}
	return ""
}

// sidTitle: a PSID or RSID file's name and author (32 bytes each at
// $16 and $36).
func sidTitle(b []byte) (title, artist string) {
	if len(b) < 0x76 || (!bytes.HasPrefix(b, []byte("PSID")) && !bytes.HasPrefix(b, []byte("RSID"))) {
		return "", ""
	}
	if v := binary.BigEndian.Uint16(b[4:6]); v < 1 || v > 4 {
		return "", ""
	}
	return cleanTitle(b[0x16:0x36]), cleanTitle(b[0x36:0x56])
}

// gameTags: a game music file's title and artist, and how long to play it
// (seconds, 0 unknown): an SPC's ID666 tag (song, game, artist; its seconds
// and fade, in the text form), NSF's and GBS's header (title, author).
func gameTags(b []byte, ext string) (title, artist string, secs int) {
	field := func(off, n int) string {
		if len(b) < off+n {
			return ""
		}
		return cleanTitle(b[off : off+n])
	}
	digits := func(off, n int) (int, bool) {
		if len(b) < off+n {
			return 0, false
		}
		v, any := 0, false
		for _, c := range b[off : off+n] {
			switch {
			case c >= '0' && c <= '9':
				v, any = v*10+int(c-'0'), true
			case c == 0 || c == ' ':
			default:
				return 0, false
			}
		}
		return v, any
	}
	switch ext {
	case ".spc":
		if len(b) < 0x100 || !bytes.HasPrefix(b, []byte("SNES-SPC700 Sound File Data")) || b[0x23] != 0x1A {
			return "", "", 0
		}
		song, game, who := field(0x2E, 32), field(0x4E, 32), field(0xB1, 32)
		title, artist = song, who
		if title == "" {
			title = game
		} else if game != "" {
			if artist != "" {
				artist += " (" + game + ")"
			} else {
				artist = game
			}
		}
		if s, ok := digits(0xA9, 3); ok && s > 0 {
			fade, _ := digits(0xAC, 5)
			secs = s + (fade+999)/1000
		}
	case ".nsf":
		if bytes.HasPrefix(b, []byte("NESM\x1a")) {
			title, artist = field(0x0E, 32), field(0x2E, 32)
		}
	case ".gbs":
		if bytes.HasPrefix(b, []byte("GBS")) {
			title, artist = field(0x10, 32), field(0x30, 32)
		}
	}
	return title, artist, secs
}

// cleanTitle: a fixed field of a file as a title: up to the first 0, Latin-1
// as letters, no control characters, the spaces gathered, at most 60.
func cleanTitle(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	var r []rune
	for _, c := range b {
		if c < 0x20 || c == 0x7f || (c >= 0x80 && c < 0xa0) {
			r = append(r, ' ')
			continue
		}
		r = append(r, rune(c)) // Latin-1 is the first 256 code points
	}
	s := strings.Join(strings.Fields(string(r)), " ")
	if s == "<?>" || s == "<?" {
		return ""
	}
	return clip(s, 60)
}
