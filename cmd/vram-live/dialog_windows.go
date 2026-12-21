//go:build windows && amd64

package main

import (
	"strings"
	"syscall"
	"unsafe"
)

var prefMessage = trayUser.NewProc("MessageBoxW")

func prefDialog(title, text string, flags uintptr) uintptr {
	caption, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(title, "\x00", " "))
	body, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(text, "\x00", " "))
	result, _, _ := prefMessage.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(caption)), flags)
	return result
}

func showV3(title, text string) {
	prefDialog(title, text, 0x40)
}
