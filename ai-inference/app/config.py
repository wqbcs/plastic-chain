"""
AI推理服务 - 配置文件加载模块

配置优先级：环境变量 > config.yaml > 默认值。
为什么：docker-compose 经 environment: 注入 AI_DEVICE/NANODET_MODEL_PATH 等变量，
旧实现只读 config.yaml —— compose 设了 AI_DEVICE=cpu 却完全不生效，
「以为配了其实没配」是该类事故的典型形态。

注意：本服务不访问数据库、不验签 JWT（compose 已移除对 mysql 的依赖，
全仓无 database.url / jwt_secret_key 的读取点）。原 DATABASE/AUTH 两段
是带着默认密钥的死配置——密钥入库即泄漏面，已整体删除；
将来真需要时必须以「环境变量必填注入」的形式重新引入。
"""

import logging
import os
import yaml
from pathlib import Path
from dataclasses import dataclass, field

logger = logging.getLogger(__name__)


@dataclass
class AIConfig:
    # 模型路线见 ADR-027：NanoDet-Plus-m@416（Apache-2.0），不再使用 AGPL 的 ultralytics。
    nanodet_model_path: str = "./models/nanodet-plus-m_416.ckpt"
    nanodet_config_path: str = "./vendor/nanodet/config/nanodet-plus-m_416.yml"
    train_epochs: int = 50
    train_img_size: list = field(default_factory=lambda: [640, 640])
    train_batch_size: int = 16
    conf_threshold: float = 0.25
    iou_threshold: float = 0.45
    num_detection_classes: int = 8
    # 推理设备：auto（有 GPU 用 cuda，否则 cpu）/ cpu / cuda。
    # 旧默认 cuda 在无 GPU 容器里是「配置撒谎」——设备只被记录、从未生效。
    # auto 让缺省永远安全；显式 cuda 而无 GPU 时启动期给出可读错误（见 engine）。
    device: str = "auto"
    embedding_dim: int = 768
    # 推理线程数（env: AI_INFERENCE_THREADS）。默认 4，依据 ADR-027 §9.3：
    # 同一台 6P+8E 混合核机器上 16 线程（默认）p95=1.444s、>0.5s 占 26.3%；
    # 4 线程 p95=0.165s、>0.5s 占 0%。尖峰来自线程超额订阅，禁止用默认线程数上生产。
    inference_threads: int = 4

    # 诚实化开关：真实权重不可用时是否允许返回 mock 结果。
    # 默认为 False（fail-closed）。开启后所有结果仍必须携带 engine="mock"，
    # 由调用方（Go 侧）阻断其进入碳账本与积分体系。
    allow_mock: bool = False


def _as_bool(value, default: bool) -> bool:
    """把 YAML / 环境变量里的各种写法归一化为布尔值。"""
    if isinstance(value, bool):
        return value
    if value is None:
        return default
    if isinstance(value, (int, float)):
        return bool(value)
    text = str(value).strip().lower()
    if text in ("true", "1", "yes", "on", "y"):
        return True
    if text in ("false", "0", "no", "off", "n"):
        return False
    return default


@dataclass
class InfluenceConfig:
    weight: float = 0.6
    decay: float = 0.95
    decay_interval_days: int = 30
    max_decayed_points: int = 5


@dataclass
class LoggingConfig:
    level: str = "INFO"
    log_file: str = "./logs/inference.log"


@dataclass
class AppConfig:
    ai: AIConfig = field(default_factory=AIConfig)
    influence: InfluenceConfig = field(default_factory=InfluenceConfig)
    logging: LoggingConfig = field(default_factory=LoggingConfig)


