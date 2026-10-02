-- CO-5: 碳普惠方法学披露 — 扩展 carbon_coefficients 表
-- 添加披露字段，用于方法学页、预估卡片、第三方核验

ALTER TABLE carbon_coefficients
ADD COLUMN source_name VARCHAR(100) NOT NULL DEFAULT '' AFTER source_url,
ADD COLUMN factor_unit VARCHAR(32) NOT NULL DEFAULT 'kgCO₂e/kg' AFTER recycle_reduction_factor,
ADD COLUMN boundary TEXT NOT NULL DEFAULT '' AFTER standard_version,
ADD COLUMN uncertainty_note VARCHAR(255) NOT NULL DEFAULT '' AFTER boundary;

-- 默认值填充现有数据
UPDATE carbon_coefficients
SET source_name = CASE source
    WHEN 'TIANGONG' THEN '天工 LCA'
    WHEN 'IPCC' THEN 'IPCC 2021'
    ELSE '内置因子'
END,
factor_unit = 'kgCO₂e/kg',
boundary = '仅计入材料替代减排，不含运输与分拣能耗',
uncertainty_note = '±15%（基于行业平均值估算）'
WHERE source_name = '' OR source_name IS NULL;
