// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build unix

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// protocolOutput keeps the real stdout for the protocol and points file
// descriptor 1 at stderr, so logs printed to stdout by any package cannot
// break the stream of JSON-RPC messages.
func protocolOutput() (*os.File, error) {
	fd, err := unix.Dup(int(os.Stdout.Fd()))
	if err != nil {
		return nil, err
	}
	if err := unix.Dup2(int(os.Stderr.Fd()), int(os.Stdout.Fd())); err != nil {
		return nil, err
	}

	return os.NewFile(uintptr(fd), "protocol"), nil
}
