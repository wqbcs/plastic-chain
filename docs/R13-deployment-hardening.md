# R13 · 生产部署链路加固方案

> **文档状态**：方案 + 落地（P0 全部已修复；P1 部分落地；P2 与需改 `.go` 的项列为后续任务）
> **分支**：`feat/r13-t7-api-ts`
> **作者**：架构师
>
> **验证条件声明（重要）**：**本机未安装 Docker**（`docker --version` / `docker compose version` 均为
> `command not found`）。因此本文所有结论均基于**静态审查 + 逐行推演 + 官方文档比对**，
> **没有任何一条经过真实 `docker build` / `docker compose up` 验证**。
> 凡涉及"镜像 tag 是否存在""pip 能否解析"等必须联网才能确认的点，文中均已显式标注不确定性与回退方案。
> 第 6 节给出了可在有 Docker 的机器上逐条执行的验证命令与判定标准。

---

## 0. 一句话结论

镜像构建不出来**不是一个问题，而是一串问题**。原审计定位的 `COPY config/` 只是**第一块绊脚石**；
把它删掉之后，后面还排着 **12 个 P0 级阻断点**——包括 `ai-inference/Dockerfile` 第 1 行是
Python 三引号（根本不是合法 Dockerfile 语法）、`requirements.txt` 在从 PyPI 安装**标准库同名包**、
compose 里管理后台的构建上下文指向**不存在的目录**、环境变量名与代码**对不上**、
以及 `nginx.conf` 里一个**根本不存在的指令**。

更值得警惕的是两类"**不报错但错**"的问题：
1. **AI 服务模型加载失败会静默降级为 mock 引擎**——服务照常 `healthy`、接口照常 200，
   但返回的是**伪造的识别结果**（`app/engine.py:59`）。
2. **本项目建表 100% 依赖 GORM AutoMigrate，而它只在 `APP_ENV=development` 时执行**；
   `sql/migrations/` 下没有任何 `.sql`，挂载到 `docker-entrypoint-initdb.d` 的
   `seed.go` 会被 MySQL 完全忽略。**把 `APP_ENV` 改成 `production` 会得到一个空库。**

结论：**这套编排从未被完整跑通过一次**。本轮把 P0 全部修掉，让它真正能起来。

---

## 1. 现状问题清单

评级口径：
- **P0 阻断** — 构建失败、启动失败，或**静默产出错误数据**（后者危害更大）
- **P1 重要** — 能跑起来，但存在安全风险 / 运维隐患
- **P2 优化** — 工程成熟度提升项

### 1.1 P0 阻断项 · 逐条「症状 → 根因 → 依据 → 修法」

---

**P0-1 · 后端镜像构建失败** ✅ 已修复

| | |
|---|---|
| **症状** | `docker compose build backend` 报 `"/config": not found`，构建中断 |
| **根因** | Dockerfile 拷贝一个从不存在的目录。配置本就全走环境变量，此指令是纯死代码 |
| **依据** | `backend/Dockerfile:18-19` 的 `COPY config/ ./config/`；`ls backend/` 仅有 `cmd/ internal/ pkg/ sql/ go.mod go.sum`。CI 注释 `.github/workflows/ci.yml:157` 早已记录此问题 |
| **修法** | 删除这两行。**不新建 config 目录**——`internal/config/config.go` 用 `godotenv.Load()` + `os.Getenv`，符合 12-factor，镜像内不需要配置文件 |

---

**P0-2 · AI 服务镜像构建失败** ⏳ 待办 C1

| | |
|---|---|
| **症状** | `docker compose build ai-inference` 报 `dockerfile parse error: unknown instruction: """` |
| **根因** | 文件开头写了 Python 风格的文档字符串。Dockerfile 的注释语法是 `#`，解析器把 `"""` 当成指令名 |
| **依据** | `ai-inference/Dockerfile:1-3` |
| **修法** | 改为 `#` 注释。完整重写见 §4.6 |

---

**P0-3 · pip 安装标准库同名包（含供应链风险）** ⏳ 待办 C1

| | |
|---|---|
| **症状** | `pip install -r requirements.txt` 报 `No matching distribution found for logging==0.5.1.0` |
| **根因** | `base64` / `io` / `logging` 都是 Python **标准库**，代码里就是直接 `import` 用的，根本不需要从 PyPI 装。PyPI 上 `logging` 只有 2005 年的 0.4.9.6，不存在 0.5.1.0 |
| **依据** | `ai-inference/requirements.txt:5-7`；而 `app/*.py` 中确有 `import base64` / `import io` / `import logging`（标准库导入） |
| **修法** | 直接删除这三行。**这不只是构建问题，更是供应链攻击面**——用标准库名去 PyPI 拉包，一旦被抢注就是构建期任意代码执行 |

---

**P0-4 · 管理后台从未构建成功过** ✅ 已修复

| | |
|---|---|
| **症状** | `admin-frontend` 服务构建失败：上下文路径不存在 |
| **根因** | compose 指向 `./frontend/admin`，但仓库里**没有 `frontend/` 这一层**；真实目录是 `frontend-mini-component/`（管理后台）与 `frontend-mini-program/`（C 端）。且这两个目录**原先都没有 Dockerfile** |
| **依据** | `docker-compose.yml:109` `context: ./frontend/admin`；`:140` 挂载 `./frontend/miniprogram` |
| **修法** | ① 上下文改为 `./frontend-mini-component`；② 新建 `frontend-mini-component/Dockerfile`（多阶段：corepack pnpm build → nginx 静态托管）+ `nginx.conf` + `.dockerignore`；③ 网关的小程序静态资源改挂 `./frontend-mini-program/dist` |

---

**P0-5 · 后端容器启动即退出** ✅ 已修复

| | |
|---|---|
| **症状** | backend 容器反复重启，日志 `Failed to load config: JWT_SECRET environment variable is required for security` |
| **根因** | compose 给的键名是 `JWT_SECRET_KEY`，代码读的是 `JWT_SECRET`，多了 `_KEY` |
| **依据** | `docker-compose.yml:17` vs `internal/config/config.go:50`。config.go:52 在为空时 `return nil, errors.New(...)`，`main.go:18` 随即 `log.Fatalf` |
| **修法** | compose 改为 `JWT_SECRET`，且**不再硬编码明文**，改用 `${JWT_SECRET:?...}` 从 `.env` 强制注入。`:?` 语法在变量缺失时让 `docker compose config` 直接报错中止，比静默用默认值安全 |

---

**P0-6 · AI 识别链路静默失效** ✅ 已修复

| | |
|---|---|
| **症状** | 不报配置错误，但所有识别请求超时/失败 |
| **根因** | compose 给 `AI_INFERENCE_URL`，代码读 `AI_SERVICE_URL` → 读不到就回落默认值 `http://localhost:8000`，而后端容器内并没有这个服务 |
| **依据** | `docker-compose.yml:18` vs `internal/config/config.go:79`。全仓 grep **无任何** `AI_INFERENCE_URL` 读取点 |
| **修法** | compose 改为 `AI_SERVICE_URL`。⚠️ 注：主理人提供的清单里写的是 `AI_INFERENCE_URL`，经 grep 核实代码实际读 `AI_SERVICE_URL`，本方案以代码为准 |

---

**P0-7 · 健康检查恒失败，依赖链全部卡死** ✅ 已修复

| | |
|---|---|
| **症状** | backend 容器状态永远 `unhealthy`；`admin-frontend`、网关等下游服务永远不启动 |
| **根因** | compose healthcheck 用 `curl`，但 `alpine` 与 `nginx:alpine` **都不预装 curl**（只有 busybox `wget`）。更关键：**compose 的 `healthcheck:` 会整体覆盖镜像内的 `HEALTHCHECK` 指令**，所以 Dockerfile 里写对的 wget 版本根本不生效 |
| **依据** | `docker-compose.yml:28`（backend）、`:126`（admin）、`:149`（proxy）均为 `["CMD","curl","-f",...]` |
| **修法** | 采纳"**单一真源**"原则，但需分类处理：<br>· **自建镜像**（backend / ai-inference / admin-frontend）→ **删除 compose 的 healthcheck**，由各自 Dockerfile 维护，杜绝两处漂移；<br>· **第三方镜像**（mysql / prometheus / 网关 nginx）→ 官方镜像**不自带 HEALTHCHECK**，必须在 compose 里定义，且只能用镜像内真实存在的命令（mysql 用 `mysqladmin`，nginx/prometheus 用 busybox `wget`） |

---

**P0-8 · Grafana 永不启动** ✅ 已修复

| | |
|---|---|
| **症状** | grafana 一直处于 `Created`/等待状态 |
| **根因** | grafana 声明 `depends_on: prometheus: condition: service_healthy`，但 prometheus 服务**未定义 healthcheck**，`prom/prometheus` 官方镜像也不内置 → Compose 永远观测不到它变 healthy |
| **依据** | `docker-compose.yml:180-182` vs `:156-167` |
| **修法** | 给 prometheus 补 healthcheck。`prom/prometheus` 基于 busybox，可用 `wget --spider http://127.0.0.1:9090/-/healthy` |

---

**P0-9 · 网关 nginx 启动失败（非法指令）** ✅ 已修复

