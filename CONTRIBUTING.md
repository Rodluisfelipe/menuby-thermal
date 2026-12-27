# Contributing

**Tried it on a printer?** [Tell us how it went](../../issues/new?template=printer.yml), even if it worked perfectly.

## Code

You need Go 1.21 or later and Windows.

```powershell
.\build.ps1        # dist\menuby-thermal.exe
go test ./...      # quick tests, change nothing on your PC
.\e2e.ps1          # full test, as administrator: installs and removes the driver
```

The full test skips itself if you already use Menuby Thermal on that PC. It leaves pictures of every receipt in `dist\receipts`.

| Where | What |
|---|---|
| `internal/gpd` | The printer description: papers, cutter, drawer |
| `internal/win` | Windows print spooler, ports and dialogs |
| `internal/escpos` | Turns print jobs into pictures |
| `internal/update` | Signed updates |
| `wizard.go`, `main.go`, `app.go` | Assistant, commands, install and uninstall |

Texts are written as `tr("English", "Español")`. For another language, open an issue first.

Do not copy files from manufacturers' drivers: they are not free software.
