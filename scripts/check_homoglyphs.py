#!/usr/bin/env python3
"""Detect homoglyph identifiers in Go source.

# 为什么需要这个

Go 的标识符允许 Unicode 字母。于是 `tо`（第二个字符是西里尔字母 о, U+043E）
和 `to`（纯 ASCII）是**两个不同的变量**，但在任何等宽字体里长得完全一样。
编译器不会警告，code review 看不出来，diff 也看不出来。

这不是假设：S7 的对账测试里真的混进了 35 个西里尔 о，是靠事后逐字节扫描
才发现的。人眼在这件事上不可靠，所以必须交给机器。

# 判定规则

只对**代码区**报警，注释和字符串字面量里的中文/emoji 完全合法，不报。
代码区出现任何非 ASCII 字符 = 一个非 ASCII 标识符 = 几乎肯定是同形字事故
（Go 项目里主动用中文变量名的情况可以忽略；真要用，加 # allow-nonascii 豁免）。

用法:
    python scripts/check_homoglyphs.py [根目录...]
退出码 0 = 干净, 1 = 发现问题。
"""

from __future__ import annotations

import os
import sys
import unicodedata

ALLOW_MARKER = "allow-nonascii"

# 常见同形字 -> ASCII 对照，用于把报错信息说清楚（不是白名单）。
CONFUSABLES = {
    "\u0430": "a", "\u0435": "e", "\u043e": "o", "\u0440": "p",
    "\u0441": "c", "\u0445": "x", "\u0443": "y", "\u0456": "i",
    "\u0405": "S", "\u0408": "J", "\u04bb": "h",
    "\u0391": "A", "\u0392": "B", "\u0395": "E", "\u0396": "Z",
    "\u0397": "H", "\u0399": "I", "\u039a": "K", "\u039c": "M",
    "\u039d": "N", "\u039f": "O", "\u03a1": "P", "\u03a4": "T",
    "\u03a7": "X", "\u03bf": "o",
    "\uff10": "0", "\uff41": "a", "\u00a0": "space",
}


def strip_noncode(src: str) -> str:
    """Blank out comments, string literals and runes, keeping line structure.

    手写状态机而不是用正则：Go 的字符串里可以出现 `//`，注释里可以出现引号，
    正则处理这类嵌套只会得到一个"大部分时候对"的结果——而这个检查的全部价值
    就在于它不能"大部分时候对"。
    """
    out: list[str] = []
    i, n = 0, len(src)
    state = "code"  # code | line_comment | block_comment | str | raw | rune
    while i < n:
        ch = src[i]
        nxt = src[i + 1] if i + 1 < n else ""

        if state == "code":
            if ch == "/" and nxt == "/":
                state, i = "line_comment", i + 2
                out.append("  ")
                continue
            if ch == "/" and nxt == "*":
                state, i = "block_comment", i + 2
                out.append("  ")
                continue
            if ch == '"':
                state, i = "str", i + 1
                out.append(" ")
                continue
            if ch == "`":
                state, i = "raw", i + 1
                out.append(" ")
                continue
            if ch == "'":
                state, i = "rune", i + 1
                out.append(" ")
                continue
            out.append(ch)
            i += 1
            continue

        if state == "line_comment":
            if ch == "\n":
                state = "code"
                out.append("\n")
            else:
                out.append(" ")
            i += 1
            continue

        if state == "block_comment":
            if ch == "*" and nxt == "/":
                state, i = "code", i + 2
                out.append("  ")
                continue
            out.append("\n" if ch == "\n" else " ")
            i += 1
            continue

        if state in ("str", "rune"):
            closer = '"' if state == "str" else "'"
            if ch == "\\":
                out.append("  ")
                i += 2
                continue
            if ch == closer:
                state = "code"
            out.append("\n" if ch == "\n" else " ")
            i += 1
            continue

        # raw string: no escapes, may span lines
        if ch == "`":
            state = "code"
        out.append("\n" if ch == "\n" else " ")
        i += 1

    return "".join(out)


def scan_file(path: str) -> list[str]:
    try:
        src = open(path, encoding="utf-8").read()
    except (UnicodeDecodeError, OSError) as exc:
        return [f"{path}: unreadable ({exc})"]

    raw_lines = src.splitlines()
    problems: list[str] = []
    for lineno, line in enumerate(strip_noncode(src).splitlines(), start=1):
        offenders = [c for c in line if ord(c) > 127]
        if not offenders:
            continue
        original = raw_lines[lineno - 1] if lineno <= len(raw_lines) else ""
        if ALLOW_MARKER in original:
            continue
        detail = ", ".join(
            "U+%04X %s%s"
            % (
                ord(c),
                unicodedata.name(c, "?"),
                " (looks like '%s')" % CONFUSABLES[c] if c in CONFUSABLES else "",
            )
            for c in dict.fromkeys(offenders)
        )
        problems.append(f"{path}:{lineno}: non-ASCII in code: {detail}\n    {original.strip()[:120]}")
    return problems


def main(argv: list[str]) -> int:
    roots = argv[1:] or ["backend"]
    problems: list[str] = []
    scanned = 0
    for root in roots:
        for dirpath, dirnames, filenames in os.walk(root):
            dirnames[:] = [d for d in dirnames if d not in (".git", "vendor", "node_modules")]
            for fn in filenames:
                if fn.endswith(".go"):
                    scanned += 1
                    problems.extend(scan_file(os.path.join(dirpath, fn)))

    if problems:
        print(f"homoglyph check: {len(problems)} problem(s) in {scanned} Go file(s)\n")
        for p in problems:
            print(p)
        print("\nIf a non-ASCII identifier is intentional, append '# allow-nonascii' to that line.")
        return 1

    if scanned == 0:
        # 一个"扫了 0 个文件"的检查会输出和真正通过时几乎一样的绿色结论。
        # 路径写错、目录改名、CI 工作目录变化——任何一种都会让这个检查
        # 悄悄退化成空转，而所有人都以为它还在守着。空扫描是失败。
        print(f"homoglyph check: FAILED — no Go files found under {roots}", file=sys.stderr)
        print("A check that scans nothing must not report success.", file=sys.stderr)
        return 2

    print(f"homoglyph check: clean ({scanned} Go files)")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
