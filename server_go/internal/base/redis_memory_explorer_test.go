package base

import (
	"context"
	"encoding/base64"
	"flag"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"terax_server/pkg/apperr"
)

var redisMemoryTestAddress = flag.String("redis-memory-test-address", "", "isolated Redis address for memory explorer integration")

func TestRedisExplorerIsolatedRedis(t *testing.T) {
	if *redisMemoryTestAddress == "" {
		t.Skip("pass -redis-memory-test-address to use an isolated Redis")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: *redisMemoryTestAddress})
	t.Cleanup(func() { _ = client.Close() })
	service := NewRedisMemoryExplorer(client)
	prefix := fmt.Sprintf("terax:memory_explorer_test:%d:", time.Now().UnixNano())
	keys := []string{prefix + "[literal]*?:one", prefix + "other:one", prefix + "hash", prefix + "list", prefix + "binary:\xff\x00"}
	t.Cleanup(func() { _ = client.Unlink(context.Background(), keys...).Err() })
	pipeline := client.Pipeline()
	pipeline.Set(ctx, keys[0], "a", 0)
	pipeline.Set(ctx, keys[1], "bb", time.Hour)
	pipeline.HSet(ctx, keys[2], "field", strings.Repeat("x", 4096))
	pipeline.RPush(ctx, keys[3], "one", "two", "three")
	pipeline.Set(ctx, keys[4], "binary", 0)
	for index := 0; index < 250; index++ {
		key := fmt.Sprintf("%sbulk:%d", prefix, index)
		keys = append(keys, key)
		pipeline.Set(ctx, key, "value", 0)
	}
	if _, err := pipeline.Exec(ctx); err != nil {
		t.Fatal(err)
	}
	collect := func(scanPrefix string) map[string]redisMemoryEntry {
		t.Helper()
		cursor := "0"
		entries := map[string]redisMemoryEntry{}
		for iteration := 0; iteration < 100; iteration++ {
			batch, err := service.scan(ctx, redisMemoryScanInput{Cursor: cursor, Prefix: scanPrefix})
			if err != nil {
				t.Fatal(err)
			}
			if batch.Entries == nil || batch.Skipped != 0 {
				t.Fatalf("invalid batch: %+v", batch)
			}
			for _, entry := range batch.Entries {
				entries[entry.ID] = entry
			}
			cursor = batch.Cursor
			if cursor == "0" {
				return entries
			}
		}
		t.Fatal("scan did not finish")
		return nil
	}
	all := collect(prefix)
	if len(all) != len(keys) {
		t.Fatalf("scanned %d keys, want %d", len(all), len(keys))
	}
	for _, key := range keys {
		entry := all[base64.StdEncoding.EncodeToString([]byte(key))]
		if entry.Bytes <= 0 || entry.Type == "none" {
			t.Fatalf("invalid memory measurement for %q: %+v", key, entry)
		}
	}
	if len(collect(prefix+"[literal]*?:")) != 1 {
		t.Fatal("literal prefix escaped incorrectly")
	}
	id := base64.StdEncoding.EncodeToString([]byte(keys[0]))
	if all[id].TTL != -1 {
		t.Fatalf("persistent TTL became %d", all[id].TTL)
	}
	binaryID := base64.StdEncoding.EncodeToString([]byte(keys[4]))
	if !all[binaryID].Binary {
		t.Fatal("binary key was not identified")
	}
	seconds := int64(3600)
	result, err := service.mutate(ctx, redisMemoryMutationInput{IDs: []*string{&id, &id}, Seconds: &seconds}, true)
	if err != nil || result["changed"] != 1 {
		t.Fatalf("TTL mutation failed: %+v %v", result, err)
	}
	entry := result["entries"].([]redisMemoryEntry)[0]
	if entry.TTL < 3595 || entry.TTL > 3600 {
		t.Fatalf("TTL units incorrect: %d", entry.TTL)
	}
	seconds = -1
	result, err = service.mutate(ctx, redisMemoryMutationInput{IDs: []*string{&id}, Seconds: &seconds}, true)
	if err != nil || result["entries"].([]redisMemoryEntry)[0].TTL != -1 {
		t.Fatalf("persist failed: %+v %v", result, err)
	}
	result, err = service.mutate(ctx, redisMemoryMutationInput{IDs: []*string{&id}}, false)
	if err != nil || result["changed"] != 1 || client.Exists(ctx, keys[0]).Val() != 0 {
		t.Fatalf("unlink failed: %+v %v", result, err)
	}
	remaining, err := service.entries(ctx, []string{keys[0]})
	if err != nil || len(remaining) != 0 || remaining == nil {
		t.Fatalf("missing key contract failed: %+v %v", remaining, err)
	}
	overview, err := service.overview(ctx)
	if err != nil || overview["usedMemory"] == nil || overview["db"] != 0 {
		t.Fatalf("overview failed: %+v %v", overview, err)
	}
}