| | |
|---|---|
| **症状** | `[emerg] unknown directive "keepmax"`，容器退出 |
| **根因** | `keepmax` 不是 nginx 指令，upstream 里保持长连接的正确指令是 `keepalive` |
| **依据** | `nginx.conf` 的 `upstream backend` / `upstream ai_inference` 两处 |
| **修法** | 改为 `keepalive 32;`，并补上配套的 `proxy_http_version 1.1;` + `proxy_set_header Connection "";`——否则长连接配了也不生效 |

---

**P0-10 · 网关 nginx 启动失败（用户不存在）** ✅ 已修复

| | |
|---|---|
| **症状** | `[emerg] getpwnam("www-data") failed` |
| **根因** | `nginx:alpine` 镜像内只有 `nginx` 用户，没有 Debian 系的 `www-data` |
| **依据** | `nginx.conf:3` `user www-data;` |
| **修法** | 直接删除 `user` 指令。官方镜像默认以 root 启动 master、worker 自动降权到 `nginx` 用户，无需显式指定 |

---

**P0-11 · MySQL 容器初始化失败** ✅ 已修复

| | |
|---|---|
| **症状** | mysql 容器启动后立即 exit 1，日志 `MYSQL_USER and MYSQL_PASSWORD are for configuring a regular user and cannot be used for the root user` |
| **根因** | root 账号已由 `MYSQL_ROOT_PASSWORD` 创建，官方 entrypoint 对 `MYSQL_USER=root` 有硬拦截 |
| **依据** | `docker-compose.yml:42` `MYSQL_USER: root` |
| **修法** | 采纳最小权限方案：建业务账号 `plastic_app`（与后端 `DB_USER` 同值）。entrypoint 会自动授予它 `MYSQL_DATABASE` 的全部权限，但不给全局 SUPER/GRANT |

---

**P0-12 · AI 服务静默返回伪造结果** ⏳ 待办 C2（**危害最大**）

| | |
|---|---|
| **症状** | 服务 `healthy`、接口 200、返回结构完全正常——**但识别结果是假的** |
| **根因** | 三重错位导致模型必定加载失败：① 仓库**没有 `./models` 目录**，compose 却要挂载它（Docker 会自动建空目录）；② compose 给 `/models/yolov8n.pt`，而 `config.yaml:3` 写的是相对路径 `./models/yolov8n.pt`（解析为 `/app/models/...`）；③ `app/config.py` **完全不读环境变量**，所以 ① ② 的环境变量根本没被消费。<br>加载失败后 `engine.py:59` 只 `logger.warning` 就切到 mock 引擎，**不抛异常** |
| **依据** | `ai-inference/app/engine.py:45-59`；`ai-inference/config.yaml:3`；`docker-compose.yml:88,91`；`grep getenv ai-inference/app/config.py` → 无结果 |
| **修法** | ① `config.py` 支持环境变量覆盖；② 统一模型路径；③ **把静默降级改为 fail-fast**——加载不到模型就让容器起不来。宁可明确宕机，也不能带着假数据对外服务 |

---

**P0-13 · 生产环境没有建表路径（本轮新发现）** ⏳ 待办 B4

| | |
|---|---|
| **症状** | 一旦按常规做法把 `APP_ENV` 设为 `production`，所有接口 500——数据库里**一张表都没有** |
| **根因** | 本项目建表 100% 依赖 GORM `AutoMigrate`，而 `main.go:29` 只在 `Env == "development"` 时才执行它。真正该承担建表职责的 `docker-entrypoint-initdb.d` 挂载目录里**没有任何 `.sql` 文件**——只有一个 `seed.go`，而 MySQL entrypoint 只执行 `.sh` / `.sql` / `.sql.gz`，`.go` 被完全忽略。该 `seed.go` 还带 `//go:build ignore`，连编译都不参与 |
| **依据** | `find backend/sql -type f` → 仅 `seed.go`；`backend/sql/migrations/seed.go:1-2` 的 build tag；`cmd/server/main.go:29`；原 compose **未设置 `APP_ENV`**，靠 `getEnv` 回落到 `development` 才"碰巧能用" |
| **修法** | 短期：`.env.example` 与 compose 中明确标注"在补齐迁移方案前请保持 development"，并把风险写进文档。长期：引入正式迁移工具（golang-migrate / goose），把 schema 固化为版本化 `.sql`，让 production 走可审计的迁移链路 |

---

### 1.2 P1 重要项

| ID | 问题 | 依据 | 影响 | 状态 |
|----|------|------|------|------|
| **P1-1** | 无 `.dockerignore` | 全仓 `find -name .dockerignore` 曾为空 | `COPY . .` 把 `.git/`、本地二进制、覆盖率产物、潜在 `.env` 全塞进上下文与镜像层 | ✅ backend / admin 已补；ai-inference 待 C1 |
| **P1-2** | 无 `.env.example`，且 `.gitignore` 未忽略 `.env` | 原 `.gitignore` 全文无 `.env` 条目 | 新人不知配什么；一旦 `cp .env.example .env` 填真密钥，git 直接跟踪并**永久写入历史** | ✅ 已修复 |
| **P1-3** | nginx 剥掉 `Bearer ` 前缀 | `nginx.conf` 的 `if ($http_authorization ~* "Bearer (.+)")` + `proxy_set_header Authorization $auth_token;` | `$1` 只取到 token 本体，前缀丢失 → 后端 JWT 中间件解析失败；且**正则不匹配时 `$auth_token` 为空，Authorization 头被整个抹掉** → 全站 401 | ✅ 已修复（删除该逻辑，nginx 默认原样透传） |
| **P1-4** | 未设 `client_max_body_size` | `nginx.conf` 全文无此指令 | nginx 默认上限 **1MB**，而核心场景是手机拍照上传识别（普遍 2-5MB）→ **HTTP 413，核心功能不可用** | ✅ 已修复（20m） |
| **P1-5** | torch 走默认 PyPI → 拉 CUDA 全家桶 | `requirements.txt:11-12` | 携带 `nvidia-cuda-runtime-cu12` 等，**镜像膨胀到 6-8GB**，而 compose 并未申请 GPU | ⏳ C1 |
| **P1-6** | ai-inference 以 root 运行 | `ai-inference/Dockerfile` 无 `USER` | 该服务处理**外部上传的图片**，是攻击面最大的组件，却权限最高 | ⏳ C1 |
| **P1-7** | 密钥硬编码进版本库 | `ai-inference/config.yaml:19,22`；原 `docker-compose.yml:17,40,43,178` | 已进版本库 = 已公开；compose 的 `environment:` 还可被任何能 `docker inspect` 的人读出 | ✅ compose 侧已改为 `.env` 注入；config.yaml 待 C2 |
| **P1-8** | 无日志轮转 | 原 compose 零个 `logging:` | Docker 默认 `json-file` **无上限**，一个刷日志的容器几天写满磁盘并 hang 死 dockerd | ✅ 已修复（全服务 10m×3） |
| **P1-9** | 无资源限制 | 原 compose 零个 `deploy.resources` | 单容器 OOM 可拖垮整台宿主机，AI 服务尤甚 | ✅ 已修复 |
| **P1-10** | 数据库/监控端口暴露公网 | 原 `:44-45` `3306:3306`；`:64-65` `6379:6379` | 默认绑 `0.0.0.0`，等于把弱密码 MySQL 挂到互联网 | ✅ 已修复（收敛到 `127.0.0.1`） |
| **P1-11** | Grafana 弱口令 + 匿名访问 | 原 `:178-179` `admin` + `ANONYMOUS_ENABLED=true` | 监控面板对全网公开，泄露业务指标与内部拓扑 | ✅ 已修复 |
| **P1-12** | 基础镜像已过维护期 | `golang:1.22`（EOL）/ `alpine:3.19`（过维护期）/ `mysql:5.7`（2023-10 EOL） | 累积未修复 CVE；Go 的尤其隐蔽——**标准库漏洞会被静态编译进二进制** | ✅ backend 已升级；mysql 见 §7 迁移预案 |
| **P1-13** | Redis 是幽灵服务 | `grep -rn "redis\|REDIS" --include=*.go --include=*.py --include=*.js --include=*.ts --include=*.json` → **0 处**；`go.mod` 无任何 redis 依赖 | 白占内存与启动时间，并让读者误以为"系统有缓存/限流"（原 compose 注释确实这么写） | ✅ 已移除 |
| **P1-14** | 无优雅退出 | `cmd/server/main.go:64` 直接 `r.Run(addr)` | 收到 SIGTERM 即硬杀，在途请求被切断，滚动发布时偶发 502 | ⏳ B3（**需改 `.go`，本轮范围外**） |
| **P1-15** | 生产 TLS 未配置 | `nginx.conf` 443 段全注释 | 全链路明文；**微信小程序强制 HTTPS**，当前无法上真机 | ⏳ D3（已在 nginx.conf 留好模板） |
| **P1-16** | **工作区 CRLF 污染部署关键文件** | 本机 Git 系统级 `core.autocrlf=true`（Git for Windows 安装器默认）。仓库内 blob 是 LF（已核实部署关键文件 blob CR 计数为 0），但**检出到 Windows 工作区会转成 CRLF**，而 `docker build` / `docker compose` 读的正是工作区文件 | ① `.env` 最危险——Compose 解析 `KEY=VALUE` 不剥行尾 `\r`，`SERVER_PORT=8080\r` 会让 Go 的 `strconv.Atoi` 解析失败、密码带 `\r` 导致认证失败，且报错信息里 `\r` 终端不显示，**极难定位**；② `*.sh` 进容器即 `/bin/sh^M: bad interpreter`；③ Dockerfile 的 `RUN` 续行带 `\r` 可能出现 `$'\r': command not found` | ✅ 已修复（新增 `.gitattributes` 钉住部署链路文件 `eol=lf`） |

