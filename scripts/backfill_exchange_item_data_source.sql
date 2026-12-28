-- backfill_exchange_item_data_source.sql
--
-- 用途：给存量 exchange_items 标记数据来源，并把「[演示] 」从商品名里摘掉。
--
-- 为什么两件事要一起做：
--   00010 之前的演示商品靠名字前缀「[演示] 」当标记，而这串前缀本身就是用户看到的
--   商品名 —— C 端 /mall 首屏 7 件全叫「[演示] 再生塑料钥匙扣」，商城在用户眼里是假的。
--   现在来源落在 data_source 列，名字回归纯文案，C 端用「示例」角标表达同一件事。
--   只打标不去前缀，用户看到的还是「[演示] xxx」；只去前缀不打标，演示商品就被洗成真货。
--
-- 判定规则（可辩护，不猜）：
--   R1  name LIKE '[演示]%'                      —— 造数脚本的显式前缀，直接可判
--   R2  name LIKE '%（字段验证）%'                —— 建表/字段验证时留下的行（已下架）
--   R3  其余一律按 REAL（默认值），不猜、不回填。
--
-- 默认 dry-run：先看 SELECT 结果，确认行数与商品，再手工执行 UPDATE。

-- ── 步骤 1：现状盘点（read-only）────────────────────────────────────────
SELECT id, name, is_active, stock_quantity,
       CASE
         WHEN name LIKE '[演示]%' THEN 'R1 前缀'
         WHEN name LIKE '%（字段验证）%' THEN 'R2 字段验证'
         WHEN data_source = 'DEMO' THEN '已标记'
         ELSE 'REAL（不动）'
       END AS verdict
FROM exchange_items
ORDER BY id;

-- ── 步骤 2：打标（去掉注释再执行）──────────────────────────────────────
-- UPDATE exchange_items
--    SET data_source = 'DEMO'
--  WHERE data_source = 'REAL'
--    AND (name LIKE '[演示]%' OR name LIKE '%（字段验证）%');

-- ── 步骤 3：摘前缀（去掉注释再执行；只动已标 DEMO 的行）────────────────
--
-- 必须用 CHAR_LENGTH，不能用 LENGTH：
--   LENGTH('[演示] ') 在 utf8mb4 下返回**字节数**（4 + 3 + 3 + 1 = 11），
--   而 SUBSTRING 按**字符**计，11 个字符早已越过名字末尾 —— 实测把 9 行
--   中文商品名整段截成 ''／「（字段验证）」，只能按 seeddemo 清单逐条写回。
--   同类坑：判断「前缀有几个字符」只能用 CHAR_LENGTH。
-- UPDATE exchange_items
--    SET name = TRIM(SUBSTRING(name, CHAR_LENGTH('[演示] ') + 1))
--  WHERE data_source = 'DEMO'
--    AND name LIKE '[演示] %';

-- ── 步骤 4：核验（演示商品的接口必须仍返回、且带 DEMO）─────────────────
SELECT data_source, COUNT(*) AS items FROM exchange_items GROUP BY data_source;
