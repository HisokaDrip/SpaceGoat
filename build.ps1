# Build SpaceGoat.exe on Windows. Needs Go 1.22+ (https://go.dev/dl/).
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
go test ./internal/...
go build -trimpath -tags desktop,production -ldflags "-s -w -H windowsgui" -o SpaceGoat.exe .
Write-Host "Built $(Resolve-Path SpaceGoat.exe)"
