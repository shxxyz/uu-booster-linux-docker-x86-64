package main

import (
	"bytes"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	t.Setenv("REMOTE_PLAY_LISTEN_IP", "100.64.0.1")
	t.Setenv("REMOTE_PLAY_LAN_IP", "192.168.2.10")
	t.Setenv("REMOTE_PLAY_PS5_IP", "192.168.2.20")
	t.Setenv("REMOTE_PLAY_ALLOWED_IPS", "100.64.0.2, 100.64.0.3")
	c, err := readConfig()
	if err != nil || len(c.allowed) != 2 {
		t.Fatal(c, err)
	}
	for name, values := range map[string][]string{
		"REMOTE_PLAY_LISTEN_IP":   {"", "0.0.0.0", "192.168.2.10", "::1"},
		"REMOTE_PLAY_LAN_IP":      {"", "127.0.0.1", "100.64.0.1", "192.168.2.20"},
		"REMOTE_PLAY_PS5_IP":      {"", "255.255.255.255", "100.64.0.1", "192.168.2.10"},
		"REMOTE_PLAY_ALLOWED_IPS": {"", "0.0.0.0", "100.64.0.1", "100.64.0.2,", "100.64.0.0/10", "10.0.0.1", "::ffff:100.64.0.2"},
	} {
		for _, v := range values {
			t.Run(name+"/"+v, func(t *testing.T) {
				t.Setenv(name, v)
				if _, err := readConfig(); err == nil {
					t.Fatal("invalid setting accepted")
				}
			})
		}
	}
}

var loop = netip.MustParseAddr("127.0.0.1")

func localConfig(allow bool) config {
	return config{listen: loop, lan: loop, ps5: loop, allowed: map[netip.Addr]bool{loop: allow}}
}
func udpSocket(t *testing.T) *net.UDPConn {
	t.Helper()
	s, err := net.ListenUDP("udp4", udpAddr(loop, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func recv(t *testing.T, s *net.UDPConn, want []byte) netip.AddrPort {
	t.Helper()
	var buf [65535]byte
	s.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, peer, err := s.ReadFromUDPAddrPort(buf[:])
	if err != nil || !bytes.Equal(buf[:n], want) {
		t.Fatalf("wrong datagram (%d bytes): %v", n, err)
	}
	return peer
}

func TestUDPSeparateClients(t *testing.T) {
	front, ps := udpSocket(t), udpSocket(t)
	a, b := udpSocket(t), udpSocket(t)
	go localConfig(true).serveUDP(front, ps.LocalAddr().(*net.UDPAddr).AddrPort().Port(), time.Minute)
	msg := bytes.Repeat([]byte{1, 2, 3}, 500)
	a.WriteTo(msg, front.LocalAddr())
	first := recv(t, ps, msg)
	a.WriteTo(msg, front.LocalAddr())
	if recv(t, ps, msg) != first {
		t.Fatal("unstable LAN port")
	}
	b.WriteTo(msg, front.LocalAddr())
	second := recv(t, ps, msg)
	if first == second {
		t.Fatal("clients shared a socket")
	}
	ps.WriteToUDPAddrPort([]byte("b"), second)
	ps.WriteToUDPAddrPort([]byte("a"), first)
	recv(t, a, []byte("a"))
	recv(t, b, []byte("b"))
}

func TestUDPDenied(t *testing.T) {
	front, ps, client := udpSocket(t), udpSocket(t), udpSocket(t)
	go localConfig(false).serveUDP(front, ps.LocalAddr().(*net.UDPAddr).AddrPort().Port(), time.Minute)
	if _, err := client.WriteTo([]byte("test"), front.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	ps.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err := ps.ReadFrom(make([]byte, 32)); err == nil || !err.(net.Error).Timeout() {
		t.Fatal("unexpected receive", err)
	}
}

func TestUDPExpires(t *testing.T) {
	front, ps, client := udpSocket(t), udpSocket(t), udpSocket(t)
	go localConfig(true).serveUDP(front, ps.LocalAddr().(*net.UDPAddr).AddrPort().Port(), 50*time.Millisecond)
	msg := []byte("test")
	client.WriteTo(msg, front.LocalAddr())
	first := recv(t, ps, msg)
	time.Sleep(200 * time.Millisecond)
	ps.WriteToUDPAddrPort(msg, first)
	client.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err := client.ReadFrom(make([]byte, 32)); err == nil || !err.(net.Error).Timeout() {
		t.Fatal("flow did not expire", err)
	}
	client.WriteTo(msg, front.LocalAddr())
	peer := recv(t, ps, msg)
	ps.WriteToUDPAddrPort(msg, peer)
	recv(t, client, msg)
}

func listenTCP(t *testing.T) *net.TCPListener {
	t.Helper()
	s, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestTCP(t *testing.T) {
	for _, allow := range []bool{true, false} {
		front, ps := listenTCP(t), listenTCP(t)
		go localConfig(allow).serveTCP(front, ps.Addr().(*net.TCPAddr).AddrPort().Port())
		client, err := net.DialTCP("tcp4", nil, front.Addr().(*net.TCPAddr))
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		client.SetDeadline(time.Now().Add(2 * time.Second))
		if !allow {
			ps.SetDeadline(time.Now().Add(150 * time.Millisecond))
			if _, err := ps.AcceptTCP(); err == nil || !err.(net.Error).Timeout() {
				t.Fatal("unexpected TCP accept", err)
			}
			continue
		}
		ps.SetDeadline(time.Now().Add(2 * time.Second))
		conn, err := ps.AcceptTCP()
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		client.Write([]byte("request"))
		client.CloseWrite()
		if p, err := io.ReadAll(conn); err != nil || string(p) != "request" {
			t.Fatal(string(p), err)
		}
		conn.Write([]byte("response"))
		conn.CloseWrite()
		if p, err := io.ReadAll(client); err != nil || string(p) != "response" {
			t.Fatal(string(p), err)
		}
	}
}
