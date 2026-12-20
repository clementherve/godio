; godio installer.
;
; Build (CI does this after the binaries are built):
;
;   makensis /DVERSION=v1.2.3 /DSRCDIR=..\..\dist\godio /DOUTFILE=..\..\dist\godio-setup.exe godio.nsi
;
; godio installs per user, into %LOCALAPPDATA%\Programs\godio, with no
; elevation prompt. That is not only a convenience: `godio setup` downloads
; whisper.cpp and the models next to the executables, and `godio update`
; replaces the executables in place, so the install directory has to be
; writable by the user who runs them.

Unicode true
SetCompressor /SOLID lzma
RequestExecutionLevel user
ManifestDPIAware true

!ifndef VERSION
  !define VERSION "dev"
!endif
!ifndef SRCDIR
  !define SRCDIR "..\..\dist\godio"
!endif
!ifndef OUTFILE
  !define OUTFILE "godio-setup.exe"
!endif
; VIProductVersion insists on four numbers; CI passes them when the tag has
; them, and a dev build reads as 0.0.0.0.
!ifndef NUMVERSION
  !define NUMVERSION "0.0.0.0"
!endif

!define APP       "godio"
!define PUBLISHER "Clement Herve"
!define URL       "https://github.com/clementherve/godio"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\godio"
!define ICON      "..\..\packaging\windows\godio.ico"
; The same names as internal/autostart, which owns this setting once installed.
!define RUNKEY    "Software\Microsoft\Windows\CurrentVersion\Run"
!define APPROVED  "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run"
!define OWNKEY    "Software\godio"
!define MARKER    "AutostartConfigured"
!define WEBVIEW   "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "${APP}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\godio"
InstallDirRegKey HKCU "${UNINSTKEY}" "InstallLocation"
BrandingText "${APP} ${VERSION}"

VIProductVersion "${NUMVERSION}"
VIAddVersionKey "ProductName"     "${APP}"
VIAddVersionKey "ProductVersion"  "${VERSION}"
VIAddVersionKey "FileVersion"     "${VERSION}"
VIAddVersionKey "FileDescription" "${APP} installer"
VIAddVersionKey "CompanyName"     "${PUBLISHER}"
VIAddVersionKey "LegalCopyright"  "GPL-3.0"

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"
!include "Sections.nsh"

!define MUI_ICON   "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_SMALLDESC
!define MUI_FINISHPAGE_RUN "$INSTDIR\godio-tray.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$(RunTray)"
!define MUI_FINISHPAGE_SHOWREADME "$INSTDIR\README.md"
!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "..\..\LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "French"

LangString RunTray       ${LANG_ENGLISH} "Start godio now"
LangString RunTray       ${LANG_FRENCH}  "Lancer godio maintenant"
LangString SecApp        ${LANG_ENGLISH} "godio (required)"
LangString SecApp        ${LANG_FRENCH}  "godio (requis)"
LangString SecAppDesc    ${LANG_ENGLISH} "The godio application, its command line and a Start menu shortcut."
LangString SecAppDesc    ${LANG_FRENCH}  "L'application godio, sa ligne de commande et un raccourci dans le menu Démarrer."
LangString SecStartup    ${LANG_ENGLISH} "Start with Windows"
LangString SecStartup    ${LANG_FRENCH}  "Lancer au démarrage de Windows"
LangString SecStartupDesc ${LANG_ENGLISH} "Start godio in the notification area when you sign in."
LangString SecStartupDesc ${LANG_FRENCH}  "Lancer godio dans la zone de notification à l'ouverture de session."
LangString SecPath       ${LANG_ENGLISH} "Add godio to the PATH"
LangString SecPath       ${LANG_FRENCH}  "Ajouter godio au PATH"
LangString SecPathDesc   ${LANG_ENGLISH} "Lets you type godio in any terminal (for your user account only)."
LangString SecPathDesc   ${LANG_FRENCH}  "Permet de taper godio dans n'importe quel terminal (pour votre compte uniquement)."
LangString SecDeps       ${LANG_ENGLISH} "Download whisper.cpp and the models"
LangString SecDeps       ${LANG_FRENCH}  "Télécharger whisper.cpp et les modèles"
LangString SecDepsDesc   ${LANG_ENGLISH} "Runs godio setup: about 1.5 GB for a GPU, less for a CPU. It can be run later from the settings."
LangString SecDepsDesc   ${LANG_FRENCH}  "Lance godio setup : environ 1,5 Go avec un GPU, moins sur CPU. Peut être lancé plus tard depuis les réglages."
LangString Running       ${LANG_ENGLISH} "godio is running and will be closed to continue. A recording in progress will be stopped and kept."
LangString Running       ${LANG_FRENCH}  "godio est en cours d'exécution et va être fermé pour continuer. Un enregistrement en cours sera arrêté et conservé."
LangString SetupFailed   ${LANG_ENGLISH} "godio setup did not finish. Run it again from the settings or with godio setup."
LangString SetupFailed   ${LANG_FRENCH}  "godio setup n'a pas abouti. Relancez-le depuis les réglages ou avec godio setup."
LangString KeepData      ${LANG_ENGLISH} "Your configuration and your recordings are kept. Delete them as well?"
LangString KeepData      ${LANG_FRENCH}  "Votre configuration et vos enregistrements sont conservés. Les supprimer aussi ?"

