# R14 P0 需求细化文档

> 撰写人：Alice（产品经理）· 2026-08-10
> 关联上游：`docs/R14-improvement-roadmap.md` §1.5 端到端验证闸门
> 优先级依据：源 23/24/25 投诉数据 + 赛事评审规则（源 2/3/4/5）+ 业务依赖拓扑

---

## 总览

| ID | 需求名称 | 痛点来源 | 预估复杂度 | 关键依赖 |
|----|---------|---------|-----------|---------|
| **UX-8** | 回收预估与规则展示 | 源 23「箱体标回收却判不可回收」 | S（2–3 人日） | CO-5（方法学） |
| **FE-11** | 积分流水明细 | 源 25「积分说没就没」 | S–M（3–5 人日） | FE-15（后端接通） |
| **CO-5** | 碳普惠方法学披露 | 源 35「缺方法学=漂绿」 | S（2–3 人日） | 无（批次 1 先行） |
| **OP-6** | 幂等与防重复提交 | 弱网重试/连点 | S–M（3–4 人日） | 无 |
| **OP-5** | 错误处理完善 + 审计日志 | 源 5「数据真实性核查」 | M（4–6 人日） | OP-6（审计前置） |
| **SP-6** | 赛事举证数据包一键导出 | 源 5「无数据→直接低分」 | M（6–8 人日） | OP-8、CO-5、OP-5 |

**批次 1 执行顺序建议**：CO-5 → UX-8 + FE-11/FE-15 + OP-6 + OP-5 → SP-6

---

## UX-8 · 回收预估与规则展示

### 用户故事

作为准备投放的学生，我希望在点击"提交投放"之前就能看到预计积分、预计碳减排、计算方式，以及可能被拒的情形，以便我对结果有预期、不会事后感到被欺骗。

### 验收标准（Given/When/Then）

1. **Given** 用户在 AICapture 页面拍照识别完毕  
   **When** 系统返回材质类型和置信度  
   **Then** 页面在提交按钮上方渲染一张「预估卡片」，内容包括：
   - `estimated_points`：预估积分（正整数）
   - `estimated_carbon_kg`：预估碳减排（kg CO₂e，保留 2 位小数）
   - `factor_value`：所用排放因子数值
   - `factor_version`：因子版本（如 `v2.4.1`）
   - `formula_text`：人类可读的计算公式，如 `1.5 kg × 2.35 kgCO₂e/kg = 3.53 kgCO₂e`
   - `review_rule`：若重量 > 5kg，显示"本订单重量较大，预计需人工核验，2小时内完成"
   - `possible_reject_reasons[]`：结构化拒绝原因数组，如 `["材质不符合回收范围", "重量超过预估 ±30%", "AI置信度低于阈值"]`

2. **Given** 预估卡片已展示  
   **When** 用户点击"提交投放"  
   **Then** 后端创建订单，**不发分、不计碳**，订单状态为 `PENDING_DISPATCH`

3. **Given** 订单完成核验后  
   **When** 用户查看订单详情  
   **Then** 若 `实际积分 ≠ 预估积分`，订单详情页显式标注差异及原因（如"实际材质：PET → 预估材质：PP"）

4. **Given** 同一重量和材质  
   **When** 用户调用 `POST /recycling-orders/preview`  
   **Then** 预估结果与实发结果**必须走同一计算函数**（`carbon_service.Calculate()`），提供一致性单测

5. **Given** 预估接口被调用  
   **When** 系统执行  
   **Then** 不写库、不计入限流配额之外的额外成本（只读计算）

### 边界条件与异常流

- **AI 识别置信度 < 0.6**：预估卡片显示"AI识别不确定性较高，实际结果以人工核验为准"，`possible_reject_reasons` 加入"AI置信度不足"
- **材质未收录**：预估卡片显示"该材质暂无排放因子，将计入特殊处理类"
- **预估与实际差异 > 20%**：订单详情页自动高亮提醒
- **重复预览**：同一 session 内多次预览不累积请求计数

### 与现有功能的关联

