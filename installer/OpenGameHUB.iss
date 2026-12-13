#define MyAppName "OpenGameHUB"
#ifndef MyAppVersion
#define MyAppVersion "dev"
#endif
#ifndef MySourceDir
#define MySourceDir "..\publish\win-x64"
#endif
#define MyAppPublisher "OpenGameHUB"
#define MyAppExeName "OpenGameHUB.exe"
#define MyAppUrl "https://github.com/Davidjc13/OpenGameHUB"

[Setup]
AppId={{A7B3C4D5-E6F7-4890-ABCD-EF1234567890}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppSupportURL={#MyAppUrl}
AppUpdatesURL={#MyAppUrl}
DefaultDirName={localappdata}\Programs\{#MyAppName}
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
LicenseFile=..\LICENSE
SetupIconFile=..\Assets\app.ico
OutputDir=..\dist
OutputBaseFilename=OpenGameHUB-Setup-{#MyAppVersion}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=force
RestartApplications=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "spanish"; MessagesFile: "compiler:Languages\Spanish.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[InstallDelete]
; Remove files left behind by the legacy C#/.NET (Avalonia) builds when installing
; the Go version over them (same AppId and folder). Only runs when the legacy
; main assembly (OpenGameHUB.dll) is present, so a custom install folder that
; holds other software is never touched.
Type: files; Name: "{app}\*.dll"; Check: IsLegacyDotNetInstall
Type: files; Name: "{app}\*.pdb"; Check: IsLegacyDotNetInstall
Type: files; Name: "{app}\*.deps.json"; Check: IsLegacyDotNetInstall
Type: files; Name: "{app}\*.runtimeconfig.json"; Check: IsLegacyDotNetInstall
Type: files; Name: "{app}\createdump.exe"; Check: IsLegacyDotNetInstall
Type: files; Name: "{app}\Package.appxmanifest"; Check: IsLegacyDotNetInstall
Type: files; Name: "{app}\tools\legendary.exe"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\tools\bridge"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\Assets"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\runtimes"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\OpenGameHUB.exe.WebView2"; Check: IsLegacyDotNetInstall
; .NET satellite resource folders
Type: filesandordirs; Name: "{app}\cs"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\de"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\es"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\fr"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\it"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\ja"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\ko"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\pl"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\pt-BR"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\ru"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\tr"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\zh-Hans"; Check: IsLegacyDotNetInstall
Type: filesandordirs; Name: "{app}\zh-Hant"; Check: IsLegacyDotNetInstall

[Files]
Source: "{#MySourceDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{group}\{cm:UninstallProgram,{#MyAppName}}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
; skipifsilent: in-app updates run /SILENT and relaunch via the in-app updater helper script.
Filename: "{app}\{#MyAppExeName}"; Description: "{cm:LaunchProgram,{#StringChange(MyAppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent

[Code]
var
  LegacyChecked: Boolean;
  LegacyInstall: Boolean;

// True when {app} holds the legacy C#/.NET build (its main assembly is OpenGameHUB.dll).
// The answer is computed once and cached: the first [InstallDelete] entry removes
// OpenGameHUB.dll itself, so later entries must not look again.
function IsLegacyDotNetInstall: Boolean;
begin
  if not LegacyChecked then
  begin
    LegacyInstall := FileExists(ExpandConstant('{app}\OpenGameHUB.dll'));
    LegacyChecked := True;
  end;
  Result := LegacyInstall;
end;
