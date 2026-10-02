# -*- coding: utf-8 -*-
"""
AI 诚实化 —— 先红后绿证据链（质量测试官写入，**禁止修改被测实现**）

背景（团长实测）：
  · 仓库内不存在任何 .pt / .onnx / .engine 权重文件；
  · app/engine.py::_mock_recognition 用 random.choice 选材质、
    random.uniform(0.7, 0.99) 编造置信度 → 用户看到的"AI 置信度 87%"是随机数；
  · engine.py 至少 5 处无条件 `return self._mock_recognition(...)`；
  · 配置中无 AI_ALLOW_MOCK 开关（默认允许 mock）；
  · 识别响应模型 ImageRecognitionResponse 不含 engine / model_version 字段。

本文件全部使用标准库（ast / unittest），不依赖 ultralytics、torch、pydantic，
可在任何 Python ≥3.8 环境直接运行：

    python ai-inference/tests/test_ai_honesty_red.py

命名约定：
    test_*_RED          = 反向断言（现在必须红，绿了才允许放行）
    test_*_EXPOSES_VULN = 漏洞存在性证明（现在应为绿，修复后转红即修复生效）
"""

import ast
import datetime
import json
import os
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
AI_ROOT = os.path.dirname(HERE)          # .../ai-inference
REPO_ROOT = os.path.dirname(AI_ROOT)     # .../塑链


def _read(rel):
    with open(os.path.join(REPO_ROOT, rel), encoding="utf-8") as f:
        return f.read()


def _tree(rel):
    return ast.parse(_read(rel))


def _class_fields(tree, class_name):
    """返回类中所有 AnnAssign 的字段名集合。"""
    fields = set()
    for node in ast.walk(tree):
        if isinstance(node, ast.ClassDef) and node.name == class_name:
            for stmt in node.body:
                if isinstance(stmt, ast.AnnAssign) and isinstance(stmt.target, ast.Name):
                    fields.add(stmt.target.id)
    return fields


