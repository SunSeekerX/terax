package redis

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

type registryScanHook struct{ scans atomic.Int64 }

func (*registryScanHook) DialHook(next redisclient.DialHook) redisclient.DialHook { return next }
func (hook *registryScanHook) ProcessHook(next redisclient.ProcessHook) redisclient.ProcessHook {
	return func(ctx context.Context, cmd redisclient.Cmder) error {
		if cmd.Name() == "scan" {
			hook.scans.Add(1)
		}
		return next(ctx, cmd)
	}
}
func (*registryScanHook) ProcessPipelineHook(next redisclient.ProcessPipelineHook) redisclient.ProcessPipelineHook {
	return next
}

func TestRuntimeKeyRegistryBootstrapExpiryAndCapacity(t *testing.T) {
	addr, runID := os.Getenv("TERAX_RELEASE_TEST_REDIS_ADDR"), os.Getenv("TERAX_RELEASE_TEST_REDIS_RUN_ID")
	if addr == "" || runID == "" {
		t.Skip("requires isolated local Redis")
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		t.Fatal("requires loopback Redis")
	}
	client := redisclient.NewClient(&redisclient.Options{Addr: addr})
	t.Cleanup(func() { client.Close() })
	ctx := context.Background()
	info, err := client.Info(ctx, "server").Result()
	if err != nil || !strings.Contains(info, "run_id:"+runID+"\r\n") {
		t.Fatal("unexpected Redis instance", err)
	}
	prefix := fmt.Sprintf("terax:registry_test:%d:", time.Now().UnixNano())
	keys := []string{prefix + "index", prefix + "hash:legacy", prefix + "hash:fresh", prefix + "hash:extra", prefix + "hash:wrong_type"}
	t.Cleanup(func() { client.Del(ctx, keys...) })
	client.HSet(ctx, keys[1], "value", "legacy")
	client.PExpire(ctx, keys[1], time.Minute)
	client.Set(ctx, keys[4], "not a Hash", 0)
	registry := KeyRegistry{Key: keys[0], Pattern: prefix + "hash:*", Capacity: 2}
	hook := &registryScanHook{}
	client.AddHook(hook)
	listed, err := registry.Keys(ctx, client)
	if err != nil || len(listed) != 1 || listed[0] != keys[1] {
		t.Fatalf("legacy bootstrap: %v %v", listed, err)
	}
	scans := hook.scans.Load()
	if err := registry.WriteHash(ctx, client, keys[2], map[string]interface{}{"decimal": "0.000001"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	listed, err = registry.Keys(ctx, client)
	if err != nil || len(listed) != 2 || hook.scans.Load() != scans {
		t.Fatalf("steady read scanned database: %v %v", listed, err)
	}
	if err := registry.WriteHash(ctx, client, keys[3], map[string]interface{}{"value": "extra"}, time.Minute); err == nil {
		t.Fatal("capacity did not reject a new member")
	}
	if client.Exists(ctx, keys[3]).Val() != 0 {
		t.Fatal("capacity failure wrote an undiscoverable payload")
	}
	// An expired index member frees capacity; a fresh rewrite must survive later pruning.
	client.Del(ctx, keys[1])
	client.ZAdd(ctx, keys[0], redisclient.Z{Score: 1, Member: keys[1]})
	if err := registry.WriteHash(ctx, client, keys[3], map[string]interface{}{"value": "extra"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := registry.WriteHash(ctx, client, keys[2], map[string]interface{}{"decimal": "0.000002"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	listed, err = registry.Keys(ctx, client)
	if err != nil || len(listed) != 2 {
		t.Fatalf("expiry pruned fresh payload: %v %v", listed, err)
	}
	if err := registry.DeleteHash(ctx, client, keys[2]); err != nil {
		t.Fatal(err)
	}
	if client.Exists(ctx, keys[2]).Val() != 0 || client.ZScore(ctx, keys[0], keys[2]).Err() != redisclient.Nil {
		t.Fatal("payload and registry delete were not paired")
	}
}
