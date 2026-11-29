package main

import (
	"crypto/sha256"
	"encoding/binary"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The fast channels (ROADMAP 6K I2/I3): what a running program reads on the
// receiver's stream 2 (a document's pictures) is not in the broadcast. Each
// document's pictures get consecutive channels in $3000-$3EFF ($3F00-$3FFE are
// fixed tests, bsx_rxtest.go), one picture a channel, and Main fetches a
// channel from GET /bsx/ch when a program tunes it (Main: $3000-$3FFE also
// without the pace). Channels follow the contents: the same pictures keep
// their channels from one broadcast to the next, so a program downloaded from
// an older broadcast still finds them; unused ones are given away after
// fastKeep.
const (
	fastFirst    = 0x3000
	fastLast     = 0x3EFF
	fastKeep     = 2 * time.Hour
	fastMaxBytes = 64 << 20
)

type fastGroup struct {
	key   string
	base  uint16
	data  [][]byte
	paths []string // putFiles: each block read from its file when it is asked for
	size  int
	used  time.Time
}

func (g *fastGroup) count() int {
	if g.paths != nil {
		return len(g.paths)
	}
	return len(g.data)
}

// block: the group's block i (a file's read now; nil when it is gone).
func (g *fastGroup) block(i int) []byte {
	if g.paths != nil {
		b, err := os.ReadFile(g.paths[i])
		if err != nil {
			return nil
		}
		return b
	}
	return g.data[i]
}

type fastStore struct {
	mu    sync.Mutex
	byKey map[string]*fastGroup
	byLCI map[uint16]*fastGroup
	size  int
	now   func() time.Time
}

func newFastStore() *fastStore {
	return &fastStore{byKey: map[string]*fastGroup{}, byLCI: map[uint16]*fastGroup{}, now: time.Now}
}

// put gives blocks consecutive channels and returns the first (0 when there
// is no room, or no blocks). key names them (it must change when they do);
// "": their contents name them.
func (s *fastStore) put(key string, blocks [][]byte) uint16 {
	n := len(blocks)
	if s == nil || n == 0 || n > fastLast-fastFirst+1 {
		return 0
	}
	if key == "" {
		key = blocksKey(blocks)
	}
	kh := sha256.Sum256([]byte(key))
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if g := s.byKey[key]; g != nil {
		g.used = now
		return g.base
	}
	size := 0
	for _, b := range blocks {
		size += len(b)
	}
	// the oldest unused ones go while there is too much
	for s.size+size > fastMaxBytes {
		if !s.evictOldest() {
			return 0
		}
	}
	span := fastLast - fastFirst + 1
	start := int(binary.LittleEndian.Uint16(kh[:2])) % span
	for try := 0; try < span; try++ {
		base := fastFirst + (start+try)%span
		if base+n-1 > fastLast {
			continue
		}
		free := true
		for i := 0; i < n && free; i++ {
			if g := s.byLCI[uint16(base+i)]; g != nil {
				if now.Sub(g.used) < fastKeep {
					free = false
				} else {
					s.drop(g)
				}
			}
		}
		if !free {
			continue
		}
		g := &fastGroup{key: key, base: uint16(base), size: size, used: now}
		for _, b := range blocks {
			g.data = append(g.data, append([]byte(nil), b...))
		}
		s.byKey[key] = g
		for i := 0; i < n; i++ {
			s.byLCI[uint16(base+i)] = g
		}
		s.size += size
		return g.base
	}
	return 0
}

func (s *fastStore) drop(g *fastGroup) {
	delete(s.byKey, g.key)
	for i := 0; i < g.count(); i++ {
		if s.byLCI[g.base+uint16(i)] == g {
			delete(s.byLCI, g.base+uint16(i))
		}
	}
	s.size -= g.size
}

// evictOldest drops the least recently used group; false when there is none.
func (s *fastStore) evictOldest() bool {
	var old *fastGroup
	for _, g := range s.byKey {
		if old == nil || g.used.Before(old.used) {
			old = g
		}
	}
	if old == nil {
		return false
	}
	s.drop(old)
	return true
}

// get: the block on a channel, nil if none.
func (s *fastStore) get(lci uint16) []byte {
	s.mu.Lock()
	g := s.byLCI[lci]
	if g == nil {
		s.mu.Unlock()
		return nil
	}
	g.used = s.now()
	s.mu.Unlock()
	return g.block(int(lci - g.base))
}

// The channels sent after the one asked for with more=1 (bsxChannelHandler):
// at most this many, and until about this many bytes are in.
const (
	fastMoreN     = 16
	fastMoreBytes = 256 << 10
)

// following: the channels after lci in its group, as a program asks for
// them next (its parts, a magazine's pages), up to fastMoreN of them and
// about fastMoreBytes.
func (s *fastStore) following(lci uint16) []bsxFile {
	s.mu.Lock()
	g := s.byLCI[lci]
	s.mu.Unlock()
	if g == nil {
		return nil
	}
	var out []bsxFile
	size := 0
	for k := int(lci-g.base) + 1; k < g.count() && len(out) < fastMoreN && size < fastMoreBytes; k++ {
		b := g.block(k)
		if b == nil {
			break
		}
		out = append(out, bsxFile{LCI: g.base + uint16(k), N: 0, Data: b})
		size += len(b)
	}
	return out
}

// putFiles: as put, the blocks being files read when a channel is asked for
// (a scanned magazine's pages: hundreds of KB each, kept on the disk, not in
// memory). The key must change when a file does.
func (s *fastStore) putFiles(key string, paths []string) uint16 {
	n := len(paths)
	if s == nil || n == 0 || n > fastLast-fastFirst+1 || key == "" {
		return 0
	}
	kh := sha256.Sum256([]byte(key))
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if g := s.byKey[key]; g != nil {
		g.used = now
		return g.base
	}
	span := fastLast - fastFirst + 1
	start := int(binary.LittleEndian.Uint16(kh[:2])) % span
	for try := 0; try < span; try++ {
		base := fastFirst + (start+try)%span
		if base+n-1 > fastLast {
			continue
		}
		free := true
		for i := 0; i < n && free; i++ {
			if g := s.byLCI[uint16(base+i)]; g != nil {
				if now.Sub(g.used) < fastKeep {
					free = false
				} else {
					s.drop(g)
				}
			}
		}
		if !free {
			continue
		}
		g := &fastGroup{key: key, base: uint16(base), paths: append([]string(nil), paths...), used: now}
		s.byKey[key] = g
		for i := 0; i < n; i++ {
			s.byLCI[uint16(base+i)] = g
		}
		return g.base
	}
	return 0
}

// blocksKey: a group's key from its blocks (put's when none is given).
func blocksKey(blocks [][]byte) string {
	h := sha256.New()
	for _, b := range blocks {
		h.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(b))))
		h.Write(b)
	}
	return string(h.Sum(nil))
}

