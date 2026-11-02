# 塑链・循环再生数字系统 — 项目工程规范文档

## 文档信息

| 字段 | 内容 |
|------|------|
| **版本** | V1.0 |
| **修订日期** | 2026-07-26 |
| **适用产品** | 塑链・循环再生数字系统 V3.0 |
| **对应架构** | 系统架构设计 V1.0 |
| **面向角色** | 全栈开发团队（Go/Python/前端） |

---

## 一、项目整体目录结构

```
plastic-chain/
├── backend/                     # Go (Gin) 后端服务
│   ├── cmd/                     # 入口程序
│   │   └── server/main.go       # 主程序入口
│   ├── internal/                # 业务逻辑
│   │   ├── handler/             # HTTP handlers（路由分发层）
│   │   ├── service/             # 业务服务层（核心逻辑）
│   │   ├── model/               # 数据模型（ORM struct）
│   │   ├── middleware/          # 中间件（JWT、CORS、日志、限流）
│   │   ├── repository/          # 数据访问层（数据库操作）
│   │   ├── config/              # 配置管理
│   │   └── dto/                 # 数据传输对象
│   ├── pkg/                     # 公共工具包
│   │   ├── crypto/              # AES-256-GCM 加密工具
│   │   ├── jwt/                 # JWT Token 生成验证
│   │   ├── logger/              # 日志封装
│   │   ├── response/            # 统一响应封装
│   │   ├── errcode/             # 错误码定义
│   │   └── cache/               # Redis 缓存工具
│   ├── sql/                     # 数据库相关
│   │   ├── migrations/          # Flyway 风格迁移文件
│   │   │   ├── V001__init_schema.sql
│   │   │   ├── V002__create_exchange_items.sql
│   │   │   └── ...
│   │   └── seed/                # 种子数据
│   │       └── carbon_coefficients.sql
│   ├── tests/                   # 测试
│   │   ├── unit/                # 单元测试
│   │   ├── integration/         # 集成测试
│   │   └── e2e/                 # 端到端测试
│   ├── api_spec/                # API 定义
│   │   └── openapi.yaml         # OpenAPI 3.0 规范
│   ├── go.mod
│   ├── go.sum
│   ├── Makefile
│   └── Dockerfile
├── ai-service/                  # Python AI 推理服务
│   ├── app/
│   │   ├── main.py              # FastAPI 入口
│   │   ├── models/              # YOLOv8n 模型加载
│   │   ├── routes/              # API 路由
│   │   ├── services/            # 推理服务
│   │   └── utils/               # 图像处理工具（OpenCV）
│   ├── train/                   # 训练脚本
│   │   ├── train.py             # 模型训练
│   │   ├── dataset_prep.py      # 数据集准备
│   │   └── evaluate.py          # 模型评估
│   ├── models/                  # 预训练模型文件
│   │   └── yolo_v8n_plastic_v1.pt
│   ├── requirements.txt
│   └── Dockerfile
├── frontend/                    # 前端
│   ├── miniapp/                 # 微信小程序（原生）
│   │   ├── pages/
│   │   │   ├── index/           # 首页
│   │   │   ├── ai-recycle/      # AI回收
│   │   │   ├── mall/            # 积分商城
│   │   │   ├── source/          # 溯源中心
│   │   │   ├── profile/         # 个人中心
│   │   │   ├── m-login/         # M端管理员登录
│   │   │   └── m-dashboard/     # M端站点看板
│   │   ├── components/          # 通用组件
│   │   │   ├── carbon-card/     # 碳账户卡片
│   │   │   ├── recovery-point-map/
│   │   │   ├── source-timeline/
│   │   │   └── badge-display/
│   │   ├── utils/               # 工具函数
│   │   ├── request.js           # HTTP 请求封装
│   │   ├── app.js               # 应用入口
│   │   ├── app.json             # 分包配置
│   │   ├── app.wxss             # 全局样式
│   │   └── project.config.json  # 项目配置
│   └── admin/                   # Vue3 Web管理后台
│       ├── src/
│       │   ├── main.js
│       │   ├── App.vue
│       │   ├── api/             # API调用封装
│       │   ├── views/           # 页面视图
│       │   │   ├── Dashboard.vue       # 数据看板
│       │   │   ├── Users.vue           # 用户管理
│       │   │   ├── RecoveryPoints.vue  # 回收点管理
│       │   │   ├── ExchangeItems.vue   # 商品管理
│       │   │   ├── Orders.vue          # 订单管理
│       │   │   └── SystemConfig.vue   # 系统配置
│       │   ├── components/      # 通用组件
│       │   ├── router/          # 路由配置
│       │   ├── store/           # Pinia状态管理
│       │   ├── directives/      # 自定义指令
│       │   ├── styles/          # 全局样式
│       │   └── utils/           # 工具函数
│       ├── public/
│       ├── vite.config.js
│       ├── package.json
│       └── Dockerfile
├── shared/                      # 共享文件
│   └── openapi.yaml             # OpenAPI 3.0 规范定义
├── deploy/                      # 部署配置
│   ├── docker-compose.yml       # Docker编排文件
│   ├── nginx/
│   │   ├── default.conf         # Nginx配置
│   │   └── certs/               # SSL证书目录
│   └── scripts/
│       ├── backup.sh            # 备份脚本
│       └── healthcheck.sh       # 健康检查
├── docs/                        # 项目文档
│   ├── system_design.md
│   ├── database_design.md
│   ├── api_spec.md
│   ├── engineering_standards.md
│   ├── security_compliance.md
│   └── deployment_guide.md
├── tests/                       # 端到端测试
│   ├── cypress/                 # E2E测试
│   │   ├── e2e/
│   │   ├── support/
│   │   └── cypress.config.ts
│   └── postman/                 # API测试集
│       └── plastic_chain.postman_collection.json
├── .github/
│   └── workflows/
│       ├── ci-backend.yml       # Go后端CI
│       ├── ci-ai.yml            # AI服务CI
│       ├── ci-frontend.yml      # 前端CI
│       └── deploy.yml           # 部署流水线
├── .gitignore
├── .editorconfig
├── Makefile
├── README.md
└── CHANGELOG.md
```

