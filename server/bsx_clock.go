package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // (the zones everywhere: Windows has none of its own)
)

// The broadcast's clock (SPEC.md 16.5, the clock; ROADMAP 5d P3,
// research/msu-stromning-och-klockan.md): one time zone for the whole
// broadcast, the owner's choice (bsx_tz= in the ini, set on the admin page;
// none: the server's own). The radio's and the programs' hours are in it,
// and /bsx/clock gives the MiSTers the server's time and the zone's offset
// from UTC: Main gives that to the core's RTC while a BS-X game runs, so the
// time channel is the same on every MiSTer (and the server's).

var (
	zoneMu   sync.Mutex
	zoneNow  = time.Local
	zoneName string // "" the server's own
)

// broadcastZone: the zone the broadcast's hours are in.
func broadcastZone() *time.Location {
	zoneMu.Lock()
	defer zoneMu.Unlock()
	return zoneNow
}

// broadcastZoneName: the zone set ("" the server's own).
func broadcastZoneName() string {
	zoneMu.Lock()
	defer zoneMu.Unlock()
	return zoneName
}

// setBroadcastZone: an IANA zone ("Europe/Stockholm"), or "" for the
// server's own.
func setBroadcastZone(name string) error {
	name = strings.TrimSpace(name)
	loc := time.Local
	if name != "" {
		l, err := time.LoadLocation(name)
		if err != nil || len(name) > 64 {
			return fmt.Errorf("No time zone %q: a name like Europe/Stockholm or America/New_York.", clip(name, 64))
		}
		loc = l
	}
	zoneMu.Lock()
	zoneNow, zoneName = loc, name
	zoneMu.Unlock()
	return nil
}

// clockHandler: GET /bsx/clock?key=: "NPCK1", the time (unix ms), the zone's
// offset from UTC now (seconds) and its name, tab-separated.
func clockHandler(ok func(http.ResponseWriter, *http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		now := time.Now()
		_, off := now.In(broadcastZone()).Zone()
		name := broadcastZoneName()
		if name == "" {
			name = broadcastZone().String()
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "NPCK1\t%d\t%d\t%s\n", now.UnixMilli(), off, name)
	}
}

// postClock: POST /admin/clock (zone): the broadcast's zone, in the ini too.
func (a *admin) postClock(q *http.Request) (string, error) {
	name := strings.TrimSpace(q.FormValue("zone"))
	if err := setBroadcastZone(name); err != nil {
		return "", err
	}
	if a.ini != "" {
		if err := writeIniValue(a.ini, "bsx_tz", name); err != nil {
			return "", errors.New("The zone is set, but the settings file could not be written: " + err.Error())
		}
	}
	a.audit(q, "set the broadcast's time zone to "+orText(name, "the server's own"))
	now := time.Now().In(broadcastZone()).Format("Mon 15:04 MST")
	if name == "" {
		return "The broadcast follows the server's own clock: now " + now + ".", nil
	}
	return "The broadcast's clock is " + name + ": now " + now + ".", nil
}
