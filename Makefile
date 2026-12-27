# =============================================================================
# 塑链 (Plastic Chain) — 本地 / CI 统一命令入口
# 用法: make <target>
#   make ci          运行全部本地门禁 (Go 后端 + 双前端 测试 + 构建)
#   make go-quality  后端 build + vet + test(race+coverage)
#   make test-go     仅后端单测 (race + coverage)
#   make test-fe     双前端单测 (C 端带覆盖率门禁)
#   make build-fe    双前端构建
#   make fe-static   C 端静态门禁 (i18n / Vant 标签 / 图标字体 / 路由可达 / 首屏预算)
#   make demo-selftest 体验站自检 (tools/demo-server.mjs --selftest)
#   make docs-integrity  文档 Git 引用可验证性门禁（含扫描器自证）
#   make e2e         三条端到端旅程 (L1 账号 / L2 投递 / L3 兑换)，日志落 tmp/
# 说明: 与 .github/workflows/ci.yml 中的命令保持一致, 避免本地/CI 漂移。
#
# E2E 的两种用法（Windows 通常没有 make）:
#   Linux/macOS/CI : make e2e
#   Windows        : powershell -ExecutionPolicy Bypass -File scripts/e2e.ps1
# 两者等价：都是 `cd backend && go test -count=1 -v ./internal/e2e/...`，
# 退出码原样透传；日志由测试自身写到仓库根 tmp/e2e_l{1,2,3}.log。
# =============================================================================

GO    ?= go
PNPM  ?= pnpm
PYTHON ?= python
BACKEND_DIR := backend
FE_PROG    := frontend-mini-program
FE_COMP    := frontend-mini-component
E2E_LOG_DIR := tmp

.PHONY: help ci go-quality test-go test-fe build-fe fe-static admin-static verify-cross demo-selftest docs-integrity e2e

help:
	@echo "Targets:"
	@echo "  make ci          全部本地门禁 (Go + 双前端 + C 端静态 + 后台静态 + 体验站自检)"
	@echo "  make go-quality  后端 build + vet + test(race+coverage)"
	@echo "  make test-go     仅后端单测 (race + coverage)"
	@echo "  make test-fe     双前端单测"
	@echo "  make build-fe    双前端构建"
	@echo "  make fe-static   C 端静态门禁 (i18n/Vant/图标/路由/失败文案/首屏预算)"
	@echo "  make admin-static  后台静态门禁 (el-* 标签/图标注册/表格空态)"
	@echo "  make demo-selftest  体验站自检 (API 层断言，无 dist 时页面断言 skip)"
	@echo "  make docs-integrity  文档 Git 引用可验证性门禁（含扫描器自证）"
	@echo "  make e2e          三条 E2E 旅程 (L1/L2/L3)，日志写 tmp/"

ci: go-quality test-fe build-fe fe-static admin-static verify-cross demo-selftest

# C 端静态门禁：这些检查不跑测试、不构建，只看源码与产物是否符合约定。
# 与 .github/workflows/ci.yml 的 frontend-quality 逐条对应，避免本地能过、CI 红。
fe-static:
	node scripts/check_i18n_keys.mjs
	node scripts/check_i18n_structure.mjs
	node scripts/check_vant_tags.mjs
	node scripts/check_icon_font.mjs --selftest
	node scripts/check_icon_font.mjs --dist=$(FE_PROG)/dist
	node scripts/check_route_reachability.mjs
	node scripts/check_failure_copy.mjs
	node scripts/check_sign_core_single_source.mjs
	node scripts/check_claim_honesty.mjs
	node scripts/check_first_screen_budget.mjs --dist=$(FE_PROG)/dist

# 后台静态门禁：与 ci.yml 里 frontend-mini-component 那三条 node 门禁逐条对应。
# 后台此前只有构建 + vitest 把关，这三条源码级约定从来没在本地跑过。
admin-static:
	node scripts/check_ep_tags.mjs
	node scripts/check_ep_icons.mjs
	node scripts/check_table_empty_state.mjs

# 体验站自检：跑的是体验站自己那份 fixture 与端点，前端/后端测试都覆盖不到它。
# 没有 dist 时页面类断言自动 skip，所以本机不构建也能跑。
verify-cross:
	node scripts/check_independent_verifier.mjs
	node scripts/check_go_verifier_parity.mjs

demo-selftest:
	node tools/demo-server.mjs --selftest

# 三条 E2E 旅程一键跑（L1 账号 / L2 投递 / L3 兑换）。
# -count=1 关闭 test cache：否则第二次跑会「命中缓存直接 PASS」，等于没跑。
# 日志由测试自身写到仓库根 tmp/e2e_l{1,2,3}.log（路径由源码位置推导，与 cwd 无关）；
# 这里只负责先建目录，避免日志写入因目录缺失失败。
# 退出码不吞：go test 非 0 即让 make 非 0，CI 据此判红。
e2e:
	@mkdir -p $(E2E_LOG_DIR)
	cd $(BACKEND_DIR) && $(GO) test -count=1 -v ./internal/e2e/...

go-quality:
	cd $(BACKEND_DIR) && $(GO) build ./...
	cd $(BACKEND_DIR) && $(GO) vet ./...
	cd $(BACKEND_DIR) && $(GO) test -count=1 -race -coverprofile=coverage.out -covermode=atomic ./...

test-go:
	cd $(BACKEND_DIR) && $(GO) test -count=1 -race -coverprofile=coverage.out -covermode=atomic ./...

test-fe:
	cd $(FE_PROG) && $(PNPM) install --prefer-offline && $(PNPM) exec vitest run --coverage
	cd $(FE_COMP) && $(PNPM) install --prefer-offline && $(PNPM) test

build-fe:
	cd $(FE_PROG) && $(PNPM) install --prefer-offline && $(PNPM) build
	cd $(FE_COMP) && $(PNPM) install --prefer-offline && $(PNPM) build

# 文档真实性门禁：撕掉"声称已完成但证据不可核"的空间。
# 注意：本 target 暂未并入 `make ci`——因为仓库目前仍存在历史断层遗留的不可验证引用
# （历史对象已损毁，不可恢复），一并入 ci 会立刻变红。
# 正确顺序是：先完成 C-01 文档清理 → 再把本 target 并入 ci 作为硬门禁。
# 在此之前，本 target 已可在本地强制执行，用于验收清理进度。
docs-integrity:
	$(PYTHON) scripts/check_git_refs.py --self-test
	$(PYTHON) scripts/check_git_refs.py --strict
