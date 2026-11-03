#!/usr/bin/env python3
"""COCO 子集 → NanoDet txt 训练格式（含类别映射与空标注处理），导出后回读校验。

为什么导出还要"回读"
--------------------
标注文件写错一个坐标不会报错，只会让模型学偏：归一化时忘了除以宽高、x/y 与
w/h 混位、class_id 从 1 开始、空标注图被丢弃……这些都能"成功导出"并且训练不报错。
所以导出后必须把写出的文件再读回来，与 COCO 源逐框比对，才能说"导出成功"。

输出布局（默认 ai-inference/dataset/exports/nanodet/）
----------------------------------------------------
    classes.txt         每行一个类名，行号即 class_id（顺序 PET/HDPE/PP/PS，对应 NanoDet class_names）
    class_map.json      类名 → class_id 显式映射
    labels/<stem>.txt   每图一个：`class_id cx cy w h`（归一化到 [0,1]，空格分隔）
                        无标注图写 0 字节空文件（负样本，不静默丢图）
    train.txt / val.txt / test.txt   每行一个图片路径（相对 dataset 根，如 images/a.jpg）
    negatives.txt       无标注图片清单
    manifest.json       来源哈希、类别映射、计数（训练配置可直接引用 class_names）

格式说明（诚实边界）
--------------------
txt 行格式与 YOLOv5/NanoDet 自定义 txt 数据集一致（class_id + 归一化 cx,cy,w,h）。
本仓库 vendored 的 NanoDet 只保留了推理部分（无 dataset loader），训练侧需按
`classes.txt` 的 class_names 顺序配置 `num_classes=4`。这里不复制图片二进制：
`train.txt` 等以 dataset 根为基准，训练时把 data root 指向 `ai-inference/dataset`。

用法
----
    python ai-inference/dataset/export.py --root ai-inference/dataset
    python ai-inference/dataset/export.py --root ai-inference/dataset --out exports/nanodet --force

退出码：0 导出且回读通过；1 校验/导出/回读失败。
"""

from __future__ import annotations

import argparse
import json
import shutil
import sys
from collections import defaultdict
from dataclasses import dataclass, field
from pathlib import Path

try:  # 作为包导入（pytest）
    from .split import SEED_DEFAULT, compute_splits, SPLIT_NAMES
    from .validate import CLASS_NAMES, sha256_file, validate_dataset
except ImportError:  # 直接以脚本运行
    from split import SEED_DEFAULT, compute_splits, SPLIT_NAMES
    from validate import CLASS_NAMES, sha256_file, validate_dataset

FLOAT_TOL = 1e-6


@dataclass
class ExportResult:
    out_dir: Path
    errors: list[str] = field(default_factory=list)
    warnings: list[str] = field(default_factory=list)
    stats: dict = field(default_factory=dict)

    @property
    def ok(self) -> bool:
        return not self.errors


def coco_bbox_to_txt(bbox: list[float], width: int, height: int) -> tuple[float, float, float, float]:
    """[x, y, w, h]（绝对像素）→ (cx, cy, w, h)（归一化）。"""
    x, y, w, h = (float(v) for v in bbox)
    return ((x + w / 2) / width, (y + h / 2) / height, w / width, h / height)


def expected_labels(instances: dict) -> dict[str, list[tuple[int, float, float, float, float]]]:
    """按 file_name 汇总期望的 txt 行（已排序，供写盘与回读比对复用）。"""
    cat_name = {cat["id"]: cat["name"] for cat in instances["categories"]}
    image_by_id = {img["id"]: img for img in instances["images"]}
    result: dict[str, list[tuple[int, float, float, float, float]]] = defaultdict(list)
    for image in instances["images"]:
        result[image["file_name"]] = []
    for ann in instances["annotations"]:
        image = image_by_id[ann["image_id"]]
        class_id = CLASS_NAMES.index(cat_name[ann["category_id"]])
        cx, cy, w, h = coco_bbox_to_txt(ann["bbox"], image["width"], image["height"])
        result[image["file_name"]].append((class_id, cx, cy, w, h))
    for name in result:
        result[name].sort()
    return result


