//go:build windows

package core

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var moveFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")
var atomicReplaceMu sync.Mutex

func atomicReplace(src, dst string) error {
	const (
		errorSharingViolation syscall.Errno = 32
		errorLockViolation    syscall.Errno = 33
	)
	s, err := syscall.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	d, err := syscall.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	atomicReplaceMu.Lock()
	defer atomicReplaceMu.Unlock()
	for attempt := 0; attempt < 8; attempt++ {
		r, _, callErr := moveFileEx.Call(uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(d)), 0x1|0x8)
		if r != 0 {
			return nil
		}
		errno, retry := callErr.(syscall.Errno)
		if !retry || (errno != syscall.ERROR_ACCESS_DENIED && errno != errorSharingViolation && errno != errorLockViolation) {
			return fmt.Errorf("atomic replace failed: %v", callErr)
		}
		time.Sleep(time.Duration(attempt+1) * 5 * time.Millisecond)
	}
	return fmt.Errorf("atomic replace failed: destination remained locked")
}
