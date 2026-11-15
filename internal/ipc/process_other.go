//go:build !windows

package ipc

import "os/exec"

func hide(c *exec.Cmd) {}
