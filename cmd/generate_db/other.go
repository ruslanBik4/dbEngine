// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/ruslanBik4/logs"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/generators/cpp"
	"github.com/ruslanBik4/dbEngine/generators/csharp"
	"github.com/ruslanBik4/dbEngine/generators/kotlin"
	"github.com/ruslanBik4/dbEngine/generators/proto"
	"github.com/ruslanBik4/dbEngine/generators/python"
	"github.com/ruslanBik4/dbEngine/generators/rust"
	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// generateOther writes code for -lang csharp, rust, kotlin, cpp, python or proto.
func generateOther(db *dbEngine.DB, dst string) error {
	driver := map[string]string{
		"postgres": schema.Postgres, "postgresql": schema.Postgres, "mysql": schema.MySQL, "mariadb": schema.MySQL,
		"sqlite": schema.SQLite, "sqlite3": schema.SQLite, "oracle": schema.Oracle,
	}[*fDriver]

	s, err := schema.FromDB(context.Background(), db, driver)
	if err != nil {
		return err
	}

	pkg := *fPackage
	if pkg == "" {
		pkg = filepath.Base(filepath.Clean(dst))
	}

	switch *fLang {
	case "csharp", "cs", "c#":
		err = csharp.Generate(s, csharp.Options{Dst: dst, Namespace: pkg})
	case "rust", "rs":
		err = rust.Generate(s, rust.Options{Dst: dst})
	case "kotlin", "kt":
		err = kotlin.Generate(s, kotlin.Options{Dst: dst, Package: pkg})
	case "cpp", "c++":
		err = cpp.Generate(s, cpp.Options{Dst: dst, Namespace: schema.Snake(pkg)})
	case "python", "py":
		err = python.Generate(s, python.Options{Dst: dst})
	case "proto", "protobuf", "grpc", "connect":
		transport := *fTransport
		if *fLang == "connect" {
			transport = proto.Connect
		}
		err = proto.Generate(s, proto.Options{Dst: dst, Package: *fPackage, Module: *fModule, Transport: transport})
	default:
		return fmt.Errorf("unknown -lang %q: use go, csharp, rust, kotlin, cpp, python or proto", *fLang)
	}
	if err != nil {
		return err
	}

	logs.StatusLog("generated %s code for %d tables into %s", *fLang, len(s.Tables), dst)

	return nil
}
