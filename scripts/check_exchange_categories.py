#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""兑换商品分类词表的两端一致性闸门。

为什么需要这个脚本：

`exchange_items.category` / `category_l2` 在库里是自由 varchar，中文名只有一份词表
（backend/internal/model/exchange_category.go）和一个前端副本（后台的 constants.ts
的 ITEM_CATEGORIES / CATEGORY_L2，驱动级联选择器的下拉项）。这两份一旦走散，
就会出现我们已经踩过的坑——前端字典写 creative/eco_bag/stationery/other，
库里存的却是 ART/OFFICE/HOME/LIMITED，一个字都不重合，`categoryLabel('ART')`
查不到就回落，后台商品列表把 ART、KEYCHAIN 原样印给运营。

所以：谁改词表，两边一起改，否则这里报红。

退出码：0 一致 / 1 走散 / 2 解析失败（文件被搬走或格式改了）

用法：
  python scripts/check_exchange_categories.py
  python scripts/check_exchange_categories.py --self-test
"""

from __future__ import annotations

import argparse
import io
import re
import sys

GO_FILE = 'backend/internal/model/exchange_category.go'
TS_FILE = 'frontend-mini-component/src/utils/constants.ts'

# Go: "ART":     "文创周边",
GO_PAIR_RE = re.compile(r'"([A-Z0-9_]+)"\s*:\s*"([^"]+)"')
# TS: { value: 'ART', label: '文创周边' },
TS_PAIR_RE = re.compile(r"\{\s*value:\s*'([A-Z0-9_]+)'\s*,\s*label:\s*'([^']+)'\s*\}")


def _slice_between(text: str, start_marker: str, end_marker: str) -> str:
    """截取 [start_marker, end_marker) 之间的文本；找不到返回空串。"""
    start = text.find(start_marker)
    if start < 0:
        return ''
    start += len(start_marker)
    end = text.find(end_marker, start)
    if end < 0:
        return text[start:]
    return text[start:end]


def parse_go(text: str) -> tuple[dict[str, str], dict[str, str]]:
    l1 = dict(GO_PAIR_RE.findall(_slice_between(text, 'var ExchangeCategoryLabels', '}')))
    l2 = dict(GO_PAIR_RE.findall(_slice_between(text, 'var ExchangeCategoryL2Labels', '}')))
    return l1, l2


def parse_ts(text: str) -> tuple[dict[str, str], dict[str, str]]:
    # 起点必须吃到类型声明之后的 '= [' / '= {'：
    # 用 'export const ITEM_CATEGORIES' 当锚点会撞上 `readonly ItemCategory[]` 里的
    # 那个 ']'，切片当场截空，脚本会误报「TS 词表为空」。
    l1_block = _slice_between(text, 'ITEM_CATEGORIES: readonly ItemCategory[] = [', ']')
    l2_block = _slice_between(text, 'CATEGORY_L2: CategoryL2Group = {', '\n}\n')
    l1 = dict(TS_PAIR_RE.findall(l1_block))
    l2 = dict(TS_PAIR_RE.findall(l2_block))
    return l1, l2


def compare(go: tuple[dict[str, str], dict[str, str]], ts: tuple[dict[str, str], dict[str, str]]) -> list[str]:
    problems: list[str] = []
    for label, g, t in (('一级类目', go[0], ts[0]), ('二级类目', go[1], ts[1])):
        if not g:
            problems.append(f'{label}：Go 词表解析为空（文件结构变了？）')
            continue
        if not t:
            problems.append(f'{label}：TS 词表解析为空（文件结构变了？）')
            continue
        for code in sorted(set(g) - set(t)):
            problems.append(f'{label}：Go 有「{code}（{g[code]}）」而 TS 没有')
        for code in sorted(set(t) - set(g)):
            problems.append(f'{label}：TS 有「{code}（{t[code]}）」而 Go 没有')
        for code in sorted(set(g) & set(t)):
            if g[code] != t[code]:
                problems.append(f'{label}：{code} 的中文名不一致 —— Go「{g[code]}」/ TS「{t[code]}」')
    return problems


def self_test() -> int:
    """正例（一致）/ 反例（缺项、错名）双控制，确保比对逻辑本身不是摆设。"""
    go = ({'ART': '文创周边', 'HOME': '家居生活'}, {'KEYCHAIN': '钥匙扣'})
    ts_same = ({'ART': '文创周边', 'HOME': '家居生活'}, {'KEYCHAIN': '钥匙扣'})
    ts_missing = ({'ART': '文创周边'}, {'KEYCHAIN': '钥匙扣'})
    ts_renamed = ({'ART': '文创', 'HOME': '家居生活'}, {'KEYCHAIN': '钥匙扣'})

    checks = [
        ('正例：两端一致', compare(go, ts_same) == []),
        ('反例 1：TS 少一个一级码', any('Go 有' in p for p in compare(go, ts_missing))),
        ('反例 2：同码不同名', any('中文名不一致' in p for p in compare(go, ts_renamed))),
        ('反例 3：空词表判失败', any('解析为空' in p for p in compare(go, ({}, {})))),
    ]
    ok = True
    for name, passed in checks:
        print(('PASS' if passed else 'FAIL') + f'({name})')
        ok = ok and passed
    print('self-test OK' if ok else 'self-test FAILED')
    return 0 if ok else 1


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument('--self-test', action='store_true')
    args = ap.parse_args()
    if args.self_test:
        return self_test()

    try:
        with io.open(GO_FILE, 'r', encoding='utf-8') as f:
            go_text = f.read()
        with io.open(TS_FILE, 'r', encoding='utf-8') as f:
            ts_text = f.read()
    except OSError as e:
        print(f'读取失败：{e}', file=sys.stderr)
        return 2

    go = parse_go(go_text)
    ts = parse_ts(ts_text)
    problems = compare(go, ts)

    print(f'Go 词表：一级 {len(go[0])} 条 / 二级 {len(go[1])} 条')
    print(f'TS 词表：一级 {len(ts[0])} 条 / 二级 {len(ts[1])} 条')

    if problems:
        print('\n两端词表已走散：')
        for p in problems:
            print(f'  - {p}')
        return 1

    print('两端词表一致：码与中文名逐条对齐。')
    return 0


if __name__ == '__main__':
    sys.exit(main())
