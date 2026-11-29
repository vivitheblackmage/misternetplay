package main

import (
	"bytes"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/image/draw"
)

// The admin page's Magazines (SPEC.md 16.9): the shelf (upload, the list with
// how far each one is made, title and issue, try again, remove) and the pages
// with their marks (a region drawn on the page with a title, its text typed
// or read out by Tesseract).

const (
	magWebW      = 1200 // the page's picture for the browser, at most this wide
	magAccept    = ".npmag,.cbr,.cbz,.cb7,.cbt,.rar,.zip,.7z,.tar,.pdf,.jpg,.jpeg,.png,.gif,.webp"
	magUploadCap = magUploadMax + 1<<20 // the request: the file and the form around it
)

type adminMag struct {
	ID, Title, Issue, Source, Added string
	Pages, Ready, Pct               int
	State                           string
	Err                             string
	Busy, Done                      bool
	Marks                           int
}

// what the marks editor's script is given: the magazines made whole
type adminMagJS struct {
	ID    string      `json:"id"`
	Title string      `json:"title"`
	Pages int         `json:"pages"`
	Rev   int         `json:"rev"`
	Marks []adminMark `json:"marks"`
}

type adminMark struct {
	ID    string  `json:"id"`
	Page  int     `json:"page"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Title string  `json:"title"`
	Text  string  `json:"text"`
}

// magState: how far a magazine is, in words, and its share made in percent
// (-1: none to show).
func magState(m magazine, busy string) (string, int) {
	switch {
	case m.Err != "":
		return m.Err, -1
	case m.done():
		return "On the shelf", -1
	case m.Pages == 0 && busy == m.ID:
		return "Unpacking", -1
	case m.Pages == 0:
		return "Waiting", -1
	case busy == m.ID:
		return fmt.Sprintf("Making page %d of %d", min(m.Ready+1, m.Pages), m.Pages), m.Ready * 100 / m.Pages
	}
	return fmt.Sprintf("Waiting (%d of %d made)", m.Ready, m.Pages), m.Ready * 100 / m.Pages
}

// magsView: the section's lists.
func (a *admin) magsView(v *adminView) {
	s := a.bsx.Mags
	s.mu.Lock()
	busy := s.busy
	s.mu.Unlock()
	js := []adminMagJS{}
	v.MagsPct = -1
	for _, m := range s.all() {
		st, pct := magState(m, busy)
		if busy == m.ID {
			v.MagsNow, v.MagsPct = m.Title+": "+st, pct
		}
		v.Mags = append(v.Mags, adminMag{ID: m.ID, Title: m.Title, Issue: m.Issue, Source: m.Source, Added: m.Added.Format("2 Jan 2006"),
			Pages: m.Pages, Ready: m.Ready, Pct: pct, State: st, Err: m.Err, Busy: busy == m.ID, Done: m.done(), Marks: len(m.Marks)})
		if !m.done() {
			continue
		}
		j := adminMagJS{ID: m.ID, Title: m.Title, Pages: m.Pages, Rev: m.Made, Marks: []adminMark{}}
		if m.Issue != "" {
			j.Title += ", " + m.Issue
		}
		for _, k := range m.Marks {
			j.Marks = append(j.Marks, adminMark{k.ID, k.Page, k.X, k.Y, k.W, k.H, k.Title, k.Text})
		}
		js = append(js, j)
		v.MagsReady++
	}
	v.MagsJS = js
	v.MagsBusy = busy != ""
	v.MagsAccept = magAccept
	exe, langs := ocrTools()
	v.MagsOCR, v.MagsLangs, v.MagsOCRHelp = exe != "" && len(langs) > 0, langs, ocrHelp
}

// magUpload: POST /admin/magazines/upload, read as it comes (up to 2 GB a
// file, not the page's 64 MB): the form's token first, then the files (one or
// more: .npmag packages made on a PC, or magazines), each straight to the
// disk.
func (a *admin) magUpload(w http.ResponseWriter, q *http.Request, csrf string) {
	back := func(ok, msg string) {
		http.Redirect(w, q, "/admin?"+url.Values{ok: {msg}}.Encode()+"#magazines", http.StatusSeeOther)
	}
	if !sameOrigin(q) {
		a.audit(q, "refused a form without this page's token")
		http.Error(w, "The form is from another page; reload the admin page.", http.StatusForbidden)
		return
	}
	if !a.feat.BSX || a.bsx.Mags == nil {
		back("err", "Satellaview is off on this server: turn it on under Features.")
		return
	}
	q.Body = http.MaxBytesReader(w, q.Body, magUploadCap)
	mr, err := q.MultipartReader()
	if err != nil {
		back("err", "Not an upload.")
		return
	}
	p, err := mr.NextPart()
	var tok []byte
	if err == nil && p.FormName() == "csrf" {
		tok, _ = io.ReadAll(io.LimitReader(p, 256))
	}
	if subtle.ConstantTimeCompare(tok, []byte(csrf)) != 1 {
		a.audit(q, "refused a form without this page's token")
		http.Error(w, "The form is from another page; reload the admin page.", http.StatusForbidden)
		return
	}
	var titles []string
	var bad error
	for {
		if p, err = mr.NextPart(); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				bad = errors.New("A magazine is at most 2 GB.")
			}
			break
		}
		if p.FormName() != "file" || p.FileName() == "" {
			continue
		}
		id, err := a.bsx.Mags.add(p.FileName(), p)
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				err = errors.New("A magazine is at most 2 GB.")
			}
			bad = fmt.Errorf("%s: %v", filepath.Base(p.FileName()), err)
			break
		}
		m, _ := a.bsx.Mags.get(id)
		a.audit(q, "added the magazine "+m.Title)
		titles = append(titles, m.Title)
	}
	if len(titles) > 0 {
		a.bsx.Hold.changed()
	}
	switch {
	case bad != nil && len(titles) > 0:
		back("err", "Taken in: "+strings.Join(titles, ", ")+". Not the rest: "+bad.Error())
	case bad != nil:
		back("err", bad.Error())
	case len(titles) == 0:
		back("err", "Pick a magazine's file.")
	default:
		back("ok", "Taken in: "+strings.Join(titles, ", ")+". A .npmag goes on the shelf at once; another magazine when its pages are made.")
	}
}

// postMags: the section's other forms.
func (a *admin) postMags(q *http.Request, path string) (string, error) {
	s := a.bsx.Mags
	if s == nil {
		return "", errors.New("Magazines are off on this server.")
	}
	id := q.FormValue("id")
	m, ok := s.get(id)
	if !ok {
		return "", errors.New("No such magazine.")
	}
	num := func(k string) float64 {
		f, err := strconv.ParseFloat(q.FormValue(k), 64)
		if err != nil {
			return -1
		}
		return f
	}
	switch path {
	case "/magazines/save":
		if err := s.update(id, q.FormValue("title"), q.FormValue("issue")); err != nil {
			return "", err
		}
		a.audit(q, "renamed the magazine "+m.Title)
		return "Saved: " + strings.TrimSpace(q.FormValue("title")) + ".", nil
	case "/magazines/remove":
		if err := s.remove(id); err != nil {
			return "", err
		}
		a.audit(q, "removed the magazine "+m.Title)
		return m.Title + " is off the shelf, and its files are gone.", nil
	case "/magazines/retry":
		if err := s.retry(id); err != nil {
			return "", err
		}
		a.audit(q, "tried the magazine "+m.Title+" again")
		return m.Title + " is made again.", nil
	case "/magazines/mark":
		page, _ := strconv.Atoi(q.FormValue("page"))
		mk := magMark{ID: q.FormValue("mark"), Page: page, X: num("x"), Y: num("y"), W: num("w"), H: num("h"),
			Title: q.FormValue("title"), Text: strings.ReplaceAll(q.FormValue("text"), "\r\n", "\n")}
		if _, err := s.setMark(id, mk); err != nil {
			return "", err
		}
		a.audit(q, "marked "+strings.TrimSpace(mk.Title)+" in "+m.Title)
		return "Saved the mark " + strings.TrimSpace(mk.Title) + " on page " + strconv.Itoa(page) + ".", nil
	case "/magazines/unmark":
		if err := s.removeMark(id, q.FormValue("mark")); err != nil {
			return "", err
		}
		a.audit(q, "removed a mark in "+m.Title)
		return "The mark is gone.", nil
	case "/magazines/ocr":
		n, err := s.ocr(id, q.FormValue("mark"), q.FormValue("lang"))
		if err != nil {
			return "", err
		}
		a.audit(q, "read a mark's text in "+m.Title)
		return fmt.Sprintf("Read %d characters: look them over below, the scan's mistakes too.", n), nil
	}
	return "", errors.New("No such form.")
}

// magGet: GET /admin/magazines/status (how far each one is, for the page
// every 2 seconds) and /admin/magazines/page?id=&p=&v= (a page: scan, the
// scan for the browser; snes, the reading level as the SNES shows it; over,
// the overview). False when it is not one of them.
func (a *admin) magGet(w http.ResponseWriter, q *http.Request, path string) bool {
	s := a.bsx.Mags
	switch {
	case s == nil || !strings.HasPrefix(path, "/magazines/"):
		return false
	case path == "/magazines/status":
		s.mu.Lock()
		busy := s.busy
		s.mu.Unlock()
		type row struct {
			ID, State   string
			Pct         int
			Done, Error bool
		}
		out := struct {
			Busy bool
			Now  string // the one being made, and how far
			Pct  int
			Mags []row
		}{busy != "", "", -1, []row{}}
		for _, m := range s.all() {
			st, pct := magState(m, busy)
			out.Mags = append(out.Mags, row{m.ID, st, pct, m.done(), m.Err != ""})
			if busy == m.ID {
				out.Now, out.Pct = m.Title+": "+st, pct
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
		return true
	case path == "/magazines/page":
		p, _ := strconv.Atoi(q.URL.Query().Get("p"))
		b, ctype, err := s.webPage(q.URL.Query().Get("id"), p, q.URL.Query().Get("v"))
		if err != nil {
			http.NotFound(w, q)
			return true
		}
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Cache-Control", "private, max-age=86400") // (the address carries the magazine's pages' count)
		w.Write(b)
		return true
	}
	return false
}

// webPage: a page's picture for the admin page, made once and kept in
// <id>/web/.
func (s *magStore) webPage(id string, page int, view string) ([]byte, string, error) {
	m, ok := s.get(id)
	if !ok || page < 1 || page > m.Pages || (view != "scan" && !m.done()) {
		return nil, "", errors.New("no such page")
	}
	ext, ctype := ".png", "image/png"
	if view == "scan" {
		ext, ctype = ".jpg", "image/jpeg"
	} else if view != "snes" && view != "over" {
		return nil, "", errors.New("no such view")
	}
	cache := filepath.Join(s.dir, id, "web", fmt.Sprintf("%d-%d-%s%s", page, m.Made, view, ext))
	if b, err := os.ReadFile(cache); err == nil {
		return b, ctype, nil
	}
	var out []byte
	switch view {
	case "scan":
		raw, err := os.ReadFile(s.pagePath(id, page))
		if err != nil {
			return nil, "", err
		}
		src, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, "", err
		}
		r := src.Bounds()
		w, h := r.Dx(), r.Dy()
		if w > magWebW {
			w, h = magWebW, max(1, h*magWebW/w)
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, r, draw.Src, nil)
		var b bytes.Buffer
		if err := jpeg.Encode(&b, dst, &jpeg.Options{Quality: 85}); err != nil {
			return nil, "", err
		}
		out = b.Bytes()
	default:
		pk, err := os.ReadFile(magPacketPath(filepath.Join(s.dir, id), page))
		if err != nil || !magValidPacket(pk) {
			return nil, "", errors.New("no packet")
		}
		at := int(binary.LittleEndian.Uint32(pk[4:]))
		if view == "over" {
			if out, err = picPNG(magOverview(pk)); err != nil {
				return nil, "", err
			}
			break
		}
		img, ok := scanRender(pk[at:])
		if !ok {
			return nil, "", errors.New("no reading level")
		}
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			return nil, "", err
		}
		out = b.Bytes()
	}
	os.MkdirAll(filepath.Dir(cache), dirPerm)
	if err := writeAtomic(cache, out, 0o644); err != nil {
		log.Printf("magazines: %s page %d: %v", id, page, err)
	}
	return out, ctype, nil
}
