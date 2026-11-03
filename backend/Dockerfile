# syntax=docker/dockerfile:1
# =============================================================================
# 塑链 (Plastic Chain) · 后端 Go 服务 生产镜像
# -----------------------------------------------------------------------------
# 设计依据 (详见 docs/R13-deployment-hardening.md 第 2 节「开源调研结论」):
#   - Docker 官方 Go 指南 : 多阶段构建 + CGO_ENABLED=0 + USER nonroot
#     https://docs.docker.com/guides/golang/build-images/
#   - BuildKit 缓存挂载   : --mount=type=cache 复用 module / build cache
#     https://docs.docker.com/reference/dockerfile/#run---mounttypecache
#   - Google distroless   : 已评估，本轮「刻意不用」，理由见下方 [基础镜像取舍]
#     https://github.com/GoogleContainerTools/distroless/blob/main/base/README.md
#
# 构建要求: Docker 23+ / Compose v2 (BuildKit 默认开启)。
#           如遇 "the --mount option requires BuildKit"，请设 DOCKER_BUILDKIT=1。
# =============================================================================

# 版本集中声明，便于一处升级 / CI 覆盖 (docker build --build-arg GO_VERSION=x)
#   GO_VERSION    : 与 .github/workflows/ci.yml 的 GO_VERSION 对齐，消除
#                   「CI 绿灯但镜像构建失败」的版本漂移。go.mod 声明 go 1.22，
#                   使用更新的工具链向后兼容(语言语义仍按 1.22 编译)，同时获得
#                   Go 标准库安全补丁 —— 1.22 已 EOL，不应再用于生产构建。
#   ALPINE_VERSION: 3.19 已过维护期，升级到受支持版本以获取 CVE 修复。
ARG GO_VERSION=1.26
ARG ALPINE_VERSION=3.22

# =============================================================================
# Stage 1 — 构建
# =============================================================================
FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src

# 依赖层与源码层分离: go.mod/go.sum 未变时该层命中缓存，不重新下载依赖。
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

# 编译参数说明:
#   CGO_ENABLED=0 : 纯静态链接，运行时不依赖 libc，可在任意精简基础镜像上运行。
#                   本项目 sqlite 驱动为 modernc.org 纯 Go 实现，无需 cgo。
#   -trimpath     : 去除二进制中的本地绝对路径，避免 panic 栈泄露构建机目录结构，
#                   同时提升构建可复现性。
#   -ldflags="-s -w": 去符号表(-s)与 DWARF 调试信息(-w)，二进制体积约减 25%。
#                   注: panic 栈的函数名来自 pclntab，不受影响，仍可读。
#   已移除原有的 `-a -installsuffix cgo`:
#     · -a 强制重编译含标准库在内的所有包，使 Go build cache 完全失效，
#       是构建耗时的主要来源，且在 CGO_ENABLED=0 下毫无必要。
#     · -installsuffix 自 Go 1.10 引入内容寻址构建缓存后已是空操作。
#   未注入 -X 版本变量: cmd/server/main.go 目前没有 `var version` 符号，
#     -X 指向不存在的符号会被链接器静默忽略，属于「看起来有用实则无效」的配置。
#     版本可追溯性改用下方 OCI 标准标签实现(docker inspect 可读)。
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server/

# =============================================================================
# Stage 2 — 运行时
# -----------------------------------------------------------------------------
# [基础镜像取舍] alpine vs distroless vs scratch —— 本轮选择 alpine，理由:
#   1. 健康检查是硬需求。distroless/scratch 无 shell、无 wget/curl，Dockerfile
#      的 HEALTHCHECK 与 compose healthcheck 都将无法执行。让 distroless 支持
#      健康检查的标准做法是给程序加一个 `-health-check` 子命令，那需要改动
#      cmd/server/main.go —— 本轮任务范围明确不含 .go 文件改动。
#   2. 体积差异不重要。distroless/static 约 2MB，alpine 约 8MB，差 6MB；
#      而同栈的 ai-inference 镜像是 GB 级别，在此抠 6MB 属于优化错位。
#   3. 当前处于「部署链路刚修复」阶段，保留 shell 以便 docker exec 排障，
#      运维收益显著大于攻击面收益。
#   迁移路径已写入 docs/R13-deployment-hardening.md 任务 B3(待 main.go 支持
#   健康检查子命令后，可平滑切换到 gcr.io/distroless/static:nonroot)。
# =============================================================================
FROM alpine:${ALPINE_VERSION}