---

## 二、Go 后端代码规范

### 2.1 命名约定

#### 包名（Package）
```go
// 小写，简短，无下划线
internal/handler
internal/service
pkg/crypto
```

#### 文件名（File）
```go
// snake_case，描述性命名
user_handler.go
carbon_account_service.go
aes_gcm_crypto.go
```

#### 类型（Type）
```go
// PascalCase，名词
type User struct {}
type CarbonAccountService interface {}
type ResponseMiddleware struct {}
```

#### 接口（Interface）
```go
// 单方法：以"-er"结尾；多方法：PascalCase+Interface
type UserRepository interface {
    FindByID(id uint) (*User, error)
    Create(user *User) error
}

type Reader interface {
    Read(p []byte) (n int, err error)
}

type Cacheable interface {
    Get(key string) (string, error)
    Set(key string, value string, ttl time.Duration) error
}
```

#### 变量与函数
```go
// 私有：camelCase首字母小写
var defaultMaxRetries = 3

func getUserById(id uint) (*User, error) {}

// 公开：camelCase首字母大写
func GetCurrentUser(ctx context.Context) (*User, error) {}

// 常量：SCREAMING_SNAKE_CASE
const MaxRecyclingPerDay = 5
const JWTExpiresIn = 7200 // seconds
```

### 2.2 目录结构规范

```
internal/
├── handler/                    # HTTP handlers (接收请求 → 调用service)
│   ├── user_handler.go
│   ├── recycling_handler.go
│   └── auth_handler.go
├── service/                    # 业务逻辑 (核心规则)
│   ├── user_service.go
│   ├── recycling_service.go
│   └── carbon_service.go
├── repository/                 # 数据访问 (ORM操作)
│   ├── user_repo.go
│   └── recycling_repo.go
├── middleware/                 # 中间件
│   ├── jwt_auth.go
│   ├── cors.go
│   ├── rate_limit.go
│   └── logging.go
├── model/                      # 数据库模型
│   ├── user.go
│   └── recycling_order.go
├── dto/                        # 传输对象
│   ├── user_dto.go
│   └── response.go
└── config/                     # 配置
    └── config.go
```

