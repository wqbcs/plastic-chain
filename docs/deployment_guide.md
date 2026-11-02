# 塑链・循环再生数字系统 — 部署与运维文档

## 文档信息

| 字段 | 内容 |
|------|------|
| **版本** | V1.0 |
| **修订日期** | 2026-07-26 |
| **适用产品** | 塑链・循环再生数字系统 V3.0 |
| **对应架构** | 系统架构设计 V1.0 |
| **面向角色** | 运维工程师、后端开发、DevOps |

---

## 一、基础设施架构

```
┌─────────────────────────────────────────────────────────────────┐
│                           腾讯云 CDN                              │
│                        (静态资源加速)                              │
└──────────────────────┬──────────────────────────────────────────┘
                       │ HTTPS (:443)
                       ▼
          ┌────────────────────────┐
          │    Nginx Reverse Proxy │  ← SSL终止 + Gzip压缩 + 限流
          │   / static (/admin)     │
          └───────┬────────────────┘
                  │
    ┌─────────────┼─────────────┐
    │             │             │
    ▼             ▼             ▼
┌────────┐  ┌────────┐  ┌────────┐
│Go后端  │  │AI服务  │  │ 静态文件 │
│:8080   │  │:8000   │  │ COS/CDN │
└───┬────┘  └───┬────┘  └────────┘
    │           │
    ▼           ▼
┌──────────────────────────────────┐
│         Docker Internal Net       │
│                                   │
│  ┌─────────┐ ┌────────┐ ┌──────┐ │
│  │ MySQL 8 │ │ Redis  │ │TDengine│ │
│  │ :3306   │ │ :6379  │ │:6030  │ │
│  └─────────┘ └────────┘ └──────┘ │
└──────────────────────────────────┘
```

### 云服务器推荐规格

| 实例 | 配置 | 用途 | 月费参考 |
|------|------|------|----------|
| 应用服务器（主） | 2核4G × 1 | Go后端 + AI服务 + 管理后台前端 | ~300元 |
| 数据库服务器 | 4核8G × 1 | MySQL + Redis + TDengine | ~500元 |
| **总计** | — | — | **≈800元/月** |

*注：MVP阶段单台4C8G即可承载全部服务，预计每月 ~400元。*

---

## 二、Nginx 反向代理配置

```nginx
# deploy/nginx/default.conf

# 限流 zone
limit_req_zone $binary_remote_addr zone=api_limit:10m rate=50r/s;
limit_req_zone $binary_remote_addr zone=ai_limit:10m rate=20r/s;

# HTTPS 重定向
server {
    listen 80;
    server_name api.plastic-chain.local admin.plastic-chain.local;
    return 301 https://$host$request_uri;
}

# API 服务
server {
    listen 443 ssl http2;
    server_name api.plastic-chain.local;

    # SSL 证书
    ssl_certificate     /etc/nginx/certs/api.crt;
    ssl_certificate_key /etc/nginx/certs/api.key;
    ssl_protocols       TLSv1.2 TLSv1.3;
    ssl_ciphers         HIGH:!aNULL:!MD5;
    ssl_prefer_server_ciphers on;

    # 安全头
    add_header Strict-Transport-Security "max-age=31536000; includeSubDomains" always;
    add_header X-Content-Type-Options nosniff;
    add_header X-Frame-Options DENY;

    gzip on;
    gzip_types application/json text/css image/svg+xml;

    location /api/v1/ai/ {
        limit_req zone=ai_limit burst=10 nodelay;
        proxy_pass http://ai-service:8000;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        client_max_body_size 10M;
    }

    location /api/v1/ {
        limit_req zone=api_limit burst=20 nodelay;
        proxy_pass http://backend:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }

    # 健康检查
    location /health {
        access_log off;
        return 200 '{"status":"ok"}';
        add_header Content-Type application/json;
    }
}

# 管理后台
server {
    listen 443 ssl http2;
    server_name admin.plastic-chain.local;

    ssl_certificate     /etc/nginx/certs/admin.crt;
    ssl_certificate_key /etc/nginx/certs/admin.key;
    ssl_protocols       TLSv1.2 TLSv1.3;

    location / {
        root /usr/share/nginx/html;
        index index.html;
        try_files $uri $uri/ /index.html;
    }
}
```

---

## 三、Docker Compose 部署

详细 docker-compose.yml 详见 `deploy/docker-compose.yml`，已在工程规范文档中完整给出。关键要点：

