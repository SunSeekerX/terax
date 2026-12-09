-- TeraX 安全风控中心 ClickHouse 风险事件明细表（可选启用，未配置 ClickHouse 时应用层优雅降级）
CREATE TABLE IF NOT EXISTS `__CH_DB__`.`sec_risk_event_log`
(
    `event_time` DateTime64(3, 'UTC'),
    `event_id` String,
    `runtime` LowCardinality(String),
    `worker_id` LowCardinality(String),
    `category` LowCardinality(String),
    `rule_code` LowCardinality(String),
    `mode` LowCardinality(String),
    `action` LowCardinality(String),
    `severity` LowCardinality(String),
    `client_ip` String,
    `peer_ip` String,
    `subnet` String,
    `method` LowCardinality(String),
    `raw_path` String CODEC(ZSTD(3)),
    `request_host` String,
    `status_code` UInt16,
    `score_delta` Int32,
    `total_score` Int32,
    `ban_seconds` Int32,
    `user_agent` String CODEC(ZSTD(3)),
    `detail` String CODEC(ZSTD(3))
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(event_time)
ORDER BY (category, event_time, event_id)
TTL toDateTime(event_time) + INTERVAL 90 DAY
SETTINGS index_granularity = 8192;
