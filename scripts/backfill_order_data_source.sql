-- ============================================================================
-- 把能确证的「演示/造数」订单回填成 data_source = 'DEMO'
--
-- 为什么需要单独跑，而不是写进 00008 迁移：迁移只管结构，数据判定属于治理动作，
-- 需要可复核、可回滚、可 dry-run。下面每条规则都附了「凭什么这么判」。
--
-- 用法（先看数，再改；两条 UPDATE 都可重复执行，条件里都带 data_source='REAL'）：
--   1) 只查不改：  mysql ... < scripts/backfill_order_data_source.sql
--   2) 真正执行：  把文件末尾的 BEGIN/UPDATE 段落取消注释后再跑
-- ============================================================================

-- ---------------------------------------------------------------------------
-- 规则 1：种子脚本标记
-- cmd/seeddemo 建单时把 notes 写成 'demo-seed'。这是最硬的证据，直接命中。
-- ---------------------------------------------------------------------------
SELECT 'R1 seeds' AS rule,
       COUNT(*) AS will_mark,
       MIN(created_at) AS first_at,
       MAX(created_at) AS last_at
FROM recycling_orders
WHERE data_source = 'REAL' AND notes = 'demo-seed';

-- ---------------------------------------------------------------------------
-- 规则 2：核销码过期时间早于创建时间
--
-- 为什么这是硬证据：建单路径（recycling_service.CreateOrder / RenewVerifyCode）
-- 一律写 expiresAt = now + 10min，物理上不可能出现 expires < created。
-- 实测 2026-12-27 的 18 单超时单里有 10 单是 created_at - 30min，
-- 只可能来自手工 SQL 或压测脚本「把过期时间往前拨来伪造超时」。
-- 这类行无论来源如何，它的时间戳本身就自相矛盾，不能当业务事实读。
-- ---------------------------------------------------------------------------
SELECT 'R2 time inversion' AS rule,
       COUNT(*) AS will_mark,
       MIN(created_at) AS first_at,
       MAX(created_at) AS last_at
FROM recycling_orders
WHERE data_source = 'REAL' AND verify_code_expires_at < created_at;

-- ---------------------------------------------------------------------------
-- 规则 3：超时任务改写过 notes 的那批
--
-- 仅规则 1/2 能覆盖 8 单中的 0 单（它们时间戳正常、notes 已被改写），
-- 这 8 单的来源在库里已不可判定。这里**故意不猜**：
-- 宁可让 8 单留在 REAL 里，也不要用「时间集中 + 未归属」这类旁证去改数据。
-- 旁证能写进报告，不能写进 data_source —— 后者是可被引用的字段。
-- ---------------------------------------------------------------------------
SELECT 'R3 unknown' AS rule, COUNT(*) AS left_as_real
FROM recycling_orders
WHERE data_source = 'REAL'
  AND notes = '超时未核销，系统自动关闭'
  AND verify_code_expires_at >= created_at;

-- ============================================================================
-- 下面两条是真正的写操作。默认注释掉：先看清上面三行数，再手动放开。
-- ============================================================================
-- START TRANSACTION;
--
-- UPDATE recycling_orders
--    SET data_source = 'DEMO'
--  WHERE data_source = 'REAL' AND notes = 'demo-seed';
--
-- UPDATE recycling_orders
--    SET data_source = 'DEMO'
--  WHERE data_source = 'REAL' AND verify_code_expires_at < created_at;
--
-- COMMIT;
--
-- 回滚（把 DEMO 全部退回 REAL）：
--   UPDATE recycling_orders SET data_source = 'REAL' WHERE data_source = 'DEMO';
