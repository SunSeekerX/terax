package base

import (
	"context"
	"flag"
	"fmt"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

var workerRegistryTestAddress = flag.String("worker-registry-test-address", "", "isolated Redis address for worker registry tests")

func TestWorkerRegistryCleanupAfterRapidRestart(t *testing.T) {
	if *workerRegistryTestAddress == "" {
		t.Skip("isolated Redis address required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := redis.NewClient(&redis.Options{Addr: *workerRegistryTestAddress, Protocol: 2})
	defer client.Close()
	service := &MonitorService{Redis: client, workerID: "fixture-self"}
	other := Workers + ":fixture-other-project"
	keys := []string{Workers, other, WorkerHeartbeat("fixture-live"), WorkerHeartbeat("fixture-recent")}
	p := client.Pipeline()
	p.HSet(ctx, Workers, "fixture-self", "self", "fixture-live", "live", "fixture-recent", "recent")
	p.HSet(ctx, other, "peer", "keep")
	p.Set(ctx, WorkerHeartbeat("fixture-live"), "1", time.Hour)
	p.Set(ctx, WorkerHeartbeat("fixture-recent"), "1", time.Hour)
	for index := 0; index < 600; index++ {
		id := fmt.Sprintf("fixture-dead-%d", index)
		p.HSet(ctx, Workers, id, "{}")
		for _, kind := range []string{"trends", "process", "slots"} {
			key := WorkerSnapshot(id, kind)
			keys = append(keys, key)
			p.Set(ctx, key, "old", 0)
		}
	}
	if _, err := p.Exec(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Del(context.Background(), keys...)
	now := time.Now()
	for page := 0; page < 100; page++ {
		service.cleanupWorkerRegistry(now)
		if service.workerCleanupCursor == "0" {
			break
		}
		if page == 99 {
			t.Fatal("worker registry scan did not finish")
		}
	}
	if got := client.HLen(ctx, Workers).Val(); got != 3 {
		t.Fatalf("registry has %d entries, want self + live + unexpired old worker", got)
	}
	if got := client.Exists(ctx, WorkerSnapshot("fixture-dead-0", "trends"), WorkerSnapshot("fixture-dead-0", "process"), WorkerSnapshot("fixture-dead-0", "slots")).Val(); got != 0 {
		t.Fatal("dead worker snapshots retained")
	}
	if client.HGet(ctx, other, "peer").Val() != "keep" {
		t.Fatal("another registry changed")
	}
	if err := client.Del(ctx, WorkerHeartbeat("fixture-recent")).Err(); err != nil {
		t.Fatal(err)
	}
	service.cleanupWorkerRegistry(now.Add(time.Minute))
	if !client.HExists(ctx, Workers, "fixture-recent").Val() {
		t.Fatal("cleanup ran before scheduled maintenance")
	}
	service.cleanupWorkerRegistry(now.Add(3 * time.Minute))
	if client.HExists(ctx, Workers, "fixture-recent").Val() {
		t.Fatal("expired restart heartbeat was never rechecked")
	}
	if !client.HExists(ctx, Workers, "fixture-live").Val() || !client.HExists(ctx, Workers, "fixture-self").Val() {
		t.Fatal("live or current worker removed")
	}
}
