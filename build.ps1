param(
    [string]$Version = "1.0.0"
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

Write-Host "Running tests..."
go test ./...

Write-Host "Building github-cleaner.exe ($Version)..."
go build -trimpath -ldflags "-s -w -X github.com/Falasefemi2/github-cleaner/internal/version.Version=$Version" -o github-cleaner.exe .

Write-Host "Done: $PSScriptRoot\github-cleaner.exe"
