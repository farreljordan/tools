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
  powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -BuildOnly -Release -Arch arm64
  powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -BuildOnly -Installer -Arch amd64

  The version comes from the vX.Y.Z git tag on HEAD (else "dev", which never
  offers updates). -Release also writes dist\Tools-windows-<arch>.exe, the
  asset name the in-app updater downloads from a GitHub Release.
  -Installer also compiles dist\Tools-Setup-windows-<arch>.exe, the setup
  people download and run (packaging\windows\Tools.iss). It needs Inno
  Setup 6.3+ (winget install JRSoftware.InnoSetup, or choco install innosetup).
#>
param(
    [switch]$BuildOnly,   # only build dist\Tools.exe
    [switch]$Desktop,     # also put a shortcut on the desktop
    [switch]$Uninstall,   # remove the installed app and its shortcuts
    [switch]$Release,     # also write dist\Tools-windows-<arch>.exe
    [switch]$Installer,   # also build dist\Tools-Setup-windows-<arch>.exe
    [string]$Version = "",  # vX.Y.Z; default: the v* tag on HEAD, else "dev"
    [string]$Arch = ""      # amd64 or arm64; default: go env GOARCH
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

if (-not $Arch) { $Arch = go env GOARCH }
if (-not $Version) {
    $tags = @(git -C $RepoRoot tag --points-at HEAD --list "v*" --sort=-v:refname 2>$null)
    $Version = if ($tags.Count -gt 0 -and $tags[0]) { $tags[0] } else { "dev" }
}
# gogio wants major.minor.patch.build: drop the "v" and any -prerelease part.
$GogioVersion = "0.0.0.1"
if ($Version -match '^v(\d+\.\d+\.\d+)') { $GogioVersion = "$($Matches[1]).1" }
$VersionLdflags = "-X github.com/farreljordan/tools/internal/version.Version=$Version"

$Dist = Join-Path $RepoRoot "dist"
$Exe  = Join-Path $Dist "$AppName.exe"
New-Item -ItemType Directory -Force -Path $Dist | Out-Null

Push-Location $RepoRoot
try {
    Write-Host "Building $Exe ($Version, $Arch)..."
    & $Gogio -target windows -arch $Arch -version $GogioVersion -ldflags $VersionLdflags -o $Exe .
    if ($LASTEXITCODE -ne 0) { throw "gogio build failed" }
} finally {
    # gogio leaves its resource file (icon + manifest) in the package folder.
    Get-ChildItem -Path $RepoRoot -Filter "*_windows_*.syso" | Remove-Item -Force
    Pop-Location
}

if ($Release) {
    $Asset = Join-Path $Dist "$AppName-windows-$Arch.exe"
    Copy-Item $Exe $Asset -Force
    Write-Host "Release asset $Asset"
}

if ($Installer) {
    $Iscc = @(
        (Get-Command iscc.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source),
        (Join-Path ${env:ProgramFiles(x86)} "Inno Setup 6\ISCC.exe"),
        (Join-Path $env:ProgramFiles "Inno Setup 6\ISCC.exe"),
        (Join-Path $env:LOCALAPPDATA "Programs\Inno Setup 6\ISCC.exe")
    ) | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
    if (-not $Iscc) {
        throw "Inno Setup 6 is not installed. Install it with: winget install JRSoftware.InnoSetup"
    }
    $SetupVersion = if ($Version -match '^v(.+)$') { $Matches[1] } else { "0.0.0-dev" }
    $Iss = Join-Path $RepoRoot "packaging\windows\Tools.iss"
    Write-Host "Building installer ($SetupVersion, $Arch)..."
    & $Iscc /Q "/DAppVersion=$SetupVersion" "/DArch=$Arch" "/DSourceExe=$Exe" "/DOutputDir=$Dist" $Iss
    if ($LASTEXITCODE -ne 0) { throw "Inno Setup failed" }
    Write-Host "Installer $(Join-Path $Dist "$AppName-Setup-windows-$Arch.exe")"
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
