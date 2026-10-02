#!/usr/bin/env python3
"""文档 Git 引用可验证性检查器。

为什么需要它
------------
2026-10-02 体检证实：本仓库**对象库已损毁**——

    git count-objects -v   -> count 22, in-pack 0, packs 0
    git fsck              -> 大量 refs 报 invalid sha1 pointer（对象缺失）
    git ls-tree master    -> 仅 2 个条目

即：历史迭代对象**早已不存在**，此前所有对外声称的 "r*/s* 里程碑 tag、提交号"
都无法 checkout，属于不可验证引用。而项目文档（含交付总结、赛事材料）仍在大量
引用它们作为"已完成"的证据。

这与三轮独立审计得出的同一类病根完全一致：**缺陷不是"没做"，而是"声称做了但证据不可核"**。
因此固化为本检查器：任何文档里指向不存在对象的引用，必须在 CI 里被发现、被绊住。

用法
----
    python scripts/check_git_refs.py                 # 报告模式，永远 exit 0
    python scripts/check_git_refs.py --strict        # CI 模式，存在不可验证引用 exit 1
    python scripts/check_git_refs.py --self-test     # 自证覆盖面（含正负对照）

扫描器覆盖面自证（重要，本项目铁律）
------------------------------------
本项目的教训：第一版 contract 脚本只匹配 `http.get(` 漏掉 `api.get(`，一度得出
"后台端点全部命中"的错误结论。**任何"扫描得出零缺陷"的结论，必须先自证扫描器没瞎。**

因此 `--self-test` 提供两组对照：
  - 正对照：反引号内一个必然不存在的哈希 —— 必须被判定为"不可验证"（证明真能查到）；
  - 负对照：普通句子中一段无 Git 上下文的十六进制串 —— 必须被忽略（证明不会无差别误报）。
任一不符即 exit 1：宁可报错，也不能让一个"什么都扫不到"的检查假装通过。

此外，若扫描到的 Markdown 文件数为 0，同样直接报错退出 —— 空扫描通过比不检查更危险。
"""

from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys
import tempfile
from typing import Dict, Set

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(SCRIPT_DIR)

EXCLUDE_DIRS = {".git", ".workbuddy", "node_modules", "塑链_ci", "dist", "coverage", "vendor"}

HEX_RE = re.compile(r"(?<![0-9a-fA-F])[0-9a-f]{7,40}(?![0-9a-fA-F])")
TAG_RE = re.compile(r"\b(?:r\d{1,2}|s\d{1,3}|v\d+(?:\.\d+)+)-[a-z0-9][a-z0-9-]{2,}\b")

CONTEXT_KEYWORDS = ("commit", "sha", "rev", "hash", "merge", "cherry-pick", "revert")

# 自证用：必然不存在的 40 位哈希（哈希空间上不可能撞上真实对象）
POS_CONTROL = "0000dead0000dead0000dead0000dead0000dead"
# 自证用：普通叙述中的十六进制串，无 Git 上下文，不得被误判为引用
NEG_CONTROL = "the checksum a1b2c3d4e5f60718 was recorded in the log line"


def is_sha_context(line: str, start: int, end: int) -> bool:
    """仅在"看起来是刻意的 Git 引用"时才采纳该哈希，避免代码块误报。"""
    before = line[max(0, start - 24):start]
    after = line[end:end + 12]
    before_l = before.lower()
    if any(k in before_l for k in CONTEXT_KEYWORDS):
        return True
    if before.rstrip().endswith("@"):
        return True
    if "`" in before[-3:] or "`" in after[:3]:
        return True
    return False


def collect_md_files(root: str) -> list:
    found = []
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in EXCLUDE_DIRS]
        for fn in filenames:
            if fn.lower().endswith(".md"):
                found.append(os.path.join(dirpath, fn))
    return found


def scan(root: str) -> tuple:
    """返回 (tag_hits, sha_hits, files_scanned)。"""
    tag_hits: Dict[str, Set[str]] = {}
    sha_hits: Dict[str, Set[str]] = {}

    files = collect_md_files(root)
    for path in files:
        try:
            with open(path, "r", encoding="utf-8", errors="ignore") as fh:
                lines = fh.readlines()
        except OSError:
            continue
        rel = os.path.relpath(path, root)
        for line in lines:
            for m in TAG_RE.finditer(line):
                tag_hits.setdefault(m.group(0), set()).add(rel)
            for m in HEX_RE.finditer(line):
                if is_sha_context(line, m.start(), m.end()):
                    sha_hits.setdefault(m.group(0), set()).add(rel)
    return tag_hits, sha_hits, len(files)


