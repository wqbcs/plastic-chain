# 塑链・循环再生数字系统 — 系统架构设计文档

## 文档信息

| 字段 | 内容 |
|------|------|
| **版本** | V1.0 |
| **日期** | 2026-07-26 |
| **架构师** | Bob（软件架构师） |
| **对应 PRD 版本** | V2.0 |
| **项目代号** | 塑链・plastic-chain |

---

## 一、设计原则与技术决策

### 1.1 设计原则

| 原则 | 说明 |
|------|------|
| **轻量化优先** | MVP 4周上线，避免过度工程化。单体服务起步，V2.0 再拆分微服务 |
| **极简用户体验** | C 端首次投放 ≤3 步，学习成本为零 |
| **模块解耦** | AI 识别、溯源、碳核算、积分系统各自独立服务，通过 REST API 通信 |
| **数据一致性** | 积分、溯源等核心业务使用事务保证一致性；非核心数据最终一致性即可 |
| **可扩展性** | 预留多站点/多校区扩展能力，数据库设计支持横向拆分 |
| **安全合规** | 用户数据境内存储，符合《个人信息保护法》；链上存证不可篡改 |

### 1.2 技术选型总览

| 层级 | 技术 | 选型理由 |
|------|------|----------|
| **后端框架** | **Go (Gin)** | MVP 团队有 Go 基础；高性能低内存占用；相比 Spring Boot 启动更快、资源消耗更少（云服务器仅 ~800 元/年，Go 部署包仅 50MB vs Spring Boot 200MB+）；并发模型 goroutine 天然适合高 I/O 的 AI 服务调用 |
| **前端（小程序）** | **微信原生小程序** | 微信生态无缝集成；无需额外编译；扫码、支付、分享等原生 API 开箱即用；UniApp 在此场景下无额外收益（无需跨其他平台） |
| **前端（管理后台）** | **Vue3 + Vite + Element Plus** | Element Plus 组件丰富度高於 Ant Design Vue（尤其表格、表单处理）；Vue3 Composition API 开发效率高；Vite 热更新快 |
| **AI 推理服务** | **Python + FastAPI + YOLOv8n + OpenCV** | YOLOv8 成熟度高，nano 版轻量适合边缘推理；FastAPI 异步性能优异，Pydantic 自动验证；与训练脚本同源技术栈 |
| **业务数据库** | **MySQL 8.0** | 团队熟悉度最高；InnoDB 引擎事务完整；MVP 数据量级（百万级以内）完全胜任；相比 PostgreSQL，生态工具更成熟（phpMyAdmin、Navicat 等） |
| **时序数据库** | **TDengine** | 国产品牌，国内部署维护成本低；专为物联网/时序场景设计，写入性能是 InfluxDB 的 3-5 倍；内置聚合查询，碳减排趋势统计无需额外 ETL |
| **区块链存证** | **FISCO BCOS v3（联盟链）** | 开源免费，蚂蚁链开放接口按调用量收费约 200 元/年但可控性差；校园场景 FISCO BCOS 可部署在内网测试；社区活跃（微众银行维护）；满足"不可篡改存证"需求即可 |
| **对象存储** | **腾讯云 COS** | 小程序生态友好；CDN 加速图片加载；MVP 阶段免费额度足够 |
| **消息队列** | **Redis Stream** | MVP 阶段不需要 RabbitMQ/Kafka 的重量级；Redis Stream 足以处理积分发放、通知推送的异步解耦 |
| **缓存** | **Redis** | 用户会话、热点商品库存、限流计数器 |
| **容器化** | **Docker + docker-compose** | 一键部署，便于环境一致性和未来迁移 |

### 1.3 架构风格说明

采用 **"单体后端 + 独立 AI 服务"** 架构：

```
┌─────────────────────────────────────────────┐
│           前置层（Nginx / SLB）               │
│     反向代理、SSL 卸载、Gzip 压缩、限流         │
└──────────┬──────────────────────┬────────────┘
           │                      │
   ┌───────▼───────┐    ┌────────▼────────┐
   │  Go 后端服务   │    │ Python AI 服务   │
   │  (Gin 框架)   │    │  (FastAPI)       │
   │  RESTful API  │    │  推理 API         │
   └───┬─────┬─────┘    └────────┬────────┘
       │     │                    │
  ┌────▼──┬──▼────┐        ┌─────▼─────┐
  │ MySQL │ Redis  │        │  GPU 推理  │
  │ (业务) │(会话)  │        │  (YOLOv8) │
  └────────┴───────┘        └───────────┘
       │
  ┌────▼────┐
  │ TDengine │
  │ (时序)   │
  └─────────┘
```

- **第 1 周内**完成单体后端骨架 + AI 服务原型，**AI 服务独立部署为 Docker 容器**
- **MVP 阶段**：不引入 K8s，docker-compose 一键启停
- **V2.0**：根据 QPS 指标决定是否需要横向扩容 AI 服务

---

## 二、总体系统架构图

### 2.1 四层架构图

```mermaid
graph TB
    subgraph "展示层 Presentation Layer"
        C_C["C 端微信小程序"]
        M_M["M 端管理员小程序"]
        B_B["B 端 Web 管理后台"]
    end

    subgraph "网关层 Gateway Layer"
        NGINX["Nginx 反向代理"]
        WAF["WAF Web 应用防火墙"]
        AUTH["JWT 认证中间件"]
    end

    subgraph "服务层 Service Layer"
        USER_S["用户服务"]
        AI_S["AI 识别服务<br/>Python/FastAPI"]
        RECYCLE_S["回收服务"]
        POINT_S["积分服务"]
        TRACE_S["溯源服务"]
        CARBON_S["碳核算服务"]
        PRODUCT_S["商品服务"]
        ORDER_S["订单服务"]
        DISPATCH_S["调度服务<br/>V2.0+"]
    end

    subgraph "数据层 Data Layer"
        MYSQL["MySQL 8.0<br/>业务数据"]
        TDENGINE["TDengine<br/>时序数据"]
        REDIS["Redis<br/>缓存/会话/限流"]
        COS["腾讯云 COS<br/>图片/文件存储"]
        BLOCKCHAIN["FISCO BCOS<br/>链上存证"]
    end

    C_C --> NGINX
    M_M --> NGINX
    B_B --> NGINX
    NGINX --> WAF
    WAF --> AUTH
    AUTH --> USER_S
    AUTH --> RECYCLE_S
    AUTH --> POINT_S
    AUTH --> TRACE_S
    AUTH --> CARBON_S
    AUTH --> PRODUCT_S
    AUTH --> ORDER_S
    
    AI_S -.-> RECYCLE_S
    dispatch_note["AI 服务独立部署"]
    
    USER_S --> MYSQL
    RECYCLE_S --> MYSQL
    POINT_S --> MYSQL
    TRACE_S --> MYSQL
    CARBON_S --> MYSQL
    PRODUCT_S --> MYSQL
    ORDER_S --> MYSQL
    
    RECYCLE_S --> TDENGINE
    CARBON_S --> TDENGINE
    
    AUTH --> REDIS
    POINT_S --> REDIS
    PRODUCT_S --> REDIS
    
    RECYCLE_S --> COS
    TRACE_S --> BLOCKCHAIN
```

### 2.2 实体 - 数字双循环逻辑图

```mermaid
sequenceDiagram
    participant U as 用户(C端)
    participant REC as 回收点(M端)
    participant P as 加工坊(B端)
    participant AI as AI识别服务
    participant SYS as 塑链数字系统
    participant BLK as 区块链存证
    
    Note over U,REC: 物理循环
    U->>REC: 投递废塑包装
    REC->>P: 集中清运原料
    P->>P: 清洗→破碎→热压成型
    P->>U: 成品上架兑换
    U->>U: 使用产品
    U->>REC: 报废归还
    REC->>P: 回炉再生
    
    Note over U,BLK: 数字循环
    U->>AI: 拍照识别材质
    AI-->>SYS: 材质/重量/污染等级
    SYS->>SYS: 生成塑链ID
    SYS->>BLK: 链上存证
    SYS->>SYS: 计算碳减排量
    SYS->>SYS: 发放积分
    SYS->>SYS: 记录溯源履历
    P->>SYS: 录入成品批次+溯源码
    SYS->>SYS: 绑定原料→成品关系
    SYS->>SYS: 循环次数+1延续履历
    SYS-->>U: 扫码展示数字履历
    
    U-->>U: 正向飞轮<br/>越循环越值钱
```

