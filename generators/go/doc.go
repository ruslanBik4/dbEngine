// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package _go generates a typed Go package from a database schema read by
// dbEngine: database.go with a Database type (connection, type registration,
// a constructor per table and a method per stored function) and one file per
// table with a record struct, scanners and Insert/Update/Upsert/Select helpers.
//
// The command github.com/ruslanBik4/dbEngine/cmd/generate_db wraps it:
//
//	go run github.com/ruslanBik4/dbEngine/cmd/generate_db -db_url "$DATABASE_URL" -dst_path ./db
//
// Settings come from creator.yaml (see CfgCreator):
//
//	dst: ./db            # output directory; existing *.go files there are removed
//	excluded:            # regexps of tables/routines to skip
//	  - ^tmp_
package _go
