package base

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"terax_server/pkg/utils"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestCollectRedisMemoryRefreshesExistingSnapshot(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	var mu sync.Mutex
	snapshots := []string{`{"snapshotAt":"2026-09-20T18:30:00Z","usedMemory":2067408768}`}
	failWrite := false
	lastRound := ""
	bulk := func(value string) string { return fmt.Sprintf("$%d\r\n%s\r\n", len(value), value) }
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			count, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
			args := make([]string, count)
			for i := range args {
				line, err = reader.ReadString('\n')
				if err != nil {
					return
				}
				size, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
				value := make([]byte, size+2)
				if _, err = io.ReadFull(reader, value); err != nil {
					return
				}
				args[i] = string(value[:size])
			}
			response := "+OK\r\n"
			mu.Lock()
			switch args[0] {
			case "info":
				response = bulk("used_memory:1024\r\nused_memory_human:1K\r\n")
			case "dbsize":
				response = ":1000\r\n"
			case "scan":
				response = "*2\r\n" + bulk("0") + "*200\r\n"
				for i := range 200 {
					response += bulk(fmt.Sprintf("terax:fixture:%03d", i))
				}
			case "memory":
				response = ":100\r\n"
			case "type":
				response = "+string\r\n"
			case "ttl":
				response = ":-1\r\n"
			case "lindex":
				response = bulk(snapshots[0])
			case "get":
				if lastRound == "" {
					response = "$-1\r\n"
				} else {
					response = bulk(lastRound)
				}
			case "eval":
				if failWrite {
					response = "-ERR fixture write failed\r\n"
				} else if args[5] != "" && lastRound >= args[5] {
					response = ":0\r\n"
				} else {
					snapshots = append([]string{args[6]}, snapshots...)
					if args[5] != "" {
						lastRound = args[5]
					}
					response = ":1\r\n"
				}
			default:
				response = "-ERR unexpected fixture command\r\n"
			}
			mu.Unlock()
			if _, err = io.WriteString(conn, response); err != nil {
				return
			}
		}
	}()
	client := redis.NewClient(&redis.Options{Addr: listener.Addr().String(), MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	service := &MonitorService{Redis: client}
	scheduledAt := time.Date(2026, 11, 13, 17, 30, 0, 0, time.UTC)
	for range 2 {
		if err := service.CollectRedisMemorySnapshot(scheduledAt); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		raw := snapshots[0]
		mu.Unlock()
		var snapshot RedisMemorySnapshot
		if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
			t.Fatal(err)
		}
		if snapshot.UsedMemory != 1024 || snapshot.SampledKeys != 200 || len(snapshot.TopKeys) != 30 || snapshot.TopKeys[0].TTL != -1 {
			t.Fatalf("incorrect refreshed snapshot: %+v", snapshot)
		}
	}
	mu.Lock()
	count := len(snapshots)
	failWrite = true
	mu.Unlock()
	if count != 2 {
		t.Fatalf("same round must persist once: %d", count)
	}
	if err := service.CollectRedisMemorySnapshot(scheduledAt.Add(time.Hour)); err == nil {
		t.Fatal("snapshot write failure must reach the scheduled task")
	}
	mu.Lock()
	failWrite = false
	mu.Unlock()
	for _, at := range []time.Time{scheduledAt.Add(time.Hour), {}} {
		if err := service.CollectRedisMemorySnapshot(at); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(snapshots) != 4 {
		t.Fatalf("failed round retry and manual collection must both persist: %d", len(snapshots))
	}
}

func TestRedisMemorySnapshotRound(t *testing.T) {
	previous := utils.BizLoc
	t.Cleanup(func() { utils.BizLoc = previous })
	utils.BizLoc = time.FixedZone("test", 8*3600)
	at := time.Date(2026, 11, 13, 17, 30, 0, 0, time.UTC)
	want := strconv.FormatInt(at.UnixMilli(), 10)
	for _, delayed := range []time.Time{at, at.Add(50 * time.Minute)} {
		if got := redisMemorySnapshotRound(delayed); got != want {
			t.Fatalf("round=%s want=%s", got, want)
		}
	}
	if got := redisMemorySnapshotRound(at.Add(-time.Second)); got != strconv.FormatInt(at.Add(-time.Hour).UnixMilli(), 10) {
		t.Fatal(got)
	}
	if redisMemorySnapshotRound(time.Time{}) != "" {
		t.Fatal("manual trigger must not claim an automatic round")
	}
}
