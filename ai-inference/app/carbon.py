"""
AI推理服务 - 碳减排量与影响力积分计算模块
"""

import logging
from datetime import datetime, timedelta

from app.models import PlasticMaterialType, CarbonScoreResponse, InfluencePointsResponse


logger = logging.getLogger(__name__)

# 塑料材质碳减排系数 (kg CO2e per kg plastic)
# 数据来源：参考欧盟Plastics EU GHG Protocol / 中国LCIA数据库
CARBON_EMISSION_FACTORS = {
    "PET":   3.06,   # 原生PET: 3.06 kg CO2e/kg
    "HDPE":  2.67,   # 原生HDPE: 2.67 kg CO2e/kg
    "PVC":   2.71,   # 原生PVC: 2.71 kg CO2e/kg
    "LDPE":  2.43,   # 原生LDPE: 2.43 kg CO2e/kg
    "PP":    2.29,   # 原生PP: 2.29 kg CO2e/kg
    "PS":    2.80,   # 原生PS: 2.80 kg CO2e/kg
    "OTHER": 2.50,   # 其他塑料平均
    "MIXED": 2.55,   # 混合塑料平均
}

# 每kg碳减排对应的积分
POINTS_PER_KG_CARON = 10.0


def calculate_carbon_score(weight_kg: float, material_type: PlasticMaterialType) -> CarbonScoreResponse:
    """
    计算碳减排量和获得积分

    Args:
        weight_kg: 塑料重量(kg)
        material_type: 塑料材质类型

    Returns:
        CarbonScoreResponse
    """
    factor = CARBON_EMISSION_FACTORS.get(material_type.value, 2.50)
    carbon_reduction = round(weight_kg * factor, 4)
    points_earned = int(round(carbon_reduction * POINTS_PER_KG_CARON))

    return CarbonScoreResponse(
        carbon_reduction_kg=carbon_reduction,
        points_earned=points_earned,
        material_type=material_type,
        weight_kg=weight_kg,
    )


def calculate_influence_points(
    user_id: int,
    user_recycling_count: int,
    average_carbon_reduction: float,
    user_carbon_reduction: float,
    influence_config=None,
) -> InfluencePointsResponse:
    """
    计算用户影响力积分

    算法说明：
    - base_points = weight_kg * influence_weight (直接贡献)
    - community_factor = min(user_carbon_reduction / average_carbon_reduction, 3.0) (相对贡献倍数，上限3倍)
    - rank_bonus = min(user_recycling_count / 100, 5.0) (回收经验加成，上限5分)
    - total = base_points * community_factor + rank_bonus

    Args:
        user_id: 用户ID
        user_recycling_count: 用户历史回收次数
        average_carbon_reduction: 社区平均碳减排量(kg CO2e)
        user_carbon_reduction: 用户累计碳减排量(kg CO2e)
        influence_config: 影响力配置（可选）

    Returns:
        InfluencePointsResponse
    """
    if influence_config is None:
        from app.config import AppConfig
        cfg = AppConfig()

    weight = influence_config.weight if influence_config else 0.6
    decay = influence_config.decay if influence_config else 0.95
    decay_interval_days = influence_config.decay_interval_days if influence_config else 30
    max_decayed = influence_config.max_decayed_points if influence_config else 5

    # 基础分
    base_points = weight  # 简化：每次回收固定基础分

    # 社区贡献倍数
    if average_carbon_reduction > 0:
        community_factor = min(user_carbon_reduction / average_carbon_reduction, 3.0)
    else:
        community_factor = 1.0

    # 经验加成
    rank_bonus = min(user_recycling_count / 100, 5.0)

    # 最终积分
    total_points = round(base_points * community_factor + rank_bonus, 2)

    # 衰减处理（模拟）
    now = datetime.utcnow()
    last_calculated = now - timedelta(days=decay_interval_days)  # 模拟上次计算时间
    decay_periods = ((now - last_calculated).days) // decay_interval_days
    decayed = min(decay_periods * 0.1, max_decayed)
    final_points = round(max(total_points - decayed, 0), 2)

    return InfluencePointsResponse(
        influence_points=final_points,
        breakdown={
            "base_points": round(base_points, 2),
            "community_factor": round(community_factor, 2),
            "rank_bonus": round(rank_bonus, 2),
            "total_before_decay": total_points,
            "decay_applied": round(decayed, 2),
            "final_points": final_points,
        }
    )