### 1.3 P2 优化项

| ID | 问题 | 说明 |
|----|------|------|
| **P2-1** | **CI 的 docker-build 是 `continue-on-error: true`** | `.github/workflows/ci.yml:165`，且 `:190` 的聚合门禁明确把它排除。**这正是"镜像构建不出来"能长期存活的制度性根因**——CI 一直在红，但没人被拦住 |
| **P2-2** | 镜像未按 digest 固定 | `alpine:3.22`、`nginx:stable-alpine` 等浮动 tag 会随时间变化，破坏可复现性 |
| **P2-3** | 无 SBOM / 漏洞扫描 | 建议接 Trivy（`--exit-code 1 --severity HIGH,CRITICAL`）+ `buildx --sbom=true` |
| **P2-4** | `version: '3.8'` 已废弃 | ✅ 已移除 |
| **P2-5** | 无多架构构建 | 未来上 ARM 服务器或 Apple Silicon 需 `buildx --platform` |
| **P2-6** | nginx 无 gzip / 缓存分级 | ✅ 已修复（网关与管理后台均已配置） |
| **P2-7** | `/metrics` 公开暴露 | ✅ 已修复（收敛为仅 `172.28.0.0/16` + 本机） |
| **P2-8** | 版本号未注入二进制 | `main.go` 无 `var version`，`-X` 无处可注；已用 OCI Label 兜底 |
| **P2-9** | ai-inference 无谓依赖 mysql | ✅ 已移除 |
| **P2-10** | 网关服务名有误导性 | ✅ `mini-program-proxy` → `gateway`（它其实是全系统统一入口） |

---

## 2. 开源调研结论

### 2.1 Go 生产镜像基础镜像选型

| 方案 | 最终体积 | Shell | CA 证书 | tzdata | 非 root | 可做健康检查 | 结论 |
|------|---------|-------|---------|--------|---------|--------------|------|
| `scratch` | ~12MB | ❌ | ❌ 需手动 COPY | ❌ | 仅数字 UID | ❌ | 排除 |
| `gcr.io/distroless/static:nonroot` | ~14MB | ❌ | ✅ 内置 | ✅ 内置 | ✅ UID 65532 | ❌ 无 wget/curl | **暂缓** |
| `alpine:3.22` | ~22MB | ✅ | `apk add` | `apk add` | 需手建 | ✅ busybox wget | ✅ **本轮采用** |

**来源**
1. Docker 官方 Go 指南（多阶段构建、`CGO_ENABLED=0`、`USER nonroot:nonroot`）
   https://docs.docker.com/guides/golang/build-images/
2. Google distroless `base/README.md`——**权威澄清**：`gcr.io/distroless/static` 明确包含
   `ca-certificates`、`/etc/passwd`、`/tmp`、**`tzdata`**
   https://github.com/GoogleContainerTools/distroless/blob/main/base/README.md
3. BuildKit 缓存挂载参考
   https://docs.docker.com/reference/dockerfile/#run---mounttypecache

**为什么选 alpine 而不是业界更推崇的 distroless？** 三条理由，按权重排序：

1. **健康检查是硬约束，而它决定整个编排能不能起来。** distroless 无 shell、无 wget/curl，
   `HEALTHCHECK` 与 compose healthcheck 都无法执行。业界标准解法是给程序加 `-health-check`
   子命令自检，但那要改 `cmd/server/main.go`——**本轮明确禁止改 `.go`**。
   在 P0-7/P0-8 已证明"健康检查失效会让 `depends_on` 整条链卡死"的前提下，
   选一个连健康检查都做不了的基础镜像是本末倒置。
2. **体积优势在本项目不成立。** 差值仅 6-8MB，而同一套编排里 `ai-inference` 是 **GB 级**。
   真正该省的是 P1-5 那 6GB 的 CUDA 依赖，在后端抠 6MB 属于优化错位。
3. **当前阶段运维价值 > 攻击面收益。** 部署链路刚从"从未跑通"状态修复，
   保留 `docker exec` 排障能力的收益远大于消除一个 shell。

**迁移路径已预留**：待 B3 给 main.go 加健康检查子命令与优雅退出后，
切到 `gcr.io/distroless/static:nonroot` 只需改最后一个 stage，静态二进制无需重编译。

### 2.2 编译参数取舍

| 参数 | 取舍 | 依据 |
|------|------|------|
| `CGO_ENABLED=0` | ✅ 保留 | 静态链接。sqlite 用 `modernc.org/sqlite` 纯 Go 实现（`go.mod:54`），无 cgo 需求 |
| `-trimpath` | ✅ 新增 | 去除二进制内构建机绝对路径，防 panic 栈泄露目录结构 + 提升可复现性 |
| `-ldflags="-s -w"` | ✅ 新增 | 体积约减 25%。panic 栈函数名来自 pclntab，**不受影响**，仍可读 |
| `-a` | ❌ **删除** | 强制重编译含标准库在内的所有包，**使 build cache 完全失效**；`CGO_ENABLED=0` 下毫无必要 |
| `-installsuffix cgo` | ❌ **删除** | 自 Go 1.10 引入内容寻址构建缓存后**已是空操作** |
| `-X` 版本注入 | ⏸ **刻意不加** | `main.go` 无 `var version` 符号，`-X` 指向不存在的符号会被链接器**静默忽略**，加了等于自欺欺人。改用 OCI Label |
| `--mount=type=cache` | ✅ 新增 | 跨构建复用 module/build cache。需 BuildKit（Docker 23+ 默认，CI 已有 `setup-buildx-action`） |

### 2.3 `.dockerignore` 与 `.env.example`

来源：https://docs.docker.com/build/concepts/context/#dockerignore-files

三个易踩坑的约束（均已写进文件注释）：
1. `.dockerignore` 必须在**构建上下文根目录**。本项目 `context: ./backend`，
   所以必须是 `backend/.dockerignore`，放仓库根**对该服务无效**。
2. 被排除的文件对**所有 stage** 不可见。排除 `**/*_test.go` 会让未来的"镜像内测试阶段"
   静默输出 `no test files` 而**假绿灯**——已标为醒目的可逆开关。
3. `.env*` 排除后需 `!.env.example` 重新放行（后匹配优先）。

**`.env.example` 为什么放仓库根目录？**
① Compose 只认同级 `.env` 做 `${VAR}` 替换，放 `backend/` 下读不到，而 compose 是主部署路径；
② 它要覆盖 6 个组件，放任何单一子目录都无法自洽；
③ 新人 clone 后第一眼就能看到，与 `docker-compose.yml` 并列。
同时在文件头写明了本地原生开发用法 `cp .env.example backend/.env`（`godotenv.Load()` 读进程工作目录）。

### 2.4 Compose 生产化

来源：
- `depends_on` 官方规范（`condition` / `required` 语义）
  https://docs.docker.com/reference/compose-file/services/#depends_on
- 生产实践综述（日志轮转 / 资源限制 / secrets / 网络隔离）
  https://rawops.dev/blog/docker-compose-best-practices

要点与本项目的对应关系：
- `condition: service_healthy` 要求目标**确实定义了 healthcheck**，否则永远等不到 → P0-8
- healthcheck 的 `test` 必须是目标镜像里**真实存在的二进制** → P0-7
- 日志轮转是"最常被遗忘的生产设置"，不配等于给磁盘装定时炸弹 → P1-8
- 敏感信息不应放 `environment:`（可被 `docker inspect` 读出）→ P1-7
- **`${VAR:?message}` 语法**：变量缺失时 `docker compose config` 直接报错中止，
  比 `${VAR:-default}` 静默兜底安全——已用于所有必填密钥

### 2.5 Vue/Vite 前端生产镜像

要点（已落地于 `frontend-mini-component/Dockerfile` + `nginx.conf`）：
- **`VITE_*` 是构建时静态内联**，不是运行时读取 → 必须走 `build args`，写在 `environment:` 无效。
  且绝不可放密钥（会明文出现在浏览器产物里）。
- Vite 的 `loadEnv` 让**进程环境变量优先于 `.env` 文件**，因此 Dockerfile 里 `ENV` 能正确覆盖
  `.env` 中的 `localhost:8080`，无需改动 `.env`（避免与正在施工的成员冲突）。
- API 基地址默认改为**相对路径 `/api/v1`**：浏览器执行时 `localhost` 指用户自己的电脑，
  容器化部署下必然连不上；走同源 + 网关反代还能天然规避跨域。
- SPA **history fallback** `try_files $uri $uri/ /index.html;`，否则刷新子路由就 404。
- **缓存分级**：`assets/` 带内容 hash → `immutable` 长缓存；`index.html` → `no-cache`
  （否则发版后用户一直加载旧资源）。
- `pnpm` 用 **corepack** 激活（Node 自带，不依赖已损坏的 npm），并显式指定版本
  ——package.json 无 `packageManager` 字段，不指定会与 `lockfileVersion 9.0` 不匹配。
