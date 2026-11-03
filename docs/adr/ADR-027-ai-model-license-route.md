# ADR-027：AI 识别模型路线——许可证风险裁定与技术选型

- 状态：已裁定（2026-11-03）
- 背景：`ai-inference` 当前钉在 `ultralytics==8.1.0`（YOLOv8n），P1-05 要求先出路线 ADR 再动模型。

## 1. 核心事实（2026-11-03 核实，链接见 §6）

1. **Ultralytics 官方许可证页明示**：其 YOLO 全部训练代码与「由该代码产出的模型」默认 **AGPL-3.0**；
   即使**自训练、不用预训练权重**，也必须「整个项目以 AGPL-3.0 开源」或购买企业版许可证；
   **SaaS、API、云端使用被明确点名为需要企业版的情形**。
2. 本仓库**根目录没有任何 LICENSE 文件**（当前并非开源项目），且商业化路径在探索中
   （方案文档 §2.6）。AI 服务经 HTTP 被后端调用、面向用户——在 Ultralytics 的 maximalist
   口径下，**今天的部署形态已踩在 AGPL 传染边界上**；一旦走闭源商业化，即构成违约风险。
3. 「导出 ONNX 规避」**不成立**：官方口径把「由训练代码产出的模型」也纳入 AGPL，
   换推理运行时不改变权重本身的许可证状态（此点如需最终确认应问法务，但官方文本已足够保守）。
4. 进程隔离（FastAPI 独立服务）只能弱化「衍生作品」论证，不能消除官方明示的
   「用其代码/模型即触发」条款——**不作为豁免依据**。

## 2. 候选对比（许可证 / 维护状态 / 推理成本 / 部署复杂度）

| 候选 | 许可证 | 维护状态 | 对本项目适配性 |
|---|---|---|---|
| Ultralytics YOLOv8n（现状） | AGPL-3.0 / 企业版 | 活跃 | 生态最好；**许可证是当前最大风险** |
| Ultralytics YOLO26 系 | AGPL-3.0 / 企业版 | 活跃 | 同上，升级不解决根问题 |
| **RT-DETR / RF-DETR** | **Apache-2.0** | 活跃（Paddle / Roboflow，rfdetr 包与 Apache 权重均 Apache-2.0） | 精度对标 YOLO 系；`rfdetr` pip 包直接可用；TACO 原生 COCO 格式**免转换**（YOLO 系反而要转标注） |
| YOLOX | Apache-2.0 | **冻结**（v0.3.0 停在 2022-04，700+ 未结 issue，2026 技术栈安装恶劣） | 许可证好但维护风险大，不作为首选 |
| 自研微模型 | 自有 | — | 数据量不足，排除（v3 §2.2 已有结论：领域数据 >> 通用模型） |

## 3. 裁定

**换，且按「评估期双轨、定版后单轨」执行，不长期双轨。**

1. **短期（现在）**：保留 ultralytics 仅作开发基线不动（本次不碰模型），
   同时**立即在仓库根补一份许可证状态说明**（README 增补：AI 组件当前使用 AGPL-3.0
   依赖，闭源商用前必须完成 ADR-027 迁移）——把风险显性化，而不是假装不存在。
2. **目标栈**：**RT-DETR（rfdetr，Apache-2.0）**。理由：许可证干净 + 活跃维护 +
   TACO 是 COCO 格式天然适配（无需 YOLO 标注转换）+ CPU 可推理（项目无 GPU）。
3. **迁移面**（成本 M 级，非 L）：`app/engine.py` 的 `PlasticRecognitionEngine`
   已把模型细节封装在 `_load_model` / `_real_recognition` 两处，类别映射有
   `_validate_class_names` 自证——替换点为「模型加载 + 单张推理」两个函数，
   API 契约（DetectionResult / engine / model_version / EngineUnavailable 503）不动，
   诚实性红测全部复用。
4. **验收线**：同数据集（TACO val + 校园实拍小样）对比 mAP@0.5 与 CPU 单张延迟，
   不低于 YOLOv8n 基线即切换；不达标则退回评估企业版许可证成本，**不勉强换**。
5. **明确不做**：不买企业版（现阶段无收入支撑）；不升级 YOLOv8→YOLO26（AGPL 同源）；
   不用 ONNX 导出当许可证规避（§1.3）；不碰 YOLO-NAS 等许可证含混的次选。

## 4. 排期建议

- 下一棒次：README 许可证状态说明 + rfdetr 环境评估 + TACO 基准脚本（复用 mutation 台思路）。
- 再下一棒：双轨基准对比 → 达标切换 / 不达标留档决策。

## 5. 后果