---

## 三、模块详细设计

### 3.1 AI 识别服务设计

#### 模型选型与微调策略

| 维度 | 方案 | 理由 |
|------|------|------|
| 检测模型 | YOLOv8n | Nano 版速度最快（单图 <50ms），mAP@50 可达 82%+，适合 6 类分类任务 |
| 后处理 | OpenCV 轮廓检测 | 估算塑料面积 → 结合材质密度 → 推算重量 |
| 训练数据 | 初期 2000 张标注数据 | 校园场景拍摄的 LDPE/HDPE/PET/PP/PE/其他软塑 |
| 数据增强 | 旋转、翻转、亮度调整、模糊模拟 | 扩大数据集至 6000+ 张 |

**微调策略：**
```
第 1 周：基于预训练 YOLOv8n 权重进行迁移学习
第 2-3 周：校园采集样本持续补充 → 模型 v0.1 → v0.2
第 4 周：验证集准确率 ≥80% → 固化模型 v1.0
每月：异常样本回流 → 重新训练 → 模型 v{n+1}
```

#### 推理流程

```mermaid
sequenceDiagram
    participant App as 小程序
    participant API as AI API(FastAPI)
    participant Model as YOLOv8n 模型
    participant CV as OpenCV 后处理
    
    App->>API: POST /recognize (image_base64)
    API->>Model: 图像预处理 → 推理
    Model-->>API: class_id, confidence, bbox
    API->>CV: 轮廓像素面积换算
    CV-->>API: 估算重量(g)
    API->>API: 污染等级判定(rule-based)
    API->>API: 碳减排量计算
    API-->>App: 结果JSON(材质/重量/积分/...)
```

#### API 接口定义

```
POST /api/v1/ai/recognize
Content-Type: application/json

Request:
{
  "image": "base64_encoded_image_data",
  "user_id": "u_abc123",
  "session_id": "sess_xyz789"
}

Response (200 OK):
{
  "code": 0,
  "message": "success",
  "data": {
    "material": "LDPE气泡膜",
    "material_code": "LDPE",
    "confidence": 0.92,
    "weight_estimate_grams": 235,
    "pollution_level": 0,
    "pollition_label": "干净",
    "carbon_reduction_kg": 0.592,
    "points_awarded": 59,
    "model_version": "v1.0"
  }
}

Error Response (400 Bad Request):
{
  "code": 40001,
  "message": "image_format_invalid",
  "data": null
}
```

#### 模型版本管理与回滚机制

| 阶段 | 操作 |
|------|------|
| 版本标识 | `v{major}.{minor}` （如 `v1.2`），存入数据库 model_versions 表 |
| 灰度发布 | 新模型先接 10% 流量，对比准确率，≥ 旧模型 3 天后可全量切换 |
| 快速回滚 | API 路由 `model_alias` 字段指向当前生产版本，回滚只需改 alias |
| A/B 测试 | 异常样本走新模型验证，不干扰正常用户 |

---

### 3.2 溯源引擎设计

#### ID 生成策略

```
编码格式: SL + YYYYMMDD + BBBB + SSSS

示例:    SL 20260801 0003 0015

分段说明:
SL       - 品牌前缀 ("塑链")
YYYYMMDD - 日期部分，每日重置批次号
BBBB     - 批次号(4位)，每天最多 9999 批次
SSSS     - 产品序号(4位)，每批次最多 9999 个产品

总长度: 18 字符
全局唯一性保证: 数据库唯一索引 + 应用层分布式 ID 生成器
```

**Go 实现 ID 生成器（Snowflake 风格变种）：**

```go
type SourceIDGenerator struct {
    baseTime    int64  // 固定基准时间 2026-01-01
    sequence    int32  // 序列号(每秒递增)
    lastSecond  int64  // 上次生成的秒级时间戳
    mu          sync.Mutex
}

func (g *SourceIDGenerator) NextID() string {
    // 生成格式: SL + 8位日期 + 4位批次 + 4位序号
    // 实际存储为 Snowflake 风格的 int64，展示时格式化
}
```

#### 全链路数据���型

```
回收单(RecyclingOrder) → 原料批次(RawMaterialBatch) → 
生产批次(ProductionBatch) → 成品(Product) → 
兑换订单(ExchangeOrder) → 持有记录(PossessionRecord) → 
归还记录(ReturnRecord) → 新的原料批次(同ID延续)
```

#### 链上存证方案

| 维度 | FISCO BCOS v3 | 蚂蚁链开放接口 | 对比结论 |
|------|---------------|----------------|----------|
| **费用** | 完全免费（开源） | ~200 元/年（按调用量） | FISCO 便宜，但需自运维 |
| **部署复杂度** | 需配置节点（Docker 可简化） | 零部署，HTTP API 调用 | 蚂蚁链更简单 |
| **可控性** | 完全自主，可自建联盟链 | 依赖第三方平台 | FISCO 更可控 |
| **合规性** | 需自行关注区块链法规 | 平台已合规 | 蚂蚁链更省心 |
| **校园 MVP** | 推荐 ✅ | 备选 ⚠️ | MVP 阶段 FISCO 可单机跑通；如果团队对 Go 部署区块链无经验，可用蚂蚁链替代 |

**存证数据结构：**

```go
type OnChainRecord struct {
    RecordID      string    `json:"record_id"`       // 存证唯一ID
    ObjectType    string    `json:"object_type"`     // recycling/batch/product/carbon
    ObjectID      string    `json:"object_id"`       // 关联业务ID
    HashData      string    `json:"hash_data"`       // 业务数据的 SHA256 哈希
    TxHash        string    `json:"tx_hash"`         // 链上交易哈希
    BlockNumber   int64     `json:"block_number"`    // 区块号
    Timestamp     time.Time `json:"timestamp"`       // 上链时间
}
```

#### 履历聚合与展示逻辑

```
GET /api/v1/source/{product_id}

返回结构:
{
  "product_id": "SL2026080100030015",
  "name": "模块化循环单元板·书立",
  "cycle_count": 2,
  "badge": "silver",
  "timeline": [
    {"phase": "recycle", "station": "东区驿站A", "date": "2026-08-01", "weight": 2.3},
    {"phase": "process", "workshop": "创意工坊", "date": "2026-08-03", "craft": "热压成型"},
    {"phase": "produce", "batch": "20260803001", "date": "2026-08-03"},
    {"phase": "trade", "holder": "匿名用户***", "duration_days": 45},
    {"phase": "return", "date": "2026-09-17"},
    {"phase": "reprocess", "new_form": "书立", "date": "2026-10-01"},
    {"phase": "trade", "holder": "匿名用户***", "duration_days": 30}
  ],
  "environmental_impact": {
    "total_carbon_reduction": 11.8,
    "oil_saved_kg": 7.1,
    "cycles_completed": 2
  }
}
```

---

### 3.3 碳核算引擎设计

#### IPCC/EPA 系数公式

```
单笔回收减排量 = 废塑重量(kg) × 材质减排系数(kg CO₂/kg) × 污染系数

污染系数:
  干净级(0) → 1.0
  轻度污染(1) → 0.5
  重度污染(2) → 0.0

减排系数表(可后台配置):
  LDPE: 2.52 kg CO₂/kg
  HDPE: 2.18 kg CO₂/kg
  PET:  2.36 kg CO₂/kg

运输环节碳排放 = 运输距离(km) × 重量(kg) × 运输排放因子(0.1kg CO₂/t·km)
加工能耗折算 = 重量(kg) × 加工能耗系数(0.05 kWh/kg) × 电网排放因子(0.5835 kg CO₂/kWh)

用户累计减排 = Σ(每次回收减排量 - 运输碳排放 - 加工能耗碳排放)
```

#### 参数化配置模型

