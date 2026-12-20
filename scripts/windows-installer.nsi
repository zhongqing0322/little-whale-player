; Inputs are supplied by package-windows.py. This installer never opens user profiles.
Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma
Name "Whale ${VERSION}"
VIProductVersion "${VERSION}.0.0"
VIAddVersionKey /LANG=2052 "ProductName" "Whale"
VIAddVersionKey /LANG=2052 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=2052 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=2052 "FileDescription" "Whale 安装程序"
VIAddVersionKey /LANG=2052 "LegalCopyright" "Whale contributors; see bundled licenses"
OutFile "${SETUP_OUTPUT}"
InstallDir "${DEFAULT_INSTALL_DIR}"
!define APP_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\local.deepseek.whale.native212"
InstallDirRegKey HKCU "${APP_KEY}" "InstallLocation"
!define MUI_ICON "${INSTALLER_ICON}"
!define MUI_UNICON "${INSTALLER_ICON}"
!include "MUI2.nsh"
!include "LogicLib.nsh"
!define MUI_DIRECTORYPAGE_TEXT_TOP "安装器优先沿用原安装位置；覆盖程序，保留已有歌曲、歌单、账号和听歌统计，不切换或合并资料。请先从托盘菜单退出 Whale，保存当前听歌统计。"
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE CheckInstall
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "启动 Whale"
!define MUI_FINISHPAGE_RUN_FUNCTION StartWhale
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
Var PreviousDir
Var PowerShell

Function .onInit
  SetShellVarContext current
  ReadRegStr $PreviousDir HKCU "${APP_KEY}" "InstallLocation"
  ; InstallDirRegKey keeps the registered location; NSIS /D= can override it.
FunctionEnd

!macro CheckFunction PREFIX
Function ${PREFIX}CheckInstall
  InitPluginsDir
  File /oname=$PLUGINSDIR\whale-install-check.ps1 "${CHECK_SCRIPT}"
  StrCpy $PowerShell "$WINDIR\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $PowerShell +2
  StrCpy $PowerShell "$SYSDIR\WindowsPowerShell\v1.0\powershell.exe"
  System::Call 'Kernel32::SetEnvironmentVariable(t "WHALE_INSTALL_DIR", t "$INSTDIR")'
  System::Call 'Kernel32::SetEnvironmentVariable(t "WHALE_OLD_INSTALL_DIR", t "$PreviousDir")'
  retry:
  nsExec::ExecToStack /TIMEOUT=15000 '"$PowerShell" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$PLUGINSDIR\whale-install-check.ps1"'
  Pop $0
  Pop $1
  ${If} $0 == 0
    Return
  ${EndIf}
  ${If} $0 == 2
    IfSilent failed
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$1" IDRETRY retry
  ${Else}
    IfSilent failed
    MessageBox MB_OK|MB_ICONSTOP "无法继续安装或卸载：$1（检查结果：$0）"
  ${EndIf}
  failed:
  SetErrorLevel 2
  Quit
FunctionEnd
!macroend
!insertmacro CheckFunction ""
!insertmacro CheckFunction "un."

Function StartWhale
  SetOutPath "$INSTDIR"
  Exec '"$INSTDIR\Whale.exe" --show'
FunctionEnd

Function DeleteShortcut
  Exch $0
  Push $1
  StrCpy $1 50
  retry:
  ClearErrors
  Delete $0
  IfErrors 0 done
  IntOp $1 $1 - 1
  IntCmp $1 0 failed
  Sleep 100
  Goto retry
  failed:
  MessageBox MB_OK|MB_ICONSTOP "快捷方式暂时无法更新：$0。请关闭占用它的程序后重新安装。" /SD IDOK
  SetErrorLevel 4
  Quit
  done:
  Pop $1
  Pop $0
FunctionEnd

Section "Whale"
  Call CheckInstall
  SetOutPath "$INSTDIR"
  SetOverwrite on
  ClearErrors
  File /r "${PAYLOAD_DIR}\*"
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONSTOP "程序文件写入失败。请确认安装目录可写，退出 Whale 后重试。" /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
  ClearErrors
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONSTOP "无法写入卸载程序，请确认安装目录可写后重试。" /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
  ; Delete first so Explorer cannot track an old executable's file identity.
  Push "$DESKTOP\Whale.lnk"
  Call DeleteShortcut
  Push "$SMPROGRAMS\Whale.lnk"
  Call DeleteShortcut
  Push "$INSTDIR\Whale.lnk"
  Call DeleteShortcut
  ClearErrors
  CreateShortCut "$DESKTOP\Whale.lnk" "$INSTDIR\Whale.exe" "--show" "$INSTDIR\Whale.exe" 0 SW_SHOWNORMAL
  CreateShortCut "$SMPROGRAMS\Whale.lnk" "$INSTDIR\Whale.exe" "--show" "$INSTDIR\Whale.exe" 0 SW_SHOWNORMAL
  CreateShortCut "$INSTDIR\Whale.lnk" "$INSTDIR\Whale.exe" "--show" "$INSTDIR\Whale.exe" 0 SW_SHOWNORMAL
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONSTOP "快捷方式创建失败，请确认桌面和开始菜单可写后重新安装。" /SD IDOK
    SetErrorLevel 4
    Quit
  ${EndIf}
  WriteRegStr HKCU "${APP_KEY}" "DisplayName" "Whale"
  WriteRegStr HKCU "${APP_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${APP_KEY}" "DisplayIcon" "$INSTDIR\Whale.exe,0"
  WriteRegStr HKCU "${APP_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${APP_KEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  WriteRegStr HKCU "${APP_KEY}" "QuietUninstallString" '$\"$INSTDIR\Uninstall.exe$\" /S'
  WriteRegDWORD HKCU "${APP_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${APP_KEY}" "NoRepair" 1
  !include "${ASSOCIATIONS_INSTALL}"
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONSTOP "Windows 应用登记失败，请重新安装。" /SD IDOK
    SetErrorLevel 5
    Quit
  ${EndIf}
SectionEnd

Function un.onInit
  SetShellVarContext current
  ReadRegStr $PreviousDir HKCU "${APP_KEY}" "InstallLocation"
FunctionEnd

Section "Uninstall"
  Call un.CheckInstall
  ; Only unregister this copy if it is still the registered one.
  ${If} $PreviousDir == $INSTDIR
    Delete "$DESKTOP\Whale.lnk"
    Delete "$SMPROGRAMS\Whale.lnk"
    DeleteRegKey HKCU "${APP_KEY}"
    !include "${ASSOCIATIONS_UNINSTALL}"
  ${EndIf}
  !include "${PAYLOAD_DELETE}"
  Delete "$INSTDIR\Whale.lnk"
  Delete "$INSTDIR\Uninstall.exe"
  ; Non-recursive: preserve any files the user added and all profile data.
  RMDir "$INSTDIR\fonts"
  RMDir "$INSTDIR"
SectionEnd
