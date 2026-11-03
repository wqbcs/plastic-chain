# Copyright 2021 RangiLyu.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# 推理子集：仅保留 NanoDet-Plus 使用的 GhostPAN。

import copy

from .ghost_pan import GhostPAN


def build_fpn(cfg):
    fpn_cfg = copy.deepcopy(cfg)
    name = fpn_cfg.pop("name")
    if name == "GhostPAN":
        return GhostPAN(**fpn_cfg)
    else:
        raise NotImplementedError("推理子集未搬运 FPN：%s" % name)
