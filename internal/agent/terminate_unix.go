//go:build !windows

package agent

import "syscall"

// terminate — SIGTERM процессу pid: Claude Code сохраняет переписку и выходит.
func terminate(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }

// alive — сигнал 0 доходит до процесса: он есть (EPERM — есть, но чужой).
func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
