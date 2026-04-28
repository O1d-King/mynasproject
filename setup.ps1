param(
    [string]$ProjectRoot = "D:\myproject",
    [string]$BackendPort = "8888",
    [string]$FrontendPort = "5173",
    [switch]$SkipNpmInstall
)

$ErrorActionPreference = "Stop"
Set-Location -LiteralPath $ProjectRoot

function New-RandomSecret {
    ([guid]::NewGuid().ToString('N') + [guid]::NewGuid().ToString('N'))
}

if (-not $env:NAS_JWT_SECRET -or [string]::IsNullOrWhiteSpace($env:NAS_JWT_SECRET)) {
    $env:NAS_JWT_SECRET = New-RandomSecret
}

$env:NAS_PORT = $BackendPort
$env:NAS_STORAGE_ROOT = Join-Path $ProjectRoot 'storage'
$env:NAS_USERS_FILE = Join-Path $ProjectRoot 'users.json'
$env:NAS_DB_PATH = Join-Path $ProjectRoot 'data\nas.db'
$env:NAS_ALLOWED_ORIGINS = "http://localhost:$FrontendPort,http://127.0.0.1:$FrontendPort"
$env:NAS_MAX_UPLOAD_BYTES = "268435456"
$env:NAS_READ_HEADER_TIMEOUT = "5s"
$env:NAS_READ_TIMEOUT = "30s"
$env:NAS_WRITE_TIMEOUT = "30s"
$env:NAS_IDLE_TIMEOUT = "60s"
$env:NAS_SHUTDOWN_TIMEOUT = "10s"
$env:NAS_SESSION_COOKIE = "nas_session"
$env:NAS_COOKIE_SECURE = "false"

Write-Host "== myproject ???? ==" -ForegroundColor Cyan
Write-Host "ProjectRoot         : $ProjectRoot"
Write-Host "Backend URL         : http://localhost:$BackendPort"
Write-Host "Frontend URL        : http://localhost:$FrontendPort"
Write-Host "NAS_STORAGE_ROOT    : $env:NAS_STORAGE_ROOT"
Write-Host "NAS_DB_PATH         : $env:NAS_DB_PATH"
Write-Host "NAS_ALLOWED_ORIGINS : $env:NAS_ALLOWED_ORIGINS"
Write-Host "NAS_JWT_SECRET      : $($env:NAS_JWT_SECRET.Substring(0,8))..."
Write-Host ""

if (-not (Test-Path -LiteralPath (Join-Path $ProjectRoot 'nas.exe'))) {
    throw "??? $ProjectRoot\nas.exe??????"
}

$frontendDir = Join-Path $ProjectRoot 'frontend'
if (-not (Test-Path -LiteralPath $frontendDir)) {
    throw "???????: $frontendDir"
}

if (-not $SkipNpmInstall -and -not (Test-Path -LiteralPath (Join-Path $frontendDir 'node_modules'))) {
    Write-Host "??? frontend\node_modules???? npm install ..." -ForegroundColor Yellow
    Start-Process powershell -ArgumentList @(
        '-NoExit',
        '-Command',
        "Set-Location -LiteralPath '$frontendDir'; npm install"
    ) | Out-Null
    Write-Host "????? PowerShell ???? npm install???????????? setup.ps1?" -ForegroundColor Yellow
    return
}

$backendCommand = @"
Set-Location -LiteralPath '$ProjectRoot'
`$env:NAS_JWT_SECRET = '$($env:NAS_JWT_SECRET)'
`$env:NAS_PORT = '$BackendPort'
`$env:NAS_STORAGE_ROOT = '$($env:NAS_STORAGE_ROOT)'
`$env:NAS_USERS_FILE = '$($env:NAS_USERS_FILE)'
`$env:NAS_DB_PATH = '$($env:NAS_DB_PATH)'
`$env:NAS_ALLOWED_ORIGINS = '$($env:NAS_ALLOWED_ORIGINS)'
`$env:NAS_MAX_UPLOAD_BYTES = '$($env:NAS_MAX_UPLOAD_BYTES)'
`$env:NAS_READ_HEADER_TIMEOUT = '$($env:NAS_READ_HEADER_TIMEOUT)'
`$env:NAS_READ_TIMEOUT = '$($env:NAS_READ_TIMEOUT)'
`$env:NAS_WRITE_TIMEOUT = '$($env:NAS_WRITE_TIMEOUT)'
`$env:NAS_IDLE_TIMEOUT = '$($env:NAS_IDLE_TIMEOUT)'
`$env:NAS_SHUTDOWN_TIMEOUT = '$($env:NAS_SHUTDOWN_TIMEOUT)'
`$env:NAS_SESSION_COOKIE = '$($env:NAS_SESSION_COOKIE)'
`$env:NAS_COOKIE_SECURE = '$($env:NAS_COOKIE_SECURE)'
Write-Host '????: http://localhost:$BackendPort' -ForegroundColor Green
.\nas.exe
"@

$frontendCommand = @"
Set-Location -LiteralPath '$frontendDir'
Write-Host '????: http://localhost:$FrontendPort' -ForegroundColor Green
npm run dev -- --host 0.0.0.0 --port $FrontendPort
"@

Start-Process powershell -ArgumentList @('-NoExit', '-Command', $backendCommand) | Out-Null
Start-Process powershell -ArgumentList @('-NoExit', '-Command', $frontendCommand) | Out-Null

Write-Host "????????" -ForegroundColor Green
Write-Host "1. ?? nas.exe"
Write-Host "2. ?? vite dev server"
Write-Host ""
Write-Host "?????: http://localhost:$FrontendPort" -ForegroundColor Cyan
