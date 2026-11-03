"""推理子集的最小 util 门面。

上游 ``nanodet/util/__init__.py`` 会 import 日志、断点续训、可视化等模块，
其中 ``pytorch_lightning`` 是训练期依赖。生产只做推理，因此这里只导出
推理路径真正用到的符号；``overlay_bbox_cv`` 保留名字但明确不可用，
避免上游 ``from nanodet.util import overlay_bbox_cv`` 在 import 期报错。
"""

from . import box_transform, misc, util_mixins
from .box_transform import bbox2distance, distance2bbox
from .misc import images_to_levels, multi_apply, unmap

__all__ = [
    "box_transform",
    "misc",
    "util_mixins",
    "bbox2distance",
    "distance2bbox",
    "images_to_levels",
    "multi_apply",
    "unmap",
    "overlay_bbox_cv",
]


def overlay_bbox_cv(*args, **kwargs):
    """上游用于训练可视化的画框函数；本推理子集不提供实现。"""
    raise NotImplementedError(
        "overlay_bbox_cv 仅用于训练可视化，推理子集未搬运 matplotlib/pycocotools"
    )
