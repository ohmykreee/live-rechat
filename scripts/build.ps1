[CmdletBinding()]
param(
    [string]$Version = "0.1.0",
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
            throw "未找到 Go。请先运行：vfox add golang; vfox install golang@1.27.4; vfox use golang@1.27.4"
        }
    }

    $pnpmCommand = Get-Command pnpm -ErrorAction SilentlyContinue
    if (-not $pnpmCommand) {
        throw "未找到 pnpm。请安装 Node.js 与 pnpm 后重试。"
    }
    $pnpm = $pnpmCommand.Source

    $icon = Join-Path $root "assets/app.ico"
    if (-not (Test-Path $icon)) {
        throw "未找到应用图标 assets/app.ico。"
    }
    Write-Host "生成 Windows 图标资源..."
    foreach ($arch in @("amd64", "arm64")) {
        & $go tool rsrc -arch $arch -ico $icon -o (Join-Path $root "rsrc_windows_$arch.syso")
        if ($LASTEXITCODE -ne 0) { throw "Windows 图标资源生成失败（$arch）。" }
    }

    if (-not $SkipWeb) {
        Write-Host "构建网页界面..."
        Push-Location (Join-Path $root "web")
        try {
            & $pnpm install --frozen-lockfile
            if ($LASTEXITCODE -ne 0) { throw "网页依赖安装失败。" }
            & $pnpm build
            if ($LASTEXITCODE -ne 0) { throw "网页界面构建失败。" }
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
    # 当前提交带版本标签时是正式版，标签即版本号；没有标签时按 nightly 构建。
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
    Write-Host "版本 $versionLabel（提交 $commit）"
    Write-Host "构建 live-rechat.exe..."
    & $go build -trimpath -ldflags $ldflags -o (Join-Path $out "live-rechat.exe") .
    if ($LASTEXITCODE -ne 0) { throw "程序构建失败。" }

    $exampleConfig = Join-Path $root "config.example.toml"
    if (-not (Test-Path $exampleConfig)) {
        throw "未找到 config.example.toml。"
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

    Write-Host ""
    Write-Host "构建完成：$out"
    Write-Host "双击 live-rechat.exe 启动。"
} finally {
    Pop-Location
}
