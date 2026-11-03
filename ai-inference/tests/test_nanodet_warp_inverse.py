"""warp 逆变换与面积占比的针对性回归测试。

背景：YOLO 直接给原图坐标 xyxy，而 NanoDet 给「416 输入空间 + warp_matrix」，
必须按 ``M^-1`` 映射回原图，否则 ``area_percentage`` 会系统性算错。
这是 ADR-027 §8/§9 标注的**主要迁移风险**，因此单独成文件、单独断言：
几何映射用构造已知缩放/平移的矩阵做正反变换；面积用解析真值对拍。
"""

import sys
from pathlib import Path

import numpy as np
import pytest

AI_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(AI_ROOT / "vendor"))
sys.path.insert(0, str(AI_ROOT))

pytest.importorskip("numpy")


def _vendor_geometry():
    """延迟导入 vendored 上游几何实现（与生产后处理同一份代码）。"""
    pytest.importorskip("cv2", reason="warp 实现依赖 opencv")
    from nanodet.data.transform.warp import ShapeTransform, warp_boxes  # noqa: E402

    return ShapeTransform, warp_boxes


def _engine_helpers():
    from app.engine import _area_percentage, PlasticRecognitionEngine  # noqa: E402

    return _area_percentage, PlasticRecognitionEngine


def test_resize_warp_matrix_scales_and_inverse_restores_original():
    """keep_ratio=False：M 是纯缩放，逆变换必须回到原图像素。"""
    ShapeTransform, warp_boxes = _vendor_geometry()

    width, height, input_size = 800, 600, 416
    img = np.zeros((height, width, 3), dtype=np.uint8)
    meta = ShapeTransform(keep_ratio=False)({"img": img}, (input_size, input_size))

    M = meta["warp_matrix"]
    np.testing.assert_allclose(
        M, [[input_size / width, 0, 0], [0, input_size / height, 0], [0, 0, 1]],
        rtol=1e-6, atol=1e-6,
    )

    # 原图里一个已知框：正变换到 416 输入空间，再用 M^-1 变换回来
    original = np.array([[160.0, 120.0, 400.0, 360.0]], dtype=np.float32)
    warped = warp_boxes(original, M, input_size, input_size)
    restored = warp_boxes(warped, np.linalg.inv(M), width, height)

    np.testing.assert_allclose(restored, original, rtol=1e-5, atol=1e-4)


def test_letterbox_with_padding_offset_inverse_restores_original():
    """带填充/平移的 warp 矩阵（keep_ratio 实现或居中填充）也必须逆回原图。

    若把「输入空间坐标」直接当原图坐标用，这组断言会整体偏移 (100,50)。
    """
    _, warp_boxes = _vendor_geometry()

    width, height, input_size = 800, 600, 416
    scale = 0.52                     # 416/800
    offset_x, offset_y = 100.0, 50.0  # 居中填充产生的平移
    M = np.array([[scale, 0, offset_x], [0, scale, offset_y], [0, 0, 1]])
    Minv = np.linalg.inv(M)

    original = np.array([[200.0, 150.0, 400.0, 300.0]], dtype=np.float32)
    in_input_space = warp_boxes(original, M, input_size, input_size)
    restored = warp_boxes(in_input_space, Minv, width, height)

    np.testing.assert_allclose(restored, original, rtol=1e-5, atol=1e-4)
    # 不做逆变换时，框会被平移量带偏——用差值把风险写进测试
    assert not np.allclose(in_input_space, original, rtol=1e-2, atol=1e-2)


def test_area_percentage_uses_original_image_area():
    """面积占比的分母是原图像素，不是 416×416 输入空间。"""
    area_percentage, _ = _engine_helpers()

    width, height, input_size = 800, 600, 416
    # 输入空间里 200×200 的框，映射回原图后的真实面积
    original_area = (200 * width / input_size) * (200 * height / input_size)
    assert area_percentage(original_area, width, height) == pytest.approx(
        200 * 200 / (input_size * input_size)
    )

    # 反例：把输入空间面积直接当原图面积，占比会被缩小 (416^2)/(800*600) ≈ 0.36 倍
    wrong = area_percentage(200 * 200, width, height)
    assert wrong / (200 * 200 / (input_size * input_size)) == pytest.approx(
        (input_size * input_size) / (width * height)
    )


def test_class_name_gate_rejects_coco_weights_but_accepts_plastic_model():
    """加载前的类别自证：COCO 权重必须被拒（否则类别 id 会被错误标注）。"""
    _, Engine = _engine_helpers()
    from app.engine import _to_attr_dict  # noqa: E402

    cfg = _to_attr_dict({"model": {"arch": {"head": {"num_classes": 8}}}})

    coco = ["person", "bicycle", "car", "motorcycle", "airplane", "bus", "train", "truck"]
    cfg.model.arch.head.num_classes = len(coco)
    assert Engine._validate_class_names(coco, cfg) is not None

    plastic = ["PET", "HDPE", "PVC", "LDPE", "PP", "PS", "OTHER", "MIXED"]
    cfg.model.arch.head.num_classes = len(plastic)
    assert Engine._validate_class_names(plastic, cfg) is None

    # 数量与 head.num_classes 不一致同样拒绝（无法确认类别 id 语义）
    cfg.model.arch.head.num_classes = 9
    assert Engine._validate_class_names(plastic, cfg) is not None


