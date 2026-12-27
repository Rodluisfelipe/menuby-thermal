# Code signing policy

Releases are built by [GitHub Actions](.github/workflows/release.yml) from the tagged source code, never on someone's computer.

**Update signature.** Beta releases do not update themselves and carry only a `.sha256` file. Later releases will have `update.json`, with the SHA-256 of the program, and `update.json.sig`, its Ed25519 signature. Installed copies will check both before updating.

**Windows signature.** Releases do not have one yet, so Windows may say the publisher is unknown. To go on, choose *More info → Run anyway*. You can check your download first:

```powershell
Get-FileHash menuby-thermal.exe    # compare with menuby-thermal.exe.sha256
```

Computers with *Smart App Control* turned on may block it completely.

**Privacy.** The program contacts only the printers you choose. When automatic updates are turned on in a later release, it will also ask GitHub for new versions. The local network search runs only when you ask for it. It sends no personal data.
