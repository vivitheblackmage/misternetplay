package main

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// The admin page's parts that are the netplay server's own, not
// Satellaview's (SPEC.md 7, Features and History): Features, Players and the backup.

// adminFeature: a feature on the page: what it does, on now, and on in the
// ini (another value: after a restart).
type adminFeature struct {
	Key, Label, Text string
	On, Ini          bool
	Restart          bool // the ini says otherwise: the next start changes it
}

// iniValues: the ini's values by key (lower case), the last line winning as
// when the server reads it.
func iniValues(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexAny(line, ";#"); i >= 0 {
			line = line[:i]
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			out[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return out
}

// adminFeatures: the features for the page.
func (a *admin) adminFeatures() []adminFeature {
	ini := iniValues(a.ini)
	var out []adminFeature
	for _, x := range featureList {
		on := x.on(a.feat)
		in := on
		if v, ok := ini[x.Key]; ok {
			in = onOff(v)
		}
		out = append(out, adminFeature{x.Key, x.Label, x.Text, on, in, in != on})
	}
	return out
}

// postFeature: a feature on or off in netplay-server.ini.
func (a *admin) postFeature(q *http.Request) (string, error) {
	k, v := q.FormValue("feature"), q.FormValue("value")
	if a.ini == "" {
		return "", errors.New("This server has no settings file to change.")
	}
	if err := setIniValue(a.ini, k, v); err != nil {
		return "", errors.New("No such feature.")
	}
	a.audit(q, "set "+k+"="+v+" in the settings")
	label := k
	for _, x := range featureList {
		if x.Key == k {
			label = x.Label
		}
	}
	if (v == "on") == func() bool {
		for _, x := range featureList {
			if x.Key == k {
				return x.on(a.feat)
			}
		}
		return false
	}() {
		return fmt.Sprintf("%s is %s again in netplay-server.ini, as it runs now.", label, v), nil
	}
	return fmt.Sprintf("%s=%s is saved in netplay-server.ini: restart the server for it to take effect.", k, v), nil
}

// newMember: a member card made for someone (Players, New member): the
// member is added (approved), and the browser gets the card's file,
// member.key, which goes on their SD card as /media/fat/netplay/member.key.
// The server keeps only the public half; the file is given this once.
func (a *admin) newMember(w http.ResponseWriter, q *http.Request) {
	fail := func(msg string) {
		http.Redirect(w, q, "/admin?"+url.Values{"err": {msg}}.Encode(), http.StatusSeeOther)
	}
	if a.members == nil {
		fail("Member cards are off on this server.")
		return
	}
	seed, name, number, err := a.members.create(q.FormValue("name"))
	if err != nil {
		fail(err.Error())
		return
	}
	a.audit(q, "made a member card for "+name+" ("+number+")")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="member.key"`)
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, seed+"\n")
}

// backup sends the server's data as a zip: the data folder and the
// Satellaview folder (not the settings with the keys, not the games). Only
// regular files inside them (no links followed out).
func (a *admin) backup(w http.ResponseWriter, q *http.Request) {
	name := "netplay-server-backup-" + a.now().Format("2006-01-02-1504") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	zw := zip.NewWriter(w)
	n := 0
	seen := map[string]bool{}
	for _, d := range []struct{ dir, as string }{{a.data, "data"}, {a.bsx.Dir, "bsx"}} {
		if d.dir == "" || seen[d.dir] {
			continue
		}
		seen[d.dir] = true
		filepath.WalkDir(d.dir, func(p string, e fs.DirEntry, err error) error {
			if err != nil || !e.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(d.dir, p)
			if err != nil || strings.HasPrefix(rel, "..") {
				return nil
			}
			f, err := os.Open(p)
			if err != nil {
				return nil
			}
			defer f.Close()
			info, _ := e.Info()
			hdr := &zip.FileHeader{Name: d.as + "/" + filepath.ToSlash(rel), Method: zip.Deflate}
			if info != nil {
				hdr.Modified = info.ModTime()
			}
			hw, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			if _, err := io.Copy(hw, f); err != nil {
				return err
			}
			n++
			return nil
		})
	}
	zw.Close()
	a.audit(q, fmt.Sprintf("downloaded a backup (%d files)", n))
}
