# 塑链・循环再生数字系统 — 数据库设计文档

## 文档信息

| 字段 | 内容 |
|------|------|
| **版本** | V1.0 |
| **修订日期** | 2026-07-26 |
| **适用产品** | 塑链・循环再生数字系统 V3.0（PRD终稿） |
| **对应架构** | 系统架构设计 V1.0 |
| **面向角色** | 后端开发、数据工程师、DBA |

---

## 一、整体数据架构

```
┌─────────────────────────────────────────────────────────────┐
│                     应用层（API/Gateway）                    │
├──────────┬──────────┬──────────┬──────────┬─────────────────┤
│ Go 后端  │ AI 服务  │ 管理后台 │ 小程序端 │    ...          │
├──────────┴──────────┴──────────┴──────────┴─────────────────┤
│                      数据访问层（ORM/DAO）                   │
├──────────────────┬──────────────────┬───────────────────────┤
│   MySQL 8.0      │   TDengine       │     Redis             │
│  （业务数据）     │   （时序数据）    │   （缓存/会话/限流）  │
└──────────────────┴──────────────────┴───────────────────────┘
```

---

## 二、ER 关系图（Mermaid classDiagram）

```mermaid
classDiagram
    %% 用户体系
    class User {
        +id UserID
        +open_id VARCHAR(64)
        +nickname VARCHAR(64)
        +avatar_url VARCHAR(255)
        +mobile_encrypted VARCHAR(128)
        +student_id_encrypted VARCHAR(64)
        +carbon_level ENUM('BRONZE','SILVER','GOLD')
        +points_balance INT DEFAULT 0
        +total_recycled_kg DECIMAL(10,2) DEFAULT 0
        +total_recycled_count INT DEFAULT 0
        +status ENUM('ACTIVE','FROZEN','DELETED')
        +created_at DATETIME
        +updated_at DATETIME
    }

    %% 碳账户
    class CarbonAccount {
        +id AccountID
        +user_id UserID
        +total_recycled_kg DECIMAL(10,2)
        +total_carbon_reduction_kg DECIMAL(10,2)
        +cycles_completed INT DEFAULT 0
        +badge_level ENUM('BRONZE','SILVER','GOLD')
        +last_activity_at DATETIME
        +updated_at DATETIME
    }

    %% 积分流水
    class PointsTransaction {
        +id TxID
        +user_id UserID
        +amount INT
        +balance_after INT
        +type ENUM('EARN','SPEND','RETURN','ADJUST','VOID')
        +source_type ENUM('RECYCLE','EXCHANGE','RETURN','ADMIN_ADJUST')
        +source_id VARCHAR(64)
        +description VARCHAR(255)
        +status ENUM('AWAITING','CREDITED','SPENT','RETURNED','VOIDED')
        +created_at DATETIME
    }

    %% 回收订单
    class RecyclingOrder {
        +id OrderID
        +user_id UserID
        +recovery_point_id RecoveryPointID
        +material_type ENUM('LDPE','HDPE','PET','PP','PE','OTHER')
        +est_weight_kg DECIMAL(6,2)
        +actual_weight_kg DECIMAL(6,2)
        +pollution_level ENUM('CLEAN','LIGHTLY','HEAVY')
        +ai_confidence DECIMAL(4,3)
        +carbon_reduction_kg DECIMAL(10,4)
        +pending_points INT
        +status ENUM('PENDING_VERIFY','VERIFIED','REJECTED','CANCELLED')
        +verification_code VARCHAR(16)
        +verified_at DATETIME
        +created_at DATETIME
    }

    %% 回收点
    class RecoveryPoint {
        +id RecoveryPointID
        +name VARCHAR(100)
        +address VARCHAR(255)
        +lat DECIMAL(10,7)
        +lng DECIMAL(10,7)
        +manager_id UserID
        +opening_hours VARCHAR(50)
        +status ENUM('ACTIVE','INACTIVE','MAINTENANCE')
        +current_stock_kg DECIMAL(10,2) DEFAULT 0
        +created_at DATETIME
    }

    %% 加工坊
    class Merchant {
        +id MerchantID
        +name VARCHAR(100)
        +contact VARCHAR(100)
        +address VARCHAR(255)
        +capacity_per_day_kg DECIMAL(6,2)
        +status ENUM('ACTIVE','INACTIVE')
        +created_at DATETIME
    }

    %% 原料批次
    class RawMaterialBatch {
        +id BatchID
        +recycling_order_ids JSON
        +total_weight_kg DECIMAL(10,2)
        +material_mix ENUM('MIXED','LDPE_ONLY','HDPE_ONLY')
        +status ENUM('COLLECTED','TRANSIT','PROCESSED')
        +sent_to_merchant_at DATETIME
        +created_at DATETIME
    }

    %% 生产批次
    class ProductionBatch {
        +id BatchID
        +merchant_id MerchantID
        +raw_material_batch_id BatchID
        +product_type VARCHAR(50)
        +quantity INT
        +process_method VARCHAR(100)
        +status ENUM('PLANNED','IN_PROGRESS','COMPLETED')
        +completed_at DATETIME
        +created_at DATETIME
    }

    %% 成品
    class Product {
        +id ProductID
        +unique_code VARCHAR(20) UNIQUE
        +production_batch_id BatchID
        +parent_product_id ProductID
        +material_type ENUM('LDPE','HDPE','MIXED')
        +product_name VARCHAR(100)
        +cycles_completed INT DEFAULT 1
        +status ENUM('AVAILABLE','EXCHANGED','RETURNED','RECYCLING')
        +weight_kg DECIMAL(6,2)
        +carbon_reduction_kg DECIMAL(10,4)
        +exchange_order_id OrderID
        +created_at DATETIME
        +updated_at DATETIME
    }

    %% 溯源履历
    class SourceRecord {
        +id RecordID
        +product_id ProductID
        +stage ENUM('RECYCLING','TRANSPORT','PRODUCTION','EXCHANGE','POSSESSION','RETURN','RECYCLING_AGAIN')
        +stage_data JSON
        +timestamp DATETIME
        +operator VARCHAR(100)
        +chain_tx_hash VARCHAR(66)
        +created_at DATETIME
    }

    %% 商品
    class ExchangeItem {
        +id ItemID
        +spu_id INT
        +sku_id INT
        +name VARCHAR(100)
        +description TEXT
        +main_image_url VARCHAR(255)
        +other_images JSON
        +material VARCHAR(100)
        +required_points INT
        +stock_quantity INT
        +min_points INT
        +max_points INT
        +is_active BOOLEAN
        +created_at DATETIME
    }

    %% 兑换订单
    class ExchangeOrder {
        +id OrderID
        +user_id UserID
        +item_id ItemID
        +quantity INT
        +points_spent INT
        +pickup_point_id RecoveryPointID
        +status ENUM('PENDING','PREPARING','READY_FOR_PICKUP','COMPLETED','CANCELLED','REFUNDED')
        +self_pickup_code VARCHAR(16)
        +created_at DATETIME
        +completed_at DATETIME
    }

    %% 归还订单
    class ReturnOrder {
        +id OrderID
        +user_id UserID
        +product_id ProductID
        +reason VARCHAR(255)
        +return_points INT
        +status ENUM('APPLIED','VERIFYING','APPROVED','REJECTED','COMPLETED')
        +verification_code VARCHAR(16)
        +verified_at DATETIME
        +created_at DATETIME
    }

    %% 管理员
    class AdminUser {
        +id AdminID
        +username VARCHAR(50) UNIQUE
        +password_hash VARCHAR(128)
        +role ENUM('SUPER_ADMIN','OPERATOR','DATA_ANALYST')
        +status ENUM('ACTIVE','FROZEN')
        +last_login_at DATETIME
        +created_at DATETIME
    }

    %% 系统配置
    class SysConfig {
        +id ConfigID
        +config_key VARCHAR(100) UNIQUE
        +config_value TEXT
        +description VARCHAR(255)
        +updated_at DATETIME
    }

    %% 碳核算系数
    class CarbonCoefficient {
        +id CoeffID
        +material_type ENUM('LDPE','HDPE','PET','PP')
        +recycle_reduction_factor DECIMAL(6,4)
        +transport_emission_factor DECIMAL(6,4)
        +processing_energy_factor DECIMAL(6,4)
        +is_active BOOLEAN
        +effective_from DATE
        +effective_to DATE
    }

    %% 关系
    User "1" --> "1" CarbonAccount : has
    User "1" --> "*" RecyclingOrder : submits
    User "1" --> "*" PointsTransaction : earns
    User "1" --> "*" ExchangeOrder : places
    User "1" --> "*" ReturnOrder : applies
    RecoveryPoint "1" --> "*" RecyclingOrder : receives
    RecoveryPoint "1" --> "1" User : managed_by
    RecyclingOrder "1" --> "1" RawMaterialBatch : feeds_into
    RawMaterialBatch "1" --> "1" ProductionBatch : produces
    ProductionBatch "1" --> "*" Product : generates
    Product "1" --> "*" SourceRecord : tracked_by
    Product "1" --> "1" ProductionBatch : from
    ExchangeOrder "1" --> "1" Product : exchanges
    ReturnOrder "1" --> "1" Product : returns
    ExchangeItem "1" --> "*" ExchangeOrder : ordered_in
    CarbonCoefficient "1" --> "*" RecyclingOrder : calculates
```

