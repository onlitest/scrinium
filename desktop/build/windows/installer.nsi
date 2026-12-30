; Windows installer of the desktop app, for the current user only: it needs no
; administrator rights. `make package-windows` builds it, passing:
;   VERSION      version shown to the user
;   NUM_VERSION  the same as X.Y.Z, 0.0.0 for an untagged build
;   ARCH         amd64 or arm64
;   BIN_DIR      folder of scrinium.exe and scrinium.ico; the installer goes there
;   WEBVIEW2     Microsoft's WebView2 bootstrapper, shipped with Wails
Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"

; File only takes backslashes.
!searchreplace BIN "${BIN_DIR}" "/" "\"
!searchreplace WEBVIEW2_SETUP "${WEBVIEW2}" "/" "\"

!define EXE "scrinium.exe"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\OnlitestScrinium"
!define WEBVIEW2_ID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "Scrinium"
BrandingText "Scrinium ${VERSION}"
OutFile "${BIN}\scrinium-${ARCH}-installer.exe"
; Fixed folder: no page to change it.
InstallDir "$LOCALAPPDATA\Programs\Scrinium"

VIProductVersion "${NUM_VERSION}.0"
VIFileVersion "${NUM_VERSION}.0"

!define MUI_ICON "${BIN}\scrinium.ico"
!define MUI_UNICON "${BIN}\scrinium.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!define MUI_UNCONFIRMPAGE_TEXT_TOP "Scrinium verrà rimosso da questo computer. I dati e le chiavi restano: il database è in $APPDATA\Scrinium, le chiavi in Gestione credenziali di Windows."

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Italian"

VIAddVersionKey /LANG=${LANG_ITALIAN} "ProductName" "Scrinium"
VIAddVersionKey /LANG=${LANG_ITALIAN} "CompanyName" "Onlitest"
VIAddVersionKey /LANG=${LANG_ITALIAN} "FileDescription" "Installazione di Scrinium"
VIAddVersionKey /LANG=${LANG_ITALIAN} "LegalCopyright" "Onlitest, EUPL-1.2"
VIAddVersionKey /LANG=${LANG_ITALIAN} "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=${LANG_ITALIAN} "ProductVersion" "${VERSION}"

; Windows locks the executable while the app runs. Exit codes for silent runs:
; 2 when the app is open.
!macro requireClosed
  ${If} ${FileExists} "$INSTDIR\${EXE}"
  retry:
    ClearErrors
    FileOpen $0 "$INSTDIR\${EXE}" a
    ${If} ${Errors}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Scrinium è aperto. Chiudilo e riprova." /SD IDCANCEL IDRETRY retry
      SetErrorLevel 2
      Quit
    ${EndIf}
    FileClose $0
  ${EndIf}
!macroend

!macro readWebView2
  SetRegView 64
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_ID}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_ID}" "pv"
  ${EndIf}
!macroend

Function .onInit
!if "${ARCH}" == "arm64"
  ${IfNot} ${IsNativeARM64}
!else
  ${IfNot} ${RunningX64}
!endif
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONSTOP "Questa versione di Scrinium richiede Windows 10 o successivo, a 64 bit (${ARCH})." /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
  !insertmacro requireClosed
FunctionEnd

Function un.onInit
  !insertmacro requireClosed
FunctionEnd

Section
  !insertmacro readWebView2
  ${If} $0 == ""
    DetailPrint "Scaricamento e installazione di Microsoft WebView2..."
    InitPluginsDir
    File "/oname=$PLUGINSDIR\webview2.exe" "${WEBVIEW2_SETUP}"
    ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install'
    !insertmacro readWebView2
    ${If} $0 == ""
      MessageBox MB_OK|MB_ICONSTOP "Non è stato possibile installare Microsoft WebView2, che serve a Scrinium. Controlla la connessione a Internet e riprova." /SD IDOK
      SetErrorLevel 4
      Quit
    ${EndIf}
  ${EndIf}

  SetOutPath "$INSTDIR"
  File "/oname=${EXE}" "${BIN}\scrinium.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Scrinium.lnk" "$INSTDIR\${EXE}"
  CreateShortcut "$DESKTOP\Scrinium.lnk" "$INSTDIR\${EXE}"

  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "Scrinium"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "Onlitest"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" $0
SectionEnd

Section "Uninstall"
  ; Only what the installer and the webview created. The data of the school in
  ; $APPDATA\Scrinium and its keys are never touched.
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Scrinium.lnk"
  Delete "$DESKTOP\Scrinium.lnk"
  ; WebView2 cache, named after the executable. Its processes outlive the app by
  ; a few seconds and lock some files: try again for up to 15 seconds.
  ${For} $1 1 30
    RMDir /r "$APPDATA\${EXE}"
    ${IfNot} ${FileExists} "$APPDATA\${EXE}\*.*"
      ${Break}
    ${EndIf}
    Sleep 500
  ${Next}
  SetRegView 64
  DeleteRegKey HKCU "${UNINST_KEY}"
SectionEnd