```sql
-- 碳排放系数配置表（后台可修改）
CREATE TABLE carbon_coefficients (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    material_code   VARCHAR(20) NOT NULL UNIQUE,  -- LDPE, HDPE, PET...
    reduction_factor DECIMAL(8,4) NOT NULL,        -- 再生减排系数
    transport_factor DECIMAL(8,4) DEFAULT 0.1,    -- 运输排放因子
    update_time     DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_material (material_code)
);
```

#### 计算流程图

```mermaid
flowchart TD
    A[AI识别结果<br/>材质+重量+污染等级] --> B[查询碳排放系数表]
    B --> C{污染等级判断}
    C -->|干净| D[重量 × 系数 × 1.0]
    C -->|轻度污染| E[重量 × 系数 × 0.5]
    C -->|重度污染| F[减量为 0, 标记不可回收]
    D --> G[计算运输碳排放<br/>(如果有站点数据)]
    E --> G
    G --> H[净减排量 = 总减排 - 运输 - 加工]
    H --> I[写入碳账户 CarbonAccount]
    H --> J[写入时序库 TDengine]
    H --> K[计算积分 = 净减排 / 2.5 × 100]
    K --> L[触发积分发放]
```

---

### 3.4 积分账户引擎设计

#### 积分全生命周期状态机

```mermaid
stateDiagram-v2
    [*] --> AWAITING: AI识别/归还产生待发放积分
    AWAITING --> CREDITED: 核验通过/定时任务
    AWAITING --> VOIDED: 人工复核驳回/超时取消
    
    CREDITED --> FROZEN: 用户下单锁定积分
    CREDITED --> SPENT: 确认兑换扣除积分
    CREDITED --> RETURNED: 订单取消退回冻结积分
    
    FROZEN --> SPENT: 确认兑换
    FROZEN --> CREDITED: 取消锁定(超时/手动)
    FROZEN --> VOIDED: 风控拦截
    
    SPENT --> CLOSED
    RETURNED --> CREDITED
    
    VOIDED --> CLOSED
    CLOSED --> [*]
```

#### 积分并发安全设计（防刷积分风控）

| 风控维度 | 策略 | 实现方式 |
|----------|------|----------|
| **频率限制** | 单用户单日 AI 识别 ≤5 次 | Redis `INCR` + TTL，key: `ai_recog:limit:{user_id}:{date}` |
| **积分上限** | 单用户日积分收入 ≤500 | MySQL 累计当日积分，超出拒绝 |
| **置信度门槛** | 置信度 <70% 进入人工审核 | AI 返回 `low_confidence=true` 标记 |
| **重复提交** | 同一 image_hash 24h 内只处理一次 | Redis Set，key: `ai:image_fingerprint:{hash}` |
| **异常重量** | 重量超出合理范围 ±200% | 规则引擎：对比同材质历史平均重量 |
| **管理员风控** | 运营可标记异常账号、冻结积分 | RBAC 权限控制 |

#### 流水表设计

```sql
CREATE TABLE points_transaction (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id         VARCHAR(32) NOT NULL,
    biz_type        ENUM('RECYCLE','EXCHANGE','RETURN','ADJUST','VOID') NOT NULL,
    biz_ref_id      VARCHAR(64) NOT NULL,       -- 关联业务单号
    amount_change   INT NOT NULL,               -- 正=获得，负=消耗
    balance_before  INT NOT NULL,
    balance_after   INT NOT NULL,
    status          ENUM('AWAITING','CREDITED','FROZEN','VOIDED') DEFAULT 'AWAITING',
    ip_address      VARCHAR(45),
    created_at      DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_user (user_id, created_at DESC),
    INDEX idx_biz (biz_type, biz_ref_id)
);
```

---

### 3.5 调度引擎设计（V2.0+）

#### 供需匹配算法

```
输入:
  - 各回收点库存 (location, material_type, weight, timestamp)
  - 加工坊产能 (location, max_daily_capacity, current_load)
  - 订单需求 (source_point, dest_workshop, weight, deadline)

匹配策略:
  1. 按材质分类聚合各回收点库存
  2. 寻找最近且产能充足的加工坊
  3. 计算成本函数: Cost = Σ(distance_i × weight_i × transport_factor)
  4. 贪心算法：每次选择 Cost 最小的配对
  5. 更新产能余量，迭代直到所有库存分配完毕
```

#### 遗传算法路径优化

```python
# V2.0 遗传算法伪代码
class RouteOptimizer:
    def __init__(self, stations, workshops, transport_costs):
        self.stations = stations
        self.workshops = workshops
    
    def optimize(self, population_size=100, generations=200):
        # 编码: 每个个体是一个路径组合的排列
        # 适应度函数: 最小化总运输成本 + 最大化工厂负载均衡
        
        # 初始化种群
        population = self._init_population(population_size)
        
        for gen in range(generations):
            fitness = [self._evaluate(ind) for ind in population]
            # 选择
            selected = self._tournament_selection(population, fitness, k=3)
            # 交叉
            offspring = self._crossover(selected)
            # 变异
            offspring = self._mutate(offspring, rate=0.05)
            population = offspring
        
        return self._best_solution(population)
```

#### 站点分级管理

| 级别 | 类型 | 功能 |
|------|------|------|
| L0 | 总部/平台 | 全局数据总览、跨站点资源调配 |
| L1 | 校区站点 | 该校区内所有回收点、加工坊管理 |
| L2 | 回收点 | 单个回收点的日常操作（核验、库存登记） |
| L3 | 加工坊 | 独立协作端，仅看自己的订单和生产 |

---

## 四、数据架构

### 4.1 核心数据模型（类图 Mermaid）

```mermaid
classDiagram
    class User {
        +string user_id
        +string openid
        +string nickname
        +string avatar_url
        +string student_id
        +int role
        +datetime created_at
        +datetime updated_at
    }

    class CarbonAccount {
        +string account_id
        +string user_id
        +decimal total_recycled_kg
        +decimal total_carbon_reduction
        +int total_cycles
        +int level
        +datetime last_activity
    }

    class PointsTransaction {
        +bigint id
        +string user_id
        +enum biz_type
        +string biz_ref_id
        +int amount_change
        +int balance_before
        +int balance_after
        +enum status
        +datetime created_at
    }

    class RecyclingOrder {
        +string order_id
        +string user_id
        +string material
        +float weight_grams
        +int pollution_level
        +float carbon_reduction
        +int points_pending
        +string recovery_point_id
        +enum status
        +datetime created_at
        +datetime verified_at
    }

    class RecoveryPoint {
        +string point_id
        +string name
        +string address
        +float latitude
        +float longitude
        +string manager_id
        +enum status
        +datetime opened_at
    }

    class RawMaterialBatch {
        +string batch_id
        +string source_order_ids
        +string material_type
        +decimal total_weight_kg
        +string source_station_id
        +decimal carbon_reduction
        +datetime collected_at
    }

    class ProductionBatch {
        +string batch_id
        +string raw_batch_id
        +string workshop_id
        +int product_count
        +decimal input_weight_kg
        +decimal output_weight_kg
        +enum status
        +datetime created_at
        +datetime completed_at
    }

    class Product {
        +string product_id
        +string production_batch_id
        +string trace_code
        +string name
        +string form_type
        +int cycle_count
        +enum status
        +datetime produced_at
    }

    class ExchangeOrder {
        +string order_id
        +string user_id
        +string product_id
        +int points_spent
        +enum status
        +datetime created_at
        +datetime fulfilled_at
    }

    class SourceRecord {
        +string record_id
        +string object_id
        +enum object_type
        +string phase
        +string phase_data
        +string chain_tx_hash
        +datetime occurred_at
    }

    class Merchant {
        +string merchant_id
        +string name
        +string contact_person
        +string phone
        +string address
        +int daily_capacity
        +enum status
    }

    User "1" --> "1" CarbonAccount : has
    User "1" --> "0..*" RecyclingOrder : creates
    User "1" --> "0..*" PointsTransaction : owns
    User "1" --> "0..*" ExchangeOrder : places
    
    RecyclingOrder "0..*" --> "1" RecoveryPoint : at
    RecyclingOrder "0..*" --> "1" RawMaterialBatch : feeds
    
    RawMaterialBatch "0..*" --> "1" ProductionBatch : becomes
    ProductionBatch "0..*" --> "1" Product : produces
    ProductionBatch "0..*" --> "1" Merchant : processed_by
    
    ExchangeOrder "0..*" --> "1" Product : exchanges
    Product "0..*" --> "0..*" SourceRecord : traced_by
```

