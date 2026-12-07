// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package mock holds testify-based stand-ins for dbEngine connections, tables
// and routines, for unit tests that must not touch a database. For checking
// generated SQL without mocks see dbEngine.NewTableString.
package mock