func TestRedisExplorerRejectsWholeMutationBeforeWriting(t *testing.T) {
	service := &RedisMemoryExplorer{}
	allowed := base64.StdEncoding.EncodeToString([]byte("terax:relay:cache:test"))
	for _, protected := range []string{"terax:redis_migrate:active", "terax:db_migrate:active"} {
		id := base64.StdEncoding.EncodeToString([]byte(protected))
		for _, expire := range []bool{false, true} {
			seconds := int64(60)
			_, err := service.mutate(context.Background(), redisMemoryMutationInput{IDs: []*string{&allowed, &id}, Seconds: &seconds}, expire)
			if !apperr.IsBadRequest(err) {
				t.Fatalf("protected key %q should reject the entire batch: %v", protected, err)
			}
		}
	}
	// 无 Redis client:若前一个有效 ID 在后续校验之前执行写入,测试会直接 panic.
	_, err := service.mutate(context.Background(), redisMemoryMutationInput{IDs: []*string{&allowed, nil}}, false)
	if !apperr.IsBadRequest(err) {
		t.Fatalf("null ID must not be coerced into an empty key: %v", err)
	}
}

func TestRedisExplorerPreservesBinaryIdentity(t *testing.T) {
	for _, key := range []string{"", "terax:中文:[]*?\\", "binary:\xff\xfe\x00"} {
		id := base64.StdEncoding.EncodeToString([]byte(key))
		decoded, err := redisExplorerKey(id)
		if err != nil || decoded != key {
			t.Fatalf("identity roundtrip failed for %q: %q %v", key, decoded, err)
		}
	}
	for _, id := range []string{"YQ", "YQ==\n", "YR==", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 4097)))} {
		if _, err := redisExplorerKey(id); !apperr.IsBadRequest(err) {
			t.Fatalf("noncanonical or oversized identity was accepted: %q", id)
		}
	}
}

func TestRedisExplorerValidatesInputWithoutRedisIO(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := &RedisMemoryExplorerHandler{service: &RedisMemoryExplorer{}}
	router := gin.New()
	router.GET("/scan", handler.Scan)
	router.GET("/key", handler.Key)
	router.POST("/unlink", handler.Unlink)
	router.PUT("/expire", handler.Expire)
	for _, test := range []struct{ method, path, body string }{
		{"GET", "/scan?cursor=18446744073709551616", ""},
		{"GET", "/scan?cursor=01", ""},
		{"GET", "/scan?cursor=", ""},
		{"GET", "/scan?cursor=0&cursor=1", ""},
		{"GET", "/key", ""},
		{"POST", "/unlink", `{"ids":[null]}`},
		{"POST", "/unlink", `{"ids":[]}`},
		{"PUT", "/expire", `{"ids":["YQ=="],"seconds":0}`},
		{"PUT", "/expire", `{"ids":["YQ=="],"seconds":-2}`},
		{"PUT", "/expire", `{"ids":["YQ=="],"seconds":2147483648}`},
	} {
		request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != 400 {
			t.Fatalf("%s %s body=%s: status=%d response=%s", test.method, test.path, test.body, recorder.Code, recorder.Body.String())
		}
	}
}
