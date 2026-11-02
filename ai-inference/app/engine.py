"""
AI推理服务 - YOLOv8 塑料识别引擎

诚实性契约（不可协商）
--------------------
1. 真实权重不可用时，**默认**不产出任何识别结果，而是抛 ``EngineUnavailable``，
   由路由层转成 HTTP 503 + 机器可读错误码。静默 fallback 到 mock 会让伪造结果
   与真实结果在 API/UI 上完全同形 —— 这是本项目明令禁止的"事实性虚假陈述"。
2. 只有在配置/环境显式打开 ``AI_ALLOW_MOCK`` 时才允许返回 mock，且 mock 一律
   携带 ``engine="mock"``、置信度 0.0、面积 0.0，绝不编造数值。
3. 每个结果都必须能回答"谁算的、用的哪个模型"，即 ``engine`` + ``model_version``。
"""

import base64
import hashlib
import io
import logging
import threading
from pathlib import Path
from typing import Optional, Tuple

from PIL import Image

try:
    from ultralytics import YOLO
except ImportError:  # 依赖缺失不应让进程起不来，但必须体现为"不可用"
    YOLO = None

try:
    import ultralytics as _ultralytics
except ImportError:
    _ultralytics = None

from app.models import DetectionResult, PlasticMaterialType, ImageRecognitionRequest


logger = logging.getLogger(__name__)

# 塑料材质类别映射 (YOLO detection classes)
#
# 该映射**只在权重确实是"8 类塑料"模型时才成立**。若加载的是 COCO 预训练
# yolov8n，类别 0..7 是 person/bicycle/car/...，套用此映射会把"照片里有人"
# 标注成 PET 并给出高置信度 —— 那不是能力不足，是错误标注。
# 因此加载后会用权重的 names 做一次一致性校验（见 _validate_class_names）。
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

# 权重必须覆盖的类别名集合
EXPECTED_CLASS_NAMES = set(PLASTIC_MATERIAL_MAP.values())

# 引擎取值与 app.models.RecognitionEngine 保持一致（此处用字符串避免循环导入）
ENGINE_YOLOV8 = "yolov8"
ENGINE_MOCK = "mock"
ENGINE_UNAVAILABLE = "unavailable"

MOCK_MODEL_VERSION = "mock@0.0.0-untrained"


def _cuda_available() -> bool:
    """torch 不可导入（如极简环境）一律视为无 GPU——绝不假设有。"""
    try:
        import torch
        return bool(torch.cuda.is_available())
    except Exception:  # noqa: BLE001
        return False


def _resolve_device(requested: str) -> Tuple[str, Optional[str]]:
    """把配置的 device 解析为实际生效设备。

    返回 (device, error)：
    - auto：有 GPU 用 cuda，否则 cpu（缺省安全，绝不因配置在无 GPU 环境崩掉）。
    - cpu/cuda：原样采用；但显式 cuda 而无 GPU 时返回可读错误——
      设备配置是「部署事实声明」，撒谎比不可用更糟。
    """
    req = (requested or "auto").strip().lower()
    if req == "auto":
        resolved = "cuda" if _cuda_available() else "cpu"
        logger.info("AI_DEVICE=auto：解析为 %s", resolved)
        return resolved, None
    if req == "cuda" and not _cuda_available():
        return "cpu", (
            "配置 DEVICE=cuda 但当前环境无可用 GPU（torch.cuda.is_available()=False）；"
            "请将 AI_DEVICE 改为 cpu 或 auto，或为容器分配 GPU"
        )
    if req not in ("cpu", "cuda"):
        return "cpu", f"无法识别的 DEVICE={requested!r}（合法值: auto / cpu / cuda）"
    return req, None


class EngineUnavailable(RuntimeError):
    """真实权重不可用且未显式开启 mock。

    调用方必须把它翻译成"明确不可用"（HTTP 503 + 机器可读错误码），
    不得降级为"给出结果"。
    """

    ERROR_CODE = 5031

    def __init__(self, reason: str):
        super().__init__(reason)
        self.reason = reason
        self.error_code = self.ERROR_CODE


class InvalidImageData(ValueError):
    """图片无法解码。属于调用方输入问题，返回 400 而非伪造一个 OTHER 结果。"""

    ERROR_CODE = 4001


def _weights_fingerprint(path: str) -> Optional[str]:
    """对权重文件做 SHA-256，取前 12 位十六进制作为可追溯指纹。

    返回 None 表示"算不出指纹"——此时必须如实报告未知，不得编造版本号。
    """
    try:
        p = Path(path)
        if not p.is_file():
            return None
        h = hashlib.sha256()
        with p.open("rb") as f:
            for chunk in iter(lambda: f.read(1024 * 1024), b""):
                h.update(chunk)
        return h.hexdigest()[:12]
    except OSError as exc:
        logger.warning("无法计算权重指纹 %s: %s", path, exc)
        return None


def _ultralytics_version() -> str:
    return getattr(_ultralytics, "__version__", "unknown")