### 2.3 错误处理规范

```go
import "errors"
import "plastic-chain/pkg/errcode"

// 定义业务错误
var ErrUserNotFound = errors.New("用户不存在")
var ErrInvalidToken = errors.New("无效的认证令牌")

// handler示例
func (h *UserHandler) GetUser(c *gin.Context) {
    id, err := strconv.ParseUint(c.Param("id"), 10, 64)
    if err != nil {
        c.JSON(400, response.Error(errcode.BadRequestParam))
        return
    }
    
    user, err := h.userService.FindByID(uint(id))
    if err != nil {
        if errors.Is(err, ErrUserNotFound) {
            c.JSON(404, response.Error(errcode.NotFound))
            return
        }
        c.JSON(500, response.Error(errcode.InternalError))
        return
    }
    
    c.JSON(200, response.Success(user))
}
```

### 2.4 日志规范

```go
// 使用结构化日志
logger.Info("user_login", 
    "user_id", userId,
    "ip", ip,
    "result", "success",
    "elapsed_ms", elapsed.Milliseconds(),
)

logger.Warn("ai_recognition_low_confidence",
    "user_id", userId,
    "confidence", confidence,
    "threshold", 0.70,
)

logger.Error("db_query_failed",
    "table", "recycling_orders",
    "error", err.Error(),
    "query_time_ms", duration.Milliseconds(),
)
```

### 2.5 并发安全

```go
// 积分发放使用数据库事务保证原子性
func (s *PointsService) AwardPoints(tx *sql.Tx, userID uint, amount int) error {
    // 1. 获取当前余额
    var balance int
    tx.QueryRow("SELECT points_balance FROM users WHERE id = ? FOR UPDATE", userID).Scan(&balance)
    
    // 2. 更新余额
    newBalance := balance + amount
    tx.Exec("UPDATE users SET points_balance = ? WHERE id = ?", newBalance, userID)
    
    // 3. 写入流水
    tx.Exec(`INSERT INTO points_transactions 
             (user_id, amount, balance_after, type, source_type, description, status)
             VALUES (?, ?, ?, 'EARN', 'RECYCLE', ?, 'CREDITED')`,
        userID, amount, newBalance, "投放获得积分")
    
    return nil
}
```

### 2.6 配置管理

```go
// config/config.go
type Config struct {
    Server struct {
        Port     int    `env:"SERVER_PORT" default:"8080"`
        Env      string `env:"APP_ENV" default:"development"`
    }
    Database struct {
        Host     string `env:"DB_HOST" default:"localhost"`
        Port     int    `env:"DB_PORT" default:"3306"`
        User     string `env:"DB_USER" default:"root"`
        Password string `env:"DB_PASSWORD"`
        Name     string `env:"DB_NAME" default:"plastic_chain"`
    }
    JWT struct {
        Secret    string `env:"JWT_SECRET"`
        ExpireSec int    `default:"7200"`
    }
    AI struct {
        ServiceURL string `env:"AI_SERVICE_URL" default:"http://ai-service:8000"`
        TimeoutSec int    `default:"3"`
    }
}

func Load() (*Config, error) {
    cfg := &Config{}
    // 使用 envconfig 库从环境变量加载配置
    err := envconfig.Process("app", cfg)
    return cfg, err
}
```

---

## 三、Python AI 服务代码规范

### 3.1 项目结构

```
ai-service/
├── app/
│   ├── main.py              # FastAPI入口，定义路由
│   ├── models/
│   │   └── detector.py      # YOLO模型封装类
│   ├── services/
│   │   └── recognition.py   # 识别推理服务
│   └── utils/
│       └── image_processor.py # OpenCV图像处理
├── train/
│   └── train.py
├── requirements.txt
└── Dockerfile
```

### 3.2 代码示例

