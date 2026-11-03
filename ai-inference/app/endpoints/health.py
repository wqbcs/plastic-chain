"""
AI推理服务 - 健康检查路由

修复记录（2026-10-02）：原实现无条件返回 ``status="healthy"``，
与"模型权重是否加载"完全无关 —— 这是一个会撒谎的健康检查：探针全绿，
但 /recognize 恒 404/503。现改为真实 readiness。
"""

import logging

from fastapi import APIRouter
from fastapi.responses import JSONResponse

from app.config import load_config, allow_mock_from_env
from app.engine import ENGINE_NANODET, engine_status, get_shared_engine

logger = logging.getLogger(__name__)

router = APIRouter(tags=["Health"])


def _engine():
    cfg = load_config()
    return get_shared_engine(
        model_path=cfg.ai.nanodet_model_path,
        model_config_path=cfg.ai.nanodet_config_path,
        device=cfg.ai.device,
        allow_mock=allow_mock_from_env(cfg),
        inference_threads=cfg.ai.inference_threads,
    )


@router.get("/health", summary="服务健康检查（真实就绪状态）")
async def health_check():
    """
    就绪检查。模型权重未加载时返回 **503 + status=degraded**，
    并附 engine / model_version / load_error，让调用方能区分
    "服务活着但没能力" 与 "服务可用"。
    """
    cfg = load_config()
    name, version, load_error = engine_status(_engine())
    healthy = name == ENGINE_NANODET

    payload = {
        "status": "healthy" if healthy else "degraded",
        "service": "ai-inference",
        "version": "1.1.0",
        "engine": name,
        "model_version": version,
        "model_loaded": healthy,
        "allow_mock": allow_mock_from_env(cfg),
        "config_loaded": True,
    }
    if load_error:
        payload["load_error"] = load_error

    return JSONResponse(status_code=200 if healthy else 503, content=payload)


@router.get("/ready", summary="能力就绪检查（供 readinessProbe 使用）")
async def ready_check():
    """只回答一件事：现在能不能真的做识别。不能就 503。"""
    name, _, load_error = engine_status(_engine())
    if name == ENGINE_NANODET:
        return JSONResponse(status_code=200, content={"ready": True, "engine": name})
    return JSONResponse(
        status_code=503,
        content={"ready": False, "engine": name, "reason": load_error or "模型未加载"},
    )
