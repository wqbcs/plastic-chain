"""validate.py：合法集通过 + 5 类硬约束失败各一个用例。"""

from __future__ import annotations

from dataset.validate import validate_dataset
from fixture_factory import ann, make_dataset


def test_valid_dataset_passes_and_reports_coverage(tmp_path):
    root = make_dataset(
        tmp_path,
        images=[
            {"id": 1, "file_name": "pet-1.png", "width": 64, "height": 48},
            {"id": 2, "file_name": "ps-1.jpg", "width": 40, "height": 30, "format": "JPEG"},
        ],
        annotations=[
            ann(1, 1, 1, [8, 6, 32, 24]),    # PET
            ann(2, 1, 2, [40, 10, 16, 12]),  # HDPE，同图两类
            ann(3, 2, 4, [5, 5, 20, 10]),    # PS
        ],
        splits={"train": ["pet-1.png", "ps-1.jpg"], "val": [], "test": []},
    )

    result = validate_dataset(root)
    assert result.ok, result.errors
    assert result.stats["images"]["total"] == 2
    assert result.stats["annotations"]["total"] == 3
    assert result.stats["annotations"]["per_class_instances"] == {"PET": 1, "HDPE": 1, "PP": 0, "PS": 1}
    assert result.stats["annotations"]["per_class_images"]["PET"] == 1
    assert result.stats["images"]["with_annotations"] == 2


def test_out_of_bounds_bbox_is_located(tmp_path):
    root = make_dataset(
        tmp_path,
        images=[{"id": 1, "file_name": "a.png", "width": 64, "height": 48}],
        annotations=[ann(1, 1, 1, [40, 10, 30, 10])],  # 40+30=70 > 64
    )

    result = validate_dataset(root)
    assert not result.ok
    message = "\n".join(result.errors)
    assert "annotations[0]" in message
    assert "越界" in message
    assert "a.png" in message


def test_unknown_category_is_rejected(tmp_path):
    root = make_dataset(
        tmp_path,
        images=[{"id": 1, "file_name": "a.png", "width": 64, "height": 48}],
        annotations=[ann(1, 1, 99, [10, 10, 20, 10])],
    )

    result = validate_dataset(root)
    assert not result.ok
    message = "\n".join(result.errors)
    assert "annotations[0]" in message
    assert "category_id=99" in message
    assert "白名名单" not in message  # 防止拼写漂移
    assert "白名单" in message


def test_duplicate_image_detected_by_hash(tmp_path):
    root = make_dataset(
        tmp_path,
        images=[
            {"id": 1, "file_name": "orig.png", "width": 32, "height": 32, "color": (10, 120, 200)},
            {"id": 2, "file_name": "copy.png", "width": 32, "height": 32, "bytes_from": "orig.png"},
        ],
        annotations=[ann(1, 1, 1, [4, 4, 16, 16])],
    )

    result = validate_dataset(root)
    assert not result.ok
    message = "\n".join(result.errors)
    assert "文件内容完全相同" in message
    assert "orig.png" in message and "copy.png" in message


def test_missing_image_file_is_reported(tmp_path):
    root = make_dataset(
        tmp_path,
        images=[{"id": 1, "file_name": "gone.png", "width": 64, "height": 48, "missing": True}],
        annotations=[ann(1, 1, 1, [0, 0, 10, 10])],
    )

    result = validate_dataset(root)
    assert not result.ok
    message = "\n".join(result.errors)
    assert "图片文件不存在" in message
    assert "gone.png" in message


def test_cross_split_leakage_is_rejected(tmp_path):
    root = make_dataset(
        tmp_path,
        images=[
            {"id": 1, "file_name": "leak.png", "width": 64, "height": 48},
            {"id": 2, "file_name": "clean.png", "width": 64, "height": 48},
        ],
        annotations=[ann(1, 1, 1, [0, 0, 10, 10])],
        splits={"train": ["leak.png", "clean.png"], "val": ["leak.png"], "test": []},
    )

    result = validate_dataset(root)
    assert not result.ok
    message = "\n".join(result.errors)
    assert "跨集合泄漏" in message
    assert "leak.png" in message
