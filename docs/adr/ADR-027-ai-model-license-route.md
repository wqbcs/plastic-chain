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
