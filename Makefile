# =============================================================================
# 塑链 (Plastic Chain) — 本地 / CI 统一命令入口
# 用法: make <target>
#   make ci          运行全部本地门禁 (Go 后端 + 双前端 测试 + 构建)
#   make go-quality  后端 build + vet + test(race+coverage)
#   make test-go     仅后端单测 (race + coverage)
#   make test-fe     双前端单测 (C 端带覆盖率门禁)
#   make build-fe    双前端构建
# 说明: 与 .github/workflows/ci.yml 中的命令保持一致, 避免本地/CI 漂移。
# =============================================================================

GO    ?= go
PNPM  ?= pnpm
BACKEND_DIR := backend
FE_PROG    := frontend-mini-program
FE_COMP    := frontend-mini-component

.PHONY: help ci go-quality test-go test-fe build-fe

help:
	@echo "Targets:"
	@echo "  make ci          全部本地门禁 (Go + 双前端)"
	@echo "  make go-quality  后端 build + vet + test(race+coverage)"
	@echo "  make test-go     仅后端单测 (race + coverage)"
	@echo "  make test-fe     双前端单测"
	@echo "  make build-fe    双前端构建"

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
