-- CO-5 回滚：删除新增列
ALTER TABLE carbon_coefficients
DROP COLUMN uncertainty_note,
DROP COLUMN boundary,
DROP COLUMN factor_unit,
DROP COLUMN source_name;
