"""
AI推理服务 - 图像识别路由
"""

import io
import logging
from typing import List, Optional

from fastapi import APIRouter, Depends, HTTPException, Body
from fastapi.responses import JSONResponse

from app.engine import PlasticRecognitionEngine
from app.models import (
    ImageRecognitionRequest,
    ImageRecognitionResponse,
    MultiImageRecognitionRequest,
    CarbonScoreResponse,
    InfluencePointsResponse,
    DetectionResult,
    PlasticMaterialType,
)
from app.carbon import calculate_carbon_score, calculate_influence_points
from app.response import success_response, error_response, paginated_response


logger = logging.getLogger(__name__)


router = APIRouter(prefix="/api/v1/inference", tags=["图像识别"])


def get_engine() -> PlasticRecognitionEngine:
    """依赖注入：获取识别引擎"""
    return PlasticRecognitionEngine()


@router.post(
    "/recognize",
    response_model=ImageRecognitionResponse,
    summary="单张图像塑料识别",
    description="用户上传一张回收物图片，AI 识别塑料材质、置信度、估算重量和碳减排量。",
    operationId="recognize_single_image",
)
async def recognize_image(request: ImageRecognitionRequest = Body(...)):
    """
    单张图像塑料识别 API。

    - **image_base64**: Base64 编码的图片数据（不含 data:image/png;base64, 前缀）
    - **user_id**: 用户ID（用于影响力积分计算）
    - **image_format**: 图片格式，默认 jpg

    Returns:
        包含识别结果、碳减排积分、影响力积分的响应
    """
    try:
        engine = get_engine()
        detection_result = engine.recognize(request)

        # 估算重量
        from PIL import Image as PILImage
        image = engine._decode_base64_image(request.image_base64, request.image_format)
        weight_kg = engine.estimate_weight(detection_result, image) if image else 0.0

        # 计算碳减排量
        carbon_response = calculate_carbon_score(weight_kg, detection_result.material_type)

        # 计算影响力积分（简化：假设用户有5次回收历史，社区平均碳减排10kg）
        influence_response = calculate_influence_points(
            user_id=request.user_id,
            user_recycling_count=5,
            average_carbon_reduction=10.0,
            user_carbon_reduction=weight_kg * carbon_response.carbon_reduction_kg,
        )

        return ImageRecognitionResponse(
            success=True,
            results=[detection_result],
            total_weight_estimate_kg=round(weight_kg, 4),
            carbon_reduction_score=int(carbon_response.points_earned),
            influence_points=influence_response.influence_points,
            message="识别成功"
        )
    except Exception as e:
        logger.error(f"Recognition failed for user {request.user_id}: {e}", exc_info=True)
        return ImageRecognitionResponse(
            success=False,
            message=str(e),
            error_code=5001
        )


@router.post(
    "/recognize/batch",
    response_model=ImageRecognitionResponse,
    summary="多张图片批量识别（最多5张）",
    description="同时提交最多5张图片进行批量识别，返回每张图的结果汇总。",
    operationId="recognize_batch_images",
)
async def recognize_batch(request: MultiImageRecognitionRequest = Body(...)):
    """
    批量识别接口。支持最多5张图片并发处理。
    """
    try:
        engine = get_engine()
        all_results = []
        total_weight = 0.0
        total_carbon_score = 0

        for img_req in request.images:
            detection = engine.recognize(img_req)
            all_results.append(detection)

            w = engine.estimate_weight(detection, None)
            total_weight += w

            carbon = calculate_carbon_score(w, detection.material_type)
            total_carbon_score += carbon.points_earned

        return ImageRecognitionResponse(
            success=True,
            results=all_results,
            total_weight_estimate_kg=round(total_weight, 4),
            carbon_reduction_score=total_carbon_score,
            message=f"批量识别完成，共处理 {len(all_results)} 张图片"
        )
    except Exception as e:
        logger.error(f"Batch recognition failed: {e}", exc_info=True)
        return ImageRecognitionResponse(
            success=False,
            message=str(e),
            error_code=5002
        )


@router.post(
    "/carbon-score",
    response_model=CarbonScoreResponse,
    summary="碳减排量计算查询",
    description="查询指定重量和材质的塑料回收对应的碳减排量和积分。",
    operationId="calculate_carbon_score",
)
async def get_carbon_score(weight_kg: float, material_type: str):
    """
    碳减排量计算接口。

    - **weight_kg**: 塑料重量(kg)，必须大于0
    - **material_type**: 塑料材质类型 (PET/HDPE/PVC/LDPE/PP/PS/OTHER/MIXED)

    Returns:
        碳减排量(kg CO2e)和获得的积分
    """
    try:
        result = calculate_carbon_score(weight_kg, material_type)
        return success_response(data=result.dict(), message="碳减排量计算成功")
    except Exception as e:
        logger.error(f"Carbon score calculation failed: {e}")
        raise HTTPException(status_code=400, detail=str(e))


@router.post(
    "/influence-points",
    response_model=InfluencePointsResponse,
    summary="影响力积分计算",
    description="根据用户历史行为和社会贡献计算影响力分。",
    operationId="calculate_influence_points",
)
async def get_influence_points(
    user_id: int,
    recycling_count: int,
    avg_carbon: float,
    user_carbon: float,
):
    """
    影响力积分计算接口。
    - **user_id**: 用户唯一标识
    - **recycling_count**: 用户历史回收次数
    - **avg_carbon**: 社区平均碳减排量(kg CO2e)
    - **user_carbon**: 用户累计碳减排量(kg CO2e)

    Returns:
        影响力积分及构成明细
    """
    try:
        result = calculate_influence_points(user_id, recycling_count, avg_carbon, user_carbon)
        return success_response(data=result.dict(), message="影响力积分计算成功")
    except Exception as e:
        logger.error(f"Influence points calculation failed: {e}")
        raise HTTPException(status_code=400, detail=str(e))