### 4.2 ER 关系说明

| 实体对 | 关系 | 说明 |
|--------|------|------|
| User ↔ CarbonAccount | 1:1 | 一个用户一个碳账户 |
| User ↔ PointsTransaction | 1:N | 用户的多笔积分变动流水 |
| User ↔ RecyclingOrder | 1:N | 用户的多次回收订单 |
| User ↔ ExchangeOrder | 1:N | 用户的多次兑换订单 |
| RecyclingOrder → RawMaterialBatch | N:1 | 多个回收单汇聚为一个原料批次 |
| RawMaterialBatch → ProductionBatch | 1:N | 一个原料批次可能分多批生产 |
| ProductionBatch → Product | 1:N | 一个生产批次产出多个产品 |
| Product → SourceRecord | 1:N | 产品的每个生命周期节点一条溯源记录 |
| RecoveryPoint ↔ Merchant | 独立 | 回收点和加工坊通过调度的原料流间接关联 |

### 4.3 数据库选型决策（MySQL vs PostgreSQL）

| 维度 | MySQL 8.0 | PostgreSQL 15 | 结论 |
|------|-----------|---------------|------|
| 团队熟悉度 | Go 生态 MySQL 驱动成熟 (gorm, sqlx) | 也可用但团队无 PG 经验 | MySQL ✅ |
| JSON 支持 | JSON 函数完备，但弱于 PG | JSONB 更强大 | PG 优 |
| 事务隔离 | 默认 RR，可满足积分/订单强一致 | MVCC 实现更好 | 平手 |
| 生态工具 | Navicat, phpMyAdmin, DBeaver 广泛支持 | DBeaver 为主 | MySQL ✅ |
| MVP 规模 | 百万行以内性能充足 | 百万行以内性能充足 | 平手 |
| **综合评估** | **团队技术栈一致，部署运维简单** | 某些高级特性更优但不必要 | **选 MySQL** ✅ |

### 4.4 时序数据库选型决策（TDengine vs InfluxDB）

| 维度 | TDengine | InfluxDB v2 | 结论 |
|------|----------|-------------|------|
| **写入性能** | 3-5× 高于 InfluxDB（列式存储+分区表） | 适合中低吞吐 | TDengine ✅ |
| **查询性能** | 内置聚合函数，`GROUP BY time()` 极快 | 需要 Flux 语言 | TDengine ✅ |
| **部署复杂度** | 单二进制部署，Docker 一条命令 | 同样简单 | 平手 |
| **国产化** | 中国公司开发，中文文档完善 | 海外开源 | TDengine ✅ |
| Go 驱动 | 官方支持 | 社区驱动 | TDengine ✅ |
| **MVP 场景** | 回收趋势、链路轨迹——数据点 <10万/年 | 完全够用 | 平手 |
| **综合评估** | **写入查询性能均占优，国内支持好** | InfluxDB 生态更大但此处不必要 | **选 TDengine** ✅ |

### 4.5 索引策略与性能优化

| 表 | 核心索引 | 用途 |
|----|----------|------|
| users | `uk_openid (openid)` UNIQUE | 微信登录查找 |
| users | `idx_created (created_at)` | 用户增长统计 |
| carbon_accounts | `uk_user_id (user_id)` UNIQUE | 用户碳账户 |
| points_transactions | `idx_user_time (user_id, created_at)` | 积分流水查询 |
| points_transactions | `idx_biz (biz_type, biz_ref_id)` | 对账查询 |
| recycling_orders | `idx_user_status (user_id, status)` | 用户回收记录 |
| recycling_orders | `idx_point_date (recovery_point_id, created_at)` | 站点统计 |
| products | `uk_trace_code (trace_code)` UNIQUE | 溯源码查询（高频公开访问） |
| exchange_orders | `idx_user_status (user_id, status)` | 订单管理 |
| source_records | `idx_object (object_type, object_id)` | 溯源履历聚合 |
| recovery_points | `idx_location (latitude, longitude)` | 附近站点查询 |

**性能优化策略：**
- 读写分离：MVP 阶段不需要，数据量增长后可将统计查询路由到从库
- 分页优化：深分页使用 `WHERE id > last_id LIMIT 20` 替代 OFFSET
- 慢查询监控：MySQL slow query log 定期分析
- 连接池：Go `maxOpenConns=25, maxIdleConns=10, connMaxLifetime=300s`

---

## 五、API 接口设计

### 5.1 RESTful API 总览

| 模块 | Method | Path | 说明 |
|------|--------|------|------|
| **AI 识别** | POST | `/api/v1/ai/recognize` | AI 拍照识别材质/重量/污染 |
| **用户** | POST | `/api/v1/auth/wechat/login` | 微信登录获取 Token |
| **用户** | GET | `/api/v1/user/profile` | 获取用户信息 |
| **用户** | PUT | `/api/v1/user/profile` | 更新用户信息 |
| **回收** | POST | `/api/v1/recycling/submit` | 提交投放申请 |
| **回收** | POST | `/api/v1/recycling/verify` | 管理员扫码核验 |
| **回收** | GET | `/api/v1/recycling/my-list` | 我的投放记录 |
| **溯源** | GET | `/api/v1/source/{product_id}` | 扫码查看溯源履历 |
| **碳核算** | POST | `/api/v1/carbon/calculate` | 碳减排量计算 |
| **碳核算** | GET | `/api/v1/carbon/my-account` | 我的碳账户详情 |
| **积分** | POST | `/api/v1/points/balance` | 查询积分余额和流水 |
| **积分** | GET | `/api/v1/points/statistics` | 积分统计数据 |
| **商城** | GET | `/api/v1/products` | 商品列表（分页+筛选） |
| **商城** | GET | `/api/v1/products/{id}` | 商品详情 |
| **商城** | POST | `/api/v1/exchange/create` | 创建兑换订单 |
| **商城** | GET | `/api/v1/exchange/orders` | 我的订单列表 |
| **回收点** | GET | `/api/v1/stations/nearby` | 附近回收点 |
| **管理** | GET | `/api/v1/admin/dashboard` | 数据看板 |
| **管理** | CRUD | `/api/v1/admin/users` | 用户管理 |
| **管理** | CRUD | `/api/v1/admin/products` | 商品管理 |
| **管理** | POST | `/api/v1/admin/points/adjust` | 积分人工调整 |
| **M端** | POST | `/api/v1/m/verify` | 管理员核验投放 |

### 5.2 核心接口详情

#### POST /api/v1/ai/recognize（AI 识别）

```
请求头:
  Authorization: Bearer {access_token}
  Content-Type: application/json

Request Body:
{
  "image": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJ...",
  "camera_source": true
}

Response 200:
{
  "code": 0,
  "message": "success",
  "data": {
    "material": "LDPE气泡膜",
    "material_code": "LDPE",
    "confidence": 0.92,
    "weight_estimate_grams": 235,
    "pollution_level": 0,
    "pollution_label": "干净",
    "carbon_reduction_kg": 0.592,
    "points_awarded": 59,
    "model_version": "v1.0"
  }
}

Response 200 (低置信度，需人工审核):
{
  "code": 0,
  "message": "manual_review_required",
  "data": {
    "material": "LDPE气泡膜",
    "confidence": 0.65,
    "weight_estimate_grams": 180,
    "pollution_level": 0,
    "needs_manual_review": true
  }
}
```

#### POST /api/v1/recycling/submit（提交投放）

```
Request Body:
{
  "recognition_session_id": "recog_sess_abc123",
  "recovery_point_id": "rp_dorm_001"
}

Response 200:
{
  "code": 0,
  "message": "success",
  "data": {
    "order_id": "RO202607260001",
    "verify_code": "V9K2MP",
    "verify_code_expires_at": "2026-07-26T14:35:00Z",
    "status": "awaiting_verify",
    "estimated_points": 59
  }
}
```

