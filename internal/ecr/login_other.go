//go:build !windows

package ecr

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}
