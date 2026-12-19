//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

func modalDialog(title, msg string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	messageBox := user32.NewProc("MessageBoxW")
	utf16Msg, _ := syscall.UTF16PtrFromString(msg)
	utf16Title, _ := syscall.UTF16PtrFromString(title)
	messageBox.Call(0, uintptr(unsafe.Pointer(utf16Msg)), uintptr(unsafe.Pointer(utf16Title)), 0x10|0x40000)
}

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	Flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
}

// utf16Multi builds a double-NUL terminated UTF16 string from segments.
func utf16Multi(segments ...string) *uint16 {
	var buf []uint16
	for _, s := range segments {
		buf = append(buf, syscall.StringToUTF16(s)...)
		buf = append(buf, 0)
	}
	buf = append(buf, 0)
	// Leak the slice so the pointer stays valid.
	out := make([]uint16, len(buf))
	copy(out, buf)
	return &out[0]
}

func openFileDialog() (string, error) {
	comdlg32 := syscall.NewLazyDLL("comdlg32.dll")
	getOpenFileName := comdlg32.NewProc("GetOpenFileNameW")

	filter := utf16Multi("热成像图片", "*.jpg;*.jpeg;*.JPG;*.png", "所有文件", "*.*")
	title, _ := syscall.UTF16PtrFromString("选择热成像图片")
	defExt, _ := syscall.UTF16PtrFromString("jpg")

	buf := make([]uint16, 1024)

	ofn := openFileNameW{
		lStructSize:  uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFilter:  filter,
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     1024,
		lpstrTitle:   title,
		lpstrDefExt:  defExt,
		Flags:        0x00001000 | 0x00000800 | 0x00000004,
	}

	ret, _, _ := getOpenFileName.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		return "", nil
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(buf[:n]), nil
}