| 现有功能 | 关联方式 |
|---------|---------|
| `POST /recycling-orders/submit` | 新增 `preview` 端点，复用 `recycling_service` 和 `carbon_service` |
| `carbon_service.Calculate()` | 预估与实发共用同一计算函数 |
| CO-5 方法学披露 | 预估卡片中 `factor_version` / `formula_text` 引用 CO-5 披露信息 |
| `POST /recycling-orders` | 预览端点不创建订单，仅返回计算结果 |

### 开源参考

1. **[gaiaaiagent/ghg-calculator](https://github.com/gaiaaiagent/ghg-calculator)**（3★） — 输出结构参考：每次计算返回 `factor + source database + per-gas breakdown`。本项目可借鉴其**披露结构**，不引入依赖。
2. **[Climatiq API](https://www.climatiq.io/docs/api-reference)** — `/estimate` 端点的契约设计参考，返回 `kg CO2e` 及 `factor` 明细。**仅参考，不引入。**
3. **Digital Product Passport「分层透明」范式**（源 35） — 信息架构参考：摘要先行 → 方法与出处 → 版本与日期 → 可下钻。直接套用到预估卡片设计。

---

## FE-11 · 积分流水明细

### 用户故事

作为用户，我希望看到每一笔积分和碳减排的来源、时间、关联订单和计算依据，以便我相信这个数字不是拍脑袋来的。

### 验收标准（Given/When/Then）

1. **Given** 用户已登录 C 端  
   **When** 调用 `GET /points/ledger?page=1&size=20&type=RECYCLE`  
   **Then** 返回格式：
   ```json
   {
     "code": 0,
     "data": {
       "items": [
         {
           "id": 1001,
           "amount": "+150",
           "amount_signed": 150,
           "balance_after": 150,
           "source_type": "RECYCLE",
           "ref_id": "ORD-20250810-001",
           "created_at": "2025-08-10T14:30:00+08:00",
           "description": "回收投放 · 订单 #ORD-20250810-001",
           "carbon_kg": 3.53,
           "factor_value": 2.35,
           "factor_version": "v2.4.1",
           "formula_text": "1.5 kg × 2.35 kgCO₂e/kg"
         }
       ],
       "total": 156,
       "page": 1,
       "size": 20
     }
   }
   ```
   - `amount` 带符号字符串（`+150` / `-30`）
   - `balance_after` 为操作后余额
   - 碳流水字段（`carbon_kg` / `factor_value` / `factor_version` / `formula_text`）仅 `source_type=RECYCLE` 时填充

2. **Given** `source_type` 字段  
   **When** 用户筛选  
   **Then** 支持以下类型：`RECYCLE`（投放）/ `VERIFY`（核验）/ `EXCHANGE`（兑换）/ `ADJUST`（管理员调整）/ `INVITE`（邀请）/ `CHALLENGE`（挑战）

3. **Given** 管理员调用 `AdjustPoints`  
   **When** 调整积分  
   **Then** 必须写入流水，且携带 `actor_id`（操作人）和 `reason`（原因）

4. **Given** 用户查看流水页  
   **When** 页顶展示"当前余额"  
   **Then** 余额 == 所有流水 `amount` 的代数和（含管理员调分场景），提供一致性自检测试

5. **Given** 分页请求  
   **When** 后端执行  
   **Then** 分页与求和在 Go 层完成，不使用窗口函数或数据库专有聚合

### 边界条件与异常流

- **余额为 0 且无流水**：正常返回空数组，不报错
- **管理员调分无原因**：拒绝请求，返回 `ErrInvalidParam`
- **ref_id 不存在的订单**：流水仍展示，ref_id 字段显示 `"N/A"`
- **时间范围查询**：支持 `from` / `to` 参数，后端在 Go 层计算（使用 `time.Time`，不使用 `DATEDIFF`）

### 与现有功能的关联

| 现有功能 | 关联方式 |
|---------|---------|
| `PointsTransactionRepository` | 已有仓储层，新增 `ListByUser` 分页查询方法 |
| `model.PointsTransaction` | 已有 model，字段已齐全（amount/balance_after/source_type/source_id/description） |
| FE-15 后端接通 | **合并交付**：FE-15 是 FE-11 的后端基础，两者在同���个 PR 中完成 |
| `AdjustPoints`（admin_handler） | 需确保此操作写入流水 |
| `recycling_service.VerifyOrder` | 核验成功后调用 `points_repo.AddEarn` 写入流水 |

### 开源参考

1. **[ghg-calculator](https://github.com/gaiaaiagent/ghg-calculator)**（3★） — **输出结构参考**：每次计算返回 `factor + source database + per-gas breakdown`。本项目借鉴其**披露结构**，不引入依赖。
2. **Stripe Ledger 范式**（业界通用） — 双 entries 记账法（debit/credit），每笔交易有唯一 idempotent key。本项目借鉴其**单条流水独立可追溯**的设计思想。
3. **DPP「分层透明」范式**（源 35） — 信息架构参考：摘要先行 → 细节可下钻。流水页每条记录可展开查看完整计算链。

---

## CO-5 · 碳普惠方法学披露页

### 用户故事

作为评委/学校/关心真实性的用户，我希望看到这些碳减排数字是怎么算出来的、系数来自哪里、边界是什么、有什么不确定性，以便判断这不是漂绿。

### 验收标准（Given/When/Then）

1. **Given** `carbon_coefficients` 表已扩展  
   **When** 查询  
   **Then** 新增字段：`source_name` / `source_url` / `version` / `valid_from` / `boundary`（如"仅计入材料替代减排，不含运输与分拣能耗"）/ `uncertainty_note`

2. **Given** 用户调用 `GET /carbon/methodology`  
   **When** 系统执行  
   **Then** 返回全部在用系数及其溯源信息与生效时间，格式：
   ```json
   {
     "methodology": "简化排放因子法",
     "disclaimer": "本平台采用简化排放因子法，非完整生命周期评价（LCA），所得数值不等同于 CCER 等可交易碳资产",
     "coefficients": [
       {
         "material_type": "PET",
         "factor_value": 2.35,
         "factor_unit": "kgCO₂e/kg",
         "source_name": "IPCC 2021",
         "source_url": "https://www.ipcc.ch/report/ar6/wg3/",
         "version": "v2.4.1",
         "valid_from": "2025-01-01",
         "boundary": "仅计入材料替代减排，不含运输与分拣能耗",
         "uncertainty_note": "±15%（基于行业平均值估算）"
       }
     ]
   }
   ```

3. **Given** 后台编辑系数  
   **When** 保存  
   **Then** `source_url` 与 `version` 为**必填项**，否则拒绝保存

4. **Given** 系数变更  
   **When** 新系数生效  
   **Then** 旧版本**不覆盖**，追加新版本记录（版本历史可查）

5. **Given** C 端用户访问  
   **When** 查看个人碳页 / 证书页 / UX-8 预估卡片  
   **Then** 均提供"查看方法学"入口，链接至 `GET /carbon/methodology`

6. **Given** 第三方验证  
   **When** 调用 `GET /open/carbon/public`  
   **Then** 返回内容与方法学页一致，公开可核验

### 边界条件与异常流

- **source_url 无法访问**：不阻断保存，但在后台列表中标注"链接未验证"
- **version 格式不合规**：前端/后端校验正则 `v\d+\.\d+\.\d+`，不符合则拒绝
- **boundary 为空**：使用默认值"未声明边界"
- **有效日期已过期**（`valid_from` > 当前日期）：在列表中标注"尚未生效"

### 与现有功能的关联

| 现有功能 | 关联方式 |
|---------|---------|
| `carbon_service.List()` | 现有接口返回缺少 `source_name`/`version` 等字段，需扩展 |
| `model.CarbonCoefficient` | 需新增 6 个字段 |
| UX-8 预估卡片 | 引用 `factor_version` / `formula_text` |
| SP-6 举证数据包 | 包含方法学说明章节（依赖 CO-5） |
| CO-6 等价物换算 | 引用 CO-5 的方法学框架 |

### 开源参考

1. **[ghg-protocol-toolkit](https://github.com/virbahu/ghg-protocol-toolkit)**（0★） — **不确定性声明字段设计**参考：`uncertainty_range` / `confidence_interval`。本项目借鉴其**字段命名和结构**，不引入依赖。
2. **[Climatiq API](https://www.climatiq.io/docs/api-reference)** — `/data/v1/search` 端点的因子检索契约参考，返回 `factor` + `gas` 明细。**仅参考，不引入。**
3. **GHG Protocol「活动数据 × 排放因子」范式**（源 10/11） — 核心计算逻辑参考：`activity_data × emission_factor = emissions`，每次计算须能回答"用了哪个因子、来自哪个数据库、什么版本、覆盖哪些气体"。本项目**完全复用此范式**。

---

## OP-6 · 幂等与防重复提交

### 用户故事

作为系统维护者，我希望同一次投放提交或核验在网络重试、用户连点的情况下只生效一次，以便积分不会被重复发放。

### 验收标准（Given/When/Then）

1. **Given** 客户端发送 `POST /recycling-orders/submit`  
   **When** 请求头携带 `Idempotency-Key: <uuid>`  
   **Then** 后端检查 `idempotency_records` 表中是否存在该 key + endpoint + user_id 组合，若存在则**直接返回首次响应体**，不重复执行副作用

2. **Given** 同一 `Idempotency-Key` 被重复使用  
   **When** 第二次请求到达  
   **Then** 返回与第一次**完全相同**的 HTTP 状态码和响应体（含 `order_id` / `verification_code` / `carbon_score`）

3. **Given** 请求**未携带** `Idempotency-Key`  
   **When** 后端处理  
   **Then** 保持原有行为，不报错，不阻塞

4. **Given** 幂等记录已生成  
   **When** 后端执行副作用（写库、发分）  
   **Then** 同一 key 的重复请求**不重复执行**写库和发分��作

5. **Given** 幂等记录过期（超过 `TTL=24h`）  
   **When** 清理任务执行  
   **Then** 使用标准库 `time.Ticker` 定时清理，**不引入 cron 依赖**

6. **Given** 四个受保护端点  
   **When** 请求到达  
   **Then** 对以下端点均生效：
   - `POST /recycling-orders/submit`
   - `POST /m/verify-delivery`
   - `POST /exchange-orders/create`
   - `POST /certificates/issue`

### 数据库设计

```sql
CREATE TABLE idempotency_records (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    key         VARCHAR(128) NOT NULL UNIQUE,
    endpoint    VARCHAR(255) NOT NULL,
    user_id     BIGINT NOT NULL,
    response_snapshot TEXT NOT NULL,  -- JSON 字符串
    status_code INT NOT NULL,
    created_at  DATETIME NOT NULL,
    INDEX idx_key (key),
    INDEX idx_user_endpoint (user_id, endpoint, created_at)
);
```

### 边界条件与异常流

- **key 重复但 endpoint 不同**：视为不同请求，允许
- **key 重复但 user_id 不同**：视为不同请求（防跨用户冒用），允许
- **首次请求未返回**（网络超时）：客户端重试时 key 已入库，直接返回首次结果
- **并发同 key 请求**：数据库唯一索引保证只有一条记录，后续请求走缓存/结果复用路径
- **response_snapshot 过大**：截断至 4KB（足够容纳本次所有端点的响应体）

### 与现有功能的关联

| 现有功能 | 关联方式 |
|---------|---------|
| `recycling_handler.SubmitOrder` | 增加幂等中间件拦截 |
| `recycling_handler.VerifyOrder` | 增加幂等中间件拦截 |
| OP-9 离线队列 | OP-9 依赖 OP-6，离线重放时携带原始 `Idempotency-Key` |
| 契约 CI（§5.5） | 新增断言：幂等端点被正确拦截 |

### 开源参考

1. **Stripe Idempotency-Key 范式**（业界标准） — 自研约 100 行中间件即可实现。核心思路：key + endpoint + user_id 作为复合唯一键，响应体序列化存储。
2. **[golang-migrate/migrate](https://github.com/golang-migrate/migrate)**（18.8k★） — 数据库迁移工具，本项目**仅参考其迁移文件命名规范**（`YYYYMMDDHHMMSS_description.up.sql`），不引入依赖。
3. **Go 标准库 `time.Ticker`** — 幂等记录清理任务直接使用标准库，零新增依赖。

---

## OP-5 · 统一错误码 + 用户友好提示 + 全局审计日志

### 用户故事

作为用户，我希望在遇到错误时看到清晰友好的提示，而不是冰冷的技术报错；作为运营/赛事组委，我希望所有管理端写操作都有留痕，以便发生争议时可回溯。

### 验收标准（Given/When/Then）

#### 部分 A：统一错误码

1. **Given** 任意请求失败  
   **When** 后端返回错误  
   **Then** 响应格式统一为：
   ```json
   {
     "code": 4001,
     "message": "用户不存在",
     "data": null
   }
   ```
   禁止直接返回 `fmt.Sprintf("failed: %v", err)` 这类原始错误信息

2. **Given** 错误码 `4001–4999`  
   **When** 前端展示  
   **Then** 映射为用户友好文案（见下方错误码表）

3. **Given** 错误码 `5000–5999`  
   **When** 请求失败  
   **Then** 前端展示"系统繁忙，请稍后重试"，**不暴露内部错误细节**

#### 部分 B：全局审计日志

4. **Given** 管理端或非 GET 请求到达 `/api/v1/admin/**` 或 `/api/v1/m/**`  
   **When** 请求处理完成  
   **Then** 自动落库审计记录：
   ```sql
   CREATE TABLE audit_logs (
       id          BIGINT PRIMARY KEY AUTO_INCREMENT,
       actor_type  VARCHAR(32) NOT NULL,  -- 'admin' / 'm_admin' / 'system'
       actor_id    BIGINT NOT NULL,
       action      VARCHAR(128) NOT NULL, -- 'points_adjust' / 'order_reject' / 'coefficient_update'
       resource    VARCHAR(128) NOT NULL, -- 'points' / 'recycling_order' / 'carbon_coefficient'
       resource_id BIGINT NOT NULL,
       before      TEXT,                  -- JSON 字符串（变更前）
       after       TEXT,                  -- JSON 字符串（变更后）
       ip          VARCHAR(64),
       trace_id    VARCHAR(64),
       created_at  DATETIME NOT NULL
   );
   ```

5. **Given** 敏感字段（密码/token/手机号）需写入审计  
   **When** 中间件执行  
   **Then** 写入前**自动脱敏**，提供脱敏单测覆盖

6. **Given** 审计写入失败  
   **When** 主业务流程执行  
   **Then** **不阻断主流程**，但错误计数进入 `/metrics` 的 `plastic_chain_audit_write_failed_total`

7. **Given** 后台查看审计日志  
   **When** 管理员访问  
   **Then** 新增只读审计查询页，支持按 `actor` / `action` / `resource` / `time_range` 筛选 + 分页

8. **Given** 审计记录已写入  
   **When** 有人尝试删除或修改  
   **Then** **不允许**，审计记录仅追加，无删除/修改接口

#### 错误码表（新增部分）

| 错误码 | 含义 | 用户友好文案 |
|--------|------|------------|
| 4001 | 用户不存在 | "用户不存在，请先注册" |
| 4002 | 参数无效 | "输入信息有误，请检查后重试" |
| 4003 | 权限不足 | "您没有操作此功能的权限" |
| 4004 | 资源不存在 | "请求的资源不存在" |
| 4005 | 重复操作 | "请勿重复操作，请稍后重试" |
| 4006 | 验证码无效 | "验证码错误或已过期" |
| 4007 | 订单已核验 | "该订单已完成核验" |
| 4008 | 验证码已过期 | "验证码已过期，请重新获取" |
| 4009 | 幂等键已使用 | "该操作已处理，请勿重复提交" |
| 4010 | 拒绝原因未填写 | "审核拒绝原因不能为空" |
| 5001 | 内部错误 | "系统繁忙，请稍后重试" |

### 边界条件与异常流

- **审计日志表不存在**：中间件降级为"日志写入失败计入 metrics"，不阻断主流程
- **before/after JSON 序列化失败**：记录 `"error": "serialization_failed"` 占位
- **trace_id 缺失**：使用请求 UUID 作为 fallback
- **admin 修改自身操作记录**：明确拒绝，记录"试图篡改审计日志"高危事件

### 与现有功能的关联

| 现有功能 | 关联方式 |
|---------|---------|
| `errcode` 包 | 已有错误码定义，需扩展至 4000–5999 范围 |
| `logger.go` 中间件 | 可扩展为同时写入审计日志 |
| `AdminAuth` 中间件 | 提取 `actor_id` / `actor_type` 传入审计中间件 |
| OP-8 数据导出 | 审计日志纳入可导出范围 |
| SP-6 举证数据包 | 包含"审计日志条数"作为数据完整性声明的一部分 |

### 开源参考

1. **[gitee.com/fbwlan/go-admin 多租户版](https://gitee.com/fbwlan/go-admin)** — **借鉴设计**：中间件式访问日志 + Trace ID 注入。本项目只取"中间件式审计"和"GORM 钩子隔离"两个模式，不引入依赖。
2. **Gin `Context.Set` / `Get` 范式**（项目现有） — 在中间件中将 `trace_id` 写入 context，后续审计中间件读取，零新增依赖。
3. **Go 标准库 `encoding/json` + `strings.ReplaceAll`** — 审计日志脱敏实现，直接自研，约 50 行代码。

---

## SP-6 · 赛事举证数据包一键导出

### 用户故事

作为准备参加"挑战杯 / 中国国际大学生创新大赛"的项目负责人，我希望一键导出带时间范围的运营举证数据包（ZIP 证据包 + 可核验链接），以便直接作为评审材料证明本项目有试点、有数据、有用户、有量化贡献。

### 验收标准（Given/When/Then）

1. **Given** 管理员调用 `POST /admin/contest-packages`  
   **When** 传入 `from` / `to` / `organization_id`（可选）/ `template_id`  
   **Then** 异步生成任务，立即返回 `package_id` 和状态 `"GENERATING"`

2. **Given** 生成完成  
   **When** 管理员调用 `GET /admin/contest-packages/:id`  
   **Then** 返回 `status: "READY"` 和 `download_url`

3. **Given** 数据包已生成  
   **When** 管理员下载  
   **Then** ZIP 包内必须包含以下 5 部分：

   **① 运营概览视图（前端 `@media print` 导出 PDF）**
   - 注册数、活跃数、投放单量、总重量、总碳减排、覆盖回收点数、参与团队数、覆盖学校数
   - 时间序列图（注册数/投放量/碳减排 三线趋势）
   - 附生成时间和数据截止时间

   **② 明细 Excel（依赖 OP-8）**
   - 脱敏后的订单级数据（保留订单号、时间、材质、重量）
   - PII 默认脱敏到"学院 + 脱敏学号"粒度

   **③ 方法学说明**
   - 引用 CO-5 完整内容
   - 含"简化因子法、非 LCA"的显式声明

   **④ 可核验清单**
   - 每份证书的 `cert_no` + 公开核验 URL（`/open/cert/verify/:cert_no`）
   - 评委可自行抽查

   **⑤ 数据完整性声明**
   - 生成时间、数据截止时间、覆盖天数
   - 审计日志条数（来自 OP-5）
   - 风险单占比（来自 SP-8，若已上线）
   - 全包文件的 SHA-256 摘要

4. **Given** 生成动作  
   **When** 执行  
   **Then** 写入 OP-5 审计日志，记录操作人、时间范围、输出文件数

5. **Given** 端到端集成测试  
   **When** 构造 3 个月模拟数据  
   **Then** 生成包 → 校验五部分齐全 → 验证 SHA-256 摘要可复现

### 边界条件与异常流

- **时间范围超过 12 个月**：拒绝，提示"单次导出最大支持 12 个月数据"
- **无符合条件的数据**：返回 `"data_empty": true`，不生成空包
- **SP-8 未上线**：风险单占比字段填 `"N/A（反作弊模块尚未部署）"`
- **CO-5 未上线**：方法学说明章节填 `"N/A（方法学披露模块尚未部署）"`
- **ZIP 流式写出内存峰值**：10 万行数据峰值内存 < 200MB，提供压测记录

### 与现有功能的关联

| 现有功能 | 关联方式 |
|---------|---------|
| OP-8 数据导出 | **硬前置**：SP-6 依赖 OP-8 的 excelize 导出能力 |
| CO-5 方法学披露 | **硬前置**：数据包③直接引用 CO-5 内容 |
| OP-5 审计日志 | **硬前置**：生成动作写入审计，完整性声明引用审计条数 |
| SP-8 反作弊评分 | 软依赖：风险单占比数据 |
| `open_handler.go`（`/open/cert/verify/:cert_no`） | 可核验清单直接引用此端点 |
| 后端聚合查询（`dashboard_service`） | 运营概览数据复用既有聚合逻辑 |

### 开源参考

1. **[Digital Product Passport「分层透明」范式](https://myproductpassport.eu/blog/building-consumer-trust-with-digital-product-passports)**（源 35） — 信息架构参考：明确 scope → 方法与出处 → 版本与日期 → 摘要先行、细节可下钻。直接套用到数据包内容组织。
2. **[qax-os/excelize](https://github.com/qax-os/excelize)**（20.8k★ BSD-3） — **已决策采纳**（详见 OP-8 卡），用于生成数据包中的明细 Excel 部分。
3. **[挑战杯评审规则](https://www.snm0516.aisee.tv/video/BV1dnwqznEqN/)**（源 5） — 数据包结构直接对标评审维度：创新意义 30 / 实践过程 25 / 社会价值 20 / 发展前景 15 / 团队协作 10，每个维度提供对应数据支撑。

---

## 优先级排序依据

| 需求 | 用户痛点强度 | 实现成本 | 对评审材料支撑度 | 综合优先级 |
|------|------------|---------|---------------|-----------|
| **CO-5** | ⭐⭐⭐⭐⭐（反漂绿底线） | S（2–3 人日） | ⭐⭐⭐⭐⭐（SP-6/UX-8/CO-6 共同前置） | **P0-1**（批次 1 先行） |
| **UX-8** | ⭐⭐⭐⭐⭐（行业头号信任杀手） | S（2–3 人日） | ⭐⭐⭐⭐（直接对抗源 23/25 投诉） | **P0-2** |
| **FE-11/FE-15** | ⭐⭐⭐⭐⭐（源 25 核心投诉） | S–M（3–5 人日） | ⭐⭐⭐⭐⭐（SP-6 最小可核验单元） | **P0-3** |
| **OP-6** | ⭐⭐⭐⭐（弱网重试刚需） | S–M（3–4 人日） | ⭐⭐⭐（防资损 + 反作弊前置） | **P0-4** |
| **OP-5** | ⭐⭐⭐⭐（赛事数据真实性） | M（4–6 人日） | ⭐⭐⭐⭐⭐（SP-6 完整性声明依赖） | **P0-5** |
| **SP-6** | ⭐⭐⭐⭐⭐（赛事得分杠杆） | M（6–8 人日） | ⭐⭐⭐⭐⭐（直接转化评审得分） | **P0-6**（批次 2） |

**执行建议**：
- 批次 1（信任地基）：CO-5 → UX-8 + FE-11/FE-15 + OP-6 + OP-5
- 批次 2（赛事举证）：SP-6（依赖批次 1 全部完成）

---

*本文档严格遵循 R14 §1.5 端到端验证闸门要求，每条需求的验收标准均包含"后端 handler 注册 + 前端调用方 + 契约对齐 + 贯通验证"四要素。未提供贯通验证证据的需求，台账不得标记「已交付」。*