---

## 三、核心表详细设计

### 3.1 users — 用户表

```sql
CREATE TABLE users (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    open_id         VARCHAR(64) NOT NULL COMMENT '微信小程序openid',
    session_key     VARCHAR(128) COMMENT '微信session_key（加密存储）',
    nickname        VARCHAR(64) NOT NULL DEFAULT '',
    avatar_url      VARCHAR(255) NOT NULL DEFAULT '',
    mobile_encrypted VARCHAR(128) COMMENT 'AES-256-GCM加密手机号',
    student_id_encrypted VARCHAR(64) COMMENT 'AES-256-GCM加密学号',
    carbon_level    ENUM('BRONZE','SILVER','GOLD','DIAMOND') DEFAULT 'BRONZE' COMMENT '碳账户等级',
    points_balance  INT NOT NULL DEFAULT 0 COMMENT '当前可用积分',
    total_recycled_kg DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '累计回收重量(kg)',
    total_recycled_count INT NOT NULL DEFAULT 0 COMMENT '累计核验通过的回收次数（徽章 recycle_10/100 判据）',
    status          ENUM('ACTIVE','FROZEN','DELETED') DEFAULT 'ACTIVE',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX idx_open_id (open_id),
    INDEX idx_status (status),
    UNIQUE INDEX uk_open_id (open_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='用户表';
```

