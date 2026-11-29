package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// The server's version (SPEC.md 7, Version): /version without a key, "dev"
// and modified unless make_release built it; the status page says the same.
func TestVersion(t *testing.T) {
	defer func(v, r string) { serverVersion, serverRelease = v, r }(serverVersion, serverRelease)
	get := func() string {
		w := httptest.NewRecorder()
		versionHandler(w, httptest.NewRequest("GET", "/version", nil))
		return w.Body.String()
	}
	serverVersion, serverRelease = "dev", ""
	if got := get(); got != "netplay-server dev modified\n" || !strings.Contains(versionText(), "a modified build") {
		t.Errorf("a dev build: %q, %q", got, versionText())
	}
	serverVersion, serverRelease = "v0.8", "1"
	if got := get(); got != "netplay-server v0.8 release\n" || versionText() != "netplay-server v0.8" {
		t.Errorf("a release: %q, %q", got, versionText())
	}
	w := httptest.NewRecorder()
	writePage(w, &library{dir: t.TempDir(), cache: map[string]romInfo{}}, "", newRelay("k", nil))
	if !strings.Contains(w.Body.String(), "netplay-server v0.8. Only share") {
		t.Error("the status page's line")
	}
}
