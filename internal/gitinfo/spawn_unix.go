//go:build !windows

package gitinfo

import "syscall"

// detached puts the refresher in its own session, out of the render's process group.
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
