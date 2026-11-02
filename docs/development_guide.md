# 塑链・循环再生数字系统 — 开发环境搭建指南

## 文档信息

| 字段 | 内容 |
|------|------|
| **版本** | V1.0 |
| **修订日期** | 2026-07-26 |
| **适用产品** | 塑链・循环再生数字系统 V3.0 |
| **面向角色** | 全栈开发团队 |

---

## 一、本地环境要求

| 软件 | 最低版本 | 推荐版本 | 说明 |
|------|----------|----------|------|
| Go | 1.21 | 1.22+ | Go后端 |
| Python | 3.11 | 3.11.x | AI推理服务 |
| Node.js | 18 | 20 LTS | 管理后台 + 小程序CLI |
| Docker | 24.0 | 25+ | 容器化部署/开发 |
| MySQL | 8.0 | 8.0+ | 业务数据库 |
| Redis | 7.0 | 7.x | 缓存 |
| TDengine | 3.0 | 3.0.4 | 时序数据库 |
| 微信开发者工具 | 最新 | 最新版 | 小程序调试 |

### 1.1 Windows 开发环境

1. 安装 Git Bash for Windows（自带）
2. 安装 Docker Desktop（WSL 2后端）
3. 安装 Go：`winget install Go.Lang`
4. 安装 Python：`winget install Python.Python.3.11`
5. 安装 Node.js 20 LTS
6. 安装微信开发者工具

---

## 二、一键启动开发环境

```bash
# 在项目根目录执行
cp deploy/.env.example deploy/.env

# 修改 .env 中的密钥
# JWT_SECRET 建议：openssl rand -base64 32
# DB_ROOT_PASSWORD 和 DB_PASSWORD 使用不同密码

# 一键启动所有服务
docker compose -f deploy/docker-compose.yml up -d

# 验证服务是否正常
docker compose -f deploy/docker-compose.yml ps
# 预期输出：全部 status: healthy

# 等待MySQL就绪后执行初始化
sleep 10 && cd backend && go run cmd/server/main.go migrate
```

---

## 三、开发工作流

### 3.1 后端开发

```bash
# 进入后端目录
cd backend

# 安装依赖
go mod tidy

# 运行迁移
go run cmd/server/main.go migrate

# 启动开发服务器（热重载）
air  # 需安装: go install github.com/cosmtrek/air@latest

# 或手动启动
go run cmd/server/main.go --config config/dev.yaml

# 访问API文档
# curl http://localhost:8080/health
# curl http://localhost:8080/docs (Swagger UI)
```

### 3.2 AI 服务开发

```bash
cd ai-service

# 创建虚拟环境
python -m venv venv
source venv/bin/activate  # Windows: venv\Scripts\activate

# 安装依赖
pip install -r requirements.txt

# 下载预训练模型
wget https://example.com/yolo_v8n_plastic_v1.pt -P models/

# 启动服务
uvicorn app.main:app --reload --host 0.0.0.0 --port 8000
```

### 3.3 前端开发

**小程序：**
```bash
cd frontend/miniapp
# 直接用微信开发者工具打开此目录
```

**管理后台：**
```bash
cd frontend/admin

# 安装依赖
npm install

# 启动开发服务器
npm run dev    # 默认 http://localhost:5173

# 构建生产版本
npm run build
```

---

## 四、常见问题排查

| 问题 | 原因 | 解决 |
|------|------|------|
| MySQL连接失败 | 容器未就绪 | `docker compose logs mysql` 查看，等待服务ready |
| AI服务超时 | CPU资源不足 | 检查容器资源配置，MVP阶段建议≥4核 |
| Redis连接被拒绝 | 密码不匹配 | 检查.env中REDIS_PASSWORD是否一致 |
| 小程序请求失败 | Nginx未配置CORS | 确认nginx default.conf中CORS规则 |
| 端口冲突 | 8080/3306被占用 | 修改docker-compose.yml中端口映射 |
