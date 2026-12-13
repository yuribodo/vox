package warm

import "syscall"

// serverProcAttr puts a server in a process group of its own, so cleanup
// reaches anything it spawns, and Pdeathsig stops it if the supervisor dies
// without cleaning up.
func serverProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
}
