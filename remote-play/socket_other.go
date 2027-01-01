//go:build !linux

package main

import (
	"errors"
	"syscall"
)

func bindTail(string, string, syscall.RawConn) error { return errors.New("the relay requires Linux") }