def obj_exists(git_dir: str, token: str) -> bool:
    proc = subprocess.run(
        ["git", "cat-file", "-e", token],
        cwd=git_dir, capture_output=True, text=True,
    )
    return proc.returncode == 0


def main() -> int:
    parser = argparse.ArgumentParser(description="检查文档中 Git 引用的可验证性")
    parser.add_argument("--strict", action="store_true", help="发现不可验证引用时 exit 1")
    parser.add_argument("--self-test", action="store_true", help="自证扫描器覆盖面")
    args = parser.parse_args()

    if args.self_test:
        return self_test()

    tag_hits, sha_hits, file_count = scan(ROOT)

    # 铁律：空扫描必须报错，不能"通过"
    if file_count == 0:
        print("ERROR: 未扫描到任何 Markdown 文件 —— 空扫描通过比不检查更危险。", file=sys.stderr)
        return 1

    missing = []

    print("=" * 62)
    print("Git 引用可验证性报告")
    print("=" * 62)
    print(f"扫描 Markdown 文件数: {file_count}")

    for name, hits in (("tag 名", tag_hits), ("短 SHA 引用", sha_hits)):
        bad = [t for t in hits if not obj_exists(ROOT, t)]
        missing.extend(bad)
        print(f"\n--- {name} ---")
        print(f"  独有引用: {len(hits)}   可验证: {len(hits) - len(bad)}   不可验证: {len(bad)}")
        for token in sorted(bad)[:20]:
            files = sorted(hits[token])
            preview = ", ".join(files[:3]) + (" ..." if len(files) > 3 else "")
            print(f"  UNVERIFIABLE  {token}   <- {preview}")

    print("\n" + "=" * 62)
    print(f"不可验证引用合计: {len(missing)}")
    print("=" * 62)

    if not missing:
        print("OK: 未发现指向不存在对象的引用。")
        return 0

    if args.strict:
        print(f"FAIL(--strict): {len(missing)} 处引用无法 git cat-file 解析。", file=sys.stderr)
        print("这些引用不可作为交付证据；请标记失效或移除后重跑。", file=sys.stderr)
        return 1

    print("提示: 以上引用不可作为交付证据。加 --strict 可让 CI 绊住。")
    return 0


def self_test() -> int:
    """自证扫描器覆盖面：正对照必被捕获，负对照必被忽略。"""
    print("=" * 62)
    print("自证覆盖面 (self-test)")
    print("=" * 62)
    ok = True

    with tempfile.TemporaryDirectory() as tmp:
        pos = os.path.join(tmp, "positive.md")
        neg = os.path.join(tmp, "negative.md")
        # 正对照：刻意写成 Git 引用语境（反引号）
        with open(pos, "w", encoding="utf-8") as fh:
            fh.write(f"历史基线 commit `{POS_CONTROL}` 已归档。\n")
        # 负对照：普通叙述，无 Git 上下文，不得误报
        with open(neg, "w", encoding="utf-8") as fh:
            fh.write(f"{NEG_CONTROL}\n")

        tag_hits, sha_hits, n = scan(tmp)
        if n != 2:
            print(f"FAIL: 自证目录应扫到 2 个文件，实际 {n}")
            ok = False

        if POS_CONTROL not in sha_hits:
            print("FAIL(正对照): 刻意构造的不可验证哈希未被捕获 —— 扫描器可能失效")
            ok = False
        else:
            print("PASS(正对照): 不可验证哈希被正确捕获")

        flagged_neg = [t for t in sha_hits if t.startswith("a1b2c3d4")]
        if flagged_neg:
            print(f"FAIL(负对照): 普通叙述中的十六进制串被误判为引用 -> {flagged_neg}")
            ok = False
        else:
            print("PASS(负对照): 无 Git 上下文的十六进制串未被误报")

    print("=" * 62)
    if ok:
        print("self-test OK: 扫描器覆盖面自证通过。")
        return 0
    print("self-test FAILED: 请勿信任本脚本的输出。", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
