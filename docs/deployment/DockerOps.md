# 塑链 · Docker Compose 部署与运维指南

## 📋 文档概览

| 属性 | 内容 |
|------|------|
| **项目名称** | 塑链 · 循环数字孪生系统 |
| **文件路径** `./docs/deployment/docker-ops.md` | `docker-ops.md` |
| **版本** | V1.0.0 |
| **最后更新** | 2026-07-26 |
| **作者** | Qi · Delivery Director |

---

## 🚀 快速启动

### 前置条件

确保以下软件已安装：

```bash
# Docker 和 Docker Compose
docker --version          # >= 20.10.x
docker-compose --version  # >= 2.x

# （可选）Docker Desktop for Windows/Mac
# WSL2 for Windows (推荐使用 Windows 11 + WSL2)
```

> 💡 在 Windows 上强烈建议使用 **WSL2 + Docker Desktop** 以获得最佳性能和兼容性。

### 一键启动所有服务

```bash
# 进入项目根目录
cd /path/to/plastic-chain

# 后台启动所有容器（带日志跟踪）
docker compose up -d --build

# 实时查看组合日志（可 Ctrl+C 停止，不删除容器）
docker compose logs -f
```

### 逐个服务启动（开发模式）

```bash
# 仅启动后端和数据库（推荐开发环境）
docker compose up -d backend mysql_db redis

# 启动 AI 推理服务
docker compose up -d ai-inference

# 启动管理后台
docker compose up -d admin-frontend

# 完整启动所有服务（生产环境）
docker compose up -d
```

---

## 🏗️ 服务架构概览

```
┌─────────────────────────────────────────────────────────┐
│                   Client Layer                          │
│  ┌──────────┐   ┌──────────┐   ┌──────────────┐         │
│  │  Web       │   │  Vue3    │   │ 微信小程序     │         │
│  │  Browser   │   │  Admin   │   │  Mini Program   │         │
│  └────┬───────┘   └────┬─────┘   └──────┬─────────┘         │
│       │                 │                  │                 │
│       ▼                 ▼                  ▼                 │
│  ┌──────────────────────────────────────────────────────┐   │
│  │               Nginx Reverse Proxy (Port 80/443)      │   │
│  │        /api/ → Backend,  /admin/ → Admin Frontend   │   │
│  └──────────────────────────────────────────────────────┘   │
│                                                             │
│  ┌──────────────────────────────────────────────────────┐   │
│  │                    Application Layer                  │   │
│  │  ┌──────┐  ┌─────────┐  ┌──────────┐  ┌──────────┐  │   │
│  │ │Backend│  │ Redis   │  │MySQL DB  │  │AI Inference││   │
│  │ (Go)   │  │ Cache   │  │ (Data)   │  │ Service  │  │   │
│  └────┬───┘  └─────────┘  └──────────┘  └──────────┘  │   │
│       │                                            │   │
│  ┌────▼────────────────────────────────────────────┴───┐   │
│  │                      Database Persistance           │   │
│  │  ┌─────────┐  ┌─────────┐  ┌──────────┐             │   │
│  │  │ MySQL   │  │  Redis  │  │  Nginx  │ Logs/Volumes│   │
│  │  │ Data    │  │ Cache   │  │ Config  │ (persistent)│   │
│  └─────────┘  └─────────┘  └──────────┘             │   │
└───────────────────────────────────────────────────────┘
```

| 服务 | 端口 | 描述 |
|------|------|------|
| `backend` | 8080 | Go 后端服务（REST API） |
| `mysql_db` | 3306 | MySQL 数据库 |
| `redis` | 6379 | Redis 缓存/速率限制 |
| `ai-inference` | 8001 | AI 推理服务（YOLOv8） |
| `admin-frontend` | 9000 | Vue3 管理后台 |
| `mini-program-proxy` | 8081 | 小程序代理/Nginx |
| `prometheus` | 9090 | 监控指标采集 |
| `grafana` | 3000 | 监控可视化面板 |

