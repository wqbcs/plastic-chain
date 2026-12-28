#!/usr/bin/env python3
"""文档 Git 引用可验证性检查器。

为什么需要它
------------
2026-10-02 体检证实：本仓库**对象库已损毁**——

    git count-objects -v   -> count 22, in-pack 0, packs 0
    git fsck              -> 大量 refs 报 invalid sha1 pointer（对象缺失）
    git rev-list --count master -> 4（真实历史重建前的旧史已不存在）

即：旧迭代对象**早已不存在**，此前所有对外声称的 "r*/s* 里程碑 tag、提交号"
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

因此 `--self-test` 提供五组对照，全部必须成立，任一不符即 exit 1：

  正对照 1：反引号内一个必然不存在的哈希 —— 必须被判定为"不可验证"；
  正对照 2：**中文散文里裸写的短哈希**（"本组件的修复见提交 af1e0d9c3b7a5912"）
            —— 必须被捕获。此对照是 2026-10-02 红路径演练的直接产物：
            演练时人工植入的假哈希**未被原版扫描器发现**，证明覆盖面有真实缺口；
            这个缺口被就地转化为永久自检项，而非写进"已知限制"里了事。
  正对照 3：行内出现 refs/tags/ 或 /tree/ 路径形式的引用 —— 必须被捕获；
  负对照 1：普通句子中一段无 Git 上下文的十六进制串 —— 必须被忽略（不无差别误报）；
  负对照 2：大于 40 位的十六进制串（如 sha256 摘要）—— 不得被当作 Git 短哈希截断匹配。

此外，若扫描到的 Markdown 文件数为 0，同样直接报错退出 —— 空扫描通过比不检查更危险。
"""

from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys
from typing import Dict, Set, Tuple

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(SCRIPT_DIR)

EXCLUDE_DIRS = {".git", ".workbuddy", "node_modules", "塑链_ci", "dist", "coverage", "vendor", "tmp"}
# tmp/ 为什么排除：那里面是引入的上游开源工程（如 nanodet 的 demo_mnn/README.md），
# 它们的 `/tree/master/MNN` 指向 GitHub 上游仓库，不是本项目的文档承诺。
# 把第三方 README 算进「本仓库不可验证引用」，只会让真问题被假阳性淹没。

HEX_RE = re.compile(r"(?<![0-9a-fA-F])[0-9a-f]{7,40}(?![0-9a-fA-F])")
TAG_RE = re.compile(r"\b(?:r\d{1,2}|s\d{1,3}|v\d+(?:\.\d+)+)-[a-z0-9][a-z0-9-]{2,}\b")
REFPATH_RE = re.compile(r"refs/(?:heads|tags)/[A-Za-z0-9._/-]+|/(?:tree|commit)/[0-9a-fA-Za-z._/-]+")
FULL_SHA_LEN = 40

# 中文语境同样算「明确的引用表述」。
# 2026-10-02 红路径演练证明：只认英文关键词会漏掉中文散文里裸写的哈希。
CONTEXT_KEYWORDS = (
    "commit", "sha", "rev", "revision", "hash", "merge", "cherry-pick",
    "revert", "refs/", "/tree/", "/commit/", "tag", "tagv",
    "提交", " Merge ", "哈希", "散列", "版本号", "基线", "还原", "拣选", "里程碑",
)

# 自证用：必然不存在的 40 位哈希（哈希空间上不可能撞上真实对象）
POS_CONTROL_1 = "0000dead0000dead0000dead0000dead0000dead"
# 自证用：必定不存在的校正文案（反引号包裹）
POS_CONTROL_2 = "beefcafe1234567890abcdef1234567890abcdef"
# 自证用：中文散文里裸写、无反引号、纯裸写的短哈希（红路径演练复刻）
POS_CONTROL_BARE_CN = "本组件的修复见提交 af1e0d9c3b7a5912，请据此回溯。"
POS_CONTROL_BARE_CN_TOKEN = "af1e0d9c3b7a5912"
# 自证用：refs/tags/<name> 形式的引用
POS_CONTROL_REFPATH = "refs/tags/r99-nonexistent-tag-xyz"
# 负对照：普通叙述，无 Git 上下文，不得误报
NEG_CONTROL = "the checksum a1b2c3d4e5f60718 was recorded in the log line"
NEG_CONTROL_TOKEN = "a1b2c3d4e5f60718"
# 负对照 2：sha256 摘要（>40 位）——不得被当作 Git 短哈希截断匹配
NEG_CONTROL_LONG = "摘要值 " + "9f" * 32 + " 记录在数据字典中。"
NEG_CONTROL_LONG_TOKEN = "9f" * 32


def ev_agnostic_keywords_in(line_l: str) -> str | None:
    """返回命中 KEYWORDS 上下文的行内容；未命中返回空串。空行 → None。"""
    stripped = line_l.strip()
    if not stripped:
        return None
    return stripped if any(k.strip().lower() in line_l for k in CONTEXT_KEYWORDS) else ""


