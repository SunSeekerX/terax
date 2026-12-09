//go:build !windows

package utils

import "syscall"

// ProcessAlive 检查指定 PID 进程是否存活(发 0 信号; EPERM 表示进程存在但无权发信号,仍视为存活)
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
