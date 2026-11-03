# Copyright 2021 RangiLyu.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# 推理子集：仅保留本项目需要的骨干（上游会 import timm_wrapper 等训练可选依赖）。

import copy

from .ghostnet import GhostNet
from .shufflenetv2 import ShuffleNetV2


def build_backbone(cfg):
    backbone_cfg = copy.deepcopy(cfg)
    name = backbone_cfg.pop("name")
    # 推理模型随后会从 ckpt 完整加载权重；构建期禁止联网下载 torchvision 预训练权重
    # （容器可能无外网，且下载结果与 ckpt 无关，只会让启动时序不确定）。
    backbone_cfg["pretrain"] = False
    if name == "ShuffleNetV2":
        return ShuffleNetV2(**backbone_cfg)
    elif name == "GhostNet":
        return GhostNet(**backbone_cfg)
    else:
        raise NotImplementedError("推理子集未搬运骨干：%s" % name)
