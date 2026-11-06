"""共享引擎单例键回归测试。

背景：``DEVICE=auto`` 时构造函数会把 ``auto`` 解析成 ``cpu``/``cuda`` 并存进
``self.device``；旧实现用 ``self.device == device`` 做复用判断，导致请求参数
``auto`` 永远不等于已解析值，每个请求都重新加载模型。本文件守住「入参不变
就必须复用同一实例」这条底线。
"""

import sys
from pathlib import Path

AI_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(AI_ROOT))

from app import engine as engine_mod  # noqa: E402


def _kwargs():
    return dict(
        model_path="missing-model.ckpt",
        model_config_path="missing-config.yml",
        device="auto",
        allow_mock=True,
        inference_threads=4,
    )


def test_shared_engine_reuses_instance_when_device_is_auto():
    engine_mod.reset_shared_engine()
    first = engine_mod.get_shared_engine(**_kwargs())
    second = engine_mod.get_shared_engine(**_kwargs())
    try:
        assert first is second, "入参完全一致时必须复用同一引擎实例，否则每次请求都会重载权重"
        assert first.requested_device == "auto"
        assert first.device in ("cpu", "cuda"), "实际执行设备应是解析后的值"
    finally:
        engine_mod.reset_shared_engine()


def test_shared_engine_rebuilds_when_requested_device_changes():
    engine_mod.reset_shared_engine()
    auto_engine = engine_mod.get_shared_engine(**_kwargs())
    other_kwargs = _kwargs()
    other_kwargs["device"] = "cpu" if auto_engine.device == "cuda" else "cuda"
    other = engine_mod.get_shared_engine(**other_kwargs)
    try:
        assert other is not auto_engine, "请求设备变化时必须重建，不能把旧配置当命中"
    finally:
        engine_mod.reset_shared_engine()
