# Builds dist\menuby-thermal.exe.  .\build.ps1 [-Version 1.2.3] [-Repo owner/repo]
param([ValidatePattern('^\d+\.\d+\.\d+$')][string]$Version = '0.0.0', [string]$Repo = '')
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --product-version "$Version.0" --file-version "$Version.0"
if ($LASTEXITCODE) { exit 1 }
go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=$Version -X main.repo=$Repo" -o dist\menuby-thermal.exe .
exit $LASTEXITCODE