**关键字段说明：**
- `open_id`：微信唯一标识，唯一索引
- `mobile_encrypted`：AES-256-GCM加密，密钥从环境变量读取
- `carbon_level`：根据循环次数自动升级，影响积分倍率

### 3.2 carbon_accounts — 碳账户

```sql
CREATE TABLE carbon_accounts (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id             BIGINT UNSIGNED NOT NULL,
    total_recycled_kg   DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '累计回收重量',
    total_carbon_reduction_kg DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '累计碳减排量(kg CO₂)',
    cycles_completed    INT NOT NULL DEFAULT 0 COMMENT '循环次数',
    badge_level         ENUM('BRONZE','SILVER','GOLD','DIAMOND') DEFAULT 'BRONZE',
    level_progress      INT NOT NULL DEFAULT 0 COMMENT '当前等级进度百分比',
    last_activity_at    DATETIME COMMENT '最后活跃时间',
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    UNIQUE INDEX uk_user_id (user_id),
    INDEX idx_updated_at (updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='碳账户';
```

### 3.3 points_transactions — 积分流水表

```sql
CREATE TABLE points_transactions (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id         BIGINT UNSIGNED NOT NULL,
    amount          INT NOT NULL COMMENT '正数=获得，负数=消耗',
    balance_after   INT NOT NULL COMMENT '变动后余额',
    type            ENUM('EARN','SPEND','RETURN','ADJUST','VOID') NOT NULL,
    source_type     ENUM('RECYCLE','EXCHANGE','RETURN','ADMIN_ADJUST') NOT NULL,
    source_id       VARCHAR(64) NOT NULL COMMENT '关联业务ID',
    description     VARCHAR(255) NOT NULL DEFAULT '' COMMENT '描述',
    status          ENUM('AWAITING','CREDITED','SPENT','RETURNED','VOIDED') DEFAULT 'AWAITING',
    approved_by     BIGINT UNSIGNED COMMENT '审核人（人工调整时）',
    approved_at     DATETIME COMMENT '审核时间',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    
    INDEX idx_user_id (user_id),
    INDEX idx_source_id (source_id),
    INDEX idx_created_at (created_at),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='积分流水';
```

