"""split.py：确定性、不跨集合、比例与类别均衡、坏数据拒绝切分。"""

from __future__ import annotations

import json

from dataset.split import SPLIT_NAMES, compute_splits, main, write_splits
from dataset.validate import validate_dataset
from fixture_factory import ann, make_dataset

CLASS_IDS = {"PET": 1, "HDPE": 2, "PP": 3, "PS": 4}


def _dataset(tmp_path, per_class=20):
    images, annotations = [], []
    next_ann = 1
    for name, cid in CLASS_IDS.items():
        for i in range(per_class):
            image_id = len(images) + 1
            images.append(
                {"id": image_id, "file_name": f"{name.lower()}-{i:02d}.png", "width": 64, "height": 48}
            )
            annotations.append(ann(next_ann, image_id, cid, [8, 8, 24, 16]))
            next_ann += 1
    return make_dataset(tmp_path, images=images, annotations=annotations)


def test_split_is_deterministic_and_disjoint(tmp_path):
    root = _dataset(tmp_path)
    instances = json.loads((root / "annotations" / "instances.json").read_text(encoding="utf-8"))

    first = compute_splits(instances, seed=20261103)
    second = compute_splits(instances, seed=20261103)
    assert first == second, "同一 seed 必须产生完全相同的切分"

    flat = [name for values in first.values() for name in values]
    assert len(flat) == len(set(flat)) == len(instances["images"])
    assert all(len(first[split]) > 0 for split in SPLIT_NAMES)

    write_splits(root, first, instances, seed=20261103)
    written = json.loads((root / "splits" / "split_stats.json").read_text(encoding="utf-8"))
    assert written["seed"] == 20261103
    assert written["counts"]["train"]["images"] == 56
    assert written["counts"]["val"]["images"] == 12
    assert written["counts"]["test"]["images"] == 12

    result = validate_dataset(root)
    assert result.ok, result.errors
    assert not any("跨集合泄漏" in warning for warning in result.warnings)


def test_split_keeps_class_balance(tmp_path):
    root = _dataset(tmp_path, per_class=15)
    instances = json.loads((root / "annotations" / "instances.json").read_text(encoding="utf-8"))
    assignments = compute_splits(instances, seed=20261103)
    write_splits(root, assignments, instances, seed=20261103)
    stats = json.loads((root / "splits" / "split_stats.json").read_text(encoding="utf-8"))

    # 每类 15 张：train 11 / val 2 / test 2，val/test 不得缺失任何类别
    for name in CLASS_IDS:
        assert stats["per_class"][name]["train"] >= 10
        assert stats["per_class"][name]["val"] >= 1
        assert stats["per_class"][name]["test"] >= 1


def test_split_refuses_invalid_dataset(tmp_path, capsys):
    root = make_dataset(
        tmp_path,
        images=[{"id": 1, "file_name": "a.png", "width": 64, "height": 48}],
        annotations=[ann(1, 1, 99, [0, 0, 10, 10])],
    )

    assert main(["--root", str(root)]) == 1
    output = capsys.readouterr().out
    assert "校验未通过" in output
    assert "category_id=99" in output
    assert not (root / "splits" / "train.txt").exists()
