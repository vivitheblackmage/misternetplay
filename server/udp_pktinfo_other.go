//go:build !linux

package main

import (
	"errors"
	"net"
)

// Without IP_PKTINFO (not Linux) the relay answers as the system picks.
func enablePktinfo(*net.UDPConn) error { return errors.New("no IP_PKTINFO") }
func pktinfoDst([]byte) net.IP         { return nil }
func pktinfoSrc(net.IP) []byte         { return nil }