**业务规则：**
- 回收获得积分：状态从 `AWAITING` → `CREDITED`（需管理员核验）
- 兑换消耗积分：状态标记为 `SPENT`
- 归还返还积分：类型 `RETURN`，状态 `CREDITED`
- 积分永久有效，无过期时间

### 3.4 recycling_orders — 回收订单表

```sql
CREATE TABLE recycling_orders (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id             BIGINT UNSIGNED NOT NULL,
    recovery_point_id   BIGINT UNSIGNED NOT NULL,
    material_type       ENUM('LDPE','HDPE','PET','PP','PE','OTHER') NOT NULL,
    est_weight_kg       DECIMAL(6,2) NOT NULL COMMENT 'AI估算重量',
    actual_weight_kg    DECIMAL(6,2) COMMENT '实际核验重量',
    pollution_level     ENUM('CLEAN','LIGHTLY','HEAVY') NOT NULL DEFAULT 'CLEAN',
    ai_confidence       DECIMAL(4,3) COMMENT 'AI识别置信度',
    carbon_reduction_kg DECIMAL(10,4) NOT NULL DEFAULT 0.0000 COMMENT '计算碳减排量',
    pending_points      INT NOT NULL DEFAULT 0 COMMENT '待发放积分',
    verify_code         VARCHAR(16) NOT NULL COMMENT '核验码（动态二维码）',
    verify_code_expires_at DATETIME NOT NULL COMMENT '核验码过期时间',
    status              ENUM('PENDING_VERIFY','VERIFIED','REJECTED','CANCELLED') DEFAULT 'PENDING_VERIFY',
    verified_at         DATETIME COMMENT '核验通过时间',
    verified_by         BIGINT UNSIGNED COMMENT '核验管理员ID',
    notes               VARCHAR(255) DEFAULT '' COMMENT '备注',
    image_url           VARCHAR(255) COMMENT 'AI识别图片URL',
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX idx_user_id (user_id),
    INDEX idx_recovery_point_id (recovery_point_id),
    INDEX idx_status (status),
    INDEX idx_verify_code (verify_code),
    INDEX idx_created_at (created_at),
    INDEX idx_material_pollution (material_type, pollution_level)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='回收订单';
```

### 3.5 recovery_points — 回收点表

```sql
CREATE TABLE recovery_points (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name                VARCHAR(100) NOT NULL COMMENT '站点名称',
    address             VARCHAR(255) NOT NULL COMMENT '详细地址',
    lat                 DECIMAL(10,7) NOT NULL COMMENT '纬度',
    lng                 DECIMAL(10,7) NOT NULL COMMENT '经度',
    manager_user_id     BIGINT UNSIGNED NOT NULL COMMENT '管理员用户ID',
    contact_phone       VARCHAR(32) COMMENT 'M端管理员登录凭据（明文，按手机号登录）',
    opening_hours       VARCHAR(50) DEFAULT '08:00-20:00' COMMENT '开放时间',
    status              ENUM('ACTIVE','INACTIVE','MAINTENANCE') DEFAULT 'ACTIVE',
    current_stock_kg    DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '当前废塑库存重量',
    capacity_per_day_kg DECIMAL(6,2) DEFAULT 100.00 COMMENT '日处理能力',
    qr_code_url         VARCHAR(255) COMMENT '站点二维码',
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    UNIQUE INDEX uk_manager (manager_user_id),
    INDEX idx_status (status),
    SPATIAL INDEX idx_location (lat, lng)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='回收点';
```