def _label_stems(instances: dict) -> tuple[dict[str, str], list[str]]:
    """file_name → stem；返回 (映射, 冲突错误)。"""
    stems: dict[str, str] = {}
    errors: list[str] = []
    seen: dict[str, str] = {}
    for image in instances["images"]:
        stem = Path(image["file_name"]).stem
        if stem in seen:
            errors.append(
                f"images (id={image['id']}, file={image['file_name']}): 标签文件名 stem={stem!r} "
                f"与 images (id={seen[stem]} 的文件) 冲突，无法一一对应 labels/<stem>.txt"
            )
            continue
        seen[stem] = image["file_name"]
        stems[image["file_name"]] = stem
    return stems, errors


def _write_label_file(path: Path, rows: list[tuple[int, float, float, float, float]]) -> None:
    lines = [f"{cid} {cx:.6f} {cy:.6f} {w:.6f} {h:.6f}" for cid, cx, cy, w, h in rows]
    path.write_text("\n".join(lines) + ("\n" if lines else ""), encoding="utf-8")


def _read_label_file(path: Path) -> tuple[list[tuple[int, float, float, float, float]], list[str]]:
    rows: list[tuple[int, float, float, float, float]] = []
    errors: list[str] = []
    if not path.is_file():
        return rows, [f"缺少标签文件 {path}"]
    for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), start=1):
        if not line.strip():
            continue
        parts = line.split()
        if len(parts) != 5:
            errors.append(f"{path}:{lineno}: 期望 5 列（class_id cx cy w h），实际 {len(parts)} 列")
            continue
        try:
            cid = int(parts[0])
            cx, cy, w, h = (float(v) for v in parts[1:])
        except ValueError:
            errors.append(f"{path}:{lineno}: 无法解析为数值：{line!r}")
            continue
        if cid < 0 or cid >= len(CLASS_NAMES):
            errors.append(f"{path}:{lineno}: class_id={cid} 越界（合法范围 0..{len(CLASS_NAMES) - 1}）")
            continue
        if w <= 0 or h <= 0:
            errors.append(f"{path}:{lineno}: 宽高必须 > 0（w={w}, h={h}）")
            continue
        if not (0 <= cx <= 1 and 0 <= cy <= 1):
            errors.append(f"{path}:{lineno}: 中心点 ({cx}, {cy}) 不在 [0,1] 内（归一化错误）")
            continue
        if (
            cx - w / 2 < -FLOAT_TOL
            or cx + w / 2 > 1 + FLOAT_TOL
            or cy - h / 2 < -FLOAT_TOL
            or cy + h / 2 > 1 + FLOAT_TOL
        ):
            errors.append(f"{path}:{lineno}: 归一化框超出图片范围：cx={cx}, cy={cy}, w={w}, h={h}")
            continue
        rows.append((cid, cx, cy, w, h))
    return rows, errors


