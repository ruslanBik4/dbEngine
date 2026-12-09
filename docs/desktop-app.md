# dbEngine codegen desktop app

A desktop app for Windows, macOS and Linux that does what the [codegen page](https://gomc.dev/codegen.html)
does, but offline and with your own databases. It turns:

- a **design** (DBML, Mermaid erDiagram, Prisma, D2): see [From a design](design-import.md);
- **CREATE TABLE** statements;
- a **live database** (PostgreSQL, MySQL, MariaDB, SQLite, Oracle)

into `CREATE TABLE` DDL for the chosen database, a preview of the tables, and data-access code in
C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) and Python (DB-API). It can also write
dbEngine migration files (`cfg/DB`). The interface is in Ukrainian and English.

The code is in [`apps/desktop`](../apps/desktop): a [Wails](https://wails.io) v2 app. The Go side (`app.go`) calls
`codegenapi`, `generators/design` and `livedb`; the window is one HTML file (`frontend/dist/index.html`) styled like
gomc.dev, with no network resources. It is a nested
module, so the main module does not depend on Wails.

|                |                                                                         |
|----------------|-------------------------------------------------------------------------|
| App ID         | `dev.gomc.DbEngineCodegen` (Flathub, Snap `common-id`, macOS bundle ID) |
| Name           | dbEngine codegen                                                        |
| Publisher      | Guild of Modern Crafts / Артель сучасних ремесел                        |
| Category       | Developer tools                                                         |
| Privacy policy | https://gomc.dev/privacy.html (in `www/` of gozaurus)                   |
| Support        | https://gomc.dev/codegen.html#contact, gomc.official@gmail.com          |
| Price          | Free                                                                    |

## Build and run

```sh
cd apps/desktop
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2
wails dev                                   # live window, reloads on change
wails build                                 # build/bin/: .exe, .app or the Linux binary
wails build -tags webkit2_41                # Linux with WebKitGTK 4.1 (Ubuntu 24.04+, Fedora, GNOME runtime)
go test -tags webkit2_41 ./...
```

Without the Wails CLI: `go build -tags desktop,production,webkit2_41 .` (Linux needs
`libgtk-3-dev libwebkit2gtk-4.1-dev`; Windows needs the WebView2 runtime, which Windows 10 and
11 have).

`DBENGINE_CODEGEN_DEMO="lang=en&database=mysql&run=preview&tab=ddl"` starts the window in a given
state; the store screenshots in [`packaging/screenshots`](../apps/desktop/packaging/screenshots)
are made that way.

## Releases

The workflow `release desktop app` (`.github/workflows/release-desktop.yml`) runs on every `v*`
tag and attaches to the GitHub release:

| File                                           | For                                                           |
|------------------------------------------------|---------------------------------------------------------------|
| `dbengine-codegen_linux_amd64.tar.gz`          | direct download (binary, `.desktop`, AppStream file, icon)    |
| `dbengine-codegen-vendor.tar.gz`               | the Go modules for the offline Flathub build                  |
| `dbengine-codegen_windows_amd64.zip`           | direct download                                               |
| `dbengine-codegen_windows_amd64-installer.exe` | installer (NSIS); Microsoft Store EXE submission              |
| `dbengine-codegen_windows_x64.msix`            | Microsoft Store upload                                        |
| `dbengine-codegen_macos_universal.zip`         | direct download (unsigned: right-click → Open the first time) |
| `dbengine-codegen_macos_appstore.pkg`          | Mac App Store, when the Apple secrets are set                 |
| `SHA256SUMS-desktop`                           | checksums                                                     |

Before a release, set the version in `apps/desktop/wails.json` (`productVersion`),
`snap/snapcraft.yaml`, the Flatpak manifest and the `<releases>` of the AppStream file.

## Getting into the stores

What you need, once:

| Store           | Account                                                                       | Cost          | Review                                    |
|-----------------|-------------------------------------------------------------------------------|---------------|-------------------------------------------|
| Snap Store      | Ubuntu One account at [snapcraft.io](https://snapcraft.io)                    | free          | automatic for strict snaps, minutes       |
| Flathub         | GitHub account                                                                | free          | by Flathub reviewers, days to a few weeks |
| Microsoft Store | [Partner Center](https://storedeveloper.microsoft.com), individual or company | free          | about 1–3 days                            |
| Mac App Store   | [Apple Developer Program](https://developer.apple.com/programs/)              | 99 USD a year | about 1–3 days                            |

Microsoft asks individual developers for an ID and a selfie; Apple needs a Mac with Xcode to
create the certificates.

### Snap Store

```sh
sudo snap install snapcraft --classic
snapcraft login
snapcraft register dbengine-codegen        # reserves the name
cd apps/desktop
snapcraft                                  # builds from the git tag of snap/snapcraft.yaml's version
snapcraft upload --release=stable dbengine-codegen_1.2.29_amd64.snap
```

Without Linux at hand: `snapcraft remote-build` builds amd64 and arm64 on Launchpad. Then fill in
the listing at snapcraft.io/dbengine-codegen/listing (screenshots from `packaging/screenshots`,
the text below).

### Flathub

1. Prove you own gomc.dev: in the Flathub developer portal choose "Verify app" and put the token
   it gives into `https://gomc.dev/.well-known/org.flathub.VerifiedApps.txt` (in `www/` of
   gozaurus). The `dev.gomc.` prefix of the app ID belongs to that domain.
2. After tagging, fill in two values of `apps/desktop/packaging/flatpak/dev.gomc.DbEngineCodegen.yml`:
   `commit` (`git rev-parse v1.2.29^{commit}`) and the `sha256` of
   `dbengine-codegen-vendor.tar.gz` (from `SHA256SUMS-desktop`).
3. Check it locally on any Linux:
   ```sh
   flatpak install flathub org.gnome.Platform//50 org.gnome.Sdk//50 org.flatpak.Builder
   flatpak run org.flatpak.Builder --force-clean --user --install --install-deps-from=flathub \
       build-dir apps/desktop/packaging/flatpak/dev.gomc.DbEngineCodegen.yml
   flatpak run dev.gomc.DbEngineCodegen
   flatpak run --command=flatpak-builder-lint org.flatpak.Builder manifest apps/desktop/packaging/flatpak/dev.gomc.DbEngineCodegen.yml
   ```
4. Fork [flathub/flathub](https://github.com/flathub/flathub), branch from `new-pr`, add the
   manifest as `dev.gomc.DbEngineCodegen.yml`, and open a pull request against `new-pr` titled
   "Add dev.gomc.DbEngineCodegen". Reviewers may ask to narrow `--filesystem=home` (it is there
   for output folders and SQLite files the user picks) or to generate the Go sources with
   `flatpak-go-mod` instead of the vendor archive.
5. Once merged, Flathub gives you the `flathub/dev.gomc.DbEngineCodegen` repository: later
   versions are pull requests there.

### Microsoft Store

1. Create the account in Partner Center, then **Apps and games → New product → MSIX or PWA app**
   and reserve the name "dbEngine codegen".
2. On **Product identity** copy `Package/Identity/Name` and `Package/Identity/Publisher` into the
   GitHub secrets `MSSTORE_IDENTITY_NAME` and `MSSTORE_PUBLISHER`, and check that
   `PublisherDisplayName` in `packaging/windows/AppxManifest.xml` is the publisher name shown
   there. Run the workflow again (Actions → release desktop app → Run workflow, with the tag).
3. Start a submission: pricing **Free**, category **Developer tools**, privacy policy URL, age
   rating questionnaire (no user content, no data collection), then upload
   `dbengine-codegen_windows_x64.msix` from the release. The Store signs the package itself.
4. The `runFullTrust` capability needs a short justification: "A Win32 desktop app (Wails/WebView2)
   that reads and writes files the user picks and connects to the user's database servers."
5. Store listing: the text below, at least one screenshot 1366×768 or larger (the 1440×900 ones
   fit), and the 300×300 logo (`packaging/windows/Assets/LargeTile.png` works as a start).

### Windows installer return codes

The Microsoft Store asks for these when the app is submitted as an **EXE** (the installer
`dbengine-codegen_windows_amd64-installer.exe` from the release, made with NSIS by `wails build
-nsis`). Silent install switch: `/S`. An MSIX submission does not need them.

| Code | Meaning                                                                                                                                                         | Store scenario                 |
|------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------|--------------------------------|
| 0    | Installed (or updated) successfully                                                                                                                             | Installation successful        |
| 1    | The user cancelled the installation                                                                                                                             | Installation cancelled by user |
| 2    | The installer stopped because of an error: a file could not be written, the disk is full, or the WebView2 runtime could not be installed (it needs the network) | Miscellaneous                  |

No other codes are returned. The installer does not need a reboot, does not check for a
running installation, and replaces an installed version of the app.

### Mac App Store

1. Join the Apple Developer Program. In
   [Certificates, IDs & Profiles](https://developer.apple.com/account/resources):
    - register the App ID `dev.gomc.DbEngineCodegen`;
    - create an **Apple Distribution** and a **Mac Installer Distribution** certificate (from
      Keychain Access requests on your Mac), export both from Keychain Access as `.p12`;
    - create a **Mac App Store Connect** provisioning profile for the App ID.
2. In [App Store Connect](https://appstoreconnect.apple.com) create the app (macOS, bundle ID
   `dev.gomc.DbEngineCodegen`, SKU `dbengine-codegen`), and under **Users and Access → Integrations**
   an API key with the App Manager role.
3. Add the GitHub secrets: `APPLE_APP_CERT_P12`, `APPLE_INSTALLER_CERT_P12` (base64 of the two
   `.p12`: `base64 -i cert.p12 | pbcopy`), `APPLE_CERT_PASSWORD`, `APPLE_PROVISION_PROFILE` (base64
   of the profile), `APPLE_TEAM_NAME` (as in the certificate name: `Your Name (TEAMID)`),
   `ASC_KEY_ID`, `ASC_ISSUER_ID`, `ASC_KEY_P8` (the text of the `.p8` key). The workflow then
   signs with the sandbox entitlements (`packaging/darwin-appstore.entitlements`: sandbox, network
   client, files the user picks), builds the `.pkg` and uploads it.
4. In App Store Connect choose the uploaded build, fill in the listing (text below, screenshots
   1440×900), the privacy questionnaire (**Data Not Collected**), export compliance (no
   non-exempt encryption; `ITSAppUsesNonExemptEncryption` is already in `Info.plist`), and submit
   for review.

In the sandbox the app can open only files and folders the user picks: for SQLite use **Choose a SQLite file…** rather
than typing a path.

## Listing text

**Name:** dbEngine codegen

**Short description (EN):** Turn database designs and DDL into data-access code.

**Короткий опис (UA):** Код доступу до бази даних із дизайну, DDL або живої бази.

**Description (EN):**

> dbEngine codegen turns a database design into tables and code, on your computer.
>
> Start from a design in DBML (dbdiagram.io), Mermaid erDiagram, Prisma or D2, from CREATE TABLE
> statements, or from a live PostgreSQL, MySQL, MariaDB, SQLite or Oracle database. The app writes:
>
> • CREATE TABLE statements for the database you choose, with its own types, keys, enums and
> auto-increment columns
> • models and repositories in C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) and
> Python (DB-API) — find by key, insert, update, delete and upsert with SQL written for that
> database
> • a preview of every table and migration files for the dbEngine Go library
>
> No account, no tracking: designs and code never leave your computer. The app connects only to
> the databases you point it at.

**Опис (UA):**

> dbEngine codegen перетворює дизайн бази даних на таблиці й код — на вашому комп'ютері.
>
> Почніть із дизайну в DBML (dbdiagram.io), Mermaid erDiagram, Prisma чи D2, з інструкцій
> CREATE TABLE або з живої бази PostgreSQL, MySQL, MariaDB, SQLite чи Oracle. Застосунок пише:
>
> • CREATE TABLE для обраної бази з її типами, ключами, переліками та автоінкрементом
> • моделі та репозиторії на C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) і Python
> (DB-API) — читання за ключем, вставка, оновлення, видалення та upsert із SQL саме для цієї бази
> • огляд кожної таблиці та файли міграцій для бібліотеки dbEngine на Go
>
> Без облікового запису і стеження: дизайни та код не залишають ваш комп'ютер. Застосунок
> з'єднується лише з базами, які ви вкажете.

**Keywords:** database, SQL, DDL, DBML, Mermaid, Prisma, code generator, PostgreSQL, MySQL, SQLite,
Oracle, Dapper, sqlx, Kotlin, Python

**Screenshots:** `packaging/screenshots/{ddl,code,tables}-{en,ua}.png`, 1440×900.
