"""
AI推理服务 - NanoDet-Plus 塑料识别引擎

诚实性契约（不可协商）
--------------------
1. 真实权重不可用时，**默认**不产出任何识别结果，而是抛 ``EngineUnavailable``，
   由路由层转成 HTTP 503 + 机器可读错误码。静默 fallback 到 mock 会让伪造结果
   与真实结果在 API/UI 上完全同形 —— 这是本项目明令禁止的"事实性虚假陈述"。
2. 只有在配置/环境显式打开 ``AI_ALLOW_MOCK`` 时才允许返回 mock，且 mock 一律
   携带 ``engine="mock"``、置信度 0.0、面积 0.0，绝不编造数值。
3. 每个结果都必须能回答"谁算的、用的哪个模型"，即 ``engine`` + ``model_version``。
4. 权重类别名必须自证为 8 类塑料模型；现成的 COCO 预训练权重（含 NanoDet 官方
   ckpt）类别是 person/bicycle/...，一律判不可用 —— 见 capability_gaps.json。

模型路线（ADR-027 §9）
--------------------
- 引擎：NanoDet-Plus-m（Apache-2.0），官方训练尺寸 416×416，CPU 推理。
- 推理源码 vendored 在 ``vendor/nanodet``（仅推理子集，见其 NOTICE.md）。
- 线程数固定为 4（``AI_INFERENCE_THREADS``）。依据：同一台 6P+8E 混合核机器上，
  16 线程（默认）p95=1.444s、>0.5s 占比 26.3%；4 线程 p95=0.165s、>0.5s 占比 0%
  （ADR-027 §9.2/§9.3）。尖峰来自线程超额订阅，不是模型慢，**禁止用默认线程数上生产**。
"""

import base64
import hashlib
import io
import logging
import os
import sys
import threading
from pathlib import Path
from typing import Any, Dict, List, Optional, Tuple

import numpy as np
from PIL import Image, ImageOps

# vendored 推理源码：用 sys.path 注入而不是改包名，保持与上游文件可 diff 对照。
_VENDOR_DIR = Path(__file__).resolve().parent.parent / "vendor"
if _VENDOR_DIR.is_dir() and str(_VENDOR_DIR) not in sys.path:
    sys.path.insert(0, str(_VENDOR_DIR))

try:
    import torch as _torch
except ImportError:  # 依赖缺失不应让进程起不来，但必须体现为"不可用"
    _torch = None
    _TORCH_IMPORT_ERROR = "torch 未安装"
else:
    _TORCH_IMPORT_ERROR = None

try:
    import yaml as _yaml
except ImportError:
    _yaml = None

try:
    from nanodet.model.arch import build_model as _build_model
    from nanodet.data.transform.pipeline import Pipeline as _Pipeline
    from nanodet.data.batch_process import stack_batch_img as _stack_batch_img
except ImportError as exc:  # 源码缺失/依赖缺失都收敛为"不可用"
    _build_model = None
    _Pipeline = None
    _stack_batch_img = None
    _NANODET_IMPORT_ERROR = str(exc)
else:
    _NANODET_IMPORT_ERROR = None

from app.models import DetectionResult, PlasticMaterialType, ImageRecognitionRequest


logger = logging.getLogger(__name__)

# 塑料材质类别映射（模型类别 id → 材质）
#
# 该映射**只在权重确实是"8 类塑料"模型时才成立**。若加载的是 COCO 预训练权重，
# 类别 0..7 是 person/bicycle/car/...，套用此映射会把"照片里有人"标注成 PET
# 并给出高置信度 —— 那不是能力不足，是错误标注。
# 因此加载后会用权重的 class_names 做一次一致性校验（见 _validate_class_names）。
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
ENGINE_NANODET = "nanodet"
ENGINE_MOCK = "mock"
ENGINE_UNAVAILABLE = "unavailable"

