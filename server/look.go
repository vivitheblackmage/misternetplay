package main

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The pages' look (SPEC.md 16.5, the pages' look): the server's own heading font
// (np_display.ttf, "Netplay Display", drawn for this server) and no logo, or
// the owner's: <data_dir>/look/logo.<png|jpg|gif|webp> and
// look/heading.<ttf|otf|woff|woff2>, put there by hand or from the admin
// page's Look. Both pages (the status page and the admin page) take them from
// /look/logo and /look/heading: public, as the pages show them, cached by
// their version (?v=, the file's time and size).

const (
	lookLogoMax = 512 << 10 // a logo at most
	lookFontMax = 2 << 20   // a font at most
)

// lookDefaultFont: the server's own heading font (look_font.go embeds it).
var lookDefaultFont []byte

var lookLogoTypes = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}
var lookFontExts = map[string]string{".ttf": "font/ttf", ".otf": "font/otf", ".woff": "font/woff", ".woff2": "font/woff2"}

type look struct{ dir string } // <data_dir>/look

// siteLook: this server's (main sets it from data_dir).
var siteLook look

// lookFile: the file of a kind ("logo" or "heading") in the folder, its type
// and its version ("" when there is none).
func (l look) file(kind string) (path, ctype, ver string) {
	if l.dir == "" {
		return "", "", ""
	}
	exts := []string{".png", ".jpg", ".jpeg", ".gif", ".webp"}
	if kind == "heading" {
		exts = []string{".ttf", ".otf", ".woff", ".woff2"}
	}
	for _, e := range exts {
		p := filepath.Join(l.dir, kind+e)
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			continue
		}
		if kind == "heading" {
			ctype = lookFontExts[e]
		} else {
			ctype = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}[e]
		}
		return p, ctype, strconv.FormatInt(st.ModTime().Unix(), 36) + strconv.FormatInt(st.Size(), 36)
	}
	return "", "", ""
}

// lookState: what the pages use: the logo's address ("" none) and the
// heading font's, and whether the font is the owner's.
type lookState struct {
	Logo, Font string
	OwnFont    bool
}

func (l look) state() lookState {
	s := lookState{}
	if _, _, v := l.file("logo"); v != "" {
		s.Logo = "/look/logo?v=" + v
	}
	if _, _, v := l.file("heading"); v != "" {
		s.Font, s.OwnFont = "/look/heading?v="+v, true
	} else if len(lookDefaultFont) > 0 {
		s.Font = "/look/heading?v=np" + strconv.FormatUint(uint64(crc32.ChecksumIEEE(lookDefaultFont)), 36) // (a new font: a new address)
	}
	return s
}

// serve: GET /look/logo and /look/heading.
func (l look) serve(w http.ResponseWriter, q *http.Request) {
	kind := strings.TrimPrefix(q.URL.Path, "/look/")
	if kind != "logo" && kind != "heading" {
		http.NotFound(w, q)
		return
	}
	var data []byte
	path, ctype, _ := l.file(kind)
	if path != "" {
		data, _ = os.ReadFile(path)
	}
	if len(data) == 0 && kind == "heading" && len(lookDefaultFont) > 0 {
		data, ctype = lookDefaultFont, "font/ttf"
	}
	if len(data) == 0 {
		http.NotFound(w, q)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "max-age=31536000, immutable") // (the address changes with the file)
	w.Write(data)
}

// lookKind: what an uploaded file is ("logo" or "heading") and its file
// name's ending, by its first bytes (never by its name).
func lookKind(data []byte) (kind, ext string, err error) {
	switch {
	case len(data) < 12:
		return "", "", errors.New("That file is empty.")
	case bytes.HasPrefix(data, []byte{0, 1, 0, 0}) || bytes.HasPrefix(data, []byte("true")):
		kind, ext = "heading", ".ttf"
	case bytes.HasPrefix(data, []byte("OTTO")):
		kind, ext = "heading", ".otf"
	case bytes.HasPrefix(data, []byte("wOFF")):
		kind, ext = "heading", ".woff"
	case bytes.HasPrefix(data, []byte("wOF2")):
		kind, ext = "heading", ".woff2"
	default:
		ct := http.DetectContentType(data)
		if e, ok := lookLogoTypes[ct]; ok {
			kind, ext = "logo", e
		} else {
			return "", "", errors.New("A logo is a PNG, JPEG, GIF or WebP picture; a font a TTF, OTF, WOFF or WOFF2 file.")
		}
	}
	if kind == "logo" && len(data) > lookLogoMax {
		return "", "", fmt.Errorf("A logo is at most %d KB.", lookLogoMax>>10)
	}
	if kind == "heading" && len(data) > lookFontMax {
		return "", "", fmt.Errorf("A font is at most %d MB.", lookFontMax>>20)
	}
	return kind, ext, nil
}

// put: an uploaded logo or font in place of the one before (want: what the
// form's field was for; the bytes must be that).
func (l look) put(want string, data []byte) error {
	kind, ext, err := lookKind(data)
	if err != nil {
		return err
	}
	if kind != want {
		if want == "logo" {
			return errors.New("That is a font, not a picture: give it as the heading font.")
		}
		return errors.New("That is a picture, not a font: give it as the logo.")
	}
	if err := os.MkdirAll(l.dir, dirPerm); err != nil {
		return err
	}
	l.remove(kind)
	return writeAtomic(filepath.Join(l.dir, kind+ext), data, 0o644)
}

// remove: the owner's logo or font gone (the font: the server's own again).
func (l look) remove(kind string) {
	for {
		p, _, _ := l.file(kind)
		if p == "" {
			return
		}
		if os.Remove(p) != nil {
			return
		}
	}
}

// adminLook: the admin's folder for the look (none without a data folder).
func (a *admin) adminLook() look {
	if a.data == "" {
		return look{}
	}
	return look{dir: filepath.Join(a.data, "look")}
}

// postLook: POST /admin/look (the files "logo" and "heading") and
// /admin/look/remove (what=logo or heading).
func (a *admin) postLook(q *http.Request, path string) (string, error) {
	l := a.adminLook()
	if l.dir == "" {
		return "", errors.New("This server has no data folder for it.")
	}
	name := map[string]string{"logo": "logo", "heading": "heading font"}
	if path == "/look/remove" {
		kind := q.FormValue("what")
		if name[kind] == "" {
			return "", errors.New("Nothing to remove.")
		}
		l.remove(kind)
		a.audit(q, "removed the look's "+name[kind])
		if kind == "logo" {
			return "The logo is gone from the pages.", nil
		}
		return "The headings use the server's own font again.", nil
	}
	var done []string
	for _, kind := range []string{"logo", "heading"} {
		if q.MultipartForm == nil || len(q.MultipartForm.File[kind]) == 0 {
			continue
		}
		files, err := formFiles(q, kind)
		if err != nil {
			return "", err
		}
		if err := l.put(kind, files[0].data); err != nil {
			return "", err
		}
		a.audit(q, "set the look's "+name[kind]+" ("+files[0].name+")")
		done = append(done, "the "+name[kind])
	}
	if len(done) == 0 {
		return "", errors.New("No file picked.")
	}
	return "The pages use " + strings.Join(done, " and ") + " now.", nil
}
