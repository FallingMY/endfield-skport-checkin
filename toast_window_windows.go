//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

var (
	toastDwmapi                = syscall.NewLazyDLL("dwmapi.dll")
	toastUser32                = syscall.NewLazyDLL("user32.dll")
	procDwmSetWindowAttribute  = toastDwmapi.NewProc("DwmSetWindowAttribute")
	procGetWindowLongPtrW      = toastUser32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW      = toastUser32.NewProc("SetWindowLongPtrW")
	procSetWindowPos           = toastUser32.NewProc("SetWindowPos")
)

const (
	dwmwaNCRenderingPolicy      = 2
	dwmncrpDisabled             = 1
	dwmwaWindowCornerPreference = 33
	dwmwcpDoNotRound            = 1
	dwmwaBorderColor            = 34
	dwmwaColorNone              = 0xFFFFFFFE

	gwlExStyleIndex = ^uintptr(19) // -20 (GWL_EXSTYLE)
	wsExToolWindow  = 0x00000080
	wsExAppWindow   = 0x00040000

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
)

// configureToastWindowPlatform strips Windows 11 DWM outer borders, rounded
// corner shadows, and Alt+Tab visibility from the transparent toast canvas.
func configureToastWindowPlatform(win *mygo.Window) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}

		ncPolicy := int32(dwmncrpDisabled)
		_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaNCRenderingPolicy, uintptr(unsafe.Pointer(&ncPolicy)), 4)

		cornerPref := int32(dwmwcpDoNotRound)
		_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&cornerPref)), 4)

		borderColor := uint32(dwmwaColorNone)
		_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&borderColor)), 4)

		if ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyleIndex); ex != 0 {
			nextEx := (ex | wsExToolWindow) &^ wsExAppWindow
			_, _, _ = procSetWindowLongPtrW.Call(hwnd, gwlExStyleIndex, nextEx)
		}

		_, _, _ = procSetWindowPos.Call(
			hwnd, 0, 0, 0, 0, 0,
			swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged,
		)
	})
}