### 3.6 merchants — 合作加工坊表

```sql
CREATE TABLE merchants (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name                VARCHAR(100) NOT NULL,
    contact_person      VARCHAR(50) NOT NULL,
    contact_phone_encrypted VARCHAR(64) COMMENT 'AES-256-GCM加密',
    address             VARCHAR(255) NOT NULL,
    license_no          VARCHAR(50) COMMENT '营业执照号',
    capacity_per_day_kg DECIMAL(6,2) NOT NULL DEFAULT 50.00 COMMENT '日产能(kg)',
    status              ENUM('ACTIVE','INACTIVE') DEFAULT 'ACTIVE',
    rating              DECIMAL(3,2) DEFAULT 5.00 COMMENT '评分',
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='合作加工坊';
```

### 3.7 raw_material_batches — 原料批次表

```sql
CREATE TABLE raw_material_batches (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    batch_code          VARCHAR(20) NOT NULL UNIQUE COMMENT '批次号 SL+YYYYMMDD+BBBB',
    recycling_order_ids JSON NOT NULL COMMENT '关联的回收订单ID列表',
    total_weight_kg     DECIMAL(10,2) NOT NULL COMMENT '总重量',
    material_mix        ENUM('MIXED','LDPE_ONLY','HDPE_ONLY','OTHER') DEFAULT 'MIXED',
    collection_point_id BIGINT UNSIGNED COMMENT '收集回收点',
    status              ENUM('COLLECTED','TRANSIT','PROCESSED') DEFAULT 'COLLECTED',
    sent_to_merchant_at DATETIME COMMENT '发往加工坊时间',
    merchant_id         BIGINT UNSIGNED COMMENT '接收的加工坊',
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX idx_batch_code (batch_code),
    INDEX idx_status (status),
    INDEX idx_collection_point (collection_point_id),
    INDEX idx_merchant (merchant_id),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='原料批次';
```

### 3.8 production_batches — 生产批次表

```sql
CREATE TABLE production_batches (
    id                      BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    batch_code              VARCHAR(20) NOT NULL UNIQUE,
    merchant_id             BIGINT UNSIGNED NOT NULL,
    raw_material_batch_id   BIGINT UNSIGNED NOT NULL,
    product_type            VARCHAR(50) NOT NULL COMMENT '产品类型：书立/收纳盒/杯垫等',
    quantity                INT NOT NULL COMMENT '计划产量',
    process_method          VARCHAR(100) DEFAULT '热压成型' COMMENT '工艺方法',
    temperature_controlled  BOOLEAN DEFAULT FALSE COMMENT '是否控温工艺',
    quality_inspection_passed BOOLEAN DEFAULT FALSE COMMENT '质检是否通过',
    status                  ENUM('PLANNED','IN_PROGRESS','COMPLETED','FAILED') DEFAULT 'PLANNED',
    completed_at            DATETIME,
    defect_rate             DECIMAL(5,4) DEFAULT 0.0000 COMMENT '缺陷率',
    created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX idx_batch_code (batch_code),
    INDEX idx_merchant (merchant_id),
    INDEX idx_raw_material (raw_material_batch_id),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='生产批次';
```

### 3.9 products — 成品表

```sql
CREATE TABLE products (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    unique_code         VARCHAR(20) NOT NULL UNIQUE COMMENT 'SL+YYYYMMDD+BBBB+SSSS',
    production_batch_id BIGINT UNSIGNED NOT NULL,
    parent_product_id   BIGINT UNSIGNED COMMENT '父产品ID（再生循环时用）',
    material_type       ENUM('LDPE','HDPE','MIXED') NOT NULL,
    product_name        VARCHAR(100) NOT NULL,
    product_type        VARCHAR(50) COMMENT '书立/收纳盒/杯垫',
    weight_kg           DECIMAL(6,2) NOT NULL,
    carbon_reduction_kg DECIMAL(10,4) NOT NULL,
    cycles_completed    INT NOT NULL DEFAULT 1 COMMENT '循环次数',
    qr_code_url         VARCHAR(255) COMMENT '溯源码图片URL',
    status              ENUM('AVAILABLE','EXCHANGED','RETURNED','RECYCLING') DEFAULT 'AVAILABLE',
    exchange_order_id   BIGINT UNSIGNED COMMENT '兑换订单ID',
    owner_user_id       BIGINT UNSIGNED COMMENT '当前持有者',
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    UNIQUE INDEX uk_unique_code (unique_code),
    INDEX idx_production_batch (production_batch_id),
    INDEX idx_parent_product (parent_product_id),
    INDEX idx_status (status),
    INDEX idx_owner (owner_user_id),
    INDEX idx_exchange_order (exchange_order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='成品';
```

