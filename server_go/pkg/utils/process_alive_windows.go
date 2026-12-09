//go:build windows

package utils

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ProcessAlive 检查指定 PID 进程是否存活(Windows 通过 tasklist 按 PID 过滤探测)
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH").CombinedOutput()
	if err != nil {
		return false
	}
	s := strings.ToLower(string(out))
	if strings.Contains(s, "no tasks") || strings.Contains(s, "没有运行的任务") {
		return false
	}
	return strings.Contains(s, strconv.Itoa(pid))
}