#### POST /api/v1/recycling/verify（管理员核验 - M端）

```
Request Body:
{
  "verify_code": "V9K2MP",
  "actual_weight_grams": 240,
  "verified_pollution_level": 0
}

Response 200:
{
  "code": 0,
  "message": "verified",
  "data": {
    "order_id": "RO202607260001",
    "points_credited": 60,
    "carbon_reduction_kg": 0.607,
    "new_balance": 320
  }
}
```

#### GET /api/v1/source/{product_id}（扫码溯源）

```
Response 200:
{
  "code": 0,
  "message": "success",
  "data": {
    "product_id": "SL2026080100030015",
    "name": "模块化循环单元板·L型书立",
    "material": "95%回收LDPE/HDPE + 5%硅胶",
    "cycle_count": 2,
    "badge": "silver",
    "timeline": [
      {
        "phase": "recycle",
        "station_name": "东区驿站A",
        "date": "2026-08-01T10:30:00Z",
        "weight_kg": 2.3,
        "carbon_reduction_kg": 5.796,
        "package_count": 15
      },
      {
        "phase": "process",
        "workshop_name": "创意工坊",
        "date": "2026-08-03T14:00:00Z",
        "craft_description": "清洗→破碎→热压成型→激光雕刻"
      },
      {
        "phase": "produce",
        "batch_code": "PB20260803001",
        "date": "2026-08-03T16:00:00Z"
      },
      {
        "phase": "trade",
        "holder_anonymous": "张三***",
        "start_date": "2026-08-10",
        "end_date": "2026-09-24",
        "duration_days": 45
      },
      {
        "phase": "return",
        "reason": "破损",
        "date": "2026-09-24",
        "return_points": 15
      },
      {
        "phase": "reprocess",
        "new_form": "L型书立",
        "date": "2026-10-01",
        "cycle_count": 2
      }
    ],
    "environmental_impact": {
      "total_carbon_reduction_kg": 11.8,
      "oil_saved_kg": 7.1,
      "water_saved_liters": 236,
      "cycles_completed": 2
    },
    "chain_record": {
      "tx_hash": "0xabc123...",
      "block_number": 152340,
      "stored_at": "2026-08-01T10:35:00Z"
    }
  }
}
```

#### POST /api/v1/exchange/create（创建兑换订单）

```
Request Body:
{
  "product_id": "PROD_001",
  "pickup_station_id": "rp_dorm_001"
}

Response 200:
{
  "code": 0,
  "message": "success",
  "data": {
    "order_id": "EO202607260001",
    "product_name": "模块化循环单元板·杯垫套装",
    "points_cost": 300,
    "pickup_code": "PK7N3Q",
    "pickup_code_expires_at": "2026-08-02T14:30:00Z",
    "status": "pending_prep"
  }
}

Response 402 (积分不足):
{
  "code": 40201,
  "message": "insufficient_points",
  "data": {
    "current_balance": 150,
    "required": 300,
    "deficit": 150
  }
}
```

#### POST /api/v1/points/balance（查询积分余额）

```
Request Body:
{}

Response 200:
{
  "code": 0,
  "message": "success",
  "data": {
    "balance": 320,
    "frozen": 0,
    "available": 320,
    "monthly_total_earned": 180,
    "monthly_total_spent": 100,
    "transactions": [
      {
        "id": 10234,
        "biz_type": "RECYCLE",
        "amount": 59,
        "balance_after": 320,
        "biz_ref_id": "RO202607260001",
        "status": "CREDITED",
        "created_at": "2026-07-26T14:30:00Z"
      },
      {
        "id": 10189,
        "biz_type": "EXCHANGE",
        "amount": -100,
        "balance_after": 261,
        "biz_ref_id": "EO202607200003",
        "status": "SPENT",
        "created_at": "2026-07-20T09:15:00Z"
      }
    ]
  }
}
```

#### POST /api/v1/carbon/calculate（碳核算）

```
Request Body:
{
  "material_code": "LDPE",
  "weight_kg": 2.35,
  "pollution_level": 0,
  "transport_distance_km": 1.5
}

Response 200:
{
  "code": 0,
  "message": "success",
  "data": {
    "gross_reduction_kg": 5.922,
    "pollution_factor": 1.0,
    "net_reduction_kg": 5.75,
    "transport_emission_kg": 0.003,
    "processing_energy_kg": 0.169,
    "final_carbon_reduction_kg": 5.75,
    "equivalent_trees": 0.26,
    "equivalent_oil_saved_kg": 3.45
  }
}
```

### 5.3 认证与鉴权方案

#### 微信小程序登录流程

```mermaid
sequenceDiagram
    participant App as 小程序
    participant Server as Go后端
    participant WX as 微信服务器
    participant JWT as Token签发

    App->>Server: wx.login() → code
    Server->>WX: POST /cgi-bin/token<br/>(appid, secret, code)
    WX-->>Server: {openid, session_key}
    Server->>JWT: 检查user是否存在,不存在则创建
    JWT-->>Server: {access_token, refresh_token, expires_in}
    Server-->>App: 返回token对
    
    Note over App,JWT: 后续请求携带:<br/>Authorization: Bearer {access_token}
```

#### JWT Token 设计

```go
type Claims struct {
    UserID    string `json:"uid"`
    Role      string `json:"role"`   // "c_end", "m_end", "b_admin", "b_merchant"
    Nickname  string `json:"nick"`
    IssuedAt  int64  `json:"iat"`
    ExpiresAt int64  `json:"exp"`
    TokenType string `json:"typ"`    // "access" or "refresh"
}

// access_token: 有效期 2 小时
// refresh_token: 有效期 7 天
// Token 存储: Redis SETNX, key: jwt:blacklist:{jti} (登出时加入黑名单)
```

#### 接口权限控制

| 接口前缀 | C 端 | M 端 | B 端-运营 | B 端-加工坊 |
|----------|:----:|:----:|:---------:|:----------:|
| `/api/v1/user/*` | ✅ | ❌ | ✅ | ❌ |
| `/api/v1/ai/*` | ✅ | ✅ | ❌ | ❌ |
| `/api/v1/recycling/*` | ✅ | ✅(verify) | ✅(manage) | ❌ |
| `/api/v1/source/*` | ✅(public) | ✅ | ✅ | ✅ |
| `/api/v1/products/*` | ✅ | ❌ | ✅ | ✅ |
| `/api/v1/exchange/*` | ✅ | ❌ | ✅ | ❌ |
| `/api/v1/admin/*` | ❌ | ❌ | ✅(admin) | ❌ |
| `/api/v1/m/*` | ❌ | ✅ | ✅(view) | ❌ |

---

## 六、前端架构设计

### 6.1 微信小程序架构

#### 页面结构与路由规划

```json
// pages.json (app.json)
{
  "pages": [
    "pages/index/index",          // 首页
    "pages/ai-recycle/index",     // AI回收
    "pages/mall/index",           // 积分商城
    "pages/mall/detail",          // 商品详情
    "pages/source/index",         // 溯源中心
    "pages/source/result",        // 溯源结果
    "pages/profile/index",        // 个人中心
    "pages/profile/account",      // 碳账户
    "pages/profile/orders",       // 订单列表
    "pages/profile/transactions", // 积分流水
    "pages/profile/settings"      // 设置
  ],
  "subpackages": [
    {
      "name": "admin",
      "root": "pages-admin",      // B端后台(独立入口)
      "pages": [
        "dashboard/index",
        "users/list",
        "products/list",
        "orders/list",
        "stations/list"
      ]
    }
  ],
  "preloadRule": {
    "pages/index/index": {
      "network": "all",
      "packages": ["admin"]       // 首页触发后预加载管理后台
    }
  }
}
```

#### 分包策略

| 分包 | 包含页面 | 预估大小 | 触发条件 |
|------|----------|----------|----------|
| 主包 | 首页、AI回收、个人中心首页 | ~150KB | 首次启动 |
| subpackage-mall | 商城列表、详情、订单 | ~100KB | 从首页跳转 |
| subpackage-source | 溯源中心、溯源结果 | ~80KB | 扫码或从首页跳转 |
| subpackage-admin | 管理后台全部页面 | ~200KB | 管理员登录后 |

