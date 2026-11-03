"""测试夹具：用代码生成极小 PNG/JPEG，不落任何二进制 fixture 到版本库。

每个用例都在 tmp_path 下重建一份独立数据集，避免用例之间互相污染。
"""

from __future__ import annotations

import json
from pathlib import Path

from PIL import Image

DEFAULT_CATEGORIES = [
    {"id": 1, "name": "PET", "supercategory": "plastic"},
    {"id": 2, "name": "HDPE", "supercategory": "plastic"},
    {"id": 3, "name": "PP", "supercategory": "plastic"},
    {"id": 4, "name": "PS", "supercategory": "plastic"},
]

_HELPER_KEYS = {"missing", "bytes_from", "color", "format"}


def write_image(path: Path, width: int, height: int, color=(200, 60, 60), fmt: str | None = None) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    image = Image.new("RGB", (width, height), color)
    image.save(path, format=fmt)


def make_dataset(
    tmp_path: Path,
    *,
    images,
    annotations=(),
    categories=None,
    splits=None,
) -> Path:
    """构造一份 COCO 子集数据集，返回根目录。

    images 每项：{"id", "file_name", "width", "height"}，可选
      - "missing": True        不写图片文件（用于缺失文件用例）
      - "bytes_from": 文件名    直接复用另一张图的字节（用于重复图用例）
      - "color": (r, g, b)
      - "format": "PNG"/"JPEG"
    annotations 每项：{"id", "image_id", "category_id", "bbox"}
    """
    root = Path(tmp_path) / "dataset"
    (root / "images").mkdir(parents=True, exist_ok=True)
    (root / "annotations").mkdir(parents=True, exist_ok=True)

    image_records = []
    for spec in images:
        record = {key: value for key, value in spec.items() if key not in _HELPER_KEYS}
        image_records.append(record)
        if spec.get("missing"):
            continue
        path = root / "images" / spec["file_name"]
        if spec.get("bytes_from"):
            path.write_bytes((root / "images" / spec["bytes_from"]).read_bytes())
            continue
        write_image(
            path,
            int(record["width"]),
            int(record["height"]),
            # 默认按 id 变化像素，避免"同色纯色图"被重复图检测判为同一张。
            spec.get("color") or (int(spec["id"]) % 256, 80, 40),
            spec.get("format"),
        )

    data = {
        "info": {"description": "测试数据集（程序生成，无真实图片）"},
        "images": image_records,
        "annotations": list(annotations),
        "categories": categories if categories is not None else DEFAULT_CATEGORIES,
    }
    (root / "annotations" / "instances.json").write_text(
        json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8"
    )

    if splits:
        (root / "splits").mkdir(parents=True, exist_ok=True)
        for name, names in splits.items():
            (root / "splits" / f"{name}.txt").write_text(
                "\n".join(names) + ("\n" if names else ""), encoding="utf-8"
            )
    return root


def ann(ann_id: int, image_id: int, category_id: int, bbox) -> dict:
    return {"id": ann_id, "image_id": image_id, "category_id": category_id, "bbox": list(bbox)}
