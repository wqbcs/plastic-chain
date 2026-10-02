"""
AI推理服务 - 模型训练路由

诚实性修复（2026-10-02）
------------------------
原实现把"尚未建设的能力"伪装成已建成：

  · ``/evaluate``  返回写死的 precision=0.92 / recall=0.89 / mAP_50=0.95 ——
    这些数字与任何一次真实评测无关，是**编造的模型指标**；
  · ``/status``    恒返回 pending（无论传入什么 training_id）；
  · ``/start`` ``/retrain`` 返回 training_id 但后台没有任何任务，状态永远不变；
  · ``/export``    返回一个并不存在的 download_url。

本项目红线是"不存在的能力不许对外声称"。因此这些接口一律返回
**HTTP 501 Not Implemented + 机器可读错误码**，保留路径与签名以便将来真实现，
但在真实现之前绝不给调用方任何看起来真实的数据。
"""

import logging
from typing import List, Optional

from fastapi import APIRouter
from fastapi.responses import JSONResponse

logger = logging.getLogger(__name__)

router = APIRouter(prefix="/api/v1/train", tags=["模型训练"])

# 统一的"未实现"错误码段：51xx
ERR_NOT_IMPLEMENTED = 5100


def not_implemented(capability: str, reason: str) -> JSONResponse:
    """返回 501，并说明缺什么。绝不返回占位数值。"""
    logger.info("未实现能力被调用: %s", capability)
    return JSONResponse(
        status_code=501,
        content={
            "code": ERR_NOT_IMPLEMENTED,
            "message": f"{capability} 尚未实现",
            "detail": reason,
            "capability": capability,
        },
    )


@router.post("/start", summary="启动模型训练")
async def start_training(
    train_images_base64: List[str],
    train_labels: List[List[str]],
    epochs: int = 50,
    batch_size: int = 16,
):
    """
    启动 YOLOv8 微调。**当前未实现**（缺少训练任务队列与数据集管理）。
    """
    return not_implemented(
        "model.training.start",
        "训练任务队列（Celery/RQ）与标注数据集管理尚未建设；"
        "在真实现之前返回 501，而不是返回永远不会推进的 training_id。",
    )


@router.get("/status/{training_id}", summary="查询训练状态")
async def get_training_status(training_id: str):
    """查询训练任务状态。**当前未实现**（没有任务存储，无法回答任何 id 的状态）。"""
    return not_implemented(
        "model.training.status",
        "不存在训练任务存储，无法回答任意 training_id 的真实状态；"
        "恒返回 pending 会让调用方误以为任务在排队。",
    )


@router.post("/evaluate", summary="模型评估")
async def evaluate_model(training_id: Optional[str] = None):
    """
    模型精度评估。**当前未实现**。

    历史实现返回写死的 precision/recall/mAP —— 那是编造的指标，已移除。
    真实指标必须来自一次可复现的评测运行（验证集 + 权重指纹 + 评测时间戳）。
    """
    return not_implemented(
        "model.evaluation",
        "评估流水线（验证集管理 + 评测运行记录）尚未建设。"
        "历史版本返回硬编码的 precision/recall/mAP，属编造指标，已移除。",
    )


@router.post("/export", summary="导出模型")
async def export_model(format: str = "onnx"):
    """导出模型权重。**当前未实现**（没有训练产物可导出）。"""
    return not_implemented(
        "model.export",
        "尚无训练产物可导出；历史版本返回了并不存在的 download_url，已移除。",
    )


@router.post("/retrain", summary="重新训练（覆盖旧模型）")
async def retrain_model(
    new_train_images_base64: List[str],
    new_train_labels: List[List[str]],
    epochs: int = 50,
):
    """重新训练并覆盖模型。**当前未实现**。"""
    return not_implemented(
        "model.training.retrain",
        "依赖 model.training.start，尚未建设。",
    )