#### 状态管理方案

```
选择: 微信小程序原生状态管理 + wx.setStorageSync 持久化

原因:
- MVP 阶段团队成员对 Pinia 等无经验
- UniApp 不涉及(选用微信原生)
- 原生 globalData + Storage 足够管理用户信息、Token
- V2.0 如果需要更复杂的状态管理再引入 miniprogram-computed 等库

目录结构:
utils/
  ├── auth.js          // 登录、Token 管理
  ├── storage.js       // 封装 wx.setStorageSync
  ├── api.js           // 统一请求封装(axios/wx.request)
  └── ai-cam.js        // 相机/AI 调用封装

services/
  ├── user.js          // 用户相关 API
  ├── recycle.js       // 回收相关 API
  ├── mall.js          // 商城相关 API
  └── source.js        // 溯源相关 API
```

#### 核心组件设计

```
components/
  ├── CarbonCard/          // 碳账户卡片
  ├── RecycleButton/       // 一键回收按钮(动画)
  ├── ProductCard/         // 商品卡片
  ├── Timeline/            // 溯源时间轴
  ├── BadgeWall/           // 徽章墙
  ├── StationMap/          // 回收点地图
  └── SharePoster/         // 循环足迹海报生成
```

### 6.2 Web 管理后台架构

#### 路由与权限（RBAC）

```go
// 后端 RBAC 中间件
type Permission struct {
    UserID   string `json:"user_id"`
    Role     string `json:"role"`      // super_admin, operator, station_manager, merchant
    Permissions []string `json:"permissions"` // ["user:read", "product:write", ...]
}

// 前端路由守卫 (Vue3 Router)
const permissionMap = {
  'super_admin': ['dashboard', 'users', 'products', 'orders', 'stations', 'settings'],
  'operator':    ['dashboard', 'users', 'products', 'orders', 'stations'],
  'merchant':    ['orders', 'production'],
  'station_manager': ['verify', 'inventory']
}
```

#### 组件库选择

| 维度 | Element Plus | Ant Design Vue | 结论 |
|------|-------------|----------------|------|
| 组件丰富度 | 表格、表单、级联选择器丰富 | 同样丰富 | 平手 |
| Vue3 原生支持 | ✅ | ✅ | 平手 |
| 主题定制 | CSS Variables，灵活 | Token 机制，稍复杂 | Element Plus ✅ |
| 学习曲线 | 中文文档极好 | 中文文档略少 | Element Plus ✅ |
| **选择** | **Element Plus** | | ✅ |

#### ECharts 数据可视化集成

```vue
<!-- 数据看板图表组件 -->
<template>
  <div class="dashboard">
    <el-row :gutter="20">
      <!-- 核心指标卡片 -->
      <el-col :span="6" v-for="card in metrics" :key="card.key">
        <MetricCard :data="card" />
      </el-col>
    </el-row>
    <el-row :gutter="20">
      <!-- 回收量趋势 -->
      <el-col :span="12">
        <EChart :option="recycleTrendOption" height="300px" />
      </el-col>
      <!-- 用户增长趋势 -->
      <el-col :span="12">
        <EChart :option="userGrowthOption" height="300px" />
      </el-col>
    </el-row>
    <!-- 更多图表：材质分布饼图、站点排行柱状图等 -->
  </div>
</template>

<script setup>
import * as echarts from 'echarts'
// option 配置复用图表组件
</script>
```

---

## 七、部署架构

### 7.1 基础设施架构图

```mermaid
graph TB
    subgraph "云端部署 腾讯云 CVM"
        subgraph "Docker Network"
            NGINX["Nginx Container<br/>port: 80/443"]
            
            subgraph "Go Backend"
                BACKEND_A["plastic-chain-backend<br/>port: 8080<br/>replicas: 1-2"]
            end
            
            subgraph "AI Service"
                AI_A["ai-service<br/>port: 8000<br/>GPU instance<br/>replicas: 1"]
            end
            
            DB["MySQL Container<br/>port: 3306"]
            REDIS_C["Redis Container<br/>port: 6379"]
            TD["TDengine Container<br/>port: 6041"]
        end
        
        COS["腾讯云 COS Bucket<br/>images / documents"]
        WX["微信小程序 API<br/>api.weixin.qq.com"]
    end
    
    subgraph "外网"
        PC["C端 用户手机"]
        PM["M端 管理员手机"]
        PB["B端 运营管理电脑"]
    end
    
    PC -->|HTTPS| NGINX
    PM -->|HTTPS| NGINX
    PB -->|HTTPS| NGINX
    
    NGINX -->|/api/v1/ai/*| AI_A
    NGINX -->|/api/v1/*| BACKEND_A
    
    BACKEND_A --> DB
    BACKEND_A --> REDIS_C
    BACKEND_A --> TD
    BACKEND_A --> COS
    AI_A --> COS
    
    BACKEND_A -->|RPC| WX
```

#### 云服务器规格建议（MVP）

| 实例 | 配置 | 数量 | 月费参考 |
|------|------|------|----------|
| 应用服务器 | 2C4G, 50GB SSD | 1台 | ~200元 |
| 数据库服务器 | 2C4G, 100GB SSD | 1台 | ~200元 |
| AI推理服务器 | 2C8G + T4 GPU | 1台 | ~400元 |
| **合计** | — | 3台 | **~800元/月** |

#### Nginx 反向代理配置要点

```nginx
upstream backend {
    server backend:8080;
    keepalive 32;
}

upstream ai_service {
    server ai-service:8000;
    keepalive 16;
}

server {
    listen 80;
    server_name api.plastic-chain.local;
    
    # SSL (生产环境)
    # listen 443 ssl;
    # ssl_certificate /etc/ssl/cert.pem;
    # ssl_certificate_key /etc/ssl/key.pem;
    
    # Gzip
    gzip on;
    gzip_types application/json text/css image/svg+xml;
    
    # Rate limiting
    limit_req_zone $binary_remote_addr zone=ai_limit:10m rate=20r/s;
    
    # AI 服务 (限流)
    location /api/v1/ai/ {
        limit_req zone=ai_limit burst=10 nodelay;
        proxy_pass http://ai_service;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        client_max_body_size 10M;  # 图片上传限制
    }
    
    # 业务服务
    location /api/v1/ {
        proxy_pass http://backend;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }
    
    # 静态资源
    location /static/ {
        alias /var/www/static/;
        expires 30d;
    }
}
```

### 7.2 CI/CD 流水线

```mermaid
graph LR
    CODE[代码提交<br/>GitHub/Gitee] --> BUILD[Docker Build]
    BUILD --> TEST[Unit Test + Integration Test]
    TEST --> DEPLOY[Docker Compose Deploy]
    DEPLOY --> VERIFY[Health Check]
    
    subgraph "GitHub Actions"
        CODE --> BUILD --> TEST --> DEPLOY --> VERIFY
    end
```

**docker-compose.yml（MVP 一键部署）：**

```yaml
version: '3.8'
services:
  nginx:
    image: nginx:1.25-alpine
    ports: ["80:80", "443:443"]
    volumes:
      - ./nginx/nginx.conf:/etc/nginx/nginx.conf:ro
      - ./nginx/ssl:/etc/ssl:ro
    depends_on: [backend, ai-service]

  backend:
    build: ./backend
    environment:
      - DATABASE_URL=mysql://root:password@mysql:3306/plastic_chain
      - REDIS_URL=redis://redis:6379/0
      - TDENGINE_URL=taos://tdengine:6041
      - JWT_SECRET=${JWT_SECRET}
    depends_on: [mysql, redis, tdengine]

  ai-service:
    build: ./ai-service
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              capabilities: [gpu]
    environment:
      - MODEL_PATH=/models/yolov8n-plastic.pt
    volumes:
      - ./ai-service/models:/models

  mysql:
    image: mysql:8.0
    environment:
      - MYSQL_ROOT_PASSWORD=password
      - MYSQL_DATABASE=plastic_chain
    volumes:
      - mysql-data:/var/lib/mysql
      - ./sql/migrations:/docker-entrypoint-initdb.d

  redis:
    image: redis:7-alpine

  tdengine:
    image: tdengine/tdengine:3.4.4

volumes:
  mysql-data:
```