def is_sha_context(line: str, tok: str, start: int, end: int) -> bool:
    """仅在「看起来是刻意的 Git 引用」时才采纳该哈希。"""
    line_l = line.lower()

    # 1) 满 40 位十六进制：不予宽限，一律当作引用
    #    （逻辑：文档里不应该出现既非 commit 又长得像 40 位 hash 的裸串）
    if len(tok) == FULL_SHA_LEN:
        return True

    # 2) 整行（同一引用所在行）出现引用关键词，中英文皆认
    #    2026-10-02 起，裸写在中文散文里的短哈希也照抓不误。
    ctx = ev_agnostic_keywords_in(line_l)
    if ctx:
        return True

    # 3) 贴身 Nbsp 上下文：`xxx`、@xxx、refs/tags/... 之类
    before = line[max(0, start - 24):start]
    after = line[end:end + 12]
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


def scan(root: str) -> Tuple[Dict[str, Set[str]], Dict[str, Set[str]], Dict[str, Set[str]], int]:
    """返回 (tag_hits, sha_hits, refpath_hits, files_scanned)：token -> 出现该 token 的文件列表。"""
    tag_hits: Dict[str, Set[str]] = {}
    sha_hits: Dict[str, Set[str]] = {}
    refpath_hits: Dict[str, Set[str]] = {}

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
            for m in REFPATH_RE.finditer(line):
                refpath_hits.setdefault(m.group(0), set()).add(rel)
            for m in HEX_RE.finditer(line):
                tok = m.group(0)
                if is_sha_context(line, tok, m.start(), m.end()):
                    sha_hits.setdefault(tok, set()).add(rel)
    return tag_hits, sha_hits, refpath_hits, len(files)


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

    tag_hits, sha_hits, refpath_hits, file_count = scan(ROOT)

    # 铁律：空扫描必须报错，不能"通过"
    if file_count == 0:
        print("ERROR: 未扫描到任何 Markdown 文件 —— 空扫描通过比不检查更危险。", file=sys.stderr)
        return 1

    missing: list = []

    print("=" * 62)
    print("Git 引用可验证性报告")
    print("=" * 62)
    print(f"扫描 Markdown 文件数: {file_count}")

    for name, hits in (
        ("tag 名", tag_hits),
        ("短 SHA 引用", sha_hits),
        ("refs/tags/... 等引用路径", refpath_hits),
    ):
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
    """自证扫描器覆盖面：三个正对照必被捕获，两个负对照必被忽略。"""
    import tempfile

    print("=" * 62)
    print("自证覆盖面 (self-test)")
    print("=" * 62)
    ok = True

    with tempfile.TemporaryDirectory() as tmp:
        pos = os.path.join(tmp, "positive.md")
        with open(pos, "w", encoding="utf-8") as fh:
            fh.write(f"历史基线 commit `{POS_CONTROL_1}` 已归档。\n")
            fh.write(f"另一处 `{POS_CONTROL_2}` 同样不存在。\n")
            # 2026-10-02 红路径演练复刻：中文散文裸写短哈希，无反引号
            fh.write(POS_CONTROL_BARE_CN + "\n")
            # refs/tags/<name> 形式
            fh.write(f"详见 {POS_CONTROL_REFPATH} 的定义。\n")
        neg = os.path.join(tmp, "negative.md")
        with open(neg, "w", encoding="utf-8") as fh:
            fh.write(f"{NEG_CONTROL}\n")
            fh.write(NEG_CONTROL_LONG + "\n")

        tag_hits, sha_hits, refpath_hits, n = scan(tmp)
        if n != 2:
            print(f"FAIL: 自证目录应扫到 2 个文件，实际 {n}")
            ok = False

        for label, token in (
            ("正对照 1（反引号包裹）", POS_CONTROL_1),
            ("正对照 2（反引号包裹）", POS_CONTROL_2),
            ("正对照 3（中文散文裸写，红路径演练产物）", POS_CONTROL_BARE_CN_TOKEN),
        ):
            if token in sha_hits:
                print(f"PASS({label}): 不可验证哈希 {token[:12]}… 被正确捕获")
            else:
                print(f"FAIL({label}): 刻意构造的不可验证哈希 {token[:12]}… 未被捕获"
                      " —— 扫描器已失效，请勿信任其输出")
                ok = False

        if POS_CONTROL_REFPATH in refpath_hits:
            print("PASS(正对照 4): refs/tags/... 引用路径被正确捕获")
        else:
            print("FAIL(正对照 4): refs/tags/... 引用路径未被捕获 —— 扫描器已失效")
            ok = False

        flagged = [t for t in sha_hits if t.startswith(NEG_CONTROL_TOKEN[:8])]
        if flagged:
            print(f"FAIL(负对照 1): 普通叙述中的十六进制串被误判为引用 -> {flagged}")
            ok = False
        else:
            print("PASS(负对照 1): 无 Git 上下文的十六进制串未被误报")

        flagged_long = [t for t in sha_hits if t in NEG_CONTROL_LONG_TOKEN or len(t) > 40]
        if flagged_long:
            print(f"FAIL(负对照 2): sha256 摘要被截断成短哈希 -> {flagged_long}")
            ok = False
        else:
            print("PASS(负对照 2): sha256 摘要未被误当 Git 短哈希")

    print("=" * 62)
    if ok:
        print("self-test OK: 扫描器覆盖面自证通过。")
        return 0
    print("self-test FAILED: 请勿信任本脚本的输出。", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
