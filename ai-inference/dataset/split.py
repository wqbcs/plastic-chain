#!/usr/bin/env python3
"""确定性分层切分：按图片 70/15/15，保证同一图片不跨集合、类别尽量均衡。

为什么要"按图片"而不是"按标注"
------------------------------
同一张图的不同框分到 train 与 val，等于把答案提前给模型：模型只要记住这张图
（背景、光照、拍摄角度）就能在 val 上拿到高分，而线上换一张图就崩。这类泄漏
在 loss 曲线上完全看不出来，所以必须由工具机械保证。

分层策略
--------
1. 每张图取其"最稀有类"作为分层键（多标签图选稀有类），让 PET/HDPE 这种
   样本量小的类别也有机会在 val/test 出现；
2. 同一分层键内用 `random.Random(f"{seed}:{key}")` 洗牌 —— seed 固定，结果可复现，
   且不同分层键互不干扰；
3. 配额用最大余数法，余数给小数点后更大的集合，三集合之和恰为 n；
   n >= 3 时强制 val/test 至少 1 张（否则小类在评估集里彻底消失）；
4. 输出前做一次"集合互斥"自检，发现重复直接抛错，不写文件。

输出
----
    splits/train.txt / val.txt / test.txt   每行一个 file_name（相对 images/）
    splits/split_stats.json                  seed、比例、集合计数、逐类分布

用法
----
    python ai-inference/dataset/split.py --root ai-inference/dataset --seed 20261103
"""

from __future__ import annotations

import argparse
import json
import random
import sys
from collections import Counter, defaultdict
from pathlib import Path

try:  # 作为包导入（pytest / export.py）
    from .validate import CLASS_NAMES, SPLIT_NAMES, validate_dataset
except ImportError:  # 直接以脚本运行：python ai-inference/dataset/split.py
    from validate import CLASS_NAMES, SPLIT_NAMES, validate_dataset

SEED_DEFAULT = 20261103
RATIOS = (0.70, 0.15, 0.15)
UNLABELED_KEY = -1


def _allocate(n: int) -> tuple[int, int, int]:
    """最大余数法分配 (train, val, test)，n>=3 时保证 val/test 各至少 1。"""
    raw = [n * ratio for ratio in RATIOS]
    base = [int(value) for value in raw]
    remainder = n - sum(base)
    order = sorted(range(3), key=lambda i: (-(raw[i] - base[i]), i))
    for i in order[:remainder]:
        base[i] += 1
    if n >= 3:
        for i in (1, 2):
            if base[i] == 0:
                base[i] = 1
                base[0] -= 1
    return base[0], base[1], base[2]


def _primary_key(label_ids: set[int], class_counts: Counter, class_index: dict[int, int]):
    """分层键：稀有类优先；无标注图单独成组，避免被随机摊到各集合。"""
    if not label_ids:
        return (1, 0)
    rare = min(
        label_ids,
        key=lambda cid: (class_counts.get(cid, 0), class_index.get(cid, len(class_index))),
    )
    return (0, class_index.get(rare, len(class_index)))


def compute_splits(instances: dict, seed: int = SEED_DEFAULT) -> dict[str, list[str]]:
    """返回 {"train": [file_name...], "val": [...], "test": [...]}。

    调用方应先用 validate_dataset 通过校验：这里信任 id/category/bbox 已合法。
    """
    images = instances.get("images") or []
    annotations = instances.get("annotations") or []
    categories = instances.get("categories") or []

    class_index = {int(cat["id"]): i for i, cat in enumerate(categories)}
    labels_by_image: dict[int, set[int]] = defaultdict(set)
    for ann in annotations:
        labels_by_image[ann["image_id"]].add(ann["category_id"])
    class_counts = Counter(ann["category_id"] for ann in annotations)

    groups: dict[tuple[int, int], list[str]] = defaultdict(list)
    for img in sorted(images, key=lambda item: item["id"]):
        key = _primary_key(labels_by_image.get(img["id"], set()), class_counts, class_index)
        groups[key].append(img["file_name"])

    assignments: dict[str, list[str]] = {name: [] for name in SPLIT_NAMES}
    for key in sorted(groups):
        names = groups[key]
        rng = random.Random(f"{seed}:{key[0]}:{key[1]}")  # 分层键独立流，互不干扰
        rng.shuffle(names)
        n_train, n_val, _ = _allocate(len(names))
        assignments["train"].extend(names[:n_train])
        assignments["val"].extend(names[n_train:n_train + n_val])
        assignments["test"].extend(names[n_train + n_val:])

    for name in SPLIT_NAMES:
        assignments[name].sort()

    flat = [name for values in assignments.values() for name in values]
    if len(flat) != len(set(flat)):  # 自检：绝不写泄漏切分
        raise RuntimeError("内部错误：同一图片被分配到多个集合，已中止写入")
    return assignments


