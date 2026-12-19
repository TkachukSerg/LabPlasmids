# Lab Plasmids

**English** | [Русский](README.ru.md)

Lab Plasmids is a desktop application for keeping a laboratory's plasmid collection: record descriptions, origins, storage locations, stock amounts, and links to electronic lab notebook (ELN) materials. It is built with [Fyne](https://fyne.io/) (a Go GUI toolkit) and keeps everything in a local SQLite database — there is no server, no cloud sync, and no account.

## Features

- Create, edit, duplicate, and delete plasmid records;
- Search by one or two criteria with `AND`/`OR` combination and `NOT` negation, plus column sorting;
- Table view of the main fields and detail cards for the selected record;
- Stock accounting: a **Consume** flow and direct stock edits, both recorded in an automatic ledger with delta and resulting amount;
- Per-record stock history (up to the latest 200 entries);
- An ELN folder URL per record, plus named ELN links (datasheet / protocol / result / other) that open in the system browser;
- Import from CSV, XLSX, JSON, and YAML; export to CSV, JSON, and YAML;
- Import modes for records that already exist: update in place or insert renamed copies;
- PDF labels with QR codes on A4 sheets;
- Managed local DNA attachments (`.gb`, `.gbk`, `.fa`, `.fasta`, `.fna`) opened in the external read-only viewer [PlasmidViewer_3](https://github.com/TkachukSerg/PlasmidViewer_3) (see below);
- Consistent SQLite backup and restore into a new file.

## Technology

- Go (the module declares `go 1.24` in `go.mod`);
- Fyne v2.8.2;
- `modernc.org/sqlite` — a pure-Go SQLite driver (no CGO for the database itself);
- Excelize (XLSX), `gopkg.in/yaml.v3`, gofpdf and go-qrcode (PDF labels).

## Getting started

### Prerequisites

- A Go toolchain as declared in `go.mod` (currently `go 1.24`); the dependencies require no newer toolchain (at most Go 1.22).
- On Linux, Fyne builds with CGO and needs gcc plus the native OpenGL development libraries. The GLFW bundled with Fyne compiles both its X11 and Wayland backends by default, so the native development libraries for both backends are required:

  ```bash
  sudo apt-get install -y libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev
  ```

- The repository's CI (`.github/workflows/ci.yml`) verifies the Linux build and tests only. Builds on other platforms rely on Fyne's and Go's own platform support and are not verified by this repository.

### Build and run

```bash
go test ./...             # optional: run the test suite
go build ./cmd/lab-plasmids
go run ./cmd/lab-plasmids
```

### Quick run with the demo database

The repository ships a demo database at [`examples/lab-plasmids-demo.db`](examples/lab-plasmids-demo.db) with 10 fully synthetic fairy-tale records (Baba Yaga, Koschei, the Firebird, and others), stock ledger history, and dummy ELN links — ideal for Fyne demo screenshots and a first look at the interface. Details: [`examples/README.md`](examples/README.md).

The published database contains no sequences and no attachments, so **View DNA** stays disabled for every demo record.

To keep the repository fixture clean even if edits occur during the demo, run against a temporary copy from the repository root (Linux/macOS):

```bash
demo_dir=$(mktemp -d)
cp examples/lab-plasmids-demo.db "$demo_dir/lab-plasmids-demo.db"
go run ./cmd/lab-plasmids --db "$demo_dir/lab-plasmids-demo.db"
```

### Command-line flags

| Flag | Meaning |
| --- | --- |
| `--db PATH` | Path to the SQLite database file. Default: `<user config dir>/lab-plasmids/plasmids.db` (on Linux, typically `~/.config/lab-plasmids/plasmids.db`). |
| `--help` | Print usage and exit. Works without a graphical environment: it does not open the database and does not create the default database directory. |

Unknown flags or extra positional arguments print an error and the usage text and exit with a non-zero status. An empty `--db` value selects the default location. When embedding the application from Go code, the same path can be passed to `RunApp`.

The database file is created on first launch in the default location. While the application runs, SQLite may keep `-wal`/`-shm` sidecar files next to the database file; back up and move the database as a unit (see «Backup and restore»).

## Main window

The window is arranged top to bottom: a toolbar of icon-only actions, the plasmid table, two detail cards for the selected record, and a status bar.

### Table columns

| Column | Content |
| --- | --- |
| ID | Internal record id (also encoded in label QR codes) |
| Plasmid | Record name |
| Vector | Vector |
| Insert | Insert |
| Stock | Current stock amount (number without unit) |
| Unit | Stock unit (default `µl`) |
| Acquired | Acquisition date (`YYYY-MM-DD`) |
| Location | Storage location |
| Owner | Owner |

### Detail cards

Below the table, two cards describe the selected row:

- **Selected record** — Plasmid, Insert, Vector, Description, Owner, Acquired, Source, and a **View DNA** button (enabled only when the record carries a managed DNA attachment; see «DNA files»);
- **Logistics** — Stock (with unit), Concentration, Storage, Location, Expiration, Plasmid box, Plasmid fridge, Bacteria box, Bacteria fridge.

### Status bar

The left side shows the current view summary: `Total: <count> · Search: <criteria or —> · Sort: <field> ASC|DESC`. The right side holds the **Quick action** dropdown described below.

### Keyboard shortcuts and navigation

| Input | Action |
| --- | --- |
| `F5` | Reload the list (re-run the current search and sort) |
| `Enter` | Edit the selected record |
| `Delete` | Delete the selected record (after confirmation) |
| Double-click a row | Edit that record |

Shortcuts apply when the main window has focus and do not interfere with typing inside dialogs. Clicking a row selects it and updates the detail cards; after a reload the previously selected record stays selected if it is still present in the result set. Closing the window (or choosing **Exit**) asks «Quit the application?» — confirming stops background operations and closes the database cleanly.

The window menu bar contains one menu: **Help → About** (see «License and About»).

## Quick action dropdown

The toolbar carries icon-only versions of the most common actions (search/filter, refresh, add, edit, duplicate, consume, delete, history, labels, ELN, exit). The **Quick action** dropdown in the status bar exposes every action by name, including the ones that are not on the toolbar:

| Item | Effect |
| --- | --- |
| Filter & Sort | Open the search and sort dialog |
| Refresh | Reload the list from the database |
| Add plasmid | Open the add-record dialog |
| Edit selected | Edit the selected record |
| Duplicate selected | Create a copy of the selected record |
| Consume stock | Deduct material from the selected record's stock |
| Delete selected | Delete the selected record (after confirmation) |
| Show history | Show the selected record's stock ledger |
| Print labels | Generate PDF labels for the selected record |
| Open ELN folder | Open the selected record's ELN folder URL in the browser |
| Manage ELN links | Manage the selected record's named ELN links |
| Export CSV / Export YAML / Export JSON | Export records to a file |
| Import CSV / Import Excel / Import YAML / Import JSON | Import records from a file |
| Backup database | Create a consistent snapshot of the database into a new file |
| Restore database | Restore a backup file into a new database file |
| Exit | Quit the application (after confirmation) |

Most record actions require a selected row; without one the application shows a «No row selected» notice.

## Records

### Add and edit

Use the toolbar add/edit actions, `Enter`, or a row double-click. The dialog is titled **Add plasmid** or **Edit ID <n>** and has three tabs:

| Tab | Fields |
| --- | --- |
| Plasmid | Name (required), Vector, Insert, Owner, Generation, Mamm. promoter, Other promoter, Bacterial selection, Other selection, Tag, Feature, Description, Experiment (multi-line), Comment (multi-line) |
| Logistics | Plasmid box, Plasmid fridge, Bacteria box, Bacteria fridge, Stock, Unit, Concentration, Storage, Location, Expiry (YYYY-MM-DD) |
| Files & Metadata | Source, Acquired (YYYY-MM-DD), DNA file (**Choose file…** and status line), Map file, Insert seq file, Extra file, ELN folder (with an **Open** button), Added by, Added on (YYYY-MM-DD), Modified by, Modified on (YYYY-MM-DD), ID user, Notes (multi-line) |

Validation rules:

- **Name** is required;
- **Stock** must be a number ≥ 0; an empty value is stored as `0`; a comma is accepted as the decimal separator;
- Date fields accept `YYYY-MM-DD`; values written with `/` or `.` separators are normalized to `YYYY-MM-DD`;
- **Unit** defaults to `µl` when left empty.

A record is uniquely identified by the combination **name + vector + insert**. Editing an existing record saves by its internal ID. Changing **Stock** in the edit form is allowed; if the value differs from the stored one, the change is recorded in the ledger as an `update` entry with the delta (see «Stock and ledger»).

A file staged with **Choose file…** on the DNA file row is copied into the database only when you press **Save**; pressing **Cancel** copies nothing (see «DNA files»).

### Duplicate

**Duplicate selected** creates a new record named `<name> (copy)` (then `(copy) 2`, `(copy) 3`, … until a free name is found, up to 999 candidates). The original is never modified, and the copy gets its own `create` ledger entry. If the record has a managed DNA attachment, the copy references the same attachment file — the file itself is not copied.

### Delete

**Delete selected** asks «Delete “<name>” (ID <n>)?» and, on confirmation:

- removes the record from the table and clears the selection;
- removes the record's stock ledger entries and ELN links together with it (foreign-key cascade);
- intentionally keeps the record's managed DNA attachment files on disk, because duplicates or other records may reference the same files.

### Stock and ledger

Two ways change stock, and both are written to the ledger automatically:

- **Consume stock** opens the **Consume** dialog with a field labelled `Consume from “<name>” (<unit>)`. Only positive amounts are accepted (a comma is accepted as the decimal separator). The stock is reduced and never goes below zero: if the amount exceeds the current stock, the stock is set to `0` and the ledger records the actual change. A confirmation notice shows the consumed amount.
- **Editing Stock** in the record form writes an `update` ledger entry whenever the stored value changes.

Record creation (manually or by import) writes a `create` ledger entry with the initial stock.

**Show history** opens the **History — <name>** dialog: a monospaced table with columns Date/Time, Action, Delta, After, Note — the latest 200 entries, newest first. The recorded actions are `create`, `update`, and `consume`. Deleting a record removes its history along with the record.

## Search and sort

**Filter & Sort** (toolbar or Quick action) opens a dialog with:

| Control | Options / semantics |
| --- | --- |
| Field 1, Field 2 | `any field`, `name`, `vector`, `insert`, `owner`, `source`, `tag`, `feature`, `notes`, `comment`, `description`, `location`, `bact_sel`, `plasmid_box`, `plasmid_fridge` |
| Text 1, Text 2 | Search text; matching is substring-based and case-insensitive |
| NOT (per criterion) | Excludes records that match that criterion |
| Combine | `AND` or `OR` between the two criteria |
| Sort by | `id`, `name`, `vector`, `insert`, `stock`, `acquired_on`, `location`, `owner`, `source` |
| ASC (ascending) | Sort direction; default view order is `id` ascending |

Use one or two criteria; the second is optional. `any field` searches across name, vector, insert, owner, source, tag, feature, comment, and notes. **Clear search** resets the form; **Apply** re-runs the query and clears the current selection; **Cancel** leaves the view unchanged. The active criteria and sort are summarized in the status bar.

## ELN links

Two complementary mechanisms connect a record to lab-notebook material:

- **ELN folder** — a single URL stored on the record (Files & Metadata tab; the field placeholder suggests a cloud-folder link such as `https://disk.yandex.ru/d/...`). The **Open** button next to the field, or the toolbar/Quick action **Open ELN folder**, opens it in the system's default browser. An empty value or a malformed URL produces a notice instead of an error dialog.
- **Named ELN links** — **Manage ELN links** opens a dialog listing the record's links as `[kind] title`, ordered by kind (datasheet, protocol, result, other) and then by title. Buttons: **Add**, **Edit**, **Delete** (with confirmation), **Go** (opens the selected link in the browser). The link form has Kind (datasheet / protocol / result / other), Title, URL, and Note; Title and URL are required, and the URL must be a valid absolute URI. Within one record, a link is unique by title + URL.

## Import and export

| Format | Import | Export | Import mode choice | Export scope |
| --- | --- | --- | --- | --- |
| CSV | **Import CSV** | **Export CSV** | update-existing or renamed copies | current row or all by filter |
| Excel (`.xlsx` and related) | **Import Excel** | — | update-existing or renamed copies | — |
| JSON | **Import JSON** | **Export JSON** | always update-existing | current row or all by filter |
| YAML (`.yaml`/`.yml`) | **Import YAML** | **Export YAML** | always update-existing | current row or all by filter |

### Exporting

1. Choose the scope: **Current row** (requires a selected record) or **All by filter** (re-runs the current search and sort; exports everything that matches, not only the visible scroll position).
2. Pick a local folder and type a file name in the **Save file** dialog (the proper extension is appended automatically; the default name is `plasmids.<ext>`). If the file already exists, a «Replace file?» confirmation is shown.
3. The write runs as a cancellable background task and finishes with a result notice («Exported <n> records to <path>»). Files are written atomically: the destination is replaced only after the data is fully written, so a cancelled or failed export does not leave a half-written file at the destination (rename-based replacement relies on the host filesystem; it is not guaranteed on non-Unix platforms).

### Importing

CSV and Excel imports first ask for the mode:

- **Update existing records** (checked by default): an incoming row matches an existing record by **name + vector + insert**; only non-empty values from the file overwrite the stored fields, so partially filled rows never erase existing data;
- unchecked: conflicting rows are inserted as renamed copies named `<name> (imported copy)`, `(imported copy) 2`, … (up to 9999 candidates); existing records are never modified.

JSON and YAML imports always use update-existing semantics.

File-format notes:

- **CSV**: a header row is required and must contain a `name` column (header names are case-insensitive); the delimiter (comma or semicolon) is detected automatically; unknown columns are ignored and missing optional columns are treated as empty; the `stock` value must be a non-negative number.
- **Excel**: every sheet is scanned; the first row containing a `name` header acts as the header row, sheets without one are skipped, and the import fails if no sheet has a valid header. The file dialog accepts `.xlsx` and related Excel extensions.
- **JSON**: an array of record objects or a single object, with the same field names as the export format.
- **YAML**: the same structure as the JSON export.

All imports are row-by-row and cancellable. The result dialog reports «new <n>, updated <n>, skipped <n>» plus per-row warnings («Row <n>: <reason>», e.g. a missing name or an invalid stock value). **Cancellation keeps already-committed rows**: a cancelled or failed import may leave earlier rows in the database; the result dialog says «cancelled» and still shows the partial counts, and the list is refreshed afterwards.

Synthetic example of a minimal importable CSV (illustrative data only):

```csv
name,vector,insert,stock,unit,location
pDemo-A,pDemo-Vector,pDemo-Insert,120,µl,Freezer-1
```

## PDF labels

**Print labels** (selected record required) opens a dialog asking for **Copies** (an integer ≥ 1, default `1`). After **Generate** you pick a local folder and file name, and the PDF is produced by a cancellable background task.

The output is A4 portrait with a 3 × 8 grid — 24 labels per page; extra copies continue on new pages. Each label contains:

- title line: `Name [Vector]` (the vector part appears only when set);
- optional lines: `Insert:`, `Res:` (bacterial selection), `Loc:` (location), `Acq:` (acquisition date) — only non-empty values;
- a bottom line: `ID: <id> <stock> <unit>`;
- a QR code on the right encoding the plain-text identifier `plasmid:<id>` (not a URL).

The file is written atomically, like exports.

## DNA files and the external viewer (PlasmidViewer_3)

Plasmid maps open in the external read-only viewer [PlasmidViewer_3](https://github.com/TkachukSerg/PlasmidViewer_3) (Go + Fyne). It is a separate application: this repository does not contain its source code and does not build or install it automatically.

### Installing the viewer

Build the viewer from the PlasmidViewer_3 repository:

```bash
git clone https://github.com/TkachukSerg/PlasmidViewer_3
cd PlasmidViewer_3
go build ./cmd/plasmidviewer   # produces the plasmidviewer executable
```

The application looks for the viewer in this order:

1. the path from the `LAB_PLASMIDS_VIEWER` environment variable (explicit value);
2. a `plasmidviewer` file in the directory next to the lab-plasmids executable (on Windows, `plasmidviewer.exe`);
3. `plasmidviewer` in `PATH` (on Windows, under its `.exe` name).

Each candidate must be an existing regular executable file. The viewer is launched directly via an argument list (`plasmidviewer -file <path>`), without a shell; only one viewer window can be open at a time. After the viewer window closes, focus returns to the main window; if the viewer exits with an error, the application shows a clear message with a short excerpt of its stderr (the excerpt is shown in the dialog only — it is never logged or stored).

### Supported formats

Only local regular files with the extensions `.gb`, `.gbk`, `.fa`, `.fasta`, `.fna` (GenBank and FASTA) are supported. Remote/network sources and non-files are rejected.

### How it works

- In the add/edit form, tab **Files & Metadata**, the **Choose file…** button stages a local file. Staging only remembers the choice: the copy is created exclusively on **Save**; cancelling copies nothing.
- Copies are stored in a private directory next to the selected database: the absolute (canonical) path to the database file with the `.attachments` suffix (for example `…/lab-plasmids/plasmids.db.attachments`). File names are random and opaque (a 32-character hex token with a supported extension); existing attachments are never overwritten.
- The reference to a managed file is stored in the `map_file` field as `attachments/<32-hex-token>.<extension>`. The **View DNA** button on the selected record's card is enabled only for such references. For a record with a managed reference, the **Map file** field in the form is read-only: the attachment can be replaced through **Choose file…** on save.
- If saving the record fails, the just-copied (not yet stored in the database) file is removed. Older attachments are deliberately not deleted on replacement or record deletion: duplicates and other records may use the same reference.
- Existing (legacy) `map_file` values — arbitrary text, paths, or URLs from imports — are not managed: they are kept as-is, never resolved to a path, never copied, downloaded, or executed; **View DNA** is disabled for them (a notice explains that no managed DNA file is attached).
- If the attached file is missing, the viewer is not found, or the viewer fails, the application shows a clear message and does not lose the main window.

### Backup, archive, and transfer limitations

A database snapshot (**Backup database**), CSV/JSON/YAML exports, and restore **do not include** attachment files: the SQLite database stores only the text reference `attachments/<name>`. When archiving, moving the database, or restoring from a snapshot, copy the `<database-path>.attachments` directory together with the database file; otherwise **View DNA** will report that the attached file is missing. Move the database and the attachments directory only together.

## Backup and restore

The **Quick action** dropdown provides:

- **Backup database** — a consistent snapshot of the open database via the SQLite Online Backup API, including committed changes still in the WAL. Plasmids, the stock ledger, and ELN links are saved together. The destination must be a new file: existing files and SQLite sidecar files (`-wal`, `-shm`, `-journal`) at the destination are never overwritten.
- **Restore database** — restores a chosen snapshot into a **new** file. The open working database is not replaced. After restoring, restart the application with `--db /path/to/restored.db`.

Pick a folder and a new `.db` file name. Before publication, the snapshot is checked for SQLite integrity, foreign-key consistency, and the presence of the required columns; the result is a single file with no WAL dependency. Publication requires a local filesystem with hard-link support; if it is unavailable, the operation fails without replacing existing data.

Both operations run in the background with a **Cancel** button. Cancellation is checked between copy chunks and validation steps; an in-flight SQLite call may finish with a short delay. The destination file is not created before a successful publication. After publication the destination directory is synchronized; if the durability confirmation or cleanup fails, the UI reports the already-created snapshot path together with a warning. On Windows the directory-synchronization step is skipped: the platform does not support flushing a directory handle, so durability of the published file rests on the file-level sync performed just before publication. Choose a local directory where no other process creates SQLite sidecar files for the same name during the operation.

Keep the original backup separately; restoring does not change its logical data. External files referenced by plasmid fields are not part of the snapshot (including managed DNA attachments — see the previous section).

## Data storage and privacy

- All application data stays local: the SQLite database file (with `-wal`/`-shm` sidecars while running) and the `.attachments` directory. The application contains no network client and no telemetry.
- The only outbound actions are opening ELN URLs in the system's default browser (you remain responsible for what the browser and the target site do) and launching the local viewer process.
- Viewer stderr excerpts are shown in an error dialog only and are never logged or stored.

**Publishing caveat.** If you publish or share this repository (a fork, a tutorial, a demo), remember that real lab data normally lives outside it, in the user config directory, but it can end up inside the working tree: running with `--db` pointing into the repository, or keeping exports, labels, or attachments there. The `.gitignore` covers files named `plasmids.db` and the root `lab-plasmids` binary, but it does **not** cover the `<database>.attachments` directory, exported data files, or other binaries (such as a locally built `plasmidviewer`). Check for personal data and real records before publishing anything.

## License and About

The application code is released under the [MIT License](LICENSE) (copyright Sergey Tkachuk). The license covers only the application code: third-party libraries and components (Fyne, modernc.org/sqlite, and other dependencies) are not distributed under this license and are subject to the terms of their respective copyright holders; the same applies to the decorative image shown in the About dialog.

Author and license information is available inside the application: the **Help → About** menu opens a modal dialog with the author/license line (Sergey Tkachuk), a short acknowledgement to the Fyne and modernc.org/sqlite teams, and an embedded decorative image (the artwork file `Glowing DNA Treasure Chest.png` is embedded into the binary from the repository root at build time). The dialog is dismissed with its **Close** button, which closes only the dialog.

## Repository layout

- `cmd/lab-plasmids/` — the executable entry point;
- `internal/plasmids/` — domain model, SQLite store, search, ledger, ELN links, and import/export;
- the root package — the Fyne UI: window, dialogs, table, actions, PDF labels, and viewer integration;
- `examples/` — the demo database `lab-plasmids-demo.db` and its README, for screenshots and quick exploration (see «Getting started»);
- `plasmids.db` — a database file appears in the repository only if you explicitly pass `--db` pointing at such a file; by default the database lives in the user config directory (see «Getting started»).

## Documentation

Detailed documents: [TASK.md](TASK.md), [REQUIREMENTS.md](REQUIREMENTS.md), [ARCHITECTURE.md](ARCHITECTURE.md), [CODING_STANDARDS.md](CODING_STANDARDS.md), [MIGRATIONS.md](MIGRATIONS.md), [TODO.md](TODO.md).

## Verification

The main tests live in `internal/plasmids`, with additional tests in the root package. They cover the model and validation, search, CRUD, the stock ledger, ELN links, import/export, utilities, security, and the lifecycle of managed DNA attachments (including symlinks and the strict reference format), as well as the external viewer's launch arguments and delivery of viewer errors to the interface.

```bash
go test ./...
golangci-lint run
```

In the current environment `go test ./...` passes; `golangci-lint run` is maintained as a local standard (see `CODING_STANDARDS.md`) but is not run in CI.

GitHub Actions (`.github/workflows/ci.yml`) runs on pull requests and on pushes to `main`: it executes `go test ./...`, builds the `cmd/lab-plasmids` executable with the Linux native libraries, and checks that `--help` works headless and does not create the default database directory.

A previous cleanup pass removed unused code and brought `Close()`/`Rollback()` handling to a lint-clean state.