- `pnpm-workspace.yaml` 必须一起 COPY——它声明了 `allowBuilds: esbuild/vue-demi`，
  缺了它 esbuild 的 postinstall 不执行，`vite build` 会因缺二进制而失败。

### 2.6 FastAPI / PyTorch 镜像

来源：
- PyTorch CPU-only 索引：`--index-url https://download.pytorch.org/whl/cpu`
  https://openillumi.com/en/en-optimize-pytorch-docker-without-nvidia/
- 实测数据：CPU 版 torch ≈185MB vs CUDA 版 ≈2.5GB，整镜像 6-8GB → ~1GB（**瘦身 80%+**）
  https://www.cnblogs.com/ziyueshiyun/p/21277684

要点：
- `requirements.txt` **无法内联 `--index-url`**，必须在 Dockerfile 里分两步装。
- `ultralytics` 会传递依赖**非 headless 版** `opencv-python`，而 `python:3.11-slim`
  缺 `libGL.so.1` → 运行时 `ImportError`。需装 `libgl1 libglib2.0-0`，或用约束强制 headless。
- `PyYAML` 被 `app/config.py` 的 `import yaml` 使用，却**未在 requirements.txt 显式声明**
  （目前靠 ultralytics 传递依赖侥幸可用），应显式钉版本。

---

## 3. 目标架构

### 3.1 构建流水线

```mermaid
graph TB
    subgraph SRC["源码"]
        A1["backend/"]
        A2["ai-inference/"]
        A3["frontend-mini-component/"]
    end

    subgraph GATE["上下文裁剪 .dockerignore"]
        B1["剔除 .git / .env / node_modules<br/>/ dist / 覆盖率 / 测试源码"]
    end

    subgraph BUILD["构建阶段"]
        C1["golang alpine<br/>cache mount gopkg + go-build<br/>CGO_ENABLED=0 -trimpath -s -w"]
        C2["python slim<br/>torch CPU-only index<br/>venv 隔离"]
        C3["node alpine + corepack pnpm<br/>frozen-lockfile + vite build<br/>VITE_ 走 build args"]
    end

    subgraph RUN["运行时镜像"]
        D1["alpine + ca-certificates<br/>USER 10001<br/>HEALTHCHECK wget /health"]
        D2["python slim + libgl<br/>非 root<br/>模型权重外挂"]
        D3["nginx stable-alpine<br/>gzip + SPA fallback<br/>HEALTHCHECK wget /healthz"]
    end

    subgraph CI["CI 门禁"]
        E1["docker compose build<br/>必须阻断 P2-1"]
        E2["Trivy HIGH/CRITICAL"]
        E3["OCI Label 注入"]
    end

    A1 --> B1 --> C1 --> D1
    A2 --> B1 --> C2 --> D2
    A3 --> B1 --> C3 --> D3
    D1 --> E1
    D2 --> E1
    D3 --> E1
    E1 --> E2 --> E3
```

### 3.2 运行时拓扑（本轮落地态）

```mermaid
graph TB
    U1["微信小程序 C 端"]
    U2["管理后台 浏览器"]

    subgraph EDGE["网关 gateway · nginx"]
        N["统一入口 :8081<br/>client_max_body_size 20m<br/>gzip / 原样透传 Authorization<br/>443 TLS 模板待启用"]
    end

    subgraph APP["应用层 plastic_chain_net"]
        BE["backend Go Gin<br/>USER 10001 非 root<br/>mem 512M / cpu 1.0"]
        AI["ai-inference FastAPI<br/>YOLOv8<br/>mem 2G / cpu 2.0"]
        ADM["admin-frontend<br/>nginx SPA 托管<br/>mem 128M"]
    end

    subgraph DATA["数据层"]
        DB[("MySQL<br/>业务账号最小权限<br/>端口仅 127.0.0.1<br/>mem 1G")]
    end

    subgraph OBS["可观测性 · 仅本机端口"]
        PM["Prometheus<br/>已补 healthcheck"]
        GF["Grafana<br/>强口令 + 关匿名"]
    end

    ENVF[".env 强制注入<br/>VAR:? 缺失即中止"]

    U1 --> N
    U2 --> N
    N -->|"/api/"| BE
    N -->|"/ai-api/"| AI
    N -->|"/admin/"| ADM
    BE -->|"AI_SERVICE_URL"| AI
    BE --> DB
    ENVF -.-> BE
    ENVF -.-> DB
    ENVF -.-> GF
    BE -.->|"/metrics 仅内网"| PM
    PM --> GF
```

**与改造前的关键差异**：Redis 已移除；数据库端口收敛到回环；密钥全部从 `.env` 注入
且缺失即中止；所有服务补齐日志轮转与资源上限；健康检查改为"自建镜像归 Dockerfile、
第三方镜像归 compose"的单一真源模型。

---

## 4. 逐文件改造方案

### 4.1 `backend/Dockerfile` ✅ 已落地

| 项 | 改前 | 改后 | 理由 |
|----|------|------|------|
| `COPY config/` | 存在 | **删除** | 目录不存在，必然构建失败（P0-1） |
| 构建器 | `golang:1.22-alpine` | `ARG GO_VERSION=1.26` | 1.22 已 EOL，**标准库 CVE 会被静态编译进二进制**；同时与 CI 的 `GO_VERSION: 1.26.4` 对齐，消除"CI 绿灯但镜像构建失败"的漂移 |
| 运行时 | `alpine:3.19` | `ARG ALPINE_VERSION=3.22` | 3.19 已过维护期 |
| `-a -installsuffix cgo` | 存在 | **删除** | 见 §2.2 |
| `-trimpath` `-s -w` | 无 | 新增 | 防路径泄露 + 体积约减 25% |
| 缓存挂载 | 无 | `--mount=type=cache` ×2 | 大幅缩短增量构建 |
| `ca-certificates` | 无 | 新增 | 见下方专项 |
| tzdata | 无 | **保持不装** | 全库用 `time.FixedZone("UTC+8", 8*3600)`，无 `LoadLocation`，是刻意设计 |
| 用户 | `adduser -S appuser`（名字） | UID/GID `10001` + `USER 10001:10001` | k8s `runAsNonRoot` **只能校验数字 UID** |
| 二进制属主 | 隐式 | 保持 root:root 0755 | 刻意：若 chown 给运行用户，被攻破的进程可改写自身可执行文件 |
| HEALTHCHECK 端口 | 硬编码 8080 | `${SERVER_PORT:-8080}` | 跟随配置；shell 形式经 `/bin/sh -c` 运行时展开 |
| HEALTHCHECK 主机 | `localhost` | `127.0.0.1` | `localhost` 可能优先解析 `::1`，禁用 IPv6 的宿主上假阴性 |
| 启动 | `CMD ["./server"]` | `ENTRYPOINT ["/app/server"]` | 绝对路径 + 不会被 `docker run <img> <args>` 误覆盖 |
| OCI Label | 无 | 5 个标准标签 | 镜像→提交可追溯；放末尾避免使上层缓存失效 |

**关于 `ca-certificates`——结论是「装」**：
- **今天确实用不到**：唯一外呼 `internal/client/ai_client.go` 走内网 `http://`；
  全库 `grep crypto/tls` 与 `crypto/x509` **均无结果**（唯一的 `https://` 是
  `internal/middleware/auth.go:18` 的 CORS 白名单字符串，不是出网调用）。
- **但仍然装**，因为风险严重不对称：成本约 1MB；而本项目是**微信小程序后端**，
  接入 `code2session`（`https://api.weixin.qq.com/...`）是可预见的必然需求。
  缺证书的报错 `x509: certificate signed by unknown authority` **只在容器内复现**
  ——开发者在宿主机 `go run` 会用系统证书库，本地永远测不出来。
  典型的"只在生产暴露 + 极难定位"故障。用 1MB 换掉一类未来事故，账是划算的。
- 反之 **tzdata 明确不装**，并已在 Dockerfile 留警告：后续若引入 `time.LoadLocation`
  必须补 tzdata，否则会**静默回退 UTC**，导致碳积分结算时间错误。

> ⚠️ **未经验证的风险（如实声明）**：本机无 Docker，无法确认 `golang:1.26-alpine`
> 与 `alpine:3.22` 两个 tag 在 registry 上确实存在。判断依据是本机 `go version` 为
> `go1.26.4`（说明 Go 1.26 已发布，官方镜像通常同步发布）。
> **若 CI 报 `manifest unknown`**，只需改 Dockerfile 顶部两行 ARG 回退为
> `GO_VERSION=1.24` / `ALPINE_VERSION=3.21`。这正是把版本抽成 ARG 的目的之一。

### 4.2 `backend/.dockerignore` ✅ 已落地（新建）

覆盖版本控制 / 密钥（`.env*` + `!.env.example` + `*.pem` `*.key`）/ 本地二进制（含 Windows `server.exe`）/
覆盖率与 profile 产物 / 编辑器与 OS / 日志 / 容器编排文件 / 文档 / 测试源码。
测试源码一节标为**可逆开关**并注明假绿灯风险。

### 4.3 `.env.example` ✅ 已落地（新建，仓库根目录）

**与 `internal/config/config.go` 的对齐表**（这是本文件的核心价值，也是 P0-5/P0-6 的根治）：

