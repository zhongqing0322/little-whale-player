package main

import (
	"golang.org/x/sys/windows"
)

func reportStartupError(err error) {
	message, _ := windows.UTF16PtrFromString("Whale 无法启动\n\n" + err.Error() + "\n\n本次启动已停止，没有创建空白曲库。可查看安装目录里的 Whale-startup.log 排查原因。")
	title, _ := windows.UTF16PtrFromString("Whale 启动失败")
	windows.MessageBox(0, message, title, windows.MB_OK|windows.MB_ICONERROR)
}
