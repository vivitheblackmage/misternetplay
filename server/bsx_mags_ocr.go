package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/image/draw"
)

// A mark's text read out of its page (SPEC.md 16.9): Tesseract, the program,
// on the server (found as the radio finds its programs: on the PATH or next
// to the server's own), on the mark's region of the scanned page, made about
// 300 DPI and grey; its lines joined into paragraphs. The owner corrects the
// text after; the reader shows it with Y.

const (
	ocrTime   = 2 * time.Minute // a Pi 3 B on a whole page
	ocrPageW  = 3000            // the page's width the region is read at (about 300 DPI)
	ocrMaxPix = 40 << 20        // the region's pixels at most
)

// findTool: a program on the PATH or next to the server's program, "" when
// there is none.
func findTool(names ...string) string {
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
		for _, n := range []string{name, name + ".exe"} {
			p := filepath.Join(exeDir(), n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

var ocrLangCache struct {
	sync.Mutex
	at    time.Time
	exe   string
	langs []string
}

// ocrTools: Tesseract's path and its languages (eng first; osd and equ left
// out), looked for again after a minute (one installed while the server runs).
func ocrTools() (string, []string) {
	c := &ocrLangCache
	c.Lock()
	defer c.Unlock()
	if time.Since(c.at) < time.Minute {
		return c.exe, c.langs
	}
	c.at, c.exe, c.langs = time.Now(), findTool("tesseract"), nil
	if c.exe == "" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	out, err := exec.CommandContext(ctx, c.exe, "--list-langs").CombinedOutput()
	cancel()
	if err != nil {
		c.exe = ""
		return "", nil
	}
	for i, l := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(l)
		if i == 0 && strings.Contains(l, " ") || l == "" || l == "osd" || l == "equ" || strings.ContainsAny(l, " /\\:") {
			continue
		}
		c.langs = append(c.langs, l)
	}
	sort.SliceStable(c.langs, func(i, j int) bool { return c.langs[i] == "eng" && c.langs[j] != "eng" })
	return c.exe, c.langs
}

// ocrHelp: what to install for it.
const ocrHelp = "Reading a mark's text needs Tesseract on the server: on a Raspberry Pi or Debian sudo apt install tesseract-ocr (and tesseract-ocr-swe for Swedish, tesseract-ocr-deu for German); on Windows tesseract.exe on the PATH or in the server's folder."

// ocr: the text in mark's region of its page, read in lang (one of
// ocrTools'), saved on the mark in place of what it had.
func (s *magStore) ocr(id, mark, lang string) (int, error) {
	exe, langs := ocrTools()
	if exe == "" {
		return 0, errors.New(ocrHelp)
	}
	ok := false
	for _, l := range langs {
		ok = ok || l == lang
	}
	if !ok {
		return 0, errors.New("Tesseract on the server does not have that language.")
	}
	m, found := s.get(id)
	if !found {
		return 0, errors.New("No such magazine.")
	}
	var mk *magMark
	for i := range m.Marks {
		if m.Marks[i].ID == mark {
			mk = &m.Marks[i]
		}
	}
	if mk == nil {
		return 0, errors.New("That mark is gone.")
	}
	raw, err := os.ReadFile(s.pagePath(id, mk.Page))
	if err != nil {
		return 0, errors.New("The page's picture is gone.")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return 0, fmt.Errorf("The page's picture: %v", err)
	}
	pic, err := ocrRegion(src, mk)
	if err != nil {
		return 0, err
	}
	tmp, err := os.CreateTemp("", "np-ocr-*.png")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	err = png.Encode(tmp, pic)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), ocrTime)
	defer cancel()
	var out, errb bytes.Buffer
	cmd := exec.CommandContext(ctx, exe, tmp.Name(), "stdout", "-l", lang, "--psm", "3")
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return 0, errors.New("Tesseract took too long: mark a smaller region.")
		}
		last := strings.TrimSpace(errb.String())
		if i := strings.LastIndex(last, "\n"); i >= 0 {
			last = last[i+1:]
		}
		return 0, fmt.Errorf("Tesseract failed: %s", clip(last, 200))
	}
	text := ocrClean(out.String())
	if text == "" {
		return 0, errors.New("Tesseract found no text there.")
	}
	if r := []rune(text); len(r) > magTextMax {
		text = string(r[:magTextMax])
	}
	mk.Text = text
	if _, err := s.setMark(id, *mk); err != nil {
		return 0, err
	}
	return len([]rune(text)), nil
}

// ocrRegion: mk's region of the page, scaled to the page's width of about
// ocrPageW (not smaller, at most 4 times), grey.
func ocrRegion(src image.Image, mk *magMark) (image.Image, error) {
	b := src.Bounds()
	r := image.Rect(b.Min.X+int(mk.X*float64(b.Dx())), b.Min.Y+int(mk.Y*float64(b.Dy())),
		b.Min.X+int((mk.X+mk.W)*float64(b.Dx())+0.999), b.Min.Y+int((mk.Y+mk.H)*float64(b.Dy())+0.999)).Intersect(b)
	if r.Dx() < 8 || r.Dy() < 8 {
		return nil, errors.New("The mark is too small to read.")
	}
	k := min(4.0, max(1.0, float64(ocrPageW)/float64(b.Dx())))
	w, h := int(float64(r.Dx())*k), int(float64(r.Dy())*k)
	if w*h > ocrMaxPix {
		return nil, errors.New("The mark is too large to read at once: mark a part of the page.")
	}
	dst := image.NewGray(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, r, draw.Src, nil)
	return dst, nil
}

// ocrClean: Tesseract's text as paragraphs: the lines of one joined (a word
// broken with "-" whole again), a blank line between paragraphs, spaces
// single.
func ocrClean(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n", "­", "").Replace(s)
	var paras []string
	var cur strings.Builder
	flush := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			paras = append(paras, t)
		}
		cur.Reset()
	}
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			flush()
			continue
		}
		t := cur.String()
		switch {
		case t == "":
		case strings.HasSuffix(t, "-") && len(t) > 1 && unicode.IsLetter(rune(t[len(t)-2])) && startsLower(line):
			// "exam-" + "ple": one word again
			cur.Reset()
			cur.WriteString(t[:len(t)-1])
		default:
			cur.WriteByte(' ')
		}
		cur.WriteString(line)
	}
	flush()
	return strings.Join(paras, "\n\n")
}

func startsLower(s string) bool {
	for _, r := range s {
		return unicode.IsLower(r)
	}
	return false
}
