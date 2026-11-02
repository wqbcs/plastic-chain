# AI推理服务 - 架构设计文档 V1.0.0

| 属性 | 内容 |
|------|------|
| **文件名称** | AI-Inference-Architecture.md |
| **文件路径** `./docs/architecture/` | `AI-Inference-Architecture.md` |
| **版本** | V1.0.0 |
| **最后更新** | 2026-07-26 |
| **负责人** | High Vision (Gao) · Architect |
| **状态** | ✅ Design Complete |

---

## 📖 目录

1. [系统上下文](#1-系统上下文)
2. [架构决策记录](#2-架构决策记录)
3. [分层架构图](#3-分层架构图)
4. [模块划分](#4-模块划分)
5. [数据流设计](#5-数据流设计)
6. [部署拓扑](#6-部署拓扑)
7. [容错与弹性](#7-容错与弹性)
8. [可观测性](#8-可观测性)
9. [附录：Mermaid流程图](#9-附录-mermaid流程图)

---

## 1 系统上下文

### 1.1 业务场景

用户通过微信小程序上传回收物照片 → 前端将图片Base64编码后发送给后端Go服务 → Go服务调用AI推理服务（FastAPI）进行塑料材质识别 → 返回识别结果、碳减排量、积分奖励 → 后端写入订单和碳账户积分。

### 1.2 外部接口依赖

| 接口名 | 提供方 | 协议 | 说明 |
|--------|--------|------|------|
| `/api/v1/inference/recognize` | AI Inference Service | HTTP POST | 单图识别 |
| `/api/v1/inference/recognize/batch` | AI Inference Service | HTTP POST | 批量识别 |
| `/health` | All Services | GET | 健康检查 |
| Metrics endpoint | Prometheus scraping | GET | `/metrics` |

---

## 2 架构决策记录 (ADR)

### ADR-2026-001: 技术栈选择 FastAPI + Uvicorn

**问题**: 如何选择合适的Python Web框架构建AI推理服务？

**选择**: FastAPI + Uvicorn

**理由**:
- 原生支持异步IO，适合I/O密集的推理请求
- 自动生成OpenAPI文档（/docs），便于调试和对接
- 内建Pydantic数据模型验证，减少代码量
- 社区活跃，星⭐20k+，生产就绪

**替代方案评估**:
- Flask: 同步模型，扩展性差 ✘
- Django: 过重，不适合微服务 ✘
- Starlette: 过于底层，需自行搭建 ✘

**状态**: Accepted

---

### ADR-2026-002: YOLOv8n作为基础模型

**问题**: 选用何种目标检测模型进行塑料材质分类？

**选择**: YOLOv8n（nano版本）预训练权重

**理由**:
- 速度-精度平衡最佳，推理速度≥100 FPS
- Ultralytics官方维护良好，生态完整
- 支持ONNX/TensorRT导出，便于部署优化
- 易于微调（fine-tune）特定塑料类别

**权衡**:
- 精度略低于YOLOv8s/m/l，但对本场景已足够
- 如需更高精度后续可升级至YOLOv8s

**状态**: Accepted

---

### ADR-2026-003: 容器化部署策略

**问题**: 如何组织服务和依赖的打包与部署？

**选择**: Docker + docker-compose编排 + 多阶段Docker构建

**理由**:
- 环境一致性好，Dev/Prod体验统一
- 镜像可移植，便于Kubernetes迁移
- 依赖隔离良好，避免冲突
- Compose支持一键启停所有关联服务

**状态**: Accepted

---

## 3 分层架构图

```
┌─────────────────────────────────────────────────────────────────────┐
│                     Presentation Layer (Client)                    │
│  ┌──────────────┐   ┌──────────────┐   ┌────────────────────────┐ │
│  │ 微信小程序    │   │   Vue3管理端 │   │     Web/Browser        │ │
│  │  (C端页面)   │   │  (Admin UI)  │   │                         │ │
│  └──────┬───────┘   └──────┬───────┘   └──────────────┬───────────┘ │
│         │                 │                           │             │
│         ▼                 ▼                           ▼             │
│  ┌─────────────────────────────────────────────────────────────┐   │
│                  Application Gateway (Nginx / Kong)            │   │
│       (路由分发、HTTPS终结、JWT认证、速率限制、日志)          │   │
│  └─────────────────────────────────────────────────────────────┘   │
│                                 ▲                               │
│                                 │                                 │
│         ┌───────────────────────┼───────────────────────────────┐   │
│         ▼                       ▼                       ▼        │
│  ┌──────────┐           ┌──────────┐           ┌──────────┐     │
│  │ Backend  │           │  AI      │           │  Admin   │     │
│  │  Go API  │         │Inference │         │  Frontend  │     │
│  │ (HTTP)   │         │(FastAPI)  │         │ (Vue3)     │     │
│  └────┬─────┘           └────┬─────┘           └────┬─────┘     │
│       │                      │                      │           │
│       └──────────┬───────────┴───────────┬───────────┘           │
│                  ▼                      ▼                        │
│        ┌──────────────────┐   ┌──────────────────┐                │
│        │   MySQL DB       │   │   Redis Cache    │                │
│        │  (数据存储)      │   │  (Session/Rate)  │                │
│        └──────────────────┘   └──────────────────┘                │
└─────────────────────────────────────────────────────────────────────┘
```

---

## 4 模块划分

AI推理服务内部采用清晰的三层架构（Clean Architecture风格）：

```
app/
├── main.py                    # FastAPI入口点，注册router，配置中间件
├── config.py                  # 配置加载，基于pydantic dataclass验证
├── carbon.py                  # 碳减排量计算核心算法
├── engine.py                  # YOLOv8塑料识别引擎（含mock模式）
├── models.py                  # Pydantic request/response模型定义
├── response.py               # 统一响应封装函数
│
└── endpoints/                # 路由处理函数（按功能拆分）
    ├── __init__.py
    ├── inference.py          # 图像识别相关接口 (/inference/*)
    ├── train.py              # 模型训练管理接口 (/train/*)
    └── health.py             # 健康检查接口 (/health)
```

### 4.1 核心模块职责

| 模块 | 文件 | 主要职责 | 关键类/函数 |
|------|------|----------|-------------|
| **入口** | `app/main.py` | 应用初始化、中间件注册、路由挂载 | `FastAPI()`, `setup_logging()` |
| **配置** | `app/config.py` | 加载 `config.yaml` 和环境变量，提供typed配置接口 | `AppConfig`, `load_config()` |
| **引擎** | `app/engine.py` | 实际执行YOLO推理或返回模拟结果 | `PlasticRecognitionEngine`, `recognize()` |
| **算法** | `app/carbon.py` | 碳减排公式、影响力积分计算逻辑 | `calculate_carbon_score()`, `calculate_influence_points()` |
| **模型** | `app/models.py` | 请求/响应的Pydantic结构定义，自动文档生成 | `ImageRecognitionRequest`, `DetectionResult`等 |
| **响应** | `app/response.py` | 统一JSON响应格式封装 | `success_response()`, `error_response()` |
| **路由** | `app/endpoints/*.py` | FastAPI路由处理器，具体业务逻辑调度 | `recognize_image`, `start_training`等 |

---

## 5 数据流设计

### 5.1 单次推理请求数据流（序列图简化版）

```
client          gateway       app.main       engine.py        carbon.py
   │               │             │               │                   │
   │─POST/recognize─→→→→→→→→→─→│ router.dispatch │                   │
   │               │             │               │                   │
   │               │             │──recognize───▶│ engine.recognize  │
   │               │             │               │   └decode_base64→│ PIL Image
   │               │             │               │   └YOLO model.run │ DetectionResult
   │               │             │               │   └estimate_weight│ weight_kg
   │               │             │               └────┬──────────────┘
   │               │             │                  │ carbon_calc
   │               │             │──carbon_score──▶│ calculate_carbon │
   │               │             │               │   └ factor lookup   │
   │               │             │               └────┬───────────────┘
   │               │             │                 │ influence_calc
   │               │             │──influence───▶│ calc_influence   │
   │               │             │               └────┬─────────────┘
   │               │             │──Response─────▶│ success_resp    │
   │               │             │               │                   │
   │←───────────────┤             │               │                   │
   │               │←response────┤               │                   │
   │               │             │               │                   │
```

### 5.2 模型训练流程

```
管理员 POST /train/start (images_base64, labels)
    │
    ├──► 创建训练任务记录 (ID, status="queued")
    ├──► 返回 training_id 给客户端
    │
    └──► (后台)训练worker polling:
            if status=="queued": 启动训练线程
            else: 继续等待...
```

训练完成后通过轮询或Webhook通知前端。

---

## 6 部署拓扑

### 6.1 Docker Compose编排概览（摘录自 `docker-compose.yml`）

```yaml
services:
  ai-inference:
    build: ./ai-inference
    ports: ["8001:8000"]
    volumes:
      - ./models:/models      # 模型权重挂载
      - ./ai-inference/logs: /logs
    environment:
      - YOLO_MODEL_PATH=/models/yolov8n.pt
      - DEVICE=cuda
    healthcheck:
      test: ["CMD", "wget", "--spider", "-t", "3", "http://localhost:8000/health"]
      interval: 30s
      timeout: 10s
      retries: 3
      start_period: 90s   # 给模型加载时间
    depends_on:
      mysql_db:
        condition: service_healthy
```

### 6.2 资源需求估算

| 组件 | CPU | 内存 | 磁盘 | 网络 |
|------|-----|------|------|------|
| **推理服务(Nano模型)** | 1 vCPU | 2GB RAM | ~50MB (模型) | <10MB/s |
| **训练服务(v8m/s)** | 4 vCPU+GPU | 8GB RAM | ~500MB (数据集) | 中 |
| **Redis** | 0.5 vCPU | 1GB RAM | — | 低 |
| **MySQL** | 1 vCPU | 2GB RAM | 10GB+ | 低 |

### 6.3 启动顺序（依赖关系）

1. **先启动** `mysql_db` + `redis` (基础设施)
2. **再启动** `ai-inference` (依赖DB健康检查)
3. **最后启动** `backend` (依赖AI服务可用)

使用docker-compose的 `depends_condition: service_healthy` 自动感知依赖就绪。

---

## 7 容错与弹性

### 7.1 故障降级策略

| 故障场景 | 响应 | 降级措施 |
|----------|------|----------|
| YOLO模型加载失败 | 返回 `degraded`健康状态 | 切换至Mock引擎返回随机但合理结果 |
| Redis不可用 | 不阻塞主流程 | 关闭速率限制，记录警告日志 |
| MySQL连接池满 | 超时拒绝新连接 | 队列缓冲+返回503错误码 |
| AI服务宕机 | Gateway 503 | 客户端重试或排队提示 |

### 7.2 超时配置建议

```python
# uvicorn 配置
uvicorn.run(app, host="0.0.0.0", port=8000, timeout_keep_alive=30)

# Go客户端超时设置
http.Client{Timeout: 10 * time.Second} // 推理平均延迟预期≤5s
```

---

## 8 可观测性

### 8.1 日志结构（JSON格式）

```json
{
  "timestamp": "2026-07-26T23:00:00Z",
  "level": "info",
  "service": "ai-inference",
  "request_id": "req-abc123",
  "msg": "Image recognition completed",
  "user_id": 123,
  "material": "PET",
  "confidence": 0.94,
  "duration_ms": 872
}
```

### 8.2 Prometheus指标（计划集成）

| 指标类型 | 名称 | 描述 |
|----------|------|------|
| `ai_inference_requests_total` | 成功/失败计数 | HTTP status分类统计 |
| `ai_inference_duration_seconds` | 分位数直方图 | p50/p90/p99响应时间 |
| `model_load_status` | gauge | 1=加载成功，0=失败 |
| `queue_depth` | gauge | 训练任务队列长度 |

---

## 9 附录：Mermaid流程图

### 9.1 服务启动流程

```mermaid
sequenceDiagram
    participant DC as Docker Compose
    participant M as MySQL
    participant R as Redis
 participant A as AI Inference

DC->>M: Start mysql_db (port 3306)
DC->>R: Start redis (port 6379)
M-->>DC: Ready (+ healthcheck)
R-->>DC: Ready (+ healthcheck)
DC->>A: Build & run ai-inference
A->>A: Load Config (config.yaml/env)
A->>A: Load YOLO Model (yolov8n.pt)
A->>A: Init UVicorn server (:8000)
A-->>DC: Healthy on /health
DC-->>All: System ready
```

### 9.2 推理请求流程

```mermaid
sequenceDiagram
    participant C as Client
    participant N as Nginx/Gateway
    participant F as FastAPI
    participant E as Engine
    participant C2 as CarbonCalc

C->>F: POST /inference/recognize (base64, user_id)
F->>E: Recognize(image, user_id)
E->>E: Decode Base64 → PIL Image
E->>Y: YOLOv8 Inference
Y-->>E: DetectionResult
E->>E: Estimate Weight (area %)
E-->>F: result, weight
F->>C2: CalculateCarbonScore(weight, material)
C2-->>F: carbon_score, points
F->>C2: CalculateInfluencePoints(user_id, ...)
C2-->>F: influence_points
F->>F: Assemble Response
F->>C: 200 OK JSON
```

---

## 🔚 文档控制

| 修订版本 | 日期 | 作者 | 修改摘要 | 状态 |
|----------|------|------|---------|------|
| V1.0.0   | 2026-07-26 | Gao | Initial draft for AI Inference Service | Released |

> **注意**: 本文档为架构级设计文档，与具体的实现代码保持同步更新。任何涉及模块拆分、API变更、依赖调整的重大重构需经架构评审后再实施。
