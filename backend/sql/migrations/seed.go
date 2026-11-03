//go:build ignore
// +build ignore

package main

import (
	"log"
	"os"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "root:@tcp(localhost:3306)/plastic_chain?charset=utf8mb4&parseTime=True&loc=Local"
	}

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	sql := `
CREATE TABLE IF NOT EXISTS users (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    open_id         VARCHAR(64) NOT NULL,
    session_key     VARCHAR(128),
    nickname        VARCHAR(64) NOT NULL DEFAULT '',
    avatar_url      VARCHAR(255) NOT NULL DEFAULT '',
    mobile_encrypted VARCHAR(128),
    student_id_encrypted VARCHAR(64),
    carbon_level    ENUM('BRONZE','SILVER','GOLD','DIAMOND') DEFAULT 'BRONZE',
    points_balance  INT NOT NULL DEFAULT 0,
    total_recycled_kg DECIMAL(10,2) NOT NULL DEFAULT 0.00,
    total_recycled_count INT NOT NULL DEFAULT 0,
    status          ENUM('ACTIVE','FROZEN','DELETED') DEFAULT 'ACTIVE',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE INDEX uk_open_id (open_id),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS carbon_accounts (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id             BIGINT UNSIGNED NOT NULL,
    total_recycled_kg   DECIMAL(10,2) NOT NULL DEFAULT 0.00,
    total_carbon_reduction_kg DECIMAL(10,2) NOT NULL DEFAULT 0.00,
    cycles_completed    INT NOT NULL DEFAULT 0,
    badge_level         ENUM('BRONZE','SILVER','GOLD','DIAMOND') DEFAULT 'BRONZE',
    level_progress      INT NOT NULL DEFAULT 0,
    last_activity_at    DATETIME,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE INDEX uk_user_id (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS points_transactions (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id         BIGINT UNSIGNED NOT NULL,
    amount          INT NOT NULL,
    balance_after   INT NOT NULL,
    type            ENUM('EARN','SPEND','RETURN','ADJUST','VOID') NOT NULL,
    source_type     ENUM('RECYCLE','EXCHANGE','RETURN','ADMIN_ADJUST') NOT NULL,
    source_id       VARCHAR(64) NOT NULL,
    description     VARCHAR(255) NOT NULL DEFAULT '',
    status          ENUM('AWAITING','CREDITED','SPENT','RETURNED','VOIDED') DEFAULT 'AWAITING',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_user_id (user_id),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS recycling_orders (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id             BIGINT UNSIGNED NOT NULL,
    recovery_point_id   BIGINT UNSIGNED NOT NULL,
    material_type       ENUM('LDPE','HDPE','PET','PP','PE','OTHER') NOT NULL,
    est_weight_kg       DECIMAL(6,2) NOT NULL,
    actual_weight_kg    DECIMAL(6,2),
    pollution_level     ENUM('CLEAN','LIGHTLY','HEAVY') NOT NULL DEFAULT 'CLEAN',
    ai_confidence       DECIMAL(4,3),
    carbon_reduction_kg DECIMAL(10,4) NOT NULL DEFAULT 0.0000,
    pending_points      INT NOT NULL DEFAULT 0,
    verification_code   VARCHAR(16) NOT NULL,
    verify_code_expires_at DATETIME NOT NULL,
    status              ENUM('PENDING_VERIFY','VERIFIED','REJECTED','CANCELLED') DEFAULT 'PENDING_VERIFY',
    verified_at         DATETIME,
    verified_by         BIGINT UNSIGNED,
    image_url           VARCHAR(255),
    notes               VARCHAR(255) DEFAULT '',
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_user_id (user_id),
    INDEX idx_recovery_point_id (recovery_point_id),
    INDEX idx_status (status),
    INDEX idx_verify_code (verification_code),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS products (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    unique_code         VARCHAR(20) NOT NULL UNIQUE,
    production_batch_id BIGINT UNSIGNED NOT NULL,
    parent_product_id   BIGINT UNSIGNED,
    material_type       ENUM('LDPE','HDPE','MIXED') NOT NULL,
    product_name        VARCHAR(100) NOT NULL,
    product_type        VARCHAR(50),
    weight_kg           DECIMAL(6,2) NOT NULL,
    carbon_reduction_kg DECIMAL(10,4) NOT NULL,
    cycles_completed    INT NOT NULL DEFAULT 1,
    qr_code_url         VARCHAR(255),
    status              ENUM('AVAILABLE','EXCHANGED','RETURNED','RECYCLING') DEFAULT 'AVAILABLE',
    exchange_order_id   BIGINT UNSIGNED,
    owner_user_id       BIGINT UNSIGNED,
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_production_batch (production_batch_id),
    INDEX idx_parent_product (parent_product_id),
    INDEX idx_status (status),
    INDEX idx_owner (owner_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS exchange_items (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    spu_id          INT UNSIGNED NOT NULL,
    sku_id          INT UNSIGNED NOT NULL,
    name            VARCHAR(100) NOT NULL,
    description     TEXT NOT NULL,
    main_image_url  VARCHAR(255),
    other_images    JSON,
    material        VARCHAR(100) DEFAULT '95%回收塑料+5%硅胶',
    required_points INT NOT NULL,
    stock_quantity  INT NOT NULL DEFAULT 0,
    is_active       BOOLEAN DEFAULT TRUE,
    sort_order      INT DEFAULT 0,
    category        ENUM('OFFICE','HOME','ART','LIMITED') DEFAULT 'OFFICE',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_spu (spu_id),
    INDEX idx_sku (sku_id),
    INDEX idx_category (category),
    INDEX idx_active_stock (is_active, stock_quantity)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS exchange_orders (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    order_no            VARCHAR(32) NOT NULL UNIQUE,
    user_id             BIGINT UNSIGNED NOT NULL,
    item_id             BIGINT UNSIGNED NOT NULL,
    quantity            INT NOT NULL DEFAULT 1,
    points_spent        INT NOT NULL,
    pickup_point_id     BIGINT UNSIGNED NOT NULL,
    status              ENUM('PENDING','PREPARING','READY_FOR_PICKUP','COMPLETED','CANCELLED','REFUNDED') DEFAULT 'PENDING',
    self_pickup_code    VARCHAR(16) NOT NULL,
    pickup_expiry_at    DATETIME,
    completed_at        DATETIME,
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_user (user_id),
    INDEX idx_item (item_id),
    INDEX idx_pickup_point (pickup_point_id),
    INDEX idx_self_pickup_code (self_pickup_code),
    INDEX idx_status (status),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS source_records (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    product_id      BIGINT UNSIGNED NOT NULL,
    stage           ENUM('RECYCLING','TRANSPORT','PRODUCTION','EXCHANGE','POSSESSION','RETURN','RECYCLING_AGAIN') NOT NULL,
    stage_data      JSON NOT NULL,
    operator        VARCHAR(100) DEFAULT 'SYSTEM',
    chain_tx_hash   VARCHAR(66),
    verified        BOOLEAN DEFAULT FALSE,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_product_id (product_id),
    INDEX idx_stage (stage),
    INDEX idx_chain_tx (chain_tx_hash),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS recovery_points (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name                VARCHAR(100) NOT NULL,
    address             VARCHAR(255) NOT NULL,
    lat                 DECIMAL(10,7) NOT NULL,
    lng                 DECIMAL(10,7) NOT NULL,
    manager_user_id     BIGINT UNSIGNED NOT NULL,
    contact_phone       VARCHAR(32) COMMENT 'M端管理员登录凭据（明文，按手机号登录）',
    opening_hours       VARCHAR(50) DEFAULT '08:00-20:00',
    status              ENUM('ACTIVE','INACTIVE','MAINTENANCE') DEFAULT 'ACTIVE',
    current_stock_kg    DECIMAL(10,2) NOT NULL DEFAULT 0.00,
    capacity_per_day_kg DECIMAL(6,2) DEFAULT 100.00,
    qr_code_url         VARCHAR(255),
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE INDEX uk_manager (manager_user_id),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS admin_users (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    username        VARCHAR(50) NOT NULL UNIQUE,
    password_hash   VARCHAR(128) NOT NULL,
    role            ENUM('SUPER_ADMIN','OPERATOR','DATA_ANALYST') NOT NULL,
    display_name    VARCHAR(50) NOT NULL,
    email           VARCHAR(100),
    phone_encrypted VARCHAR(64),
    status          ENUM('ACTIVE','FROZEN') DEFAULT 'ACTIVE',
    last_login_at   DATETIME,
    login_attempts  INT DEFAULT 0,
    lockout_until   DATETIME,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_username (username),
    INDEX idx_role (role),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sys_configs (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    config_key  VARCHAR(100) NOT NULL UNIQUE,
    config_value TEXT NOT NULL,
    config_type ENUM('STRING','NUMBER','BOOLEAN','JSON') DEFAULT 'STRING',
    description VARCHAR(255) DEFAULT '',
    updated_by  BIGINT UNSIGNED,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_config_key (config_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS carbon_coefficients (
    id                          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    material_type               ENUM('LDPE','HDPE','PET','PP') NOT NULL,
    recycle_reduction_factor    DECIMAL(6,4) NOT NULL DEFAULT 2.5200,
    transport_emission_factor   DECIMAL(6,4) NOT NULL DEFAULT 0.1000,
    processing_energy_factor    DECIMAL(6,4) NOT NULL DEFAULT 0.0500,
    grid_electricity_emission  DECIMAL(6,4) NOT NULL DEFAULT 0.5835,
    is_active                   BOOLEAN DEFAULT TRUE,
    effective_from              DATE NOT NULL DEFAULT '2025-01-01',
    effective_to                DATE,
    created_at                  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at                  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE INDEX uk_material_date (material_type, effective_from),
    INDEX idx_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Seed carbon coefficients
INSERT INTO carbon_coefficients (material_type, recycle_reduction_factor, transport_emission_factor, processing_energy_factor, grid_electricity_emission, is_active) VALUES
('LDPE', 2.5200, 0.1000, 0.0500, 0.5835, true),
('HDPE', 2.1800, 0.1000, 0.0500, 0.5835, true),
('PET', 2.3600, 0.1000, 0.0500, 0.5835, true);

-- Seed system configs
INSERT INTO sys_configs (config_key, config_value, config_type, description) VALUES
('points_per_kg_clean', '100', 'NUMBER', 'Clean soft plastic points per kg'),
('ai_recognition_limit_per_day', '5', 'NUMBER', 'Max AI recognitions per user per day'),
('points_cap_per_day', '500', 'NUMBER', 'Max points a user can earn per day'),
('self_pickup_expiry_hours', '168', 'NUMBER', 'Self-pickup code validity in hours'),
('verification_code_valid_minutes', '5', 'NUMBER', 'Verification QR code validity in minutes');
`

	result := db.Exec(sql)
	if result.Error != nil {
		log.Fatalf("Migration failed: %v", result.Error)
	}
	log.Println("Migration completed successfully")
}