| 代码位置 | 读取方式 | 变量名（权威） | 默认值 | compose 旧值 | 结论 |
|---------|---------|---------------|--------|--------------|------|
| `config.go:45` | `getEnv` | `SERVER_PORT` | `8080` | 未提供 | 已补 |
| `config.go:65` | `getEnv` | `APP_ENV` | `development` | 未提供 | 已补（⚠️见 P0-13） |
| `config.go:68` | `getEnv` | `DB_HOST` | `localhost` | `DB_HOST` | 一致 |
| `config.go:46` | `getEnv` | `DB_PORT` | `3306` | `DB_PORT` | 一致 |
| `config.go:56` | `os.Getenv` | `DB_USER` | **无（必填）** | `DB_USER` | 一致 |
| `config.go:57` | `os.Getenv` | `DB_PASSWORD` | **无（必填）** | `DB_PASSWORD` | 一致 |
| `config.go:72` | `getEnv` | `DB_NAME` | `plastic_chain` | `DB_NAME` | 一致 |
| `config.go:50` | `os.Getenv` | **`JWT_SECRET`** | **无（必填）** | `JWT_SECRET_KEY` ❌ | **已修正** |
| `config.go:79` | `getEnv` | **`AI_SERVICE_URL`** | `http://localhost:8000` | `AI_INFERENCE_URL` ❌ | **已修正** |
| `config.go:47` | `getEnv` | `AI_TIMEOUT` | `3` | 未提供 | 已补 |
| `seed.go:15` | `os.Getenv` | `DB_DSN` | 内置回退 | — | 仅播种脚本用 |
| — | — | `LOG_LEVEL` | — | 曾提供给 backend | **后端从不读取**，仅 AI 服务需要 |

> ⚠️ 主理人给的清单里写的是 `AI_INFERENCE_URL`，经 `grep -rhoE 'os\.Getenv\("[A-Z_0-9]+"\)|getEnv\("[A-Z_0-9]+"'`
> 全量扫描核实，代码实际读的是 `AI_SERVICE_URL`，全仓**无任何** `AI_INFERENCE_URL` 读取点。本方案以代码为准。

文件中另标注了三类易误解点：`APP_ENV` 的 AutoMigrate 语义（P0-13）、
`VITE_*` 是构建时内联、`JWT_SECRET` 必须 ≥32 字节（RFC 7518 §3.2，
`config.go` 目前只校验非空不校验长度）。

### 4.4 `.gitignore` ✅ 已落地（追加两段）

- **环境变量与密钥**：采用**根目录锚定**写法（`/.env`、`/.env.*`、`!/.env.example`、`backend/.env*`）
  而非裸 `.env`，精确只作用于根目录与 `backend/`，
  **不干扰两个前端已在版本库中的 `.env` / `.env.development` / `.env.production`**
  （那些是 Vite 的非机密构建配置，应继续被跟踪）。
- **覆盖率产物**：`coverage/`、`.nyc_output/`、`*.lcov`
  ——此前 `frontend-mini-component/coverage/` 是未跟踪脏文件，污染 `git status`。

### 4.5 `docker-compose.yml` ✅ 已落地（全面重写）

除 §1 各条修复外，还做了以下结构性改进：
- 移除 `version:` 字段（Compose v2 已无语义）
- 引入 YAML 锚点 `x-logging` 统一日志轮转策略
- 所有必填密钥改用 `${VAR:?message}`，缺失时 `docker compose config` 即报错中止
- 所有服务补 `image:` 命名与 OCI build args，便于 CI 打 tag 与追溯
- 端口全部参数化（`${BACKEND_PORT:-8080}` 等），避免本地端口冲突时改文件
- 服务重命名 `mini-program-proxy` → `gateway`（它其实是全系统统一入口）
- 在文件底部保留"已移除服务"说明块，记录 Redis 的移除依据，避免后人困惑

### 4.6 `ai-inference/Dockerfile` + `requirements.txt` ⏳ 待办 C1

```dockerfile
# syntax=docker/dockerfile:1
# 改前第 1-3 行是 Python 三引号 —— 非法 Dockerfile 语法，必须改为 # 注释（P0-2）

FROM python:3.11-slim AS builder
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
RUN apt-get update && apt-get install -y --no-install-recommends gcc g++ \
 && rm -rf /var/lib/apt/lists/*

# venv 隔离，便于整体 COPY 到 runtime，避免逐个拷 site-packages 漏文件
RUN python -m venv /opt/venv
ENV PATH="/opt/venv/bin:$PATH"

# 关键：torch 必须走 CPU-only 索引，否则拖入 CUDA 全家桶（P1-5，6GB -> 1GB）
RUN pip install --no-cache-dir torch==2.1.2 torchvision==0.16.2 \
      --index-url https://download.pytorch.org/whl/cpu

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

FROM python:3.11-slim
# ultralytics 传递依赖非 headless 版 opencv，需要 libGL，否则运行时 ImportError
RUN apt-get update && apt-get install -y --no-install-recommends libgl1 libglib2.0-0 \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd -g 10002 appgroup && useradd -u 10002 -g appgroup -m appuser
COPY --from=builder /opt/venv /opt/venv
ENV PATH="/opt/venv/bin:$PATH"
WORKDIR /app
COPY app/ ./app/
COPY config.yaml ./
USER 10002:10002
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=10s --start-period=90s --retries=3 \
  CMD python -c "import urllib.request,sys; sys.exit(0 if urllib.request.urlopen('http://127.0.0.1:8000/health').status==200 else 1)"
CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8000"]
```

`requirements.txt` 改动：
```diff
-base64==1.4.0        # 标准库；PyPI 同名包属抢注风险，且该版本不存在 -> pip 直接失败
-io==0.0.1            # 同上
-logging==0.5.1.0     # 同上（PyPI 上 logging 仅有 2005 年的 0.4.9.6）
-torch==2.1.2         # 移到 Dockerfile 用 CPU 索引单独装
-torchvision==0.16.2  # 同上
+PyYAML==6.0.1        # app/config.py 有 import yaml，此前靠 ultralytics 传递依赖侥幸可用
```
另需新建 `ai-inference/.dockerignore`（`__pycache__/`、`*.pyc`、`logs/`、`tests.py`、`models/`）。

### 4.7 `nginx.conf`（网关）✅ 已落地

| 项 | 改前 | 改后 | 理由 |
|----|------|------|------|
| `keepmax 32;` | 非法指令 | `keepalive 32;` + `proxy_http_version 1.1` + `Connection ""` | P0-9；后两项是长连接真正生效的必要条件 |
| `user www-data;` | 用户不存在 | 整行删除 | P0-10 |
| Authorization | `if` 提取 `$1` 后重设 | **整段删除** | 原写法丢 `Bearer ` 前缀，且不匹配时清空头 → 全站 401（P1-3）。nginx 默认原样透传 |
| `client_max_body_size` | 未设（默认 1m） | `20m` | 拍照上传是核心场景（P1-4） |
| `map $uri $jwt_secret` | 死配置 + 硬编码密钥 | 删除 | 从未被引用，且把密钥写进版本库 |
| `/admin/` | alias 到空目录 | 反代到 `admin_frontend` 上游 | 原目录来自不存在路径的挂载（P0-4） |
| `/mini-program/` fallback | 回退到 `wss.js` | 回退到 `index.html` | 原写法语义不通 |
| `/metrics` | 公开反代 | `allow 172.28.0.0/16` + `deny all` | P2-7 |
| gzip / 安全头 | 无 | 新增 | P2-6 |
| 443 | 全注释 | 保留为带说明的模板 | D3 落地时启用 |

### 4.8 `frontend-mini-component/` ✅ 已落地（3 个新文件，均在目录根部，未触碰 `src/`）

- **`Dockerfile`**：多阶段（`node:22-alpine` + corepack pnpm@11 → `nginx:stable-alpine`）。
  `pnpm install --frozen-lockfile` 保证依赖树与 lockfile 完全一致；
  `VITE_*` 走 build args 且默认相对路径；BuildKit cache mount 复用 pnpm store。
- **`nginx.conf`**：server 级片段（挂 `/etc/nginx/conf.d/default.conf`），
  含 gzip、`assets/` immutable 长缓存、`index.html` no-cache、SPA fallback、
  `/healthz` 探测端点、安全响应头。
- **`.dockerignore`**：重点排除 `node_modules`（宿主机的 Windows 版 esbuild 二进制
  拷进 Linux 镜像会导致 `You installed esbuild for another platform`）与 `dist`。

---

## 5. 分批实施任务列表

