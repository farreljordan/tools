; Windows installer for Tools (Inno Setup 6.3+).
;
; Built by scripts\install-windows.ps1 -Installer, which passes:
;   /DAppVersion=1.2.3      version without the "v"
;   /DArch=amd64|arm64      the architecture Tools.exe was built for
;   /DSourceExe=...\Tools.exe
;   /DOutputDir=...\dist
; and writes dist\Tools-Setup-windows-<arch>.exe.
;
; It installs per user, without admin rights, into
; %LOCALAPPDATA%\Programs\Tools: the folder the in-app updater replaces
; Tools.exe in. Tools then shows up in Start, can be pinned, and is listed in
; Settings > Apps > Installed apps with an uninstaller. The AppId must stay
; the same forever: it is how a newer setup finds the installed copy, and
; internal/update (install_windows.go) uses it to keep DisplayVersion current
; after in-app updates.

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef Arch
  #define Arch "amd64"
#endif
#ifndef SourceExe
  #define SourceExe "..\..\dist\Tools.exe"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\dist"
#endif

[Setup]
AppId={{6B32EBC9-4EB9-45FA-9480-3A83BA3D947A}
AppName=Tools
AppVersion={#AppVersion}
AppVerName=Tools {#AppVersion}
AppPublisher=farreljordan
AppPublisherURL=https://github.com/farreljordan/tools
AppSupportURL=https://github.com/farreljordan/tools/issues
AppUpdatesURL=https://github.com/farreljordan/tools/releases/latest
DefaultDirName={localappdata}\Programs\Tools
DisableDirPage=yes
DefaultGroupName=Tools
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
#if Arch == "arm64"
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#else
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#endif
OutputDir={#OutputDir}
OutputBaseFilename=Tools-Setup-windows-{#Arch}
UninstallDisplayIcon={app}\Tools.exe
UninstallDisplayName=Tools
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#SourceExe}"; DestDir: "{app}"; DestName: "Tools.exe"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\Tools"; Filename: "{app}\Tools.exe"; WorkingDir: "{app}"; Comment: "JSON, Base64, Diff, Timestamp, QR code, Ports and Stack trace in one fast window"
Name: "{userdesktop}\Tools"; Filename: "{app}\Tools.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\Tools.exe"; Description: "{cm:LaunchProgram,Tools}"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
; Left behind by an in-app update until the next start (install_windows.go).
Type: files; Name: "{app}\Tools.exe.old"
Type: dirifempty; Name: "{app}"
