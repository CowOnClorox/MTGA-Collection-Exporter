//go:build !windows

package core

import "syscall"

func hiddenSysProcAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{} }
