Unicode true
RequestExecutionLevel user
SetCompressor /SOLID lzma
!include "MUI2.nsh"
Name "彩记"
!getdllversion "..\bin\Caiji.exe" Ver_
!define VERSION "${Ver_1}.${Ver_2}.${Ver_3}"
OutFile "..\..\release\Caiji-${VERSION}-Setup-x64.exe"
InstallDir "$LOCALAPPDATA\Programs\Caiji"
Icon "icon.ico"
UninstallIcon "icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\Caiji.exe"
!define MUI_FINISHPAGE_RUN_TEXT "打开彩记"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!define APPKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Caiji"

Section "彩记"
 SetShellVarContext current
 SetOutPath "$INSTDIR"
 File "..\bin\Caiji.exe"
 WriteUninstaller "$INSTDIR\Uninstall.exe"
 CreateShortcut "$SMPROGRAMS\彩记.lnk" "$INSTDIR\Caiji.exe"
 WriteRegStr HKCU "${APPKEY}" "DisplayName" "彩记"
 WriteRegStr HKCU "${APPKEY}" "DisplayIcon" "$INSTDIR\Caiji.exe"
 WriteRegStr HKCU "${APPKEY}" "DisplayVersion" "${VERSION}"
 WriteRegStr HKCU "${APPKEY}" "Publisher" "sreio"
 WriteRegStr HKCU "${APPKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
SectionEnd

Section "Uninstall"
 SetShellVarContext current
 Delete "$SMPROGRAMS\彩记.lnk"
 Delete "$INSTDIR\Caiji.exe"
 Delete "$INSTDIR\Uninstall.exe"
 RMDir "$INSTDIR"
 DeleteRegKey HKCU "${APPKEY}"
SectionEnd
