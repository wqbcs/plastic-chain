#!/usr/bin/env python
# -*- coding: utf-8 -*-
"""Go 变异测试台（mutation testing harness）。

为什么要有这个东西
------------------
覆盖率只能证明"这行代码被执行过"，不能证明"这行代码错了会有测试红"。
一个断言恒真的测试同样能把覆盖率刷上去 —— 这就是假绿。变异测试的做法是
主动往源码里注入一个缺陷（mutant），再跑测试：

    测试变红  = mutant 被杀死（KILLED）  → 断言真的抓得住这个缺陷
    测试仍绿  = mutant 存活（SURVIVED）  → 存在盲区，或该处代码不承载任何语义

纪律（与项目其他检查脚本一致）：
  * **扫不到东西的检查必须报失败**。mutant 的 old 片段在目标文件里出现次数
    必须恰好为 1；出现 0 次说明源码已漂移、该 mutant 从未真正生效，
    出现多次说明替换有歧义。二者都以 exit 2 结束，绝不静默跳过。
  * 基线必须先绿。基线不通过时变异结果毫无意义，直接 exit 2。
  * 无论中途发生什么，源码必须在 finally 中还原（备份在同目录，失败可手工恢复）。

用法
----
    python scripts/mutation_go.py --spec scripts/mutation_specs/certseal.json
    python scripts/mutation_go.py --spec ... --min-kill-rate 0.9

退出码
------
    0  必杀 mutant 全部被杀死
    1  存在存活的必杀 mutant
    2  规格错误 / 基线未通过 / 片段未命中 / 还原失败
"""

from __future__ import annotations

import argparse
import io
import json
import os
import subprocess
import sys
import time
from typing import Any, Dict, List

BACKUP_SUFFIX = ".mutation_backup"


def die(msg: str) -> "NoReturn":  # type: ignore[valid-type]
    sys.stderr.write("FATAL: %s\n" % msg)
    sys.exit(2)


def load_spec(path: str) -> Dict[str, Any]:
    with io.open(path, "r", encoding="utf-8") as fh:
        spec = json.load(fh)
    for key in ("module_dir", "package", "mutants"):
        if key not in spec:
            die("规格缺少必填字段 %s：%s" % (key, path))
    if not isinstance(spec["mutants"], list) or not spec["mutants"]:
        die("规格的 mutants 必须是非空列表：%s" % path)
    seen = set()
    for m in spec["mutants"]:
        for key in ("id", "file", "old", "new"):
            if key not in m:
                die("mutant 缺少必填字段 %s：%r" % (key, m))
        if m["id"] in seen:
            die("mutant id 重复：%s" % m["id"])
        seen.add(m["id"])
        if m["old"] == m["new"]:
            die("mutant %s 的 old 与 new 相同，注入后什么都不变" % m["id"])
    return spec


def run_go_test(module_dir: str, package: str) -> "subprocess.CompletedProcess[str]":
    return subprocess.run(
        ["go", "test", package],
        cwd=module_dir,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
        encoding="utf-8",
        errors="replace",
    )


def apply_mutant(module_dir: str, mutant: Dict[str, Any]) -> str:
    """把 mutant 写进源码，返回备份文件路径。"""
    target = os.path.join(module_dir, mutant["file"])
    if not os.path.isfile(target):
        die("mutant %s 的目标文件不存在：%s" % (mutant["id"], target))
    with io.open(target, "r", encoding="utf-8") as fh:
        src = fh.read()

    hits = src.count(mutant["old"])
    if hits != 1:
        die(
            "mutant %s 的 old 片段在 %s 中出现 %d 次（必须恰好 1 次）。"
            "出现 0 次 = 源码已漂移、该 mutant 从未生效；出现多次 = 替换有歧义。"
            % (mutant["id"], mutant["file"], hits)
        )

    backup = target + BACKUP_SUFFIX
    if os.path.exists(backup):
        die("备份文件已存在（上一次运行异常退出，请检查后再跑）：%s" % backup)
    with io.open(backup, "w", encoding="utf-8") as fh:
        fh.write(src)

    with io.open(target, "w", encoding="utf-8") as fh:
        fh.write(src.replace(mutant["old"], mutant["new"], 1))
    return backup


def restore(backup: str, target: str) -> None:
    with io.open(backup, "r", encoding="utf-8") as fh:
        src = fh.read()
    with io.open(target, "w", encoding="utf-8") as fh:
        fh.write(src)
    os.remove(backup)