```python
from fastapi import FastAPI, UploadFile, File, HTTPException
from pydantic import BaseModel, Field
from typing import Optional
import cv2
import numpy as np
from ultralytics import YOLO

app = FastAPI(title="Plastic Chain AI Service", version="1.0.0")

class RecognitionRequest(BaseModel):
    session_id: str = Field(..., min_length=1, max_length=64)

class RecognitionResponse(BaseModel):
    material_type: str
    confidence: float = Field(..., ge=0.0, le=1.0)
    estimated_weight_kg: float = Field(..., ge=0.01)
    pollution_level: str
    carbon_reduction_kg: float
    needs_manual_review: bool = False

@app.post("/recognize", response_model=RecognitionResponse)
async def recognize(request: RecognitionRequest, file: UploadFile = File(...)):
    """AI塑料材质识别"""
    try:
        # 读取图片
        contents = await file.read()
        img_array = np.frombuffer(contents, dtype=np.uint8)
        image = cv2.imdecode(img_array, cv2.IMREAD_COLOR)
        
        if image is None:
            raise HTTPException(status_code=400, detail="无法解析图片")
        
        # 运行推理
        model = YOLO("models/yolo_v8n_plastic_v1.pt")
        results = model(image, conf=0.3)
        
        if not results or len(results[0].boxes) == 0:
            raise HTTPException(status_code=400, detail="未检测到塑料包装")
        
        # 获取最高置信度结果
        box = results[0].boxes[0]
        class_id = int(box.cls[0])
        confidence = float(box.conf[0])
        
        # 材质映射
        MATERIAL_MAP = {0: "LDPE", 1: "HDPE", 2: "PET", 3: "PP", 4: "PE", 5: "OTHER"}
        material = MATERIAL_MAP.get(class_id, "OTHER")
        
        # 重量估算（基于图像面积比例）
        area_ratio = float(box.xyxy[0][2] - box.xyxy[0][0]) / image.shape[1]
        weight = estimate_weight(area_ratio, image.shape, material)
        
        # 污染判断
        pollution = judge_pollution(image)
        
        # 碳核算
        carbon = calculate_carbon_reduction(weight, material, pollution)
        
        needs_review = confidence < 0.70
        
        return RecognitionResponse(
            material_type=material,
            confidence=confidence,
            estimated_weight_kg=round(weight, 2),
            pollution_level=pollution,
            carbon_reduction_kg=round(carbon, 4),
            needs_manual_review=needs_review
        )
    except Exception as e:
        raise HTTPException(status_code=500, detail=f"AI推理失败: {str(e)}")
```

---

## 四、微信小程序前端代码规范

### 4.1 页面命名

```
pages/
├── index/index.wxml       # 首页
├── index/index.json       # 页面配置
├── index/index.js         # 页面逻辑
├── index/index.wxss       # 页面样式
├── ai-recycle/            # AI回收页
├── mall/                  # 积分商城
├── mall-detail/           # 商品详情
├── source/                # 溯源中心
├── profile/               # 个人中心
├── m-login/               # M端管理员登录
└── order-detail/          # 订单详情
```

### 4.2 HTTP 请求封装

```javascript
// utils/request.js
const BASE_URL = 'https://api.plastic-chain.local/api/v1'

function request(url, method = 'GET', data = {}) {
  const token = wx.getStorageSync('access_token')
  
  return new Promise((resolve, reject) => {
    wx.request({
      url: `${BASE_URL}${url}`,
      method,
      header: {
        'Content-Type': 'application/json',
        ...(token ? { 'Authorization': `Bearer ${token}` } : {})
      },
      data,
      success(res) {
        if (res.statusCode === 401) {
          // Token过期，尝试刷新
          refreshToken().then(resolve).catch(() => {
            wx.showToast({ title: '请先登录', icon: 'none' })
            wx.navigateTo({ url: '/pages/m-login/m-login' })
          })
          return
        }
        if (res.data.code !== 0) {
          wx.showToast({ title: res.data.message, icon: 'none' })
          reject(new Error(res.data.message))
          return
        }
        resolve(res.data.data)
      },
      fail(err) {
        wx.showToast({ title: '网络异常', icon: 'none' })
        reject(err)
      }
    })
  })
}

module.exports = { GET: (u,d) => request(u,'GET',d), POST: (u,d) => request(u,'POST',d) }
```

