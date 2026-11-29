package main

import (
	"net"
	"runtime"
	"testing"
	"time"
)

// A server on all its addresses answers a player from the one the player
// sent to: a player asking 127.0.0.2 on a socket connected to it (as Main's,
// and as NAT's mapping) drops an answer from 127.0.0.1. The Pi with two
// network cards (.29 and .30) did that before (2026-11-24).
func TestUDPAnswersFromTheAddressAsked(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("IP_PKTINFO: Linux only")
	}
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	u := newUDPConn(conn)
	if !u.pktinfo {
		t.Fatal("no IP_PKTINFO on this socket")
	}
	go func() {
		buf := make([]byte, 100)
		for {
			n, from, err := u.read(buf, time.Now())
			if err != nil {
				return
			}
			u.write(append([]byte("re "), buf[:n]...), from)
		}
	}()
	port := conn.LocalAddr().(*net.UDPAddr).Port
	for _, ip := range []net.IP{net.IPv4(127, 0, 0, 1), net.IPv4(127, 0, 0, 2)} {
		c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: ip, Port: port})
		if err != nil {
			t.Fatal(err)
		}
		c.Write([]byte("hello"))
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 100)
		n, err := c.Read(buf)
		c.Close()
		if err != nil || string(buf[:n]) != "re hello" {
			t.Errorf("asked %v: %q, %v", ip, buf[:n], err)
		}
	}
	// players not heard from are forgotten; a nil socket (the tests' relays) is quiet
	u.sweep(time.Now().Add(time.Hour), time.Minute)
	if len(u.local) != 0 {
		t.Errorf("%d players kept", len(u.local))
	}
	var none *udpConn
	none.write([]byte("x"), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9})
	none.sweep(time.Now(), time.Minute)
}