class PlasticRecognitionEngine:
    """塑料识别引擎（封装 YOLOv8）。

    构造代价高（加载权重），因此业务代码应通过 :func:`get_shared_engine`
    获取进程内单例，而不是每次请求 new 一个。
    """

    def __init__(self, model_path: str = "./models/yolov8n.pt", device: str = "auto",
                 allow_mock: bool = False):
        self.model_path = model_path
        self.allow_mock = bool(allow_mock)
        self.model = None
        self.load_error: Optional[str] = None
        self._fingerprint: Optional[str] = None
        self.device, device_err = _resolve_device(device)
        if device_err is not None:
            # 设备配置本身不可用（如显式 cuda 但无 GPU）：不加载模型，
            # 以可读原因体现为「明确不可用」，而不是跑到一半再神秘失败。
            self.load_error = device_err
            logger.error("推理设备配置不可用：%s", device_err)
            return
        self._load_model()

    # ---------------- 模型加载 ----------------

    def _load_model(self):
        """加载 YOLO 模型。失败时记录原因，但**不**静默切换到 mock。"""
        if YOLO is None:
            self.load_error = "ultralytics 未安装"
            logger.error("ultralytics 未安装，识别引擎不可用（不会降级为 mock）")
            return

        if not Path(self.model_path).is_file():
            self.load_error = f"权重文件不存在: {self.model_path}"
            logger.error("权重文件缺失，识别引擎不可用: %s", self.model_path)
            return

        try:
            logger.info("加载 YOLO 模型: %s (device=%s)", self.model_path, self.device)
            model = YOLO(self.model_path)
            mismatch = self._validate_class_names(model)
            if mismatch:
                self.model = None
                self.load_error = mismatch
                logger.error("权重类别与塑料类别映射不一致，识别引擎不可用: %s", mismatch)
                return
            self.model = model
            self._fingerprint = _weights_fingerprint(self.model_path)
            logger.info("YOLO 模型加载成功: %s", self.model_version)
        except Exception as exc:  # noqa: BLE001 - 任何加载失败都必须收敛为"不可用"
            self.model = None
            self.load_error = f"模型加载失败: {exc}"
            logger.error("YOLO 模型加载失败，识别引擎不可用: %s", exc)

    @staticmethod
    def _validate_class_names(model) -> Optional[str]:
        """校验权重自带类别名与塑料类别映射是否一致。

        返回 None 表示一致；否则返回人可读的不一致原因。
        无法从权重读出类别名时（极少数导出格式），按"无法自证"处理并拒绝服务 ——
        宁可不可用，也不能在不知道类别含义的情况下给出标注。
        """
        names = getattr(model, "names", None)
        if not names:
            return "权重未提供类别名（model.names 缺失），无法确认类别语义"
        if isinstance(names, dict):
            actual = {str(v).upper() for v in names.values()}
        else:
            actual = {str(v).upper() for v in names}
        if not EXPECTED_CLASS_NAMES.issubset(actual):
            missing = sorted(EXPECTED_CLASS_NAMES - actual)
            sample = sorted(actual)[:8]
            return (
                f"权重类别不含塑料类别 {missing}（前 8 个实际类别: {sample}）；"
                "该权重不是塑料材质分类模型，套用映射会产生错误标注"
            )
        return None

    # ---------------- 溯源 ----------------

    @property
    def engine_name(self) -> str:
        if self.model is not None:
            return ENGINE_YOLOV8
        if self.allow_mock:
            return ENGINE_MOCK
        return ENGINE_UNAVAILABLE

    @property
    def model_version(self) -> Optional[str]:
        """模型身份指纹。mock 有固定标识；真实模型缺失指纹时如实返回 None。"""
        if self.model is None:
            return MOCK_MODEL_VERSION if self.allow_mock else None
        if self._fingerprint is None:
            return f"yolov8n@ul{_ultralytics_version()}-fingerprint:unknown"
        return f"yolov8n@ul{_ultralytics_version()}-sha256:{self._fingerprint}"

    @property
    def available(self) -> bool:
        return self.model is not None

    # ---------------- 识别 ----------------

    def recognize(self, request: ImageRecognitionRequest) -> DetectionResult:
        """单张图像识别。

        - 图片无法解码 -> ``InvalidImageData``（400，输入问题）
        - 真实模型缺失且未开 mock -> ``EngineUnavailable``（503，能力问题）
        - 真实模型缺失且已开 mock -> 占位结果，置信度 0.0
        """
        image = self._decode_base64_image(request.image_base64, request.image_format)
        if image is None:
            raise InvalidImageData("图片数据无法解码，请检查 image_base64 与 image_format")

        if self.model is not None:
            return self._real_recognition(image)

        if not self.allow_mock:
            raise EngineUnavailable(self.load_error or "识别引擎未就绪")

        return self._mock_recognition(image)

    def _decode_base64_image(self, base64_data: str, image_format: str = "jpg") -> Optional[Image.Image]:
        """解码 Base64 图片"""
        try:
            image_bytes = base64.b64decode(base64_data, validate=False)
            image = Image.open(io.BytesIO(image_bytes))
            image.load()  # 确保完全加载
            return image
        except Exception as exc:  # noqa: BLE001
            logger.error("base64 图片解码失败: %s", exc)
            return None

    def _real_recognition(self, image: Image.Image) -> DetectionResult:
        """真实 YOLO 推理。任何异常都向上抛，由路由层转成 500 —— 不编造结果。"""
        try:
            # device 显式传入：配置的设备声明必须真实生效，否则就是配置撒谎。
            results = self.model(image, conf=0.25, iou=0.45, device=self.device, verbose=False)
        except Exception as exc:  # noqa: BLE001
            logger.error("真实推理失败: %s", exc)
            raise RuntimeError(f"推理失败: {exc}") from exc

        if not results:
            return self._empty_detection()

        result = results[0]
        boxes = getattr(result, "boxes", None)
        if boxes is None:
            return self._empty_detection()

        detections = []
        total_area = 0.0
        img_w, img_h = image.size

        for i in range(len(boxes)):
            conf = float(boxes.conf[i])
            cls_id = int(boxes.cls[i])
            xyxy = boxes.xyxy[i].cpu().numpy()

            x_min, y_min, x_max, y_max = xyxy
            total_area += (x_max - x_min) * (y_max - y_min)

            detections.append({
                "class": PLASTIC_MATERIAL_MAP.get(cls_id, "OTHER"),
                "confidence": conf,
                "box": {
                    "x_min": float(x_min),
                    "y_min": float(y_min),
                    "x_max": float(x_max),
                    "y_max": float(y_max),
                },
            })

        if not detections:
            return self._empty_detection()

        best = max(detections, key=lambda d: d["confidence"])
        return DetectionResult(
            material_type=PlasticMaterialType(best["class"]),
            confidence=best["confidence"],
            bounding_boxes=detections,
            area_percentage=total_area / (img_w * img_h) if (img_w * img_h) > 0 else 0.0,
        )

    @staticmethod
    def _empty_detection() -> DetectionResult:
        """画面中未检出塑料。这是真实的观测结果（有推理、无目标），不是兜底猜测。"""
        return DetectionResult(
            material_type=PlasticMaterialType.OTHER,
            confidence=0.0,
            bounding_boxes=[],
            area_percentage=0.0,
        )

    def _mock_recognition(self, image: Image.Image) -> DetectionResult:
        """占位识别结果（仅在 ``AI_ALLOW_MOCK=true`` 时可达）。

        刻意不产出任何"看起来像真的"的数值：材质固定 OTHER、置信度 0.0、
        面积 0.0。历史上这里用 ``random.choice`` 选材质、``random.uniform(0.7,0.99)``
        编造置信度，用户看到的"AI 置信度 87%"其实是随机数 —— 已移除。
        """
        logger.warning("返回 mock 识别结果（engine=mock）—— 该结果不得计入碳账本与积分")
        return DetectionResult(
            material_type=PlasticMaterialType.OTHER,
            confidence=0.0,
            bounding_boxes=[],
            area_percentage=0.0,
        )

    # ---------------- 重量估算 ----------------

    def estimate_weight(self, result: DetectionResult, image: Optional[Image.Image]) -> float:
        """根据检测面积百分比估算重量（kg）。

        这是一个**量级估算**，不具备计量学效力：像素面积到质量的换算依赖拍摄
        距离、镜头畸变与密度假设。面积占比为 0（如 mock 结果）时返回 0，
        绝不返回"看起来合理"的默认值。
        """
        area_ratio = result.area_percentage or 0.0
        if image is None or area_ratio <= 0:
            return 0.0

        img_area = image.width * image.height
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


