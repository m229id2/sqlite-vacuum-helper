# sqlite-vacuum-helper

Small Go CLI that asks the `sqlite3` shell to run `PRAGMA incremental_vacuum(N)` and prints page counts before and after. It does not link SQLite or use cgo; the `sqlite3` binary must be on `PATH`.

## Quick start

```sh
git clone https://github.com/m229id2/sqlite-vacuum-helper
cd sqlite-vacuum-helper
go build -o vac .
./vac app.db --pages 200
```

Sample output:

```text
pages before=1824 free_before=311 pages_after=1792 free_after=279 reclaimed=32
```

## Flags

| Flag | Default | Purpose |
| --- | --- | --- |
| `--pages N` | `200` | Maximum free pages passed to `incremental_vacuum`. |
| `--sqlite PATH` | `sqlite3` | SQLite shell to execute. |
| `--notify URL` | empty | POST a JSON report to an HTTP endpoint. |
| `--timeout D` | `20s` | Timeout for each SQLite command. |
| `--quiet` | `false` | Suppress the text summary. |

Flags may appear before or after the database path.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Vacuum completed and all requested actions succeeded. |
| `1` | SQLite command or notify request failed. |
| `2` | Invalid arguments or flag values. |

## Behaviour

`incremental_vacuum` only reclaims pages when the database was created with `auto_vacuum=INCREMENTAL`. The command also runs `PRAGMA wal_checkpoint(TRUNCATE);` after the vacuum so WAL pages are folded back before the after-count is read. A busy database can make the checkpoint wait; lower `--timeout` if you prefer a fast failure.

The JSON report sent to `--notify` contains `database`, `pages_requested`, `before`, `after`, `reclaimed`, and `elapsed_ms`.

## Tests

```sh
go test ./...
```

No SQLite shell is required for the unit tests.
