# AI 识别能力诚实化审计（2026-10-02）

审计对象：`ai-inference/`（Python 推理服务）+ `backend/internal/client/ai_client.go`
+ `backend/internal/service/ai/`（Go 门面层）

审计方法：源码实测 + AST 静态断言 + **变异测试**（8 个变异体，全部被杀）。
本文件所有结论均带 `文件:行` 或可复现命令，不使用推断。

---

## 一、结论摘要

| 编号 | 缺陷 | 严重度 | 性质 | 状态 |
|---|---|---|---|---|
| A-01 | 三个 FastAPI router 被 import 但从未 `include_router`，`/api/v1/inference/recognize` 恒 404 | P0 | 能力不存在但代码存在 | 已修 |
| A-02 | `AppConfig` 无 `logging` 字段，`startup` 调 `config.logging.get` → AttributeError 启动即崩 | P0 | 启动失败 | 已修 |
| A-03 | `_mock_recognition` 用 `random.choice` 选材质、`random.uniform(0.7,0.99)` 编造置信度 | P0 | 事实性虚假陈述 | 已修 |
| A-04 | 模型加载失败静默 fallback 到 mock，响应不带任何来源标记 | P0 | 伪造与真实同形 | 已修 |
| A-05 | `/health` 无条件返回 `healthy`，与模型是否加载无关 | P0 | 探针撒谎 | 已修 |
| A-06 | `/api/v1/train/evaluate` 返回写死的 precision=0.92 / recall=0.89 / mAP_50=0.95 | P0 | 编造模型指标 | 已修（改为 501） |
| A-07 | `PLASTIC_MATERIAL_MAP` 无条件套用：COCO 预训练权重会把 person/bicycle 标成 PET/HDPE | P0 | 错误标注 | 已修（加载时校验类别名） |
| A-08 | 每个请求 `new PlasticRecognitionEngine()`，重复加载权重 | P1 | 性能 | 已修（进程内单例） |
| A-09 | `/carbon-score` 传 `str` 调 `.value` → AttributeError | P1 | 崩溃 | 已修 |
| A-10 | Go 侧 `service/ai` 纯模拟：置信度 = `0.85 + 0.1*(tenantID%10)/10`，与输入无关 | P0 | 编造 | 已修（改为门面层 + fail-closed） |
| A-11 | Go 侧 `PreprocessImage` 返回写死 `mock_preprocessed_image_data` | P0 | 占位数据入证据链 | 已修（返回错误） |
| A-12 | Go 侧 `ai_client` 不读 `engine`，mock 结果与真实结果完全同形 | P0 | 无法 fail-closed | 已修（溯源闸门） |
| A-13 | 权重文件不存在，但对外宣称「AI 识别确权」 | P0 | 事实缺口 | **开放**（具名限期豁免 AI-GAP-01） |

---

## 二、逐条证据

### A-01 路由从未注册（最严重）

```
$ grep -n "include_router" ai-inference/app/main.py
（无输出，exit 1）
```
`main.py` 第 32–34 行 import 了 `inference_router` / `train_router` / `health_router`，
但全文没有任何 `app.include_router(...)`。因此服务只暴露 `/` 与 `/health`，
后端 `internal/client/ai_client.go:88` 请求的 `/api/v1/inference/recognize` 恒返回 404，
AI 识别功能对外 **100% 不可用且是静默的**（用户侧只看到通用错误）。

**修复**：`app/main.py` 注册全部三个 router，并新增断言
`test_routers_must_be_registered_RED`（AST 比对「导入的 router 名」与「实际 include 的 router 名」）。

### A-03 / A-04 编造与静默降级

修复前 `app/engine.py`：
```python
def _mock_recognition(self, image, hint=None):
    import random
    material_type = random.choice(material_types)
    confidence = round(random.uniform(0.7, 0.99), 4)
```
用户看到的「AI 置信度 87%」是随机数，且会经碳减排系数换算进入积分体系。

**修复**：
- 删除 `random`；
- `_mock_recognition` 只在 `allow_mock=True` 时可达，且固定返回 `OTHER / 0.0 / 0.0`；
- 真实模型缺失且未开 mock 时抛 `EngineUnavailable`，路由层转 **HTTP 503 + `error_code=5031`**；
- 响应强制携带 `engine`（`yolov8` / `mock` / `unavailable`）与 `model_version`。

### A-06 编造的模型指标

修复前 `app/endpoints/train.py:85`：
```python
return success_response(data={"precision": 0.92, "recall": 0.89, "mAP_50": 0.95, ...})
```
这些数字与任何一次评测运行无关。**修复**：全部训练类接口返回 **HTTP 501 + `code=5100`**
并说明缺什么，保留路径与签名以便将来真实现。

### A-07 类别映射错误（新增发现）

