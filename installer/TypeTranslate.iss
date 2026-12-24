; TypeTranslate installer script for Inno Setup 7 (also compatible with 6.5+).
; Build:
;   go build -trimpath -ldflags "-H=windowsgui -s -w" -o build\TypeTranslate.exe .
;   ISCC.exe installer\TypeTranslate.iss
; Output:
;   output\TypeTranslate-Setup-<version>.exe

#define AppName "TypeTranslate"
#define AppVersion "1.0.0"
#define AppPublisher "TypeTranslate"
#define AppURL "https://github.com/nmwzsrgl2/TypeTranslate"
#define AppExeName "TypeTranslate.exe"
#define AppIconName "TypeTranslate.ico"

[Setup]
; Keep AppId stable across releases so upgrades replace the previous install.
AppId={{EDA1DCEF-D804-4257-AE01-85E992ABA240}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher={#AppPublisher}
AppPublisherURL={#AppURL}
AppSupportURL={#AppURL}
AppUpdatesURL={#AppURL}
VersionInfoVersion={#AppVersion}.0
VersionInfoDescription={#AppName} Setup
VersionInfoProductName={#AppName}
VersionInfoProductVersion={#AppVersion}
VersionInfoCompany={#AppPublisher}
; Per-user install: no administrator rights required, installs to
; %LOCALAPPDATA%\Programs\TypeTranslate by default.
PrivilegesRequired=lowest
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
AllowNoIcons=yes
; The app runs on Windows 10 1809+ (acrylic blur needs Windows 10 1803+).
MinVersion=10.0.17763
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=..\output
OutputBaseFilename={#AppName}-Setup-{#AppVersion}
SetupIconFile=..\internal\winui\assets\app.ico
; Pick the language from the Windows display language instead of asking first.
ShowLanguageDialog=no
UninstallDisplayIcon={app}\{#AppIconName}
UninstallDisplayName={#AppName}
LicenseFile=..\LICENSE
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
SetupLogging=yes

[Languages]
Name: "chinesesimplified"; MessagesFile: "compiler:Languages\ChineseSimplified.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
chinesesimplified.AdditionalOptions=附加选项：
chinesesimplified.AutoStart=开机时自动启动 TypeTranslate
english.AdditionalOptions=Additional options:
english.AutoStart=Start TypeTranslate when Windows starts

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"
Name: "autostart"; Description: "{cm:AutoStart}"; GroupDescription: "{cm:AdditionalOptions}"; Flags: unchecked

[Files]
Source: "..\build\{#AppExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\internal\winui\assets\app.ico"; DestDir: "{app}"; DestName: "{#AppIconName}"; Flags: ignoreversion
Source: "..\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExeName}"; IconFilename: "{app}\{#AppIconName}"
Name: "{group}\卸载 {#AppName}"; Filename: "{uninstallexe}"; IconFilename: "{app}\{#AppIconName}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExeName}"; IconFilename: "{app}\{#AppIconName}"; Tasks: desktopicon

[Registry]
; Same value name the app itself uses for "开机自动启动" (HKCU\...\Run\TypeTranslate).
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "{#AppName}"; ValueData: """{app}\{#AppExeName}"""; Flags: uninsdeletevalue; Tasks: autostart

[Run]
Filename: "{app}\{#AppExeName}"; Description: "{cm:LaunchProgram,{#AppName}}"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: filesandordirs; Name: "{app}"

[Code]
procedure StopRunningApp();
var
  ResultCode: Integer;
  Taskkill: String;
begin
  { A tray app would otherwise keep TypeTranslate.exe locked and block both
    in-place upgrades and uninstall. }
  Taskkill := ExpandConstant('{sys}\taskkill.exe');
  if FileExists(Taskkill) then
  begin
    Exec(Taskkill, '/F /IM {#AppExeName}', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
    Sleep(250);
  end;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  StopRunningApp();
  Result := '';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    StopRunningApp();
  if CurUninstallStep = usPostUninstall then
  begin
    { Remove the Start-at-login value even if it was enabled from the app
      instead of the installer task. }
    RegDeleteValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Run', '{#AppName}');
  end;
end;