- AI 服务在迁移完成前维持「无权重→诚实 503」状态（P0-05 已立），不新部署到公开环境。
- 若最终留 ultralytics 走企业版，本 ADR 增补许可证采购记录与成本。

## 6. 来源（2026-11-03 访问）

- Ultralytics 官方许可证页（AGPL 覆盖训练代码与产出模型；自训练也算；SaaS/API 需企业版）：
  https://www.ultralytics.com/license 、 https://www.ultralytics.com/zh/license
- YOLOX 维护状态（v0.3.0 冻结于 2022-04、安装恶劣）： https://www.libreyolo.com/es/articles/best-ultralytics-alternatives
- RT-DETR/RF-DETR Apache-2.0： https://pypi.org/project/rfdetr/1.6.4/ 、
  https://playground.roboflow.com/models/compare/rt-detr-vs-yolox
- YOLO 系 AGPL 与 Apache 系对比（模型分发口径）： https://arxiv.org/html/2511.02563

## 7. 评估记录（2026-11-03，rfdetr 实测）——目标栈修订

**实测环境**：隔离 venv（未污染主依赖；torch 2.15.0 / transformers 5.22.1 与主项目
torch 2.1.2 完全隔离）。

| 指标 | RFDETRBase | RFDETRNano | 项目要求 |
|---|---|---|---|
| 安装 | ✅ rfdetr 1.11.2，59 个依赖包 | 同左 | — |
| 依赖体积 | venv 1.1 GB；权重 355 MB | 同 venv；权重另下（较小） | 可接受 |
| **CPU 单张延迟（640×640）** | **16.6–41.6 s** | **3.4–54.2 s（不稳定）** | **<1.2 s（行为改变反馈阈值）** |
| 结论 | ❌ GPU 模型，CPU 不可用 | ❌ 最好情况仍超标约 3 倍且波动大 | — |

**结论修订**：RT-DETR 因 CPU 延迟出局（不是许可证问题，是部署形态问题——
它是为 GPU 吞吐设计的 transformer）。TACO 全量基准脚本已就位
（`ai-inference/benchmarks/taco_benchmark.py`，同图同口径，mAP/延迟/内存/体积四项），
供后续候选复用同一标尺。

**候选重排（CPU 友好 + 许可证干净）**：
1. **NanoDet / NanoDet-Plus（Apache-2.0，为 CPU/边缘设计）**——下一评估对象，
   用同一基准脚本过延迟关（<0.5s/张 才进入 mAP 关）。
2. PicoDet（PaddleDetection，Apache-2.0）——备选。
3. ultralytics + 企业版许可证——若 Apache 系延迟/精度双线不达标，走采购评估。

**未变**：许可证事实（§1）、迁移面（engine.py 两函数）、验收线（双指标达标才切换）。

## 8. 评估记录（2026-11-03，NanoDet-Plus / PicoDet 实测）——两个 Apache-2.0 候选均未过延迟关

**口径（两候选完全相同）**：TACO 301 张子集（1500 图按每 5 张取 1 的确定性抽样，占 20%），
输入统一 640×640，`conf=0.25`，前 3 张预热不计时，延迟为 CPU 单张墙钟（`tracemalloc` 关闭，
Python 侧峰值内存单独一轮测）；同一台机器、同一电源方案（高性能）、同一保活开关条件下
**先后**运行（不并行）。**未改阈值、未换图集、未裁掉慢样本**。

复现命令（隔离 venv，`TACO_BENCH_KEEPALIVE=1`）：

```
python ai-inference/benchmarks/taco_benchmark.py --engine nanodet-plus \
  --images tmp/taco/images --vendor-path tmp/nanodet-main \
  --weights tmp/nanodet-plus-m_416.ckpt --dump-preds tmp/preds_nanodet.json
python ai-inference/benchmarks/taco_benchmark.py --engine picodet-s \
  --images tmp/taco/images --vendor-path tmp/PaddleDetection-release-2.8 \
  --weights tmp/picodet_s_416.pdparams --dump-preds tmp/preds_picodet.json
python tmp/taco_map_eval.py tmp/preds_nanodet.json tmp/preds_picodet.json   # pycocotools AP@0.5
```

