# Full test on a real Windows. Run as administrator (CI already does).
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
.\build.ps1 -Version 1.0.0; Copy-Item dist\menuby-thermal.exe dist\v1.exe
.\build.ps1 -Version 1.0.1; Copy-Item dist\menuby-thermal.exe dist\v2.exe
# A program that always fails stands in for a broken release
go build -o dist\broken.exe .\tools\sign
go test -c -tags e2e -o dist\e2e.exe .
if ($args[0] -eq 'build') { exit 0 }
.\dist\e2e.exe '-test.v' '-test.timeout=5m'
exit $LASTEXITCODE
