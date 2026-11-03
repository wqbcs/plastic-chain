#!/usr/bin/env python3
"""生成数据集 Markdown 统计（含长尾分布与类别不均衡提示）。

为什么单独出统计
----------------
校验器回答"数据能不能用"，统计回答"数据够不够、偏不偏"。4 类 MVP 的失败模式
通常不是框画错，而是某一类只有几十个实例、或者小目标占比九成 —— 这两种情况
训练仍然会"收敛"，但验收必挂。统计必须在校验通过之后生成，数字才可信。

输出
----
    exports/dataset-stats.md（默认），包含：概览、每类实例/覆盖、类别不均衡、
    框面积长尾、每图框数分布、切分分布。

阈值
----
    IMBALANCE_WARN = 3.0    最多/最少类实例比超过 3× 提示长尾
    PER_CLASS_MIN = 1000    4 类 MVP 每类建议下限（ADR-029 口径），低于则列缺口
    SMALL_RATIO_WARN = 0.5  某类小目标（<32² 像素）占比过半 → 提示

用法
----
    python ai-inference/dataset/stats.py --root ai-inference/dataset
    python ai-inference/dataset/stats.py --root ai-inference/dataset --out -
"""

from __future__ import annotations

import argparse
import sys
from pathlib import Path
from typing import TextIO

try:
    from .validate import CLASS_NAMES, validate_dataset
except ImportError:
    from validate import CLASS_NAMES, validate_dataset

IMBALANCE_WARN = 3.0
PER_CLASS_MIN = 1000
SMALL_RATIO_WARN = 0.5


def render_markdown(stats: dict, root: Path) -> str:
    images = stats["images"]
    anns = stats["annotations"]
    per_instances = anns["per_class_instances"]
    per_images = anns["per_class_images"]
    total = anns["total"] or 1

    lines: list[str] = []
    add = lines.append
    add("# 4 类塑料检测数据集统计")
    add("")
    add("> 由 `ai-inference/dataset/stats.py` 生成；数据经 `validate.py` 校验通过后才输出。")
    add("")
    add(f"- 数据集根：`{root}`")
    add(f"- 类别白名单：{' / '.join(CLASS_NAMES)}")
    add("")
    add("## 概览")
    add("")
    add("| 指标 | 值 |")
    add("|------|----|")
    add(f"| 图片总数 | {images['total']} |")
    add(f"| 有标注图片 | {images['with_annotations']} |")
    add(f"| 无标注图片（负样本） | {images['without_annotations']} |")
    add(f"| 标注框总数 | {anns['total']} |")
    add(f"| 平均每张有标注图框数 | {(anns['total'] / images['with_annotations']):.2f} |"
        if images["with_annotations"] else "| 平均每张有标注图框数 | 0（无标注） |")
    add("")

    add("## 每类实例与图片覆盖")
    add("")
    add("| 类别 | 实例数 | 占标注比 | 覆盖图片数 | 小目标(<32²) | 中目标(32²–96²) | 大目标(≥96²) |")
    add("|------|--------|----------|------------|--------------|-----------------|--------------|")
    for name in CLASS_NAMES:
        area = anns["area_buckets"][name]
        instances = per_instances[name]
        add(
            f"| {name} | {instances} | {instances / total * 100:.1f}% | {per_images[name]} | "
            f"{area['small']} | {area['medium']} | {area['large']} |"
        )
    add("")

    add("## 类别不均衡（长尾）")
    add("")
    nonzero = [v for v in per_instances.values() if v > 0]
    if not nonzero:
        add("- 无标注实例，无法评估不均衡（先补标）。")
    else:
        low_name = min(CLASS_NAMES, key=lambda n: per_instances[n])
        high_name = max(CLASS_NAMES, key=lambda n: per_instances[n])
        ratio = per_instances[high_name] / max(per_instances[low_name], 1)
        add(f"- 实例最多：{high_name}（{per_instances[high_name]}）；最少：{low_name}（{per_instances[low_name]}）。")
        add(f"- 最长/最短比：{ratio:.1f}×（提示阈值 {IMBALANCE_WARN:.1f}×）。")
        if ratio >= IMBALANCE_WARN:
            add(f"- **长尾提示**：比例超过 {IMBALANCE_WARN:.1f}×，loss 会被多数类主导；"
                "应补标少数类或按类加权采样，并在验收时逐类看 mAP（不看宏平均掩盖）。")
        for name in CLASS_NAMES:
            if per_instances[name] == 0:
                add(f"- **{name} 实例数为 0**：该类不可训练，MVP 验收必然不达标。")
        add("")
        add(f"每类建议下限 {PER_CLASS_MIN} 实例（ADR-029 4 类 MVP 口径）。当前缺口：")
        add("")
        add("| 类别 | 当前 | 距下限 |")
        add("|------|------|--------|")
        for name in CLASS_NAMES:
            gap = max(PER_CLASS_MIN - per_instances[name], 0)
            add(f"| {name} | {per_instances[name]} | {gap} |")
    add("")

    add("## 小目标占比（按类）")
    add("")
    add("| 类别 | 小目标占比 | 判定 |")
    add("|------|------------|------|")
    for name in CLASS_NAMES:
        area = anns["area_buckets"][name]
        count = sum(area.values())
        ratio = area["small"] / count if count else 0.0
        verdict = "偏高（416 输入下小目标召回风险）" if ratio >= SMALL_RATIO_WARN and count else "正常" if count else "无实例"
        add(f"| {name} | {ratio * 100:.1f}% | {verdict} |")
    add("")

    add("## 每图框数分布")
    add("")
    add("| 每图框数 | 图片数 |")
    add("|----------|--------|")
    for bucket, count in anns["boxes_per_image"].items():
        add(f"| {bucket} | {count} |")
    add("")

    add("## 切分分布")
    add("")
    if stats.get("splits"):
        add("| 集合 | 图片数 |")
        add("|------|--------|")
        for name, info in stats["splits"].items():
            add(f"| {name} | {info['images']} |")
        add("")
        add("逐类实例分布见 `splits/split_stats.json`；切分规则见 `split.py`（图片级不跨集合）。")
    else:
        add("未生成 `splits/*.txt`，先运行 `split.py`。")
    add("")
    return "\n".join(lines)


def build_markdown(root: str | Path, out: str | Path | None = None, stream: TextIO | None = None) -> str:
    root_path = Path(root).resolve()
    result = validate_dataset(root_path)
    if not result.ok:
        raise ValueError("数据集校验未通过，拒绝出统计：\n" + "\n".join(result.errors))
    markdown = render_markdown(result.stats, root_path)

    target = out if out is not None else root_path / "exports" / "dataset-stats.md"
    if target != "-":
        target = Path(target)
        if not target.is_absolute():
            target = (root_path / target).resolve()
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(markdown, encoding="utf-8")
        if stream:
            print(f"已写入 {target}", file=stream)
    else:
        print(markdown, file=stream or sys.stdout)
    return markdown


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="生成数据集 Markdown 统计")
    parser.add_argument("--root", default=str(Path(__file__).resolve().parent), help="数据集根目录")
    parser.add_argument("--out", default=None, help="输出路径（默认 <root>/exports/dataset-stats.md；'-' 打印到 stdout）")
    args = parser.parse_args(argv)

    try:
        markdown = build_markdown(args.root, args.out, stream=sys.stdout)
    except ValueError as exc:
        print(f"[ERROR] {exc}")
        return 1
    if args.out != "-":
        print(f"统计摘要：{len(markdown.splitlines())} 行 Markdown")
    return 0


if __name__ == "__main__":
    sys.exit(main())