| 指标 | NanoDet-Plus-m | PicoDet-S（LCNet） | 门槛 |
|---|---|---|---|
| 权重体积 | 33.8 MB（.ckpt） | 4.6 MB（.pdparams） | — |
| 依赖体积（隔离 venv） | 814 MB（torch 系） | 747 MB（paddle 系） | — |
| 许可证 | Apache-2.0（仓库 LICENSE 实核） | Apache-2.0（同） | 必须非 AGPL |
| 权重加载完整性 | dropped=0 / missing=0 | 别名 16 键全部核验通过，unexpected=0 | 不得静默丢层 |
| **延迟 均值 / p95（298 张）** | **1.101 s / 4.359 s** | **0.613 s / 0.808 s** | **均值<0.5 且 p95<0.5** |
| 延迟 中位 / 最小 / 最大 | 0.373 / 0.136 / 23.704 s | 0.575 / 0.452 / 1.379 s | — |
| 超 0.5 s 占比 | 106/298（35.6%） | 292/298（98.0%） | — |
| mAP@0.5（TACO 2 类代理） | **0.1302**（bottle 0.1623 / cup 0.0980） | **0.1001**（bottle 0.1310 / cup 0.0692） | 不低于 YOLOv8n 基线 |

**延迟关结论：两者均不过。** 但失败形态不同，必须分开记：

- **PicoDet 稳定超标**：98% 的单张 >0.5s，最大仅 1.379s，几乎无抖动 → 属模型/运行时固有成本
  （LCNet + 640 输入 8500 锚点），不是环境噪声，**该候选可判出局**。
- **NanoDet 稳态达标、尖峰超标**：中位 0.373s、最小 0.136s，但 36% 单张 >0.5s、最大 23.704s。
  抖动来源已实测定位为 Windows 混合架构调度惩罚（同一进程紧循环连发稳定 0.21–0.27s，
  空闲后下一次 forward 慢 10–500 倍），且本机同时跑着 IDE/Agent 进程（共租）。
  因此该数据**既不能判「达标」，也不能判「模型慢」**——需在 Linux 容器独占核复测。

**mAP 关**：按裁定流程「先过延迟关、再过 mAP 关」，两者都已停在延迟关，mAP 只作候选间相对
参考（NanoDet 优于 PicoDet），**不作为切换依据**；也不与 YOLOv8n 绝对比较（未在同一台机器
同口径跑 ultralytics 基线，不编造该数字）。

**因此不写迁移方案、不改 `engine.py`、主项目依赖零改动**（`ai-inference/requirements.txt`
未变；评估环境用完即删）。

> 更正（2026-11-03 晚）：本节对 NanoDet 尖峰的归因「Windows 混合架构调度惩罚」**已在 §9 被推翻**。
> 同机把 torch 线程从 16 降到 4，p95 由 1.444 s 降到 0.165 s；Linux 4 核反而比 Windows 4 线程更慢。
> 真因是**线程超额订阅**（16 线程 / 6P+8E 混合核），不是操作系统。

**样本量对置信度的影响**：301 图 / 133 标注（bottle 92、cup 41）只是 TACO 全量
（1500 图 / 4784 标注）的 20%，且「bottle/cup」是 COCO 80 类代理，不是本项目 8 类塑料语义。
→ mAP 仅可用于候选间相对比较，±0.05 量级的差异不足以定论，不能当作产品验收数字。

**下一候选可行性判断**：

1. **NanoDet-Plus-m @416（官方训练尺寸）——最可行**：计算量约 (416/640)²≈0.42，
   按中位外推 ~0.16s、按均值外推 ~0.46s；是官方训练分辨率，精度也更有保障。
   仍需同机复测 p95 与 mAP，且不得以「换分辨率」当作放宽门槛（须作为独立口径记录）。
2. **NanoDet-Plus-m-1.5x——不可行**：加宽只提精度不提速度，当前中位已贴近上限。
3. **PicoDet 变体（XS / ShuffleNet）——可行性低**：S 版稳定 0.575s，缩到 XS 约 0.4s 仍无余量；
   且 paddle 运行时（747MB）与现有 torch 栈并存，运维/镜像成本高于收益。
4. 若 @416 复测仍不过 → 回到 ultralytics 企业版采购评估（§3.5 路径），**不勉强换**。

**迁移工作量（仅当候选达标才执行，此处为估算，未落地）**：

- `engine.py::_load_model`（当前 168–195 行）：`YOLO(path)` → 配置包装 + `build_model` +
  ckpt 载入 + `eval()`，约 25–35 行；`_validate_class_names` 的类别自证改读 cfg 的
  `class_names`，判据（必须自证是塑料类别模型）不变。
- `engine.py::_real_recognition`（当前 276–325 行）：`self.model(image, ...)` → 手写前处理
  （PIL→BGR ndarray→resize（不保比例）→`(x/255-mean)/std`→CHW→batch）与 `head.post_process`，
  约 30–40 行。**后处理差异是主要风险**：YOLO 直接给原图坐标 xyxy，NanoDet 给「输入空间 +
  warp_matrix」，必须按 warp 逆变换回原图，否则 `area_percentage` 会算错。
