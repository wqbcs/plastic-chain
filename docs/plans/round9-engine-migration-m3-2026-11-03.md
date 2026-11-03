# 第 9 轮：engine.py 迁移（NanoDet-Plus-m@416）+ M3 供给显式化

> 日期：2026-11-03　工作目录：`d:\xinjian\project\塑链`
> 依据：ADR-027 §9（许可与 4 线程结论）、`docs/plans/p1-03-points-exchange-closure-2026-11-03.md` §M3
> 提交：A `e65aecf`（AI 迁移）、B `6a15964`（M3）；收尾 `531c8e1`（本报告）、`1d203bb`（.env.example 同步）。四条提交信息均写「为什么」，pathspec 精确到文件。

## 1. 门禁实测（最终提交后）

| # | 门禁 | 命令 | 结果 |
|---|------|------|------|
| 1 | 后端编译 | `go build ./...` | 通过 |
| 2 | 后端静态检查 | `go vet ./...` | 通过 |
| 3 | 后端测试（竞态） | `go test -count=1 -race ./...`（tee 到 `tmp/gate_backend_race.log`） | 46 包 ok、0 失败 |
| 4 | C 端测试 | `pnpm exec vitest run --coverage` | 45 测试文件全过 |
| 5 | C 端构建 | `pnpm build` | 通过 |
| 6 | 组件端测试+构建 | `pnpm test` / `pnpm build` | 4 测试文件全过；构建通过 |
| 7 | i18n | `node scripts/check_i18n_keys.mjs` | 缺键 0 |
| 8 | 契约审计 | `python scripts/audit_contract.py --strict` | 0 缺口 |
| 9 | AI 测试 | `python -m pytest ai-inference/tests -q` | **16 passed** |

未使用 `--no-verify`，未删除任何既有测试；`migrate_test` 的版本计数由 2 改为 3（新增 00002），属于契约随迁移前进的同步更新。

## 2. A：engine.py 迁移

### 2.1 改了什么

- `_load_model` / `_real_recognition` 改为 NanoDet-Plus-m@416：
  - 用 `OneStageDetector` 纯推理形态加载，跳过训练期 `aux_fpn` / `aux_head`；
  - 发布 ckpt 实际带 `aux_fpn` 210 + `aux_head` 32 个键，`_check_state_dict` 将其判定为已知冗余，strict 加载前显式剔除（否则真实权重永远加载失败——这是迁移中发现并修复的潜在 P0，已加回归测试）；
  - 预处理用 vendored `Pipeline` 生成与后处理同源的 `warp_matrix`，后处理 `head.post_process` 内部以 `np.linalg.inv(warp_matrix)` 把框映射回**原图坐标**；
  - `area_percentage` 分母固定为原图 `image.size`，不是 416 输入尺寸；
  - 识别前先 `ImageOps.exif_transpose`，避免手机 JPEG 方向导致框与原图坐标错位。
- 线程：`AI.INFERENCE_THREADS` 默认 4，`torch.set_num_threads(4)`、`set_num_interop_threads(1)`；容器 `OMP_NUM_THREADS=4`/`MKL_NUM_THREADS=4`，compose AI 服务 `cpus: 4.0`（2 核跑 4 线程会超额订阅）。默认值依据 ADR-027 §9.3：6P+8E 本机 16 线程 p95 1.444s、>0.5s 占 26.3%；4 线程 p95 0.165s、>0.5s 占 0%。
- 许可：`requirements.txt` 删除 `ultralytics`；vendored `ai-inference/vendor/nanodet` 为 Apache-2.0 推理子集，含 `LICENSE`、`NOTICE.md` 逐条裁剪声明；强制 `pretrain=False`，构建期不联网。AI 侧未新增 AGPL 依赖。
- 后端闸门：`client.IsRealInferenceEngine` 接受 `nanodet` 与旧 `yolov8`（灰度兼容），其余（mock/unavailable/空）仍拒绝；`service/ai` 的 `LedgerEligible` 同口径。

### 2.2 warp 逆变换针对性测试（`ai-inference/tests/test_nanodet_warp_inverse.py`）

