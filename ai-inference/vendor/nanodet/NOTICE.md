# NanoDet（第三方源码，Apache-2.0）

- 上游：https://github.com/RangiLyu/nanodet （`main` 分支，2026-11-03 下载）
- 许可证：Apache-2.0，全文见同目录 `LICENSE`。本仓库不引入 AGPL 组件（ADR-027）。

## 为什么只保留一个子集

本目录只搬运 **CPU 推理**需要的文件，不含训练/评测/可视化代码，避免把
`pytorch-lightning`、`pycocotools`、`matplotlib` 等训练期依赖带进生产镜像。
删除的文件里也有 Apache-2.0 许可的代码，修改与裁剪已在下表声明。

## 相对上游的修改（逐条）

| 文件 | 修改 | 原因 |
|---|---|---|
| `__init__.py` | 去掉 `from nanodet.__about__ import *` | 该文件是打包元数据；本子集不发布包 |
| `model/backbone/__init__.py` | 只保留 `ShuffleNetV2` / `GhostNet` 与 `build_backbone`；构建时强制 `pretrain=False` | 上游会 import 全部骨干（`timm_wrapper` 依赖 `timm`）；且默认会联网下载 torchvision 预训练权重，推理模型随后从 ckpt 全量加载，构建期联网既无必要又让启动时序不确定 |
| `model/fpn/__init__.py` | 只保留 `GhostPAN` 与 `build_fpn` | 同上，去掉未使用的 FPN/PAN/TAN |
| `model/head/__init__.py` | 只保留 `NanoDetPlusHead` 与 `build_head` | 同上，去掉未使用的 GFLHead/NanoDetHead/SimpleConvHead 构造入口 |
| `model/arch/__init__.py` | 保留 `NanoDetPlus` 与 `OneStageDetector` 两个入口 | 推理用 `OneStageDetector`：`NanoDetPlus` 会构建训练期 `aux_fpn`/`aux_head`，其参数不在发布 ckpt 中，会被误判为缺层 |
| `util/__init__.py` | 改为最小 shim | 上游该文件会 import 日志/断点续训模块，间接依赖 `pytorch_lightning` |
| `util/__init__.py::overlay_bbox_cv` | 抛 `NotImplementedError` | 该函数仅训练可视化使用，本子集不提供 matplotlib 实现 |

**推理路径（预处理 warp、head 解码、NMS、warp 逆变换）未做任何数值修改**，
与上游逐字节一致；一致性由 `tests/test_nanodet_warp_inverse.py` 与
`benchmarks/taco_benchmark.py` 的同口径复测保证。
