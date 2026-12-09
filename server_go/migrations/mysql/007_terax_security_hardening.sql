-- TeraX 安全基线加固前向迁移（幂等：同时兼容全新库与已有生产库升级）

-- 1. 补齐 TeraX 硬件图谱、AI 模型、游戏预设、SN 规则与离线快照的细粒度按钮权限
INSERT IGNORE INTO `sys_menu` (`menu_id`,`menu_name`,`order_num`,`path`,`component`,`query`,`is_frame`,`menu_type`,`visible`,`status`,`perms`,`icon`,`mpath`,`parent_menu_id`,`create_by`,`create_time`,`update_by`,`is_cache`,`remark`) VALUES
(1011,'硬件图谱编辑',1,'','','',1,'F','0','0','terax:catalog:edit','#','1000.1001.1011.',1001,'admin',UTC_TIMESTAMP(),'admin','0','新增与编辑硬件产品/变体'),
(1012,'硬件图谱删除',2,'','','',1,'F','0','0','terax:catalog:remove','#','1000.1001.1012.',1001,'admin',UTC_TIMESTAMP(),'admin','0','删除硬件产品/变体'),
(1013,'硬件媒体上传',3,'','','',1,'F','0','0','terax:media:upload','#','1000.1001.1013.',1001,'admin',UTC_TIMESTAMP(),'admin','0','上传并转码硬件图片'),
(1014,'离线快照构建',1,'','','',1,'F','0','0','terax:snapshot:build','#','1000.1005.1014.',1005,'admin',UTC_TIMESTAMP(),'admin','0','构建移动端离线快照包');

INSERT IGNORE INTO `sys_role_menu` (`role_id`,`menu_id`) VALUES
(1,1011),(1,1012),(1,1013),(1,1014);

-- 2. 移除明文弱默认初始化密码 sys.user.initPassword='admin123'，并默认开启登录验证码
DELETE FROM `sys_config` WHERE `config_key` = 'sys.user.initPassword' AND `config_value` = 'admin123';
UPDATE `sys_config` SET `config_value` = 'true' WHERE `config_key` = 'sys.account.captchaEnabled' AND `config_value` = 'false';

-- 3. 清理历史上在 001 迁移中硬编码的公开静态金丝雀 Key（运行态按库随机生成）
DELETE FROM `sec_honeypot_rule` WHERE `kind` = 'canary_key' AND `pattern` = 'sk-terax-canary-9f8e7d6c5b4a3210fedcba9876543210';

-- 4. 兼容软删除的活跃角色键唯一约束：
-- 若此前建过覆盖软删除行的全表唯一索引 uk_role_key，先安全移除；
-- 改为生成列 active_role_key = IF(del_flag='0', role_key, NULL) + UNIQUE KEY uk_active_role_key，
-- 既防并发伪造重复活跃 admin 角色，又允许删除角色后重建同 role_key 且兼容既有软删除历史行。
SET @old_uk_exists := (
  SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sys_role' AND INDEX_NAME = 'uk_role_key'
);
SET @drop_old_uk_sql := IF(@old_uk_exists > 0, 'ALTER TABLE `sys_role` DROP INDEX `uk_role_key`', 'SELECT 1');
PREPARE stmt_drop_uk FROM @drop_old_uk_sql;
EXECUTE stmt_drop_uk;
DEALLOCATE PREPARE stmt_drop_uk;

SET @col_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sys_role' AND COLUMN_NAME = 'active_role_key'
);
SET @col_sql := IF(@col_exists = 0, 'ALTER TABLE `sys_role` ADD COLUMN `active_role_key` VARCHAR(100) GENERATED ALWAYS AS (IF(`del_flag` = ''0'', `role_key`, NULL)) STORED', 'SELECT 1');
PREPARE stmt_col FROM @col_sql;
EXECUTE stmt_col;
DEALLOCATE PREPARE stmt_col;

SET @uk_exists := (
  SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sys_role' AND INDEX_NAME = 'uk_active_role_key'
);
SET @uk_sql := IF(@uk_exists = 0, 'ALTER TABLE `sys_role` ADD UNIQUE KEY `uk_active_role_key` (`active_role_key`)', 'SELECT 1');
PREPARE stmt_uk FROM @uk_sql;
EXECUTE stmt_uk;
DEALLOCATE PREPARE stmt_uk;

-- 5. 清理历史上非 TeraX 通用反欺诈字段，保留精简安全配置
UPDATE `sec_config`
SET `config_value` = '{"enabled":true,"ledgerBurstWindowMin":5,"ledgerBurstMaxOps":8}',
    `description` = '风控通用阈值配置',
    `update_time` = UTC_TIMESTAMP(3)
WHERE `config_key` = 'antifraud_config';
