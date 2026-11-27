//go:build !windows

package gitutil

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}