def split_stats(assignments: dict[str, list[str]], instances: dict) -> dict:
    image_by_name = {img["file_name"]: img for img in instances["images"]}
    cat_name = {cat["id"]: cat["name"] for cat in instances["categories"]}
    labels_by_image: dict[int, set[int]] = defaultdict(set)
    for ann in instances["annotations"]:
        labels_by_image[ann["image_id"]].add(ann["category_id"])

    counts: dict[str, dict] = {}
    per_class = {name: {split: 0 for split in SPLIT_NAMES} for name in CLASS_NAMES}
    for split in SPLIT_NAMES:
        names = assignments[split]
        image_ids = [image_by_name[name]["id"] for name in names]
        annotation_count = sum(len(labels_by_image[i]) for i in image_ids)
        for image_id in image_ids:
            for cid in labels_by_image[image_id]:
                per_class[cat_name[cid]][split] += 1
        counts[split] = {"images": len(names), "annotations": annotation_count}

    total = sum(v["images"] for v in counts.values()) or 1
    for split in SPLIT_NAMES:
        counts[split]["ratio"] = round(counts[split]["images"] / total, 4)
    return {"ratios": list(RATIOS), "counts": counts, "per_class": per_class}


def write_splits(root: Path, assignments: dict[str, list[str]], instances: dict, seed: int) -> dict:
    splits_dir = root / "splits"
    splits_dir.mkdir(parents=True, exist_ok=True)
    for split in SPLIT_NAMES:
        (splits_dir / f"{split}.txt").write_text(
            "\n".join(assignments[split]) + ("\n" if assignments[split] else ""),
            encoding="utf-8",
        )
    stats = split_stats(assignments, instances)
    payload = {
        "seed": seed,
        "ratios": stats["ratios"],
        "counts": stats["counts"],
        "per_class": stats["per_class"],
        "generated_by": "ai-inference/dataset/split.py",
    }
    (splits_dir / "split_stats.json").write_text(
        json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    return payload


def print_summary(stats: dict) -> None:
    counts = stats["counts"]
    print("切分结果（图片数）：" + "  ".join(
        f"{split}={counts[split]['images']}({counts[split]['ratio'] * 100:.1f}%)"
        for split in SPLIT_NAMES
    ))
    print("类别      train   val   test")
    for name in CLASS_NAMES:
        row = stats["per_class"][name]
        print(f"{name:<8}{row['train']:>6}{row['val']:>6}{row['test']:>6}")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="确定性分层切分数据集（70/15/15，按图片）")
    parser.add_argument("--root", default=str(Path(__file__).resolve().parent), help="数据集根目录")
    parser.add_argument("--seed", type=int, default=SEED_DEFAULT, help="随机种子（默认 20261103）")
    args = parser.parse_args(argv)

    root = Path(args.root).resolve()
    result = validate_dataset(root)
    if not result.ok:
        for error in result.errors:
            print(f"[ERROR] {error}")
        print("校验未通过，拒绝切分（先修数据，再切分）")
        return 1

    instances = json.loads((root / "annotations" / "instances.json").read_text(encoding="utf-8"))
    assignments = compute_splits(instances, args.seed)
    stats = write_splits(root, assignments, instances, args.seed)
    print_summary(stats)
    print(f"已写入 {root / 'splits'}（seed={args.seed}）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
