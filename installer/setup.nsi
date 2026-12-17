Unicode true
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "nsDialogs.nsh"
!include "FileFunc.nsh"

!define APPNAME "Aviary"
!define VERSION "1.0.0"
!define PUBLISHER "xeraze"
!define APPEXE "Aviary.exe"
!define AGENTEXE "aviary-agent.exe"

Name "${APPNAME}"
OutFile "..\dist\Aviary-Setup-${VERSION}.exe"
InstallDir "$LOCALAPPDATA\Programs\${APPNAME}"
InstallDirRegKey HKCU "Software\${APPNAME}" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma
SetCompressorDictSize 64
BrandingText "${APPNAME} ${VERSION}"

VIProductVersion "1.0.0.0"
VIAddVersionKey "ProductName" "${APPNAME}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileDescription" "${APPNAME} installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 xeraze"
VIAddVersionKey "CompanyName" "${PUBLISHER}"

!define MUI_ICON "..\app.ico"
!define MUI_UNICON "..\app.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "${APPNAME} ${VERSION}"
!define MUI_WELCOMEPAGE_TEXT "Network plugins for Phoenix.$\r$\n$\r$\nInstalls to your user profile. No administrator rights required.$\r$\n$\r$\nOne self-contained core, no Python or extra downloads."

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "..\LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
Page custom PhoenixPageCreate PhoenixPageLeave
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Launch ${APPNAME}"
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchApp
!define MUI_FINISHPAGE_LINK "Read me"
!define MUI_FINISHPAGE_LINK_LOCATION "$INSTDIR\README.md"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; Sign the installer and the generated uninstaller when a certificate is configured.
!ifdef SIGN_PS
    !finalize '"${SIGN_PS}" -NoProfile -ExecutionPolicy Bypass -File "${SIGN_SCRIPT}" "%1"'
    !uninstfinalize '"${SIGN_PS}" -NoProfile -ExecutionPolicy Bypass -File "${SIGN_SCRIPT}" "%1"'
!endif

; --- Phoenix location -------------------------------------------------------
Var PhoenixPath
Var PhoenixField

Function PhoenixPageCreate
    ${If} $PhoenixPath == ""
        ReadRegStr $PhoenixPath HKCU "Software\${APPNAME}" "PhoenixExe"
    ${EndIf}
    ${If} $PhoenixPath == ""
        ${If} ${FileExists} "$LOCALAPPDATA\DiscordPhoenix\DiscordDevelopment.exe"
            StrCpy $PhoenixPath "$LOCALAPPDATA\DiscordPhoenix\DiscordDevelopment.exe"
        ${ElseIf} ${FileExists} "$LOCALAPPDATA\Programs\Phoenix\DiscordDevelopment.exe"
            StrCpy $PhoenixPath "$LOCALAPPDATA\Programs\Phoenix\DiscordDevelopment.exe"
        ${ElseIf} ${FileExists} "$PROGRAMFILES64\Phoenix\DiscordDevelopment.exe"
            StrCpy $PhoenixPath "$PROGRAMFILES64\Phoenix\DiscordDevelopment.exe"
        ${ElseIf} ${FileExists} "$PROGRAMFILES\Phoenix\DiscordDevelopment.exe"
            StrCpy $PhoenixPath "$PROGRAMFILES\Phoenix\DiscordDevelopment.exe"
        ${EndIf}
    ${EndIf}
    nsDialogs::Create 1018
    Pop $0
    ${If} $0 == error
        Abort
    ${EndIf}
    ${NSD_CreateLabel} 0 0 100% 24u "Phoenix location (DiscordDevelopment.exe). Leave it blank to detect it automatically."
    Pop $0
    ${NSD_CreateText} 0 28u -90u 14u "$PhoenixPath"
    Pop $PhoenixField
    ${NSD_CreateBrowseButton} -80u 27u 80u 16u "Browse..."
    Pop $0
    ${NSD_OnClick} $0 PhoenixBrowse
    nsDialogs::Show
FunctionEnd