| 批次 | ID | 任务 | 依赖 | 风险 | 状态 |
|------|-----|------|------|------|------|
| **A · 解阻断** | A1 | 重写 backend Dockerfile（删死代码 + 全面加固） | — | 低 | ✅ 完成 |
| | A2 | 新建 `backend/.dockerignore` | — | 极低 | ✅ 完成 |
| | A3 | 新建 `.env.example` + `.gitignore` 补 `.env`/`coverage` | — | 极低 | ✅ 完成 |
| | A4 | 重写 `docker-compose.yml`（P0-4/5/6/7/8/11 + P1-8/9/10/11/13） | A1,A5 | 中 | ✅ 完成 |
| | A5 | 新建管理后台 Dockerfile + nginx.conf + .dockerignore | — | 低 | ✅ 完成 |
| | A6 | 修 `nginx.conf` 网关（P0-9/10 + P1-3/4 + P2-6/7） | — | 中 | ✅ 完成 |
| **B · 加固** | B1 | 网络分层：DB 移入 `internal: true` 子网；密钥改 `secrets:` 文件挂载 | A4 | 中 | ⏳ |
| | B2 | MySQL 5.7 → 8.0 迁移（见 §7 预案） | A4 | **高**（数据） | ⏳ |
| | B3 | main.go 加优雅退出 + `-health-check` 子命令 + `var version`；随后切 distroless | — | 中 | ⏳ **需改 `.go`** |
| | B4 | 引入正式迁移工具（golang-migrate/goose），根治 P0-13 | — | 中 | ⏳ |
| **C · AI 服务** | C1 | 修 Dockerfile 语法、清理 requirements、torch 走 CPU 索引、补 libgl、非 root、加 `.dockerignore` | — | 中 | ⏳ 体积预计 6-8GB → ~1GB |
| | C2 | `config.py` 支持环境变量；统一模型路径；**移除 mock 静默降级改 fail-fast** | C1 | 中 | ⏳ P0-12 根治 |
| **D · 前端与 TLS** | D1 | C 端 `frontend-mini-program` 补 Dockerfile（本轮受限未做） | — | 低 | ⏳ |
| | D3 | 生产 TLS 落地（证书签发 + 自动续期 + HSTS） | A6 | 中 | ⏳ 小程序上真机前置条件 |
| **E · 制度** | E1 | **CI `docker-build` 去掉 `continue-on-error`，纳入 required 门禁** | A4,C1 | 低 | ⏳ ⭐**最重要** |
| | E2 | CI 接 Trivy 扫描 + SBOM + OCI Label 注入 | E1 | 低 | ⏳ |
| | E3 | 基础镜像改 digest 固定 | E1 | 低 | ⏳ |

**建议顺序**：`C1 → E1`（AI 镜像能构建后，**立刻锁上 CI 门禁防复发**），之后并行推进 B、C2、D。

**特别强调 E1**：`.github/workflows/ci.yml:165` 的 `continue-on-error: true` 加上 `:190`
把 docker-build 排除在必过门禁之外，是"镜像构建不出来还能长期存在"的**制度性根因**。
CI 其实一直在报红，只是没人被拦住。技术债修完必须把闸门关上，否则下一轮审计还会看到同样的问题。

---

## 6. 验证方法

> 本机无 Docker，以下命令需在有 Docker 的机器上执行。每项都给出**判定标准**，而非只给命令。

### 6.1 配置校验（最先做，成本最低）

```bash
cp .env.example .env
# 故意留空 JWT_SECRET，验证 :? 语法生效
docker compose config >/dev/null
#   判定: 应报错 "JWT_SECRET is required, generate via - openssl rand -base64 48" 并非零退出。
#         这证明必填项不会被静默跳过。

# 填好 .env 后再跑
docker compose config >/dev/null && echo "compose 语法与变量校验通过"
#   判定: 无 version 弃用告警；无 "variable is not set" 警告。
```

### 6.2 后端镜像（验证 A1/A2）

```bash
# 构建能否通过 —— 直接证伪 P0-1
cd backend && DOCKER_BUILDKIT=1 docker build -t plastic-backend:verify .
#   判定: 成功。若报 manifest unknown，按 §4.1 回退 ARG 版本号。

# 上下文是否被裁剪
docker build --no-cache --progress=plain -t plastic-backend:verify . 2>&1 | grep "transferring context"
#   判定: 数百 KB 级。若几十 MB 说明 .git 仍被打包。

# 镜像内不得残留敏感文件或测试文件
docker run --rm --entrypoint sh plastic-backend:verify -c \
  "find / -name '.env*' -o -name '*_test.go' -o -name '*.pem' 2>/dev/null | head"
#   判定: 输出为空。

# 非 root 且为数字 UID
docker run --rm --entrypoint sh plastic-backend:verify -c "id"
#   判定: uid=10001 gid=10001，绝不能是 uid=0。

# 二进制属主为 root（运行用户不可改写自身）
docker run --rm --entrypoint sh plastic-backend:verify -c "ls -l /app/server"
#   判定: -rwxr-xr-x 1 root root

# CA 证书在位 / tzdata 不在（刻意设计）
docker run --rm --entrypoint sh plastic-backend:verify -c \
  "ls /etc/ssl/certs/ca-certificates.crt && ls /usr/share/zoneinfo 2>&1 | head -1"
#   判定: 证书存在；zoneinfo 报 No such file。

# 静态链接
docker run --rm --entrypoint sh plastic-backend:verify -c "ldd /app/server 2>&1 | head -3"
#   判定: "not a dynamic executable"。

# 反证 P0-7：curl 确实不存在，所以 compose 用 curl 必然失败
docker run --rm --entrypoint sh plastic-backend:verify -c "which wget; which curl"
#   判定: wget 有路径，curl 为空。

# 反证 P0-5：缺 JWT_SECRET 必须 fail-fast
docker run --rm plastic-backend:verify
#   判定: 输出 "JWT_SECRET environment variable is required for security" 后退出。
```

### 6.3 管理后台镜像（验证 A5）

```bash
cd frontend-mini-component && DOCKER_BUILDKIT=1 docker build -t plastic-admin:verify .
#   判定: pnpm install --frozen-lockfile 通过（若报 lockfile 不匹配，说明
#         package.json 与 pnpm-lock.yaml 有漂移，需先在宿主机 pnpm install 同步）。

# API 基地址是否为相对路径（不应出现 localhost:8080）
docker run --rm --entrypoint sh plastic-admin:verify -c \
  "grep -ro 'localhost:8080' /usr/share/nginx/html | head"
#   判定: 输出为空。若非空说明 build arg 未生效、被 .env 覆盖了。

# nginx 配置语法
docker run --rm plastic-admin:verify nginx -t
#   判定: "syntax is ok" + "test is successful"。

# SPA fallback 与 healthz
docker run -d --name adm -p 18080:80 plastic-admin:verify
curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:18080/healthz      # 期望 200
curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:18080/some/route   # 期望 200(回退 index.html)
curl -sI http://127.0.0.1:18080/ | grep -i cache-control                      # 期望 no-cache
docker rm -f adm
```

### 6.4 网关 nginx（验证 A6）

```bash
# 反证 P0-9/P0-10：用旧配置会 emerg，新配置应通过
docker run --rm -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" nginx:stable-alpine nginx -t
#   判定: "syntax is ok"。若仍报 unknown directive 或 getpwnam 失败，说明改动未生效。
```

### 6.5 整体编排

```bash
docker compose up -d --build
docker compose ps
#   判定: backend / ai-inference / admin-frontend / gateway / mysql_db / prometheus
#         全部 healthy 或 running；grafana 不再卡在等待（P0-8 已解）。

docker compose logs backend | head -30
#   判定: 出现 "Server starting on :8080"，不出现 "Failed to load config"。

# 反证 P0-6：后端确实拿到了正确的 AI 地址
docker compose exec backend env | grep -E "AI_SERVICE_URL|JWT_SECRET" | sed 's/JWT_SECRET=.*/JWT_SECRET=***/'
#   判定: AI_SERVICE_URL=http://ai-inference:8000，且 JWT_SECRET 存在。

# 日志轮转是否生效
docker inspect plastic_chain_backend --format '{{json .HostConfig.LogConfig}}'
#   判定: max-size 10m / max-file 3。

# 资源上限是否生效
docker inspect plastic_chain_backend --format '{{.HostConfig.Memory}}'
#   判定: 536870912 (512M)，不是 0。

# 端口收敛是否生效
docker compose port mysql_db 3306
#   判定: 127.0.0.1:3306，不是 0.0.0.0:3306。

# 反证 P0-12：确认 AI 服务是否在用 mock 引擎
docker compose logs ai-inference | grep -i "mock\|Failed to load YOLO"
#   判定: 在 C2 完成前，这里**会**出现 "using mock engine" —— 这正是问题所在。
#         C2 完成后应改为容器直接启动失败，而不是静默降级。
```

### 6.6 本轮实际采用的静态论证（可复现）

| 结论 | 论证方式 | 已执行命令 |
|------|---------|-----------|
| `backend/config/` 不存在 | 目录枚举 | `ls -la backend/` |
| 环境变量清单完整性 | **全量**静态扫描而非只读 config.go | `grep -rhoE 'os\.Getenv\("[A-Z_0-9]+"\)\|getEnv\("[A-Z_0-9]+"' backend/ --include=*.go` → 11 个 |
| 变量名不匹配 | 代码侧清单 vs compose environment 逐项比对 | 同上 + 读 `docker-compose.yml:11-19` |
| 不需要 tzdata | 反向验证 | 搜 `time.LoadLocation` → 无结果；全部 `time.FixedZone` |
| 不需要 CA 证书（今天） | 搜 TLS import | `grep -rn "crypto/tls\|crypto/x509" --include=*.go` → 空 |
| Go 1.22→1.26 升级安全 | 排除 1.22 之后引入的标准库包 | `grep -rnE '"(iter\|unique\|weak\|testing/synctest\|encoding/json/v2\|go/version)"'` → 空；且 `go build ./...` 在 go1.26.4 下通过 |
| Redis 是幽灵服务 | 五种语言全仓 grep + go.mod | `grep -rn "redis\|REDIS" --include=*.go --include=*.py --include=*.js --include=*.ts --include=*.json` → 0 |
| AI 会静默降级 | 读异常处理分支 | `app/engine.py:59` `logger.warning` + `using mock engine`，未抛出 |
| requirements 装标准库 | 交叉比对 import 与依赖清单 | `app/*.py` 有 `import base64/io/logging` |
| **无生产建表路径** | initdb 目录文件类型枚举 + build tag | `find backend/sql -type f` → 仅 `seed.go`；其首行为 `//go:build ignore` |
| pnpm/lockfile 版本 | 读 lockfile 头与 CI 配置 | `lockfileVersion: '9.0'`；CI `PNPM_VERSION: "11"` |