// tagged: channel lci is in a group put with a key that starts with prefix
// (the arena's parts: duelPartsKey).
func (s *fastStore) tagged(lci uint16, prefix string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.byLCI[lci]
	return g != nil && strings.HasPrefix(g.key, prefix)
}

// files: everything on the fast channels as broadcast files (-export-bsx, for
// emulators that read a SatData folder).
func (s *fastStore) files() []bsxFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []bsxFile
	for lci, g := range s.byLCI {
		if b := g.block(int(lci - g.base)); b != nil {
			out = append(out, bsxFile{LCI: lci, N: 0, Data: b})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LCI < out[j].LCI })
	return out
}

// bsxChannelHandler serves GET /bsx/ch?key=<key>&lci=<channel>: the channel's
// file, in the /bsx body's format (version 1: Main reads no version 0).
func bsxChannelHandler(c bsxConfig, ok func(http.ResponseWriter, *http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		lci, err := strconv.ParseUint(q.URL.Query().Get("lci"), 10, 16)
		var data []byte
		who, allowed := playerName(c.Members, q)
		if !allowed {
			http.Error(w, "members only: this server needs a member card", http.StatusForbidden)
			return
		}
		if err == nil && c.On && c.Polls != nil && lci == liveChannel {
			// the live quiz's state, for this player (bsx_live.go)
			data = c.Polls.livePacket(orName(who), clientIP(q.RemoteAddr))
		}
		if data == nil && err == nil && c.On && c.Duel != nil && lci == duelChannel {
			data = c.Duel.packet(orName(who), clientIP(q.RemoteAddr)) // the arena as this player sees it
		}
		if data == nil && err == nil && c.On && c.Battle != nil && lci == battleChannel {
			data = c.Battle.packet(orName(who), clientIP(q.RemoteAddr)) // the fight as this player sees it
		}
		if data == nil && err == nil && c.On && c.Board != nil && lci == boardChannel {
			data = c.Board.livePacket() // the challenges and messages now (the live board)
		}
		if data == nil && err == nil && c.On && c.Radio != nil && lci == radioChannel {
			data = c.Radio.packet() // what plays on each station (bsx_radio.go)
		}
		if data == nil && err == nil && c.On && c.Radio != nil && lci >= radioListFirst && lci < radioListFirst+radioStations {
			data = c.Radio.playlist(int(lci - radioListFirst)) // a station's songs (the radio's program)
		}
		if data == nil && err == nil && c.On && c.Fast != nil && lci >= fastFirst && lci <= fastLast {
			data = c.Fast.get(uint16(lci))
			if data != nil && who != "" && c.Duel != nil && c.Fast.tagged(uint16(lci), duelPartsKey) {
				// one of the arena's parts: its player in the lobby at once,
				// for the others to see while their program still loads
				c.Duel.arrive(who, clientIP(q.RemoteAddr))
			}
		}
		if data == nil {
			http.Error(w, "no such channel", http.StatusNotFound)
			return
		}
		files := []bsxFile{{LCI: uint16(lci), N: 0, Data: data}}
		if q.URL.Query().Get("more") == "1" && c.Fast != nil && lci >= fastFirst && lci <= fastLast {
			// the channels after it in its group with it: one connection
			// for a program's parts (Main holds them; an older one asks
			// without more)
			files = append(files, c.Fast.following(uint16(lci))...)
		}
		body := bsxEncode(1, files)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Write(body)
	}
}
