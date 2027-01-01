package main

import "syscall"

// A first SO_BINDTODEVICE on a fresh socket does not need CAP_NET_RAW on
// modern Linux. Fail closed on kernels that reject it.
func bindTail(network, _ string, raw syscall.RawConn) error {
	var optionErr error
	err := raw.Control(func(fd uintptr) {
		optionErr = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, "tailscale0")
		if optionErr == nil && network == "udp4" {
			// Allow IPv4 fragmentation for datagrams exceeding the tunnel MTU.
			optionErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MTU_DISCOVER, syscall.IP_PMTUDISC_DONT)
		}
	})
	if err != nil {
		return err
	}
	return optionErr
}