### 4.3 分包策略

```json
// app.json
{
  "pages": [
    "pages/index/index",
    "pages/m-login/m-login"
  ],
  "subPackages": [
    {
      "root": "package-mall",
      "pages": [
        "pages/mall/mall",
        "pages/mall-detail/mall-detail",
        "pages/order-detail/order-detail"
      ]
    },
    {
      "root": "package-profile",
      "pages": [
        "pages/profile/profile",
        "pages/source/source"
      ]
    }
  ],
  "preloadRule": {
    "pages/index/index": {
      "packages": ["package-mall"]
    }
  }
}
```

### 4.4 样式规范

```css
/* 全局样式 */
page {
  --primary-color: #07C160;     /* 微信绿 */
  --bg-color: #F5F5F5;
  --text-color: #333333;
  --border-radius: 12rpx;
  font-size: 28rpx;
}

/* 组件命名前缀 .component-name */
.recycling-card {
  background: #FFFFFF;
  border-radius: var(--border-radius);
  padding: 30rpx;
  margin-bottom: 20rpx;
}
```

---

## 五、Vue3 管理后台代码规范

### 5.1 目录结构

```
src/
├── api/                 # API调用封装
│   ├── index.js         # axios实例
│   ├── user.js
│   ├── recycling.js
│   ├── mall.js
│   └── dashboard.js
├── views/               # 页面视图
│   ├── Dashboard.vue
│   ├── Users.vue
│   ├── Orders.vue
│   └── SystemConfig.vue
├── components/          # 通用组件
│   ├── CarbonCard.vue
│   ├── SourceTimeline.vue
│   └── DataTable.vue
├── store/               # Pinia状态管理
│   ├── modules/
│   │   ├── user.js
│   │   └── config.js
│   └── index.js
├── router/              # 路由配置
│   └── index.js
└── utils/               # 工具函数
    └── request.js
```

### 5.2 API 调用封装

```javascript
// utils/request.js
import axios from 'axios'

const request = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080/api/v1',
  timeout: 10000,
  headers: {
    'Content-Type': 'application/json'
  }
})

// 请求拦截器：自动附加 Token
request.interceptors.request.use(config => {
  const token = localStorage.getItem('admin_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

export default request
```

---

## 六、Git 工作流

### 6.1 分支策略（GitFlow-lite）

```
main         ← 生产分支（稳定，只接受 merge）
  ├─ develop  ← 开发分支（集成所有功能）
  │   ├─ feat/user-auth
  │   ├─ feat/recycling-flow
  │   ├─ fix/ai-confidence
  │   └─ chore/update-deps
  └─ release/v1.0
```

**分支命名规范：**

| 类型 | 格式 | 示例 |
|------|------|------|
| 功能分支 | `feat/<描述>` | `feat/recycling-flow` |
| Bug修复 | `fix/<描述>` | `fix/ai-confidence` |
| 重构 | `refactor/<描述>` | `refactor/user-model` |
| 文档 | `docs/<描述>` | `docs/api-spec-v1` |
| 测试 | `test/<描述>` | `test/e2e-integration` |
| 构建/工具 | `chore/<描述>` | `chore/update-deps` |
| 性能 | `perf/<描述>` | `perf/carbon-calc` |
| 发布 | `release/vX.Y.Z` | `release/v1.0.0` |

### 6.2 提交信息规范（Conventional Commits）

```
<type>(<scope>): <subject>

<body> (可选)

<footer> (可选)
```

**Types:**

| Type | 含义 |
|------|------|
| `feat` | 新功能 |
| `fix` | Bug 修复 |
| `docs` | 文档变更 |
| `style` | 代码格式（不影响逻辑） |
| `refactor` | 重构（既不是新功能也不是修bug） |
| `perf` | 性能优化 |
| `test` | 添加或修改测试 |
| `chore` | 构建过程或辅助工具变动 |
| `ci` | CI/CD 配置变更 |

