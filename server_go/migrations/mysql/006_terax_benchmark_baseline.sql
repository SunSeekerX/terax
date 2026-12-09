-- Restore only missing SQL-baseline observations overwritten by the former source-blind key.
-- Existing measurements are preserved; absent products or variants never become orphan rows.

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 48500, 'pts', 560, 71, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5090_32g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, '3dmark_timespy_graphics', 'default', 50400, 'pts', 595, 65, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'asus_rog_astral_rtx5090_oc'
WHERE p.`slug` = 'rtx_5090_32g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 47900, 'pts', 555, 71, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5090d_32g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 32800, 'pts', 355, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5080_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 27900, 'pts', 295, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5070_ti_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 22600, 'pts', 245, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5070_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 16400, 'pts', 178, 63, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5060_ti_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 13200, 'pts', 145, 62, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5060_8g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 36200, 'pts', 445, 68, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, '3dmark_timespy_graphics', 'default', 37600, 'pts', 470, 63, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'asus_rog_strix_rtx4090_oc'
WHERE p.`slug` = 'rtx_4090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 33600, 'pts', 420, 67, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4090d_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 28600, 'pts', 315, 65, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4080_super_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 24500, 'pts', 280, 65, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4070_ti_super_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 21200, 'pts', 218, 64, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4070_super_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 17900, 'pts', 195, 63, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4070_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 13500, 'pts', 160, 62, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4060_ti_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 10650, 'pts', 115, 61, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4060_8g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 21900, 'pts', 445, 75, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3090_ti_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 20300, 'pts', 350, 74, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 19600, 'pts', 348, 74, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3080_ti_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 17750, 'pts', 320, 73, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3080_10g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 13650, 'pts', 220, 69, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3070_8g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 11850, 'pts', 200, 68, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3060_ti_8g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 8850, 'pts', 170, 67, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3060_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 14100, 'pts', 260, 75, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_2080ti_11g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 9650, 'pts', 250, 79, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'gtx_1080_ti_11g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 29400, 'pts', 304, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_9070_xt_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, '3dmark_timespy_graphics', 'default', 30600, 'pts', 325, 61, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'sapphire_nitro_rx9070xt'
WHERE p.`slug` = 'rx_9070_xt_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 24900, 'pts', 220, 62, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_9070_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 16800, 'pts', 165, 62, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_9060_xt_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 29800, 'pts', 350, 70, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_7900_xtx_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 25600, 'pts', 310, 69, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_7900_xt_20g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 22100, 'pts', 260, 67, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_7900_gre_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 19800, 'pts', 258, 68, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_7800_xt_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 17100, 'pts', 240, 67, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_7700_xt_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 21600, 'pts', 335, 76, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_6950_xt_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 19100, 'pts', 300, 74, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_6800_xt_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 12600, 'pts', 220, 71, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_6750_gre_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 14650, 'pts', 185, 64, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'arc_b580_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 13600, 'pts', 225, 72, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'arc_a770_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 14150, 'pts', 565, 72, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5090_32g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, '3dmark_steel_nomad', 'default', 14680, 'pts', 595, 66, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'asus_rog_astral_rtx5090_oc'
WHERE p.`slug` = 'rtx_5090_32g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 9250, 'pts', 445, 69, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, '3dmark_steel_nomad', 'default', 9620, 'pts', 470, 64, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'asus_rog_strix_rtx4090_oc'
WHERE p.`slug` = 'rtx_4090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 8480, 'pts', 355, 67, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5080_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 7120, 'pts', 304, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_9070_xt_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, '3dmark_steel_nomad', 'default', 7420, 'pts', 325, 62, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'sapphire_nitro_rx9070xt'
WHERE p.`slug` = 'rx_9070_xt_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 6850, 'pts', 355, 71, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_7900_xtx_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 6750, 'pts', 295, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5070_ti_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 6620, 'pts', 315, 65, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4080_super_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 5920, 'pts', 220, 63, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_9070_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 5580, 'pts', 280, 65, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4070_ti_super_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 5180, 'pts', 245, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5070_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 4720, 'pts', 218, 64, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4070_super_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 4520, 'pts', 350, 74, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_steel_nomad', 'default', 3080, 'pts', 185, 64, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'arc_b580_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 168, 'tok_s', 520, 62, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'nvidia_h200_141g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 138, 'tok_s', 380, 61, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'nvidia_h20_96g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 122, 'tok_s', 540, 64, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'nvidia_h100_80g_sxm' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 71.5, 'tok_s', 265, 65, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'nvidia_a100_80g_pcie' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 68.5, 'tok_s', 420, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5090_32g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 67.2, 'tok_s', 415, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5090d_32g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 39.8, 'tok_s', 350, 65, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, 'llama_cpp_qwen32b_q4', 'q4_k_m', 39.2, 'tok_s', 360, 79, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'rtx_4090_48g_blower_mod'
WHERE p.`slug` = 'rtx_4090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 38.6, 'tok_s', 340, 65, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4090d_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 37.5, 'tok_s', 350, 72, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3090_ti_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 34.8, 'tok_s', 310, 72, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 31.5, 'tok_s', 310, 68, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_7900_xtx_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 30.2, 'tok_s', 220, 71, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'tesla_v100_32g_pcie' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, 'llama_cpp_qwen32b_q4', 'q4_k_m', 27.4, 'tok_s', 285, 77, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'rtx_3080_20g_mod'
WHERE p.`slug` = 'rtx_3080_10g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, 'llama_cpp_qwen32b_q4', 'q4_k_m', 22.8, 'tok_s', 235, 78, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'rtx_2080ti_22g_blower_mod'
WHERE p.`slug` = 'rtx_2080ti_11g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 11.4, 'tok_s', 185, 74, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'tesla_p40_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 10.2, 'tok_s', 95, 72, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_ai_max_plus_395' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen32b_q4', 'q4_k_m', 4.9, 'tok_s', 24, 56, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_m4_soc' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 134, 'tok_s', 380, 63, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5090_32g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 81.5, 'tok_s', 320, 62, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 76.5, 'tok_s', 280, 62, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5080_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 71.8, 'tok_s', 295, 70, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3090_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 71.2, 'tok_s', 245, 63, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5070_ti_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 64.2, 'tok_s', 295, 67, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_7900_xtx_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 59.4, 'tok_s', 250, 61, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4080_super_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, 'llama_cpp_qwen14b_q4', 'q4_k_m', 58.2, 'tok_s', 265, 75, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'rtx_3080_20g_mod'
WHERE p.`slug` = 'rtx_3080_10g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 54, 'tok_s', 225, 61, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4070_ti_super_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 53.5, 'tok_s', 205, 63, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5070_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, v.`id`, 'llama_cpp_qwen14b_q4', 'q4_k_m', 47, 'tok_s', 225, 76, 'terax_seed'
FROM `terax_product` p
JOIN `terax_variant` v ON v.`product_id` = p.`id` AND v.`slug` = 'rtx_2080ti_22g_blower_mod'
WHERE p.`slug` = 'rtx_2080ti_11g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 46.5, 'tok_s', 250, 63, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rx_9070_xt_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 41.2, 'tok_s', 185, 61, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4070_super_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 36.8, 'tok_s', 155, 60, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_5060_ti_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 32.5, 'tok_s', 165, 62, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'arc_b580_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 28.4, 'tok_s', 155, 65, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_3060_12g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 23.8, 'tok_s', 135, 59, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'rtx_4060_ti_16g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 23.6, 'tok_s', 175, 72, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'tesla_p40_24g' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 20.5, 'tok_s', 88, 70, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_ai_max_plus_395' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'llama_cpp_qwen14b_q4', 'q4_k_m', 10.4, 'tok_s', 22, 54, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_m4_soc' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 6680, 'pts', 360, 78, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'epyc_9654' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 6280, 'pts', 350, 82, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'threadripper_7985wx' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 116, 'pts', 42, 52, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'threadripper_7985wx' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 2420, 'pts', 245, 84, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ultra_9_285k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 144, 'pts', 38, 55, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ultra_9_285k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 2360, 'pts', 200, 82, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_9950x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 141, 'pts', 34, 54, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_9950x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 2320, 'pts', 200, 85, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_9950x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 141, 'pts', 34, 55, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_9950x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 2260, 'pts', 253, 93, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i9_14900k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 136, 'pts', 45, 61, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i9_14900k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 2120, 'pts', 220, 94, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_7950x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 121, 'pts', 36, 59, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_7950x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 2040, 'pts', 145, 82, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_7950x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 120, 'pts', 32, 54, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_7950x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1960, 'pts', 205, 80, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ultra_7_265k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 139, 'pts', 35, 53, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ultra_7_265k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1920, 'pts', 245, 91, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i7_14700k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 130, 'pts', 42, 59, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i7_14700k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1810, 'pts', 162, 80, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_9900x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 139, 'pts', 32, 54, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_9900x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1490, 'pts', 142, 76, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_5950x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 98, 'pts', 30, 52, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r9_5950x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1440, 'pts', 155, 75, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ultra_5_245k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 136, 'pts', 32, 51, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ultra_5_245k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1390, 'pts', 180, 82, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i5_14600kf' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 125, 'pts', 36, 56, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i5_14600kf' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1365, 'pts', 128, 74, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_9800x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 135, 'pts', 31, 52, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_9800x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1340, 'pts', 178, 81, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i5_13600k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 121, 'pts', 36, 56, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i5_13600k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1220, 'pts', 88, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_9700x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 137, 'pts', 29, 50, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_9700x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1210, 'pts', 185, 82, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i7_12700k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 114, 'pts', 36, 56, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i7_12700k' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1115, 'pts', 84, 78, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_7800x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 114, 'pts', 28, 54, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_7800x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1105, 'pts', 88, 68, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_7700' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 117, 'pts', 28, 52, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_7700' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 990, 'pts', 145, 74, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i5_12600kf' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 111, 'pts', 34, 53, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i5_12600kf' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 980, 'pts', 145, 72, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'xeon_e5_2696_v4' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 925, 'pts', 88, 67, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r5_9600x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 135, 'pts', 28, 50, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r5_9600x' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 845, 'pts', 82, 69, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r5_7500f' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 112, 'pts', 27, 51, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r5_7500f' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 820, 'pts', 88, 72, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_5700x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 87, 'pts', 26, 50, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r7_5700x3d' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 675, 'pts', 76, 63, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i5_12400f' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 102, 'pts', 28, 49, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'i5_12400f' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 645, 'pts', 76, 66, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r5_5600' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 92, 'pts', 25, 49, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'r5_5600' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 10200, 'pts', 13.5, 44, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'snapdragon_8_elite' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 3180, 'pts', 5.8, 39, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'snapdragon_8_elite' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 195, 'pts', 5, 39, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'snapdragon_8_elite' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 7250, 'pts', 11.5, 43, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'snapdragon_8_gen3' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 2260, 'pts', 4.8, 38, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'snapdragon_8_gen3' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 158, 'pts', 5, 39, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'snapdragon_8_gen3' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 5420, 'pts', 9.6, 41, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'snapdragon_8_gen2' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 2010, 'pts', 4.2, 37, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'snapdragon_8_gen2' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 132, 'pts', 5, 38, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'snapdragon_8_gen2' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 9780, 'pts', 12.6, 43, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_9400_plus' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 2980, 'pts', 5.5, 39, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_9400_plus' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 208, 'pts', 5, 38, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_9400_plus' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 9450, 'pts', 12.2, 42, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_9400' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 2890, 'pts', 5.2, 38, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_9400' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 202, 'pts', 5, 38, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_9400' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 7650, 'pts', 12.4, 44, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_9300_plus' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 2310, 'pts', 5, 39, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_9300_plus' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 168, 'pts', 5, 40, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_9300_plus' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 6280, 'pts', 9.8, 41, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_8400' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 1650, 'pts', 4, 37, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_8400' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 138, 'pts', 5, 38, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'dimensity_8400' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 3520, 'pts', 6.2, 39, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_a18_pro' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 8920, 'pts', 11.2, 42, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_a18_pro' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 182, 'pts', 5, 39, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_a18_pro' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 2950, 'pts', 5.6, 40, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_a17_pro' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 7420, 'pts', 10.8, 43, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_a17_pro' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 148, 'pts', 5, 41, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_a17_pro' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 3810, 'pts', 7.5, 45, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_m4_soc' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 14850, 'pts', 22, 62, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_m4_soc' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 985, 'pts', 22, 64, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'apple_m4_soc' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 1620, 'pts', 4.6, 39, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'kirin_9020' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 5180, 'pts', 10.5, 43, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'kirin_9020' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'soc_gpu_sustained', '5w', 112, 'pts', 5, 40, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'kirin_9020' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 2080, 'pts', 120, 82, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_ai_max_plus_395' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_single', 'default', 136, 'pts', 25, 56, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_ai_max_plus_395' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 21400, 'pts', 115, 80, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_ai_max_plus_395' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 10450, 'pts', 110, 74, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_ai_max_plus_395' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'cinebench_r24_multi', 'default', 1180, 'pts', 54, 78, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_ai_9_hx_370' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 15200, 'pts', 54, 76, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_ai_9_hx_370' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 2850, 'pts', 22, 55, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_ai_9_hx_370' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 11250, 'pts', 28, 74, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_z1_extreme' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 2480, 'pts', 15, 58, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_z1_extreme' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 3150, 'pts', 28, 72, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'ryzen_z1_extreme' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_multi', 'peak', 11100, 'pts', 30, 69, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'core_ultra_7_258v' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, 'geekbench6_single', 'peak', 2740, 'pts', 16, 52, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'core_ultra_7_258v' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;

INSERT INTO `terax_benchmark` (`product_id`, `variant_id`, `suite`, `scenario`, `score`, `unit`, `power_watts`, `temp_c`, `source`)
SELECT p.`id`, 0, '3dmark_timespy_graphics', 'default', 3980, 'pts', 30, 68, 'terax_seed'
FROM `terax_product` p
WHERE p.`slug` = 'core_ultra_7_258v' AND p.`status` != 'archived'
ON DUPLICATE KEY UPDATE `id` = `terax_benchmark`.`id`;