def verify_export(out_dir: Path, root: Path, instances: dict) -> list[str]:
    """回读导出的 txt，逐框与 COCO 源比对；返回错误清单（空表示通过）。"""
    errors: list[str] = []
    classes_path = out_dir / "classes.txt"
    if not classes_path.is_file():
        return [f"缺少 {classes_path}"]
    classes = [line.strip() for line in classes_path.read_text(encoding="utf-8").splitlines() if line.strip()]
    if classes != list(CLASS_NAMES):
        errors.append(f"classes.txt 与白名单不一致：{classes} != {list(CLASS_NAMES)}")

    stems, stem_errors = _label_stems(instances)
    errors.extend(stem_errors)
    expected = expected_labels(instances)
    label_dir = out_dir / "labels"
    if not label_dir.is_dir():
        errors.append(f"缺少标签目录 {label_dir}")
        return errors

    written = {path.stem for path in label_dir.glob("*.txt")}
    expected_stems = set(stems.values())
    for missing in sorted(expected_stems - written)[:5]:
        errors.append(f"labels/: 缺少 {missing}.txt")
    for extra in sorted(written - expected_stems)[:5]:
        errors.append(f"labels/: 多出 {extra}.txt（对应不到 instances.json 中的图片）")

    for file_name, stem in sorted(stems.items()):
        rows, row_errors = _read_label_file(label_dir / f"{stem}.txt")
        errors.extend(row_errors)
        if row_errors:
            continue
        got = sorted(rows)
        want = expected[file_name]
        if len(got) != len(want):
            errors.append(
                f"labels/{stem}.txt: 行数 {len(got)} 与 COCO 标注数 {len(want)} 不一致"
                f"（file={file_name}）"
            )
            continue
        for index, (g, w) in enumerate(zip(got, want)):
            if g[0] != w[0] or any(abs(a - b) > FLOAT_TOL for a, b in zip(g[1:], w[1:])):
                errors.append(
                    f"labels/{stem}.txt: 第 {index + 1} 行回读 {g} 与源 {w} 不一致（file={file_name}）"
                )
                break

    all_names = {image["file_name"] for image in instances["images"]}
    owner: dict[str, str] = {}
    seen_split: dict[str, int] = {}
    for split in SPLIT_NAMES:
        list_path = out_dir / f"{split}.txt"
        if not list_path.is_file():
            errors.append(f"缺少 {list_path}")
            continue
        names = [line.strip() for line in list_path.read_text(encoding="utf-8").splitlines() if line.strip()]
        seen_split[split] = len(names)
        for entry in names:
            if not entry.startswith("images/"):
                errors.append(f"{split}.txt: 路径 {entry!r} 必须以 images/ 开头（相对 dataset 根）")
                continue
            file_name = entry[len("images/"):]
            if file_name not in all_names:
                errors.append(f"{split}.txt: {entry!r} 在 instances.json 中不存在")
                continue
            if file_name in owner and owner[file_name] != split:
                errors.append(
                    f"{split}.txt 与 {owner[file_name]}.txt 都列出 {entry!r}（跨集合泄漏）"
                )
                continue
            owner[file_name] = split
            if not (root / entry).is_file():
                errors.append(f"{split}.txt: {entry!r} 指向的图片文件不存在")
    uncovered = sorted(all_names - set(owner))
    if uncovered:
        errors.append(f"有 {len(uncovered)} 张图片未出现在任何 split 列表（例如 {uncovered[0]}）")

    negatives_path = out_dir / "negatives.txt"
    if not negatives_path.is_file():
        errors.append(f"缺少 {negatives_path}")
    else:
        negatives = {
            line.strip()[len("images/"):] if line.strip().startswith("images/") else line.strip()
            for line in negatives_path.read_text(encoding="utf-8").splitlines()
            if line.strip()
        }
        expected_negatives = {name for name, rows in expected.items() if not rows}
        if negatives != expected_negatives:
            errors.append(
                f"negatives.txt 与无标注图片集合不一致：多 {sorted(negatives - expected_negatives)[:3]}，"
                f"少 {sorted(expected_negatives - negatives)[:3]}"
            )

    if len(owner) != len(all_names) and not uncovered:
        errors.append(f"split 覆盖集合大小 {len(owner)} 与图片总数 {len(all_names)} 不一致")
    return errors


