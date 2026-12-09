-- TeraX 001: 系统 RBAC、审计与监控基线表

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `sys_dept` (
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '备注',
  `dept_id` int NOT NULL AUTO_INCREMENT COMMENT '部门id',
  `dept_name` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '部门名称',
  `order_num` int NOT NULL DEFAULT '0' COMMENT '显示顺序',
  `leader` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '负责人',
  `phone` varchar(11) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '联系电话',
  `email` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '邮箱',
  `status` char(1) NOT NULL DEFAULT '0' COMMENT '部门状态(0正常 1停用)',
  `del_flag` char(1) NOT NULL DEFAULT '0' COMMENT '删除标志(0代表存在 2代表删除)',
  `mpath` varchar(255) NOT NULL DEFAULT '' COMMENT '树形物化路径(各级祖先ID以点结尾,如 1.3.5.)',
  `parent_dept_id` int DEFAULT NULL COMMENT '父部门ID',
  `create_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '更新人',
  PRIMARY KEY (`dept_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_user` (
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '备注',
  `user_id` int NOT NULL AUTO_INCREMENT COMMENT '用户ID',
  `user_name` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '用户账号',
  `nick_name` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '用户昵称',
  `user_type` varchar(2) NOT NULL DEFAULT '00' COMMENT '用户类型(00系统用户)',
  `email` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '用户邮箱',
  `phonenumber` varchar(11) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '手机号码',
  `sex` char(1) NOT NULL DEFAULT '0' COMMENT '用户性别(0男 1女 2未知)',
  `avatar` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '头像地址',
  `password` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '密码',
  `salt` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '盐加密',
  `status` char(1) NOT NULL DEFAULT '0' COMMENT '帐号状态(0正常 1停用)',
  `del_flag` char(1) NOT NULL DEFAULT '0' COMMENT '删除标志(0代表存在 2代表删除)',
  `login_ip` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '最后登录IP',
  `login_date` datetime DEFAULT NULL COMMENT '最后登录时间',
  `dept_dept_id` int DEFAULT NULL COMMENT '部门ID',
  `create_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '更新人',
  `allow_multi_session` tinyint NOT NULL DEFAULT '0' COMMENT '允许多会话登录(0否 1是)',
  PRIMARY KEY (`user_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_post` (
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '备注',
  `post_id` int NOT NULL AUTO_INCREMENT COMMENT '岗位ID',
  `post_code` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '岗位编码',
  `post_name` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '岗位名称',
  `post_sort` int NOT NULL COMMENT '显示顺序',
  `status` char(1) NOT NULL COMMENT '状态(0正常 1停用)',
  `create_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '更新人',
  PRIMARY KEY (`post_id`) USING BTREE,
  UNIQUE KEY `uk_post_code` (`post_code`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_role` (
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '备注',
  `role_id` int NOT NULL AUTO_INCREMENT COMMENT '角色ID',
  `role_name` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '角色名称',
  `role_key` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '角色权限字符串',
  `role_sort` int NOT NULL COMMENT '显示顺序',
  `data_scope` char(1) NOT NULL DEFAULT '1' COMMENT '数据范围(1:全部数据权限 2:自定数据权限 3:本部门数据权限 4:本部门及以下数据权限 5:仅本人数据权限)',
  `menu_check_strictly` tinyint NOT NULL DEFAULT '1' COMMENT '菜单树选择项是否关联显示',
  `dept_check_strictly` tinyint(1) NOT NULL DEFAULT '1' COMMENT '部门树选择项是否关联显示',
  `status` char(1) NOT NULL COMMENT '角色状态(0正常 1停用)',
  `del_flag` char(1) NOT NULL DEFAULT '0' COMMENT '删除标志(0代表存在 2代表删除)',
  `create_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '更新人',
  PRIMARY KEY (`role_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_menu` (
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '备注',
  `menu_id` int NOT NULL AUTO_INCREMENT COMMENT '菜单ID',
  `menu_name` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '菜单名称',
  `order_num` int NOT NULL COMMENT '显示顺序',
  `path` varchar(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '路由地址',
  `component` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '组件路径',
  `query` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '路由参数',
  `is_frame` int NOT NULL DEFAULT '1' COMMENT '是否为外链(0是 1否)',
  `menu_type` char(1) NOT NULL DEFAULT '' COMMENT '菜单类型(M目录 C菜单 F按钮)',
  `visible` char(1) NOT NULL DEFAULT '0' COMMENT '菜单状态(0显示 1隐藏)',
  `status` char(1) NOT NULL DEFAULT '0' COMMENT '菜单状态(0正常 1停用)',
  `perms` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '权限标识',
  `icon` char(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '#' COMMENT '菜单图标',
  `mpath` varchar(255) NOT NULL DEFAULT '' COMMENT '树形物化路径(各级祖先ID以点结尾,如 1.3.5.)',
  `parent_menu_id` int DEFAULT NULL COMMENT '父菜单ID',
  `create_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '更新人',
  `is_cache` char(1) NOT NULL DEFAULT '0' COMMENT '是否缓存(0缓存 1不缓存)',
  PRIMARY KEY (`menu_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_user_role` (
  `user_id` int NOT NULL,
  `role_id` int NOT NULL,
  PRIMARY KEY (`user_id`,`role_id`) USING BTREE,
  KEY `IDX_0bd606ba8531dd93b457b8486d` (`user_id`) USING BTREE,
  KEY `IDX_56f8ede2f2e059d4db74591c53` (`role_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_role_menu` (
  `role_id` int NOT NULL,
  `menu_id` int NOT NULL,
  PRIMARY KEY (`role_id`,`menu_id`) USING BTREE,
  KEY `IDX_d770d9678ced1d5a050126672f` (`role_id`) USING BTREE,
  KEY `IDX_5b29b58ccc52b56f0a1ad62920` (`menu_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_role_dept` (
  `role_id` int NOT NULL,
  `dept_id` int NOT NULL,
  PRIMARY KEY (`role_id`,`dept_id`) USING BTREE,
  KEY `IDX_c38adaee013585bdc3f36a4edc` (`role_id`) USING BTREE,
  KEY `IDX_a6df3f8f1af0e6fcd2424ff467` (`dept_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_user_post` (
  `user_id` int NOT NULL,
  `post_id` int NOT NULL,
  PRIMARY KEY (`user_id`,`post_id`) USING BTREE,
  KEY `IDX_28fca0ded6fc3ab66b451623f0` (`user_id`) USING BTREE,
  KEY `IDX_3511ec6a3e38572359525a8550` (`post_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_dict_type` (
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '备注',
  `dict_id` int NOT NULL AUTO_INCREMENT COMMENT '字典类型ID',
  `dict_name` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '字典名称',
  `dict_type` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '字典类型',
  `status` char(1) NOT NULL DEFAULT '0' COMMENT '状态(0正常 1停用)',
  `create_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '更新人',
  PRIMARY KEY (`dict_id`) USING BTREE,
  UNIQUE KEY `uk_dict_type` (`dict_type`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_dict_data` (
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '备注',
  `dict_data` int NOT NULL AUTO_INCREMENT COMMENT '字典编码',
  `dict_sort` int NOT NULL DEFAULT '0' COMMENT '字典排序',
  `dict_label` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '字典标签',
  `dict_value` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '字典键值',
  `css_class` varchar(100) DEFAULT NULL COMMENT '样式属性(其他样式扩展)',
  `list_class` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '表格回显样式',
  `is_default` char(1) NOT NULL DEFAULT 'N' COMMENT '是否默认(Y是 N否)',
  `status` char(1) NOT NULL DEFAULT '0' COMMENT '状态(0正常 1停用)',
  `dict_type_dict_id` int DEFAULT NULL COMMENT '字典类型ID',
  `create_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '更新人',
  PRIMARY KEY (`dict_data`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_config` (
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '备注',
  `config_id` int NOT NULL AUTO_INCREMENT COMMENT '参数主键',
  `config_name` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '参数名称',
  `config_key` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '参数键名',
  `config_value` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci COMMENT '参数键值',
  `config_type` char(1) NOT NULL DEFAULT 'N' COMMENT '系统内置(Y是 N否)',
  `create_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '更新人',
  PRIMARY KEY (`config_id`) USING BTREE,
  UNIQUE KEY `uk_sys_config_key` (`config_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_notice` (
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '备注',
  `notice_id` int NOT NULL AUTO_INCREMENT COMMENT '公告id',
  `notice_title` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '公告标题',
  `notice_type` char(1) NOT NULL COMMENT '公告类型(1通知 2公告)',
  `notice_content` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci COMMENT '公告内容',
  `status` char(1) NOT NULL DEFAULT '0' COMMENT '公告状态(0正常 1关闭)',
  `create_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '更新人',
  PRIMARY KEY (`notice_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_table_size_snapshot` (
  `id` int NOT NULL AUTO_INCREMENT COMMENT 'ID',
  `snapshot_at` datetime NOT NULL COMMENT '快照时间',
  `table_name` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '表名',
  `table_rows` bigint NOT NULL DEFAULT '0' COMMENT '行数',
  `data_size_mb` decimal(12,2) NOT NULL DEFAULT '0.00' COMMENT '数据大小 MB',
  `index_size_mb` decimal(12,2) NOT NULL DEFAULT '0.00' COMMENT '索引大小 MB',
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_snapshot_at_table` (`snapshot_at`,`table_name`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `sys_ui_pref` (
  `id` int NOT NULL AUTO_INCREMENT COMMENT '主键',
  `user_id` int NOT NULL COMMENT '后台用户ID',
  `pagination` text COMMENT '分页偏好 JSON({位置key: pageSize})',
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `create_by` varchar(30) NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) NOT NULL DEFAULT '' COMMENT '更新人',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sys_ui_pref_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS `mon_oper_log` (
  `oper_id` int NOT NULL AUTO_INCREMENT COMMENT '日志主键',
  `title` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '模块标题',
  `business_type` char(1) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '0' COMMENT '业务类型',
  `method` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '方法名称',
  `request_method` varchar(10) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '请求方式',
  `operator_type` char(1) NOT NULL DEFAULT '0' COMMENT '操作类别(0其它 1后台用户 2手机端用户)',
  `oper_name` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '操作人员',
  `dept_name` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '部门名称',
  `oper_url` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '请求URL',
  `oper_ip` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '主机地址',
  `oper_location` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '操作地点',
  `oper_param` varchar(2000) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '请求参数',
  `json_result` varchar(2000) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '返回参数',
  `status` int NOT NULL DEFAULT '0' COMMENT '操作状态(0正常 1异常)',
  `error_msg` varchar(2000) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '错误消息',
  `oper_time` datetime NOT NULL COMMENT '操作时间',
  PRIMARY KEY (`oper_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `mon_logininfor` (
  `info_id` int NOT NULL AUTO_INCREMENT COMMENT '访问ID',
  `user_name` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '用户账号',
  `ipaddr` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '登录IP地址',
  `login_location` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '登录地点',
  `risk_score` tinyint unsigned NOT NULL DEFAULT '0' COMMENT '风险评分 0-100',
  `risk_detail` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '风险明细 JSON',
  `browser` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '浏览器类型',
  `os` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '浏览器操作系统类型',
  `status` char(1) NOT NULL DEFAULT '0' COMMENT '登录状态(0成功 1失败)',
  `msg` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '提示消息',
  `login_time` datetime NOT NULL COMMENT '访问时间',
  `user_id` int NOT NULL DEFAULT '0' COMMENT '登录时用户ID',
  `user_agent` mediumtext COMMENT '原始User-Agent',
  `session_id` varchar(64) NOT NULL DEFAULT '' COMMENT '登录会话标识',
  `auth_method` varchar(16) NOT NULL DEFAULT '' COMMENT '认证方式',
  PRIMARY KEY (`info_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `mon_notification` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `source` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `source_label` varchar(64) NOT NULL,
  `dedup_key` varchar(160) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `kind` varchar(16) NOT NULL,
  `level` varchar(16) NOT NULL,
  `title` varchar(200) NOT NULL,
  `content` text NOT NULL,
  `action_path` varchar(512) NOT NULL DEFAULT '',
  `action_label` varchar(80) NOT NULL DEFAULT '',
  `state` varchar(16) NOT NULL DEFAULT 'open',
  `occurrences` bigint unsigned NOT NULL DEFAULT '1',
  `revision` int unsigned NOT NULL DEFAULT '1',
  `notified_at` datetime(6) NOT NULL,
  `first_seen` datetime(6) NOT NULL,
  `last_seen` datetime(6) NOT NULL,
  `resolved_at` datetime(6) DEFAULT NULL,
  `handled_by` int DEFAULT NULL,
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `create_by` varchar(30) NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) NOT NULL DEFAULT '' COMMENT '更新人',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_notification_source_key` (`source`,`dedup_key`),
  KEY `idx_notification_state_id` (`state`,`id`),
  KEY `idx_notification_notified` (`notified_at`),
  KEY `idx_notification_cleanup` (`state`,`update_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS `mon_notification_read` (
  `user_id` int NOT NULL,
  `notification_id` bigint unsigned NOT NULL,
  `read_revision` int unsigned NOT NULL DEFAULT '0',
  `read_at` datetime(6) NOT NULL,
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '更新时间',
  `create_by` varchar(30) NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) NOT NULL DEFAULT '' COMMENT '更新人',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  PRIMARY KEY (`user_id`,`notification_id`),
  KEY `idx_notification_read_notification` (`notification_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS `mon_frontend_config` (
  `id` tinyint unsigned NOT NULL,
  `config` json NOT NULL,
  `create_time` datetime DEFAULT NULL COMMENT '创建时间',
  `update_time` datetime DEFAULT NULL COMMENT '修改时间',
  `create_by` varchar(30) NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(30) NOT NULL DEFAULT '' COMMENT '更新人',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS `mon_security_audit` (
    `id` VARCHAR(36) NOT NULL,
    `event_time` DATETIME(3) NOT NULL,
    `user_id` BIGINT UNSIGNED NOT NULL,
    `user_name` VARCHAR(200) NOT NULL,
    `session_id` VARCHAR(64) NOT NULL,
    `token_hash` VARCHAR(64) NOT NULL,
    `action` VARCHAR(80) NOT NULL,
    `resource` VARCHAR(80) NOT NULL,
    `phase` VARCHAR(16) NOT NULL,
    `method` VARCHAR(16) NOT NULL,
    `path` VARCHAR(1024) NOT NULL,
    `ip` VARCHAR(128) NOT NULL,
    `peer_ip` VARCHAR(128) NOT NULL,
    `user_agent` TEXT NOT NULL,
    `request_id` VARCHAR(128) NOT NULL,
    `detail` MEDIUMTEXT NOT NULL,
    `completed_at` DATETIME(3) NULL,
    `seq_no` BIGINT UNSIGNED NOT NULL DEFAULT '0' COMMENT '防篡改单调递增序号',
    `domain` VARCHAR(40) NOT NULL DEFAULT 'legacy' COMMENT '安全审计业务域',
    `severity` VARCHAR(16) NOT NULL DEFAULT 'info' COMMENT 'info|medium|high|critical',
    `prev_hash` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '前一条审计哈希',
    `record_hash` VARCHAR(64) NOT NULL DEFAULT '' COMMENT 'HMAC-SHA256 记录哈希',
    `shipped_at` DATETIME(3) NULL DEFAULT NULL COMMENT '异地WORM归档时间',
    PRIMARY KEY (`id`),
    KEY `idx_security_audit_time` (`event_time`),
    KEY `idx_security_audit_seq` (`seq_no`),
    KEY `idx_security_audit_domain_time` (`domain`, `event_time`),
    KEY `idx_security_audit_shipped` (`shipped_at`, `seq_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- 初始部门与超级管理员角色（初始超级管理员账号由启动引导 EnsureBootstrapAdmin 按 BOOTSTRAP_ADMIN_PASSWORD 或一次性强随机口令创建，严禁在迁移中硬编码默认弱密码）
INSERT IGNORE INTO `sys_dept` (`dept_id`,`dept_name`,`order_num`,`leader`,`status`,`del_flag`,`mpath`,`parent_dept_id`,`create_by`,`create_time`,`update_by`,`remark`) VALUES
(100,'TeraX 总部',0,'admin','0','0','100.',NULL,'admin',UTC_TIMESTAMP(),'admin','TeraX 硬件与算力平台');

INSERT IGNORE INTO `sys_role` (`role_id`,`role_name`,`role_key`,`role_sort`,`data_scope`,`menu_check_strictly`,`dept_check_strictly`,`status`,`del_flag`,`create_by`,`create_time`,`update_by`,`remark`) VALUES
(1,'超级管理员','admin',1,'1',1,1,'0','0','admin',UTC_TIMESTAMP(),'admin','超级管理员');

INSERT IGNORE INTO `sys_config` (`config_name`,`config_key`,`config_value`,`config_type`,`create_by`,`create_time`,`update_by`,`remark`) VALUES
('账号自助-验证码开关','sys.account.captchaEnabled','true','Y','admin',UTC_TIMESTAMP(),'admin','是否开启验证码'),
('站点标题','sys.site.title','TeraX 硬件算力图谱','Y','admin',UTC_TIMESTAMP(),'admin','站点名称');

-- 完整菜单树：TeraX 硬件库 + 系统管理 + 系统监控(全套可观测/控制台错误/资源/性能诊断) + 安全风控中心
-- 全部页面 URL 统一挂载在 /admin/* 下，保证 MPA 刷新直接命中 admin.html，且与 resource/api_access tab 子路由基路径一致
INSERT IGNORE INTO `sys_menu` (`menu_id`,`menu_name`,`order_num`,`path`,`component`,`query`,`is_frame`,`menu_type`,`visible`,`status`,`perms`,`icon`,`mpath`,`parent_menu_id`,`create_by`,`create_time`,`update_by`,`is_cache`,`remark`) VALUES
-- TeraX 硬件图谱主目录
(1000,'TeraX 硬件库',1,'/admin/terax',NULL,'',1,'M','0','0','','lucide:cpu','1000.',NULL,'admin',UTC_TIMESTAMP(),'admin','0','全品类硬件与魔改管理'),
(1001,'硬件产品图谱',1,'catalog','biz/terax/catalog','',1,'C','0','0','terax:catalog:list','lucide:layers','1000.1001.',1000,'admin',UTC_TIMESTAMP(),'admin','0','全品类硬件与魔改变体'),
(1002,'AI 模型预设',2,'ai_models','biz/terax/ai_models','',1,'C','0','0','terax:ai:list','lucide:sparkles','1000.1002.',1000,'admin',UTC_TIMESTAMP(),'admin','0','LLM/生图/生视频模型'),
(1003,'游戏性能预设',3,'games','biz/terax/games','',1,'C','0','0','terax:gaming:list','lucide:gamepad-2','1000.1003.',1000,'admin',UTC_TIMESTAMP(),'admin','0','PC与手机游戏基准'),
(1004,'SN 鉴伪规则',4,'sn_rules','biz/terax/sn_rules','',1,'C','0','0','terax:verify:list','lucide:shield-check','1000.1004.',1000,'admin',UTC_TIMESTAMP(),'admin','0','各厂SN生产日期与矿期规则'),
(1005,'离线快照发布',5,'snapshots','biz/terax/snapshots','',1,'C','0','0','terax:snapshot:list','lucide:download','1000.1005.',1000,'admin',UTC_TIMESTAMP(),'admin','0','Flutter移动端离线数据包'),
(1011,'硬件图谱编辑',1,'','','',1,'F','0','0','terax:catalog:edit','#','1000.1001.1011.',1001,'admin',UTC_TIMESTAMP(),'admin','0','新增与编辑硬件产品/变体'),
(1012,'硬件图谱删除',2,'','','',1,'F','0','0','terax:catalog:remove','#','1000.1001.1012.',1001,'admin',UTC_TIMESTAMP(),'admin','0','删除硬件产品/变体'),
(1013,'硬件媒体上传',3,'','','',1,'F','0','0','terax:media:upload','#','1000.1001.1013.',1001,'admin',UTC_TIMESTAMP(),'admin','0','上传并转码硬件图片'),
(1014,'离线快照构建',1,'','','',1,'F','0','0','terax:snapshot:build','#','1000.1005.1014.',1005,'admin',UTC_TIMESTAMP(),'admin','0','构建移动端离线快照包'),

-- 系统管理
(1,'系统管理',10,'/admin/system',NULL,'',1,'M','0','0','','system','1.',NULL,'admin',UTC_TIMESTAMP(),'admin','0','系统管理目录'),
(100,'用户管理',1,'user','system/user/index','',1,'C','0','0','system:user:list','user','1.100.',1,'admin',UTC_TIMESTAMP(),'admin','0','用户管理菜单'),
(101,'角色管理',2,'role','system/role/index','',1,'C','0','0','system:role:list','peoples','1.101.',1,'admin',UTC_TIMESTAMP(),'admin','0','角色管理菜单'),
(102,'菜单管理',3,'menu','system/menu/index','',1,'C','0','0','system:menu:list','tree-table','1.102.',1,'admin',UTC_TIMESTAMP(),'admin','0','菜单管理菜单'),
(103,'部门管理',4,'dept','system/dept/index','',1,'C','0','0','system:dept:list','tree','1.103.',1,'admin',UTC_TIMESTAMP(),'admin','0','部门管理菜单'),
(104,'岗位管理',5,'post','system/post/index','',1,'C','0','0','system:post:list','post','1.104.',1,'admin',UTC_TIMESTAMP(),'admin','0','岗位管理菜单'),
(105,'字典管理',6,'dict','system/dict/index','',1,'C','0','0','system:dict:list','dict','1.105.',1,'admin',UTC_TIMESTAMP(),'admin','0','字典管理菜单'),
(106,'参数设置',7,'config','system/config/index','',1,'C','0','0','system:config:list','edit','1.106.',1,'admin',UTC_TIMESTAMP(),'admin','0','参数设置菜单'),
(107,'通知公告',8,'notice','system/notice/index','',1,'C','0','0','system:notice:list','message','1.107.',1,'admin',UTC_TIMESTAMP(),'admin','0','通知公告菜单'),

-- 系统监控（全套可观测 + 控制台错误 + 资源/Redis/DB/CH 监控 + 性能诊断）
(2,'系统监控',20,'/',NULL,'',1,'M','0','0','','monitor','2.',NULL,'admin',UTC_TIMESTAMP(),'admin','0','系统监控目录'),
(109,'在线用户',1,'/admin/online','system/online/index','',1,'C','0','0','monitor:online:list','online','2.109.',2,'admin',UTC_TIMESTAMP(),'admin','0','在线用户菜单'),
(110,'资源监控',2,'/admin/resource','monitor/resource/index','',1,'C','0','0','monitor:resource:list','chart','2.110.',2,'admin',UTC_TIMESTAMP(),'admin','1','Go内存/Redis/数据库/CH监控'),
(111,'性能诊断',3,'/admin/diagnostics','monitor/diagnostics/index','',1,'C','0','0','monitor:resource:list','lucide:activity','2.111.',2,'admin',UTC_TIMESTAMP(),'admin','1','CPU Profile与Worker实时统计'),
(112,'前端性能监控',4,'/admin/frontend_performance','monitor/frontend_performance/index','',1,'C','0','0','monitor:frontend:list','lucide:gauge','2.112.',2,'admin',UTC_TIMESTAMP(),'admin','0','INP/LCP/CLS与路由动作耗时'),
(113,'错误观测日志',5,'/admin/observability_errors','monitor/observability_errors/index','',1,'C','0','0','monitor:resource:list','lucide:bug','2.113.',2,'admin',UTC_TIMESTAMP(),'admin','0','前端控制台错误与后端异常日志'),
(114,'API 访问日志',6,'/admin/api_access','monitor/api_access/index','',1,'C','0','0','monitor:api_access:list','lucide:timer','2.114.',2,'admin',UTC_TIMESTAMP(),'admin','0','全局API访问明细与慢请求日志'),
(115,'通知中心',7,'/admin/notifications','monitor/notifications/index','',1,'C','0','0','monitor:notification:list','lucide:bell','2.115.',2,'admin',UTC_TIMESTAMP(),'admin','0','系统告警通知中心'),
(500,'操作日志',8,'/admin/operlog','monitor/operlog/index','',1,'C','0','0','monitor:operlog:list','form','2.500.',2,'admin',UTC_TIMESTAMP(),'admin','0','操作日志菜单'),
(501,'登录日志',9,'/admin/logininfor','monitor/logininfor/index','',1,'C','0','0','monitor:logininfor:list','logininfor','2.501.',2,'admin',UTC_TIMESTAMP(),'admin','0','登录日志菜单'),

-- 整站安全与风控中心
(3,'安全风控',30,'/admin/security',NULL,'',1,'M','0','0','','lucide:shield-alert','3.',NULL,'admin',UTC_TIMESTAMP(),'admin','0','整站风控管理系统顶级目录'),
(301,'整站风控中心',1,'center','security/index','',1,'C','0','0','sec:risk:view','lucide:shield-check','3.301.',3,'admin',UTC_TIMESTAMP(),'admin','0','IP守卫/蜜罐/WORM审计/Turnstile');

INSERT IGNORE INTO `sys_role_menu` (`role_id`,`menu_id`) VALUES
(1,1000),(1,1001),(1,1002),(1,1003),(1,1004),(1,1005),
(1,1),(1,100),(1,101),(1,102),(1,103),(1,104),(1,105),(1,106),(1,107),
(1,2),(1,109),(1,110),(1,111),(1,112),(1,113),(1,114),(1,115),(1,500),(1,501),
(1,3),(1,301);

INSERT IGNORE INTO `sys_dict_type` (`create_time`,`update_time`,`remark`,`dict_id`,`dict_name`,`dict_type`,`status`,`create_by`,`update_by`) VALUES
('2026-10-22 00:00:00','2026-10-22 00:00:00','系统开关列表',1,'系统开关','sys_normal_disable','0','system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','系统是否列表',2,'系统是否','sys_yes_no','0','system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','通知类型列表',3,'通知类型','sys_notice_type','0','system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','通知状态列表',4,'通知状态','sys_notice_status','0','system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','菜单状态列表',5,'菜单状态','sys_show_hide','0','system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','用户性别列表',6,'用户性别','sys_user_sex','0','system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','操作类型列表',7,'操作类型','sys_oper_type','0','system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','登录状态列表',8,'系统状态','sys_common_status','0','system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','任务状态列表',9,'任务状态','sys_job_status','0','system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','任务分组列表',10,'任务分组','sys_job_group','0','system','system');

INSERT IGNORE INTO `sys_dict_data` (`create_time`,`update_time`,`remark`,`dict_data`,`dict_sort`,`dict_label`,`dict_value`,`css_class`,`list_class`,`is_default`,`status`,`dict_type_dict_id`,`create_by`,`update_by`) VALUES
('2026-10-22 00:00:00','2026-10-22 00:00:00','正常状态',1,1,'正常','0',NULL,'primary','N','0',1,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','停用状态',2,2,'停用','1',NULL,'danger','N','0',1,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','系统默认是',3,1,'是','Y',NULL,'primary','N','0',2,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','系统默认否',4,2,'否','N',NULL,'danger','N','0',2,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','通知',5,1,'通知','1',NULL,'warning','N','0',3,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','公告',6,2,'公告','2',NULL,'success','N','0',3,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','正常状态',7,1,'正常','0',NULL,'primary','N','0',4,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','关闭状态',8,2,'关闭','1',NULL,'danger','N','0',4,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','显示菜单',9,1,'显示','0',NULL,'primary','N','0',5,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','隐藏菜单',10,2,'隐藏','1',NULL,'danger','N','0',5,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','性别男',11,1,'男','0',NULL,'default','N','0',6,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','',12,2,'女','1',NULL,'default','N','0',6,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','',13,3,'未知','2',NULL,'default','N','0',6,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','其他操作',14,1,'其他','1','','default','N','0',7,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','插入操作',15,2,'插入','2',NULL,'primary','N','0',7,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','更新操作',16,3,'更新','3',NULL,'success','N','0',7,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','删除操作',17,4,'删除','4',NULL,'danger','N','0',7,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','授权操作',18,5,'授权','5',NULL,'info','N','0',7,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','导出操作',19,6,'导出','6',NULL,'primary','N','0',7,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','导入操作',20,7,'导入','7',NULL,'success','N','0',7,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','强退操作',21,8,'强退','8',NULL,'info','N','0',7,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','清除操作',22,9,'清除','9',NULL,'danger','N','0',7,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','正常状态',23,1,'成功','0',NULL,'primary','N','0',8,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','停用状态',24,2,'失败','1',NULL,'danger','N','0',8,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','正常状态',25,1,'正常','0',NULL,'primary','N','0',9,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','停用状态',26,2,'暂停','1',NULL,'danger','N','0',9,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','默认分组',27,1,'默认','DEFAULT',NULL,'default','N','0',10,'system','system'),
('2026-10-22 00:00:00','2026-10-22 00:00:00','系统分组',28,2,'系统','SYSTEM',NULL,'default','N','0',10,'system','system');


-- 防篡改安全审计链头与检查点表
CREATE TABLE IF NOT EXISTS `sec_audit_chain_head` (
  `id` tinyint unsigned NOT NULL,
  `last_seq_no` bigint unsigned NOT NULL DEFAULT 0,
  `last_hash` varchar(64) NOT NULL DEFAULT '',
  `pruned_seq_no` bigint unsigned NOT NULL DEFAULT 0,
  `pruned_hash` varchar(64) NOT NULL DEFAULT '',
  `update_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='安全审计防篡改哈希链单行锁头表';

CREATE TABLE IF NOT EXISTS `sec_audit_checkpoint` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `kind` varchar(24) NOT NULL DEFAULT 'batch' COMMENT 'batch|hourly_checkpoint',
  `start_seq` bigint unsigned NOT NULL DEFAULT 0,
  `end_seq` bigint unsigned NOT NULL DEFAULT 0,
  `record_count` int unsigned NOT NULL DEFAULT 0,
  `root_hash` varchar(64) NOT NULL DEFAULT '',
  `file_sha256` varchar(64) NOT NULL DEFAULT '',
  `object_key` varchar(512) NOT NULL DEFAULT '',
  `object_size` bigint unsigned NOT NULL DEFAULT 0,
  `etag` varchar(128) NOT NULL DEFAULT '',
  `retention_until` datetime(3) NULL DEFAULT NULL,
  `status` varchar(24) NOT NULL DEFAULT 'shipped' COMMENT 'shipped|failed|verified',
  `error_msg` varchar(500) NOT NULL DEFAULT '',
  `shipped_at` datetime(3) NULL DEFAULT NULL,
  `verified_at` datetime(3) NULL DEFAULT NULL,
  `create_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_sec_audit_cp_kind_time` (`kind`, `create_time`),
  KEY `idx_sec_audit_cp_seq` (`start_seq`, `end_seq`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='安全审计异地WORM归档批次与每小时哈希锚点表';
INSERT IGNORE INTO `sec_audit_chain_head` (`id`, `last_seq_no`, `last_hash`) VALUES (1, 0, '');


-- 整站安全与风控中心表
CREATE TABLE IF NOT EXISTS `sec_ip_list` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `list_type` varchar(16) NOT NULL DEFAULT 'ban' COMMENT 'ban|whitelist|challenge',
  `subject_type` varchar(16) NOT NULL DEFAULT 'ip' COMMENT 'ip|cidr|asn|device_fp',
  `subject_value` varchar(128) NOT NULL,
  `scope` varchar(32) NOT NULL DEFAULT 'global' COMMENT 'global|admin|webhook',
  `source` varchar(32) NOT NULL DEFAULT 'manual' COMMENT 'manual|honeypot|decoy_admin|canary_key|scan_404|webhook_probe|auth_brute|redeem_brute|path_traversal|scanner_ua|subnet_synergy|antifraud',
  `reason` varchar(500) NOT NULL DEFAULT '',
  `score` int NOT NULL DEFAULT 0,
  `level` tinyint NOT NULL DEFAULT 1,
  `expires_at` datetime(3) NULL DEFAULT NULL COMMENT 'NULL 表示永久',
  `cf_sync_status` varchar(24) NOT NULL DEFAULT 'none' COMMENT 'none|pending_push|synced|pending_remove|removed|failed',
  `cf_operation_id` varchar(64) NOT NULL DEFAULT '',
  `cf_operation_kind` varchar(16) NOT NULL DEFAULT '',
  `cf_operation_account_id` varchar(64) NOT NULL DEFAULT '',
  `cf_operation_list_id` varchar(64) NOT NULL DEFAULT '',
  `cf_item_id` varchar(128) NOT NULL DEFAULT '',
  `cf_last_error` varchar(500) NOT NULL DEFAULT '',
  `cf_synced_at` datetime(3) NULL DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT 1,
  `operator_id` int NULL DEFAULT NULL,
  `operator_name` varchar(64) NOT NULL DEFAULT '',
  `create_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sec_ip_list_subject` (`list_type`, `subject_type`, `subject_value`, `scope`),
  KEY `idx_sec_ip_list_active` (`list_type`, `expires_at`),
  KEY `idx_sec_ip_list_cf_sync` (`cf_sync_status`, `update_time`),
  KEY `idx_sec_ip_list_source` (`source`, `create_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='整站风控黑白名单与自动封禁表';

CREATE TABLE IF NOT EXISTS `sec_policy_rule` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `code` varchar(64) NOT NULL,
  `name` varchar(128) NOT NULL,
  `category` varchar(32) NOT NULL COMMENT 'honeypot|scan_404|webhook|auth|enum|protocol|subnet|antifraud',
  `mode` varchar(16) NOT NULL DEFAULT 'observe' COMMENT 'observe|enforce|disabled',
  `priority` int NOT NULL DEFAULT 100,
  `match_json` json NULL,
  `score_delta` int NOT NULL DEFAULT 30,
  `window_sec` int NOT NULL DEFAULT 60,
  `threshold` int NOT NULL DEFAULT 1,
  `action_json` json NULL,
  `description` varchar(500) NOT NULL DEFAULT '',
  `enabled` tinyint(1) NOT NULL DEFAULT 1,
  `version` int unsigned NOT NULL DEFAULT 1,
  `create_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sec_policy_rule_code` (`code`),
  KEY `idx_sec_policy_rule_mode` (`enabled`, `mode`, `priority`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='整站风控评分与处置规则表';

CREATE TABLE IF NOT EXISTS `sec_honeypot_rule` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(128) NOT NULL,
  `kind` varchar(24) NOT NULL COMMENT 'path_trap|decoy_admin|robots_bait|canary_key',
  `pattern` varchar(255) NOT NULL,
  `match_mode` varchar(16) NOT NULL DEFAULT 'prefix' COMMENT 'exact|prefix|contains',
  `response_mode` varchar(24) NOT NULL DEFAULT 'fake_404' COMMENT 'fake_404|fake_env|decoy_login|tarpit',
  `action` varchar(24) NOT NULL DEFAULT 'instant_ban' COMMENT 'instant_ban|perm_ban|score_only',
  `ban_seconds` int NOT NULL DEFAULT 86400,
  `decoy_body` mediumtext NULL,
  `enabled` tinyint(1) NOT NULL DEFAULT 1,
  `hit_count` bigint unsigned NOT NULL DEFAULT 0,
  `last_hit_at` datetime(3) NULL DEFAULT NULL,
  `create_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sec_honeypot_kind_pattern` (`kind`, `pattern`),
  KEY `idx_sec_honeypot_enabled` (`enabled`, `kind`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='整站蜜罐路径、假后台、robots诱饵与金丝雀Key规则表';

CREATE TABLE IF NOT EXISTS `sec_risk_incident` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `dedup_key` varchar(160) NOT NULL DEFAULT '',
  `settlement_key` varchar(64) NULL DEFAULT NULL,
  `severity` varchar(16) NOT NULL DEFAULT 'high' COMMENT 'critical|high|medium|low',
  `category` varchar(40) NOT NULL COMMENT 'honeypot|decoy_admin|canary_key|webhook_probe|circuit_breaker|ledger_burst|audit_integrity',
  `subject_type` varchar(24) NOT NULL DEFAULT 'ip' COMMENT 'ip|admin|user',
  `subject_value` varchar(160) NOT NULL DEFAULT '',
  `title` varchar(200) NOT NULL,
  `summary` varchar(1000) NOT NULL DEFAULT '',
  `evidence_json` json NULL,
  `status` varchar(24) NOT NULL DEFAULT 'open' COMMENT 'open|hold_review|approved|rejected|resolved|false_positive',
  `occurrences` bigint unsigned NOT NULL DEFAULT 1,
  `first_seen_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `last_seen_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `handled_by` int NULL DEFAULT NULL,
  `handled_name` varchar(64) NOT NULL DEFAULT '',
  `handled_remark` varchar(500) NOT NULL DEFAULT '',
  `handled_at` datetime(3) NULL DEFAULT NULL,
  `create_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_sec_incident_status_time` (`status`, `last_seen_at`),
  KEY `idx_sec_incident_category` (`category`, `status`, `last_seen_at`),
  KEY `idx_sec_incident_dedup` (`dedup_key`, `status`),
  UNIQUE KEY `uk_sec_incident_settlement` (`settlement_key`),
  KEY `idx_sec_incident_subject` (`subject_type`, `subject_value`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='整站安全风险与资金反欺诈事件工单表';

CREATE TABLE IF NOT EXISTS `sec_config` (
  `config_key` varchar(80) NOT NULL,
  `config_value` mediumtext NOT NULL,
  `description` varchar(255) NOT NULL DEFAULT '',
  `update_by` varchar(64) NOT NULL DEFAULT '',
  `create_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`config_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='整站风控引擎、Cloudflare联防、RustFS归档与反欺诈配置表';

-- 整站风控默认策略、蜜罐与配置（含本机 127.0.0.1 / ::1 硬白名单防误封）
INSERT IGNORE INTO `sec_policy_rule` (`code`, `name`, `category`, `mode`, `priority`, `match_json`, `score_delta`, `window_sec`, `threshold`, `action_json`, `description`, `enabled`) VALUES
('honeypot_static_trap', '静态漏扫路径蜜罐', 'honeypot', 'enforce', 10, '{"kind":"path_trap"}', 100, 3600, 1, '{"banSeconds":86400,"pushCF":true,"tarpit":true}', '命中 /.env、/wp-login.php、/.git 等敏感路径陷阱立即封禁', 1),
('honeypot_decoy_admin', '假后台登录诱捕', 'honeypot', 'enforce', 11, '{"kind":"decoy_admin"}', 100, 3600, 1, '{"banSeconds":604800,"pushCF":true,"recordCreds":true}', '向假后台提交账号密码后抓取特征并封禁 7 天', 1),
('honeypot_robots_bait', 'robots.txt 爬虫陷阱', 'honeypot', 'enforce', 12, '{"kind":"robots_bait"}', 100, 3600, 1, '{"banSeconds":86400,"pushCF":true}', '抓取 robots.txt 诱饵接口直接封禁', 1),
('honeypot_canary_key', '金丝雀 API Key 触发', 'honeypot', 'enforce', 5, '{"kind":"canary_key"}', 100, 86400, 1, '{"banSeconds":0,"permanent":true,"pushCF":true,"severity":"critical"}', '调用埋点金丝雀 Key 立即永久拉黑并生成高危工单', 1),
('path_traversal_guard', '路径穿越与控制字符探测', 'protocol', 'enforce', 25, '{"signal":"path_traversal"}', 40, 300, 2, '{"banSeconds":3600,"pushCF":false}', '连续 2 次路径穿越探测自动封禁 1 小时', 1),
('scanner_ua_probe', '高危扫描器 UA 特征', 'protocol', 'enforce', 30, '{"uaKeywords":["sqlmap","nuclei","nikto","acunetix","zgrab","masscan","dirsearch","gobuster","wpscan","havij","nessus","openvas"]}', 80, 3600, 1, '{"banSeconds":86400,"pushCF":true}', '识别常见自动化漏扫工具 UA 直接拦截并封禁', 1),
('scan_404_cardinality', '高频 404 独立路径扫描', 'scan_404', 'observe', 40, '{"exemptPrefixes":["/assets/","/upload/","/.well-known/"],"highRiskExts":[".php",".asp",".aspx",".jsp",".bak",".sql",".env",".git"]}', 40, 60, 12, '{"banSeconds":3600,"pushCF":true}', '60 秒内命中 >=12 个不同不存在路径，默认观察模式', 1),
('auth_brute_enum', '登录批量撞库枚举', 'auth', 'observe', 50, '{"targets":["admin_login"]}', 50, 300, 5, '{"banSeconds":3600,"pushCF":false}', '5 分钟内认证失败累计 >=5 次，默认观察模式', 1),
('subnet_24_synergy', '同 /24 网段肉鸡协同升级', 'subnet', 'observe', 60, '{"prefixV4":24,"prefixV6":48}', 60, 600, 5, '{"challengeSeconds":7200,"pushCF":false}', '10 分钟内同 /24 网段 >=5 个 IP 被自动封禁，升级人机验证', 1);

INSERT IGNORE INTO `sec_honeypot_rule` (`name`, `kind`, `pattern`, `match_mode`, `response_mode`, `action`, `ban_seconds`, `decoy_body`, `enabled`) VALUES
('环境文件 .env', 'path_trap', '/.env', 'prefix', 'fake_env', 'instant_ban', 86400, NULL, 1),
('Git 配置泄露探测', 'path_trap', '/.git/', 'prefix', 'tarpit', 'instant_ban', 86400, NULL, 1),
('WordPress 登录探测', 'path_trap', '/wp-login.php', 'exact', 'tarpit', 'instant_ban', 86400, NULL, 1),
('phpMyAdmin 探测', 'path_trap', '/phpmyadmin', 'prefix', 'tarpit', 'instant_ban', 86400, NULL, 1),
('WebShell 探测 shell.php', 'path_trap', '/shell.php', 'exact', 'tarpit', 'instant_ban', 604800, NULL, 1),
('假后台入口 /manage/login', 'decoy_admin', '/manage/login', 'exact', 'decoy_login', 'instant_ban', 604800, NULL, 1),
('假后台入口 /admin.php', 'decoy_admin', '/admin.php', 'exact', 'decoy_login', 'instant_ban', 604800, NULL, 1),
('Robots 诱饵数据库转储', 'robots_bait', '/api/v1/debug/db-dump', 'prefix', 'fake_404', 'instant_ban', 86400, NULL, 1);

INSERT IGNORE INTO `sec_config` (`config_key`, `config_value`, `description`, `update_by`) VALUES
('engine_config', '{"enabled":true,"defaultMode":"hybrid","maxAutoBan5m":200,"circuitBreakerActive":false,"tarpitEnabled":true,"tarpitMaxConcurrent":150,"tarpitDurationSec":12,"robotsBaitEnabled":true,"hardWhitelistIps":["127.0.0.1","::1"]}', '整站风控引擎开关、熔断阈值、焦油坑槽位与不可封禁硬白名单', 'system'),
('cf_sync_config', '{"enabled":false,"accountId":"","apiToken":"","listIdV4":"","listIdV6":"","maxListItems":8000,"syncIntervalSec":5,"autoPushMinBanSec":3600}', 'Cloudflare Account Custom List 双向自动联防配置', 'system'),
('rustfs_worm_config', '{"enabled":false,"endpoint":"","region":"us-east-1","bucket":"terax-sec-audit","accessKey":"","secretKey":"","useSSL":true,"retentionDays":90,"lifecycleDays":95,"batchIntervalSec":300,"batchMaxRows":500,"prefix":"audit"}', 'RustFS/S3 异地 WORM 安全审计归档配置', 'system'),
('turnstile_global_config', '{"enabled":false,"siteKey":"","secretKey":"","allowedHostnames":["localhost","127.0.0.1"],"enforceAdminLoginFailCount":2,"replayProtectionSec":300}', '全站统一 Cloudflare Turnstile 校验配置', 'system'),
('antifraud_config', '{"enabled":true,"ledgerBurstWindowMin":5,"ledgerBurstMaxOps":8}', '风控通用阈值配置', 'system');
