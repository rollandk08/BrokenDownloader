#ifndef AppVersion
  #define AppVersion "0.7.3"
#endif
#ifndef WebViewSHA
  #error WebViewSHA is required
#endif
#ifndef ChromiumID
  #error ChromiumID is required
#endif
#ifndef FirefoxID
  #error FirefoxID is required
#endif

[Setup]
AppId={{93BCE8D7-EDEB-4868-A31B-15F69CE53DAE}
AppName=BrokenDownloader
AppVersion={#AppVersion}
AppPublisher=BrokenDownloader
DefaultDirName={localappdata}\Programs\BrokenDownloader
DefaultGroupName=BrokenDownloader
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64os
ArchitecturesInstallIn64BitMode=x64os
MinVersion=10.0.17763
OutputDir=..\dist
OutputBaseFilename=BrokenDownloader-Setup-x64
SetupIconFile=BrokenDownloader.ico
UninstallDisplayIcon={app}\BrokenDownloader.ico
UninstallDisplayName=BrokenDownloader
VersionInfoVersion={#AppVersion}
VersionInfoDescription=Instalador de BrokenDownloader para Windows x64
VersionInfoCompany=BrokenDownloader
VersionInfoProductName=BrokenDownloader
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=no
RestartApplications=no
UsePreviousTasks=yes

[Languages]
Name: "spanish"; MessagesFile: "compiler:Languages\Spanish.isl"

[Tasks]
Name: "desktopicon"; Description: "Crear acceso directo en el escritorio"; GroupDescription: "Accesos directos"
Name: "autostart"; Description: "Iniciar BrokenDownloader con Windows"; GroupDescription: "Preferencias"; Flags: unchecked
Name: "browserhosts"; Description: "Registrar los hosts de los navegadores detectados (las extensiones se aprueban en cada navegador)"; GroupDescription: "Integración de navegadores"; Flags: unchecked

[Files]
Source: "..\dist\BrokenDownloader\BrokenDownloader.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\BrokenDownloader\BrokenDownloader.Engine.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\BrokenDownloader\BrokenDownloader.NativeHost.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\BrokenDownloader\BrokenDownloader.SetupHelper.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "BrokenDownloader.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\BrokenDownloader\extensions\chrome-mv3\*"; DestDir: "{app}\extensions\chrome-mv3"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\dist\BrokenDownloader\extensions\firefox-mv3\*"; DestDir: "{app}\extensions\firefox-mv3"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\extensions\README.md"; DestDir: "{app}\extensions"; Flags: ignoreversion
Source: "..\docs\installation.md"; DestDir: "{app}\docs"; Flags: ignoreversion
Source: "..\docs\usage.md"; DestDir: "{app}\docs"; Flags: ignoreversion
Source: "..\docs\release-notes.md"; DestDir: "{app}\docs"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "MicrosoftEdgeWebview2Setup.exe"; Flags: dontcopy

[Icons]
Name: "{userprograms}\BrokenDownloader\BrokenDownloader"; Filename: "{app}\BrokenDownloader.exe"; IconFilename: "{app}\BrokenDownloader.ico"; WorkingDir: "{app}"
Name: "{userdesktop}\BrokenDownloader"; Filename: "{app}\BrokenDownloader.exe"; IconFilename: "{app}\BrokenDownloader.ico"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\BrokenDownloader.exe"; Description: "Abrir BrokenDownloader"; Flags: nowait postinstall skipifsilent unchecked

[Code]
const
  RuntimeKey = 'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';

function HasSwitch(const Arg: String): Boolean;
var I: Integer;
begin
  Result := False;
  for I := 1 to ParamCount do
    if CompareText(ParamStr(I), Arg) = 0 then begin Result := True; Exit; end;
end;

function RuntimeAt(Root: Integer): Boolean;
var V: String;
begin
  Result := RegQueryStringValue(Root, RuntimeKey, 'pv', V) and (V <> '') and (V <> '0.0.0.0');
end;

function HasRuntime: Boolean;
begin
  Result := RuntimeAt(HKLM32) or RuntimeAt(HKCU32) or RuntimeAt(HKCU64);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var Code: Integer; Helper, Bootstrapper: String;
begin
  Result := '';
  Helper := ExpandConstant('{app}\BrokenDownloader.SetupHelper.exe');
  if FileExists(Helper) then
    if not Exec(Helper, 'stop', ExpandConstant('{app}'), SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 0) then begin
      Result := 'Cierra BrokenDownloader y vuelve a intentar la instalación.'; Exit;
    end;
  if HasRuntime then begin Log('WebView2 Runtime detected'); Exit; end;
  if WizardSilent then begin
    if not HasSwitch('/INSTALLWEBVIEW2=1') then begin
      Result := 'Falta WebView2. Instala el runtime de Microsoft o autoriza /INSTALLWEBVIEW2=1.'; Exit;
    end;
  end else if MsgBox('BrokenDownloader necesita Microsoft Edge WebView2. ¿Deseas instalarlo ahora? Se requiere conexión a Internet.', mbConfirmation, MB_YESNO or MB_DEFBUTTON2) <> IDYES then begin
    Result := 'Instala Microsoft Edge WebView2 y vuelve a ejecutar este instalador.'; Exit;
  end;
  ExtractTemporaryFile('MicrosoftEdgeWebview2Setup.exe');
  Bootstrapper := ExpandConstant('{tmp}\MicrosoftEdgeWebview2Setup.exe');
  if CompareText(GetSHA256OfFile(Bootstrapper), '{#WebViewSHA}') <> 0 then begin
    Result := 'La copia de WebView2 no coincide con el hash verificado.'; Exit;
  end;
  if not Exec(Bootstrapper, '/silent /install', '', SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 0) or not HasRuntime then
    Result := 'WebView2 no quedó disponible. Instálalo desde la página oficial de Microsoft y vuelve a intentar.';
end;

function TaskFlag(const Name: String): String;
begin
  if WizardIsTaskSelected(Name) then Result := '1' else Result := '0';
end;

procedure CurStepChanged(Step: TSetupStep);
var Code: Integer; Params: String;
begin
  if Step <> ssPostInstall then Exit;
  Params := 'configure ' + TaskFlag('autostart') + ' ' + TaskFlag('browserhosts') + ' {#ChromiumID} {#FirefoxID}';
  if Exec(ExpandConstant('{app}\BrokenDownloader.SetupHelper.exe'), Params, ExpandConstant('{app}'), SW_HIDE, ewWaitUntilTerminated, Code) and (Code = 0) then
    Log('BrokenDownloader setup configuration completed')
  else begin
    Log('BrokenDownloader setup configuration needs repair. Exit: ' + IntToStr(Code));
    SuppressibleMsgBox('La aplicación se instaló. Revisa Inicio con Windows y Navegadores dentro de BrokenDownloader.', mbInformation, MB_OK, IDOK);
  end;
end;

function InitializeUninstall: Boolean;
var Disposition: String; Code: Integer;
begin
  Disposition := 'keep';
  if UninstallSilent then begin
    if HasSwitch('/PURGEDATA=1') then Disposition := 'purge';
  end else if MsgBox('¿Eliminar el historial, preferencias, respaldos y descargas parciales de BrokenDownloader? Los archivos descargados se conservarán.', mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then Disposition := 'purge';
  Result := Exec(ExpandConstant('{app}\BrokenDownloader.SetupHelper.exe'), 'uninstall ' + Disposition, ExpandConstant('{app}'), SW_HIDE, ewWaitUntilTerminated, Code) and (Code = 0);
  if Result then Log('BrokenDownloader uninstall cleanup completed: ' + Disposition)
  else SuppressibleMsgBox('No se pudo preparar la desinstalación. Cierra BrokenDownloader e inténtalo de nuevo.', mbError, MB_OK, IDOK);
end;