LangString NoWebView     ${LANG_ENGLISH} "Microsoft WebView2 could not be installed. godio will record, but cannot show its window until you install it from https://go.microsoft.com/fwlink/p/?LinkId=2124703"
LangString NoWebView     ${LANG_FRENCH}  "Microsoft WebView2 n'a pas pu être installé. godio enregistrera, mais ne pourra pas afficher sa fenêtre tant que vous ne l'aurez pas installé depuis https://go.microsoft.com/fwlink/p/?LinkId=2124703"

; closeTray asks before closing a running godio, because the binaries it runs
; from cannot be replaced or deleted while it is open. QUITTER is a godio-tray
; of this version, which asks the running one to save its recording and leave.
; Versions up to 0.6.0 do not understand that and are ended the hard way.
!macro closeTray un QUITTER
Function ${un}closeTray
  nsExec::ExecToStack `cmd /c tasklist /FI "IMAGENAME eq godio-tray.exe" /NH | find /I "godio-tray.exe"`
  Pop $0
  Pop $1
  ${If} $0 == 0
    MessageBox MB_OKCANCEL|MB_ICONINFORMATION "$(Running)" /SD IDOK IDOK +2
    Abort
    ExecWait `"${QUITTER}" --quit` $0
    nsExec::Exec `taskkill /F /IM godio-tray.exe`
    Pop $0
    Sleep 500
  ${EndIf}
FunctionEnd
!macroend
!insertmacro closeTray ""    "$PLUGINSDIR\godio-tray.exe"
!insertmacro closeTray "un." "$INSTDIR\godio-tray.exe"

; The PATH is edited through PowerShell rather than NSIS string functions,
; which cap strings at 1024 characters and would truncate a long PATH.
!define PS `powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command`

Section "$(SecApp)" SecApp
  SectionIn RO
  InitPluginsDir
  File "/oname=$PLUGINSDIR\godio-tray.exe" "${SRCDIR}\godio-tray.exe"
  Call closeTray

  SetOutPath "$INSTDIR"
  File "${SRCDIR}\godio.exe"
  File "${SRCDIR}\godio-tray.exe"
  File "${SRCDIR}\README.md"
  File "..\..\LICENSE"

  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateShortCut "$SMPROGRAMS\godio.lnk" "$INSTDIR\godio-tray.exe" "" "$INSTDIR\godio-tray.exe" 0

  WriteRegStr   HKCU "${UNINSTKEY}" "DisplayName"     "${APP}"
  WriteRegStr   HKCU "${UNINSTKEY}" "DisplayVersion"  "${VERSION}"
  WriteRegStr   HKCU "${UNINSTKEY}" "Publisher"       "${PUBLISHER}"
  WriteRegStr   HKCU "${UNINSTKEY}" "URLInfoAbout"    "${URL}"
  WriteRegStr   HKCU "${UNINSTKEY}" "DisplayIcon"     "$INSTDIR\godio-tray.exe"
  WriteRegStr   HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr   HKCU "${UNINSTKEY}" "UninstallString" `"$INSTDIR\uninstall.exe"`
  WriteRegStr   HKCU "${UNINSTKEY}" "QuietUninstallString" `"$INSTDIR\uninstall.exe" /S`
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
SectionEnd

; The window is drawn by WebView2. Windows 11 has it, Windows 10 nearly always.
Section "-WebView2"
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\${WEBVIEW}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\${WEBVIEW}" "pv"
  ${EndIf}
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    DetailPrint "Microsoft WebView2..."
    nsExec::ExecToLog `${PS} "$$ErrorActionPreference='Stop'; $$ProgressPreference='SilentlyContinue'; [Net.ServicePointManager]::SecurityProtocol=[Net.ServicePointManager]::SecurityProtocol -bor 3072; $$f='$PLUGINSDIR\webview2.exe'; Invoke-WebRequest -UseBasicParsing 'https://go.microsoft.com/fwlink/p/?LinkId=2124703' -OutFile $$f; $$s=Get-AuthenticodeSignature $$f; if ($$s.Status -ne 'Valid' -or $$s.SignerCertificate.Subject -notmatch 'O=Microsoft Corporation') { exit 1 }; exit (Start-Process $$f '/silent /install' -Wait -PassThru).ExitCode"`
    Pop $0
    ${If} $0 != 0
      MessageBox MB_OK|MB_ICONEXCLAMATION "$(NoWebView)" /SD IDOK
    ${EndIf}
  ${EndIf}
