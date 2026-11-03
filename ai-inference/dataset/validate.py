#!/usr/bin/env python3
"""COCO 子集校验器：4 类塑料检测数据集（PET / HDPE / PP / PS）。

为什么需要它
------------
4 类 MVP 的标注来自「公开数据集转标 + 自采补标」，来源混杂、格式各异。
训练前若不机械校验，最贵的错误不是"模型不准"，而是"用错误的框训练了三周"：
越界框、未知类别、重复图、丢文件、切分泄漏，这五类缺陷单看数量都不大，
但每一个都会让 mAP 与线上指标失真，且无法从 loss 曲线看出来。

硬约束（任一失败 → 退出码 1，并给出可定位条目）
--------------------------------------------
1. annotations/instances.json 存在且可解析（COCO 子集：images/annotations/categories）；
2. categories 白名单**恰为** PET / HDPE / PP / PS（多一类、少一类都算失败）；
3. image_id / annotation_id 唯一；每条标注指向存在的图片；category_id 在白名单内；
4. bbox = [x, y, w, h]：w > 0、h > 0、x >= 0、y >= 0，且 x+w <= width、y+h <= height；
5. 图片文件存在、可被 Pillow 解码、实际像素尺寸与声明的 width/height 一致；
6. 按文件 SHA256 检测重复图（同内容不同文件名也算重复）；
7. splits/*.txt 中同一图片不得出现在两个集合（跨集合泄漏）。

软约束（只提示，不影响退出码）
----------------------------
无标注图片、某类 0 实例、图片未纳入任何拆分。

用法
----
    python ai-inference/dataset/validate.py --root ai-inference/dataset
    python ai-inference/dataset/validate.py --root ai-inference/dataset --json

退出码
------
    0  通过（可能有警告）
    1  存在硬约束错误（错误信息可定位到 images[i]/annotations[i]/splits/x.txt）
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sys
from collections import Counter, defaultdict
from dataclasses import dataclass, field
from pathlib import Path

from PIL import Image

# 类别白名单：既用于校验，也决定 export 的 class_id 顺序。
CLASS_NAMES: tuple[str, ...] = ("PET", "HDPE", "PP", "PS")
SPLIT_NAMES: tuple[str, ...] = ("train", "val", "test")

# 浮点容差：只吸收 IEEE754 误差，不放宽"在框内"这条几何事实。
BOUND_EPS = 1e-6

# 小目标阈值（COCO 口径：面积 < 32² 像素为 small）。
SMALL_AREA = 32 * 32
MEDIUM_AREA = 96 * 96


@dataclass
class ValidationResult:
    root: Path
    errors: list[str] = field(default_factory=list)
    warnings: list[str] = field(default_factory=list)
    stats: dict = field(default_factory=dict)

    @property
    def ok(self) -> bool:
        return not self.errors


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(65536), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _is_number(value) -> bool:
    return isinstance(value, (int, float)) and not isinstance(value, bool)


def resolve_image_path(images_dir: Path, file_name: str) -> Path | None:
    """把 COCO 的 file_name 解析到 images/ 下的真实路径。

    拒绝绝对路径与 `..`（防止标注文件把校验器指到任意位置）；
    兼容 `file_name` 误带 `images/` 前缀的导出工具。
    """
    rel = Path(file_name.replace("\\", "/"))
    if rel.is_absolute() or any(part == ".." for part in rel.parts):
        return None
    if rel.parts and rel.parts[0] == "images":
        rel = Path(*rel.parts[1:])
    return images_dir / rel


def load_instances(root: Path) -> tuple[dict | None, str | None]:
    path = root / "annotations" / "instances.json"
    if not path.is_file():
        return None, f"缺少标注文件：{path}（COCO 子集必须放在 annotations/instances.json）"
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        return None, f"{path} 解析失败：{exc}"
    if not isinstance(data, dict):
        return None, f"{path} 顶层必须是 JSON 对象，实际是 {type(data).__name__}"
    return data, None


def _check_categories(categories, result: ValidationResult) -> tuple[dict[int, str], dict[str, int]]:
    """返回 (category_id -> name, category_id -> 0..3 索引)。"""
    by_id: dict[int, str] = {}
    if not isinstance(categories, list):
        result.errors.append(f"categories 必须是数组，实际是 {type(categories).__name__}")
        return by_id, {}
    for idx, cat in enumerate(categories):
        loc = f"categories[{idx}]"
        if not isinstance(cat, dict):
            result.errors.append(f"{loc}: 不是 JSON 对象")
            continue
        cid = cat.get("id")
        name = cat.get("name")
        if not isinstance(cid, int) or isinstance(cid, bool):
            result.errors.append(f"{loc}: id={cid!r} 必须是整数")
            continue
        if name not in CLASS_NAMES:
            result.errors.append(
                f"{loc} (id={cid}): name={name!r} 不在白名单 {list(CLASS_NAMES)}"
                "（4 类 MVP 只允许这 4 类，未知类别会让训练目标错位）"
            )
            continue
        if cid in by_id:
            result.errors.append(f"{loc}: category_id={cid} 重复（与 {by_id[cid]} 冲突）")
            continue
        by_id[cid] = name

    actual = set(by_id.values())
    missing = [n for n in CLASS_NAMES if n not in actual]
    extra = sorted(actual - set(CLASS_NAMES))
    if missing:
        result.errors.append(
            f"categories 缺类别 {missing}：白名单必须恰为 {list(CLASS_NAMES)}"
        )
    if extra:
        result.errors.append(
            f"categories 多出类别 {extra}：白名单必须恰为 {list(CLASS_NAMES)}"
        )
    index_by_id = {cid: CLASS_NAMES.index(name) for cid, name in by_id.items()}
    return by_id, index_by_id


def _check_images(images, root: Path, result: ValidationResult) -> tuple[dict, list[Path]]:
    """返回 (image_id -> meta, 已成功读取的图片路径列表)。"""
    images_dir = root / "images"
    image_meta: dict[int, dict] = {}
    readable_paths: list[Path] = []
    digest_groups: dict[str, list[tuple[int, str, Path]]] = defaultdict(list)

    if not isinstance(images, list):
        result.errors.append(f"images 必须是数组，实际是 {type(images).__name__}")
        return image_meta, readable_paths

    for idx, img in enumerate(images):
        loc = f"images[{idx}]"
        if not isinstance(img, dict):
            result.errors.append(f"{loc}: 不是 JSON 对象")
            continue
        image_id = img.get("id")
        if not isinstance(image_id, int) or isinstance(image_id, bool):
            result.errors.append(f"{loc}: id={image_id!r} 必须是整数")
            continue
        loc = f"images[{idx}] (id={image_id})"
        if image_id in image_meta:
            result.errors.append(f"{loc}: image_id 重复（唯一性硬约束）")
            continue

        file_name = img.get("file_name")
        if not isinstance(file_name, str) or not file_name.strip():
            result.errors.append(f"{loc}: file_name={file_name!r} 必须是非空字符串")
            continue
        loc = f"images[{idx}] (id={image_id}, file={file_name})"

        width, height = img.get("width"), img.get("height")
        for key, value in (("width", width), ("height", height)):
            if not isinstance(value, int) or isinstance(value, bool) or value <= 0:
                result.errors.append(
                    f"{loc}: {key}={value!r} 必须是正整数（否则无法校验 bbox 是否在图内）"
                )
                width = height = None

        path = resolve_image_path(images_dir, file_name)
        meta = {
            "id": image_id,
            "file_name": file_name,
            "width": width,
            "height": height,
            "path": path,
        }
        image_meta[image_id] = meta

        if path is None:
            result.errors.append(
                f"{loc}: file_name={file_name!r} 必须是 images/ 下的相对路径（禁止绝对路径与 ..）"
            )
            continue
        if not path.is_file():
            result.errors.append(f"{loc}: 图片文件不存在 {path}")
            continue

        try:
            with Image.open(path) as im:
                actual_w, actual_h = im.size
                im.verify()
        except Exception as exc:  # noqa: BLE001 —— 任何解码异常都等价于"不可读"
            result.errors.append(f"{loc}: 图片不可读（{type(exc).__name__}: {exc}）")
            continue

        if width is not None and (actual_w, actual_h) != (width, height):
            result.errors.append(
                f"{loc}: 声明尺寸 {width}x{height} 与实际像素 "
                f"{actual_w}x{actual_h} 不一致（bbox 校验会失效）"
            )

        readable_paths.append(path)
        try:
            digest_groups[sha256_file(path)].append((image_id, file_name, path))
        except OSError as exc:
            result.errors.append(f"{loc}: 读取文件哈希失败 {exc}")

    for digest, group in sorted(digest_groups.items()):
        if len(group) <= 1:
            continue
        base_id, base_name, _ = group[0]
        for image_id, file_name, _ in group[1:]:
            result.errors.append(
                f"images (id={image_id}, file={file_name}): 与 images (id={base_id}, "
                f"file={base_name}) 文件内容完全相同 sha256={digest[:16]}…"
                "（重复图会造成训练/评估泄漏）"
            )
    return image_meta, readable_paths


def _check_annotations(
    annotations, image_meta: dict, cat_names: dict[int, str], result: ValidationResult
) -> dict:
    """校验标注并返回统计（per_class / 每图框数 / 面积桶）。"""
    stats = {
        "per_class_instances": Counter(),
        "per_class_images": defaultdict(set),
        "boxes_per_image": Counter(),
        "class_area_buckets": defaultdict(Counter),
    }
    seen_ids: dict[int, int] = {}
    if not isinstance(annotations, list):
        result.errors.append(f"annotations 必须是数组，实际是 {type(annotations).__name__}")
        return stats

    for idx, ann in enumerate(annotations):
        loc = f"annotations[{idx}]"
        if not isinstance(ann, dict):
            result.errors.append(f"{loc}: 不是 JSON 对象")
            continue
        ann_id = ann.get("id")
        if not isinstance(ann_id, int) or isinstance(ann_id, bool):
            result.errors.append(f"{loc}: id={ann_id!r} 必须是整数")
            continue
        loc = f"{loc} (id={ann_id})"
        if ann_id in seen_ids:
            result.errors.append(
                f"{loc}: annotation_id 重复（首次出现于 annotations[{seen_ids[ann_id]}]）"
            )
            continue
        seen_ids[ann_id] = idx

        image_id = ann.get("image_id")
        if image_id not in image_meta:
            result.errors.append(f"{loc}: image_id={image_id!r} 指向不存在的图片")
            continue
        meta = image_meta[image_id]
        loc = f"annotations[{idx}] (id={ann_id}, image_id={image_id}, file={meta['file_name']})"

        category_id = ann.get("category_id")
        if category_id not in cat_names:
            result.errors.append(
                f"{loc}: category_id={category_id!r} 不在白名单 "
                f"{ {cid: name for cid, name in cat_names.items()} }"
            )
            continue

        bbox = ann.get("bbox")
        if (
            not isinstance(bbox, (list, tuple))
            or len(bbox) != 4
            or not all(_is_number(v) for v in bbox)
        ):
            result.errors.append(f"{loc}: bbox={bbox!r} 必须是 [x, y, w, h] 四个数值")
            continue
        x, y, w, h = (float(v) for v in bbox)

        if w <= 0 or h <= 0:
            result.errors.append(f"{loc}: bbox={bbox} 的宽高必须 > 0（w={w}, h={h}）")
            continue
        if x < 0 or y < 0:
            result.errors.append(f"{loc}: bbox={bbox} 的 x/y 不得为负（x={x}, y={y}）")
            continue

        width, height = meta["width"], meta["height"]
        if width is None or height is None:
            result.errors.append(f"{loc}: 图片 id={image_id} 缺少有效 width/height，无法校验边界")
            continue
        if x + w > width + BOUND_EPS or y + h > height + BOUND_EPS:
            result.errors.append(
                f"{loc}: bbox={bbox} 越界：右下角 ({x + w:.1f}, {y + h:.1f}) "
                f"超出图片 {width}x{height}"
            )
            continue

        area = w * h
        bucket = "small" if area < SMALL_AREA else ("medium" if area < MEDIUM_AREA else "large")
        stats["per_class_instances"][cat_names[category_id]] += 1
        stats["per_class_images"][cat_names[category_id]].add(image_id)
        stats["boxes_per_image"][image_id] += 1
        stats["class_area_buckets"][cat_names[category_id]][bucket] += 1

    return stats


def _check_splits(root: Path, file_names: set[str], result: ValidationResult) -> dict:
    """校验切分文件：跨集合泄漏、指向不存在的图片、覆盖缺口。"""
    splits_dir = root / "splits"
    info: dict[str, dict] = {}
    owner: dict[str, str] = {}
    if not splits_dir.is_dir():
        result.warnings.append("未生成 splits/，跳过切分泄漏检查（建议先跑 split.py）")
        return info

    existing = [name for name in SPLIT_NAMES if (splits_dir / f"{name}.txt").is_file()]
    if not existing:
        result.warnings.append("splits/ 下没有 train.txt/val.txt/test.txt，跳过切分泄漏检查")
        return info

    for name in existing:
        path = splits_dir / f"{name}.txt"
        names = [line.strip().replace("\\", "/") for line in path.read_text(encoding="utf-8").splitlines()]
        names = [n for n in names if n]
        info[name] = {"images": len(names)}
        for file_name in names:
            if file_name not in file_names:
                result.errors.append(
                    f"splits/{name}.txt: 列出了 instances.json 中不存在的图片 {file_name!r}"
                )
                continue
            if file_name in owner and owner[file_name] != name:
                result.errors.append(
                    f"splits/{owner[file_name]}.txt 与 splits/{name}.txt 都列出 {file_name!r}"
                    "（同一图片跨集合泄漏，会让评估指标虚高）"
                )
                continue
            owner[file_name] = name

    uncovered = sorted(file_names - set(owner))
    if uncovered:
        sample = "、".join(uncovered[:3])
        result.warnings.append(
            f"{len(uncovered)} 张图片未纳入任何拆分（例如 {sample}），export 会拒绝导出"
        )
    return info


def validate_dataset(root: str | Path) -> ValidationResult:
    root = Path(root).resolve()
    result = ValidationResult(root=root)
    data, err = load_instances(root)
    if err:
        result.errors.append(err)
        return result
    assert data is not None

    for key in ("images", "annotations", "categories"):
        if key not in data:
            result.errors.append(f"instances.json 缺少顶层字段 {key!r}（COCO 子集必需）")
    if result.errors:
        return result

    cat_names, _ = _check_categories(data.get("categories"), result)
    image_meta, readable_paths = _check_images(data.get("images"), root, result)
    ann_stats = _check_annotations(data.get("annotations"), image_meta, cat_names, result)

    file_names = {meta["file_name"] for meta in image_meta.values()}
    split_info = _check_splits(root, file_names, result)

    per_class_instances = {name: int(ann_stats["per_class_instances"].get(name, 0)) for name in CLASS_NAMES}
    per_class_images = {name: len(ann_stats["per_class_images"].get(name, set())) for name in CLASS_NAMES}

    for name in CLASS_NAMES:
        if per_class_instances[name] == 0:
            result.warnings.append(f"类别 {name} 实例数为 0（该类无法训练，需补标）")

    annotated_images = len(ann_stats["boxes_per_image"])
    empty_images = len(image_meta) - annotated_images
    if empty_images:
        result.warnings.append(f"{empty_images} 张图片没有任何标注（作为负样本或需补标，请确认）")
    if not image_meta:
        result.warnings.append("数据集为空（images 数组为 0 项）")

    result.stats = {
        "images": {
            "total": len(image_meta),
            "with_annotations": annotated_images,
            "without_annotations": empty_images,
            "readable_files": len(readable_paths),
        },
        "annotations": {
            "total": sum(per_class_instances.values()),
            "per_class_instances": per_class_instances,
            "per_class_images": per_class_images,
            "boxes_per_image": {
                "0": empty_images,
                "1": sum(1 for n in ann_stats["boxes_per_image"].values() if n == 1),
                "2": sum(1 for n in ann_stats["boxes_per_image"].values() if n == 2),
                "3-5": sum(1 for n in ann_stats["boxes_per_image"].values() if 3 <= n <= 5),
                "6+": sum(1 for n in ann_stats["boxes_per_image"].values() if n >= 6),
            },
            "area_buckets": {
                name: {
                    bucket: int(ann_stats["class_area_buckets"].get(name, {}).get(bucket, 0))
                    for bucket in ("small", "medium", "large")
                }
                for name in CLASS_NAMES
            },
        },
        "splits": split_info,
    }
    return result


def print_summary(result: ValidationResult) -> None:
    stats = result.stats
    print(f"数据集校验：{result.root}")
    if stats:
        images = stats["images"]
        anns = stats["annotations"]
        print(
            f"图片 {images['total']}（有标注 {images['with_annotations']} / "
            f"无标注 {images['without_annotations']}），标注 {anns['total']}"
        )
        print("类别      实例数   覆盖图片数")
        for name in CLASS_NAMES:
            print(f"{name:<8}{anns['per_class_instances'][name]:>7}{anns['per_class_images'][name]:>10}")
        if stats["splits"]:
            parts = "  ".join(f"{k}={v['images']}" for k, v in stats["splits"].items())
            print(f"拆分：{parts}")
        else:
            print("拆分：未生成")
    for warning in result.warnings:
        print(f"[WARN] {warning}")
    for error in result.errors:
        print(f"[ERROR] {error}")
    print("结果：" + ("通过" if result.ok else f"失败（{len(result.errors)} 条硬约束错误）"))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="校验 4 类塑料检测数据集（COCO 子集）")
    parser.add_argument("--root", default=str(Path(__file__).resolve().parent), help="数据集根目录")
    parser.add_argument("--json", action="store_true", help="以 JSON 输出（供 CI 消费）")
    args = parser.parse_args(argv)

    result = validate_dataset(args.root)
    if args.json:
        print(
            json.dumps(
                {
                    "ok": result.ok,
                    "root": str(result.root),
                    "errors": result.errors,
                    "warnings": result.warnings,
                    "stats": result.stats,
                },
                ensure_ascii=False,
                indent=2,
            )
        )
    else:
        print_summary(result)
    return 0 if result.ok else 1


if __name__ == "__main__":
    sys.exit(main())