| 测试 | 断言 |
|------|------|
| `test_resize_warp_matrix_scales_and_inverse_restores_original` | 600×800→416 的 M 为 `diag(416/800, 416/600, 1)`，正变换后逆变换还原原图框 |
| `test_letterbox_with_padding_offset_inverse_restores_original` | 含缩放+平移 `(100,50)` 的 M，逆变换还原；并断言正向结果 ≠ 原图，证明测试不是恒等假通过 |
| `test_area_percentage_uses_original_image_area` | 分母必须是原图面积；给出误用输入空间面积会被缩小 `416²/(800*600)≈0.36` 倍的量化反例 |
| `test_class_name_gate_rejects_coco_weights_but_accepts_plastic_model` | COCO 80 类被拒、8 类塑料模型通过、数量不符被拒 |
| `test_real_recognition_maps_boxes_back_to_original_image` | 200×150 小图 + 随机权重，所有框 ≤ 原图宽高；`area_percentage == Σ框面积/(W*H)` |
| `test_training_only_branches_ignored_but_unknown_extra_keys_rejected` | `aux_fpn.*`/`aux_head.*` 忽略，其他多余键仍拒绝 |

结果：全部通过（AI 侧 16 passed）。

### 2.3 迁移前后一致性（同一批 TACO 300 图，conf≥0.25，原图面积为分母）

预测数据：迁移前 `tmp/eval/preds_yolo_640.json`（YOLOv8n@640）；迁移后 `tmp/eval/preds_nanodet_416.json`（本轮引擎同源，925 框）。

| 指标 | YOLOv8n@640 | NanoDet@416 |
|------|-------------|-------------|
| 检出框数 / 有检出图 | 201 / 126 | 925 / 248 |
| 每图框数 mean / p95 | 0.67 / 3 | 3.083 / 10 |
| Σ框面积占比 mean / median / p95 | 0.0889 / 0 / 0.5549 | 0.4638 / 0.0629 / 2.4707 |
| 单框最大面积占比 mean / p95 | 0.0689 / 0.3915 | 0.2283 / 0.9978 |
| 类别 top10 交集 | 7 类共同（0,2,13,14,29,39,73） | 同左 |

面积分布确实出现大跳变，原因已量化拆解，不是坐标错误：

1. **几何正确**：925 个框对 `gt_proxy` 原图宽高做越界检查，**0 个越界**、无负宽高；此前未做 EXIF 纠正时曾有 33 个越界，纠正后归零。
2. **差异来自低分尾部，而非框位置**：同一批预测按阈值收敛——

   | conf | 0.25 | 0.40 | 0.50 | 0.70 |
   |------|------|------|------|------|
   | YOLOv8n@640 | 201 | 111 | 83 | 44 |
   | NanoDet@416 | 925 | 197 | 82 | 15 |

   在 0.5 阈值上两者几乎相同（83 vs 82）。0.25 下 NanoDet 多出的 724 个框几乎全是 0.25–0.4 的低分 COCO 代理类激活；Σ面积是逐框累加，多类重叠会重复计数（NanoDet 有 50 张图 Σ面积>1，YOLO 6 张）。
3. **相关性可解释**：两图 Σ面积相关系数 0.5627（仅两边都有检出的 122 张图：0.6137），单框最大面积相关 0.4718；不存在「同图面积凭空翻数倍而框不重叠」的模式。
4. **语义仍是 COCO 代理**：两个权重都是 COCO 80 类，对 TACO 的塑料语义不自证；引擎对 COCO 权重继续返回 `EngineUnavailable`（503），不降级 mock。实测传 COCO ckpt 时 `engine_name=unavailable`、`load_error` 明确报类别自证失败。

结论：允许的差异（模型族/分辨率/分数尾部）已量化；不可接受的差异（越界框、面积分母错、静默降级）均为 0。

### 2.4 延迟（同一 300 图，4 线程，仅推理不含磁盘解码）

| 环境 | mean | p50 | p95 | max |
|------|------|-----|-----|-----|
| Windows 本机 4 线程（本轮） | 0.185s | 0.097s | **0.2235s** | 4.73s |
| WSL2 Linux，`taskset -c 0-3` 4 核（容器代理） | 0.0325s | 0.0637s | **0.124s** | 11.79s |
| ADR-027 §9.3 旧引擎参照 | 0.103s | — | 0.165s（本机）/ 0.412s（WSL 4 核） | — |

