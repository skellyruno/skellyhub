#define AppName "Skelly Hub"
#define AppVersion "0.12.3-dev"
#define AppPublisher "Skelly Software"

[Setup]
AppId={{A03DA7CF-57E0-47EC-A25B-FA0FEBD40058}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher={#AppPublisher}
DefaultDirName={localappdata}\Programs\Skelly Hub
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
OutputDir=..\dist
OutputBaseFilename=SkellyHubSetup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
UninstallDisplayIcon={app}\SkellyHub.exe
SetupIconFile=assets\skellyhub.ico
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible

[Files]
Source: "..\dist\SkellyHub.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\Skelly Hub"; Filename: "{app}\SkellyHub.exe"; WorkingDir: "{app}"
Name: "{autodesktop}\Skelly Hub"; Filename: "{app}\SkellyHub.exe"; Tasks: desktopicon

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Additional shortcuts:"; Flags: unchecked

[Run]
Filename: "{app}\SkellyHub.exe"; Description: "Launch Skelly Hub"; Flags: nowait postinstall skipifsilent
