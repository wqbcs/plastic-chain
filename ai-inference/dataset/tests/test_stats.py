"""stats.py：Markdown 统计的类别覆盖、长尾与缺口提示。"""

from __future__ import annotations

import pytest

from dataset.stats import build_markdown
from fixture_factory import ann, make_dataset


def test_markdown_reports_coverage_and_long_tail(tmp_path):
    images = [{"id": i + 1, "file_name": f"img-{i:02d}.png", "width": 64, "height": 48} for i in range(20)]
    annotations = []
    next_id = 1
    for image_id, category_id in [(i, 1) for i in range(1, 16)] + [(16, 2), (17, 3), (18, 4)]:
        annotations.append(ann(next_id, image_id, category_id, [8, 8, 24, 16]))
        next_id += 1
    root = make_dataset(tmp_path, images=images, annotations=annotations)

    markdown = build_markdown(root)
    assert "## 每类实例与图片覆盖" in markdown
    assert "| PET | 15 |" in markdown
    assert "| PS | 1 |" in markdown
    assert "类别不均衡" in markdown
    assert "长尾提示" in markdown
    assert "距下限" in markdown

    target = root / "exports" / "dataset-stats.md"
    assert target.is_file()
    assert "PET" in target.read_text(encoding="utf-8")


def test_build_markdown_refuses_invalid_dataset(tmp_path):
    root = make_dataset(
        tmp_path,
        images=[{"id": 1, "file_name": "a.png", "width": 64, "height": 48, "missing": True}],
        annotations=[],
    )

    with pytest.raises(ValueError, match="校验未通过"):
        build_markdown(root)
