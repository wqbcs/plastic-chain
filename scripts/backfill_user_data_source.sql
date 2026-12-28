-- backfill_user_data_source.sql
--
-- 用途：把「巡检/自动化测试残留」与「演示造数」从真实用户里分出来。
--
-- 背景（实拍触发）：C 端 /leaderboard 首屏整屏是
--   「塑链用户-001 92 分」「塑链用户-001 92 分」「塑链用户8866 66 分」…
-- 它们是历次回归脚本、单测、手工巡检用 demo: 前缀登录时自动注册的账号，
-- 不是演示数据、也不是真人，却在激励榜上和真实用户并排站。
--
-- 判定规则（可辩护，不猜）：
--   R1  open_id LIKE 'demo:%'                     —— 巡检/单测用的演示登录前缀 → TEST
--   R2  open_id = 'demo_seed_user'                —— seeddemo 造的演示用户    → DEMO
--   R3  open_id = 'demo_seed_verifier'            —— seeddemo 造的演示核验员  → DEMO
--   R4  其余一律 REAL（默认值），不猜、不回填。
--
-- 注意 R1 与 R2/R3 的顺序：seeddemo 的 open_id 不以 'demo:' 开头（是 'demo_seed_user'），
-- 两组规则不重叠；若将来 seeddemo 改了命名，必须先跑 R2/R3 再跑 R1。
--
-- 默认 dry-run：先看 SELECT，确认行数，再手工执行 UPDATE。

-- ── 步骤 1：现状盘点（read-only）────────────────────────────────────────
SELECT
  CASE
    WHEN open_id = 'demo_seed_user' THEN 'R2 演示用户'
    WHEN open_id = 'demo_seed_verifier' THEN 'R3 演示核验员'
    WHEN open_id LIKE 'demo:%' THEN 'R1 测试残留'
    WHEN data_source = 'TEST' THEN '已标 TEST'
    WHEN data_source = 'DEMO' THEN '已标 DEMO'
    ELSE 'REAL（不动）'
  END AS verdict,
  COUNT(*) AS users
FROM users
GROUP BY verdict
ORDER BY users DESC;

-- ── 步骤 2：打标（去掉注释再执行）──────────────────────────────────────
-- UPDATE users SET data_source = 'TEST' WHERE data_source = 'REAL' AND open_id LIKE 'demo:%';
-- UPDATE users SET data_source = 'DEMO' WHERE data_source = 'REAL' AND open_id IN ('demo_seed_user', 'demo_seed_verifier');

-- ── 步骤 3：核验（C 端榜单应只剩 REAL + DEMO）──────────────────────────
SELECT data_source, COUNT(*) AS users FROM users GROUP BY data_source;

-- 榜单口径自查：这两条查询就是排行榜实际执行的 SQL 形状。
-- SELECT u.nickname, COALESCE(SUM(pt.amount), 0) AS score
--   FROM points_transactions pt JOIN users u ON u.id = pt.user_id
--  WHERE COALESCE(u.data_source, 'REAL') <> 'TEST'
--  GROUP BY pt.user_id ORDER BY score DESC LIMIT 10;
