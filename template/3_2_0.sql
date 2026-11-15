-- Codex CLI 聊天引擎字段
-- 创建时间：2026-11-16
-- 更新已有机器人实例库（新实例已包含在 robot.sql 中）
-- 默认值保持原 OpenAI 兼容行为

ALTER TABLE `global_settings`
  ADD COLUMN `chat_provider` VARCHAR(32) NOT NULL DEFAULT 'openai_compatible' COMMENT '聊天引擎: openai_compatible | codex_cli' AFTER `chat_ai_enabled`,
  ADD COLUMN `reasoning_effort` VARCHAR(32) DEFAULT '' COMMENT '推理强度: none/minimal/low/medium/high/xhigh/max' AFTER `chat_model`,
  ADD COLUMN `codex_sandbox` VARCHAR(32) DEFAULT 'read-only' COMMENT 'Codex沙箱: read-only | workspace-write' AFTER `reasoning_effort`;

ALTER TABLE `friend_settings`
  ADD COLUMN `chat_provider` VARCHAR(32) DEFAULT NULL COMMENT '聊天引擎覆盖，空则继承全局' AFTER `chat_ai_enabled`,
  ADD COLUMN `reasoning_effort` VARCHAR(32) DEFAULT NULL COMMENT '推理强度覆盖，空则继承全局' AFTER `chat_model`,
  ADD COLUMN `codex_sandbox` VARCHAR(32) DEFAULT NULL COMMENT 'Codex沙箱覆盖，空则继承全局' AFTER `reasoning_effort`;

ALTER TABLE `chat_room_settings`
  ADD COLUMN `chat_provider` VARCHAR(32) DEFAULT NULL COMMENT '聊天引擎覆盖，空则继承全局' AFTER `chat_ai_enabled`,
  ADD COLUMN `reasoning_effort` VARCHAR(32) DEFAULT NULL COMMENT '推理强度覆盖，空则继承全局' AFTER `chat_model`,
  ADD COLUMN `codex_sandbox` VARCHAR(32) DEFAULT NULL COMMENT 'Codex沙箱覆盖，空则继承全局' AFTER `reasoning_effort`;