### 3.10 source_records — 溯源履历表

```sql
CREATE TABLE source_records (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    product_id      BIGINT UNSIGNED NOT NULL,
    stage           ENUM('RECYCLING','TRANSPORT','PRODUCTION','EXCHANGE','POSSESSION','RETURN','RECYCLING_AGAIN') NOT NULL,
    stage_data      JSON NOT NULL COMMENT '阶段详细数据',
    operator        VARCHAR(100) DEFAULT 'SYSTEM',
    chain_tx_hash   VARCHAR(66) COMMENT '区块链交易哈希',
    verified        BOOLEAN DEFAULT FALSE COMMENT '是否链上验证',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    
    INDEX idx_product_id (product_id),
    INDEX idx_stage (stage),
    INDEX idx_chain_tx (chain_tx_hash),
    INDEX idx_created_at (created_at),
    FULLTEXT INDEX ft_stage_data (stage_data)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='溯源履历';
```

### 3.11 exchange_items — 可兑换商品表

```sql
CREATE TABLE exchange_items (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    spu_id          INT UNSIGNED NOT NULL COMMENT 'SPU ID',
    sku_id          INT UNSIGNED NOT NULL COMMENT 'SKU ID',
    name            VARCHAR(100) NOT NULL,
    description     TEXT NOT NULL,
    main_image_url  VARCHAR(255),
    other_images    JSON COMMENT '轮播图URL数组',
    material        VARCHAR(100) DEFAULT '95%回收塑料+5%硅胶',
    required_points INT NOT NULL COMMENT '所需积分',
    stock_quantity  INT NOT NULL DEFAULT 0 COMMENT '库存数量',
    min_points      INT COMMENT '最低积分兑换（促销）',
    max_points      INT COMMENT '最高积分限制',
    is_active       BOOLEAN DEFAULT TRUE COMMENT '是否上架',
    sort_order      INT DEFAULT 0,
    category        ENUM('OFFICE','HOME','ART','LIMITED') DEFAULT 'OFFICE',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX idx_spu (spu_id),
    INDEX idx_sku (sku_id),
    INDEX idx_category (category),
    INDEX idx_active_stock (is_active, stock_quantity),
    INDEX idx_sort (sort_order)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='可兑换商品';
```

### 3.12 exchange_orders — 兑换订单表

```sql
CREATE TABLE exchange_orders (
    id                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    order_no            VARCHAR(32) NOT NULL UNIQUE COMMENT '订单编号',
    user_id             BIGINT UNSIGNED NOT NULL,
    item_id             BIGINT UNSIGNED NOT NULL,
    quantity            INT NOT NULL DEFAULT 1,
    points_spent        INT NOT NULL,
    pickup_point_id     BIGINT UNSIGNED NOT NULL,
    status              ENUM('PENDING','PREPARING','READY_FOR_PICKUP','COMPLETED','CANCELLED','REFUNDED') DEFAULT 'PENDING',
    self_pickup_code    VARCHAR(16) NOT NULL COMMENT '自提码',
    pickup_expiry_at    DATETIME COMMENT '自提码过期时间',
    completed_at        DATETIME,
    cancelled_at        DATETIME,
    cancel_reason       VARCHAR(255) DEFAULT '',
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    UNIQUE INDEX uk_order_no (order_no),
    INDEX idx_user (user_id),
    INDEX idx_item (item_id),
    INDEX idx_pickup_point (pickup_point_id),
    INDEX idx_self_pickup_code (self_pickup_code),
    INDEX idx_status (status),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='兑换订单';
```

