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
!define ICON      "..\..\internal\assets\icons\idle.ico"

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
LangString SecAppDesc    ${LANG_ENGLISH} "The tray icon, the godio command line and a Start menu shortcut."
LangString SecAppDesc    ${LANG_FRENCH}  "L'icône de la zone de notification, la ligne de commande godio et un raccourci dans le menu Démarrer."
LangString SecStartup    ${LANG_ENGLISH} "Start with Windows"
LangString SecStartup    ${LANG_FRENCH}  "Lancer au démarrage de Windows"
LangString SecStartupDesc ${LANG_ENGLISH} "Start the tray icon when you sign in."
LangString SecStartupDesc ${LANG_FRENCH}  "Lancer l'icône de la zone de notification à l'ouverture de session."
LangString SecPath       ${LANG_ENGLISH} "Add godio to the PATH"
LangString SecPath       ${LANG_FRENCH}  "Ajouter godio au PATH"
LangString SecPathDesc   ${LANG_ENGLISH} "Lets you type godio in any terminal (for your user account only)."
LangString SecPathDesc   ${LANG_FRENCH}  "Permet de taper godio dans n'importe quel terminal (pour votre compte uniquement)."
LangString SecDeps       ${LANG_ENGLISH} "Download whisper.cpp and the models"
LangString SecDeps       ${LANG_FRENCH}  "Télécharger whisper.cpp et les modèles"
LangString SecDepsDesc   ${LANG_ENGLISH} "Runs godio setup: about 1.5 GB for a GPU, less for a CPU. It can be run later from the tray."
LangString SecDepsDesc   ${LANG_FRENCH}  "Lance godio setup : environ 1,5 Go avec un GPU, moins sur CPU. Peut être lancé plus tard depuis la zone de notification."
LangString Running       ${LANG_ENGLISH} "godio is running and will be closed to continue. A recording in progress will be stopped."
LangString Running       ${LANG_FRENCH}  "godio est en cours d'exécution et va être fermé pour continuer. Un enregistrement en cours sera arrêté."
LangString SetupFailed   ${LANG_ENGLISH} "godio setup did not finish. Run it again from the tray (Install / update the models) or with godio setup."
LangString SetupFailed   ${LANG_FRENCH}  "godio setup n'a pas abouti. Relancez-le depuis la zone de notification (Installer / mettre à jour les modèles) ou avec godio setup."
LangString KeepData      ${LANG_ENGLISH} "Your configuration and your recordings are kept. Delete them as well?"
LangString KeepData      ${LANG_FRENCH}  "Votre configuration et vos enregistrements sont conservés. Les supprimer aussi ?"

; closeTray asks before closing a running tray, because the binaries it runs
; from cannot be replaced or deleted while it is open.
!macro closeTray un
Function ${un}closeTray
  nsExec::ExecToStack `cmd /c tasklist /FI "IMAGENAME eq godio-tray.exe" /NH | find /I "godio-tray.exe"`
  Pop $0
  Pop $1
  ${If} $0 == 0
    MessageBox MB_OKCANCEL|MB_ICONINFORMATION "$(Running)" /SD IDOK IDOK +2
    Abort
    nsExec::Exec `taskkill /IM godio-tray.exe`
    Sleep 1500
    nsExec::Exec `taskkill /F /IM godio-tray.exe`
  ${EndIf}
FunctionEnd
!macroend
!insertmacro closeTray ""
!insertmacro closeTray "un."

; The PATH is edited through PowerShell rather than NSIS string functions,
; which cap strings at 1024 characters and would truncate a long PATH.
!define PS `powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command`

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY
FunctionEnd

Section "$(SecApp)" SecApp
  SectionIn RO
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

Section "$(SecStartup)" SecStartup
  CreateShortCut "$SMSTARTUP\godio.lnk" "$INSTDIR\godio-tray.exe" "" "$INSTDIR\godio-tray.exe" 0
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

  ; config.toml and the sessions are the user's data, not the program's:
  ; kept unless asked, and never in a silent uninstall.
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(KeepData)" /SD IDNO IDNO done
    RMDir /r "$APPDATA\godio"
    RMDir /r "$LOCALAPPDATA\godio"
  done:
SectionEnd
