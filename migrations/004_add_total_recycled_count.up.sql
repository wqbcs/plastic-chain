-- 徽章 recycle_10/100 需要「核验通过的回收次数」。
-- 旧实现用 total_recycled_kg 判次数，10kg 的大件会被当成 10 次回收，语义错误。
-- 次数在 VerifyOrder 的事务里与重量原子累加，默认 0 兼容存量用户。
ALTER TABLE users ADD COLUMN total_recycled_count INT NOT NULL DEFAULT 0 AFTER total_recycled_kg;