| 服务 | 镜像 | 端口映射 | 网络 |
|------|------|----------|------|
| nginx | nginx:alpine | 80/443 → host | web |
| backend | golang:1.21-alpine | 无（内部） | internal + web |
| ai-service | python:3.11-slim | 无（内部） | internal + web |
| mysql | mysql:8.0 | 3306（内部） | internal |
| redis | redis:7-alpine | 无（内部） | internal |
| tdengine | tdengine/tdengine:3.0.4 | 无（内部） | internal |

---

## 四、数据备份策略

| 数据源 | 方式 | 频率 | 保留期 | RPO |
|--------|------|------|--------|-----|
| MySQL | mysqldump + binlog | 每日 02:00 | 7天完整 + 30天增量 | ≤24h |
| TDengine | WAL自动持久化 | 实时 | 按表TTL配置 | ≈0 |
| Redis | AOF + RDB快照 | 实时 | 重启恢复 | ≈0 |
| COS对象 | 版本控制+生命周期 | 实时 | 90天旧版本 | ≈0 |

```bash
#!/bin/bash
# deploy/scripts/backup.sh - 每日自动备份脚本
DB_NAME="plastic_chain"
BACKUP_DIR="/backups/mysql"
DATE=$(date +%Y%m%d_%H%M%S)

# 全量 dump
mysqldump --single-transaction --quick --routines --triggers -u root -p"${DB_ROOT_PASSWORD}" "$DB_NAME" > "${BACKUP_DIR}/${DB_NAME}_${DATE}.sql"

# 压缩
gzip "${BACKUP_DIR}/${DB_NAME}_${DATE}.sql"

# 清理超过7天的备份
find "${BACKUP_DIR}" -name "*.sql.gz" -mtime +7 -delete

echo "[$(date)] Backup completed: ${DB_NAME}_${DATE}.sql.gz" >> /var/log/plastic-chain-backup.log
```

---

## 五、监控与告警

### 5.1 服务健康检查

```yaml
# backend service in docker-compose
healthcheck:
  test: ["CMD", "wget", "--spider", "-q", "http://localhost:8080/health"]
  interval: 30s
  timeout: 10s
  retries: 3
  start_period: 10s
```

### 5.2 关键指标

| 指标类型 | 指标名称 | 阈值 | 告警级别 |
|----------|----------|------|----------|
| CPU | 后端CPU使用率 | >80%持续5分钟 | P2 |
| 内存 | 后端RSS内存 | >70%可用内存 | P2 |
| 接口 | AI识别响应P95延迟 | >2s | P1 |
| 接口 | 接口成功率 | <99.5% | P1 |
| 数据库 | MySQL连接数 | >80%上限 | P2 |
| 业务 | 日回收订单数 | <预期50% | P1 |
| 磁盘 | 磁盘使用率 | >85% | P2 |
| SSL | 证书剩余天数 | <30天 | P3 |

### 5.3 日志收集

```go
// 结构化JSON日志输出到stdout，Docker采集
{
  "level": "info",
  "ts": "2026-08-01T10:30:00Z",
  "msg": "request_completed",
  "method": "POST",
  "path": "/api/v1/recycling-orders/submit",
  "status": 201,
  "latency_ms": 125,
  "user_id": 1001,
  "client_ip": "10.0.0.1"
}
```

---

## 六、CI/CD 部署流水线

```yaml
# .github/workflows/deploy.yml
name: Deploy to Production

on:
  push:
    branches: [main]

jobs:
  build-and-deploy:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      
      # 构建后端
      - name: Build Backend
        run: |
          cd backend && \
          GOOS=linux GOARCH=amd64 go build -o ../dist/server ./cmd/server/
      
      # 构建前端
      - name: Build Admin UI
        run: |
          cd frontend/admin && \
          npm install && npm run build
          mv dist ../deploy/nginx/
      
      # 构建小程序预览（仅提交记录，不发布）
      - name: Build Miniapp Preview
        uses: yizhouhai/workflow-wechat-miniprogram@v1
        with:
          project_dir: 'frontend/miniapp'
          password: ''
      
      # SSH 部署
      - name: Deploy to Server
        uses: appleboy/ssh-action@v1
        with:
          host: ${{ secrets.DEPLOY_HOST }}
          username: ${{ secrets.DEPLOY_USER }}
          key: ${{ secrets.SSH_PRIVATE_KEY }}
          script: |
            cd /opt/plastic-chain
            cp ../backend/dist/server .
            docker compose pull
            docker compose up -d
            docker compose ps
```