MOCK_MODEL_VERSION = "mock@0.0.0-untrained"

DEFAULT_MODEL_PATH = "./models/nanodet-plus-m_416.ckpt"
DEFAULT_MODEL_CONFIG = "./vendor/nanodet/config/nanodet-plus-m_416.yml"

# 默认推理线程数。依据见模块 docstring（ADR-027 §9.3：4 线程 p95 0.165s vs
# 16 线程 1.444s，6P+8E 混合核上线程超额订阅是唯一已实测的劣化原因）。
DEFAULT_INFERENCE_THREADS = 4

_threads_lock = threading.Lock()
_applied_threads: Optional[int] = None


def _apply_torch_threads(num_threads: int) -> None:
    """把 torch 线程数固定为配置值（进程级生效，重复调用幂等）。

    ``OMP_NUM_THREADS`` 必须在 import torch **之前**由环境给出（Dockerfile/
    compose 已设），这里只兜底 torch 自己的线程池；两者不一致时打警告，
    因为那意味着镜像/部署配置与代码口径漂移。
    """
    global _applied_threads
    if _torch is None:
        return
    try:
        n = max(1, int(num_threads))
    except (TypeError, ValueError):
        n = DEFAULT_INFERENCE_THREADS
    with _threads_lock:
        if _applied_threads == n:
            return
        try:
            _torch.set_num_threads(n)
            # interop 线程池只影响多模型并行；单模型服务设为 1，避免额外争抢。
            # 已初始化后再设置会抛 RuntimeError，属预期，忽略即可。
            try:
                _torch.set_num_interop_threads(1)
            except RuntimeError:
                pass
            _applied_threads = n
            logger.info("torch 推理线程数固定为 %d（来源：配置/ADR-027 §9）", n)
        except Exception as exc:  # noqa: BLE001
            logger.warning("设置 torch 线程数失败（沿用默认值）：%s", exc)
            return

    omp = os.environ.get("OMP_NUM_THREADS")
    if omp is not None:
        try:
            if int(omp) != n:
                logger.warning(
                    "OMP_NUM_THREADS=%s 与 AI_INFERENCE_THREADS=%d 不一致；"
                    "以代码配置为准，请检查镜像/部署环境变量",
                    omp, n,
                )
        except ValueError:
            pass


def _cuda_available() -> bool:
    """torch 不可导入（如极简环境）一律视为无 GPU——绝不假设有。"""
    if _torch is None:
        return False
    try:
        return bool(_torch.cuda.is_available())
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


class _AttrDict(dict):
    """把 YAML 配置转成支持 ``cfg.model.arch`` 点号访问的字典。

    NanoDet 的 ``build_model`` / ``build_backbone`` 等用属性访问配置；
    上游用 yacs，这里不引入额外依赖，只做递归包装。
    """

    def __getattr__(self, item: str) -> Any:
        try:
            return self[item]
        except KeyError as exc:
            raise AttributeError(item) from exc

    def __setattr__(self, key: str, value: Any) -> None:
        self[key] = value


def _to_attr_dict(value: Any) -> Any:
    if isinstance(value, dict):
        return _AttrDict({k: _to_attr_dict(v) for k, v in value.items()})
    if isinstance(value, list):
        return [_to_attr_dict(v) for v in value]
    return value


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


def _torch_version() -> str:
    return getattr(_torch, "__version__", "unknown")


def _area_percentage(total_area: float, img_width: int, img_height: int) -> float:
    """面积占比必须用**原图**像素做分母（不是 416×416 输入空间）。

    post_process 已把框映射回原图坐标；这里再乘/除 416 会把 area_percentage
    算错约 (原图宽/416)×(原图高/416) 倍。测试见 tests/test_nanodet_warp_inverse.py。
    """
    if img_width <= 0 or img_height <= 0:
        return 0.0
    return total_area / (img_width * img_height)


