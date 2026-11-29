package main

import (
	"net"
	"sync"
	"time"
)

// udpConn is the relay's socket. It answers each player from the local
// address the player sent to: a server with two addresses on one network
// (the Pi with two network cards, .29 and .30, 2026-11-24) otherwise answers
// from the one the system picks, and a MiSTer that asked the other drops it
// (Main's socket is connected to the address it asked, as NAT's mapping is).
// Where the system cannot tell or set the address (pktinfo false: not
// Linux), it answers as before.
type udpConn struct {
	c       *net.UDPConn
	pktinfo bool
	oob     []byte // the reader's (one goroutine)
	mu      sync.Mutex
	local   map[string]udpLocal // a player's address: the local address it sent to last
}

type udpLocal struct {
	ip   net.IP
	seen time.Time
}

// udpLocalMax: players remembered at most (a flood of new addresses cannot
// grow the map; past it, answers go out as the system picks)
const udpLocalMax = 65536

func newUDPConn(c *net.UDPConn) *udpConn {
	if c == nil {
		return nil
	}
	u := &udpConn{c: c, oob: make([]byte, 256), local: map[string]udpLocal{}}
	u.pktinfo = enablePktinfo(c) == nil
	return u
}

// read: a packet and its sender; the local address it came to is kept for
// the answers.
func (u *udpConn) read(buf []byte, now time.Time) (int, *net.UDPAddr, error) {
	if !u.pktinfo {
		return u.c.ReadFromUDP(buf)
	}
	n, oobn, _, from, err := u.c.ReadMsgUDP(buf, u.oob)
	if err != nil || from == nil {
		return n, from, err
	}
	if ip := pktinfoDst(u.oob[:oobn]); ip != nil {
		k := from.String()
		u.mu.Lock()
		if _, ok := u.local[k]; ok || len(u.local) < udpLocalMax {
			u.local[k] = udpLocal{ip, now}
		}
		u.mu.Unlock()
	}
	return n, from, nil
}

// write: to a player, from the local address it sent to last (else as the
// system picks).
func (u *udpConn) write(b []byte, to *net.UDPAddr) {
	if u == nil || to == nil {
		return
	}
	if u.pktinfo {
		u.mu.Lock()
		l, ok := u.local[to.String()]
		u.mu.Unlock()
		if ok {
			if _, _, err := u.c.WriteMsgUDP(b, pktinfoSrc(l.ip), to); err == nil {
				return
			}
		}
	}
	u.c.WriteToUDP(b, to)
}

// sweep forgets the players not heard from for longer than max.
func (u *udpConn) sweep(now time.Time, max time.Duration) {
	if u == nil {
		return
	}
	u.mu.Lock()
	for k, l := range u.local {
		if now.Sub(l.seen) > max {
			delete(u.local, k)
		}
	}
	u.mu.Unlock()
}
