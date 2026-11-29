package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The server's certificate: made once (ECDSA P-256, 0600), the same after a
// restart; a pair that is there but broken, or half of one, is an error and
// is never replaced.
func TestServerCert(t *testing.T) {
	dir := t.TempDir()
	c, fp, err := serverCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(fp) != 64 || strings.Trim(fp, "0123456789abcdef") != "" {
		t.Errorf("fingerprint %q", fp)
	}
	leaf, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil || leaf.PublicKeyAlgorithm != x509.ECDSA || leaf.NotAfter.Before(time.Now().AddDate(certYears-1, 0, 0)) {
		t.Errorf("certificate: %v %v %v", err, leaf.PublicKeyAlgorithm, leaf.NotAfter)
	}
	for _, n := range []string{"tls-cert.pem", "tls-key.pem"} {
		if st, err := os.Stat(filepath.Join(dir, n)); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", n, err, st)
		}
	}
	if _, fp2, err := serverCert(dir); err != nil || fp2 != fp {
		t.Errorf("after a restart: %v %q", err, fp2)
	}
	if g := printGroups(fp); len(strings.Fields(g)) != 16 {
		t.Errorf("groups: %q", g)
	}

	// broken: an error, the files untouched
	bad := t.TempDir()
	os.WriteFile(filepath.Join(bad, "tls-cert.pem"), []byte("not a certificate"), 0o600)
	if _, _, err := serverCert(bad); err == nil {
		t.Error("a broken certificate accepted")
	}
	if b, _ := os.ReadFile(filepath.Join(bad, "tls-cert.pem")); string(b) != "not a certificate" {
		t.Error("a broken certificate replaced")
	}
	if _, err := os.Stat(filepath.Join(bad, "tls-key.pem")); err == nil {
		t.Error("a key made next to a broken certificate")
	}
}

// One port, both ways: plain HTTP and TLS reach the same handlers (the TLS
// side with the server's own certificate, its fingerprint the one in the
// log); a connection that sends nothing is closed and holds up no one.
func TestSniffListener(t *testing.T) {
	cert, fp, err := serverCert(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := newSniffListener(raw, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	ln.wait = 300 * time.Millisecond
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.TLS != nil {
			fmt.Fprint(w, "tls")
		} else {
			fmt.Fprint(w, "plain")
		}
	}), ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	defer srv.Close()
	addr := raw.Addr().String()

	// a connection that sends nothing: closed after the wait; meanwhile others go on
	idle, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()

	get := func(c *http.Client, u string) string {
		r, err := c.Get(u)
		if err != nil {
			return "error: " + err.Error()
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	if got := get(&http.Client{Timeout: 5 * time.Second}, "http://"+addr+"/"); got != "plain" {
		t.Errorf("plain HTTP: %q", got)
	}
	seen := ""
	tc := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true, // (the fingerprint is the check, as a MiSTer's)
		VerifyConnection: func(cs tls.ConnectionState) error {
			seen = certPrint(cs.PeerCertificates[0].Raw)
			return nil
		},
		MaxVersion:   tls.VersionTLS12, // (BearSSL in Main speaks TLS 1.2)
		CipherSuites: []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
	}}}
	if got := get(tc, "https://"+addr+"/"); got != "tls" {
		t.Errorf("TLS: %q", got)
	}
	if seen != fp {
		t.Errorf("the certificate's fingerprint %q, the log's %q", seen, fp)
	}
	idle.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := idle.Read(make([]byte, 1)); err == nil || strings.Contains(err.Error(), "timeout") {
		t.Errorf("the idle connection was not closed by the server: %v", err)
	}
	// TLS 1.3 works too (other clients)
	tc13 := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	if got := get(tc13, "https://"+addr+"/"); got != "tls" {
		t.Errorf("TLS 1.3: %q", got)
	}
}

// h1: a REG and a BYE with the key's HMAC over this address's nonce instead
// of the key (a MiSTer that met the server over TLS): the first REG learns
// the nonce; one played again from another address gets only that address's
// nonce; a nonce goes 5 to 10 minutes; a wrong HMAC or other fields are a
// wrong key; the key itself still works (older MiSTers, Mesen).
func TestRegH1(t *testing.T) {
	r := newRelay(testKey, nil)
	clock := time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC) // (on a 5-minute edge)
	send := func(f []string, from *net.UDPAddr) string {
		out := r.control(ctrlPrefix+strings.Join(f, "\t"), from, clock)
		if len(out) == 0 {
			return ""
		}
		return strings.TrimPrefix(out[0].msg, ctrlPrefix)
	}
	nonceOf := func(answer string) string {
		n := strings.TrimPrefix(answer, "ERR\tnonce ")
		if n == answer || !isHex(n, 16) {
			t.Fatalf("not a nonce: %q", answer)
		}
		return n
	}
	f := []string{"REG", "", "aaaaaaaa", "host", "Bo", "10.0.0.1:7845", "NES", md5A, "Contra.nes"}
	f[1] = regMAC(f, testKey, "0000000000000000")
	n := nonceOf(send(f, addr(1)))
	f[1] = regMAC(f, testKey, n)
	if got := send(f, addr(1)); !strings.HasPrefix(got, "OK") {
		t.Fatalf("an h1 REG with the nonce: %q", got)
	}
	j := []string{"REG", testKey, "aaaaaaaa", "join", "Al", "10.0.0.2:7845", "NES", md5A, "Contra.nes"}
	if got := send(j, &net.UDPAddr{IP: net.IPv4(198, 51, 100, 3), Port: 5000}); !strings.HasPrefix(got, "OK") {
		t.Errorf("the key itself: %q", got)
	}
	// played again from elsewhere: only that address's own nonce
	elsewhere := &net.UDPAddr{IP: net.IPv4(198, 51, 100, 9), Port: 4000}
	if n2 := nonceOf(send(f, elsewhere)); n2 == n {
		t.Error("two addresses with one nonce")
	}
	w := append([]string(nil), f...)
	w[1] = regMAC(f, "another key", n)
	if got := send(w, addr(2)); got != "ERR\twrong key" {
		t.Errorf("an h1 with another key: %q", got)
	}
	changed := append([]string(nil), f...)
	changed[8] = "Another game.nes" // (the fields are what was signed)
	if got := send(changed, addr(1)); got != "ERR\twrong key" {
		t.Errorf("an h1 over other fields: %q", got)
	}
	bye := []string{"BYE", "", "aaaaaaaa", "host"}
	bye[1] = regMAC(bye, testKey, n)
	send(bye, addr(1))
	if _, ok := r.by[addr(1).String()]; ok {
		t.Error("an h1 BYE did not end the host's role")
	}
	// 6 minutes on: the one before still goes; 11 minutes on: told the new one
	clock = clock.Add(6 * time.Minute)
	if got := send(f, addr(1)); !strings.HasPrefix(got, "OK") {
		t.Errorf("the nonce 6 minutes on: %q", got)
	}
	clock = clock.Add(5 * time.Minute)
	if n3 := nonceOf(send(f, addr(1))); n3 == n {
		t.Error("the same nonce after 11 minutes")
	}
	// a key that happens to begin with h1: still works as itself
	r2 := newRelay("h1:plain", nil)
	p := []string{"REG", "h1:plain", "bbbbbbbb", "host", "Bo", "10.0.0.1:7845", "NES", md5A, "Contra.nes"}
	if out := r2.control(ctrlPrefix+strings.Join(p, "\t"), addr(4), time.Now()); len(out) == 0 || !bytes.Contains([]byte(out[0].msg), []byte("OK")) {
		t.Errorf("a key beginning with h1: %v", out)
	}
}
