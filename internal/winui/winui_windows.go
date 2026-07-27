//go:build windows

package winui

import (
	"os/exec"
	"syscall"
	"unsafe"
)

const createNoWindow = 0x08000000

var messageBox = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")

func MessageBox(owner uintptr, text, title string, flags uintptr) int {
	textPtr, _ := syscall.UTF16PtrFromString(text)
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	result, _, _ := messageBox.Call(
		owner,
		uintptr(unsafe.Pointer(textPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		flags,
	)
	return int(result)
}

func HideWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