#### 数据库迁移方案

```
使用 golang-migrate (轻量、Go 生态友好)

目录结构:
sql/migrations/
  ├── 0001_create_users_table.up.sql
  ├── 0001_create_users_table.down.sql
  ├── 0002_create_recycling_orders_table.up.sql
  ├── 0002_create_recycling_orders_table.down.sql
  └── ...

每次部署前自动执行: migrate -path sql/migrations -database "$DATABASE_URL" up
```

### 7.3 监控与告警

| 层面 | 方案 | 说明 |
|------|------|------|
| **日志收集** | Go `zap` Structured Logger → JSON → file | MVP 阶段本地文件即可，V2.0 考虑 Loki |
| **健康检查** | `/api/v1/healthz` 接口 | Nginx upstream check 探测后端存活 |
| **关键指标** | Prometheus + Grafana（可选） | Go SDK `promhttp` 暴露 metrics |
| **错误追踪** | Sentry（开源版自托管） | Go + Vue SDK，捕获运行时异常 |
| **告警** | 企业微信 webhook 机器人 | 服务宕机、AI 识别错误率 >5% 时推送 |

---

## 八、安全设计

### 8.1 数据安全

| 措施 | 实现 |
|------|------|
| **敏感信息加密** | 手机号、学号使用 AES-256-GCM 加密存储，密钥从环境变量读取 |
| **脱敏展示** | 前端展示 `138****5678`，仅管理员权限可查看明文 |
| **数据传输** | 全站 HTTPS（Let's Encrypt 免费证书） |
| **定期备份** | MySQL 每日凌晨自动 dump，保留 7 天；COS 开启版本控制 |

### 8.2 接口安全

| 措施 | 实现 |
|------|------|
| **WAF 防护** | 腾讯云 WAF 基础版（~100元/月）或 Nginx 基础规则 |
| **限流** | Nginx `limit_req` + Redis 计数器，单 IP AI 接口 ≤20次/秒 |
| **熔断** | Go `hystrix-go`，AI 服务超时 >3s 自动熔断，降级为"稍后重试" |
| **CORS** | 严格白名单，仅允许微信小程序域名和管理后台域名 |
| **防 CSRF** | 所有 API 使用 JWT Bearer Token，不依赖 Cookie |

### 8.3 链上存证安全

| 措施 | 实现 |
|------|------|
| **合约权限** | 仅服务管理员地址可写入存证数据 |
| **不可篡改性** | 业务数据先 SHA-256 哈希，再将哈希写入链上 |
| **审计日志** | 所有 `OnChainRecord` 写入操作写业务日志 |

### 8.4 隐私合规

| 要求 | 实现 |
|------|------|
| **个人信息保护** | 《隐私政策》弹窗，用户注册时同意 |
| **数据存储本地化** | 服务器和数据全部在中国大陆 |
| **数据最小化** | 不采集人脸、指纹等生物特征 |
| **删除权** | 用户可申请注销账号，数据匿名化处理 |

---

## 九、项目文件目录结构

### 9.1 Monorepo 目录结构

```
plastic-chain/
├── backend/                     # Go 后端服务
│   ├── cmd/
│   │   └── server/
│   │       └── main.go          # 服务入口
│   ├── internal/
│   │   ├── handler/             # HTTP handlers (Gin route handlers)
│   │   │   ├── auth_handler.go
│   │   │   ├── user_handler.go
│   │   │   ├── recycle_handler.go
│   │   │   ├── product_handler.go
│   │   │   ├── exchange_handler.go
│   │   │   ├── source_handler.go
│   │   │   ├── carbon_handler.go
│   │   │   ├── points_handler.go
│   │   │   └── admin_handler.go
│   │   ├── service/             # 业务逻辑层
│   │   │   ├── user_service.go
│   │   │   ├── recycle_service.go
│   │   │   ├── ai_service.go         # AI 服务客户端
│   │   │   ├── points_service.go
│   │   │   ├── source_service.go
│   │   │   ├── carbon_service.go
│   │   │   ├── product_service.go
│   │   │   ├── exchange_service.go
│   │   │   ├── dispatch_service.go     # V2.0 调度
│   │   │   └── blockchain_service.go   # 链上存证
│   │   ├── model/               # 数据模型 (GORM structs)
│   │   │   ├── user.go
│   │   │   ├── carbon_account.go
│   │   │   ├── points_transaction.go
│   │   │   ├── recycling_order.go
│   │   │   ├── recovery_point.go
│   │   │   ├── product.go
│   │   │   ├── production_batch.go
│   │   │   ├── exchange_order.go
│   │   │   ├── source_record.go
│   │   │   ├── merchant.go
│   │   │   └── carbon_coefficient.go
│   │   ├── middleware/          # 中间件
│   │   │   ├── auth.go          # JWT 认证
│   │   │   ├── rbac.go          # 角色权限
│   │   │   ├── rate_limit.go    # 限流
│   │   │   ├── cors.go          # 跨域
│   │   │   └── logger.go        # 结构化日志
│   │   └── config/              # 配置管理
│   │       ├── config.go
│   │       └── database.go
│   ├── pkg/                     # 公共工具包
│   │   ├── idgen/               # ID 生成器
│   │   ├── crypto/              # 加密工具
│   │   └── response/            # 统一响应封装
│   ├── sql/
│   │   └── migrations/          # 数据库迁移脚本
│   ├── Makefile
│   └── go.mod
│
├── ai-service/                  # Python AI 识别服务
│   ├── models/                  # 训练好的模型权重
│   │   └── yolov8n-plastic.pt
│   ├── train/                   # 训练脚本
│   │   ├── train.py
│   │   ├── dataset.py
│   │   └── augment.py
│   ├── api/                     # 推理 API
│   │   ├── main.py              # FastAPI 入口
│   │   ├── inference.py         # YOLO 推理
│   │   ├── preprocessing.py     # 图像预处理
│   │   └── postprocessing.py    # 轮廓检测 + 重量估算
│   ├── requirements.txt
│   └── Dockerfile
│
├── frontend/                    # 前端
│   ├── miniapp/                 # 微信小程序
│   │   ├── app.js
│   │   ├── app.json
│   │   ├── app.wxss
│   │   ├── project.config.json
│   │   ├── pages/
│   │   │   ├── index/           # 首页
│   │   │   ├── ai-recycle/      # AI 回收
│   │   │   ├── mall/            # 积分商城
│   │   │   ├── source/          # 溯源中心
│   │   │   └── profile/         # 个人中心
│   │   ├── components/          # 共享组件
│   │   ├── utils/               # 工具函数
│   │   ├── services/            # API 请求层
│   │   └── static/              # 静态资源
│   └── admin/                   # Web 管理后台 (Vue3 + Vite + Element Plus)
│       ├── index.html
│       ├── package.json
│       ├── vite.config.ts
│       ├── tsconfig.json
│       ├── tailwind.config.ts
│       ├── src/
│       │   ├── main.ts
│       │   ├── App.vue
│       │   ├── router/          # 路由配置
│       │   ├── stores/          # Pinia 状态管理
│       │   ├── views/           # 页面视图
│       │   │   ├── dashboard/
│       │   │   ├── users/
│       │   │   ├── products/
│       │   │   ├── orders/
│       │   │   └── settings/
│       │   ├── components/      # 页面组件
│       │   ├── composables/     # 组合式函数
│       │   └── utils/
│       └── public/
│
├── shared/                      # 共享文件
│   └── openapi.yaml             # OpenAPI 3.0 API 定义
│
├── deploy/                      # 部署配置
│   ├── docker-compose.yml
│   ├── nginx/
│   │   └── nginx.conf
│   └── scripts/
│       ├── backup.sh            # 数据库备份
│       ├── deploy.sh            # 一键部署
│       └── healthcheck.sh       # 健康检查
│
├── docs/                        # 文档
│   ├── system_design.md         # 本架构设计文档
│   ├── class-diagram.mermaid    # 类图
│   └── sequence-diagram.mermaid # 序列图
│
├── tests/                       # 测试
│   ├── backend/                 # Go 单元测试
│   │   ├── handler_test.go
│   │   └── service_test.go
│   ├── frontend/                # 前端 E2E 测试
│   │   └── miniapp/
│   └── ai/                      # AI 模型测试
│       └── evaluate.py
│
├── .gitignore
├── README.md
└── Makefile                     # 全局 make 命令
```