@pytest.mark.skipif(
    __import__("importlib").util.find_spec("torch") is None,
    reason="需要 torch 才能校验 state_dict 对齐逻辑",
)
def test_training_only_branches_ignored_but_unknown_extra_keys_rejected():
    """发布 ckpt 带 aux_fpn/aux_head 训练期分支，必须忽略；其他多余键仍拒绝。

    NanoDet-Plus 官方 ckpt 实测含 aux_fpn 210 + aux_head 32 个键，而推理模型
    （OneStageDetector）没有这两个分支。若把它们当"多余键"，真实权重永远
    加载失败；若放过所有多余键，则会静默丢层。两者都是 P0。
    """
    import torch

    from app.engine import PlasticRecognitionEngine

    model = torch.nn.Linear(2, 2)
    base = {k: v.clone() for k, v in model.state_dict().items()}
    with_aux = dict(base)
    with_aux["aux_fpn.reduce_layers.0.conv.weight"] = torch.zeros(3, 3)
    with_aux["aux_head.gfl_cls.weight"] = torch.zeros(3, 3)
    assert PlasticRecognitionEngine._check_state_dict(model, with_aux) is None

    with_unknown = dict(with_aux)
    with_unknown["unexpected.branch.weight"] = torch.zeros(3, 3)
    assert PlasticRecognitionEngine._check_state_dict(model, with_unknown) is not None


@pytest.mark.skipif(
    __import__("importlib").util.find_spec("torch") is None,
    reason="需要 torch 才能构建真实模型结构（本测试不依赖任何预训练权重）",
)
def test_real_recognition_maps_boxes_back_to_original_image():
    """端到端几何回归（随机权重，不依赖塑料 ckpt）。

    小图(200×150) < 416：若后处理没做 warp 逆变换，框会落在 416 输入空间，
    必然出现 x>200 或 y>150 的坐标；做了逆变换则全部落在原图范围内，
    且 ``area_percentage`` 必须等于「返回框面积之和 / 原图面积」。
    """
    import torch
    import yaml

    pytest.importorskip("yaml")
    from PIL import Image

    from nanodet.data.transform.pipeline import Pipeline
    from nanodet.model.arch import build_model

    from app.engine import _to_attr_dict  # noqa: E402

    cfg = _to_attr_dict(yaml.safe_load(
        (AI_ROOT / "vendor/nanodet/config/nanodet-plus-m_416.yml").read_text(encoding="utf-8")
    ))
    # 2 类小模型：只验证几何，不涉及塑料语义；去掉训练期辅助头并走纯推理架构
    cfg.model.arch.head.num_classes = 2
    cfg.model.arch.pop("aux_head", None)
    cfg.model.arch["name"] = "OneStageDetector"

    torch.manual_seed(0)
    model = build_model(cfg.model)
    model.eval()
    # 随机初始化时 GFL 头会把分类 logits 压到 ~0.01（低于 NMS 的 0.05 门槛），
    # 抬高分类通道偏置以强制产出候选框——只影响分数，不影响几何。
    with torch.no_grad():
        for conv in model.head.gfl_cls:
            conv.bias[:2] += 5.0

    _, Engine = _engine_helpers()
    engine = object.__new__(Engine)
    engine.model = model
    engine.model_path = "<test>"
    engine.model_config_path = "vendor/nanodet/config/nanodet-plus-m_416.yml"
    engine.device = "cpu"
    engine.allow_mock = False
    engine.conf_threshold = 0.05
    engine._fingerprint = None
    engine._input_size = tuple(cfg.data.val.input_size)
    engine._pipeline = Pipeline(cfg.data.val.pipeline, False)

    width, height = 200, 150
    result = engine._real_recognition(Image.new("RGB", (width, height), (10, 20, 30)))

    assert result.bounding_boxes, "随机权重 + 抬高偏置后应至少有一个候选框"
    boxes = np.array([
        [d["box"]["x_min"], d["box"]["y_min"], d["box"]["x_max"], d["box"]["y_max"]]
        for d in result.bounding_boxes
    ], dtype=np.float64)
    assert boxes[:, 0].min() >= 0 and boxes[:, 1].min() >= 0
    assert boxes[:, 2].max() <= width + 1e-3
    assert boxes[:, 3].max() <= height + 1e-3

    total_area = float(np.sum((boxes[:, 2] - boxes[:, 0]) * (boxes[:, 3] - boxes[:, 1])))
    assert result.area_percentage == pytest.approx(total_area / (width * height), rel=1e-6)