---

## 🔧 常用命令

### 容器管理

```bash
# 查看所有运行中的容器
docker ps

# 查看特定容器的日志
docker logs -f <container_name_or_id>

# 停止单个服务
docker compose stop backend

# 重启单个服务
docker restart backend

# 重新构建并重启（代码变更后）
docker compose up -d --build backend

# 删除所有容器（重新创建）
docker compose down --rmi all

# 仅删除卷（保留配置和数据）
docker compose down -v
```

### 进入容器调试

```bash
# 进入 MySQL 容器（root 用户）
docker exec -it plastic_chain_mysql bash

# 进入 MySQL shell
docker exec -it plastic_chain_mysql mysql -u root -p

# 进入 Redis 容器
docker exec -it plastic_chain_redis redis-cli

# 进入后端容器
docker exec -it plastic_chain_backend bash
```

### 备份与恢复

```bash
# 导出 MySQL 数据库备份
docker exec mysql_db mysqldump -uroot -ppassword plastic_chain > backup.sql.gz

# 恢复备份
docker cp backup.sql.gz mysql_db:/var/lib/mysql/
docker exec mysql_db gunzip < /var/lib/mysql/backup.sql.gz | mysql -uroot -ppassword plastic_chain
```

---

## 🛠️ 故障排查

### 常见问题

#### 1. MySQL 无法启动

```bash
# 检查错误日志
docker logs plastic_chain_mysql

# 常见原因：端口冲突或权限问题
# 解决：确认 3306 未被其他程序占用，调整宿主机映射端口
ports:
  - "3307:3306"  # 改为 3307
```

#### 2. AI 模型加载失败

```bash
# 检查 AI 推理服务日志
docker logs plastic_chain_ai_inference

# 确保模型文件存在
docker exec plastic_chain_ai_inference ls -la /models/yolov8n.pt

# 如果不存在，手动下载
wget https://github.com/ultralytics/assets/releases/download/v0.0/yolov8n.pt -O /tmp/yolov8n.pt
docker cp /tmp/yolov8n.pt plastic_chain_ai_inference:/models/
```

#### 3. 前端跨域问题

```bash
# 检查前端是否正确设置 VITE_API_BASE_URL
# Docker Compose 中应使用服务名而非 localhost
# 错误：VITE_API_BASE_URL=http://localhost:8080/api/v1
# 正确：VITE_API_BASE_URL=http://backend:8080/api/v1

# 验证 API 是否可达
curl http://backend:8080/health
```

#### 4. 容器无法互相通信

```bash
# 检查网络是否创建成功
docker network inspect plastic_chain_net

# 测试容器间连通性
docker exec plastic_chain_backend curl http://ai-inference:8000/health
```

---

## 📊 监控与日志

### Prometheus + Grafana 监控

访问地址：
- Prometheus UI: `http://localhost:9090/`
- Grafana UI: `http://localhost:3000/` (admin/admin)

### 查看聚合日志

```bash
# 查看所有服务的实时日志
docker compose logs -f

# 只显示某个服务的日志
docker compose logs -f backend

# 显示最近 N 行日志
docker compose logs -t --tail 100
```

### 健康检查状态

```bash
# 检查单个服务健康状况
docker inspect --format='{{.State.Health.Status}}' plastic_chain_backend

# 查看所有服务健康状态
docker compose ps --filter health
```

---

## 🏥 生产部署建议

### 1. 安全配置

```yaml
# docker-compose.prod.yml (覆盖开发版)
services:
  backend:
    environment:
      LOG_LEVEL: ERROR
      JWT_SECRET_KEY: ${JWT_SECRET_FILE}  # 从文件读取
    secrets:
      - jwt_secret

  mysql_db:
    environment:
      MYSQL_ROOT_PASSWORD_FILE: /secrets/mysql_root_password

secrets:
  jwt_secret:
    file: ./secrets/jwt.txt
  mysql_root_password:
    file: ./secrets/mysql_root_password.txt

volumes:
  mysql_data:
    driver: local
    options:
      device: /secure/disk/mysql
```