# ---------------- 进程内单例 ----------------

_shared_engine: Optional[PlasticRecognitionEngine] = None
_shared_lock = threading.Lock()


def get_shared_engine(model_path: str = "./models/yolov8n.pt", device: str = "auto",
                      allow_mock: bool = False) -> PlasticRecognitionEngine:
    """获取进程内共享引擎。

    权重加载是秒级操作，历史上每个请求都 new 一个引擎（``get_engine()``），
    直接把 P99 打穿。这里改成一次性加载 + 复用；``allow_mock`` 变化会重建，
    以免"配置改了但进程还是老行为"。
    """
    global _shared_engine
    with _shared_lock:
        if (_shared_engine is not None
                and _shared_engine.model_path == model_path
                and _shared_engine.device == device
                and _shared_engine.allow_mock == allow_mock):
            return _shared_engine
        _shared_engine = PlasticRecognitionEngine(
            model_path=model_path, device=device, allow_mock=allow_mock,
        )
        return _shared_engine


def reset_shared_engine() -> None:
    """测试用：丢弃单例。"""
    global _shared_engine
    with _shared_lock:
        _shared_engine = None


def engine_status(engine: Optional[PlasticRecognitionEngine] = None) -> Tuple[str, Optional[str], Optional[str]]:
    """返回 (engine_name, model_version, load_error) 三元组供健康检查使用。"""
    if engine is None:
        return ENGINE_UNAVAILABLE, None, "引擎尚未初始化"
    return engine.engine_name, engine.model_version, engine.load_error
