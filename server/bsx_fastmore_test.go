package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A fast channel asked with more=1 comes with the channels after it in its
// group (a program's parts, which it asks for one after the other): one
// connection for all of them, at most fastMoreN channels and about
// fastMoreBytes; without more=1 only the one asked (an older Main).
func TestFastMore(t *testing.T) {
	fs := newFastStore()
	big := make([]byte, 300<<10)
	a := fs.put("prog", [][]byte{[]byte("P0"), []byte("P1"), big, []byte("P3"), []byte("P4")})
	other := fs.put("other", [][]byte{[]byte("O0")})
	h := bsxChannelHandler(bsxConfig{On: true, Fast: fs}, func(http.ResponseWriter, *http.Request) bool { return true })
	ask := func(lci uint16, more bool) []bsxFile {
		u := "/bsx/ch?lci=" + itoa(int(lci))
		if more {
			u += "&more=1"
		}
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("GET", u, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", u, w.Code)
		}
		_, files := bsxDecode(t, w.Body.Bytes())
		return files
	}
	names := func(fl []bsxFile) string {
		var s []string
		for _, f := range fl {
			if len(f.Data) > 8 {
				s = append(s, "big")
			} else {
				s = append(s, string(f.Data))
			}
		}
		return strings.Join(s, " ")
	}
	if got := names(ask(a, false)); got != "P0" {
		t.Errorf("without more: %q", got)
	}
	// from the first: the next ones up to about fastMoreBytes (the big one ends it)
	got := ask(a, true)
	if names(got) != "P0 P1 big" || got[1].LCI != a+1 || got[2].LCI != a+2 {
		t.Errorf("with more: %q", names(got))
	}
	if n := names(ask(a+3, true)); n != "P3 P4" {
		t.Errorf("from the fourth: %q (not past its group)", n)
	}
	if n := names(ask(other, true)); n != "O0" {
		t.Errorf("a group of one: %q", n)
	}
}
