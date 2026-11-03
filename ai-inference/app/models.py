"""
AI推理服务 - 核心模型定义
"""

from pydantic import BaseModel, Field
from typing import Optional, List
from enum import Enum


class PlasticMaterialType(str, Enum):
    """塑料材质类型枚举"""
    PET = "PET"          # 聚对苯二甲酸乙二醇酯 (矿泉水瓶)
    HDPE = "HDPE"        # 高密度聚乙烯 (洗发水瓶)
    PVC = "PVC"          # 聚氯乙烯 (水管)
    LDPE = "LDPE"        # 低密度聚乙烯 (塑料袋)
    PP = "PP"            # 聚丙烯 (微波炉餐盒)
    PS = "PS"            # 聚苯乙烯 (泡沫塑料)
    OTHER = "OTHER"      # 其他
    MIXED = "MIXED"      # 混合塑料


class DetectionResult(BaseModel):
    """单张图像检测结果"""
    material_type: PlasticMaterialType = Field(..., description="识别到的塑料材质类型")
    confidence: float = Field(..., ge=0.0, le=1.0, description="置信度分数")
    bounding_boxes: Optional[List[dict]] = Field(None, description="边界框坐标 [{x_min, y_min, x_max, y_max}]")
    area_percentage: Optional[float] = Field(None, description="塑料区域占图片面积百分比")


class RecognitionEngine(str, Enum):
    """识别结果由哪个引擎产出。

    该字段是"结果可信度"的唯一权威来源，必须随每个响应一起返回：

    - ``nanodet``     真实权重推理（NanoDet-Plus-m@416），可进入碳账本与积分体系；
    - ``yolov8``      历史引擎标识（2026-11-03 前）。线上已无该引擎产出，
                      但旧响应/旧容器仍可能携带，Go 侧按"真实推理"兼容处理；
    - ``mock``        无真实权重、在显式开关下产出的占位结果，**不得**计入碳/积分；
    - ``unavailable`` 引擎不可用。正常路径下不会出现在响应里（直接返回 503），
                      保留该取值是为了让"不可用"也能被结构化表达。
    """

    NANODET = "nanodet"
    YOLOV8 = "yolov8"
    MOCK = "mock"
    UNAVAILABLE = "unavailable"

    @property
    def is_real_inference(self) -> bool:
        """真实权重推理（引擎自证），只有这类结果允许计入碳账本/积分。"""
        return self in (RecognitionEngine.NANODET, RecognitionEngine.YOLOV8)


class ImageRecognitionRequest(BaseModel):
    """图像识别请求"""
    image_base64: str = Field(..., description="Base64编码的图片数据（不含前缀）")
    image_format: Optional[str] = Field("jpg", description="图片格式 jpg/png/bmp")
    user_id: int = Field(..., description="用户ID（用于影响力计算）")


class ImageRecognitionResponse(BaseModel):
    """图像识别响应"""

    success: bool
    results: Optional[List[DetectionResult]] = None
    total_weight_estimate_kg: Optional[float] = None
    carbon_reduction_score: Optional[float] = None
    influence_points: Optional[float] = None
    message: Optional[str] = None
    error_code: Optional[int] = None

    # ---- 溯源字段（强制）----
    # engine 决定调用方能否把该结果计入碳账本：非真实推理一律不得计入。
    engine: RecognitionEngine = Field(
        ..., description="产出该结果的引擎：nanodet / yolov8 / mock / unavailable"
    )
    model_version: Optional[str] = Field(
        None,
        description="模型身份指纹，形如 nanodet-plus-m_416@torch2.1.2-sha256:<12hex>；"
                    "mock 为 mock@0.0.0-untrained；不可用时为 null",
    )

    @property
    def ledger_eligible(self) -> bool:
        """该结果是否有资格进入碳账本 / 积分体系。

        判定只依赖事实字段 engine —— 由引擎自证来源，而不是让调用方猜。
        """
        return self.engine.is_real_inference


class MultiImageRecognitionRequest(BaseModel):
    """多图像批量识别请求"""
    images: List[ImageRecognitionRequest] = Field(..., min_length=1, max_length=5, description="最多5张图片")


class TrainModelRequest(BaseModel):
    """模型训练请求（管理端）"""
    train_images_base64: List[str] = Field(..., description="训练图片base64列表")
    train_labels: List[List[str]] = Field(..., description="每张图片对应的标签列表")
    epochs: Optional[int] = Field(50, description="训练轮次")
    batch_size: Optional[int] = Field(16, description="批次大小")


class TrainModelResponse(BaseModel):
    """模型训练响应"""
    success: bool
    message: str
    training_id: Optional[str] = None
    final_metrics: Optional[dict] = None


class CarbonScoreRequest(BaseModel):
    """碳减排量计算请求"""
    weight_kg: float = Field(..., gt=0, description="塑料重量（kg）")
    material_type: PlasticMaterialType = Field(..., description="塑料材质类型")


class CarbonScoreResponse(BaseModel):
    """碳减排量计算响应"""
    carbon_reduction_kg: float = Field(..., description="碳减排量（kg CO2e）")
    points_earned: int = Field(..., description="获得积分")
    material_type: PlasticMaterialType = Field(..., description="塑料材质类型")
    weight_kg: float = Field(..., description="塑料重量（kg）")


class InfluencePointsRequest(BaseModel):
    """影响力积分计算请求"""
    user_id: int = Field(..., description="当前用户ID")
    user_recycling_count: int = Field(..., description="用户历史回收次数")
    average_carbon_reduction: float = Field(..., description="社区平均碳减排量")
    user_carbon_reduction: float = Field(..., description="用户累计碳减排量")


class InfluencePointsResponse(BaseModel):
    """影响力积分响应"""
    influence_points: float = Field(..., description="影响力积分")
    breakdown: dict = Field(..., description="积分构成明细")