**示例：**

```bash
# 新功能
git commit -m "feat(recycling): add AI recognition endpoint with YOLOv8n inference

- Add /api/v1/ai/recognize route
- Integrate YOLOv8n model for 6-class plastic material detection
- Add weight estimation based on image area ratio
- Add pollution level classification

Co-Authored-By: Kou Duma <kou@team.dev>"

# Bug修复
git commit -m "fix(auth): refresh token returns same token instead of new one

The refresh endpoint was returning the input refresh_token as the new access_token.
Fixed by generating a fresh JWT token with updated claims."

# 文档
git commit -m "docs(api): add full RESTful API specification with examples"

# 重构
git commit -m "refactor(repo): extract database operations into repository layer"
```

### 6.3 PR 模板

```markdown
## 概述
简要描述此 PR 的目的和内容。

## 变更类型
- [ ] feat（新功能）
- [ ] fix（Bug修复）
- [ ] docs（文档）
- [ ] refactor（重构）
- [ ] test（测试）
- [ ] chore（维护）

## 关联 Issue
- 修复 #ISSUE_NUMBER

## 测试验证
- [ ] 单元测试通过 (`make test`)
- [ ] 集成测试通过 (`make test-integration`)
- [ ] 手动测试描述

## 影响范围
- API 变更：是/否
- 数据库变更：是/否（需 migration）
- 前端变更：是/否

## 截图（如适用）
（添加 UI 变更的对比截图）
```

---

## 七、CI/CD 流水线

### 7.1 GitHub Actions CI（后端 Go）

```yaml
# .github/workflows/ci-backend.yml
name: Backend CI

on:
  push:
    branches: [develop, main]
  pull_request:
    branches: [develop]

jobs:
  build-and-test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      
      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.21'
      
      - name: Restore cache
        uses: actions/cache@v3
        with:
          path: |
            ~/.cache/go-build
            ~/go/pkg/mod
          key: ${{ runner.os }}-go-${{ hashFiles('**/go.sum') }}
          restore-keys: |
            ${{ runner.os }}-go-
      
      - name: Download dependencies
        run: cd backend && go mod download
      
      - name: Run linter
        run: |
          go install golang.org/x/lint/golint@latest
          cd backend && golint ./...
      
      - name: Run unit tests
        run: cd backend && go test -v -race -coverprofile=coverage.out ./internal/...
      
      - name: Build
        run: cd backend && go build -o bin/server ./cmd/server/
      
      - name: Upload coverage
        uses: codecov/codecov-action@v3
        with:
          file: ./backend/coverage.out
```

### 7.2 GitHub Actions CI（小程序）

```yaml
# .github/workflows/ci-miniapp.yml
name: Miniapp CI

on:
  push:
    branches: [develop, main]
    paths: ['frontend/miniapp/**']
  pull_request:
    branches: [develop]
    paths: ['frontend/miniapp/**']

jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      
      - name: Setup Node
        uses: actions/setup-node@v4
        with:
          node-version: '20'
      
      - name: Install wxmp-linter
        run: npm install -g miniprogram-linter
      
      - name: Run linter
        run: cd frontend/miniapp && wxmp-lint --fix
```

### 7.3 Docker Compose 部署

