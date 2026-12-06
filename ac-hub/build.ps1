$ErrorActionPreference = "Stop"

$HubDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$RepoRoot = Split-Path -Parent $HubDir
$WorkRoot = Split-Path -Parent $RepoRoot
$OutDir = Join-Path $WorkRoot "antigravity_process\ac-hub"
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

Write-Host "[1/3] 构建前端 (Vite -> web/dist)..."
Push-Location (Join-Path $HubDir "web")
try {
    if (Test-Path "package-lock.json") {
        npm ci
    } else {
        npm install
    }
    if ($LASTEXITCODE -ne 0) { throw "npm install/ci 失败" }
    npm run build
    if ($LASTEXITCODE -ne 0) { throw "npm run build 失败" }
} finally {
    Pop-Location
}

Write-Host "[2/3] 交叉编译 Linux ARM64 二进制..."
Push-Location $HubDir
try {
    $env:CGO_ENABLED = "0"
    $env:GOOS = "linux"
    $env:GOARCH = "arm64"

    $AchubOut = Join-Path $OutDir "achub"
    $ImporterOut = Join-Path $OutDir "import-stracker"

    go build -trimpath -ldflags "-s -w" -o $AchubOut ./cmd/achub
    if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/achub 失败" }

    go build -trimpath -ldflags "-s -w" -o $ImporterOut ./cmd/import-stracker
    if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/import-stracker 失败" }

    Write-Host "[3/3] 构建完成:"
    Get-Item $AchubOut, $ImporterOut | Select-Object Name, Length, LastWriteTime
} finally {
    Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Remove-Item Env:GOOS -ErrorAction SilentlyContinue
    Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
    Pop-Location
}