def main() -> int:
    ap = argparse.ArgumentParser(description="Go 变异测试台")
    ap.add_argument("--spec", required=True, help="mutant 规格 JSON 路径")
    ap.add_argument("--min-kill-rate", type=float, default=1.0,
                    help="必杀 mutant 的最低击杀率，默认 1.0（一个都不许活）")
    ap.add_argument("--go", default="go", help="go 可执行文件路径")
    args = ap.parse_args()

    spec = load_spec(args.spec)
    module_dir = spec["module_dir"]
    package = spec["package"]
    if not os.path.isdir(module_dir):
        die("module_dir 不存在：%s" % module_dir)

    print("== 变异测试：%s (%s) ==" % (package, module_dir))
    print("mutant 数量：%d" % len(spec["mutants"]))

    # ---------- 基线：必须先绿 ----------
    t0 = time.time()
    base = run_go_test(module_dir, package)
    print("基线耗时 %.1fs" % (time.time() - t0))
    if base.returncode != 0:
        sys.stdout.write(base.stdout or "")
        die("基线测试未通过。基线不绿时变异结果毫无意义，先修测试。")
    print("基线：通过\n")

    results: List[Dict[str, Any]] = []
    for m in spec["mutants"]:
        must_kill = bool(m.get("must_kill", True))
        target = os.path.join(module_dir, m["file"])
        backup = apply_mutant(module_dir, m)
        try:
            t0 = time.time()
            proc = run_go_test(module_dir, package)
            elapsed = time.time() - t0
            killed = proc.returncode != 0
            # 编译失败 ≠ 被测试杀死。mutant 若让包编译不过，go test 同样返回
            # 非 0，会被误判为 KILLED —— 那是假击杀。必须单独识别并判负。
            build_error = killed and "[build failed]" in (proc.stdout or "")
            results.append({
                "id": m["id"],
                "killed": killed,
                "build_error": build_error,
                "must_kill": must_kill,
                "why": m.get("why", ""),
                "note": m.get("note", ""),
                "elapsed": elapsed,
                "output": proc.stdout or "",
            })
            if build_error:
                verdict = "BUILDERR"
            else:
                verdict = "KILLED  " if killed else "SURVIVED"
            flag = "" if (killed and not build_error) == must_kill else "  <== 与预期不符"
            print("  [%s] %-12s %.1fs%s" % (verdict, m["id"], elapsed, flag))
        finally:
            # 无论测试是否崩、脚本是否抛异常，源码都必须还原。
            try:
                restore(backup, target)
            except Exception as exc:  # pragma: no cover
                die("还原 %s 失败：%s（备份仍在 %s）" % (target, exc, backup))

    # ---------- 汇总 ----------
    must = [r for r in results if r["must_kill"]]
    optional = [r for r in results if not r["must_kill"]]
    # 只有"测试真的变红"才算击杀；编译失败是 mutant 规格本身有问题。
    killed_must = [r for r in must if r["killed"] and not r.get("build_error")]
    broken = [r for r in results if r.get("build_error")]
    rate = (len(killed_must) / float(len(must))) if must else 1.0

    print("\n== 汇总 ==")
    print("必杀 mutant：%d，击杀 %d，击杀率 %.1f%%" %
          (len(must), len(killed_must), rate * 100.0))

    survivors = [r for r in must if not r["killed"]]
    if survivors:
        print("\n存活（测试盲区，必须补测试或说明）：")
        for r in survivors:
            print("  - %s：%s" % (r["id"], r["why"]))
            tail = "\n".join((r["output"] or "").splitlines()[-15:])
            if tail.strip():
                print("      测试输出尾部：\n        " + tail.replace("\n", "\n        "))

    if optional:
        print("\n非必杀 mutant（存活属预期，用于暴露冗余/无效代码）：")
        for r in optional:
            print("  - %s：%s %s" % (r["id"], "被杀死" if r["killed"] else "存活",
                                     ("（" + r["note"] + "）") if r["note"] else ""))

    if broken:
        print("\n编译失败的 mutant（规格有误，必须修正后重跑；不计入击杀率）：")
        for r in broken:
            print("  - %s" % r["id"])
            tail = "\n".join((r["output"] or "").splitlines()[-8:])
            if tail.strip():
                print("      " + tail.replace("\n", "\n      "))
        print("\n判定：不通过（存在无法编译的 mutant 规格）")
        return 2

    if rate + 1e-9 < args.min_kill_rate:
        print("\n判定：不通过（击杀率 %.1f%% < 要求 %.1f%%）" % (rate * 100.0, args.min_kill_rate * 100.0))
        return 1

    print("\n判定：通过（击杀率 %.1f%% ≥ 要求 %.1f%%）" % (rate * 100.0, args.min_kill_rate * 100.0))
    return 0


if __name__ == "__main__":
    sys.exit(main())
