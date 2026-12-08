#ifndef EssaysVersion
  #error "Set EssaysVersion"
#endif
[Setup]
AppId=com.essays.app
AppName=Essays
AppVersion={#EssaysVersion}
AppPublisher=Essays
DefaultDirName={localappdata}\Programs\Essays
DefaultGroupName=Essays
DisableProgramGroupPage=yes
AllowNoIcons=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=yes
RestartApplications=no
SetupIconFile=..\resources\icon.ico
UninstallDisplayIcon={app}\essays.exe
OutputDir=..\dist
OutputBaseFilename=Essays-{#EssaysVersion}-windows-x64-setup
Compression=lzma2
SolidCompression=yes

[Files]
Source: "..\dist\bin\windows-amd64\essays.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\third_party\*"; DestDir: "{app}\third_party"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\Essays"; Filename: "{app}\essays.exe"

[Run]
Filename: "{app}\essays.exe"; Description: "Launch Essays"; Flags: nowait postinstall skipifsilent
