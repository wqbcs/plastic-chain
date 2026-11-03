# Copyright 2021 RangiLyu.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# 推理子集：仅保留 NanoDetPlus 架构（OneStageDetector 作为其基类保留文件）。

import copy

from .nanodet_plus import NanoDetPlus
from .one_stage_detector import OneStageDetector


def build_model(model_cfg):
    model_cfg = copy.deepcopy(model_cfg)
    name = model_cfg.arch.pop("name")
    if name == "NanoDetPlus":
        return NanoDetPlus(**model_cfg.arch)
    elif name == "OneStageDetector":
        # 纯推理形态：不构建训练期 aux_fpn/aux_head（否则 state_dict 多出
        # 一堆 ckpt 里没有的键，会被误判为缺层）。
        return OneStageDetector(
            model_cfg.arch.backbone, model_cfg.arch.fpn, model_cfg.arch.head
        )
    else:
        raise NotImplementedError("推理子集未搬运架构：%s" % name)
