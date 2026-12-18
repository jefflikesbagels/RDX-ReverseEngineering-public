Unicode true
RequestExecutionLevel user
AllowSkipFiles off
ManifestDPIAware true
SetCompressor /SOLID lzma
!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"

!define APPDIR "$LOCALAPPDATA\Programs\Hackura"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hackura"
!define WEBVIEW_KEY "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!define MUI_ICON "..\desktop\brand\icon.ico"
!define MUI_UNICON "..\desktop\brand\icon.ico"

Name "Hackura"
OutFile "${OUTPUT}"
InstallDir "${APPDIR}"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "Hackura"
VIAddVersionKey "FileDescription" "Hackura Desktop Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Hackura contributors"

!define MUI_WELCOMEPAGE_TEXT "This installs Hackura ${VERSION} for your Windows account.$\r$\n$\r$\nClose any running copy of Hackura before continuing. Windows setup makes no changes to your vehicle."
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\Hackura.exe"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!insertmacro MUI_PAGE_FINISH
!define MUI_UNCONFIRMPAGE_TEXT_TOP "Remove Hackura from this Windows account? Your projects, keys, downloaded tools and vehicle settings will be left alone."
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function .onInit
    SetShellVarContext current
    StrCpy $INSTDIR "${APPDIR}"
    ${IfNot} ${RunningX64}
        MessageBox MB_OK|MB_ICONSTOP "Hackura requires 64-bit Windows." /SD IDOK
        SetErrorLevel 2
        Quit
    ${EndIf}

    ; Microsoft documents the machine registration in the 32-bit view.
    SetRegView 32
    ReadRegStr $0 HKLM "${WEBVIEW_KEY}" "pv"
    SetRegView 64
    ${If} $0 == ""
    ${OrIf} $0 == "0.0.0.0"
        ReadRegStr $0 HKCU "${WEBVIEW_KEY}" "pv"
    ${EndIf}
    ${If} $0 == ""
    ${OrIf} $0 == "0.0.0.0"
        MessageBox MB_YESNO|MB_ICONEXCLAMATION "Hackura requires Microsoft Edge WebView2 Runtime. Install the Evergreen Runtime from Microsoft, then run this setup again.$\r$\n$\r$\nOpen the Microsoft download page?" /SD IDNO IDNO missing
        ExecShell "open" "https://developer.microsoft.com/microsoft-edge/webview2/#download-section"
        missing:
        SetErrorLevel 3
        Quit
    ${EndIf}
FunctionEnd

Section "Hackura Desktop"
    SetRegView 64
    ClearErrors
    SetOutPath "$INSTDIR"
    SetOverwrite on
    File /oname=Hackura.exe "${BINARY}"
    WriteUninstaller "$INSTDIR\Uninstall.exe"
    CreateShortcut "$SMPROGRAMS\Hackura.lnk" "$INSTDIR\Hackura.exe"
    CreateShortcut "$DESKTOP\Hackura.lnk" "$INSTDIR\Hackura.exe"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "Hackura"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\Hackura.exe"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
    WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
    WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
    WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
    ${If} ${Errors}
        MessageBox MB_ICONSTOP|MB_OK "Setup could not finish. Close Hackura and retry." /SD IDOK
        SetErrorLevel 1
        Abort
    ${EndIf}
SectionEnd

Section "Uninstall"
    SetShellVarContext current
    SetRegView 64
    StrCpy $INSTDIR "${APPDIR}"
    ClearErrors
    Delete "$INSTDIR\Hackura.exe"
    ${If} ${Errors}
        MessageBox MB_ICONSTOP|MB_OK "Close Hackura before uninstalling." /SD IDOK
        SetErrorLevel 1
        Abort
    ${EndIf}
    Delete "$SMPROGRAMS\Hackura.lnk"
    Delete "$DESKTOP\Hackura.lnk"
    DeleteRegKey HKCU "${UNINSTALL_KEY}"
    Delete "$INSTDIR\Uninstall.exe"
    ; Deliberately non-recursive. User files must survive uninstall.
    RMDir "$INSTDIR"
SectionEnd
