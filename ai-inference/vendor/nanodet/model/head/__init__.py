# Copyright 2021 RangiLyu.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# 推理子集：仅保留 NanoDet-Plus 头。

import copy

from .nanodet_plus_head import NanoDetPlusHead


def build_head(cfg):
    head_cfg = copy.deepcopy(cfg)
    name = head_cfg.pop("name")
    if name == "NanoDetPlusHead":
        return NanoDetPlusHead(**head_cfg)
    else:
        raise NotImplementedError("推理子集未搬运检测头：%s" % name)
