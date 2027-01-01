package main

import (
	"io"
	"net"
	"net/netip"
	"sync"
	"time"
)

const maxFlows = 32

func (c config) serveTCP(listener *net.TCPListener, port uint16) error {
	slots := make(chan struct{}, maxFlows)
	for {
		client, err := listener.AcceptTCP()
		if err != nil {
			return err
		}
		if !c.allowed[client.RemoteAddr().(*net.TCPAddr).AddrPort().Addr()] {
			client.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				defer client.Close()
				dial := net.Dialer{LocalAddr: net.TCPAddrFromAddrPort(netip.AddrPortFrom(c.lan, 0)), Timeout: 5 * time.Second}
				conn, err := dial.Dial("tcp4", netip.AddrPortFrom(c.ps5, port).String())
				if err != nil {
					return
				}
				defer conn.Close()
				console := conn.(*net.TCPConn)
				done := make(chan struct{}, 2)
				pipe := func(dst, src *net.TCPConn) {
					io.Copy(dst, src)
					dst.CloseWrite()
					done <- struct{}{}
				}
				go pipe(console, client)
				go pipe(client, console)
				<-done
				// Let a half-closed session finish without holding a slot forever.
				select {
				case <-done:
				case <-time.After(10 * time.Second):
				}
			}()
		default:
			client.Close()
		}
	}
}

func udpAddr(ip netip.Addr, port uint16) *net.UDPAddr {
	return net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, port))
}

// One connected LAN socket per (service port, client IP, client port).
// Each direction refreshes its idle deadline, including one-way video.
func (c config) serveUDP(front *net.UDPConn, port uint16, idle time.Duration) error {
	var mu sync.Mutex
	flows := make(map[netip.AddrPort]*net.UDPConn)
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, s := range flows {
			s.Close()
		}
	}()
	reply := func(client netip.AddrPort, s *net.UDPConn) {
		defer func() {
			mu.Lock()
			defer mu.Unlock()
			delete(flows, client)
			s.Close()
		}()
		var data [65535]byte
		for {
			s.SetReadDeadline(time.Now().Add(idle))
			n, err := s.Read(data[:])
			if err != nil {
				return
			}
			if _, err = front.WriteToUDPAddrPort(data[:n], client); err != nil {
				return
			}
		}
	}
	var data [65535]byte
	for {
		n, client, err := front.ReadFromUDPAddrPort(data[:])
		if err != nil {
			return err
		}
		if !c.allowed[client.Addr()] {
			continue
		}
		mu.Lock()
		s := flows[client]
		if s == nil && len(flows) < maxFlows {
			s, err = net.DialUDP("udp4", udpAddr(c.lan, 0), udpAddr(c.ps5, port))
			if err == nil {
				flows[client] = s
				go reply(client, s)
			}
		}
		mu.Unlock()
		if s != nil {
			s.SetReadDeadline(time.Now().Add(idle))
			if _, err = s.Write(data[:n]); err != nil {
				s.Close()
			}
		}
	}
}
