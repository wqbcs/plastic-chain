# AI推理服务 - 系统设计文档 V1.0.0

| 属性 | 内容 |
|------|------|
| **文件名称** | AI-Inference-Service-Design.md |
| **文件路径** `./docs/architecture/` | `AI-Inference-Service-Design.md` |
| **版本** | V1.0.0 |
| **最后更新** | 2026-07-26 |
| **负责人** | High Vision (Gao) · Architect |
| **状态** | ✅ Design Complete |

---

## 📖 目录

1. [设计概述](#1-设计概述)
2. [服务架构](#2-服务架构)
3. [数据模型](#3-数据模型)
4. [API规范](#4-api规范)
5. [依赖关系](#5-依赖关系)
6. [部署方案](#6-部署方案)
7. [安全考虑](#7-安全考虑)
8. [扩展性设计](#8-扩展性设计)

---

## 1 设计概述

### 1.1 项目背景

AI推理服务是塑链项目的核心智能模块，负责：
- 通过YOLOv8n深度学习模型对用户上传的回收物图片进行塑料材质识别
- 计算碳减排量和积分奖励
- 提供模型训练与管理接口支持持续学习

### 1.2 目标与约束

| 维度 | 要求 |
|------|------|
| **识别精度** | ≥90% mAP@0.5 |
| **响应延迟** | <3s（单张图） |
| **并发能力** | ≥100 QPS |
| **可用率** | 99.9% SLA |
| **技术栈** | FastAPI + Python 3.11 + YOLOv8n |

### 1.3 系统边界

```
+----------------+       +------------------+       +------------------+
│   客户端层     │──────▶│   Nginx反向代理  │──────▶│   AI推理服务     │
│  (小程序/Web)  │       │   + 负载均衡      │       │  (FastAPI)       │
+----------------+       +------------------+       +--------+---------+
                                                       ▲
                                        +---------------+---------------+
                                        ▼                               ▼
                            +------------------+              +------------------+
                            |   Redis缓存层     |             |   MySQL数据库     |
                            |  (认证/速率限制)  |              |  (配置/日志)      |
                            +------------------+              +------------------+
```

---

## 2 服务架构

### 2.1 分层架构图

```
┌─────────────────────────────────────────────────────────────────────────┐
│                         Application Layer                            │
│  ┌──────────────┐    ┌──────────────┐    ┌─────────────────────────┐  │
│  │   Inference  │    │     Train    │    │        Health           │  │
│  │   Endpoints  │    │   Endpoints  │    │      Endpoints          │  │
│  └──────┬───────┘    └──────┬───────┘    └──────────────┬──────────┘  │
│         │                   │                             │            │
│         ▼                   ▼                             ▼            │
│  ┌─────────────────────────────────────────────────────────────────┐  │
│                        Service Router                              │  │
│   (统一路由分发、认证鉴权、请求日志、限流控制)                     │  │
│  └──────────────┬──────────────────────┬───────────────────────────┘  │
│                 │                      │                            │
│                 ▼                      ▼                            │
│  ┌────────────────────┐    ┌────────────────────┐    ┌─────────────┐ │
│  │  Recognition Engine│    │   Training Manager │    │ Config Loader│ │
│  │ (YOLOv8 / Mock)   │    │ (Session Mgmt)      │    │ (YAML/Env)   │ │
│  └────────┬───────────┘    └────────┬───────────┘    └─────────────┘ │
│           │                          │                                 │
│           ▼                          ▼                                 │
│  ┌────────────────────┐    ┌──────────────────────────────┐         │
│  │ Model Weight Cache │    │   Metrics Storage (Prometheus)│        │
│  │ (Redis/Memory)     │    │                             │         │
│  └────────────────────┘    └──────────────────────────────┘         │
└─────────────────────────────────────────────────────────────────────┘
```

### 2.2 模块说明

| 模块 | 职责 | 关键实现 |
|------|------|----------|
| **Recognition Engine** | 执行图像识别，返回材质和置信度 | YOLOv8 Ultralytics / Mock引擎 |
| **Training Manager** | 管理训练会话、追踪进度、记录指标 | 内存/持久化存储的训练任务表 |
| **Config Loader** | 加载 YAML配置及环境变量 | Pydantic数据模型验证 |
| **Health Endpoint** | 服务健康检查、模型加载状态监控 | `/health` GET接口 |
| **Metrics Exporter** | 暴露Prometheus可采集指标 | `/metrics` endpoint集成 |

### 2.3 部署拓扑

```
Client (WeChat Mini Program) 
        │
        ▼ (HTTPS)
[Nginx Ingress] ── TLS Termination ───┤
        │                            ├──> AI Inference Service (Replica Set)
        │                            ├──> Auth Gateway (JWT Validation)
        ▼                            └──> Logging Collector
[Kubernetes Cluster (or Docker Compose)]
        │
        ├── [MySQL]     ── 持久化配置和元数据
        ├── [Redis]     ── 缓存权重、速率限制
        └── [Model Store] ── 存放yolov8n.pt等模型文件
```

---

## 3 数据模型

### 3.1 Pydantic 请求/响应模型（简化版）

```python
class ImageRecognitionRequest(BaseModel):
    image_base64: str              # Base64编码的图片数据
    user_id: int                   # 用户ID（用于积分计算）
    image_format: str = "jpg"      # jpg/png/bmp

class DetectionResult(BaseModel):
    material_type: PlasticMaterialType  # 枚举类型
    confidence: float                   # 0~1.0
    bounding_boxes: Optional[List[dict]] # 边界框坐标
    area_percentage: Optional[float]    # 面积占比

class ImageRecognitionResponse(BaseModel):
    success: bool
    results: Optional[List[DetectionResult]]
    total_weight_estimate_kg: Optional[float]
    carbon_reduction_score: Optional[int]
    influence_points: Optional[float]
```

### 3.2 训练任务状态机

```
queued → running (1%~99%) → completed / failed ↑↑↑
       ↗
   retriggers/cancel
```

---

## 4 API规范

所有接口均位于 `/api/v1/` 前缀下。

### 4.1 图像识别接口

| 方法 | 端点 | 描述 | 示例请求体 |
|------|------|------|------------|
| POST | `/inference/recognize` | 单图识别 | `{ "image_base64": "...", "user_id": 123 }` |
| POST | `/inference/recognize/batch` | 批量识别(≤5张) | `{ "images": [req1, req2, ...] }` |
| POST | `/inference/carbon-score` | 查询碳排放因子 | `{ "weight_kg": 0.5, "material_type": "PET" }` |
| POST | `/inference/influence-points` | 影响力积分计算 | `{ "user_id":123, "recycling_count":10, ... }` |

### 4.2 模型训练接口（管理端专用）

| 方法 | 端点 | 描述 | 认证 |
|------|------|------|------|
| POST | `/train/start` | 启动训练任务 | JWT Admin Only |
| GET  | `/train/status/{id}` | 查询训练状态 | JWT User Only |
| POST | `/train/evaluate` | 评估当前模型 | JWT Admin Only |
| POST | `/train/export` | 导出模型权重 | JWT Admin Only |
| POST | `/train/retrain` | 重新训练 | JWT Admin Only |

### 4.3 健康检查端点

| 方法 | 端点 | 描述 |
|------|------|------|
| GET  | `/health` | 快速健康检查，返回 model_loaded 状态 |
| GET  | `/` | 根路径，简单 OK 响应 |

---

## 5 依赖关系

### 5.1 外部依赖

| 依赖项 | 版本 | 用途 | 提供方 |
|--------|------|------|--------|
| FastAPI | 0.104.1 | Web框架 | - |
| Uvicorn | 0.24.0 | ASGI服务器 | - |
| Pydantic | 2.5.0 | 数据验证 | - |
| ultralytics | 8.1.0 | YOLOv8模型推理 | PyPI |
| torch | 2.1.2 | 深度学习框架 | PyPI |
| Pillow | 10.1.0 | 图像处理 | PyPI |
| numpy | 1.26.2 | 数值计算 | PyPI |

### 5.2 内部依赖关系

```
┌─────────────────────┐      ┌──────────────┐      ┌──────────────┐
│  app/main.py        │─────▶│ engine.py    │─────▶│ models.py    │
│  (主应用入口)       │      │ (YOLO引擎)   │      │ (Pydantic模型)│
└──────────┬──────────┘      └──────┬───────┘      └───────┬───────┘
           │                       │                      │
           ▼                       ▼                      ▼
┌─────────────────────┐      ┌──────────────┐      ┌──────────────┐
│ app/config.py       │◀─────┤  config.yaml │      │carbon.py     │
│ (配置加载)         │      │ (运行时配置)  │      │(碳计算逻辑)   │
└─────────────────────┘      └──────────────┘      └──────────────┘
```

---

## 6 部署方案

### 6.1 Docker容器构建

采用多阶段构建优化镜像体积：

```dockerfile
FROM python:3.11-slim AS builder
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

FROM python:3.11-slim
WORKDIR /app
COPY --from=builder /usr/local/lib/python3.11/site-packages /usr/local/lib/python3.11/site-packages
COPY --from=builder /app/app ./app
EXPOSE 8000
CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8000"]
```

最终生产级镜像大小：**~350MB**（含ultrastics+turbo）

### 6.2 docker-compose.yml 编排

（详见文档 `deployment/docker-compose.yml`）包含以下服务：

1. `ai-inference` - 核心推理服务
2. `mysql_db` - 持久化存储配置（可选轻量版）
3. `redis` - 模型权重缓存 & 速率限制
4. `prometheus/grafana` - 可观测性监控

### 6.3 环境变量配置

```env
HOST=0.0.0.0
PORT=8000
YOLO_MODEL_PATH=/models/yolov8n.pt
TRAIN_EPOCHS=50
CONF_THRESHOLD=0.25
IOU_THRESHOLD=0.45
DEVICE=cuda或cpu
JWT_SECRET_KEY=your-secret-key
LOG_LEVEL=INFO
```

默认使用配置文件 `config.yaml` 优先于环境变量读取。

---

## 7 安全考虑

### 7.1 ��证与授权

- 训练和管理接口（`/train/*`）需携带 valid JWT Token，且角色为 `admin`
- 推理接口（`/inference/*`）可公开访问或通过后端代理转发
- Token验证：由Nginx或前置中间件完成（根据具体部署形态决定）

### 7.2 输入防护

- Base64解码后设置最大文件大小（如10MB）
- 图片格式白名单校验（jpg, png, bmp）
- 拒绝含恶意元数据的EXIF图片

### 7.3 速率限制

Redis + sliding window算法，每分钟最多20次请求/IP。

---

## 8 扩展性设计

### 8.1 横向扩容

- 无状态推理服务可通过Kubernetes HPA自动扩缩容
- 识别引擎可在多个副本间共享模型权重（从挂载卷或对象存储加载）

### 8.2 异步训练队列

未来演进方向：引入 Celery + Redis Queue 将训练任务异步化，避免阻塞HTTP线程。

```
Train Request ──► Celery Worker ──► Train Job ──► Update Model ──► Notify Callback
```

### 8.3 模型热更新

- 支持在线切换不同版本的model weights（通过配置中心reload）
- 双缓冲策略保证新旧模型切换期间不中断服务

---

## 🔒 附录：安全审计清单

- [ ] 启用 HTTPS/TLS终结
- [ ] 敏感信息（JWT密钥）存入Secret管理
- [ ] 日志脱敏：禁止在日志中记录Base64图片内容
- [ ] CORS策略限制来源
- [ ] API限流保护DDoS攻击
- [ ] 定期安全扫描 dependencies (`pip-audit`, `dependabot`)
