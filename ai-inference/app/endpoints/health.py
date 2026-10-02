"""
AI推理服务 - 健康检查路由
"""

import logging
from typing import Dict, Any

from fastapi import APIRouter

from app.config import load_config
from app.response import success_response

logger = logging.getLogger(__name__)

router = APIRouter(tags=["Health"])


@router.get("/health", summary="服务健康检查")
async def health_check() -> Dict[str, Any]:
    """
    简单的健康检查端点，返回服务状态。
    """
    config = load_config()
    return {
        "status": "healthy",
        "service": "ai-inference",
        "version": "1.0.0",
        "config_loaded": config is not None,
    }

