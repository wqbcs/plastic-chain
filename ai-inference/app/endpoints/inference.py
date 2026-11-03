"""
AI推理服务 - 图像识别路由

诚实性规则（与 app/engine.py 配套）：
  · 真实权重不可用 -> HTTP 503 + 机器可读错误码（绝不返回"看起来像真的"结果）
  · 允许 mock 时   -> 结果携带 engine="mock"、置信度 0.0，且**不**计算碳减排/积分
  · 任何结果       -> 必须携带 engine 与 model_version
"""

import logging
from typing import Optional

from fastapi import APIRouter, Body, HTTPException
from fastapi.responses import JSONResponse

from app.config import load_config, allow_mock_from_env
from app.engine import (
    EngineUnavailable,
    InvalidImageData,
    PlasticRecognitionEngine,
    get_shared_engine,
)
from app.models import (
    ImageRecognitionRequest,
    ImageRecognitionResponse,
    MultiImageRecognitionRequest,
    CarbonScoreResponse,
    InfluencePointsResponse,
    PlasticMaterialType,
    RecognitionEngine,
)
from app.carbon import calculate_carbon_score, calculate_influence_points
from app.response import success_response

logger = logging.getLogger(__name__)

router = APIRouter(prefix="/api/v1/inference", tags=["图像识别"])


def get_engine() -> PlasticRecognitionEngine:
    """依赖注入：获取进程内共享识别引擎（不再每次请求重新加载权重）。"""
    cfg = load_config()
    return get_shared_engine(
        model_path=cfg.ai.nanodet_model_path,
        model_config_path=cfg.ai.nanodet_config_path,
        device=cfg.ai.device,
        allow_mock=allow_mock_from_env(cfg),
        inference_threads=cfg.ai.inference_threads,
    )


def _unavailable_response(exc: EngineUnavailable) -> JSONResponse:
    """模型不可用：503 + 机器可读错误码。绝不用 mock 顶替。"""
    logger.error("识别引擎不可用: %s", exc.reason)
    return JSONResponse(
        status_code=503,
        content={
            "code": exc.error_code,
            "message": "识别服务暂不可用：未加载真实模型权重",
            "detail": exc.reason,
            "engine": RecognitionEngine.UNAVAILABLE.value,
            "model_version": None,
        },
    )


def _error_response(status: int, code: int, message: str, detail: str = "") -> JSONResponse:
    return JSONResponse(
        status_code=status,
        content={"code": code, "message": message, "detail": detail},
    )


@router.post(
    "/recognize",
    response_model=ImageRecognitionResponse,
    summary="单张图像塑料识别",
    description=(
        "用户上传一张回收物图片，AI 识别塑料材质、置信度、估算重量和碳减排量。"
        "响应携带 engine / model_version；engine 非真实推理（nanodet/yolov8）的结果不得计入碳账本。"
    ),
    operation_id="recognize_single_image",
    responses={503: {"description": "识别引擎不可用（未加载真实权重）"}},
)
async def recognize_image(request: ImageRecognitionRequest = Body(...)):
    """
    单张图像塑料识别 API。

    - **image_base64**: Base64 编码的图片数据（不含 data:image/png;base64, 前缀）
    - **user_id**: 用户ID（用于影响力积分计算）
    - **image_format**: 图片格式，默认 jpg
    """
    engine = get_engine()
    try:
        detection_result = engine.recognize(request)
    except InvalidImageData as exc:
        return _error_response(400, exc.ERROR_CODE, "图片数据无法解码", str(exc))
    except EngineUnavailable as exc:
        return _unavailable_response(exc)
    except Exception as exc:  # noqa: BLE001
        logger.error("识别失败 user_id=%s: %s", request.user_id, exc, exc_info=True)
        return _error_response(500, 5001, "识别失败", str(exc))

    engine_name = engine.engine_name
    image = engine._decode_base64_image(request.image_base64, request.image_format)
    weight_kg = engine.estimate_weight(detection_result, image)

    carbon_points: Optional[float] = None
    influence_points: Optional[float] = None
    message = "识别成功"

    if RecognitionEngine(engine_name).is_real_inference and weight_kg > 0:
        carbon_response = calculate_carbon_score(weight_kg, detection_result.material_type)
        influence_response = calculate_influence_points(
            user_id=request.user_id,
            user_recycling_count=5,
            average_carbon_reduction=10.0,
            user_carbon_reduction=weight_kg * carbon_response.carbon_reduction_kg,
        )
        carbon_points = float(carbon_response.points_earned)
        influence_points = influence_response.influence_points
    else:
        # mock / 零面积结果一律不产生碳减排与积分 —— 没有真实观测就没有可入账的事实。
        message = "识别结果为占位数据（engine=%s），未计入碳减排与积分" % engine_name

    return ImageRecognitionResponse(
        success=True,
        results=[detection_result],
        total_weight_estimate_kg=round(weight_kg, 4),
        carbon_reduction_score=carbon_points,
        influence_points=influence_points,
        message=message,
        engine=RecognitionEngine(engine_name),
        model_version=engine.model_version,
    )