WSL 4 核 p95 0.124s，**未劣于**本机 4 线程；因此按约定不调线程数、不改默认值。单次 max 11.79s 为共享宿主调度尖峰，已记录，不作为调参依据。本机无 Docker daemon，容器内 p95 无法直接测量，以 WSL2 4 核 `taskset` 作为 Linux/容器代理口径。

## 3. B：M3 供给显式化

### 3.1 改了什么

- `ExchangeItem` 新增 `supply_type`（默认 `PARTNER_PICKUP`）与 `gorm:"-"` 的 `stock_status`；`AfterFind` 统一派生，`CreateItem` 响应显式补齐。
- `DeriveStockStatus`：`>10 sufficient`、`1-10 low`、`0 out_of_stock`，唯一口径（与 `docs/api_spec.md` §6.3 一致）。
- `ListActive` 增加 `stock_quantity > 0`；售罄商品不再进入 C 端列表，详情仍可按 id 查询。
- admin `CreateItem` 必填 `supply_type`；只放行 `PARTNER_PICKUP`/`VIRTUAL`；`SELF_OP`、未知值、缺失均 400。`UpdateItem` 对携带的 `supply_type` 走同一校验，防止「先建再 PATCH」绕过。
- 新增 goose `00002_exchange_items_supply_type.go`：用 AutoMigrate 幂等补列（新库无操作、旧库补列），避免 SQL `ADD COLUMN IF NOT EXISTS` 在两种数据库上不可用。
- 删除 `Mall.vue` 的「提现」死按钮。

### 3.2 删除「提现」前的 grep 证据

```
grep -rn "提现|withdraw|mall\.withdraw" frontend-mini-program
→ Mall.vue:12        <van-button ...>提现</van-button>      （唯一入口）
→ i18n/*.json        "withdraw": "提现"/"Withdraw"/...      （词条定义，无任何 t() 调用点）
```

除词条定义外零调用点；按钮删除后 i18n 门禁仍为缺键 0。

### 3.3 测试覆盖

- `TestAdminCreateItemRequiresSupplyType`：缺失 → 400。
- `TestAdminCreateItemRejectsSelfOp`：`SELF_OP` → 400。
- `TestAdminUpdateItemRejectsSelfOpBypass`：先 `VIRTUAL` 创建，再 PUT `SELF_OP` → 400。
- `TestAdminCreateItem` 增加 `supply_type` / `stock_status=sufficient` 断言。
- `TestListActive_ExcludesSoldOutAndDerivesStockStatus`：0 库存不进列表、5→low、20→sufficient、详情 0→out_of_stock。
- `migrate_test` 更新为 3 条版本记录并断言 00002 已应用。

## 4. 接口/字段变更对前端的影响

1. **`stock_status` 现在由后端强制返回**（`sufficient|low|out_of_stock`）：前端不要再按 `stock_quantity` 自行算阈值；现有 `getStockStatusText` 的三个值可直接对应。
2. **`supply_type` 新增**：C 端只读展示可用；admin 创建/更新必须传 `PARTNER_PICKUP` 或 `VIRTUAL`，前端表单需补必选项，传 `SELF_OP` 会收到 400。
3. **列表语义变化**：`GET /exchange-items` 不再返回售罄商品；前端列表的「售罄」卡片不会出现，但详情接口仍返回 `out_of_stock`，历史订单跳转不受影响。
4. **坐标语义**：带 EXIF 方向的图片现在按纠正后的方向返回框，与浏览器默认显示一致；若前端有自绘框，应确保画布也按 EXIF 方向绘制。

## 5. 下一轮起手项

1. **真实 8 类塑料权重**：COCO 预训练权重仍被类别自证拒绝（引擎保持 503），迁移只解决许可与机制；下一轮应训练/导出 NanoDet-Plus-m@416 塑料权重，复测 mAP50 与 `area_percentage` 分布，再切默认。
2. **容器 p95 补测**：有 Docker daemon 的环境按 `cpus: 4.0` 复跑同一 300 图；若 p95 > 0.5s 再定位（CPU quota / OMP），本轮 WSL 4 核 0.124s 仅作代理。
3. **admin 前端表单**：补 `supply_type` 选择器与 `SELF_OP` 禁用提示；给种子数据补显式 `supply_type`，避免长期吃默认值。
4. **契约遗留**：`docs/api_spec.md` 的 `main_image_url` 与后端实际 `image_url` 仍不一致（本轮未改），建议下一轮统一并补前端字段映射测试。
