//go:build windows

package agent

import "syscall"

const createNoWindow = 0x08000000

func hiddenWindow() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