# [ca-certificates 取舍] 主理人要求给出判断，结论: 装。
#   现状: 后端唯一外呼是 internal/client/ai_client.go，走 compose 内网 http://，
#         全库无 crypto/tls、crypto/x509 引用，今天确实用不到 CA 根证书。
#   但仍然装，因为风险不对称:
#     · 成本 = 约 1MB 体积 + 一个已合并的 apk 层，可忽略。
#     · 收益 = 本项目 C 端是微信内 H5，接入 code2session
#       (https://api.weixin.qq.com/...) 等 HTTPS 外呼是可预见的必然需求；
#       缺证书时的报错是 `x509: certificate signed by unknown authority`，
#       且只在容器内复现(开发者在宿主机直接 go run 会用系统证书库，测不出来)，
#       属于「只在生产暴露且极难定位」的故障类型。
#   反之 tzdata 明确不装: 全库统一使用 time.FixedZone("UTC+8", 8*3600)
#   (internal/model/organization.go 等)，无任何 time.LoadLocation 调用，
#   这是刻意的无 tzdata 依赖设计。
#   ⚠️ 后续若有人引入 time.LoadLocation，必须在此处补 tzdata，否则会静默
#      回退到 UTC 并产生错误的碳积分结算时间。
#
# 显式指定数字 UID/GID: Kubernetes 的 runAsNonRoot 只能校验数字 UID，
# 用户名形式的 USER 会被判定为「无法确认非 root」而拒绝调度。
RUN apk add --no-cache ca-certificates \
 && addgroup -g 10001 -S appgroup \
 && adduser  -u 10001 -S appuser -G appgroup

WORKDIR /app

# 二进制保持 root 属主 + 全局可执行(0755)，运行用户无写权限。
# 这是刻意的: 若 chown 给 appuser，被攻破的进程就能改写自身可执行文件。
COPY --from=builder /out/server /app/server

# 原第 18-19 行的 `COPY config/ ./config/` 已删除。
#   backend/config/ 目录从不存在，该指令必然导致构建失败 —— 这是本仓库镜像
#   长期构建不出来的根因。且配置全部走环境变量(internal/config/config.go 用
#   godotenv.Load() + os.Getenv)，符合 12-factor，无需镜像内配置目录。
#   环境变量清单见仓库根目录 .env.example。

EXPOSE 8080
USER 10001:10001

# 健康检查改进:
#   1. 端口跟随 SERVER_PORT 变化。HEALTHCHECK 的 shell 形式经 /bin/sh -c 执行，
#      ${SERVER_PORT:-8080} 在运行时展开，与 internal/config/config.go 的
#      默认值保持一致。原写法硬编码 8080，改端口后健康检查会永久失败。
#   2. localhost 改 127.0.0.1。容器内 localhost 可能优先解析到 ::1，而在禁用
#      IPv6 的宿主机上会 connection refused，造成健康检查假阴性。
#   3. start-period 10s -> 15s。启动需完成 MySQL 连接(main.go:24)，10s 偏紧。
#   /health 路由定义于 internal/app/app.go:158。
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -q --spider "http://127.0.0.1:${SERVER_PORT:-8080}/health" || exit 1

# ENTRYPOINT 替代 CMD: 使用绝对路径且不会被 `docker run <image> <args>` 误覆盖。
ENTRYPOINT ["/app/server"]

# OCI 标准标签 —— 由 CI 通过 --build-arg 注入，实现镜像到提交的可追溯。
# 放在文件末尾: LABEL 层变化不会使上方任何构建层缓存失效。
ARG VERSION=dev
ARG VCS_REF=unknown
ARG BUILD_DATE=unknown
LABEL org.opencontainers.image.title="plastic-chain-backend" \
      org.opencontainers.image.description="塑链 · 循环再生数字孪生系统 后端服务 (Go/Gin)" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}" \
      org.opencontainers.image.created="${BUILD_DATE}"