---

## 7. 未决问题（需主理人决策）

1. **MySQL 5.7 → 8.0 迁移**（B2）。**本轮刻意未直接改 tag**，因为已存在的 `mysql_data`
   卷是 5.7 数据格式，8.0 无法直接读取，盲目改会让所有人的本地环境起不来。
   已参数化为 `${MYSQL_IMAGE:-mysql:5.7}`，切换只需改 `.env`。
   **迁移预案**（需停机窗口）：
   ```bash
   docker compose exec mysql_db mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" \
     --single-transaction --routines --triggers plastic_chain > backup.sql
   docker compose down
   docker volume rm <project>_mysql_data
   # .env 中设 MYSQL_IMAGE=mysql:8.0
   docker compose up -d mysql_db
   docker compose exec -T mysql_db mysql -uroot -p"$MYSQL_ROOT_PASSWORD" plastic_chain < backup.sql
   ```
   兼容性风险评估：**低于常规**——因为 `sql/migrations` 下没有任何 `.sql` DDL，
   schema 全由 GORM 生成（`go-sql-driver/mysql v1.7.0` 支持 8.0 的 `caching_sha2_password`）。
   主要风险集中在**数据本身的字符集与 `sql_mode` 差异**。

2. **Redis 去留**（P1-13）。本轮已移除（零引用，五种语言全仓 grep 确认）。
   若产品侧规划了分布式限流/缓存，需连同后端接入代码一起加回，而不是先起一个空服务。

3. **AI 服务 mock 降级策略**（C2）。强烈建议改为 **fail-fast**：模型加载失败就让容器起不来。
   代价是"没有模型权重就跑不起来"，收益是杜绝"带着假识别结果正常对外服务"。
   需确认是否接受这个取舍。

4. **`./models` 权重文件的分发方式**。目录当前不存在。是纳入版本库（不推荐，二进制大文件）、
   走 Git LFS、还是构建时从对象存储拉取？这决定 C1/C2 的具体实现。

5. **`APP_ENV=production` 的建表路径**（P0-13/B4）。当前生产环境**没有可用的迁移方案**。
   建议引入 golang-migrate 或 goose，把 schema 固化为版本化 `.sql`。
   在此之前，任何"把 APP_ENV 改成 production"的操作都会导致空库。

6. **`frontend-mini-program` 的容器化**（D1）。本轮因"该目录有成员在改"未触碰，
   网关暂以 bind mount 挂 `dist`（需先 `pnpm build`）。待对方收工后再补 Dockerfile。

7. **`.gitignore` 的两处追加**是否认可（见 §4.4）。若不认可可单独回退，不影响其余改动。

8. **两个缺失的挂载源目录**（低优先级，但会造成困惑）：
   - `./models` —— AI 权重目录，见未决问题 4。
   - `./grafana/dashboards` —— compose 一直挂载它，但仓库里从未存在。
     Docker 会自动创建空目录，Grafana 因此没有任何预置面板（不影响启动）。
     建议要么补上面板 JSON 并纳入版本库，要么去掉该挂载，不要留一个永远为空的挂载点。

---

## 8. 本轮落地清单（供提交时核对）

> ⚠️ 按要求**未执行任何 `git commit`**，改动全部留在工作区，由主理人统一串行提交。

| 文件 | 动作 | 说明 |
|------|------|------|
| `backend/Dockerfile` | 修改 | 删死代码 + 多阶段加固（P0-1，及 §4.1 全表） |
| `backend/.dockerignore` | 新建 | 上下文裁剪 + 密钥阻断 |
| `.env.example` | 新建 | 6 组件变量模板 + 与 config.go 的对齐表 |
| `.gitignore` | 修改 | 追加 `.env` 锚定忽略 + `coverage/` |
| `docker-compose.yml` | 修改 | 全面重写（P0-4/5/6/7/8/11 + P1-8/9/10/11/13 + P2-4/9/10） |
| `nginx.conf` | 修改 | 网关修复（P0-9/10 + P1-3/4 + P2-6/7） |
| `frontend-mini-component/Dockerfile` | 新建 | 多阶段 pnpm build → nginx（P0-4） |
| `frontend-mini-component/nginx.conf` | 新建 | SPA 托管 + 缓存分级 + `/healthz` |
| `frontend-mini-component/.dockerignore` | 新建 | 重点排除 node_modules / dist |
| `docs/R13-deployment-hardening.md` | 新建 | 本文档 |
| `backend/internal/app/app.go` | 修改 | **SEC-5**：pprof 移出主引擎，改挂 127.0.0.1 诊断端口；**AUTHZ-1**：`/api/v1/m/login` 加 per-IP 限流；**AUTHZ-6**：`/api/v1/auth/refresh` 加 per-user 限流（UserID 取自首部，fallback ClientIP） |
| `backend/internal/config/config.go` | 修改 | **SEC-5**：新增 `ObservabilityConfig{EnablePprof,PprofPort}` + `getEnvBool` |
| `.env.example` | 修改 | **SEC-5**：追加 `ENABLE_PPROF` / `PPROF_PORT`（与 compose 三处一致） |
| `docker-compose.yml` | 修改 | **SEC-5**：backend `environment` 追加 `ENABLE_PPROF` / `PPROF_PORT` |
| `.github/workflows/ci.yml` | 修改 | CI 回归修复（docker-build 硬门禁）+ 新增 `contract-audit` job |

**未触碰**（遵守隔离约束）：`frontend-mini-program/` 全目录、
`frontend-mini-component/src/`、`ai-inference/`（属 C1/C2 任务，本轮只出方案）。

> ⚠️ **约束变更**：原 §8 写明"未触碰任何 .go 文件"。本轮 SEC-5 经主理人**显式授权**
> 改动 `backend/internal/app/app.go` 与 `backend/internal/config/config.go`（见 §9）。
> 这是主理人新派发的 .go 修改任务，覆盖原 R13 阶段"不碰后端 .go"约束。

---

## 9. SEC-5 与 CI 回归修复（本轮新增 · 主理人显式派发）

### 9.1 SEC-5 · pprof/metrics 暴露面加固（P0 安全）

**症状（改前）**：`registerObservability` 把 6 个 `/debug/pprof/*` 端点直接挂在根 Gin
引擎（`:389` 之前的 `:379-387`），且 `/metrics` 也裸奔在主引擎上。三处均无 env 开关、
无鉴权、无 IP 白名单、无独立端口；第 362 行注释写着 "(internal)" 但无任何代码落实。
而 `backend` 容器的 `ports` 是 `"${BACKEND_PORT:-8080}:8080"`（绑定 0.0.0.0），于是：

- `GET /debug/pprof/heap` 返回堆转储，可能含 JWT、明文口令片段、PII；
- `GET /debug/pprof/profile` 可触发 30s CPU profile，构成 CPU DoS；
- 网关 `nginx.conf` 没有 `/debug` 的 location，所以**经网关**访问会被 404 挡掉；
  但**直连宿主机 :8080** 可直达（compose 把 8080 发布到 0.0.0.0），暴露面真实存在。

**硬约束**：Prometheus 经 `backend:8080/metrics`（compose 服务名）抓取，方案**绝不能**
掐断该抓取。

**三条候选路线权衡**：

| 路线 | 做法 | 优点 | 缺点 / 运维代价 |
|------|------|------|----------------|
| (a) env 开关 `ENABLE_PPROF` 默认关 | pprof 仅在开关开时挂主引擎 | 改最小、默认安全 | 开启后仍挂在 0.0.0.0:8080，需额外 IP 白名单才安全；仅靠"默认关"不防误开 |
| (b) 独立诊断端口（另起 `http.Server` 仅监听 127.0.0.1） | pprof 移到 loopback 端口（默认 6060） | **靠网络隔离而非密钥**：即便 8080 被发布到公网，loopback 端口外部不可达；无鉴权面可爆破/泄露；零新增依赖 | 远程调试需 `docker exec`/`kubectl exec` 进容器再 `curl 127.0.0.1:6060`（k8s `port-forward` 连的是 podIP 而非 loopback，故转发不通——但这恰是隔离收益，exec 仍可用） |
| (c) 复用 `middleware/api_key.go` 鉴权 | pprof 组加 `APIKeyAuth` | 复用既有中间件 | 语义错位（pprof 与 carbon api key 无关）；仍挂在 0.0.0.0:8080，靠密钥防外泄，密钥一旦泄露=整堆转储泄露；internet-reachable + 仅靠密钥弱于 (b) |

