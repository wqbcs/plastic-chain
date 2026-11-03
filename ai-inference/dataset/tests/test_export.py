"""export.py：坐标归一化、空标注处理、导出后回读校验（含回读能抓出损坏标签）。"""

from __future__ import annotations

import json

from dataset.export import export_nanodet, verify_export
from dataset.validate import validate_dataset
from fixture_factory import ann, make_dataset


def _dataset(tmp_path):
    return make_dataset(
        tmp_path,
        images=[
            {"id": 1, "file_name": "pet.png", "width": 64, "height": 48},
            {"id": 2, "file_name": "ps.png", "width": 80, "height": 60},
            {"id": 3, "file_name": "empty.png", "width": 40, "height": 40},
        ],
        annotations=[
            ann(1, 1, 1, [10, 10, 20, 10]),  # PET
            ann(2, 2, 4, [20, 15, 40, 20]),  # PS
        ],
        splits={"train": ["pet.png", "empty.png"], "val": ["ps.png"], "test": []},
    )


def test_export_converts_boxes_and_handles_empty_annotation(tmp_path):
    root = _dataset(tmp_path)
    assert validate_dataset(root).ok

    result = export_nanodet(root)
    assert result.ok, result.errors
    out = result.out_dir

    assert (out / "classes.txt").read_text(encoding="utf-8").splitlines() == ["PET", "HDPE", "PP", "PS"]
    assert json.loads((out / "class_map.json").read_text(encoding="utf-8"))["PET"] == 0

    # bbox [10,10,20,10] @ 64x48 → cx=20/64, cy=15/48, w=20/64, h=10/48
    rows = (out / "labels" / "pet.txt").read_text(encoding="utf-8").splitlines()
    assert len(rows) == 1
    cid, cx, cy, w, h = rows[0].split()
    assert int(cid) == 0
    assert float(cx) == 0.3125 and float(cy) == 0.3125
    assert abs(float(w) - 20 / 64) < 1e-6 and abs(float(h) - 10 / 48) < 1e-6

    # 空标注图必须保留（0 字节空文件 + negatives 清单），不得静默丢图
    empty_label = out / "labels" / "empty.txt"
    assert empty_label.is_file() and empty_label.stat().st_size == 0
    negatives = (out / "negatives.txt").read_text(encoding="utf-8").splitlines()
    assert negatives == ["images/empty.png"]

    train = (out / "train.txt").read_text(encoding="utf-8").splitlines()
    assert train == ["images/empty.png", "images/pet.png"]
    manifest = json.loads((out / "manifest.json").read_text(encoding="utf-8"))
    assert manifest["class_names"] == ["PET", "HDPE", "PP", "PS"]
    assert manifest["counts"] == {"images": 3, "annotations": 2, "empty_labels": 1}


def test_export_readback_catches_corrupted_label(tmp_path):
    root = _dataset(tmp_path)
    result = export_nanodet(root)
    assert result.ok, result.errors

    label = result.out_dir / "labels" / "pet.txt"
    label.write_text("99 0.5 0.5 0.1 0.1\n", encoding="utf-8")

    instances = json.loads((root / "annotations" / "instances.json").read_text(encoding="utf-8"))
    errors = verify_export(result.out_dir, root, instances)
    assert errors
    message = "\n".join(errors)
    assert "class_id=99" in message
    assert "pet.txt" in message


def test_export_refuses_invalid_dataset(tmp_path):
    root = make_dataset(
        tmp_path,
        images=[{"id": 1, "file_name": "a.png", "width": 64, "height": 48}],
        annotations=[ann(1, 1, 1, [40, 10, 30, 10])],
    )

    result = export_nanodet(root)
    assert not result.ok
    assert any("越界" in error for error in result.errors)
