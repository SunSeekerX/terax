-- TeraX 002: 全品类硬件参数图谱、变体/魔改血统、跑分、AI/游戏/SN 规则与装机单基线表
SET NAMES utf8mb4;

-- 1. 芯片/晶圆原型表 (Layer 1: Silicon / Die)
CREATE TABLE IF NOT EXISTS `terax_chip` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `code` VARCHAR(64) NOT NULL COMMENT '芯片代号, 如 AD102/TU102/GB202/SM8750',
  `category` VARCHAR(32) NOT NULL COMMENT '所属品类: gpu/cpu/mobile_soc 等',
  `vendor` VARCHAR(64) NOT NULL COMMENT '晶圆厂商: NVIDIA/AMD/Intel/Qualcomm/Apple/MediaTek/HiSilicon',
  `architecture` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '微架构: Blackwell/Ada Lovelace/Zen 5/Oryon',
  `process_nm` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '制程工艺: TSMC 4N/TSMC 3nm',
  `base_spec_json` JSON NOT NULL COMMENT '芯片原型基础参数 JSON',
  `raw_extras_json` JSON NULL COMMENT '未知扩展字段透传袋(Postel原则)',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_terax_chip_code` (`code`),
  KEY `idx_terax_chip_cat_vendor` (`category`, `vendor`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='硬件芯片原型表';

-- 2. 统一硬件标准产品主表 (Layer 2: BaseModel, 全部 12 品类共用唯一 product_id)
CREATE TABLE IF NOT EXISTS `terax_product` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `slug` VARCHAR(128) NOT NULL COMMENT '全局唯一标识, 如 rtx_4090_24g / r7_9800x3d / snapdragon_8_elite',
  `chip_id` BIGINT UNSIGNED NULL COMMENT '关联芯片原型 ID(机电散可为空)',
  `category` VARCHAR(32) NOT NULL COMMENT '品类驱动键: gpu/cpu/mobile_soc/motherboard/ram/storage/psu/cooler/pc_case/monitor/device/expansion',
  `brand` VARCHAR(64) NOT NULL COMMENT '品牌: NVIDIA/AMD/Intel/ASUS/Seasonic/Apple 等',
  `series` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '产品系列: GeForce RTX 40/Ryzen 9000/Snapdragon 8',
  `model_name` VARCHAR(128) NOT NULL COMMENT '标准型号名',
  `release_year` INT NOT NULL DEFAULT 0 COMMENT '发布年份',
  `msrp_cny` DECIMAL(12,2) NOT NULL DEFAULT 0.00 COMMENT '官方首发价(CNY)',
  `ref_street_cny` DECIMAL(12,2) NOT NULL DEFAULT 0.00 COMMENT '参考市场价/二手均价锚点(CNY)',
  `tier_score` DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '综合天梯评分',
  `tdp_watts` DECIMAL(8,2) NOT NULL DEFAULT 0.00 COMMENT '标称 TDP/额定功率(W)',
  `status` VARCHAR(16) NOT NULL DEFAULT 'active' COMMENT 'active/archived/draft',
  `image_key` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '封面WebP相对对象键(如 products/rtx_4090_24g.webp)',
  `tags_json` JSON NULL COMMENT '检索与能力标签 JSON 数组',
  `spec_json` JSON NOT NULL COMMENT '品类强结构化规格 JSON(经对应品类驱动校验)',
  `raw_extras_json` JSON NULL COMMENT '未知扩展字段透传袋',
  `search_text` TEXT NOT NULL COMMENT '冗余全文检索词(含中文俗称/别名)',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_terax_product_slug` (`slug`),
  KEY `idx_terax_product_cat_tier` (`category`, `tier_score`),
  KEY `idx_terax_product_brand` (`brand`, `category`),
  KEY `idx_terax_product_chip` (`chip_id`),
  KEY `idx_terax_product_status_cat_tier` (`status`, `category`, `tier_score`),
  KEY `idx_terax_product_status_cat_year` (`status`, `category`, `release_year`),
  KEY `idx_terax_product_status_cat_price` (`status`, `category`, `ref_street_cny`),
  KEY `idx_terax_product_status_brand_cat` (`status`, `brand`, `category`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='全品类标准硬件主表';

-- 3. 变体 / 非公版 / 魔改特种档案表 (Layer 3 & 4: Variant / ModProfile — 仅存 Delta 覆写!)
CREATE TABLE IF NOT EXISTS `terax_variant` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `product_id` BIGINT UNSIGNED NOT NULL COMMENT '继承的标准产品 ID',
  `slug` VARCHAR(128) NOT NULL COMMENT '全局唯一变体标识, 如 rtx_4090_48g_blower_mod / rtx_2080ti_22g_mod',
  `kind` VARCHAR(16) NOT NULL DEFAULT 'variant' COMMENT 'variant(非公/OEM/地域) | mod(魔改特种)',
  `brand` VARCHAR(64) NOT NULL DEFAULT '' COMMENT 'AIC/改卡品牌: ASUS/MSI/Colorful/华强北涡轮魔改 等',
  `variant_name` VARCHAR(128) NOT NULL COMMENT '变体/魔改全称',
  `image_key` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '变体/魔改专属封面WebP相对对象键(空则继承父产品)',
  `ref_street_cny` DECIMAL(12,2) NOT NULL DEFAULT 0.00 COMMENT '参考市场价/二手参考价(CNY)',
  `tier_score_override` DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '天梯分覆写(0=继承基准)',
  `is_modded` TINYINT(1) NOT NULL DEFAULT 0 COMMENT '是否魔改硬件',
  `mod_type` VARCHAR(48) NOT NULL DEFAULT '' COMMENT 'vram_doubled/mobile_on_desktop/compute_cooling/interposer_cpu/es_qs/oem_pull',
  `mod_risk_level` VARCHAR(16) NOT NULL DEFAULT 'none' COMMENT 'none/low/medium/high',
  `driver_notes` VARCHAR(512) NOT NULL DEFAULT '' COMMENT '驱动/BIOS 特殊要求',
  `warranty_policy` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '质保政策: 个人送保/无保/店保',
  `known_pitfalls_json` JSON NULL COMMENT '已知坑点清单 JSON 数组',
  `delta_spec_json` JSON NOT NULL COMMENT '相对父产品仅覆写的差异参数 JSON (Prototype+Delta)',
  `thermal_pads_json` JSON NULL COMMENT '原厂显存/供电导热垫厚度列表 JSON',
  `tags_json` JSON NULL COMMENT '标签 JSON 数组',
  `search_text` TEXT NOT NULL COMMENT '检索词与别名',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_terax_variant_slug` (`slug`),
  KEY `idx_terax_variant_product` (`product_id`),
  KEY `idx_terax_variant_mod` (`is_modded`, `mod_type`),
  KEY `idx_terax_variant_prod_mod` (`product_id`, `is_modded`),
  KEY `idx_terax_variant_mod_tier` (`is_modded`, `tier_score_override`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='非公版与魔改硬件变体表';

-- 4. 多维跑分与能效基准表
CREATE TABLE IF NOT EXISTS `terax_benchmark` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `product_id` BIGINT UNSIGNED NOT NULL,
  `variant_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `suite` VARCHAR(64) NOT NULL COMMENT '测试项: 3dmark_timespy/steel_nomad/cinebench_r24_multi/geekbench6_multi/llama_cpp_q4/soc_efficiency_5w',
  `scenario` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '场景/功耗档: default/3w/5w/8w/q4_k_m',
  `score` DECIMAL(12,2) NOT NULL,
  `unit` VARCHAR(32) NOT NULL DEFAULT 'pts' COMMENT 'pts/fps/tok_s/mb_s',
  `power_watts` DECIMAL(8,2) NOT NULL DEFAULT 0.00 COMMENT '测试功耗(用于算能效比)',
  `temp_c` DECIMAL(6,2) NOT NULL DEFAULT 0.00 COMMENT '稳态温度(℃)',
  `source` VARCHAR(64) NOT NULL DEFAULT 'terax_seed',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_terax_bench_key` (`product_id`, `variant_id`, `suite`, `scenario`),
  KEY `idx_terax_bench_suite` (`suite`, `score`),
  KEY `idx_terax_bench_prod_var` (`product_id`, `variant_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='硬件多维跑分与能效表';

-- 5. AI 模型算力预设表 (LLM / 生图 / 生视频)
CREATE TABLE IF NOT EXISTS `terax_ai_model` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `slug` VARCHAR(128) NOT NULL,
  `name` VARCHAR(128) NOT NULL,
  `family` VARCHAR(64) NOT NULL DEFAULT '',
  `task_type` VARCHAR(24) NOT NULL COMMENT 'llm | image | video',
  `params_billions` DECIMAL(10,2) NOT NULL DEFAULT 0.00,
  `active_billions` DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT 'MoE 激活参数(B), 稠密模型同总参数',
  `num_layers` INT NOT NULL DEFAULT 0,
  `num_kv_heads` INT NOT NULL DEFAULT 0,
  `head_dim` INT NOT NULL DEFAULT 128,
  `default_context` INT NOT NULL DEFAULT 8192,
  `base_vram_gb` DECIMAL(8,2) NOT NULL DEFAULT 0.00,
  `min_vram_gb` DECIMAL(8,2) NOT NULL DEFAULT 0.00,
  `supports_fp8` TINYINT(1) NOT NULL DEFAULT 1,
  `supports_fp4` TINYINT(1) NOT NULL DEFAULT 0,
  `supported_quants_json` JSON NULL,
  `reference_notes` VARCHAR(512) NOT NULL DEFAULT '',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_terax_ai_model_slug` (`slug`),
  KEY `idx_terax_ai_model_task` (`task_type`, `params_billions`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='AI模型算力预设表';

-- 6. 游戏性能基准预设表
CREATE TABLE IF NOT EXISTS `terax_game_profile` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `slug` VARCHAR(128) NOT NULL,
  `name` VARCHAR(128) NOT NULL,
  `platform` VARCHAR(16) NOT NULL DEFAULT 'pc' COMMENT 'pc | mobile',
  `genre` VARCHAR(32) NOT NULL DEFAULT '',
  `baseline_gpu_score` DECIMAL(10,2) NOT NULL DEFAULT 10000.00,
  `baseline_cpu_score` DECIMAL(10,2) NOT NULL DEFAULT 1000.00,
  `vram_1080p_gb` DECIMAL(6,2) NOT NULL DEFAULT 6.00,
  `vram_1440p_gb` DECIMAL(6,2) NOT NULL DEFAULT 8.00,
  `vram_2160p_gb` DECIMAL(6,2) NOT NULL DEFAULT 12.00,
  `cpu_bound_weight` DECIMAL(4,2) NOT NULL DEFAULT 0.30,
  `supports_dlss` TINYINT(1) NOT NULL DEFAULT 1,
  `supports_fsr` TINYINT(1) NOT NULL DEFAULT 1,
  `supports_fg` TINYINT(1) NOT NULL DEFAULT 1,
  `notes` VARCHAR(512) NOT NULL DEFAULT '',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_terax_game_slug` (`slug`),
  KEY `idx_terax_game_platform` (`platform`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='游戏性能预设表';

-- 7. SN 生产日期与矿潮期解码规则表
CREATE TABLE IF NOT EXISTS `terax_sn_rule` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `brand` VARCHAR(64) NOT NULL,
  `category` VARCHAR(32) NOT NULL DEFAULT 'gpu',
  `rule_name` VARCHAR(128) NOT NULL,
  `pattern` VARCHAR(255) NOT NULL COMMENT '正则表达式',
  `year_group` INT NOT NULL DEFAULT 1,
  `month_group` INT NOT NULL DEFAULT 2,
  `year_format` VARCHAR(32) NOT NULL DEFAULT 'yy' COMMENT 'yy/yyyy/alpha_asus/alpha_msi',
  `month_format` VARCHAR(32) NOT NULL DEFAULT 'mm' COMMENT 'mm/hex_1_c/week_ww',
  `warranty_years` INT NOT NULL DEFAULT 3,
  `personal_rma` TINYINT(1) NOT NULL DEFAULT 1,
  `example_sn` VARCHAR(128) NOT NULL DEFAULT '',
  `notes` VARCHAR(512) NOT NULL DEFAULT '',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_terax_sn_rule` (`brand`, `rule_name`),
  KEY `idx_terax_sn_brand` (`brand`, `category`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='硬件SN解码与矿期识别规则表';

-- 8. 装机配置单持久化表
CREATE TABLE IF NOT EXISTS `terax_pc_build` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `share_code` VARCHAR(32) NOT NULL,
  `title` VARCHAR(128) NOT NULL,
  `purpose` VARCHAR(32) NOT NULL DEFAULT 'gaming' COMMENT 'gaming/ai_workstation/video_edit/budget',
  `parts_json` JSON NOT NULL COMMENT '各品类 slug 与数量列表',
  `total_price_cny` DECIMAL(12,2) NOT NULL DEFAULT 0.00,
  `estimated_watts` INT NOT NULL DEFAULT 0,
  `compat_status` VARCHAR(16) NOT NULL DEFAULT 'ok' COMMENT 'ok/warn/error',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_terax_build_code` (`share_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='装机配置单表';

-- 9. Flutter 移动端离线数据包版本表
CREATE TABLE IF NOT EXISTS `terax_offline_snapshot` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `version` VARCHAR(64) NOT NULL,
  `file_name` VARCHAR(128) NOT NULL,
  `sha256` CHAR(64) NOT NULL,
  `size_bytes` BIGINT NOT NULL DEFAULT 0,
  `item_count` INT NOT NULL DEFAULT 0,
  `notes` VARCHAR(255) NOT NULL DEFAULT '',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_terax_snap_ver` (`version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='客户端离线数据包发布记录';
