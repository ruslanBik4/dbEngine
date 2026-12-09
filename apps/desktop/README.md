# dbEngine codegen — desktop app

Designs (DBML, Mermaid, Prisma, D2), `CREATE TABLE` statements or a live database → DDL for
PostgreSQL, MySQL/MariaDB, SQLite or Oracle and data-access code in C#, Rust, Kotlin, C++ and
Python. Offline, Ukrainian and English. A [Wails](https://wails.io) v2 app over `codegenapi`,
`generators/design` and `livedb`.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2
wails dev                       # or: wails build  (-tags webkit2_41 on current Linux)
go test -tags webkit2_41 ./...
```

| Path                                     |                                                                                                                           |
|------------------------------------------|---------------------------------------------------------------------------------------------------------------------------|
| `app.go`                                 | the methods the window calls: `Preview`, `Generate`, `OpenFile`, `ChooseSQLite`, `SaveFiles`, `SaveDDL`, `SaveMigrations` |
| `frontend/dist/index.html`               | the whole window: HTML, CSS, JS, both languages                                                                           |
| `build/darwin/Info.plist`                | macOS bundle (ID `dev.gomc.DbEngineCodegen`)                                                                              |
| `packaging/linux`                        | `.desktop`, AppStream metadata, icons                                                                                     |
| `packaging/flatpak`                      | Flathub manifest                                                                                                          |
| `snap/snapcraft.yaml`                    | Snap Store                                                                                                                |
| `packaging/windows`                      | MSIX manifest and tiles for the Microsoft Store                                                                           |
| `packaging/darwin-appstore.entitlements` | Mac App Store sandbox                                                                                                     |
| `packaging/screenshots`                  | store screenshots, 1440×900                                                                                               |

Releases and store submissions: [docs/desktop-app.md](../../docs/desktop-app.md).