Function PhoenixBrowse
    ${NSD_GetText} $PhoenixField $PhoenixPath
    nsDialogs::SelectFileDialog open "$PhoenixPath" "DiscordDevelopment.exe|DiscordDevelopment.exe|Executables|*.exe|"
    Pop $0
    ${If} $0 != ""
        StrCpy $PhoenixPath $0
        ${NSD_SetText} $PhoenixField "$PhoenixPath"
    ${EndIf}
FunctionEnd

Function PhoenixPageLeave
    ${NSD_GetText} $PhoenixField $PhoenixPath
    ${If} $PhoenixPath != ""
        WriteRegStr HKCU "Software\${APPNAME}" "PhoenixExe" "$PhoenixPath"
    ${EndIf}
FunctionEnd

Function LaunchApp
    ExecShell "open" "$INSTDIR\${APPEXE}"
FunctionEnd

Section "${APPNAME}" SecMain
    SectionIn RO
    SetOutPath "$TEMP"

    ; Remember whether autostart was on so a silent update keeps the user's choice.
    StrCpy $2 "0"
    ReadRegStr $3 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${APPNAME}"
    ${If} $3 != ""
        StrCpy $2 "1"
    ${EndIf}
    ReadRegStr $3 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "PhoenixNetMod"
    ${If} $3 != ""
        StrCpy $2 "1"
    ${EndIf}

    ; Find the old PhoenixNetMod installation. Older builds stored the path in
    ; the uninstall key or not at all, so fall back to known locations.
    StrCpy $4 ""
    ReadRegStr $4 HKCU "Software\PhoenixNetMod" "InstallDir"
    ${If} $4 == ""
        ReadRegStr $4 HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoenixNetMod" "InstallLocation"
    ${EndIf}
    ${If} $4 == ""
        ${If} ${FileExists} "$LOCALAPPDATA\Programs\PhoenixNetMod\PhoenixNetMod.exe"
            StrCpy $4 "$LOCALAPPDATA\Programs\PhoenixNetMod"
        ${EndIf}
    ${EndIf}

    ; Stop the current app, the old Python proxy and Phoenix so files and the
    ; proxy environment can be replaced safely.
    nsExec::Exec 'taskkill /IM ${APPEXE} /F'
    nsExec::Exec 'taskkill /IM ${AGENTEXE} /F'
    nsExec::Exec 'taskkill /IM PhoenixNetMod.exe /F'
    ${If} $4 != ""
        ${If} ${FileExists} "$4\core\stop.ps1"
            nsExec::Exec '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$4\core\stop.ps1"'
        ${Else}
            nsExec::Exec '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -Command "Get-CimInstance Win32_Process -Filter \"Name = ''python.exe''\" | Where-Object { $$_.CommandLine -match ''netmod_addon|proxy\.py'' } | ForEach-Object { Stop-Process -Id $$_.ProcessId -Force -ErrorAction SilentlyContinue }"'
        ${EndIf}
    ${EndIf}
    nsExec::Exec 'taskkill /IM DiscordDevelopment.exe /F'
    Sleep 1200

    ; One-time move from PhoenixNetMod to Aviary. Renaming the whole folder is
    ; instant and keeps history, settings, plugin state and the database.
    ${If} $4 != ""
        ${If} "$4" != "$INSTDIR"
            ${If} ${FileExists} "$4\data\*.*"
                ${IfNot} ${FileExists} "$INSTDIR\data\*.*"
                    ${If} ${FileExists} "$INSTDIR"
                        RMDir "$INSTDIR"
                    ${EndIf}
                    Rename "$4" "$INSTDIR"
                    IfErrors 0 MigrationDone
                    CreateDirectory "$INSTDIR\data"
                    nsExec::ExecToStack 'cmd /c xcopy /E /I /H /Y /Q "$4\data" "$INSTDIR\data"'
                    Pop $5
                    Pop $6
                    ${If} $5 == "0"
                        RMDir /r "$4"
                    ${EndIf}
                ${EndIf}
            ${EndIf}
        ${EndIf}
    ${EndIf}
    MigrationDone:

    SetOutPath "$INSTDIR"
    RMDir /r "$INSTDIR\core"
    RMDir /r "$INSTDIR\app"
    RMDir /r "$INSTDIR\runtime"
    Delete "$INSTDIR\start.cmd"
    Delete "$INSTDIR\stop.cmd"
    Delete "$INSTDIR\start.vbs"
    Delete "$INSTDIR\stop.vbs"
    Delete "$INSTDIR\start.ps1"
    Delete "$INSTDIR\stop.ps1"
    Delete "$INSTDIR\setup.ps1"
    Delete "$INSTDIR\autostart.vbs"
    Delete "$INSTDIR\manager.cmd"
    Delete "$INSTDIR\requirements.txt"
    Delete "$INSTDIR\README.md"
    Delete "$INSTDIR\LICENSE"
    Delete "$INSTDIR\THIRD_PARTY.md"
    Delete "$INSTDIR\TRADEMARK.md"
    Delete "$INSTDIR\SECURITY.md"
    Delete "$INSTDIR\PRIVACY.md"
    Delete "$INSTDIR\Uninstall.exe"
    Delete "$INSTDIR\PhoenixNetMod.exe"
    Delete "$INSTDIR\Microsoft.Web.WebView2.Core.dll"
    Delete "$INSTDIR\Microsoft.Web.WebView2.WinForms.dll"
    Delete "$INSTDIR\WebView2Loader.dll"

    File /r "..\dist\Aviary\*.*"
    CreateDirectory "$INSTDIR\data"
    RMDir /r "$INSTDIR\data\mitmconf"
    Delete "$INSTDIR\data\mitm.out"
    Delete "$INSTDIR\data\mitm.err"

    ; Start menu root shortcut: Windows search finds the app by name.
    Delete "$SMPROGRAMS\${APPNAME}.lnk"
    Delete "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk"
    Delete "$SMPROGRAMS\${APPNAME}\Uninstall ${APPNAME}.lnk"
    RMDir "$SMPROGRAMS\${APPNAME}"
    CreateShortcut "$SMPROGRAMS\${APPNAME}.lnk" "$INSTDIR\${APPEXE}" "" "$INSTDIR\${APPEXE}" 0

    ; Remove old shortcuts and old autostart before the optional sections run.
    Delete "$DESKTOP\PhoenixNetMod.lnk"
    Delete "$DESKTOP\${APPNAME}.lnk"
    Delete "$SMPROGRAMS\PhoenixNetMod.lnk"
    Delete "$SMPROGRAMS\PhoenixNetMod\PhoenixNetMod.lnk"
    Delete "$SMPROGRAMS\PhoenixNetMod\Uninstall PhoenixNetMod.lnk"
    RMDir "$SMPROGRAMS\PhoenixNetMod"
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "PhoenixNetMod"

    ; Drop the old mitmproxy CA and old registry records after migration.
    ReadRegStr $1 HKCU "Software\PhoenixNetMod" "CertThumbprint"
    ${If} $1 != ""
        nsExec::Exec 'certutil -user -delstore Root $1'
    ${EndIf}
    DeleteRegKey HKCU "Software\PhoenixNetMod"
    DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoenixNetMod"

    WriteRegStr HKCU "Software\${APPNAME}" "InstallDir" "$INSTDIR"
    WriteRegStr HKCU "Software\${APPNAME}" "Version" "${VERSION}"
    WriteUninstaller "$INSTDIR\core\Uninstall.exe"

    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}" "DisplayName" "${APPNAME}"
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}" "DisplayVersion" "${VERSION}"
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}" "Publisher" "${PUBLISHER}"
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}" "DisplayIcon" "$INSTDIR\${APPEXE}"
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}" "InstallLocation" "$INSTDIR"
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}" "UninstallString" '"$INSTDIR\core\Uninstall.exe"'
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}" "QuietUninstallString" '"$INSTDIR\core\Uninstall.exe" /S'
    WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}" "NoModify" 1
    WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}" "NoRepair" 1
