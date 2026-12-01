//go:build windows

package skport

import (
	"encoding/binary"
	"net/http"
	"net/url"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	proxyAdvapi32       = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW   = proxyAdvapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueEx = proxyAdvapi32.NewProc("RegQueryValueExW")
	procRegCloseKey     = proxyAdvapi32.NewProc("RegCloseKey")
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyQueryValue   = 0x0001
	regSZ           = 1
	regExpandSZ     = 2
	regDword        = 4
)

// resolveOSProxy reads the live Windows system proxy configuration from
// HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings (zero CGO).
func resolveOSProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}

	subKey, err := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Internet Settings`)
	if err != nil {
		return nil, nil
	}

	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subKey)),
		0,
		keyQueryValue,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if r != 0 {
		return nil, nil
	}
	defer procRegCloseKey.Call(hKey)

	if enabled, ok := queryRegDWORD(hKey, "ProxyEnable"); !ok || enabled == 0 {
		return nil, nil
	}

	override, _ := queryRegString(hKey, "ProxyOverride")
	if ShouldBypassHost(req.URL.Hostname(), override) {
		return nil, nil
	}

	server, ok := queryRegString(hKey, "ProxyServer")
	if !ok || server == "" {
		return nil, nil
	}
	return ParseWindowsProxyServer(server, req.URL.Scheme), nil
}

func queryRegDWORD(hKey uintptr, name string) (uint32, bool) {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, false
	}
	var valType uint32
	var buf [4]byte
	size := uint32(len(buf))
	r, _, _ := procRegQueryValueEx.Call(
		hKey,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&valType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 || valType != regDword || size < 4 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(buf[:]), true
}

func queryRegString(hKey uintptr, name string) (string, bool) {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", false
	}
	var valType uint32
	var size uint32
	r, _, _ := procRegQueryValueEx.Call(
		hKey,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&valType)),
		0,
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 || size == 0 || (valType != regSZ && valType != regExpandSZ) {
		return "", false
	}
	buf := make([]byte, size)
	r, _, _ = procRegQueryValueEx.Call(
		hKey,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&valType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 || size < 2 {
		return "", false
	}
	u16 := make([]uint16, size/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(buf[i*2 : i*2+2])
	}
	for len(u16) > 0 && u16[len(u16)-1] == 0 {
		u16 = u16[:len(u16)-1]
	}
	return string(utf16.Decode(u16)), true
}
