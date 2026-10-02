# =============================================================================
# 塑链 (Plastic Chain) — 本地 / CI 统一命令入口
# 用法: make <target>
#   make ci          运行全部本地门禁 (Go 后端 + 双前端 测试 + 构建)
#   make go-quality  后端 build + vet + test(race+coverage)
#   make test-go     仅后端单测 (race + coverage)
#   make test-fe     双前端单测 (C 端带覆盖率门禁)
#   make build-fe    双前端构建
#   make docs-integrity  文档 Git 引用可验证性门禁（含扫描器自证）
# 说明: 与 .github/workflows/ci.yml 中的命令保持一致, 避免本地/CI 漂移。
# =============================================================================

GO    ?= go
PNPM  ?= pnpm
PYTHON ?= python
BACKEND_DIR := backend
FE_PROG    := frontend-mini-program
FE_COMP    := frontend-mini-component

.PHONY: help ci go-quality test-go test-fe build-fe docs-integrity

help:
	@echo "Targets:"
	@echo "  make ci          全部本地门禁 (Go + 双前端)"
	@echo "  make go-quality  后端 build + vet + test(race+coverage)"
	@echo "  make test-go     仅后端单测 (race + coverage)"
	@echo "  make test-fe     双前端单测"
	@echo "  make build-fe    双前端构建"
	@echo "  make docs-integrity  文档 Git 引用可验证性门禁（含扫描器自证）"

ci: go-quality test-fe build-fe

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
