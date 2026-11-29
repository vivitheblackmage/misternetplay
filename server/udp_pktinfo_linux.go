//go:build linux

package main

import (
	"net"
	"syscall"
	"unsafe"
)

// enablePktinfo asks the system for each packet's local address: IPv4's
// IP_PKTINFO (also for IPv4 on a dual-stack socket) and IPv6's.
func enablePktinfo(c *net.UDPConn) error {
	rc, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var e4, e6 error
	if err := rc.Control(func(fd uintptr) {
		e4 = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_PKTINFO, 1)
		e6 = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IPV6, syscall.IPV6_RECVPKTINFO, 1)
	}); err != nil {
		return err
	}
	if e4 != nil && e6 != nil {
		return e4
	}
	return nil
}

// pktinfoDst: the local address in a packet's control messages, nil when none.
func pktinfoDst(oob []byte) net.IP {
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return nil
	}
	for _, m := range msgs {
		switch {
		case m.Header.Level == syscall.IPPROTO_IP && m.Header.Type == syscall.IP_PKTINFO && len(m.Data) >= 12:
			// in_pktinfo: the interface, spec_dst, then the header's destination
			return net.IPv4(m.Data[8], m.Data[9], m.Data[10], m.Data[11])
		case m.Header.Level == syscall.IPPROTO_IPV6 && m.Header.Type == syscall.IPV6_PKTINFO && len(m.Data) >= 20:
			// in6_pktinfo: the address, then the interface
			return net.IP(append([]byte(nil), m.Data[:16]...))
		}
	}
	return nil
}

// pktinfoSrc: the control message that sends from ip (IPv4, also to an IPv4
// player on a dual-stack socket, or IPv6).
func pktinfoSrc(ip net.IP) []byte {
	if v4 := ip.To4(); v4 != nil {
		b := make([]byte, syscall.CmsgSpace(12))
		h := (*syscall.Cmsghdr)(unsafe.Pointer(&b[0]))
		h.Level, h.Type = syscall.IPPROTO_IP, syscall.IP_PKTINFO
		h.SetLen(syscall.CmsgLen(12))
		copy(b[syscall.CmsgLen(0)+4:], v4) // spec_dst: the source
		return b
	}
	b := make([]byte, syscall.CmsgSpace(20))
	h := (*syscall.Cmsghdr)(unsafe.Pointer(&b[0]))
	h.Level, h.Type = syscall.IPPROTO_IPV6, syscall.IPV6_PKTINFO
	h.SetLen(syscall.CmsgLen(20))
	copy(b[syscall.CmsgLen(0):], ip.To16())
	return b
}
