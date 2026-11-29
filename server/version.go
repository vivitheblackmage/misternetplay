package main

import (
	"fmt"
	"net/http"
)

// The server's version (SPEC.md 7, Version): a release build gets its version
// and "release" from tools/make_release.sh (server/build.sh with
// NETPLAY_VERSION and NETPLAY_RELEASE=1: -ldflags -X); any other build says
// "dev" and is a modified build. GET /version answers it (no key: the MiSTers
// ask before anything else), the status page and the admin page show it.
// (SPEC.md 7, Version.)
var (
	serverVersion = "dev"
	serverRelease = "" // "1": an official release build
)

func isRelease() bool { return serverRelease == "1" }

// versionLine: "netplay-server v0.8 release" or "netplay-server dev modified".
func versionLine() string {
	if isRelease() {
		return fmt.Sprintf("netplay-server %s release", serverVersion)
	}
	return fmt.Sprintf("netplay-server %s modified", serverVersion)
}

// versionText: for people: "netplay-server v0.8", or "... (a modified build,
// not an official release)".
func versionText() string {
	if isRelease() {
		return "netplay-server " + serverVersion
	}
	return "netplay-server " + serverVersion + " (a modified build, not an official release)"
}

func versionHandler(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintln(w, versionLine())
}
