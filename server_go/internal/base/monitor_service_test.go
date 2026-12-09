package base

import (
	"database/sql"
	"testing"
	"time"
)

func TestMysqlPoolMetricsSeparatesCumulativeWaits(t *testing.T) {
	metrics := mysqlPoolMetrics(sql.DBStats{OpenConnections: 10, Idle: 9, MaxOpenConnections: 50, WaitCount: 17, WaitDuration: 2500 * time.Millisecond})
	if metrics["queued"] != -1 || metrics["waitCount"] != 17 || metrics["waitDurationMs"] != 2500 || metrics["total"]-metrics["free"] != 1 {
		t.Fatalf("cumulative waits became a current queue: %+v", metrics)
	}
}

func TestGetCpuInfoUsesCachedHostSnapshot(t *testing.T) {
	want := CpuInfo{
		Brand:         "cached",
		CpuNum:        8,
		PhysicalCores: 8,
		Used:          "12.34",
		Sys:           "5.67",
		Free:          "81.99",
		Scope:         scopeHost,
	}
	service := &MonitorService{hostCPU: want, hostCPUAt: time.Now()}
	start := time.Now()
	got := service.getCpuInfo()
	if elapsed := time.Since(start); elapsed >= 100*time.Millisecond {
		t.Fatalf("cached CPU read took %s", elapsed)
	}
	if got != want {
		t.Fatalf("cached CPU mismatch: got %+v want %+v", got, want)
	}
}
