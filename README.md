# Simplrr Bridge

Simplrr Bridge is a small Windows program. It lets the Simplrr web app print receipts silently, with no print dialog, online or offline.

- Simplrr renders the receipt.
- The Bridge sends the bytes to the Windows printer.
- The contract between them is in [PROTOCOL.md](PROTOCOL.md).

It is a self-contained Go module with three dependencies, licensed under [Apache-2.0](LICENSE).

## Why it exists

Restaurants in places with unreliable internet need the till to keep printing when the connection drops. A browser cannot print silently to a chosen printer, and cloud print services stop when the internet does. The Bridge is the smallest piece that closes that gap: the web app stays the brain, and this program on the counter PC does only what a browser cannot.

## What it does today

- Prints receipts and kitchen tickets silently to any Windows printer, online or offline.
- Opens a cash drawer wired to the receipt printer (the web app sends the standard ESC/POS pulse; the Bridge passes it through).
- Reports each job's delivery as `submitted`, `not_submitted` or `uncertain`, so the app never guesses.

## Where it could go

The same local, paired, loopback-only pattern fits other counter hardware: scales, label printers, customer-facing displays, caller ID. Nothing beyond printing is built yet; ideas and issues are welcome.

## Layout

| Package            | Job                                                                                              |
| ------------------ | ------------------------------------------------------------------------------------------------ |
| `cmd/bridge`       | Wires everything together.                                                                       |
| `internal/api`     | The `/v1` HTTP surface: the Host, Origin, token and restaurant checks.                           |
| `internal/pairing` | The tray-initiated 6-digit pairing, and the hashed device token.                                 |
| `internal/print`   | One job, plus its delivery certainty (`submitted` / `not_submitted` / `uncertain`).              |
| `internal/spool`   | The spooler seam. A Windows `winspool.drv` RAW implementation, and an in-memory `Fake`.          |
| `internal/joblog`  | The JSONL job log: 5 MiB rotation (10 MiB ceiling if rotation is blocked), no receipt bytes.     |
| `internal/server`  | The loopback-only listener on port 17777.                                                        |
| `internal/tray`    | Windows session pieces: the tray menu, the single-instance lock, the install copy and autostart. |

## Develop

These commands run on macOS or Linux. The Windows-only code is behind build tags.

```bash
go test ./...                 # release variant (only https://simplrr.app allowed)
go test -tags dev ./...       # dev variant (adds http://localhost:5173)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
```

`go run -tags dev ./cmd/bridge` serves on `127.0.0.1:17777` and prints a pairing code. Nothing prints off Windows.

## Build for Windows

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -ldflags "-H=windowsgui -X main.version=0.1.0" -o SimplrrBridge.exe ./cmd/bridge
```

On first run, the Bridge:

1. takes a single-instance lock;
2. copies itself to `%LOCALAPPDATA%\SimplrrBridge\SimplrrBridge.exe`, replacing an older copy;
3. points the per-user autostart entry at that copy. The entry is `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, and needs no admin;
4. registers the per-user `simplrr-bridge:` link under `HKCU\Software\Classes\simplrr-bridge` (no admin). Simplrr's "Open Simplrr Bridge" link (`simplrr-bridge:open`) starts the installed copy through it. The command is the quoted path with no arguments, and the Bridge ignores every argument: it only starts, or shows "already running". If registering fails, the Bridge logs it to `bridge.log` and keeps printing.

**To update**: Quit from the tray, then run the new download.

## Dependencies

Dependencies are the Go standard library, plus:

- `golang.org/x/sys/windows`;
- `fyne.io/systray`, the tray icon. It pulls in `github.com/godbus/dbus/v5` for Linux; that package is linked but unused on Windows.

`bridge_isolation_test.go` fails on anything else.

## License

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE). Security reports: [SECURITY.md](SECURITY.md). Code signing: [CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md).
