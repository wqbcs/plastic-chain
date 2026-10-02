# syntax=docker/dockerfile:1
# =============================================================================
# 塑链 · 管理后台 Web 控制台 (Vue3 + Element Plus + Vite) 生产镜像
# -----------------------------------------------------------------------------
# 新建原因: docker-compose.yml 原先把 admin-frontend 的构建上下文指向
#           ./frontend/admin —— 该目录从不存在，本服务从未构建成功过(P0-4)。
#           真实的管理后台就是本目录 frontend-mini-component/。
#
# 本文件只新建于该目录「根部」，未触碰 src/ 下任何业务代码。
# =============================================================================

# 与 .github/workflows/ci.yml 对齐: NODE_VERSION=22 / PNPM_VERSION=11
ARG NODE_VERSION=22
ARG PNPM_VERSION=11

# =============================================================================
# Stage 1 — 构建
# =============================================================================
FROM node:${NODE_VERSION}-alpine AS builder

# 用 corepack 激活 pnpm。
#   · package.json 没有 packageManager 字段，故必须显式指定版本，
#     否则 corepack 会挑一个默认版本，与 lockfile 的 lockfileVersion 9.0 可能不符。
#   · 本仓库不能用 npm install（宿主机 npm 已损坏），corepack 是 Node 自带的
#     官方分发方式，不依赖 npm registry 的全局安装，最稳妥。
ARG PNPM_VERSION
RUN corepack enable && corepack prepare pnpm@${PNPM_VERSION} --activate

# pnpm 的 store 放到 PNPM_HOME 下，配合 BuildKit cache mount 跨构建复用
ENV PNPM_HOME="/pnpm"
ENV PATH="${PNPM_HOME}:${PATH}"

WORKDIR /app

# 依赖层与源码层分离: 只有清单文件变化时才重装依赖。
# pnpm-workspace.yaml 必须一起拷 —— 它声明了 allowBuilds(esbuild/vue-demi)，
# 缺了它 esbuild 的 postinstall 不会执行，vite build 会因缺二进制而失败。
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./

# --frozen-lockfile: lockfile 与 package.json 不一致时直接失败，
# 保证镜像里的依赖树与提交进版本库的完全一致(可复现构建)。
RUN --mount=type=cache,target=/pnpm/store \
    pnpm install --frozen-lockfile

COPY . .

# ⚠️ VITE_ 变量是「构建时」静态内联进 JS 产物的，不是运行时读取。
#    因此必须在 build 阶段作为 build-arg 传入；写在 compose 的 environment: 里无效。
#    默认值用相对路径 /api/v1 而不是 http://localhost:8080/api/v1:
#      浏览器执行时 localhost 指的是「用户自己的电脑」，容器化部署下必然连不上。
#      改走相对路径后请求发往同源，由前置 nginx 网关反代到 backend，
#      同时天然规避跨域。
#    Vite 的 loadEnv 会让「进程环境变量」优先于 .env 文件，
#    所以这里的 ENV 能正确覆盖 .env 中的 localhost 取值，无需改动 .env 文件。
ARG VITE_API_BASE_URL=/api/v1
ARG VITE_AI_BASE_URL=/ai-api/v1
ARG VITE_APP_TITLE="塑链 - 管理后台"
ENV VITE_API_BASE_URL=${VITE_API_BASE_URL} \
    VITE_AI_BASE_URL=${VITE_AI_BASE_URL} \
    VITE_APP_TITLE=${VITE_APP_TITLE}

RUN pnpm build

# =============================================================================
# Stage 2 — 运行时 (nginx 静态托管)
# -----------------------------------------------------------------------------
# 用 stable-alpine 而非具体小版本号: 本机无 Docker 无法校验 tag 是否存在，
# stable-alpine 是长期存在的稳定别名。生产建议改为 digest 固定(见文档 P2-2)。
# =============================================================================
FROM nginx:stable-alpine

# SPA 专用 server 配置(gzip / history fallback / 缓存头分级 / healthz 端点)
COPY nginx.conf /etc/nginx/conf.d/default.conf

# 只拷贝构建产物，不带任何源码与 node_modules
COPY --from=builder /app/dist /usr/share/nginx/html

EXPOSE 80

# 健康检查用 busybox wget —— nginx:alpine 镜像内 **没有 curl**。
# 这正是原 compose healthcheck 写 curl 会导致容器恒 unhealthy 的原因(P0-7)。
# 探测自定义的 /healthz 而非 /，避免 SPA fallback 把任何路径都返回 200 而失去探测意义。
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -q --spider http://127.0.0.1/healthz || exit 1

CMD ["nginx", "-g", "daemon off;"]

ARG VERSION=dev
ARG VCS_REF=unknown
ARG BUILD_DATE=unknown
LABEL org.opencontainers.image.title="plastic-chain-admin-frontend" \
      org.opencontainers.image.description="塑链 · 循环再生数字孪生系统 管理后台 (Vue3/Element Plus)" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}" \
      org.opencontainers.image.created="${BUILD_DATE}"
