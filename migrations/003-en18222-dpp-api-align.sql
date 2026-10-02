-- S-B: EN 18222:2026 DPP API alignment
-- Add product_id (GTIN per EN 18219) and registry_id (EC registry assignment) columns.
ALTER TABLE batch_passports
ADD COLUMN product_id VARCHAR(20) NOT NULL DEFAULT '' AFTER product_name,
ADD COLUMN registry_id VARCHAR(64) NOT NULL DEFAULT '' AFTER product_id;

CREATE INDEX idx_batch_passports_product_id ON batch_passports(product_id);
