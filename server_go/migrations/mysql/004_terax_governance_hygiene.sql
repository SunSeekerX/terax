-- 004_terax_governance_hygiene.sql
-- 前向增量数据治理迁移（遵循“严禁修改已落账历史迁移文件”铁律）：
-- 1. 软归档霍尼韦尔 PTM7950 相变导热片（属导热界面材料 TIM，非独立 CPU 散热器，保留历史记录）
-- 2. 精准清理 4 组经原始 Cultists Reviews Data 表格与 TechPowerUp 评测链接核验确认为跨型号/跨年代/跨代工错挂的 PSU 跑分
--    - antec_earthwatts_gold_eag_pro_650w (2018 Seasonic Focus Gold) <- 错挂 2012 Antec EA-650 Platinum (FSP Aurum, R392)
--    - evga_b_series_ba_600w (2020 Andyson) <- 错挂 2013 EVGA 600B (HEC, R308)
--    - silverstone_strider_essential_st_p_500w (2022 GPM) <- 错挂 2011 SilverStone Strider Plus ST50F-P (FSP, R437)
--    - cooler_master_gx_cm_storm_edition_650w (2016 CWT GPN) <- 错挂 2011 CM GX 650W Bronze (Enhance, R430)

UPDATE `terax_product`
SET `status` = 'archived',
    `raw_extras_json` = JSON_SET(COALESCE(NULLIF(`raw_extras_json`, ''), '{}'), '$.archive_reason', 'thermal_interface_material_not_cooler'),
    `updated_at` = UTC_TIMESTAMP()
WHERE `slug` = 'honeywell_ptm7950_pad';

DELETE b FROM `terax_benchmark` b
INNER JOIN `terax_product` p ON b.`product_id` = p.`id`
WHERE (p.`slug` = 'antec_earthwatts_gold_eag_pro_650w'
       AND b.`suite` IN ('psu_12v_load_reg_pct', 'psu_12v_ripple_mv')
       AND b.`source` = 'cultists_chroma:TPU / crmaris')
   OR (p.`slug` = 'evga_b_series_ba_600w'
       AND b.`suite` IN ('psu_12v_load_reg_pct', 'psu_12v_ripple_mv', 'psu_holdup_ms', 'psu_noise_dba')
       AND b.`source` = 'cultists_chroma:TPU / crmaris')
   OR (p.`slug` = 'silverstone_strider_essential_st_p_500w'
       AND b.`suite` IN ('psu_12v_load_reg_pct', 'psu_12v_ripple_mv')
       AND b.`source` = 'cultists_chroma:TPU / crmaris')
   OR (p.`slug` = 'cooler_master_gx_cm_storm_edition_650w'
       AND b.`suite` IN ('psu_12v_load_reg_pct', 'psu_12v_ripple_mv')
       AND b.`source` = 'cultists_chroma:TPU / crmaris');