@router.post(
    "/recognize/batch",
    response_model=ImageRecognitionResponse,
    summary="多张图片批量识别（最多5张）",
    description="同时提交最多5张图片进行批量识别，返回每张图的结果汇总。",
    operation_id="recognize_batch_images",
)
async def recognize_batch(request: MultiImageRecognitionRequest = Body(...)):
    """
    批量识别接口。支持最多5张图片并发处理。

    任一张图触发"引擎不可用"时整批返回 503 —— 不允许"部分真实 + 部分占位"
    的混合批次，否则调用方无法判断这批数据能否入账。
    """
    engine = get_engine()
    all_results = []
    total_weight = 0.0
    total_carbon_score = 0.0

    for img_req in request.images:
        try:
            detection = engine.recognize(img_req)
        except InvalidImageData as exc:
            return _error_response(400, exc.ERROR_CODE, "图片数据无法解码", str(exc))
        except EngineUnavailable as exc:
            return _unavailable_response(exc)
        except Exception as exc:  # noqa: BLE001
            logger.error("批量识别失败: %s", exc, exc_info=True)
            return _error_response(500, 5002, "批量识别失败", str(exc))

        all_results.append(detection)
        image = engine._decode_base64_image(img_req.image_base64, img_req.image_format)
        w = engine.estimate_weight(detection, image)
        total_weight += w

        if RecognitionEngine(engine.engine_name).is_real_inference and w > 0:
            carbon = calculate_carbon_score(w, detection.material_type)
            total_carbon_score += carbon.points_earned

    engine_name = engine.engine_name
    return ImageRecognitionResponse(
        success=True,
        results=all_results,
        total_weight_estimate_kg=round(total_weight, 4),
        carbon_reduction_score=total_carbon_score or None,
        message=f"批量识别完成，共处理 {len(all_results)} 张图片",
        engine=RecognitionEngine(engine_name),
        model_version=engine.model_version,
    )


def _coerce_material(raw: str) -> PlasticMaterialType:
    """把字符串材质收敛为枚举；未知材质直接 400，不静默落回 OTHER。"""
    try:
        return PlasticMaterialType(raw)
    except ValueError:
        raise HTTPException(
            status_code=400,
            detail=f"未知材质类型: {raw}（可选值: {[m.value for m in PlasticMaterialType]}）",
        )


@router.post(
    "/carbon-score",
    response_model=CarbonScoreResponse,
    summary="碳减排量计算查询",
    description="查询指定重量和材质的塑料回收对应的碳减排量和积分。",
    operation_id="calculate_carbon_score",
)
async def get_carbon_score(weight_kg: float, material_type: str):
    """
    碳减排量计算接口。

    - **weight_kg**: 塑料重量(kg)，必须大于0
    - **material_type**: 塑料材质类型 (PET/HDPE/PVC/LDPE/PP/PS/OTHER/MIXED)
    """
    if weight_kg <= 0:
        raise HTTPException(status_code=400, detail="weight_kg 必须大于 0")
    material = _coerce_material(material_type)
    result = calculate_carbon_score(weight_kg, material)
    return success_response(data=result.dict(), message="碳减排量计算成功")


@router.post(
    "/influence-points",
    response_model=InfluencePointsResponse,
    summary="影响力积分计算",
    description="根据用户历史行为和社会贡献计算影响力分。",
    operation_id="calculate_influence_points",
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
    """
    result = calculate_influence_points(user_id, recycling_count, avg_carbon, user_carbon)
    return success_response(data=result.dict(), message="影响力积分计算成功")
