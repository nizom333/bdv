//go:build windows

package agent

import "os"

// terminate — на Windows сигналов нет: процесс завершается.
func terminate(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}
