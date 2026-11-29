package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The radio's conversions in the background (SPEC.md 16.5, the radio): a song
// that is not an MP3 is made one on a goroutine, one at a time, so the admin
// page's upload answers at once (a long module takes a while on a Raspberry
// Pi: the page used to wait for it and looked as if nothing happened). The
// page shows what is being made now, how many wait and the last results.

const (
	radioQueueMax    = 50        // songs waiting at most
	radioQueueBytes  = 200 << 20 // their originals in memory at most
	radioQueueRecent = 10        // results kept for the page
)

type radioJob struct {
	station int
	name    string
	data    []byte
	expect  float64 // its length in seconds as its file says (0: unknown)
}

type radioQueue struct {
	mu      sync.Mutex
	jobs    []*radioJob // waiting; the first is being made while running
	running bool
	made    float64   // seconds of the first made so far (the built-in converter tells)
	started time.Time // when the first was begun
	recent  []string  // "song.xm: on the radio" or what went wrong, the newest last
}

// radioExpect: a song's length in seconds from its file (a module's rows, a
// WAV's samples), 0 when it does not say; at most a module's limit.
func radioExpect(data []byte, ext string) float64 {
	sec := 0.0
	if radioModuleExt[ext] {
		if s, err := readModule(data, ext); err == nil {
			sec = float64(s.EndMs) / 1000
		}
	} else if ext == ".wav" {
		if w, err := readWAV(data); err == nil && w.channels > 0 && w.bits > 0 {
			sec = float64(len(w.data)/(w.channels*w.bits/8)) / float64(w.rate)
		}
	}
	if sec > float64(radioModuleMax) {
		sec = float64(radioModuleMax)
	}
	return sec
}

// enqueue: a song for the background (false: the queue is full).
func (r *radio) enqueue(station int, data []byte, name string) error {
	ext := strings.ToLower(filepath.Ext(name))
	if len(data) > radioFileMax {
		return fmt.Errorf("%s: larger than %d MB.", name, radioFileMax>>20)
	}
	if !r.tools.takes(ext) {
		_, _, _, err := r.tools.convert(data, name) // (says which program is missing, at once)
		return fmt.Errorf("%s: %v.", name, err)
	}
	q := &r.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	bytes := len(data)
	for _, j := range q.jobs {
		bytes += len(j.data)
	}
	if len(q.jobs) >= radioQueueMax || bytes > radioQueueBytes {
		return fmt.Errorf("%s: %d songs wait to be made into MP3 already; add it when they are done.", name, len(q.jobs))
	}
	q.jobs = append(q.jobs, &radioJob{station, name, data, radioExpect(data, ext)})
	if !q.running {
		q.running = true
		go r.work()
	}
	return nil
}

func (r *radio) work() {
	q := &r.queue
	for {
		q.mu.Lock()
		if len(q.jobs) == 0 {
			q.running = false
			q.mu.Unlock()
			return
		}
		j := q.jobs[0]
		q.made, q.started = 0, time.Now()
		q.mu.Unlock()
		start := time.Now()
		t, err := r.uploadP(j.station, j.data, j.name, func(sec float64) {
			q.mu.Lock()
			q.made = sec
			q.mu.Unlock()
		})
		msg := ""
		if err != nil {
			msg = err.Error()
			log.Printf("radio: %s", msg)
		} else {
			msg = fmt.Sprintf("%s: on the radio as \"%s\" (made in %s).", j.name, t.Title, time.Since(start).Round(time.Second))
			log.Printf("radio: %s", msg)
		}
		q.mu.Lock()
		q.jobs = q.jobs[1:]
		q.recent = append(q.recent, msg)
		if len(q.recent) > radioQueueRecent {
			q.recent = q.recent[len(q.recent)-radioQueueRecent:]
		}
		q.mu.Unlock()
	}
}

// radioQueueState: the queue for the admin page (and GET /admin/radio/queue,
// which the page asks every 2 seconds while a song is made).
type radioQueueState struct {
	Now      string   // the song being made ("" none)
	Pct      int      // how far, 0-100 (-1: its length is not known)
	Progress string   // "1:10 of 2:35" or "0:42 so far"
	Waiting  int      // songs after it
	Recent   []string // the last results, the newest first
}

func (r *radio) queueStatus() radioQueueState {
	q := &r.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	st := radioQueueState{Pct: -1}
	if len(q.jobs) > 0 {
		j := q.jobs[0]
		st.Now, st.Waiting = j.name, len(q.jobs)-1
		made := time.Duration(q.made * float64(time.Second))
		if j.expect > 0 {
			st.Pct = int(q.made * 100 / j.expect)
			if st.Pct > 99 {
				st.Pct = 99 // (the end comes when the MP3 is in place)
			}
			st.Progress = mss(made) + " of " + mss(time.Duration(j.expect*float64(time.Second)))
		} else {
			st.Progress = mss(made) + " so far"
		}
	}
	for i := len(q.recent) - 1; i >= 0; i-- {
		st.Recent = append(st.Recent, q.recent[i])
	}
	return st
}

// warmUp: the built-in converter compiled at the start, when it will be used
// (no openmpt123 here), so the first song does not wait for it.
func (r *radio) warmUp() {
	if !r.tools.builtin || r.tools.external(".mod") {
		return
	}
	go func() {
		start := time.Now()
		c, err := newRadioWasmConv(context.Background())
		if err != nil {
			log.Printf("radio: %v", err)
			return
		}
		c.close()
		log.Printf("radio: the built-in converter is ready (%s)", time.Since(start).Round(time.Millisecond))
	}()
}