`PLASTIC_MATERIAL_MAP = {0:"PET", 1:"HDPE", ...}` 只在权重确为「8 类塑料」模型时成立。
若加载 COCO 预训练 `yolov8n`，类别 0..7 是 `person/bicycle/car/...`，
套用后会把「照片里有人」标注为 PET 并给出高置信度 —— 这不是能力不足，是**错误标注**。

**修复**：`PlasticRecognitionEngine._validate_class_names()` 在加载后校验
`model.names` 是否覆盖 `EXPECTED_CLASS_NAMES`；不一致即置为不可用并记录原因。

### A-10 / A-11 Go 侧模拟器

`internal/service/ai/service.go` 修复前：
```go
Confidence: 0.85 + 0.1*float64(tenantID%10)/10.0, // simulate varying confidence
...
func (s *service) PreprocessImage(...) { return []byte("mock_preprocessed_image_data"), nil }
```
该包**零引用**（`grep -rn "service/ai" --include=*.go` 除自身外无命中），
但一旦被接线就会把编造结果写入批次证据链。

**修复**：改为门面层——
- 真实能力由 `Recognizer` 接口注入，未注入 → `ErrNoRecognizer`（fail-closed）；
- `ModelVersion` 为空 → `ErrNoModelVersion`；
- 置信度越界（<0 或 >1）→ 拒绝；
- `EngineStatus()` 如实报告能力状态；
- `LedgerEligible(r)` 是「能否计入碳账/积分」的唯一权威判定：
  `Engine == yolov8 && ModelVersion != "" && Confidence >= threshold`。

### A-12 Go 侧溯源闸门

`internal/client/ai_client.go` 新增 `RecognizeDetailed()`：
上游未声明 `engine` → `ErrNoProvenance`；`engine != "yolov8"` → `ErrNotRealInference`。
原 `Recognize()` 改为委托给它，因此**现有调用方（`recycling_service`）自动获得 fail-closed 保护**，
无需改动调用点。

---

## 三、验证证据

### 3.1 Python 断言

```
$ python ai-inference/tests/test_ai_honesty_red.py
Ran 9 tests —— OK
```

### 3.2 变异测试（关键）

绿测不算数。注入 8 个变异体，要求全部被杀：

```
$ python ai-inference/tests/mutation_harness.py
[KILLED] M1-AI_ALLOW_MOCK 默认改为 true
[KILLED] M2-移除 allow_mock 早返回守卫
[KILLED] M3-不注册 inference 路由
[KILLED] M4-响应写死 engine=yolov8
[KILLED] M5-健康检查写死 healthy
[KILLED] M6-移除响应 model_version 字段
[KILLED] M7-恢复 random 编造置信度
[KILLED] M8-训练评估恢复硬编码指标
变异体总数：8，被杀死：8，存活：0
```

首轮 M3 / M4 **存活**，暴露两处假绿盲区，已补强断言后重跑全灭：
- M3：原用子串扫描 `include_router(xxx)`，注释掉该行后文本仍在 → 改为 AST 比对。
- M4：原只检查 `engine=` 是否为字面常量，`RecognitionEngine("yolov8")` 是 Call 故漏网
  → 改为「表达式必须引用 `engine` / `engine_name`」。

> 方法论沉淀：本轮**三次**踩到同一类错误——用「代理」代替「性质」做断言
> （子串扫描、浅层 AST 节点类型判断）。代理永远可以被等价改写绕过。
> 正确做法是直接断言性质本身（如「status 必须是条件表达式」「调用点必须被守卫支配」）。

---

## 四、开放缺口（具名、限期豁免）

`ai-inference/tests/capability_gaps.json`：

| 字段 | 值 |
|---|---|
| id | AI-GAP-01 |
| capability | plastic-material-classification |
| reason | 仓库内不存在针对 8 类塑料训练/微调的权重；COCO 预训练权重不可用于本任务（见 A-07） |
| owner | 算法负责人（待指派） |
| expires | 2026-12-31 |
| compensating_control | 503 + 溯源字段 + 启动告警 + `/ready` 如实 503 + 类别名校验 |
| exit_criteria | 提供可复现训练产物（权重 + 数据集指纹 + 评测报告），`/ready` 返回 200 |

**豁免机制说明**：门禁不是被 `continue-on-error` 关掉的。
`test_model_weights_must_exist_or_be_waived_RED` 要求：要么真实权重存在，
要么登记册里有一条含 `reason/owner/expires/compensating_control` 且**未过期**的条目。
到期后该用例自动重新判负 —— 不允许「永久豁免」。

---

## 五、对上层文档的影响

- 修复前，任何「AI 识别准确率」类对外表述均无可佐证依据。**在 AI-GAP-01 关闭前，
  对外材料不得出现 AI 识别精度/召回等数字**。
- `docs/forge/phase1-arch.md` §3.5 的 P0-5（静默 mock fallback）已闭环。
- 竞赛材料中的「AI 识别确权」表述需降级为「AI 识别（权重建设中）」或删除，
  直到 AI-GAP-01 的 exit_criteria 达成。
