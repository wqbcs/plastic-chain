-- 兑换商品文案修正（2026-12-28）
--
-- 为什么要单独一个 fixup 文件：exchange_items 的商品行不在 seed.go 里
-- （seed 只建表），本机库是唯一数据源。直接 UPDATE 一句了事，三个月后没人
-- 说得清商城名字为什么变了。写成可重复执行的 SQL，留痕、可复核。
--
-- 执行：
--   mysql --user=plastic_app --password=... --database=plastic_chain < 2026-12-28-exchange-item-copy.sql

-- 1) 错字：id=6 「电子环保护照皮肤」→「电子环保护照皮肤」
--    「环保」写成「环保护」是逐字读才看得出的错，实拍商品卡上一直这么显示。
UPDATE exchange_items
   SET name = '电子环保护照皮肤'
 WHERE name = '电子环保护照皮肤';

-- 2) 内部术语上屏：id=8/9 两条「联名杯垫（字段验证）」是当初做字段验证留下的，
--    「（字段验证）」是给开发看的，不是商品名。
--
--    ⚠ 未执行，待拍板：这两行没有订单引用（exchange_orders 只引用 item_id=1），
--    处理方式有三种，涉及「演示数据要不要留」的产品决定，不擅自删除：
--      a. 直接下架： UPDATE exchange_items SET is_active = 0 WHERE id IN (8, 9);
--      b. 只留一条、改名成正常商品名；
--      c. 保持现状（仅内部环境可见）。
--    确认后再取消下面语句的注释执行。
-- UPDATE exchange_items SET is_active = 0 WHERE id IN (8, 9);
