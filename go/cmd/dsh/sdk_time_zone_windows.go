package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var sdkDefaultICUTimeZone = windows.NewLazySystemDLL("icu.dll").NewProc("ucal_getDefaultTimeZone")

func sdkHostTimeZone() string {
	if sdkDefaultICUTimeZone.Find() != nil {
		return ""
	}
	var name [128]uint16
	var status int32
	length, _, _ := sdkDefaultICUTimeZone.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)), uintptr(unsafe.Pointer(&status)))
	if status > 0 || length == 0 || length > uintptr(len(name)) {
		return ""
	}
	return windows.UTF16ToString(name[:length])
}