### 3.13 return_orders — 归还订单表

```sql
CREATE TABLE return_orders (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    order_no        VARCHAR(32) NOT NULL UNIQUE,
    user_id         BIGINT UNSIGNED NOT NULL,
    product_id      BIGINT UNSIGNED NOT NULL,
    reason          VARCHAR(255) NOT NULL COMMENT '归还原因',
    return_points   INT NOT NULL COMMENT '返还积分',
    status          ENUM('APPLIED','VERIFYING','APPROVED','REJECTED','COMPLETED') DEFAULT 'APPLIED',
    verification_code VARCHAR(16) NOT NULL,
    verified_at     DATETIME,
    verified_by     BIGINT UNSIGNED,
    rejection_reason VARCHAR(255) DEFAULT '',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    UNIQUE INDEX uk_order_no (order_no),
    INDEX idx_user (user_id),
    INDEX idx_product (product_id),
    INDEX idx_verification_code (verification_code),
    INDEX idx_status (status),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='归还订单';
```

### 3.14 admin_users — 管理员账号表

```sql
CREATE TABLE admin_users (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    username        VARCHAR(50) NOT NULL UNIQUE,
    password_hash   VARCHAR(128) NOT NULL COMMENT 'bcrypt哈希',
    role            ENUM('SUPER_ADMIN','OPERATOR','DATA_ANALYST') NOT NULL,
    display_name    VARCHAR(50) NOT NULL,
    email           VARCHAR(100) COMMENT '邮箱',
    phone_encrypted VARCHAR(64) COMMENT 'AES-256-GCM加密',
    status          ENUM('ACTIVE','FROZEN') DEFAULT 'ACTIVE',
    last_login_at   DATETIME,
    login_attempts  INT DEFAULT 0 COMMENT '连续登录失败次数',
    lockout_until   DATETIME COMMENT '锁定截止时间',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX idx_username (username),
    INDEX idx_role (role),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='管理员账号';
```

### 3.15 sys_configs — 系统配置表

```sql
CREATE TABLE sys_configs (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    config_key  VARCHAR(100) NOT NULL UNIQUE,
    config_value TEXT NOT NULL,
    config_type ENUM('STRING','NUMBER','BOOLEAN','JSON') DEFAULT 'STRING',
    description VARCHAR(255) DEFAULT '',
    updated_by  BIGINT UNSIGNED,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX idx_config_key (config_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='系统配置';
```

典型配置项：
- `carbon_reduction_coefficient_ldpe` = 2.52
- `points_per_kg_clean` = 100
- `ai_recognition_limit_per_day` = 5
- `points_cap_per_day` = 500
- `self_pickup_expiry_hours` = 168（7天）
- `verification_code_valid_minutes` = 5

### 3.16 carbon_coefficients — 碳核算系数配置表

```sql
CREATE TABLE carbon_coefficients (
    id                          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    material_type               ENUM('LDPE','HDPE','PET','PP') NOT NULL,
    recycle_reduction_factor    DECIMAL(6,4) NOT NULL DEFAULT 2.5200 COMMENT '再生减排系数 kg CO₂/kg',
    transport_emission_factor   DECIMAL(6,4) NOT NULL DEFAULT 0.1000 COMMENT '运输排放因子 kg CO₂/t·km',
    processing_energy_factor    DECIMAL(6,4) NOT NULL DEFAULT 0.0500 COMMENT '加工能耗因子 kWh/kg',
    grid_electricity_emission  DECIMAL(6,4) NOT NULL DEFAULT 0.5835 COMMENT '电网排放因子 kg CO₂/kWh',
    is_active                   BOOLEAN DEFAULT TRUE,
    effective_from              DATE NOT NULL DEFAULT '2025-01-01',
    effective_to                DATE COMMENT NULL表示长期有效',
    created_at                  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at                  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    UNIQUE INDEX uk_material_date (material_type, effective_from),
    INDEX idx_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='碳核算系数';
```

---

## 四、TDengine 时序数据库数据模型

### 4.1 回收趋势超表