def export_nanodet(
    root: str | Path,
    out_dir: str | Path | None = None,
    *,
    force: bool = False,
    seed: int = SEED_DEFAULT,
) -> ExportResult:
    root = Path(root).resolve()
    out = Path(out_dir) if out_dir else root / "exports" / "nanodet"
    if not out.is_absolute():
        out = (root / out).resolve()
    result = ExportResult(out_dir=out)

    validation = validate_dataset(root)
    if not validation.ok:
        result.errors.append("数据集校验未通过，拒绝导出：")
        result.errors.extend(validation.errors)
        return result

    instances = json.loads((root / "annotations" / "instances.json").read_text(encoding="utf-8"))

    splits_dir = root / "splits"
    if all((splits_dir / f"{name}.txt").is_file() for name in SPLIT_NAMES):
        assignments = {
            name: [
                line.strip()
                for line in (splits_dir / f"{name}.txt").read_text(encoding="utf-8").splitlines()
                if line.strip()
            ]
            for name in SPLIT_NAMES
        }
    else:
        assignments = compute_splits(instances, seed)
        result.warnings.append("splits/*.txt 缺失，已按同一确定性算法在内存中切分（建议先跑 split.py 落盘）")

    stems, stem_errors = _label_stems(instances)
    result.errors.extend(stem_errors)
    if result.errors:
        return result

    all_names = {image["file_name"] for image in instances["images"]}
    assigned = [name for values in assignments.values() for name in values]
    if len(assigned) != len(set(assigned)):
        result.errors.append("切分集合存在重复图片（跨集合泄漏），拒绝导出")
        return result
    uncovered = sorted(all_names - set(assigned))
    if uncovered:
        result.errors.append(
            f"{len(uncovered)} 张图片未出现在 splits/*.txt（例如 {uncovered[0]}），请重跑 split.py"
        )
        return result

    if out.exists():
        if not force:
            result.errors.append(f"输出目录已存在：{out}（确认覆盖请加 --force）")
            return result
        shutil.rmtree(out)

    (out / "labels").mkdir(parents=True, exist_ok=True)

    (out / "classes.txt").write_text("\n".join(CLASS_NAMES) + "\n", encoding="utf-8")
    (out / "class_map.json").write_text(
        json.dumps({name: index for index, name in enumerate(CLASS_NAMES)}, ensure_ascii=False, indent=2)
        + "\n",
        encoding="utf-8",
    )

    expected = expected_labels(instances)
    for file_name, stem in sorted(stems.items()):
        _write_label_file(out / "labels" / f"{stem}.txt", expected[file_name])

    for split in SPLIT_NAMES:
        entries = sorted(f"images/{name}" for name in assignments[split])
        (out / f"{split}.txt").write_text(
            "\n".join(entries) + ("\n" if entries else ""), encoding="utf-8"
        )
    negatives = sorted(f"images/{name}" for name, rows in expected.items() if not rows)
    (out / "negatives.txt").write_text(
        "\n".join(negatives) + ("\n" if negatives else ""), encoding="utf-8"
    )

    instances_path = root / "annotations" / "instances.json"
    manifest = {
        "format": "nanodet-txt",
        "format_version": 1,
        "source": {"instances": "annotations/instances.json", "sha256": sha256_file(instances_path)},
        "seed": seed,
        "class_names": list(CLASS_NAMES),
        "label_dir": "labels",
        "path_base": "ai-inference/dataset（train.txt 内路径以此为基准）",
        "counts": {
            "images": len(instances["images"]),
            "annotations": len(instances["annotations"]),
            "empty_labels": len(negatives),
        },
        "splits": {
            split: {"list": f"{split}.txt", "images": len(assignments[split])}
            for split in SPLIT_NAMES
        },
    }
    (out / "manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )

    result.errors.extend(verify_export(out, root, instances))
    result.stats = manifest["counts"] | {
        "labels": len(stems),
        "splits": {split: len(assignments[split]) for split in SPLIT_NAMES},
    }
    return result


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="导出 NanoDet txt 训练格式并回读校验")
    parser.add_argument("--root", default=str(Path(__file__).resolve().parent), help="数据集根目录")
    parser.add_argument("--out", default=None, help="输出目录（默认 <root>/exports/nanodet）")
    parser.add_argument("--force", action="store_true", help="输出目录已存在时覆盖")
    parser.add_argument("--seed", type=int, default=SEED_DEFAULT, help="缺 splits 时的切分种子")
    args = parser.parse_args(argv)

    result = export_nanodet(args.root, args.out, force=args.force, seed=args.seed)
    for warning in result.warnings:
        print(f"[WARN] {warning}")
    for error in result.errors:
        print(f"[ERROR] {error}")
    if result.ok:
        print(
            f"导出成功：{result.out_dir}（图片 {result.stats.get('images')}，"
            f"标注 {result.stats.get('annotations')}，空标注 {result.stats.get('empty_labels')}）"
        )
        print("回读校验：通过（labels/ 逐框与 instances.json 一致）")
        return 0
    print("导出失败或回读未通过")
    return 1


if __name__ == "__main__":
    sys.exit(main())
