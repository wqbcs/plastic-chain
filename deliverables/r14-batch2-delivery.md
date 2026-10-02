# R14 批次 2 交付总结

**日期**: 2026-08-10
**标签**: `r14-batch2` @ `fb98619`
**门禁状态**: ✅ 全绿（后端 build/vet/test + 前端 200/200 测试）

---

## TL;DR

完成 R14 P0 批次 2 三项任务：UX-8 回收预估完善、OP-5 审计日志 DB 持久化、OP-6 幂等响应快照持久化。

---

## 交付概览

| 需求 | 状态 | 关键变更 |
|------|------|---------|
| **UX-8** 回收预估完善 | ✅ | PreviewOrder 接口新增 factor_version + formula_text 字段 |
| **OP-5** 审计日志 DB | ✅ | TraceID 中间件 + AuditLogDB 中间件（DB 持久化 + PII 脱敏）+ /admin/audit-logs 接口 |
| **OP-6** 幂等响应快照 | ✅ | IdempotencyDB 中间件（DB 存储 + 重复请求返回首次响应体） |

---

## 文件清单

### 新增文件
- `backend/internal/model/audit_log.go` — 审计日志数据模型
- `backend/internal/model/idempotency_record.go` — 幂等记录数据模型
- `backend/internal/repository/audit_log_repository.go` — 审计日志仓储（Create + ListByFilter）
- `backend/internal/repository/idempotency_record_repository.go` — 幂等记录仓储（Create + GetByKey + DeleteExpired）
- `backend/internal/middleware/traceid.go` — TraceID 注入中间件
- `backend/internal/middleware/audit_db.go` — 审计日志 DB 持久化中间件 + 查询接口
- `backend/internal/middleware/idempotency_db.go` — 幂等响应快照中间件

### 修改文件
- `backend/internal/service/recycling_service.go` — PreviewOrder 返回 factor_version 和 formula_text
- `backend/internal/handler/recycling_handler.go` — 透传新字段到响应体
- `backend/internal/app/app.go` — 注册新中间件和审计日志查询接口
- `frontend-mini-program/src/pages/AICapture.vue` — 展示排放因子版本和方法学说明
- `backend/cmd/server/main.go` — AutoMigrate 新增两张表

---

## 关键实现细节

### UX-8 预估字段完善
- `recycling_service.go` 的 `PreviewOrder` 方法现在返回 8 个值（含 factor_version 和 formula_text）
- factor_version 从 CarbonCoefficient 的 StandardVersion 字段获取
- formula_text 格式：`1.5 kg × 2.35 kgCO₂e/kg = 3.53 kg CO₂e`
- 前端 AICapture.vue 新增两行展示

### OP-5 审计日志 DB 持久化
- 新增 `TraceID()` 中间件，为每个请求生成/复用唯一 trace ID
- `AuditLogDB()` 中间件在 admin 写入操作完成后异步写库（fire-and-forget）
- PII 自动脱敏：password/token/phone/address/student_* 字段被替换为 `***redacted***`
- 新增 `GET /admin/audit-logs` 查询接口，支持 actor_type/action/resource/time_range 筛选

### OP-6 幂等响应快照持久化
- `IdempotencyDB()` 中间件将响应体序列化存储到 DB
- 重复请求直接返回首次响应快照，不重新执行 handler
- TTL = 24 小时，response_snapshot 最大 4096 字节

---

## 用户下一步建议

1. **启动服务验证**：`cd backend && /d/bin/go run ./cmd/server/` 然后访问 `/admin/audit-logs`
2. **前端测试**：访问 AICapture 页面，确认预估卡片显示 factor_version 和 formula_text
3. **SP-6 待办**：赛事举证数据包一键导出，依赖 excelize 库，需单独规划
4. **TypeScript 迁移**：R13 T7 进行中，持续推进中

---

## Git 状态

- 分支：`master`
- 最新提交：`fb98619`
- 标签：`r14-batch2`
- 提交统计：12 文件变更，556 行新增，4 行删除