```sql
-- 创建超级表：记录每日各站点的回收量趋势
CREATE STABLE TABLE recycling_trends (
    ts            TIMESTAMP
    tags          station_id BIGINT UNSIGNED,    -- 回收点ID
                station_name NCHAR(100),    -- 站点名称
                region NCHAR(50)            -- 区域（如"东区宿舍"）
) TAGS (station_id BIGINT UNSIGNED, station_name NCHAR(100), region NCHAR(50));

-- 插入数据
INSERT INTO recycling_trends USING recycling_trends TAGS (1, '快递驿站A', '东区宿舍') 
VALUES ('2026-08-01 00:00:000', 12.5, 8);

INSERT INTO recycling_trends USING recycling_trends TAGS (1, '快递驿站A', '东区宿舍') 
VALUES ('2026-08-02 00:00:000', 15.2, 11);
```

### 4.2 链路轨迹超表

```sql
-- 记录每个产品的全链路轨迹事件
CREATE STABLE TABLE product_trace_events (
    ts            TIMESTAMP
    tags          product_id BIGINT UNSIGNED,
                product_code VARCHAR(20),
                event_type ENUM('RECYCLE','PRODUCE','EXCHANGE','RETURN')
) TAGS (product_id BIGINT UNSIGNED, product_code VARCHAR(20), event_type ENUM('RECYCLE','PRODUCE','EXCHANGE','RETURN'));

-- 插入示例
INSERT INTO product_trace_events USING product_trace_events TAGS (1001, 'SL2026080100030015', 'RECYCLE') 
VALUES ('2026-08-01 10:30:000', 12.5, 'LDPE', 'Clean');
```

### 4.3 系统性能指标超表（可选）

```sql
-- 监控API响应时间和QPS
CREATE STABLE TABLE api_metrics (
    ts            TIMESTAMP
    tags          endpoint VARCHAR(50),
                method VARCHAR(10),
                status_code INT
) TAGS (endpoint VARCHAR(50), method VARCHAR(10), status_code INT);

-- 使用示例
INSERT INTO api_metrics USING api_metrics TAGS ('/api/v1/ai/recognize', 'POST', 200)
VALUES ('2026-08-01 10:00:000', 1.8, 1);
```

---

## 五、索引策略与性能优化建议

### 5.1 索引设计原则

| 原则 | 说明 |
|------|------|
| **复合索引顺序** | 高选择性字段在前，等值查询在前，范围查询在后 |
| **避免过度索引** | 每张表索引不超过5个，更新操作会消耗索引维护开销 |
| **覆盖索引** | 关键查询尽量使用覆盖索引减少回表 |
| **定期分析** | 每月执行 `ANALYZE TABLE` 更新统计信息 |

### 5.2 重点查询优化

| 查询场景 | 优化索引 | 预期效果 |
|----------|----------|----------|
| 用户登录 `WHERE open_id=?` | `uk_open_id` | O(1) 查找 |
| 扫码溯源 `WHERE unique_code=?` | `uk_unique_code` | O(1) 查找 |
| 积分流水查询 `WHERE user_id=? ORDER BY created_at DESC` | `idx_user_id, idx_created_at` | 排序无需临时表 |
| 回收订单列表 `WHERE user_id=? AND status=?` | `idx_user_id, idx_status` | 复合索引过滤 |
| 商品搜索 `WHERE category=? AND is_active=? ORDER BY sort_order` | `idx_category, idx_active_stock, idx_sort` | 三级索引 |

### 5.3 分表策略（数据量大时）

| 表名 | 分表条件 | 建议阈值 |
|------|----------|----------|
| points_transactions | 按月分表 | 单表超过 500万行 |
| recycling_orders | 按季度分表 | 单表超过 200万行 |
| source_records | 按半年分表 | 单表超过 300万行 |
| exchange_orders | 按年分表 | 单表超过 100万行 |

### 5.4 归档策略

| 数据 | 归档周期 | 处理方式 |
|------|----------|----------|
| 回收订单 | 满2年 | 迁移到 cold_storage_recycling_orders |
| 积分流水 | 满3年 | 迁移到 archive_points_transactions |
| 溯源履历 | 满5年 | 保留，查询加速 |
| 系统日志 | 满90天 | 自动删除 |
