// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package csv exposes a CSV file as a read-only dbEngine.Table (the header row
// becomes the columns) and provides CsvReader, which streams a CSV file into
// an existing database table through psql.Conn.CopyCSV (COPY FROM STDIN).
package csv
