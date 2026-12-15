[CmdletBinding()]
param(
    [string]$Version = "1.0.10",
    [switch]$SkipWeb
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent (Split-Path -Parent $PSCommandPath)
Push-Location $root
try {
    $goCommand = Get-Command go -ErrorAction SilentlyContinue
    if ($goCommand) {
        $go = $goCommand.Source
    } else {
        $vfoxGo = Join-Path $env:USERPROFILE ".version-fox\sdks\golang\bin\go.exe"
        if (Test-Path $vfoxGo) {
            $go = $vfoxGo
        } else {
            throw "Go not found. Run: vfox add golang; vfox install golang@1.27.4; vfox use golang@1.27.4"
        }
    }

    $pnpmCommand = Get-Command pnpm -ErrorAction SilentlyContinue
    if (-not $pnpmCommand) {
        throw "pnpm not found. Install Node.js and pnpm, then retry."
    }
    $pnpm = $pnpmCommand.Source

    $icon = Join-Path $root "assets/app.ico"
    if (-not (Test-Path $icon)) {
        throw "Application icon not found: assets/app.ico."
    }
    Write-Host "Generating Windows icon resource..."
    foreach ($arch in @("amd64", "arm64")) {
        & $go tool rsrc -arch $arch -ico $icon -o (Join-Path $root "rsrc_windows_$arch.syso")
        if ($LASTEXITCODE -ne 0) { throw "Failed to generate Windows icon resource ($arch)." }
    }

    if (-not $SkipWeb) {
        Write-Host "Building web interface..."
        Push-Location (Join-Path $root "web")
        try {
            & $pnpm install --frozen-lockfile
            if ($LASTEXITCODE -ne 0) { throw "Failed to install web dependencies." }
            & $pnpm build
            if ($LASTEXITCODE -ne 0) { throw "Failed to build web interface." }
        } finally {
            Pop-Location
        }
    }

    $commit = "dev"
    try {
        $gitCommit = & git rev-parse --short HEAD 2>$null
        if ($LASTEXITCODE -eq 0 -and $gitCommit) { $commit = $gitCommit.Trim() }
    } catch {
        $commit = "dev"
    }
    # A version tag pointing at the current commit marks a release, with the tag as the version; otherwise build nightly.
    $channel = "nightly"
    $tag = ""
    try {
        $gitTag = & git describe --tags --exact-match HEAD 2>$null
        if ($LASTEXITCODE -eq 0 -and $gitTag) { $tag = $gitTag.Trim() }
    } catch {
        $tag = ""
    }
    if ($tag) {
        $channel = "release"
        $Version = $tag -replace '^[vV]', ''
    }
    $buildTime = [DateTime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ")

    $out = Join-Path $root "dist"
    New-Item -ItemType Directory -Force -Path $out | Out-Null
    $ldflags = "-s -w -X github.com/ohmykreee/live-rechat/internal/version.Version=$Version -X github.com/ohmykreee/live-rechat/internal/version.Channel=$channel -X github.com/ohmykreee/live-rechat/internal/version.Commit=$commit -X github.com/ohmykreee/live-rechat/internal/version.BuildTime=$buildTime"

    $versionLabel = if ($channel -eq "nightly") { "nightly v$Version" } else { "v$Version" }
    Write-Host "Version $versionLabel (commit $commit)"
    Write-Host "Building live-rechat.exe..."
    & $go build -trimpath -ldflags $ldflags -o (Join-Path $out "live-rechat.exe") .
    if ($LASTEXITCODE -ne 0) { throw "Failed to build the program." }

    $exampleConfig = Join-Path $root "config.example.toml"
    if (-not (Test-Path $exampleConfig)) {
        throw "config.example.toml not found."
    }
    $targetConfig = Join-Path $out "config.toml"
    Copy-Item $exampleConfig $targetConfig -Force
    $dataDir = Join-Path $out "data"
    if (Test-Path $dataDir) {
        Remove-Item -LiteralPath $dataDir -Recurse -Force
    }
    Get-ChildItem -LiteralPath $out -File -Filter "*.db*" | Remove-Item -Force
    Copy-Item (Join-Path $root "README.md") (Join-Path $out "README.md") -Force
    Copy-Item (Join-Path $root "LICENSE") (Join-Path $out "LICENSE") -Force
    Copy-Item (Join-Path $root "TRADEMARK.md") (Join-Path $out "TRADEMARK.md") -Force

    Write-Host ""
    Write-Host "Build complete: $out"
    Write-Host "Double-click live-rechat.exe to start."
} finally {
    Pop-Location
}