SectionEnd

Section "$(SecStartup)" SecStartup
  ; The shortcut of 0.6.0 and before may have been disabled in the Windows
  ; settings: godio itself reads that at its first launch, and moves it.
  ReadRegDWORD $0 HKCU "${OWNKEY}" "${MARKER}"
  ${If} $0 != 1
  ${AndIf} ${FileExists} "$SMSTARTUP\godio.lnk"
    Goto done
  ${EndIf}
  Delete "$SMSTARTUP\godio.lnk"
  WriteRegStr   HKCU "${RUNKEY}" "${APP}" `"$INSTDIR\godio-tray.exe" --autostart`
  WriteRegDWORD HKCU "${OWNKEY}" "${MARKER}" 1
  done:
SectionEnd

; Runs after the choice above: not ticked means no, and is remembered, or godio
; would turn it on at its first launch.
Section "-NoStartup"
  ${IfNot} ${SectionIsSelected} ${SecStartup}
    Delete "$SMSTARTUP\godio.lnk"
    DeleteRegValue HKCU "${RUNKEY}" "${APP}"
    WriteRegDWORD  HKCU "${OWNKEY}" "${MARKER}" 1
  ${EndIf}
SectionEnd

Section "$(SecPath)" SecPath
  nsExec::Exec `${PS} "$$d='$INSTDIR'; $$p=[Environment]::GetEnvironmentVariable('Path','User'); if (-not $$p) { $$p='' }; if (($$p -split ';') -notcontains $$d) { [Environment]::SetEnvironmentVariable('Path', (($$p.TrimEnd(';'), $$d) -join ';').TrimStart(';'), 'User') }"`
SectionEnd

Section "$(SecDeps)" SecDeps
  ; A console window on purpose: the download is long, and setup prints its
  ; progress there.
  ExecWait `"$INSTDIR\godio.exe" setup` $0
  ${If} $0 != 0
    MessageBox MB_OK|MB_ICONEXCLAMATION "$(SetupFailed)" /SD IDOK
  ${EndIf}
SectionEnd

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY

  ; /NOSETUP skips the download of whisper.cpp and the models, for silent
  ; installs.
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/NOSETUP" $1
  ${IfNot} ${Errors}
    !insertmacro UnselectSection ${SecDeps}
  ${EndIf}

  ; An upgrade does not turn back on what the user turned off.
  ClearErrors
  ReadRegDWORD $0 HKCU "${OWNKEY}" "${MARKER}"
  ${IfNot} ${Errors}
    ReadRegStr $1 HKCU "${RUNKEY}" "${APP}"
    ${If} $1 == ""
      !insertmacro UnselectSection ${SecStartup}
    ${EndIf}
  ${EndIf}
FunctionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecApp}     "$(SecAppDesc)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecStartup} "$(SecStartupDesc)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecPath}    "$(SecPathDesc)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDeps}    "$(SecDepsDesc)"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Function un.onInit
  !insertmacro MUI_UNGETLANGUAGE
FunctionEnd

Section "Uninstall"
  Call un.closeTray

  Delete "$SMPROGRAMS\godio.lnk"
  Delete "$SMSTARTUP\godio.lnk"
  DeleteRegValue HKCU "${RUNKEY}" "${APP}"
  DeleteRegValue HKCU "${APPROVED}" "${APP}"
  DeleteRegKey   HKCU "${OWNKEY}"

  nsExec::Exec `${PS} "$$d='$INSTDIR'; $$p=[Environment]::GetEnvironmentVariable('Path','User'); if ($$p) { [Environment]::SetEnvironmentVariable('Path', (($$p -split ';') | Where-Object { $$_ -and $$_ -ne $$d }) -join ';', 'User') }"`

  ; Only what the installer, godio setup and godio update put there: the
  ; install directory may have been chosen to be one that holds other files.
  Delete "$INSTDIR\godio.exe"
  Delete "$INSTDIR\godio-tray.exe"
  Delete "$INSTDIR\godio.exe.old"
  Delete "$INSTDIR\godio-tray.exe.old"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\LICENSE"
  RMDir /r "$INSTDIR\whisper"
  RMDir /r "$INSTDIR\models"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  DeleteRegKey HKCU "${UNINSTKEY}"
  RMDir /r "$LOCALAPPDATA\godio\webview" ; the window's cache

  ; config.toml and the sessions are the user's data, not the program's:
  ; kept unless asked, and never in a silent uninstall.
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(KeepData)" /SD IDNO IDNO done
    RMDir /r "$APPDATA\godio"
    RMDir /r "$LOCALAPPDATA\godio"
  done:
SectionEnd