class AIHonestyRedTest(unittest.TestCase):
    # ---------------- 一、响应契约必须暴露引擎来源与模型版本 ----------------

    def test_response_must_expose_engine_RED(self):
        fields = _class_fields(_tree("ai-inference/app/models.py"), "ImageRecognitionResponse")
        self.assertIn(
            "engine", fields,
            "P0：ImageRecognitionResponse 缺少 engine 字段（现有字段=%s）。"
            "架构师 §3.5 要求识别响应强制携带 engine ∈ {yolov8, mock, unavailable}，"
            "否则 Go 侧无法把非真实结果标记为 unverified —— mock 结果会静默进入碳账与积分。"
            % sorted(fields),
        )

    def test_response_must_expose_model_version_RED(self):
        fields = _class_fields(_tree("ai-inference/app/models.py"), "ImageRecognitionResponse")
        self.assertIn(
            "model_version", fields,
            "P0：ImageRecognitionResponse 缺少 model_version 字段（现有字段=%s）。"
            "model_version 必须可追溯到训练产物（yolov8n@8.1.0-<sha>），否则无法自证模型身份。"
            % sorted(fields),
        )

    # ---------------- 二、mock 不得编造置信度 ----------------

    def test_mock_recognition_must_not_use_random_RED(self):
        src = _read("ai-inference/app/engine.py")
        tree = ast.parse(src)
        offenders = []
        for node in ast.walk(tree):
            if isinstance(node, ast.FunctionDef) and node.name == "_mock_recognition":
                for sub in ast.walk(node):
                    if isinstance(sub, ast.Import) and any(a.name == "random" for a in sub.names):
                        offenders.append("import random @line %d" % sub.lineno)
                    if isinstance(sub, ast.Attribute) and isinstance(sub.value, ast.Name) \
                            and sub.value.id == "random":
                        offenders.append("random.%s @line %d" % (sub.attr, sub.lineno))
        self.assertEqual(
            [], offenders,
            "P0：_mock_recognition 仍在用 random 编造结果（%s）。"
            "random.choice 选材质 + random.uniform(0.7,0.99) 造置信度 = 事实性虚假陈述，"
            "且会与积分/碳账耦合。修复方向：mock 只允许在 AI_ALLOW_MOCK=true 且显式标注 "
            "engine='mock' 时返回，置信度一律置 0 或 null。" % offenders,
        )

    # ---------------- 二之一：engine 字段必须是推导值，不能写死 ----------------

    def test_engine_field_must_not_be_hardcoded_RED(self):
        """engine 必须由引擎实际状态推导，不得写死为 yolov8。

        否则"响应带 engine 字段"这条要求可以被 `engine="yolov8"` 一行满足，
        溯源字段就成了新的谎言载体 —— 这正是"字段存在"与"字段可信"的差别。
        """
        tree = _tree("ai-inference/app/endpoints/inference.py")

        def _referenced_names(node):
            """表达式里出现的所有标识符（含属性名），用于判断是否引用了引擎状态。"""
            names = set()
            for sub in ast.walk(node):
                if isinstance(sub, ast.Name):
                    names.add(sub.id)
                elif isinstance(sub, ast.Attribute):
                    names.add(sub.attr)
            return names

        offenders = []
        checked = 0
        for node in ast.walk(tree):
            if not isinstance(node, ast.Call):
                continue
            func = node.func
            name = getattr(func, "id", None) or getattr(func, "attr", None)
            if name != "ImageRecognitionResponse":
                continue
            for kw in node.keywords:
                if kw.arg != "engine":
                    continue
                checked += 1
                # 只判定"是否引用了引擎状态"。若写成常量（"yolov8"）或
                # RecognitionEngine("yolov8") 这类与引擎无关的表达式，
                # 引用集合里就不会出现 engine / engine_name —— 一律判负。
                names = _referenced_names(kw.value)
                if not ({"engine", "engine_name"} & names):
                    offenders.append(
                        "line %d -> %s" % (node.lineno, ast.dump(kw.value))
                    )

        self.assertTrue(
            checked > 0,
            "未在 inference.py 中找到构造 ImageRecognitionResponse 的 engine 实参，"
            "本用例失去意义，请检查实现。",
        )
        self.assertEqual(
            [], offenders,
            "P0：ImageRecognitionResponse 的 engine 与引擎真实状态无关（%s）。"
            "engine 必须由 engine.engine_name 推导，否则溯源字段本身就在撒谎。" % offenders,
        )

    # ---------------- 二之二：mock 只能在显式开关下被调用 ----------------

    def test_mock_call_sites_must_be_guarded_by_allow_mock_RED(self):
        """每次调用 _mock_recognition 都必须被 allow_mock 守卫支配。

        演进说明（重要）：
        v1 用子串扫描"源码里不得出现 `return self._mock_recognition`"，
        改写成 `r = self._mock_recognition(); return r` 即可绕过 —— 代理失效。
        v2 用"祖先链上存在引用 allow_mock 的 if"，但**早返回守卫**
        （`if not self.allow_mock: raise` 之后的语句）在 AST 上并不位于 if 内部，
        会把正确实现误判为违规 —— 同样是结构代理，只是错的方向不同。

        v3 直接判定性质本身：**allow_mock 为假时该调用不可达**。
        实现为对所在函数做一次轻量支配分析：
          · 形式 A（嵌套）：调用点位于 `if self.allow_mock:` 分支内；
          · 形式 B（早返回）：调用点位于 `if not self.allow_mock: raise/return`
            之后 —— 该 if 终结了控制流，其后语句仅在 allow_mock 为真时可达。
        """
        tree = ast.parse(_read("ai-inference/app/engine.py"))

        parents = {}
        for node in ast.walk(tree):
            for child in ast.iter_child_nodes(node):
                parents[child] = node

        def _attr_chain(node):
            """返回 attribute 链上的名字集合，用于识别 self.allow_mock。"""
            names = set()
            cur = node
            while isinstance(cur, ast.Attribute):
                names.add(cur.attr)
                cur = cur.value
            if isinstance(cur, ast.Name):
                names.add(cur.id)
            return names

        def _is_not_allow_mock(test):
            return (isinstance(test, ast.UnaryOp)
                    and isinstance(test.op, ast.Not)
                    and "allow_mock" in _attr_chain(test.operand))

        def _is_allow_mock(test):
            return "allow_mock" in _attr_chain(test)

        def _terminates(ifnode):
            """if 分支是否终结控制流（raise / return / continue）。"""
            return any(isinstance(s, (ast.Raise, ast.Return, ast.Continue))
                       for s in ifnode.body)

        def _enclosing_func(node):
            cur = node
            while cur in parents:
                cur = parents[cur]
                if isinstance(cur, (ast.FunctionDef, ast.AsyncFunctionDef)):
                    return cur
            return None

        unguarded = []
        for node in ast.walk(tree):
            if not isinstance(node, ast.Call):
                continue
            if not (isinstance(node.func, ast.Attribute)
                    and node.func.attr == "_mock_recognition"):
                continue

            guarded = False

            # 形式 A：嵌套在 if self.allow_mock: 之内
            cur = node
            while cur in parents:
                cur = parents[cur]
                if isinstance(cur, ast.If) and _is_allow_mock(cur.test):
                    guarded = True
                    break

            # 形式 B：早返回守卫支配
            if not guarded:
                func = _enclosing_func(node)
                if func is not None:
                    guard_end = -1
                    for sub in ast.walk(func):
                        if (isinstance(sub, ast.If)
                                and _is_not_allow_mock(sub.test)
                                and _terminates(sub)
                                and sub.body[-1].lineno < node.lineno):
                            guard_end = max(guard_end, sub.body[-1].lineno)
                    if guard_end > 0 and node.lineno > guard_end:
                        guarded = True

            if not guarded:
                unguarded.append("line %d" % node.lineno)

        self.assertEqual(
            [], unguarded,
            "P0：存在未被 allow_mock 支配的 _mock_recognition 调用（%s）。"
            "静默 fallback 会让伪造结果与真实结果在 API/UI 上完全同形。"
            % unguarded,
        )

    # ---------------- 三、必须有显式降级开关且生产默认关闭 ----------------

    def test_ai_allow_mock_switch_must_exist_and_default_false_RED(self):
        cfg = _read("ai-inference/config.yaml")
        has_switch = "AI_ALLOW_MOCK" in cfg
        self.assertTrue(
            has_switch,
            "P0：ai-inference/config.yaml 中不存在 AI_ALLOW_MOCK 开关。"
            "架构师 §3.5 要求：生产默认 false，模型不可用且开关关闭时返回 503 + 机器可读错误码，"
            "不得静默兜底。",
        )
        # 若存在，则校验默认值为 false
        for line in cfg.splitlines():
            if "AI_ALLOW_MOCK" in line:
                value = line.split(":", 1)[1].strip().strip('"').strip("'").lower()
                self.assertIn(
                    value, ("false", "0", "no"),
                    "P0：AI_ALLOW_MOCK 默认值为 %r，生产必须为 false。" % value,
                )

    # ---------------- 四、必须存在可加载的模型权重 ----------------

    def test_model_weights_must_exist_or_be_waived_RED(self):
        """真实权重必须存在；不存在时必须有一条**具名、有期限**的豁免。

        为什么允许豁免：权重缺失是事实缺口（需要训练数据与算力），不是可以靠
        改几行代码修掉的缺陷。但豁免绝不能是"永久"的 —— 那等价于把这条门禁
        设成 continue-on-error，等于没有门禁。因此豁免必须：
          · 写进机器可读登记册 capability_gaps.json；
          · 含 owner（谁负责）与 expires（何时到期）；
          · 到期后本用例自动重新判负。
        同时，豁免只在"服务已如实声明不可用"时有效：响应 503 + engine 溯源
        + 启动日志告警，即对外不再声称该能力。
        """
        found = []
        for root, _dirs, files in os.walk(AI_ROOT):
            if "node_modules" in root or "__pycache__" in root:
                continue
            for name in files:
                if name.endswith((".pt", ".onnx", ".engine")):
                    found.append(os.path.relpath(os.path.join(root, name), REPO_ROOT))
        if found:
            return  # 真实权重存在，门禁通过

        register = os.path.join(HERE, "capability_gaps.json")
        self.assertTrue(
            os.path.isfile(register),
            "P0：ai-inference 下不存在任何 .pt / .onnx / .engine 权重文件，"
            "且没有豁免登记册 %s。要么提供真实权重，要么登记一条具名、有期限的豁免。"
            % register,
        )

        with open(register, encoding="utf-8") as f:
            data = json.load(f)

        gaps = data.get("gaps") or []
        self.assertTrue(
            gaps, "豁免登记册存在但没有 gaps 条目 —— 空登记册等于静默放行。",
        )

        today = datetime.date.today().isoformat()
        problems = []
        for gap in gaps:
            for field in ("id", "reason", "owner", "expires", "compensating_control"):
                if not str(gap.get(field, "")).strip():
                    problems.append("%s 缺字段 %s" % (gap.get("id", "<no-id>"), field))
            expires = str(gap.get("expires", "")).strip()
            if expires and expires < today:
                problems.append(
                    "%s 的豁免已于 %s 到期（今天 %s）—— 逾期豁免不得继续生效"
                    % (gap.get("id"), expires, today)
                )

        self.assertEqual(
            [], problems,
            "P0：能力缺口豁免登记不合规范 —— %s" % "；".join(problems),
        )

    # ---------------- 五、路由必须真的挂上去 ----------------

    def test_routers_must_be_registered_RED(self):
        """修复前 main.py import 了三个 router 却从未 include_router，
        导致 /api/v1/inference/recognize 恒 404 —— 能力"存在"于代码里却不存在于服务里。
        这条断言锁住"import 了就必须注册"。"""
        # 用 AST 取实际执行的 include_router 调用。
        # 注意：不能用子串扫描"源码里出现 include_router(xxx)"——
        # 把该行注释掉后文本仍然存在，门禁会假绿（变异体 M3 已证明）。
        tree = ast.parse(_read("ai-inference/app/main.py"))

        imported = set()
        for node in ast.walk(tree):
            if isinstance(node, ast.ImportFrom) or isinstance(node, ast.Import):
                for alias in node.names:
                    if alias.asname and alias.asname.endswith("_router"):
                        imported.add(alias.asname)

        registered = set()
        for node in ast.walk(tree):
            if not isinstance(node, ast.Call):
                continue
            func = node.func
            if isinstance(func, ast.Attribute) and func.attr == "include_router":
                for arg in node.args:
                    if isinstance(arg, ast.Name):
                        registered.add(arg.id)

        self.assertTrue(
            imported,
            "未在 main.py 中发现 router 导入，本用例失去意义，请检查实现。",
        )
        missing = sorted(imported - registered)
        self.assertEqual(
            [], missing,
            "P0：main.py 导入了路由但从未注册（%s）—— 被注释掉或漏注册都会命中本条。"
            "未注册的路由对调用方不可达（恒 404）。" % missing,
        )

    # ---------------- 六、模型指标不得硬编码 ----------------

    def test_train_evaluate_must_not_return_hardcoded_metrics_RED(self):
        """/evaluate 曾返回写死的 precision=0.92 / recall=0.89 / mAP_50=0.95。
        未实现的能力必须返回 501，不得给出任何数值。"""
        src = _read("ai-inference/app/endpoints/train.py")
        for literal in ('"mAP_50"', "'mAP_50'", '"precision"', "'precision'"):
            self.assertNotIn(
                literal, src,
                "P0：train.py 仍包含硬编码指标键 %s —— 编造的模型指标。"
                "未实现就应返回 501。" % literal,
            )
        self.assertIn(
            "501", src,
            "P0：train.py 未看到 501 未实现语义；未实现能力必须显式返回 501。",
        )

    # ---------------- 七、健康探针不得撒谎 ----------------

    def test_health_must_reflect_model_state_RED(self):
        """原 /health 无条件返回 healthy，与模型是否加载无关 —— 探针在撒谎。

        同样不使用子串扫描：正确写法 `"status": "healthy" if healthy else "degraded"`
        本身含有 `"status": "healthy"` 这段文本，子串扫描会把修复后的正确实现
        误判为违规（假红）。改为 AST 判定：status 的值必须是**条件表达式**，
        且 HTTP 状态码必须随状态变化（存在 503）。
        """
        tree = ast.parse(_read("ai-inference/app/endpoints/health.py"))

        status_values = []
        for node in ast.walk(tree):
            if isinstance(node, ast.Dict):
                for k, v in zip(node.keys, node.values):
                    if isinstance(k, ast.Constant) and k.value == "status":
                        status_values.append(v)

        self.assertTrue(
            status_values,
            "未在 health.py 中找到 status 字段，本用例失去意义，请检查实现。",
        )
        self.assertTrue(
            any(isinstance(v, ast.IfExp) for v in status_values),
            "P0：health.py 的 status 是常量而非条件表达式 —— 探针会恒报 healthy。"
            "status 必须由模型加载状态推导。",
        )

        src = _read("ai-inference/app/endpoints/health.py")
        self.assertIn(
            "503", src,
            "P0：health.py 在模型未加载时必须返回 503，否则调用方无法感知能力缺失。",
        )


if __name__ == "__main__":
    sys.exit(0 if unittest.main(verbosity=2, exit=False).result.wasSuccessful() else 1)
