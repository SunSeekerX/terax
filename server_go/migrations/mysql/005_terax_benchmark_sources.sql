-- Independent sources keep the complete original scenario and their own telemetry.
ALTER TABLE `terax_benchmark`
  MODIFY COLUMN `source` VARCHAR(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL DEFAULT '',
  DROP INDEX `uk_terax_bench_key`,
  ADD UNIQUE KEY `uk_terax_bench_key` (`product_id`, `variant_id`, `suite`, `scenario`, `source`);
