package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// radioRecords: a v=2 stream's records after "NPA2" (kind and payload), and
// whether the bytes end in the middle of one.
func radioRecords(b []byte) (kinds []string, payloads [][]byte) {
	for len(b) >= 8 {
		n := int(binary.LittleEndian.Uint32(b[4:8]))
		if len(b) < 8+n {
			break
		}
		kinds = append(kinds, string(b[:4]))
		payloads = append(payloads, b[8:8+n])
		b = b[8+n:]
	}
	return
}

// A station of an MP3, a module and an MP3 (SPEC.md 16.5, the radio;
// research/moddar-utan-mp3.md): v=2 gives the module as a "MOD " record (from
// where, how long, its file, the module) between the MP3 frames, on one
// clock; an older Main gets silent MP3 frames for the module's time.
func TestRadioStreamModule(t *testing.T) {
	if f, rate, _, _ := mp3Header(radioSilentFrame); f != len(radioSilentFrame) || rate != 44100 {
		t.Fatalf("the silent frame: %d bytes at %d Hz", f, rate)
	}
	r := newRadio(t.TempDir())
	r.tools = radioTools{builtin: true}
	var mu sync.Mutex
	clock := r.Epoch
	r.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	set := func(c time.Time) { mu.Lock(); clock = c; mu.Unlock() }
	r.addStation("Mixed")
	a, b := readMP3(t, "radio_a.mp3"), readMP3(t, "radio_b.mp3")
	ta, _ := r.upload(1, a, "a.mp3")
	tm, err := r.upload(1, tinyMOD("tune"), "tune.mod")
	if err != nil || !tm.Module {
		t.Fatalf("the module: %+v %v", tm, err)
	}
	r.upload(1, b, "b.mp3")
	xa, _ := mp3Scan(a)
	xb, _ := mp3Scan(b)

	for _, v2 := range []bool{true, false} {
		// one second before a's end: its last frames, the module, then b
		start := r.Epoch.Add(time.Duration(ta.Ms-1000) * time.Millisecond)
		set(start)
		var out syncBuf
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan bool)
		go func() { r.streamFrom(ctx, &out, 1, start, v2); done <- true }()
		has := func(cond func([]byte) bool) bool {
			for i := 0; i < 100; i++ {
				if cond(out.bytes()) {
					return true
				}
				time.Sleep(20 * time.Millisecond)
			}
			return false
		}
		bFirst := b[xb.Off[0] : xb.Off[0]+int64(xb.Len[0])]
		if v2 {
			if !has(func(g []byte) bool { k, _ := radioRecords(g); return len(k) > 0 && k[len(k)-1] == "MOD " }) {
				t.Fatal("v2: no module record")
			}
		} else if !has(func(g []byte) bool { return bytes.Contains(g, radioSilentFrame[:8]) }) {
			t.Fatal("v1: no silent frames")
		}
		// the clock past the module: b comes
		set(start.Add(time.Second + time.Duration(tm.Ms)*time.Millisecond))
		if !has(func(g []byte) bool { return bytes.Contains(g, bFirst) }) {
			t.Fatalf("v2 %v: b did not come after the module", v2)
		}
		cancel()
		<-done
		got := out.bytes()
		k := int((ta.Ms - 1000) * 44100 / 1152 / 1000) // a's frame playing at the start
		aRest := a[xa.Off[k] : xa.Off[len(xa.Off)-1]+int64(xa.Len[len(xa.Off)-1])]
		if v2 {
			kinds, pay := radioRecords(got)
			var mp3a []byte
			i := 0
			for ; i < len(kinds) && kinds[i] == "MP3 "; i++ {
				mp3a = append(mp3a, pay[i]...)
			}
			if !bytes.Equal(mp3a, aRest) {
				t.Errorf("v2: a's frames: %d bytes, want %d", len(mp3a), len(aRest))
			}
			if i >= len(kinds) || kinds[i] != "MOD " {
				t.Fatalf("v2: records %q", kinds)
			}
			m := pay[i]
			from, play := binary.LittleEndian.Uint32(m[0:]), binary.LittleEndian.Uint32(m[4:])
			nl := int(binary.LittleEndian.Uint16(m[8:]))
			if from != 0 || int64(play) != tm.Ms || string(m[10:10+nl]) != tm.File || !bytes.Equal(m[10+nl:], tinyMOD("tune")) {
				t.Errorf("v2: the module record: from %d play %d file %q, %d bytes", from, play, m[10:10+nl], len(m)-10-nl)
			}
			if i+1 >= len(kinds) || kinds[i+1] != "MP3 " || !bytes.HasPrefix(pay[i+1], bFirst) {
				t.Errorf("v2: b after the module: %q", kinds[i+1:])
			}
		} else {
			if !bytes.HasPrefix(got, aRest) {
				t.Fatal("v1: not a's frames first")
			}
			rest := got[len(aRest):]
			n := 0
			for bytes.HasPrefix(rest, radioSilentFrame) {
				rest = rest[len(radioSilentFrame):]
				n++
			}
			per := time.Second * 1152 / 44100
			if want := int((time.Duration(tm.Ms)*time.Millisecond + per - 1) / per); n != want || !bytes.HasPrefix(rest, bFirst) {
				t.Errorf("v1: %d silent frames (want %d), then b: %v", n, want, bytes.HasPrefix(rest, bFirst))
			}
		}
	}

	// the handler: v=2 begins with "NPA2"
	h := r.streamHandler(func(http.ResponseWriter, *http.Request) bool { return true })
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/bsx/radio?st=1&v=2", nil).WithContext(ctx))
	if !strings.HasPrefix(w.Body.String(), "NPA2MP3 ") && !strings.HasPrefix(w.Body.String(), "NPA2MOD ") {
		t.Errorf("v2 begins %q", w.Body.String()[:min(12, w.Body.Len())])
	}
}