```yaml
# deploy/docker-compose.yml
version: '3.8'

services:
  # MySQL
  mysql:
    image: mysql:8.0
    environment:
      MYSQL_ROOT_PASSWORD: ${DB_ROOT_PASSWORD}
      MYSQL_DATABASE: plastic_chain
      MYSQL_USER: app_user
      MYSQL_PASSWORD: ${DB_PASSWORD}
    volumes:
      - mysql_data:/var/lib/mysql
      - ./mysql/init.d:/docker-entrypoint-initdb.d
    ports:
      - "3306:3306"
    networks:
      - internal
    healthcheck:
      test: ["CMD", "mysqladmin", "ping", "-h", "localhost"]
      interval: 10s
      timeout: 5s
      retries: 5

  # Redis
  redis:
    image: redis:7-alpine
    command: redis-server --requirepass ${REDIS_PASSWORD}
    volumes:
      - redis_data:/data
    networks:
      - internal
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]

  # TDengine
  tdengine:
    image: tdengine/tdengine:3.0.4.4
    environment:
      TAOS_FQDN: tdengine
      TAOS_ROOT_PASSWORD: ${TDENGINE_ROOT_PASS}
    volumes:
      - tdengine_data:/var/lib/taos
    networks:
      - internal

  # Go Backend
  backend:
    build:
      context: ../backend
      dockerfile: Dockerfile
    environment:
      APP_ENV: production
      DB_HOST: mysql
      DB_PORT: 3306
      DB_USER: app_user
      DB_PASSWORD: ${DB_PASSWORD}
      REDIS_URL: redis://:${REDIS_PASSWORD}@redis:6379
      AI_SERVICE_URL: http://ai-service:8000
      JWT_SECRET: ${JWT_SECRET}
    depends_on:
      mysql:
        condition: service_healthy
      redis:
        condition: service_healthy
    networks:
      - internal
      - web

  # AI Service
  ai-service:
    build:
      context: ../ai-service
      dockerfile: Dockerfile
    environment:
      MODEL_PATH: /app/models/yolo_v8n_plastic_v1.pt
    volumes:
      - ./models:/app/models
    networks:
      - internal
      - web
    deploy:
      resources:
        limits:
          memory: 2G

  # Nginx
  nginx:
    image: nginx:alpine
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ../deploy/nginx/default.conf:/etc/nginx/conf.d/default.conf
      - ../deploy/nginx/certs:/etc/nginx/certs
    depends_on:
      - backend
      - ai-service
    networks:
      - web

volumes:
  mysql_data:
  redis_data:
  tdengine_data:

networks:
  web:
    driver: bridge
  internal:
    driver: bridge
    internal: true
```

---

## 八、测试策略

### 8.1 测试金字塔

```
        /\       E2E 测试（少量，高价值场景）
       /  \
      /----\   集成测试（中等数量，跨模块验证）
     /======\ 单元测试（大量，快速反馈）
```

### 8.2 Go 测试要求

```go
// internal/service/recycling_service_test.go
func TestAwardPoints_Success(t *testing.T) {
    // Arrange
    db := setupTestDB(t)
    service := NewPointsService(db)
    userID := createUser(t, db)
    
    // Act
    err := service.AwardPoints(userID, 100, "RECYCLE", "test")
    
    // Assert
    assert.NoError(t, err)
    
    var balance int
    db.QueryRow("SELECT points_balance FROM users WHERE id = ?", userID).Scan(&balance)
    assert.Equal(t, 100, balance)
}

func TestAwardPoints_InsufficientBalance(t *testing.T) {
    // 测试边界条件...
}
```

**覆盖率要求：**
- 核心业务逻辑（积分、碳核算）：**≥80%**
- 数据访问层（repository）：**≥70%**
- 中间件和工具包：**≥60%**

### 8.3 集成测试

```bash
# 启动测试环境（MySQL + Redis）并执行集成测试
make test-integration
```

### 8.4 E2E 测试（Cypress）

```typescript
// cypress/e2e/recycling_flow.cy.ts
describe('完整回收流程 E2E 测试', () => {
  it('用户完成一次完整回收闭环', () => {
    cy.visit('/');
    
    // 1. AI识别
    cy.get('[data-testid="ai-recycle-btn"]').click();
    cy.uploadImage('plastic-bag.jpg');
    cy.contains('LDPE').should('be.visible');
    
    // 2. 确认投放
    cy.get('[data-testid="confirm-submit-btn"]').click();
    cy.contains('核验码').should('be.visible');
    
    // 3. 管理员核验
    cy.adminLogin();
    cy.verifyDeliveryCode('A7B9C3D1');
    
    // 4. 查看积分
    cy.visit('/profile');
    cy.get('[data-testid="points-balance"]').should('contain', '新增');
  });
});
```
