// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// dbEngine codegen desktop: turn a database design (DBML, Mermaid, Prisma, D2),
// CREATE TABLE statements or a live database into DDL and data-access code for
// C#, Rust, Kotlin, C++ and Python, offline, on Windows, macOS and Linux.
package main

import (
	"embed"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:                    "dbEngine codegen",
		Width:                    1280,
		Height:                   860,
		MinWidth:                 900,
		MinHeight:                600,
		AssetServer:              &assetserver.Options{Assets: assets},
		BackgroundColour:         &options.RGBA{R: 248, G: 250, B: 252, A: 255},
		OnStartup:                app.startup,
		Bind:                     []any{app},
		EnableDefaultContextMenu: true, // copy and paste in the text fields
		Mac: &mac.Options{
			About: &mac.AboutInfo{Title: "dbEngine codegen", Message: "Guild of Modern Crafts · gomc.dev", Icon: icon},
		},
		Windows: &windows.Options{WebviewIsTransparent: false},
		Linux:   &linux.Options{Icon: icon, ProgramName: "dbengine-codegen"},
	})
	if err != nil {
		println("dbengine-codegen:", err.Error())
		os.Exit(1)
	}
}