SectionEnd

Section "Desktop shortcut" SecDesktop
    CreateShortcut "$DESKTOP\${APPNAME}.lnk" "$INSTDIR\${APPEXE}" "" "$INSTDIR\${APPEXE}" 0
SectionEnd

Section "Start with Windows" SecAutostart
    ${If} ${Silent}
        ${If} $2 == "1"
            WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${APPNAME}" '"$INSTDIR\${APPEXE}" --minimized'
        ${EndIf}
    ${Else}
        WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${APPNAME}" '"$INSTDIR\${APPEXE}" --minimized'
    ${EndIf}
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
    !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "Core, plugins, Start menu shortcut and uninstaller."
    !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "Shortcut on the desktop."
    !insertmacro MUI_DESCRIPTION_TEXT ${SecAutostart} "Starts Aviary minimized when you sign in to Windows."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
    SetOutPath "$TEMP"

    ReadRegStr $0 HKCU "Software\${APPNAME}" "InstallDir"
    ${If} $0 == ""
        ${GetParent} "$EXEDIR" $0
    ${EndIf}
    ${If} $0 != ""
        StrCpy $INSTDIR $0
    ${EndIf}

    nsExec::Exec 'taskkill /IM ${APPEXE} /F'
    nsExec::Exec 'taskkill /IM ${AGENTEXE} /F'
    nsExec::Exec 'taskkill /IM PhoenixNetMod.exe /F'
    nsExec::Exec 'taskkill /IM DiscordDevelopment.exe /F'
    ${If} ${FileExists} "$INSTDIR\core\stop.ps1"
        nsExec::Exec '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$INSTDIR\core\stop.ps1"'
    ${EndIf}

    ReadRegStr $1 HKCU "Software\${APPNAME}" "CertThumbprint"
    ${If} $1 != ""
        nsExec::Exec 'certutil -user -delstore Root $1'
    ${EndIf}
    ReadRegStr $1 HKCU "Software\PhoenixNetMod" "CertThumbprint"
    ${If} $1 != ""
        nsExec::Exec 'certutil -user -delstore Root $1'
    ${EndIf}

    Delete "$DESKTOP\${APPNAME}.lnk"
    Delete "$DESKTOP\PhoenixNetMod.lnk"
    Delete "$SMPROGRAMS\${APPNAME}.lnk"
    Delete "$SMPROGRAMS\PhoenixNetMod.lnk"
    Delete "$SMPROGRAMS\PhoenixNetMod\PhoenixNetMod.lnk"
    Delete "$SMPROGRAMS\PhoenixNetMod\Uninstall PhoenixNetMod.lnk"
    RMDir "$SMPROGRAMS\PhoenixNetMod"

    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${APPNAME}"
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "PhoenixNetMod"
    DeleteRegKey HKCU "Software\${APPNAME}"
    DeleteRegKey HKCU "Software\PhoenixNetMod"
    DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}"
    DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoenixNetMod"

    ${If} ${Silent}
        Goto KeepData
    ${EndIf}
    MessageBox MB_YESNO|MB_ICONQUESTION "Delete the message log, settings and certificate keys in data\?" IDNO KeepData
    RMDir /r "$INSTDIR\data"
    KeepData:

    RMDir /r "$INSTDIR\core"
    RMDir /r "$INSTDIR\plugins"
    Delete "$INSTDIR\${APPEXE}"
    Delete "$INSTDIR\README.md"
    Delete "$INSTDIR\LICENSE"
    Delete "$INSTDIR\THIRD_PARTY.md"
    Delete "$INSTDIR\TRADEMARK.md"
    Delete "$INSTDIR\SECURITY.md"
    Delete "$INSTDIR\PRIVACY.md"
    RMDir "$INSTDIR"
SectionEnd

Function .onInstSuccess
    ${If} ${Silent}
        ExecShell "open" "$INSTDIR\${APPEXE}"
    ${EndIf}
FunctionEnd
