# -*- coding: utf-8 -*-
"""
变异测试台：证明 tests/test_ai_honesty_red.py 的断言真的会拦住回归。

方法论（项目铁律）：绿测不算数，注入 mutant 后测试必须变红才算有效门禁。
本脚本对每个 mutant 做「注入 -> 跑测试 -> 判定是否变红 -> 还原」，
任何"注入后仍然是绿"的用例都会被标记为 SURVIVED（假绿盲区），必须修。

用法：
    python ai-inference/tests/mutation_harness.py
退出码 0 = 所有 mutant 均被杀死；1 = 存在存活 mutant。
"""

import os
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO_ROOT = os.path.dirname(os.path.dirname(HERE))
TEST = os.path.join(HERE, "test_ai_honesty_red.py")
BACKUP_DIR = os.path.join(HERE, ".mutation_backups")

# (id, 相对路径, 原文, 变异文, 期望被哪条用例杀死)
MUTANTS = [
    (
        "M1-AI_ALLOW_MOCK 默认改为 true",
        "ai-inference/config.yaml",
        "AI_ALLOW_MOCK: false",
        "AI_ALLOW_MOCK: true",
        "test_ai_allow_mock_switch_must_exist_and_default_false_RED",
    ),
    (
        "M2-移除 allow_mock 早返回守卫",
        "ai-inference/app/engine.py",
        "        if not self.allow_mock:\n            raise EngineUnavailable(self.load_error or \"识别引擎未就绪\")\n",
        "        if not self.allow_mock:\n            pass\n",
        "test_mock_call_sites_must_be_guarded_by_allow_mock_RED",
    ),
    (
        "M3-不注册 inference 路由",
        "ai-inference/app/main.py",
        "app.include_router(inference_router)",
        "# app.include_router(inference_router)",
        "test_routers_must_be_registered_RED",
    ),
    (
        "M4-响应写死 engine=yolov8",
        "ai-inference/app/endpoints/inference.py",
        "engine=RecognitionEngine(engine_name),",
        "engine=RecognitionEngine(\"yolov8\"),",
        "test_engine_field_must_not_be_hardcoded_RED",
    ),
    (
        "M5-健康检查写死 healthy",
        "ai-inference/app/endpoints/health.py",
        '"status": "healthy" if healthy else "degraded",',
        '"status": "healthy",',
        "test_health_must_reflect_model_state_RED",
    ),
    (
        "M6-移除响应 model_version 字段",
        "ai-inference/app/models.py",
        "    model_version: Optional[str] = Field(",
        "    _removed_model_version: Optional[str] = Field(",
        "test_response_must_expose_model_version_RED",
    ),
    (
        "M7-恢复 random 编造置信度",
        "ai-inference/app/engine.py",
        "        logger.warning(\"返回 mock 识别结果（engine=mock）—— 该结果不得计入碳账本与积分\")",
        "        import random\n        logger.warning(\"返回 mock 识别结果（engine=mock）\")",
        "test_mock_recognition_must_not_use_random_RED",
    ),
    (
        "M8-训练评估恢复硬编码指标",
        "ai-inference/app/endpoints/train.py",
        "    return not_implemented(\n        \"model.evaluation\",",
        "    return {\"precision\": 0.92, \"mAP_50\": 0.95, \"recall\": 0.89}\n    return not_implemented(\n        \"model.evaluation\",",
        "test_train_evaluate_must_not_return_hardcoded_metrics_RED",
    ),
]


def run_tests():
    proc = subprocess.run(
        [sys.executable, TEST],
        cwd=REPO_ROOT,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    return proc.returncode, proc.stdout + proc.stderr


def main():
    # 基线：未注入前必须是绿的
    code, out = run_tests()
    if code != 0:
        print("基线未通过，无法做变异测试（先修好实现再跑）：")
        print(out[-3000:])
        return 1
    print("基线：绿）\n")

    os.makedirs(BACKUP_DIR, exist_ok=True)
    survived = []
    killed = []

    for mid, relpath, original, mutated, expected_killer in MUTANTS:
        path = os.path.join(REPO_ROOT, relpath)
        backup = os.path.join(BACKUP_DIR, relpath.replace("/", "__"))
        os.makedirs(os.path.dirname(backup), exist_ok=True)
        shutil.copy2(path, backup)

        with open(path, encoding="utf-8") as f:
            src = f.read()
        if original not in src:
            print("[SKIP] %s：原文未找到，变异点已失效，请更新变异定义" % mid)
            shutil.copy2(backup, path)
            continue
        with open(path, "w", encoding="utf-8") as f:
            f.write(src.replace(original, mutated, 1))

        try:
            code, out = run_tests()
        finally:
            shutil.copy2(backup, path)

        if code != 0:
            hit_expected = expected_killer in out
            killed.append((mid, hit_expected))
            print("[KILLED] %s  ->  测试变红%s"
                  % (mid, "" if hit_expected else "（但非预期用例，实际输出见下）"))
            if not hit_expected:
                print("    预期杀手：%s" % expected_killer)
        else:
            survived.append(mid)
            print("[SURVIVED] %s  ->  注入后测试仍为绿 = 假绿盲区！" % mid)

    print("\n==== 变异测试汇总 ====")
    print("变异体总数：%d，被杀死：%d，存活：%d" % (len(MUTANTS), len(killed), len(survived)))
    if survived:
        print("\n存活变异体（必须补强断言）：")
        for mid in survived:
            print("  - %s" % mid)
        return 1
    print("全部变异体均被杀死 —— 该组断言具备真实拦截能力。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
