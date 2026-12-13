//go:build !linux

package warm

import "syscall"

// serverProcAttr puts a server in a process group of its own, so cleanup
// reaches anything it spawns. Only Linux can also signal it when the
// supervisor dies.
func serverProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}
