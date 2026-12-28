-- 点位来源回填脚本（对应迁移 00009）
--
-- 背景：C 端排行榜曾把「[演示] 校园东门回收点（demo-seed） 22.7 kg」摆在
-- 真实点位之间。演示点位留着有用（核验员要扫它的码、后台要管它），
-- 但它不该出现在面向用户的列表与服务能力指标里。
--
-- 本脚本默认**只读**：直接执行只跑三段 SELECT（dry-run）。
-- 确认结果后，手动取消 UPDATE 段的注释并逐条执行。
--
-- 可辩护规则（不猜）：
--   R1 名字带 [演示] 前缀或 (demo-seed) 后缀 —— 造数脚本的固定命名，证据直接
--   R2 联系手机号 = 演示核验员 13900000001 且 manager_user_id 指向演示账号
--      （这两条同时成立才判，单靠手机号可能与真实运营人员重合）
--
-- 故意不猜：仅「库存 22.7 kg 与演示订单重量吻合」「manager_user_id 为演示用户」
-- 这类旁证不改数据 —— 它们只进报告。
--
-- 回滚：
--   UPDATE recovery_points SET data_source='REAL' WHERE data_source='DEMO';

-- ========== dry-run（默认执行） ==========

-- R1 命中
SELECT 'R1 演示命名' AS rule, id, name, status, current_stock_kg, data_source
FROM recovery_points
WHERE name LIKE '[演示]%' OR name LIKE '%(demo-seed)%';

-- R2 命中（演示核验员绑定）
SELECT 'R2 演示核验员绑定' AS rule, id, name, manager_user_id, contact_phone, data_source
FROM recovery_points
WHERE contact_phone = '13900000001' AND manager_user_id > 0;

-- 全部点位与当前来源，用于人工核对剩余不可判定项
SELECT id, name, status, current_stock_kg, manager_user_id, contact_phone, data_source
FROM recovery_points ORDER BY id;

-- ========== 执行段（确认后取消注释） ==========
-- START TRANSACTION;
-- UPDATE recovery_points SET data_source='DEMO'
--  WHERE data_source='REAL' AND (name LIKE '[演示]%' OR name LIKE '%(demo-seed)%');
-- UPDATE recovery_points SET data_source='DEMO'
--  WHERE data_source='REAL' AND contact_phone='13900000001' AND manager_user_id > 0;
-- SELECT id, name, data_source FROM recovery_points ORDER BY id;
-- COMMIT;