- 契约不动：`DetectionResult` / `engine_name` / `model_version` / `EngineUnavailable 503` /
  诚实性红测全部复用。
- 依赖：`torch` 已在（ultralytics 的传递依赖），去掉 ultralytics 为净减；需把 `nanodet`
  源码 vendored 进仓库（Apache-2.0 允许）。

## 9. 收口（2026-11-03 晚）：@416 复测 + Linux 客体重测 + 双关判定 + 候选穷尽结论

### 9.1 口径（与 §8 一致，差异逐条声明）

- **图集**：TACO 1500 图按 id 升序 `[::5]` 确定性抽样 → 300 图（上轮记录为 301，脚本已随环境清理；
  重建后 **GT 完全一致：133 标注 / bottle 92 / cup 41**，图片 id 列表 sha256 前 16 位 `1c53c77b11c8fa3e`），
  前 3 张预热不计时 → 297 个计时样本。
- **代理类别**：TACO → COCO 语义（bottle = TACO cat 4/5/6；cup = 20/21/22/23/24），COCOeval AP@0.5。
- **模型**：NanoDet-Plus-m 官方 ckpt `nanodet-plus-m_416_checkpoint.ckpt`（34 MB），官方训练尺寸 416×416，
  `conf=0.25`，权重加载 `shape_mismatch=0 / dropped=0 / missing=0`。
- **环境**：Windows 隔离 venv（torch 2.15.0+cpu / torchvision 0.29.2 / cv2 5.0.0）与 WSL2 Ubuntu venv
  **同版本**；主项目依赖零改动。**本机无 Docker**，Linux 侧用已装 WSL2 的 4 核 `taskset` 复测（未装任何虚拟化）。
- **未改阈值、未换图集、未裁慢样本、未换输入尺寸**；@416 作为独立口径单独记录（不与 @640 混算）。

### 9.2 数据（同一台机器，同图同权重）

| # | 配置 | 计时 n | 均值 | 中位 | p95 | 最大 | >0.5 s | mAP@0.5 |
|---|---|---|---|---|---|---|---|---|
| 1 | Windows，16 线程（默认），keepalive=1 | 297 | 0.479 | 0.274 | **1.444** | 5.579 | 78（26.3%） | 0.1073 |
| 2 | Windows，**4 线程**，keepalive=0 | 297 | **0.103** | 0.095 | **0.165** | 0.273 | **0（0%）** | 0.1073 |
| 3 | WSL2 Linux，**4 线程 + 独占 4 核**，keepalive=0 | 297 | 0.218 | 0.166 | **0.412** | 3.154 | 10（3.4%） | 0.1073 |
| 4 | WSL2 Linux，默认 16 线程 | — | 10.5 分钟未跑完 300 张，**主动中止** | — | — | — | — | — |
| 5 | YOLOv8n @416（基线，4 线程） | 297 | 0.223\* | 0.130 | 0.707\* | 1.588 | 36（12.1%） | **0.0865**（23 个预测） |
| 6 | YOLOv8n @640（基线，4 线程，现网尺寸） | 297 | 0.242\* | 0.105 | 0.289\* | 8.425 | 11（3.7%） | **0.0708**（21 个预测） |

\* 基线 5/6 两组为并行运行（各 4 线程），延迟受争抢干扰，**只作量级参考**；mAP 不受影响（无随机性）。

**跨平台一致性校验**：同一权重在 Windows 16 线程 / Windows 4 线程 / WSL 4 核三次运行的
mAP 完全相同（0.1073 / bottle 0.1412 / cup 0.0734），说明预处理与后处理在两端等价，
不是「换环境换结果」。

### 9.3 结论一：§8 的尖峰归因被推翻

同一台 Windows、同一图集、同一权重，**只把 torch 线程从 16 降到 4**：

- 均值 0.479 → 0.103 s（4.6×），p95 1.444 → 0.165 s（8.7×），>0.5 s 样本 26.3% → 0；
- 最大延迟 5.579 → 0.273 s（**尖峰完全消失，不是被压小**）。

而 Linux 侧 4 线程（0.218 / 0.412 / 3.4%）**比 Windows 4 线程更差**；Linux 默认 16 线程更是
10 分钟跑不完 300 张。→ 「Windows 混合架构调度惩罚」不成立；
**真因是 16 线程在 6P+8E 混合核上的线程超额订阅（OpenMP 自旋 + 核间迁移抖动）**，
与操作系统无关。§8 中 `TACO_BENCH_KEEPALIVE` 只能部分压制，正是因为它只治「空闲后首帧」，
治不了「16 线程互抢」。

