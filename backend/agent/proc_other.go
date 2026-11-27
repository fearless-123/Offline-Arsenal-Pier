//go:build !windows

package agent

import "syscall"

func hiddenWindow() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{}
}
