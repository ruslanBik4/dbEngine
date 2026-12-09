// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !unix

package main

import "os"

// protocolOutput is stdout; the logs of dbEngine are turned off instead
// (status logs in main), since stdout cannot be moved here.
func protocolOutput() (*os.File, error) {
	return os.Stdout, nil
}