**部署含义（写进方案，不只是结论）**：`ai-inference` 必须显式限定线程数——容器设置
`OMP_NUM_THREADS=4` / `torch.set_num_threads(4)`，CPU limit 建议 4 核；
**禁止以默认线程数上生产**（否则 p95 会随宿主机负载劣化一个数量级）。

### 9.4 结论二：双关判定（延迟关 + mAP 关）

- **延迟关**（均值 <0.5 s **且** p95 <0.5 s）：配置 2（Windows 4 线程）与配置 3（Linux 4 核）**均通过**；
  配置 1 不过（p95 超 2.9 倍）。
- **mAP 关**（同图同口径「不低于 YOLOv8n 基线」）：NanoDet-Plus-m @416 = **0.1073**，
  YOLOv8n @640（现网尺寸）= **0.0708**，YOLOv8n @416 = 0.0865 → **满足「不低于基线」**。
  - 诚实边界：差值 0.037 落在本样本噪声带（±0.05，仅 133 个标注）内，因此只能判
    **「不劣于基线」，不能宣称「显著优于 YOLOv8n」**；且这是 2 类代理口径，不是本项目 8 类语义，
    不能作为产品验收数字。
- **双关结论：通过（限定 4 线程部署口径）。** 按规则此时「允许」改 `engine.py`；
  **但本轮只结案，未动 `engine.py`**（迁移是独立一棒，需同时落地线程约束、容器核数与回归红测）。

### 9.5 结论三：本机开源 CPU 候选是否已穷尽

**未穷尽，且不需要继续穷尽**——因为已有一个双关达标的候选：

- 已实测出局：RF-DETR Base/Nano（CPU 3.4–54 s）、PicoDet-S（98% 单张 >0.5 s，稳定超标，
  属固有成本非噪声）。
- 已达标：**NanoDet-Plus-m @416（Apache-2.0）**，4 线程下延迟双关与 mAP 关均通过。
- 未测但**不必要**再测：NanoDet-Plus-m-1.5x（加宽只提精度不提速度，当前中位 0.095 s 已有余量但
  p95 余量仅 3 倍，加宽会吃掉）、PicoDet-XS（即便提速也仍在同一 paddle 运行时成本上，运维不划算）。
- 只有在「产品明确要求更高精度」时才需回到 1.5x 并**重跑延迟关**，届时不得沿用本轮数字。

### 9.6 兜底：ultralytics 企业版采购评估要点（主理人决策用，**当前不建议**）

若主理人仍偏好保留 ultralytics（生态/训练侧便利），询价时必须拿到以下口径，否则不进入决策：

| 维度 | 必须问清的问题 |
|---|---|
| 报价口径 | 公开页无标价（`ultralytics.com/license` 仅「Contact sales」）→ 要求同时给「按年订阅 / 按席位 / 按部署实例」三种报价，并说明是否按营收或调用量分档；是否含税、是否含升级 |
| 授权范围 | 闭源分发、SaaS 对外服务、API 转售是否覆盖；**用其训练代码产出的自训练权重**是否同样授权；第三方外包/合同工使用是否算席位 |
| 部署限制 | 多容器/多实例如何计数（按实例？按 CPU 核？按 endpoint？）；离线/内网/国产化环境能否激活；是否允许导出 ONNX/TensorRT 后脱离其运行时 |
| 迁移成本 | 留在 ultralytics：工程 0 人日，但每年续费 + 审计义务；换 NanoDet：约 **2 人日**（`engine.py` 两函数 + 依赖 vendored + 回归），一次性且永久脱钩 |
| 决策门槛 | 年费 ≥ NanoDet 迁移成本（2 人日）的等价投入、且能覆盖全部部署形态时才考虑；否则走 Apache-2.0 |

**当前裁定不变**：先走 NanoDet-Plus-m @416（Apache-2.0），企业版仅作兜底，不采购。

### 9.7 适用边界（防止数字被误用）

- 单机、共享宿主机（IDE/Agent 进程同跑）；不是独占生产机，绝对值会随负载漂移。
- Linux 数据来自 **WSL2 虚拟机 + taskset 独占 4 核**，不是 Docker 容器；容器内 cgroup 限核后
  数值可能略有差异（需在下一棒部署验证时复核）。
- 延迟为 CPU 单张墙钟（含前处理/后处理），不含图片磁盘解码与 HTTP 开销；服务端 p95 还会叠加
  排队与网络，**不得把 0.165 s 当作接口 SLA**。
- mAP 仅为 300 图 / 133 标注的 2 类代理相对比较，噪声 ±0.05。
