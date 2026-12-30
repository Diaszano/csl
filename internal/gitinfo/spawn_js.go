package gitinfo

import "syscall"

// detached is a no-op in the browser, which only renders previews and never spawns.
func detached() *syscall.SysProcAttr { return nil }