def load_config(config_path: str = "config.yaml") -> AppConfig:
    """加载配置文件"""
    config_file = Path(config_path)
    if not config_file.exists():
        # 使用默认配置
        return AppConfig()

    with open(config_file, 'r', encoding='utf-8') as f:
        data = yaml.safe_load(f)

    config = AppConfig()

    if 'AI' in data:
        ai_data = data['AI']
        config.ai.nanodet_model_path = ai_data.get(
            'NANODET_MODEL_PATH', config.ai.nanodet_model_path)
        config.ai.nanodet_config_path = ai_data.get(
            'NANODET_CONFIG_PATH', config.ai.nanodet_config_path)
        config.ai.train_epochs = ai_data.get('TRAIN_EPOCHS', config.ai.train_epochs)
        config.ai.train_img_size = ai_data.get('TRAIN_IMG_SIZE', config.ai.train_img_size)
        config.ai.train_batch_size = ai_data.get('TRAIN_BATCH_SIZE', config.ai.train_batch_size)
        config.ai.conf_threshold = ai_data.get('CONF_THRESHOLD', config.ai.conf_threshold)
        config.ai.iou_threshold = ai_data.get('IOU_THRESHOLD', config.ai.iou_threshold)
        config.ai.num_detection_classes = ai_data.get('NUM_DETECTION_CLASSES', config.ai.num_detection_classes)
        config.ai.device = ai_data.get('DEVICE', config.ai.device)
        config.ai.embedding_dim = ai_data.get('EMBEDDING_DIM', config.ai.embedding_dim)
        config.ai.inference_threads = ai_data.get(
            'INFERENCE_THREADS', config.ai.inference_threads)
        config.ai.allow_mock = _as_bool(ai_data.get('AI_ALLOW_MOCK'), config.ai.allow_mock)

    if 'INFLUENCE' in data:
        inf_data = data['INFLUENCE']
        config.influence.weight = inf_data.get('WEIGHT', config.influence.weight)
        config.influence.decay = inf_data.get('DECAY', config.influence.decay)
        config.influence.decay_interval_days = inf_data.get('DECAY_INTERVAL_DAYS', config.influence.decay_interval_days)
        config.influence.max_decayed_points = inf_data.get('MAX_DECAYED_POINTS', config.influence.max_decayed_points)

    if 'DATABASE' in data or 'AUTH' in data:
        logger.warning("config.yaml 含已废弃的 DATABASE/AUTH 段（本服务不访问数据库、"
                       "不验签 JWT），已忽略；请从 config.yaml 中移除。")

    if 'LOGGING' in data:
        log_data = data['LOGGING']
        config.logging.level = log_data.get('LEVEL', config.logging.level)
        config.logging.log_file = log_data.get('LOG_FILE', config.logging.log_file)

    return _apply_env_overrides(config)


def _env_int(name: str, current: int) -> int:
    raw = os.environ.get(name)
    if raw is None:
        return current
    try:
        return int(raw)
    except ValueError:
        logger.warning("环境变量 %s=%r 不是整数，沿用当前值 %r", name, raw, current)
        return current


def _env_float(name: str, current: float) -> float:
    raw = os.environ.get(name)
    if raw is None:
        return current
    try:
        return float(raw)
    except ValueError:
        logger.warning("环境变量 %s=%r 不是数值，沿用当前值 %r", name, raw, current)
        return current


def _apply_env_overrides(config: AppConfig) -> AppConfig:
    """环境变量覆盖层（env > config.yaml > 默认值）。

    覆盖清单即「可配置项全集」；新增配置项时必须同步登记到这里，
    否则又会制造出「以为能配其实不能配」的盲区。
    """
    ai = config.ai
    ai.nanodet_model_path = os.environ.get('NANODET_MODEL_PATH', ai.nanodet_model_path)
    ai.nanodet_config_path = os.environ.get(
        'NANODET_CONFIG_PATH', ai.nanodet_config_path)
    ai.device = os.environ.get('AI_DEVICE', ai.device)
    ai.inference_threads = _env_int('AI_INFERENCE_THREADS', ai.inference_threads)
    ai.train_epochs = _env_int('TRAIN_EPOCHS', ai.train_epochs)
    ai.train_batch_size = _env_int('TRAIN_BATCH_SIZE', ai.train_batch_size)
    ai.conf_threshold = _env_float('CONF_THRESHOLD', ai.conf_threshold)
    ai.iou_threshold = _env_float('IOU_THRESHOLD', ai.iou_threshold)
    ai.num_detection_classes = _env_int('NUM_DETECTION_CLASSES', ai.num_detection_classes)
    ai.embedding_dim = _env_int('EMBEDDING_DIM', ai.embedding_dim)
    # AI_ALLOW_MOCK 不在此处理——见 allow_mock_from_env（带不可解析哨兵语义）。

    inf = config.influence
    inf.weight = _env_float('INFLUENCE_WEIGHT', inf.weight)
    inf.decay = _env_float('INFLUENCE_DECAY', inf.decay)
    inf.decay_interval_days = _env_int('INFLUENCE_DECAY_INTERVAL_DAYS', inf.decay_interval_days)
    inf.max_decayed_points = _env_int('INFLUENCE_MAX_DECAYED_POINTS', inf.max_decayed_points)

    config.logging.level = os.environ.get('LOG_LEVEL', config.logging.level)
    config.logging.log_file = os.environ.get('LOG_FILE', config.logging.log_file)
    return config


def allow_mock_from_env(config: AppConfig) -> bool:
    """环境变量优先级高于配置文件，便于 CI / 本地调试显式开启。

    仅当环境变量显式给出可解析的布尔值时才覆盖配置文件；未设置或不可解析
    时保持配置值（默认 False），避免"没配就是开"的静默降级。
    """
    raw = os.environ.get('AI_ALLOW_MOCK')
    if raw is None:
        return config.ai.allow_mock
    sentinel = object()
    parsed = _as_bool(raw, sentinel)  # type: ignore[arg-type]
    if parsed is sentinel:
        return config.ai.allow_mock
    return parsed
