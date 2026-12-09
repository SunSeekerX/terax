package base

import (
	"context"
	"time"
)

// One bounded HSCAN page per pass; heartbeat verification and deletion are atomic.
const workerRegistryCleanupLua = `
local page = redis.call('HSCAN', KEYS[1], ARGV[1], 'COUNT', 128)
for i = 1, #page[2], 2 do
  local worker = page[2][i]
  local prefix = ARGV[3] .. worker
  if worker ~= ARGV[2] and redis.call('EXISTS', prefix .. ':heartbeat') == 0 then
    redis.call('HDEL', KEYS[1], worker)
    redis.call('DEL', prefix .. ':snapshot:trends', prefix .. ':snapshot:process', prefix .. ':snapshot:slots')
  end
end
return page[1]
`

func (s *MonitorService) cleanupWorkerRegistry(now time.Time) {
	if now.Before(s.workerCleanupAt) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cursor := s.workerCleanupCursor
	if cursor == "" {
		cursor = "0"
	}
	next, err := s.Redis.Eval(ctx, workerRegistryCleanupLua, []string{Workers}, cursor, s.workerID, WorkerPrefix).Text()
	if err != nil {
		monLog.Warnw("清理离线 worker 注册信息失败", "error", err)
		s.workerCleanupAt = now.Add(10 * time.Second)
		return
	}
	s.workerCleanupCursor = next
	if next == "0" {
		s.workerCleanupAt = now.Add(2 * time.Minute)
	} else {
		s.workerCleanupAt = now
	}
}
