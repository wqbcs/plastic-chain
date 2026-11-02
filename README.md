# 塑链（Plastic Chain）· 循环再生数字孪生系统

校园/社区软塑「回收 → 再生 → 消费 → 再回收」微循环的可信数据基础设施 + 多端业务前台。
差异化核心是**信任层**：每次回收/再生/减碳都可追溯、可审计、可防篡改
（哈希链 + Merkle 证明 + eIDAS 签章 + 一致性校验，对齐 EU ESPR/DPP 与 GS1 数据形态）。

## 仓库结构

| 目录 | 说明 |
|---|---|
| `backend/` | Go 1.27 + Gin + GORM 业务服务（handler/service/repository/pkg 分层，信任层在 `pkg/certseal`、`pkg/eidas`、`pkg/dataintegrity`、`pkg/gs1`、`pkg/opendpp`） |
| `ai-inference/` | Python + FastAPI + YOLO 塑料识别服务（诚实性契约：无真实权重默认 503，不伪造结果） |
| `frontend-mini-program/` | C 端用户前台（Vue 3 + Vant 4 + Pinia + Vite，**当前为 H5 SPA 形态**，非原生小程序） |
| `frontend-mini-component/` | 运营管理后台（Vue 3 + Element Plus + Vite） |
| `scripts/` | 门禁脚本：契约审计 `audit_contract.py`、文档引用完整性 `check_git_refs.py`、同形字扫描 `check_homoglyphs.py`、变异测试台 |
| `docs/` | R8–R19 设计/审计/改进文档、ADR、部署与设计文档（历史口径以 `docs/PROJECT_OVERVIEW_2026-10-02.md` 与 `docs/plans/` 最新方案为准） |
| `deliverables/` | 调研与方案交付物 |

## 快速开始

```bash
# 1) 本地全量门禁（与 CI 一致）：后端 build/vet/test -race + 双前端测试与构建
make ci

# 2) 容器化起全栈（MySQL/后端/AI/后台/网关/Prometheus/Grafana）
cp .env.example .env   # 按文件内注释填必填项（密钥用 openssl rand -base64 48 生成）
docker compose config --quiet && docker compose up -d --build
```

单独跑某一端：

```bash
cd backend && go build ./... && go vet ./... && go test -race ./...
cd frontend-mini-program && pnpm install && pnpm exec vitest run --coverage && pnpm build
cd frontend-mini-component && pnpm install && pnpm test && pnpm build
python scripts/audit_contract.py --strict   # 前后端契约审计（硬门禁）
```

## 质量门禁（与 `.github/workflows/ci.yml` 一致）

- Go：`go build` + `go vet` + `go test -race`（原子覆盖率）+ gosec 高危扫描
- 前端：vitest（C 端带覆盖率阈值：statements/lines 80%、branches 55%、functions 65%）+ `vite build` + vue-tsc（报告态）
- 契约：`scripts/audit_contract.py --strict`（前后端路由集合差，**硬门禁**，白名单须带 reason/owner/expires）
- 部署：`docker compose config --quiet` 静态校验为硬门禁

## 当前状态与改进路线

- 最新事实基线与改进清单：`docs/plans/improvement-plan-2026-11-02.md`
- 项目定位与信任层设计：`docs/PROJECT_OVERVIEW_2026-10-02.md`
- 历史 R 系列文档为过程档案，口径冲突时以上两份为准。

## 贡献约定

- 提交信息用中文、说明「为什么」；按逻辑分块提交，不用 `git add -A`。
- 任何「声称完成」必须附可执行验证（命令 + 结果）；禁止假绿（空断言、`t.Skip` 遮羞）。
- 死代码/501 端点要么实现要么删除，不允许「看起来有」的空壳面。
