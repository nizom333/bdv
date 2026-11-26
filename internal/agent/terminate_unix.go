//go:build !windows

package agent

import "syscall"

// terminate — SIGTERM процессу pid: Claude Code сохраняет переписку и выходит.
func terminate(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }
