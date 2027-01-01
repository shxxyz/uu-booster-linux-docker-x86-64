package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"
)

type config struct {
	listen, lan, ps5 netip.Addr
	allowed          map[netip.Addr]bool
}

var tailnet = netip.MustParsePrefix("100.64.0.0/10")

func readConfig() (config, error) {
	c := config{allowed: make(map[netip.Addr]bool)}
	for name, field := range map[string]*netip.Addr{
		"REMOTE_PLAY_LISTEN_IP": &c.listen,
		"REMOTE_PLAY_LAN_IP":    &c.lan,
		"REMOTE_PLAY_PS5_IP":    &c.ps5,
	} {
		ip, err := netip.ParseAddr(os.Getenv(name))
		if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() {
			return c, fmt.Errorf("%s must be a unicast IPv4 address", name)
		}
		*field = ip
	}
	if !tailnet.Contains(c.listen) {
		return c, errors.New("REMOTE_PLAY_LISTEN_IP must be a Tailscale IPv4 address")
	}
	if c.lan == c.ps5 || tailnet.Contains(c.lan) || tailnet.Contains(c.ps5) {
		return c, errors.New("LAN and PS5 must have distinct non-Tailscale addresses")
	}
	for _, raw := range strings.Split(os.Getenv("REMOTE_PLAY_ALLOWED_IPS"), ",") {
		ip, err := netip.ParseAddr(strings.TrimSpace(raw))
		if err != nil || !tailnet.Contains(ip) || ip == c.listen {
			return c, errors.New("REMOTE_PLAY_ALLOWED_IPS requires a comma-separated list of Tailscale client IPv4 addresses")
		}
		c.allowed[ip] = true
	}
	return c, nil
}

func (c config) checkInterfaces() error {
	interfaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	var tailOK, lanOK bool
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return err
		}
		for _, addr := range addrs {
			prefix, err := netip.ParsePrefix(addr.String())
			if err != nil || !prefix.Addr().Is4() {
				continue
			}
			switch prefix.Addr() {
			case c.listen:
				tailOK = iface.Name == "tailscale0"
			case c.ps5:
				return errors.New("PS5 address belongs to the server")
			case c.lan:
				// Reject a network or broadcast address as the forwarding target.
				if iface.Name != "tailscale0" && prefix.Contains(c.ps5) && prefix.Bits() <= 30 {
					hostMask := uint32(0xffffffff) >> prefix.Bits()
					a := c.ps5.As4()
					host := binary.BigEndian.Uint32(a[:]) & hostMask
					lanOK = host != 0 && host != hostMask
				}
			}
		}
	}
	if !tailOK {
		return errors.New("REMOTE_PLAY_LISTEN_IP is not assigned to tailscale0")
	}
	if !lanOK {
		return errors.New("REMOTE_PLAY_LAN_IP must be local and PS5 must be a host on its subnet")
	}
	return nil
}

const readyFile = "/run/ready"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "health" {
		if _, err := os.Stat(readyFile); err != nil {
			os.Exit(1)
		}
		return
	}
	c, err := readConfig()
	if err != nil {
		log.Fatal(err)
	}
	if err := c.checkInterfaces(); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "check" {
		return
	}
	if len(os.Args) != 1 {
		log.Fatal("usage: relay [check|health]")
	}
	// Apply the interface restriction before bind, including queued packets.
	lc := net.ListenConfig{Control: bindTail}
	tcp, err := lc.Listen(context.Background(), "tcp4", netip.AddrPortFrom(c.listen, 9295).String())
	if err != nil {
		log.Fatal(err)
	}
	failures := make(chan error, 4)
	for _, port := range []uint16{9302, 9297, 9296} {
		front, err := lc.ListenPacket(context.Background(), "udp4", netip.AddrPortFrom(c.listen, port).String())
		if err != nil {
			log.Fatal(err)
		}
		go func() { failures <- c.serveUDP(front.(*net.UDPConn), port, 90*time.Second) }()
	}
	go func() { failures <- c.serveTCP(tcp.(*net.TCPListener), 9295) }()
	if err := os.WriteFile(readyFile, nil, 0600); err != nil {
		log.Fatal(err)
	}
	log.Print("PS5 relay ready on tailscale0: TCP 9295, UDP 9296/9297/9302")
	log.Fatal(<-failures)
}
