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

// alive — на Windows FindProcess открывает процесс и не находит вышедший.
func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	_ = p.Release()
	return true
}