### 9.2 各模块关键技术栈清单

| 模块 | 技术栈 | 版本约束 |
|------|--------|----------|
| 后端 | Go + Gin + GORM | go ≥ 1.21, gin ≥ 1.9, gorm ≥ 1.25 |
| AI 服务 | Python 3.11 + FastAPI + YOLOv8 + OpenCV | python ≥ 3.11, ultralytics ≥ 8.0, opencv ≥ 4.8 |
| 小程序 | 微信原生框架 | 基础库 ≥ 2.30.0 |
| 管理后台 | Vue3 + Vite + TypeScript + Element Plus | vue ≥ 3.4, vite ≥ 5.0, element-plus ≥ 2.4 |
| 数据库 | MySQL | ≥ 8.0 |
| 缓存 | Redis | ≥ 7.0 |
| 时序库 | TDengine | ≥ 3.4 |
| 容器化 | Docker + docker-compose | docker ≥ 24.0 |
| API 文档 | OpenAPI 3.0 | — |

---

## 十、技术方案优缺点对比

### 10.1 Go vs Spring Boot 后端框架对比

| 维度 | Go (Gin) | Spring Boot | 适用性评估 |
|------|----------|-------------|-----------|
| **学习曲线** | 简洁，语法少，上手快 | 较陡，注解/配置繁多 | Go ✅ MVP 团队规模小 |
| **编译部署** | 单一二进制，零依赖 | JVM 运行时，部署较重 | Go ✅ |
| **内存占用** | ~20MB 基线 | ~300MB 基线 | Go ✅ 节省云资源 |
| **高并发** | Goroutine 原生支持 | 线程池，需调优 | Go ✅ |
| **生态成熟度** | Go 生态中等 | Java 生态最成熟 | Spring Boot ✅ |
| **开发效率** | 快（简单直接） | 中等（ boilerplate 较多） | Go ✅ |
| **MVP 结论** | **推荐 ✅** | 备选 ⚠️ | Go 更适合 4人团队 4周 MVP |

### 10.2 微信原生小程序 vs UniApp 对比

| 维度 | 微信原生小程序 | UniApp | 适用性评估 |
|------|---------------|--------|-----------|
| **功能完整性** | 100% 覆盖微信新 API | 滞后 1-2 个月 | 原生 ✅ |
| **性能** | 最优 | 有 JSBridge 开销 | 原生 ✅ |
| **跨平台** | 仅微信 | 鸿蒙/支付宝/APP... | UniApp ✅ |
| **团队需求** | 仅微信生态 | 多端分发 | **仅微信 → 原生 ✅** |
| **MVP 结论** | **推荐 ✅** | 不推荐 | UniApp 的跨平台优势在此场景无价值 |

### 10.3 FISCO BCOS vs 蚂蚁链存证对比

| 维度 | FISCO BCOS v3 | 蚂蚁链开放接口 | 适用性评估 |
|------|--------------|----------------|-----------|
| **费用** | 免费 | ~200 元/年 | FISCO ✅ 零成本 |
| **部署** | 需配置 4 节点联盟链 | 零部署，HTTP API | 蚂蚁链 ✅ 更简单 |
| **可控性** | 完全自主 | 依赖第三方平台 | FISCO ✅ |
| **合规** | 需自行关注 | 平台已合规 | 蚂蚁链 ✅ |
| **校园 MVP** | 可单机/Docker 跑通 | API 调用有限流 | FISCO ✅ 自主可控 |
| **V2.0 升级** | 可随时切换到蚂蚁链 | — | 两种方案可兼容 |
| **MVP 结论** | **推荐 ✅ 但要求团队有 Linux 运维能力** | 备选 ⚠️ 如果团队不熟悉区块链部署直接用 |

### 10.4 TDengine vs InfluxDB 时序数据库对比

见 §4.4 详细对比。**TDengine 在写入性能、查询性能、国内支持方面全面占优**，推荐 TDengine。

### 10.5 SQLite（纯离线 Demo 场景）是否适用？

| 场景 | 评估 |
|------|------|
| **AI 识别服务本地 Demo** | ✅ 适用！开发阶段可用 SQLite 缓存标注数据 |
| **生产业务数据库** | ❌ 不适用。无并发写入能力，网络访问受限，无法支撑多端同时在线 |
| **管理后台本地调试** | ⚠️ 可选。前端 Admin 开发时可 mock 数据，不需要真实 SQLite |
| **MVP 结论** | AI 开发阶段可用，**生产环境不使用 SQLite** |

---

## 十一、待明确事项与风险

### 11.1 需团队确认的技术决策点

| 决策点 | 推荐方案 | 备选方案 | 需要确认 |
|--------|----------|----------|----------|
| 后端语言 | Go (Gin) | Spring Boot | 团队成员是否熟悉 Go？ |
| 区块链存证 | FISCO BCOS | 蚂蚁链 | 团队是否有区块链部署经验？ |
| AI 训练数据规模 | 初期 2000 张 | 需要更多？ | 是否有历史数据可用？ |
| MVP 是否包含加工坊协作端 | V1.1 再上 | MVP 内置 | 时间是否允许？ |

### 11.2 潜在技术风险与应对

| 风险 | 影响 | 概率 | 应对措施 |
|------|------|------|----------|
| AI 识别初期准确率不足 | 用户信任下降 | 高 | "AI初判 + 人工复核"模式兜底 |
| 校园场景塑料样本不足 | 模型泛化差 | 中 | 多渠道采集 + 数据增强 |
| 微信审核政策变化 | 小程序下架风险 | 低 | 关注微信公众平台公告，随时调整 |
| TDengine 团队无使用经验 | 学习成本高 | 中 | TDengine 文档优秀，3天内可上手 |
| 云服务器成本超预期 | 预算超支 | 低 | MVP 阶段低配即可，弹性伸缩 |

### 11.3 MVP 阶段的裁剪策略

为保障 4 周 MVP 交付，以下内容可裁剪：

| 功能 | MVP 是否包含 | 说明 |
|------|:------------:|------|
| 链上存证 | ❌ V1.1 | MVP 用数据库存证记录代替，V1.1 接入区块链 |
| 分布式调度 | ❌ V2.0 | V2.0 实现 |
| 排行榜 | ❌ V1.1 | V1.1 实现 |
| 分享海报 | ❌ V1.1 | V1.1 实现 |
| 加工坊协作端 | ❌ V1.1 | V1.1 上线 |
| 多站点管理 | ⚠️ 基础版 | MVP 仅支持单校区，数据结构预留 multi-station 字段 |
| ESG 对接 | ❌ V2.0 | V2.0 实现 |
| 配送功能 | ❌ MVP 仅自提 | V1.1 考虑配送 |

---

## 附录 A: API 统一响应格式

```json
// 成功响应
{
  "code": 0,
  "message": "success",
  "data": {}
}

// 错误响应
{
  "code": 40001,
  "message": "invalid_request",
  "data": null
}

// 分页响应
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [...],
    "total": 128,
    "page": 1,
    "page_size": 20
  }
}
```

## 附录 B: 错误码规范

| 错误码前缀 | 含义 | 示例 |
|------------|------|------|
| 0 | 成功 | — |
| 400xx | 请求错误 | 40001=参数无效, 40002=格式错误 |
| 401xx | 认证失败 | 40101=未登录, 40102=Token过期 |
| 403xx | 权限不足 | 40301=无权操作 |
| 402xx | 业务拒绝 | 40201=积分不足 |
| 404xx | 资源不存在 | 40401=商品不存在 |
| 429xx | 频率限制 | 42901=请求过于频繁 |
| 500xx | 服务端错误 | 50001=内部错误 |