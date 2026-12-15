<#
.SYNOPSIS
  Build tools as a Windows app (icon, no console) and install it for the current user.

.DESCRIPTION
  Builds dist\Tools.exe with gogio (Gio's packager), which embeds appicon.png,
  version info and a DPI-aware manifest. Then copies it to
  %LOCALAPPDATA%\Programs\Tools and adds a Start menu shortcut, so it shows up
  in Start search and can be pinned to the taskbar. No admin rights needed.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1
  powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -Desktop
  powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -BuildOnly
  powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -Uninstall
#>
param(
    [switch]$BuildOnly,   # only build dist\Tools.exe
    [switch]$Desktop,     # also put a shortcut on the desktop
    [switch]$Uninstall,   # remove the installed app and its shortcuts
    [string]$Version = "1.0.0.1"
)

$ErrorActionPreference = "Stop"

$AppName    = "Tools"
$GioVersion = "v0.10.3"   # keep in step with gioui.org in go.mod
$RepoRoot   = Split-Path -Parent $PSScriptRoot
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\$AppName"
$StartMenu  = Join-Path ([Environment]::GetFolderPath("Programs")) "$AppName.lnk"
$DesktopLnk = Join-Path ([Environment]::GetFolderPath("Desktop")) "$AppName.lnk"

function Remove-Shortcuts {
    foreach ($lnk in @($StartMenu, $DesktopLnk)) {
        if (Test-Path $lnk) { Remove-Item $lnk -Force }
    }
}

if ($Uninstall) {
    Get-Process -Name $AppName -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -like "$InstallDir\*" } | Stop-Process -Force
    Remove-Shortcuts
    if (Test-Path $InstallDir) { Remove-Item $InstallDir -Recurse -Force }
    Write-Host "Uninstalled $AppName."
    return
}

# ---- Build ----
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "Go is not on PATH. Install Go 1.24+ from https://go.dev/dl/ and reopen PowerShell."
}
$GoBin = Join-Path (go env GOPATH) "bin"
$Gogio = Join-Path $GoBin "gogio.exe"
if (-not (Test-Path $Gogio)) {
    Write-Host "Installing gogio $GioVersion..."
    go install "gioui.org/cmd/gogio@$GioVersion"
    if ($LASTEXITCODE -ne 0) { throw "go install gogio failed" }
}

$Arch = go env GOARCH
$Dist = Join-Path $RepoRoot "dist"
$Exe  = Join-Path $Dist "$AppName.exe"
New-Item -ItemType Directory -Force -Path $Dist | Out-Null

Push-Location $RepoRoot
try {
    Write-Host "Building $Exe ($Arch)..."
    & $Gogio -target windows -arch $Arch -version $Version -o $Exe .
    if ($LASTEXITCODE -ne 0) { throw "gogio build failed" }
} finally {
    # gogio leaves its resource file (icon + manifest) in the package folder.
    Get-ChildItem -Path $RepoRoot -Filter "*_windows_*.syso" | Remove-Item -Force
    Pop-Location
}

if ($BuildOnly) {
    Write-Host "Built $Exe"
    return
}

# ---- Install ----
Get-Process -Name $AppName -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -like "$InstallDir\*" } | Stop-Process -Force
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$Target = Join-Path $InstallDir "$AppName.exe"
Copy-Item $Exe $Target -Force

$Shell = New-Object -ComObject WScript.Shell
function New-Shortcut([string]$Path) {
    $s = $Shell.CreateShortcut($Path)
    $s.TargetPath       = $Target
    $s.WorkingDirectory = $InstallDir
    $s.IconLocation     = "$Target,0"
    $s.Description      = "$AppName - small desktop utilities"
    $s.Save()
}
New-Shortcut $StartMenu
if ($Desktop) { New-Shortcut $DesktopLnk }

Write-Host "Installed $Target"
Write-Host "Find '$AppName' in the Start menu (right-click it to pin to Start or the taskbar)."
