package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Encryption on the players' port (SPEC.md 7, Encryption; ROADMAP 6H, H2):
//
//   - TLS on the same TCP port as plain HTTP: the server looks at the first
//     byte of each connection; 0x16 begins a TLS handshake, anything else is
//     plain HTTP as before (older MiSTers, Mesen). No other port needs
//     forwarding in the router.
//   - The certificate is the server's own: ECDSA P-256, self-signed, valid
//     for certYears, made at the first start in the data folder
//     (tls-cert.pem, tls-key.pem, 0600) and never replaced on its own. A
//     MiSTer keeps its fingerprint (SHA-256 of the certificate) the first time
//     and refuses another; netplay.ini's server_pin= gives it ahead. The log
//     and the admin page show it.
//   - A REG or BYE (UDP) from a MiSTer that has met the server over TLS
//     carries "h1:", a nonce and an HMAC with the players' key instead of the
//     key (regKey), so the key never travels in clear from it. The nonce is
//     the server's for the sender's address and the 5 minutes (made from a
//     secret, nothing kept); a packet played again from another address, or
//     after 10 minutes, gets only "ERR nonce" with that address's own.

const (
	sniffWait = 10 * time.Second // to send the first byte
	certYears = 20
)

// serverCert: the server's certificate and key in dir, made when neither is
// there; its fingerprint. A pair that is there but cannot be read is an error
// and is never replaced (the MiSTers keep its fingerprint).
func serverCert(dir string) (tls.Certificate, string, error) {
	cp, kp := filepath.Join(dir, "tls-cert.pem"), filepath.Join(dir, "tls-key.pem")
	_, ce := os.Stat(cp)
	_, ke := os.Stat(kp)
	if ce == nil || ke == nil {
		c, err := tls.LoadX509KeyPair(cp, kp)
		if err != nil {
			return tls.Certificate{}, "", fmt.Errorf("%s and %s: %v (move both away to make a new pair; the MiSTers would then refuse it until their servers.txt line goes)", cp, kp, err)
		}
		return c, certPrint(c.Certificate[0]), nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return tls.Certificate{}, "", err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "netplay-server"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(certYears, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	os.MkdirAll(dir, dirPerm)
	if err := writeDoc(kp, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder})); err != nil {
		return tls.Certificate{}, "", err
	}
	if err := writeDoc(cp, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
		return tls.Certificate{}, "", err
	}
	c, err := tls.LoadX509KeyPair(cp, kp)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	return c, certPrint(der), nil
}

// certPrint: a certificate's fingerprint, SHA-256 of its DER as 64 hex digits.
func certPrint(der []byte) string {
	h := sha256.Sum256(der)
	return hex.EncodeToString(h[:])
}

// printGroups: a fingerprint to read aloud, in groups of four.
func printGroups(fp string) string {
	var g []string
	for i := 0; i+4 <= len(fp); i += 4 {
		g = append(g, fp[i:i+4])
	}
	return strings.Join(g, " ")
}

// sniffListener: TLS and plain HTTP on one listener (see the top).
type sniffListener struct {
	net.Listener
	cfg   *tls.Config
	conns chan net.Conn
	errs  chan error
	done  chan struct{}
	once  sync.Once
	wait  time.Duration
}

func newSniffListener(ln net.Listener, cfg *tls.Config) *sniffListener {
	s := &sniffListener{Listener: ln, cfg: cfg, conns: make(chan net.Conn), errs: make(chan error, 1), done: make(chan struct{}), wait: sniffWait}
	go s.loop()
	return s
}

func (s *sniffListener) loop() {
	for {
		c, err := s.Listener.Accept()
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() { // (out of files a moment: as net/http does)
				time.Sleep(50 * time.Millisecond)
				continue
			}
			s.errs <- err
			return
		}
		go s.sniff(c)
	}
}

// sniff: the first byte decides; a connection that sends nothing in s.wait
// is closed (each waits in its own goroutine: one slow client holds up no
// one else).
func (s *sniffListener) sniff(c net.Conn) {
	c.SetReadDeadline(time.Now().Add(s.wait))
	r := bufio.NewReader(c)
	b, err := r.Peek(1)
	c.SetReadDeadline(time.Time{})
	if err != nil {
		c.Close()
		return
	}
	var out net.Conn = &peekedConn{Conn: c, r: r}
	if b[0] == 0x16 {
		out = tls.Server(out, s.cfg)
	}
	select {
	case s.conns <- out:
	case <-s.done:
		c.Close()
	}
}

func (s *sniffListener) Accept() (net.Conn, error) {
	select {
	case c := <-s.conns:
		return c, nil
	case err := <-s.errs:
		return nil, err
	case <-s.done:
		return nil, net.ErrClosed
	}
}

func (s *sniffListener) Close() error {
	s.once.Do(func() { close(s.done) })
	return s.Listener.Close()
}

// peekedConn: a connection whose first bytes were read to look at them.
type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (p *peekedConn) Read(b []byte) (int, error) { return p.r.Read(b) }

const nonceEpoch = 300 // seconds a nonce is the address's (the one before still goes)

// nonceFor: the h1 nonce for an address now: 16 hex digits of HMAC-SHA256
// with the relay's secret over the address (an IPv6 address by its /64) and
// the 5 minutes.
func (r *relay) nonceFor(ip string, now time.Time) string {
	return r.nonceAt(ip, now.Unix()/nonceEpoch)
}

func (r *relay) nonceAt(ip string, epoch int64) string {
	mac := hmac.New(sha256.New, r.nonce)
	fmt.Fprintf(mac, "%s\x00%d", addrKey(ip), epoch)
	return hex.EncodeToString(mac.Sum(nil)[:8])
}

// regKey: a REG's or BYE's key field (f[1]): the players' key itself (older
// MiSTers, Mesen), or "h1:<nonce>:<mac>": the mac is the first 16 bytes of
// HMAC-SHA256 with the key over the nonce, a tab and the packet without its
// key field ("<nonce>\tNPS1 REG\t<room>\t..."), the nonce the server's for
// this address now or 5 minutes before. stale: a right mac over another
// nonce (the MiSTer's first, or one played again from elsewhere): it is told
// this address's own.
func (r *relay) regKey(f []string, ip string, now time.Time) (ok, stale bool) {
	if subtle.ConstantTimeCompare([]byte(f[1]), []byte(r.key)) == 1 {
		return true, false
	}
	p := strings.Split(f[1], ":")
	if len(p) != 3 || p[0] != "h1" || !isHex(p[1], 16) || !hmac.Equal([]byte(f[1]), []byte(regMAC(f, r.key, p[1]))) {
		return false, false
	}
	e := now.Unix() / nonceEpoch
	if subtle.ConstantTimeCompare([]byte(p[1]), []byte(r.nonceAt(ip, e))) == 1 ||
		subtle.ConstantTimeCompare([]byte(p[1]), []byte(r.nonceAt(ip, e-1))) == 1 {
		return true, false
	}
	return false, true
}

// regMAC: the key field "h1:<nonce>:<mac>" for a packet's fields (a MiSTer's
// REG, the tests).
func regMAC(f []string, key, nonce string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(nonce + "\tNPS1 " + f[0]))
	for _, x := range f[2:] {
		mac.Write([]byte("\t" + x))
	}
	return "h1:" + nonce + ":" + hex.EncodeToString(mac.Sum(nil)[:16])
}