def _normalize_state_dict(state: Any) -> Dict[str, Any]:
    """把训练期保存的 state_dict 归一为模型自身的键名。

    NanoDet 官方 ckpt 形如 ``{"state_dict": {...}, "meta": ...}``，并且键可能带
    ``avg_model.`` / ``module.`` / ``model.`` 前缀。任何无法对齐的键都不许静默丢弃
    （丢层=随机权重=伪造结果），由调用方清零并判不可用。
    """
    if not isinstance(state, dict):
        raise ValueError(f"权重格式不可识别（顶层类型 {type(state).__name__}）")
    state = dict(state.get("state_dict", state))

    for key in list(state):
        if key.startswith("avg_model."):
            state["model." + key[len("avg_model."):]] = state.pop(key)

    prefixes = ("module.", "model.")
    for prefix in prefixes:
        if state and all(k.startswith(prefix) for k in state):
            state = {k[len(prefix):]: v for k, v in state.items()}
            break
    return state


class PlasticRecognitionEngine:
    """塑料识别引擎（封装 NanoDet-Plus）。

    构造代价高（加载权重），因此业务代码应通过 :func:`get_shared_engine`
    获取进程内单例，而不是每次请求 new 一个。
    """

    def __init__(
        self,
        model_path: str = DEFAULT_MODEL_PATH,
        model_config_path: str = DEFAULT_MODEL_CONFIG,
        device: str = "auto",
        allow_mock: bool = False,
        inference_threads: int = DEFAULT_INFERENCE_THREADS,
        conf_threshold: float = 0.25,
    ):
        self.model_path = model_path
        self.model_config_path = model_config_path
        # 保留请求时的设备值（可能是 "auto"）。self.device 是解析后的实际设备
        # （"cpu"/"cuda"）；单例复用必须比较 requested_device，否则 "auto" 每次
        # 都会被判定为变化而重建模型（秒级加载直接打穿延迟）。
        self.requested_device = device
        self.allow_mock = bool(allow_mock)
        self.conf_threshold = float(conf_threshold)
        self.inference_threads = int(inference_threads)
        self.model = None
        self.load_error: Optional[str] = None
        self._fingerprint: Optional[str] = None
        self._pipeline = None
        self._input_size: Tuple[int, int] = (416, 416)

        _apply_torch_threads(self.inference_threads)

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
        """加载 NanoDet-Plus 模型。失败时记录原因，但**不**静默切换到 mock。"""
        if _torch is None:
            self.load_error = f"torch 不可用: {_TORCH_IMPORT_ERROR}"
            logger.error("torch 未安装，识别引擎不可用（不会降级为 mock）")
            return
        if _build_model is None or _Pipeline is None or _stack_batch_img is None:
            self.load_error = f"NanoDet 推理源码/依赖不可用: {_NANODET_IMPORT_ERROR}"
            logger.error("vendor/nanodet 不可用，识别引擎不可用（不会降级为 mock）")
            return
        if _yaml is None:
            self.load_error = "PyYAML 未安装，无法读取模型配置"
            logger.error("PyYAML 未安装，识别引擎不可用")
            return

        if not Path(self.model_path).is_file():
            self.load_error = f"权重文件不存在: {self.model_path}"
            logger.error("权重文件缺失，识别引擎不可用: %s", self.model_path)
            return
        if not Path(self.model_config_path).is_file():
            self.load_error = f"模型配置文件不存在: {self.model_config_path}"
            logger.error("模型配置缺失，识别引擎不可用: %s", self.model_config_path)
            return

        try:
            with open(self.model_config_path, "r", encoding="utf-8") as f:
                raw_cfg = _yaml.safe_load(f)
            cfg = _to_attr_dict(raw_cfg)
            if not isinstance(cfg, _AttrDict) or "model" not in cfg:
                raise ValueError("模型配置缺少 model 段")

            class_names = cfg.get("class_names")
            mismatch = self._validate_class_names(class_names, cfg)
            if mismatch:
                self.model = None
                self.load_error = mismatch
                logger.error("权重类别与塑料类别映射不一致，识别引擎不可用: %s", mismatch)
                return

            logger.info(
                "加载 NanoDet 模型: %s (config=%s, device=%s, threads=%d)",
                self.model_path, self.model_config_path, self.device,
                self.inference_threads,
            )
            # 推理形态：去掉训练期 aux_head，按 OneStageDetector 构建，
            # 使 state_dict 与发布 ckpt 的键集合一致（see vendor/nanodet/NOTICE.md）。
            arch_cfg = cfg.model.arch
            arch_cfg.pop("aux_head", None)
            arch_cfg["name"] = "OneStageDetector"
            model = _build_model(cfg.model)
            state = self._load_checkpoint(self.model_path)
            problems = self._check_state_dict(model, state)
            if problems:
                self.model = None
                self.load_error = problems
                logger.error("权重与模型结构不匹配，识别引擎不可用: %s", problems)
                return
            # 训练期辅助分支（aux_fpn/aux_head）已由 _check_state_dict 判定为
            # 已知冗余，strict=True 前必须显式剔除，否则发布 ckpt 永远加载失败。
            state = {
                k: v for k, v in state.items()
                if not k.startswith(("aux_fpn.", "aux_head."))
            }
            model.load_state_dict(state, strict=True)
            model.eval()
            if self.device == "cuda":
                model.to(self.device)

            val_cfg = cfg.data.val
            self._pipeline = _Pipeline(
                val_cfg.pipeline, bool(val_cfg.get("keep_ratio", False))
            )
            self._input_size = tuple(int(v) for v in val_cfg.input_size)
            self.model = model
            self._fingerprint = _weights_fingerprint(self.model_path)
            logger.info("NanoDet 模型加载成功: %s", self.model_version)
        except Exception as exc:  # noqa: BLE001 - 任何加载失败都必须收敛为"不可用"
            self.model = None
            self._pipeline = None
            self.load_error = f"模型加载失败: {exc}"
            logger.error("NanoDet 模型加载失败，识别引擎不可用: %s", exc)

    def _load_checkpoint(self, path: str) -> Dict[str, Any]:
        # weights_only=True：权重文件只允许张量，禁止 pickle 任意对象执行。
        ckpt = _torch.load(path, map_location="cpu", weights_only=True)
        return _normalize_state_dict(ckpt)

    @staticmethod
    def _check_state_dict(model, state: Dict[str, Any]) -> Optional[str]:
        """逐键对齐权重与模型结构；任一键丢失/多余/形状不符都判不可用。

        返回 None 表示完全对齐；否则返回人可读原因（含计数与前几个键名）。
        """
        model_state = model.state_dict()
        model_keys = set(model_state.keys())
        state_keys = set(state.keys())

        # aux_fpn / aux_head 是 NanoDet-Plus 的训练期辅助分支（上游注释：
        # only use in training time），推理模型不含这两个分支；发布 ckpt 里
        # 仍会带它们的权重（实测 aux_fpn 210 + aux_head 32 个键），属于已知
        # 且无害的冗余，不算"丢层"。除此之外任何多余键都判不可用。
        ignored_training_only = sorted(
            k for k in state_keys if k.startswith(("aux_fpn.", "aux_head."))
        )
        effective_state_keys = state_keys - set(ignored_training_only)

        unexpected = sorted(effective_state_keys - model_keys)
        missing = sorted(model_keys - effective_state_keys)
        mismatched = sorted(
            k for k in (model_keys & effective_state_keys)
            if tuple(state[k].shape) != tuple(model_state[k].shape)
        )
        if ignored_training_only:
            logger.info(
                "忽略 %d 个训练期辅助分支权重（aux_fpn.*/aux_head.*），推理不使用",
                len(ignored_training_only),
            )
        if unexpected or missing or mismatched:
            return (
                "权重与模型结构不一致："
                f"多余键 {len(unexpected)}（{unexpected[:3]}）、"
                f"缺失键 {len(missing)}（{missing[:3]}）、"
                f"形状不符 {len(mismatched)}（{mismatched[:3]}）。"
                "静默丢层会让模型用随机权重推理，因此直接判不可用"
            )
        return None

    @staticmethod
    def _validate_class_names(class_names, cfg) -> Optional[str]:
        """校验模型配置自带类别名与塑料类别映射是否一致。

        返回 None 表示一致；否则返回人可读的不一致原因。
        无法读出类别名时按"无法自证"处理并拒绝服务 —— 宁可不可用，
        也不能在不知道类别含义的情况下给出标注。

        NanoDet 的类别名在模型配置 ``class_names``（而不是权重文件）里，
        因此判据改为「配置自证 + 数量与 head.num_classes 对齐」。
        """
        if not class_names:
            return "模型配置未提供 class_names，无法确认类别语义"
        if not isinstance(class_names, (list, tuple)):
            return f"class_names 应为列表，实际为 {type(class_names).__name__}"

        actual = {str(name).upper() for name in class_names}
        if not EXPECTED_CLASS_NAMES.issubset(actual):
            missing = sorted(EXPECTED_CLASS_NAMES - actual)
            sample = sorted(actual)[:8]
            return (
                f"模型类别不含塑料类别 {missing}（前 8 个实际类别: {sample}）；"
                "该权重不是塑料材质分类模型，套用映射会产生错误标注"
            )

        try:
            num_classes = int(cfg.model.arch.head.num_classes)
        except (AttributeError, KeyError, TypeError, ValueError):
            return "模型配置缺少 model.arch.head.num_classes，无法核对类别数量"
        if len(class_names) != num_classes:
            return (
                f"class_names 数量 {len(class_names)} 与 head.num_classes "
                f"{num_classes} 不一致，无法确认类别 id 语义"
            )
        return None

    # ---------------- 溯源 ----------------

    @property
    def engine_name(self) -> str:
        if self.model is not None:
            return ENGINE_NANODET
        if self.allow_mock:
            return ENGINE_MOCK
        return ENGINE_UNAVAILABLE

    @property
    def model_version(self) -> Optional[str]:
        """模型身份指纹。mock 有固定标识；真实模型缺失指纹时如实返回 None。"""
        if self.model is None:
            return MOCK_MODEL_VERSION if self.allow_mock else None
        stem = Path(self.model_config_path).stem
        version = f"torch{_torch_version()}"
        if self._fingerprint is None:
            return f"{stem}@{version}-fingerprint:unknown"
        return f"{stem}@{version}-sha256:{self._fingerprint}"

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

    def _preprocess(self, image: Image.Image) -> Tuple[Any, Dict[str, Any]]:
        """预处理：PIL(RGB) → BGR → NanoDet pipeline（resize + normalize）。

        ``warp_matrix`` 由 pipeline 产出，post_process 用它做**逆变换**回到原图；
        这里不能自己算一个"差不多"的缩放矩阵——必须与真实图像变换同一来源，
        否则框会系统性偏移（area_percentage 随之算错）。
        """
        rgb = np.asarray(image.convert("RGB"), dtype=np.uint8)
        # 上游训练/评测用 cv2.imread（BGR），normalize 的 mean/std 也是 BGR 口径；
        # 用 PIL 解码时显式转 BGR，保证与基准脚本(eval)数值同源。
        bgr = np.ascontiguousarray(rgb[:, :, ::-1])
        height, width = bgr.shape[:2]

        meta = {
            "img": bgr,
            "raw_img": bgr,
            "img_info": {"id": 0, "height": height, "width": width},
        }
        meta = self._pipeline(None, meta, self._input_size)

        tensor = _torch.from_numpy(np.ascontiguousarray(meta["img"].transpose(2, 0, 1)))
        tensor = _stack_batch_img([tensor], divisible=32)
        if self.device == "cuda":
            tensor = tensor.to(self.device)

        batched_meta = {
            "img": tensor,
            "warp_matrix": [meta["warp_matrix"]],
            "img_info": {
                "id": _torch.tensor([0]),
                "height": _torch.tensor([height]),
                "width": _torch.tensor([width]),
            },
        }
        return tensor, batched_meta

    def _real_recognition(self, image: Image.Image) -> DetectionResult:
        """真实 NanoDet 推理。任何异常都向上抛，由路由层转成 500 —— 不编造结果。"""
        # 手机上传的 JPEG 常带 EXIF 方向；不先纠正会让「框」落在未旋转的像素系，
        # 与浏览器按 EXIF 显示的画面/mock 前端叠加层错位（x/y 互换）。
        # 先纠正再取尺寸，保证返回框与 area_percentage 都在同一套原图坐标里。
        image = ImageOps.exif_transpose(image)
        img_w, img_h = image.size
        try:
            tensor, meta = self._preprocess(image)
            with _torch.no_grad():
                preds = self.model(tensor)
            # post_process 内部用 np.linalg.inv(warp_matrix) 把框映射回原图坐标，
            # 并按原图宽高裁剪；这里拿到的 xyxy 已是原图像素。
            det_results = self.model.head.post_process(preds, meta)
        except Exception as exc:  # noqa: BLE001
            logger.error("真实推理失败: %s", exc)
            raise RuntimeError(f"推理失败: {exc}") from exc

        detections: List[dict] = []
        total_area = 0.0

        per_class = det_results.get(0) or {}
        for cls_id, rows in per_class.items():
            for row in rows:
                conf = float(row[4])
                if conf < self.conf_threshold:
                    continue
                x_min, y_min, x_max, y_max = (float(v) for v in row[:4])
                if x_max <= x_min or y_max <= y_min:
                    continue

                total_area += (x_max - x_min) * (y_max - y_min)
                detections.append({
                    "class": PLASTIC_MATERIAL_MAP.get(int(cls_id), "OTHER"),
                    "confidence": conf,
                    "box": {
                        "x_min": x_min,
                        "y_min": y_min,
                        "x_max": x_max,
                        "y_max": y_max,
                    },
                })

        if not detections:
            return self._empty_detection()

        detections.sort(key=lambda d: d["confidence"], reverse=True)
        best = detections[0]
        return DetectionResult(
            material_type=PlasticMaterialType(best["class"]),
            confidence=best["confidence"],
            bounding_boxes=detections,
            area_percentage=_area_percentage(total_area, img_w, img_h),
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


def get_shared_engine(
    model_path: str = DEFAULT_MODEL_PATH,
    model_config_path: str = DEFAULT_MODEL_CONFIG,
    device: str = "auto",
    allow_mock: bool = False,
    inference_threads: int = DEFAULT_INFERENCE_THREADS,
)-> PlasticRecognitionEngine:
    """获取进程内共享引擎。

    权重加载是秒级操作，历史上每个请求都 new 一个引擎（``get_engine()``），
    直接把 P99 打穿。这里改成一次性加载 + 复用；任一加载参数变化都会重建，
    以免"配置改了但进程还是老行为"。
    """
    global _shared_engine
    with _shared_lock:
        if (_shared_engine is not None
                and _shared_engine.model_path == model_path
                and _shared_engine.model_config_path == model_config_path
                and _shared_engine.requested_device == device
                and _shared_engine.allow_mock == allow_mock
                and _shared_engine.inference_threads == inference_threads):
            return _shared_engine
        _shared_engine = PlasticRecognitionEngine(
            model_path=model_path,
            model_config_path=model_config_path,
            device=device,
            allow_mock=allow_mock,
            inference_threads=inference_threads,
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