### 2. 资源限制

```yaml
backend:
  deploy:
    resources:
      limits:
        cpus: '2.0'
        memory: 4G
      reservations:
        cpus: '0.5'
        memory: 1G

  ai-inference:
    deploy:
      resources:
        limits:
          cpus: '4.0'
          memory: 8G
        reservations:
          cpus: '1.0'
          memory: 4G
```

### 3. 反向代理 Nginx 配置

```nginx
server {
    listen 443 ssl;
    server_name chain.example.com;

    ssl_certificate /etc/letsencrypt/live/chain/example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/chain/example.com/privkey.pem;

    location / {
        proxy_pass http://backend;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }

    location /api/ {
        proxy_pass http://backend:8080;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

### 4. 自动扩展（Kubernetes/Docker Swarm）

```yaml
# docker swarm deploy (示例)
docker service create \
  --replicas 3 \
  --name backend \
  --network plastic_chain_net \
  --publish published=80,target=8080 \
  --mount type=volume,source=mysql_data,target=/var/lib/mysql \
  backend-image
```

---

## 🔄 更新与维护

### 更新依赖并重新构建

```bash
# 1. 更新 go.mod 和 requirements.txt
cd backend && go mod tidy
cd ai-inference && pip install -r requirements.txt --upgrade

# 2. 重新构建镜像并重启服务
docker compose up -d --build

# 3. 等待容器就绪
docker compose wait

# 4. 执行数据库迁移（如果必要）
docker compose run --rm backend migrate
```

### 数据库迁移

```bash
# 进入数据库容器执行迁移脚本
docker compose run --rm backend migrations up

# 回滚到上一个版本
docker compose run --backend migrations down

# 查看当前迁移状态
docker compose run --backend migrations status
```

---

## 🗄️ 数据存储说明

| 存储位置 | 内容 | 持久化 | 清理策略 |
|----------|------|--------|---------|
| `/volume/mysql_data` | MySQL 数据文件 | ✅ 是 | 定期备份 |
| `/volume/redis_data` | Redis 快照/RDB | ✅ 是 | 按需清理 |
| `/volume/models` | YOLO 模型权重 | ✅ 是 | 定期更新 |
| `/logs` | 应用日志 | ❌ 否（可选） | 轮转 (10MB×5) |
| 容器内 `/app/static` | 静态文件 | ❌ 否 | 每次 rebuild |

### 清理闲置数据

```bash
# 删除未使用的镜像
docker image prune -a

# 删除所有停止的容器
docker container prune

# 删除未使用的网络
docker network prune

# 删除所有卷数据（谨慎！）
docker volume prune
```

---

## 📁 附录：目录结构

```
plastic-chain/
├── docker-compose.yml              # 主编排文件
├── docker-compose.override.yml     # 开发环境覆盖配置（可选）
├── nginx.conf                      # Nginx 反向代理配置
├── prometheus.yml                  # Prometheus 配置
├── configs/                        # 各服务配置文件
│   ├── backend/
│   │   └── config.toml
│   └── ai-inference/
│       └── config.yaml
├── scripts/                        # 辅助脚本
│   ├── init-db.sql                 # 数据库初始化脚本
│   ├── backup.sh                   # 备份脚本
│   └── monitor.sh                  # 监控脚本
├── logs/                           # 本地日志目录（挂载用）
├── models/                         # AI 模型权重（挂载用）
├── frontend/                       # 前端代码
│   ├── admin/                      # Vue3 管理后台
│   └── miniprogram/                # 微信小程序
├── backend/                        # Go 后端源码
└── ai-inference/                   # AI 推理服务源码
```

---

## 📞 支持与反馈

如遇部署问题，请查阅：
- [官方文档](https://docs.plastic-chain.dev)
- GitHub Issues: https://github.com/plastic-chain/issues
- 联系运维团队: ops@plastic-chain.dev
