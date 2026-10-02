"""
AI推理服务 - YOLOv8 塑料识别引擎
"""

import base64
import io
import logging
from typing import List, Optional, Tuple

import numpy as np
from PIL import Image

try:
    from ultralytics import YOLO
except ImportError:
    YOLO = None

from app.models import DetectionResult, PlasticMaterialType, ImageRecognitionRequest


logger = logging.getLogger(__name__)

# 塑料材质类别映射 (YOLO detection classes)
PLASTIC_MATERIAL_MAP = {
    0: "PET",
    1: "HDPE",
    2: "PVC",
    3: "LDPE",
    4: "PP",
    5: "PS",
    6: "OTHER",
    7: "MIXED",
}


class PlasticRecognitionEngine:
    """塑料识别引擎（封装 YOLOv8）"""

    def __init__(self, model_path: str = "./models/yolov8n.pt", device: str = "cuda"):
        self.model_path = model_path
        self.device = device
        self.model = None
        self._load_model()

    def _load_model(self):
        """加载 YOLO 模型"""
        if YOLO is None:
            logger.warning("ultralytics not installed, using mock model")
            self.model = None
            return

        try:
            logger.info(f"Loading YOLO model from {self.model_path} on device {self.device}")
            self.model = YOLO(self.model_path)
            # 验证模型是否可正常加载
            results = self.model(image="test.jpg", verbose=False)
            logger.info("YOLO model loaded successfully")
        except Exception as e:
            logger.warning(f"Failed to load YOLO model: {e}, using mock engine")
            self.model = None

    def recognize(self, request: ImageRecognitionRequest) -> DetectionResult:
        """单张图像识别"""
        image = self._decode_base64_image(request.image_base64, request.image_format)
        if image is None:
            return DetectionResult(
                material_type=PlasticMaterialType.OTHER,
                confidence=0.0,
                message="Invalid image data"
            )

        if self.model is not None:
            return self._real_recognition(image)
        else:
            return self._mock_recognition(image, request.material_hint if hasattr(request, 'material_hint') else None)

    def _decode_base64_image(self, base64_data: str, image_format: str = "jpg") -> Optional[Image.Image]:
        """解码 Base64 图片"""
        try:
            image_bytes = base64.b64decode(base64_data)
            image = Image.open(io.BytesIO(image_bytes))
            image.load()  # 确保完全加载
            return image
        except Exception as e:
            logger.error(f"Failed to decode base64 image: {e}")
            return None

    def _real_recognition(self, image: Image.Image) -> DetectionResult:
        """真实 YOLO 推理"""
        try:
            results = self.model(image, conf=0.25, iou=0.45, verbose=False)
            if not results or len(results) == 0:
                return DetectionResult(
                    material_type=PlasticMaterialType.OTHER,
                    confidence=0.0,
                    bounding_boxes=[],
                    area_percentage=0.0
                )

            result = results[0]
            boxes = result.boxes
            if boxes is None:
                return DetectionResult(
                    material_type=PlasticMaterialType.OTHER,
                    confidence=0.0,
                    bounding_boxes=[],
                    area_percentage=0.0
                )

            detections = []
            total_area = 0
            img_w, img_h = image.size

            for i in range(len(boxes)):
                conf = float(boxes.conf[i])
                cls_id = int(boxes.cls[i])
                xyxy = boxes.xyxy[i].cpu().numpy()

                x_min, y_min, x_max, y_max = xyxy
                box_area = (x_max - x_min) * (y_max - y_min)
                total_area += box_area

                detections.append({
                    "class": PLASTIC_MATERIAL_MAP.get(cls_id, "UNKNOWN"),
                    "confidence": conf,
                    "box": {
                        "x_min": float(x_min),
                        "y_min": float(y_min),
                        "x_max": float(x_max),
                        "y_max": float(y_max),
                    }
                })

            # 取置信度最高的结果
            best_detection = max(detections, key=lambda d: d['confidence'])

            return DetectionResult(
                material_type=PlasticMaterialType(best_detection['class']),
                confidence=best_detection['confidence'],
                bounding_boxes=detections,
                area_percentage=total_area / (img_w * img_h) if (img_w * img_h) > 0 else 0.0
            )
        except Exception as e:
            logger.error(f"Real recognition failed: {e}")
            return DetectionResult(
                material_type=PlasticMaterialType.OTHER,
                confidence=0.0,
                bounding_boxes=[],
                area_percentage=0.0
            )

    def _mock_recognition(self, image: Image.Image, hint: Optional[str] = None) -> DetectionResult:
        """模拟识别（开发调试用）"""
        import random
        material_types = list(PlasticMaterialType)
        material_type = PlasticMaterialType(hint) if hint and hint in [m.value for m in material_types] else random.choice(material_types)
        confidence = round(random.uniform(0.7, 0.99), 4)

        w, h = image.size
        bounding_boxes = [{
            "class": material_type.value,
            "confidence": confidence,
            "box": {
                "x_min": w * 0.1,
                "y_min": h * 0.1,
                "x_max": w * 0.9,
                "y_max": h * 0.9,
            }
        }]

        return DetectionResult(
            material_type=material_type,
            confidence=confidence,
            bounding_boxes=bounding_boxes,
            area_percentage=round(random.uniform(0.3, 0.8), 4)
        )

    def estimate_weight(self, result: DetectionResult, image: Image.Image) -> float:
        """根据检测面积百分比估算重量（kg）- 简化算法"""
        area_ratio = result.area_percentage or 0.5
        img_area = image.width * image.height

        # 简化：假设每平方厘米约 0.0001kg（因材质而异）
        area_cm2 = img_area / 155  # px^2 -> cm^2 近似
        weight_per_cm2 = {
            "PET": 0.0002,
            "HDPE": 0.00015,
            "PVC": 0.00025,
            "LDPE": 0.0001,
            "PP": 0.00018,
            "PS": 0.00005,
            "OTHER": 0.0002,
            "MIXED": 0.00015,
        }
        density = weight_per_cm2.get(result.material_type.value, 0.00015)
        return round(area_cm2 * area_ratio * density, 4)
