-- TeraX ClickHouse 完整基线（生产级观测与分析基础设施表结构）
CREATE DATABASE IF NOT EXISTS `__CH_DB__`;

-- 1. 全局 API 访问与安全审计明细（完整 28 列 + 跳数索引）
CREATE TABLE IF NOT EXISTS `__CH_DB__`.`biz_api_access_log`
(
    `event_time` DateTime64(3, 'UTC'),
    `event_id` String,
    `runtime` LowCardinality(String),
    `worker_id` LowCardinality(String),
    `method` LowCardinality(String),
    `path` String CODEC(ZSTD(3)),
    `route` String CODEC(ZSTD(3)),
    `query` String CODEC(ZSTD(3)),
    `status_code` UInt16,
    `duration_ms` UInt32,
    `threshold_ms` UInt32,
    `is_slow` UInt8,
    `exemption` String CODEC(ZSTD(3)),
    `aborted` UInt8,
    `client_ip` String,
    `user_agent` String CODEC(ZSTD(3)),
    `trace_id` String,
    `client_request_id` String,
    `admin_user_id` UInt64 DEFAULT 0,
    `admin_user_name` String DEFAULT '',
    `admin_session_id` String DEFAULT '',
    `admin_token_hash` String DEFAULT '',
    `admin_auth_state` LowCardinality(String) DEFAULT '',
    `peer_ip` String DEFAULT '',
    `request_host` String DEFAULT '',
    `business_code` Nullable(Int32) DEFAULT NULL,
    `response_bytes` Nullable(UInt64) DEFAULT NULL,
    `audit_detail` String DEFAULT ''
)
ENGINE = MergeTree
PARTITION BY toYYYYMMDD(event_time)
ORDER BY (event_time, event_id)
TTL toDateTime(event_time) + INTERVAL 30 DAY
SETTINGS index_granularity = 8192;

ALTER TABLE `__CH_DB__`.`biz_api_access_log`
    ADD INDEX IF NOT EXISTS idx_is_slow is_slow TYPE minmax GRANULARITY 4,
    ADD INDEX IF NOT EXISTS idx_duration_ms_minmax duration_ms TYPE minmax GRANULARITY 4;

-- 2. 前端控制台错误与后端异常观测日志（完整 24 列）
CREATE TABLE IF NOT EXISTS `__CH_DB__`.`biz_observability_error_log`
(
    `event_time` DateTime64(3),
    `source` LowCardinality(String) DEFAULT '',
    `app` LowCardinality(String) DEFAULT '',
    `runtime` LowCardinality(String) DEFAULT '',
    `error_type` LowCardinality(String) DEFAULT '',
    `fingerprint` String DEFAULT '',
    `message` String DEFAULT '' CODEC(ZSTD(3)),
    `stack` String DEFAULT '' CODEC(ZSTD(3)),
    `method` LowCardinality(String) DEFAULT '',
    `path` String DEFAULT '',
    `route` String DEFAULT '',
    `status_code` UInt16 DEFAULT 0,
    `duration_ms` UInt32 DEFAULT 0,
    `trace_id` String DEFAULT '',
    `client_request_id` String DEFAULT '',
    `release` String DEFAULT '',
    `session_id` String DEFAULT '',
    `user_agent` String DEFAULT '',
    `client_ip` String DEFAULT '',
    `metadata` String DEFAULT '' CODEC(ZSTD(3)),
    `event_id` String DEFAULT '',
    `occurred_at` DateTime64(3) DEFAULT event_time,
    `category` LowCardinality(String) DEFAULT '',
    `business_code` UInt32 DEFAULT 0
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(event_time)
ORDER BY (source, error_type, event_time)
TTL toDate(event_time) + INTERVAL 90 DAY
SETTINGS index_granularity = 8192;

-- 3. 前端性能可观测原始事件与小时级直方图（必须使用 ReplacingMergeTree 支持 FINAL 维护）
CREATE TABLE IF NOT EXISTS `__CH_DB__`.`mon_frontend_event`
(
    `occurred_at` DateTime64(3, 'UTC'),
    `updated_at` UInt64,
    `id` String,
    `project` LowCardinality(String),
    `app` LowCardinality(String),
    `environment` LowCardinality(String),
    `release` String,
    `session_id` String,
    `metric` LowCardinality(String),
    `value` Float64,
    `sample_class` LowCardinality(String),
    `sample_rate` Float64,
    `route` String,
    `action` String,
    `device` LowCardinality(String),
    `browser` LowCardinality(String),
    `page_size` UInt16,
    `status` UInt16,
    `request_id` String,
    `trace_id` String,
    `payload` String CODEC(ZSTD(3))
)
ENGINE = ReplacingMergeTree(updated_at)
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (project, app, environment, toDate(occurred_at), id)
TTL toDateTime(occurred_at) + INTERVAL 30 DAY;

ALTER TABLE `__CH_DB__`.`mon_frontend_event`
    ADD INDEX IF NOT EXISTS idx_occurred_at_minmax occurred_at TYPE minmax GRANULARITY 4;

CREATE TABLE IF NOT EXISTS `__CH_DB__`.`mon_frontend_hourly`
(
    `hour` DateTime('UTC'),
    `revision` UInt64,
    `project` LowCardinality(String),
    `app` LowCardinality(String),
    `environment` LowCardinality(String),
    `release` String,
    `route` String,
    `action` String,
    `metric` LowCardinality(String),
    `device` LowCardinality(String),
    `browser` LowCardinality(String),
    `page_size` UInt16,
    `count` UInt64,
    `error_count` UInt64,
    `maximum` Float64,
    `buckets` Array(UInt32),
    `counts` Array(UInt64)
)
ENGINE = ReplacingMergeTree(revision)
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, project, app, environment, route, metric, revision, release, action, device, browser, page_size)
TTL hour + INTERVAL 180 DAY;

CREATE TABLE IF NOT EXISTS `__CH_DB__`.`mon_frontend_hour_commit`
(
    `hour` DateTime('UTC'),
    `revision` UInt64
)
ENGINE = ReplacingMergeTree(revision)
PARTITION BY toYYYYMM(hour)
ORDER BY hour
TTL hour + INTERVAL 180 DAY;

-- 4. TeraX 业务分析与二期价格走势流水
CREATE TABLE IF NOT EXISTS `__CH_DB__`.`terax_query_event`
(
    `event_time` DateTime64(3, 'UTC'),
    `module` LowCardinality(String),
    `action` LowCardinality(String),
    `category` LowCardinality(String),
    `slugs` Array(String),
    `client_app` LowCardinality(String),
    `duration_ms` UInt32
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(event_time)
ORDER BY (module, category, event_time)
TTL toDateTime(event_time) + INTERVAL 90 DAY;

CREATE TABLE IF NOT EXISTS `__CH_DB__`.`terax_market_price_tick`
(
    `captured_at` DateTime64(3, 'UTC'),
    `platform` LowCardinality(String),
    `target_slug` String,
    `condition_tier` LowCardinality(String),
    `price_cny` Float64,
    `status` LowCardinality(String),
    `listing_id` String,
    `raw_title` String CODEC(ZSTD(3))
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(captured_at)
ORDER BY (target_slug, platform, condition_tier, captured_at)
TTL toDateTime(captured_at) + INTERVAL 365 DAY;
