"""
AI推理服务 - 配置文件加载模块
"""

import os
import yaml
from pathlib import Path
from dataclasses import dataclass, field


@dataclass
class AIConfig:
    yolo_model_path: str = "./models/yolov8n.pt"
    train_epochs: int = 50
    train_img_size: list = field(default_factory=lambda: [640, 640])
    train_batch_size: int = 16
    conf_threshold: float = 0.25
    iou_threshold: float = 0.45
    num_detection_classes: int = 8
    device: str = "cuda"
    embedding_dim: int = 768


@dataclass
class InfluenceConfig:
    weight: float = 0.6
    decay: float = 0.95
    decay_interval_days: int = 30
    max_decayed_points: int = 5


@dataclass
class DatabaseConfig:
    url: str = "mysql://root:password@localhost:3306/plastic_chain"


@dataclass
class AuthConfig:
    jwt_secret_key: str = "plastic-chain-inference-service-secret-key-change-me"
    token_expiration_hours: int = 24


@dataclass
class AppConfig:
    ai: AIConfig = field(default_factory=AIConfig)
    influence: InfluenceConfig = field(default_factory=InfluenceConfig)
    database: DatabaseConfig = field(default_factory=DatabaseConfig)
    auth: AuthConfig = field(default_factory=AuthConfig)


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
        config.ai.yolo_model_path = ai_data.get('YOLO_MODEL_PATH', config.ai.yolo_model_path)
        config.ai.train_epochs = ai_data.get('TRAIN_EPOCHS', config.ai.train_epochs)
        config.ai.train_img_size = ai_data.get('TRAIN_IMG_SIZE', config.ai.train_img_size)
        config.ai.train_batch_size = ai_data.get('TRAIN_BATCH_SIZE', config.ai.train_batch_size)
        config.ai.conf_threshold = ai_data.get('CONF_THRESHOLD', config.ai.conf_threshold)
        config.ai.iou_threshold = ai_data.get('IOU_THRESHOLD', config.ai.iou_threshold)
        config.ai.num_detection_classes = ai_data.get('NUM_DETECTION_CLASSES', config.ai.num_detection_classes)
        config.ai.device = ai_data.get('DEVICE', config.ai.device)
        config.ai.embedding_dim = ai_data.get('EMBEDDING_DIM', config.ai.embedding_dim)

    if 'INFLUENCE' in data:
        inf_data = data['INFLUENCE']
        config.influence.weight = inf_data.get('WEIGHT', config.influence.weight)
        config.influence.decay = inf_data.get('DECAY', config.influence.decay)
        config.influence.decay_interval_days = inf_data.get('DECAY_INTERVAL_DAYS', config.influence.decay_interval_days)
        config.influence.max_decayed_points = inf_data.get('MAX_DECAYED_POINTS', config.influence.max_decayed_points)

    if 'DATABASE' in data:
        db_data = data['DATABASE']
        config.database.url = db_data.get('URL', config.database.url)

    if 'AUTH' in data:
        auth_data = data['AUTH']
        config.auth.jwt_secret_key = auth_data.get('JWT_SECRET_KEY', config.auth.jwt_secret_key)
        config.auth.token_expiration_hours = auth_data.get('TOKEN_EXPIRATION_HOURS', config.auth.token_expiration_hours)

    return config