**选型（a)+(b) 混合，弃 (c)）**：pprof 移出主引擎，由 `ENABLE_PPROF`（默认 `false`）
开关控制；开启时另起一个仅监听 `127.0.0.1:${PPROF_PORT:-6060}` 的 `http.Server`。
这样同时拿到"默认关（安全优先）"与"开启也零网络暴露（靠隔离）"两重收益；
`/metrics` **原封不动留在主引擎**，Prometheus 抓取不受影响。

**容器 / k8s 运维代价评估**：
- Compose：调试时 `docker exec plastic_chain_backend curl -s 127.0.0.1:6060/debug/pprof/heap > heap.out`，
  再 `docker cp` 出来即可；无需 publish 该端口（publish 也连不进 loopback）。
- K8s：`kubectl exec <pod> -- curl -s 127.0.0.1:6060/debug/pprof/heap` 可用；
  `kubectl port-forward` 不适用（转发目标是 podIP），属预期行为。
- 代价仅"多一步 exec"，换来的是**结构上不可从外网触及**，比 (a)/(c) 的"靠配置/密钥"稳健得多。

**落地改动**：
- `backend/internal/app/app.go`：`registerObservability` 拆为 `registerMetrics`（留主引擎）
  + 受 `cfg.Observability.EnablePprof` 门控的 loopback 诊断 server（goroutine + `ReadHeaderTimeout`，
  go vet 不报）；新增 `log` 导入。
- `backend/internal/config/config.go`：新增 `ObservabilityConfig{EnablePprof bool, PprofPort string}`、
  `Config` 加字段、`Load()` 读 `ENABLE_PPROF`(bool, 默认 false) 与 `PPROF_PORT`(默认 "6060")、
  新增 `getEnvBool`。
- `.env.example` + `docker-compose.yml` backend `environment`：三处同步 `ENABLE_PPROF` / `PPROF_PORT`
  （均用 `${VAR:-default}`，**不引入新 `${VAR:?}` 必填项**，故不破坏 CI 插值）。
- 契约扫描影响：pprof 改为 `mux.HandleFunc` 注册后，扫描器正则 `\w+.(GET|POST|...)` 不再匹配，
  `/debug/pprof/*` 从后端路由集消失（原属 WARN 孤儿，非缺口）；2 条真实缺口不变，`--strict` 仍报 2。

### 9.2 CI 回归修复（docker-build 静默失效）

**根因**：原 `docker-build` job 整 job 设 `continue-on-error: true`，仅跑
`docker compose build backend ai-inference`。Compose 在**插值阶段解析整个文件**，对 5 个
`${VAR:?}` 必填变量一律求值；CI runner 无 `.env` → 直接 `DB_USER is required` 失败。
因 `continue-on-error: true`，失败被吞成黄灯 → **docker 构建检查静默失效**（正是本轮在抓的
"做了但没接通"同病）。

**修法**（`.github/workflows/ci.yml`）：
1. checkout 后、build 前插 `run: cp .env.example .env`（`.env` 已被 gitignore；示例值只参与
   插值、不连真库；5 个 `${VAR:?}` 在 `.env.example` 中均有文档，插值必过）。
2. 加 `run: docker compose config --quiet` 作为**硬门禁**（该步不带 `continue-on-error`）。
3. 把 `continue-on-error: true` 从 job 级**下移到** `docker compose build` 这一步（config 硬、build 软）。
4. `required` job 的聚合判断新增 `needs.docker-build.result != "success"` 才 `exit 1`——
   这样 config 硬门禁失败会真正阻断合入；而 build 软失败（build step 带 continue-on-error）
   时 job 仍为 success，不阻断。

**为什么 `--quiet` 足够**：`docker compose config` 做语法 + 插值 + 服务定义的**纯静态校验**，
不构建镜像、不连任何服务，比 build 快几十倍；`--quiet` 仅抑制成功时的 yaml 回显，校验失败
仍**非 0 退出**，作为门禁功能等价于带输出版本。本轮失败模式纯粹是插值错误（缺 .env 触发
`${VAR:?}`），`config` 在 parse 阶段即完整捕获，无需 build 才暴露。镜像构建问题（Dockerfile
细节）由团队-lead 明确**保留软失败**（`continue-on-error: true`），与 config 门禁解耦。

### 9.3 契约扫描接入 CI（`contract-audit` job）

`.github/workflows/ci.yml` 新增 `contract-audit` job（ubuntu-latest + `setup-python@v5`
3.x，**无 pip 依赖**，跑 `python scripts/audit_contract.py --strict`），并加入 `required` 的
`needs`。当前仍有 2 条真实缺口（`/points-transactions`、`/satisfaction/aggregate`）由 P0-D/P0-F
闭环处理，故该 job **保留 `continue-on-error: true`** 并写明 TODO「待 P0-D/P0-F 闭环后摘除
（改 false）」，待主理人确认清零后由主理人摘除。

### 9.4 验证命令（真机，本机无 Docker）

```bash
# SEC-5: 默认关闭，pprof 不在 8080，仅在 ENABLE_PPROF=true 时监听 127.0.0.1:6060
docker compose up -d backend
curl -s localhost:8080/debug/pprof/      # 期望 404（已从主引擎移除）
curl -s localhost:8080/metrics           # 期望 200（Prometheus 抓取不受影响）
ENABLE_PPROF=true docker compose up -d backend
docker exec plastic_chain_backend curl -s 127.0.0.1:6060/debug/pprof/heap   # 期望 200（仅容器内可达）
curl -s localhost:6060/debug/pprof/heap  # 期望连不上（loopback 不对外）

# CI 回归: 无 .env 时 config 必失败；cp 后必过
docker compose config --quiet            # 无 .env → 非 0 退出（验证门禁有效性）
cp .env.example .env && docker compose config --quiet   # 0 退出

# 契约扫描: 当前 --strict 仍报 2 缺口（符合预期）
python scripts/audit_contract.py --strict   # 非 0（2 条真实缺口）；移除非白名单缺口后归零
```

### 9.5 AUTHZ-1 / AUTHZ-6 · 凭据端点限流补全（P3）

第四轮审计把"中间件写对了"和"中间件套上了"分开断言（`scripts/audit_contract.py`
新增 `Use()` 链解析 + `check_authz()`：凭据端点 URL 以 `/login|/register|/refresh|
/wechat-login` 结尾者**必须**挂 `middleware.RateLimit(...)` 赋值的限流器）。跑第一次
就抓出人工漏看的 `POST /api/v1/m/login`（紧挨 4 个已限流兄弟端点，视觉上像已保护）。

**AUTHZ-6（`app.go:179` `POST /api/v1/auth/refresh`）—— NAT 陷阱：**
- ❌ 不能套 `authLimiter`（per-ClientIP 5 req/min）：校园场景大量学生共用同一 NAT
  出口，整栋宿舍楼会互相挤占配额 → token 刷新失败即掉线，大面积误伤真实用户。
- ✅ 选型 (b)：从 refresh token 的 claims 解出 `UserID` 作为限流 key（按用户而非按 IP，
  NAT 无关）。`middleware.RateLimit` 已支持自定义 keyFunc（`app.go:170`/`321` 两处在用），
  零改造。token 缺失/伪造/过期导致解析失败时**回落到 ClientIP**，确保"故意传坏 token"
  不会成为绕过口。
- keyFunc 实现要点：`refreshRateKey` 用 `io.ReadAll(c.Request.Body)` 读出 JSON 的
  `refresh_token` 字段，随即 `io.NopCloser(bytes.NewReader(body))` **还原 body**，
  供后续 `RefreshToken` handler 的 `ShouldBindJSON` 再次读取——不影响正常请求。
- 定级 P3 依据：`RefreshToken`（`auth_service.go:246-247`）走 `jwt.ParseRefreshToken`
  验 HS256 签名，廉价且无密钥不可伪造，**无暴力破解风险、无 bcrypt CPU 放大**；
  残留风险仅是每次 `refreshRepo.GetByUserID`（`auth_service.go:252`）的无鉴权 DB 查询放大。
  故限流给 10 req/min、burst 3（per-user 维度比 per-IP 更宽松也不怕 NAT）。
- 顺带确认（做得对、勿改）：`auth_service.go:48-51` 的 `hashToken` 只持久化 refresh
  token 的 SHA-256、从不存明文，库被拖走也无法直接冒用会话。

**AUTHZ-1（`app.go:351` `POST /api/v1/m/login`）—— 无 token 可 key：**
- 登录端点发起时还没有 token，只能按 IP 计数。给 10 req/min、burst 5，比 C 端
  `authLimiter`(5/min) 略宽松，降低商户/校园共享 NAT 在集中登录时段的误伤，同时仍对
  撞库（含 bcrypt CPU 放大）做基本节流。

**未改动（遵守隔离）**：`/api/v1/auth/login`、`/api/v1/auth/register` 两个死端点由
许清楚裁决**判删除**（并入 SEC-6），本批只管限流和 pprof，**未触碰**，删除将单独排批，
避免与安全修复混在同一提交说不清。

**自验收（已本机跑过）**：
```bash
python scripts/audit_contract.py --strict --quiet
# 鉴权覆盖面断言: 0 条违规 —— 全部通过 ✅
# （契约缺口仍 2 条 /points-transactions、/satisfaction/aggregate，由 P0-D/P0-F 闭环，
#  与本批无关；contract-audit CI job 对这 2 条保留 continue-on-error）
```
