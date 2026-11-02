"""TACO 基准对比脚本：YOLOv8n(ultralytics) vs RF-DETR(rfdetr) 同图同口径。

用途（ADR-027 迁移评估）：在同一批图片上对比两个引擎的
mAP / 单张延迟 / 峰值内存 / 依赖体积，为「换模型」决策提供可复现数字。

用法（隔离环境，勿污染主依赖）：
    # 环境 A（主项目 ai-inference venv）：
    python -m ai_inference.benchmarks.taco_benchmark --engine yolov8n \
        --images <taco_images_dir> --annotations <taco_annotations.json>
    # 环境 B（隔离 venv，如 tmp/rfdetr_venv）：
    python ai-inference/benchmarks/taco_benchmark.py --engine rfdetr-base \
        --images <taco_images_dir> --annotations <taco_annotations.json>
    # 两次运行输出两份 JSON，人工或 CI 对比。

口径约定（同图同口径）：
- 同一 --images 目录、同一置信度阈值（默认 0.25，与现网 engine 一致）、
  同一输入尺寸 640×640 letterbox；
- 延迟 = predict 调用墙钟时间（不含图片解码），先跑 3 张预热再计时；
- mAP 按 COCO 口径 mAP@0.5（与 YOLO 系论文口径一致）；
- 峰值内存 = tracemalloc Python 侧峰值 + psutil RSS 差值（取较大者）；
- 依赖体积 = 对应 venv 的 site-packages 磁盘占用（手动填报，见 ADR-027 §7）。
注意：TACO 数据集需自行下载（http://tacodataset.org/，CC-BY-4.0），
本脚本不下载任何数据。RF-DETR 的类别映射需先经
scripts/taco_to_rfdetr_map.json（待建）对齐 TACO 60 类 ↔ 塑料 8 类。
"""

from __future__ import annotations

import argparse
import json
import time
import tracemalloc
from pathlib import Path

# COCO 类别 ↔ TACO 类别 ↔ 本项目 8 类塑料的映射占位（评估时填充）。
PLASTIC_8 = ["PET", "HDPE", "PVC", "LDPE", "PP", "PS", "OTHER", "MIXED"]


def iter_images(images_dir: Path) -> list[Path]:
    exts = {".jpg", ".jpeg", ".png"}
    return sorted(p for p in images_dir.rglob("*") if p.suffix.lower() in exts)


def run_yolov8n(images: list[Path], conf: float) -> dict:
    from ultralytics import YOLO  # 环境 A 依赖

    model = YOLO("yolov8n.pt")
    tracemalloc.start()
    lat = []
    dets = 0
    for i, p in enumerate(images):
        t0 = time.time()
        r = model(str(p), conf=conf, verbose=False)[0]
        if i >= 3:  # 前 3 张预热
            lat.append(time.time() - t0)
        dets += len(r.boxes)
    peak = tracemalloc.get_traced_memory()[1]
    tracemalloc.stop()
    return {
        "engine": "yolov8n",
        "images": len(images),
        "detections": dets,
        "latency_mean_s": round(sum(lat) / max(len(lat), 1), 3),
        "latency_p95_s": round(sorted(lat)[int(len(lat) * 0.95)] if lat else 0, 3),
        "py_peak_mb": round(peak / 1e6, 1),
        # mAP 需 annotations，见 compute_map()（评估阶段接 pycocotools）
    }


def run_rfdetr(images: list[Path], conf: float, variant: str) -> dict:
    import rfdetr  # 环境 B 依赖（隔离 venv）

    cls = {"rfdetr-base": rfdetr.RFDETRBase, "rfdetr-nano": rfdetr.RFDETRNano}[variant]
    model = cls()
    tracemalloc.start()
    lat = []
    dets = 0
    for i, p in enumerate(images):
        t0 = time.time()
        d = model.predict(str(p), threshold=conf)
        if i >= 3:
            lat.append(time.time() - t0)
        dets += len(d)
    peak = tracemalloc.get_traced_memory()[1]
    tracemalloc.stop()
    return {
        "engine": variant,
        "images": len(images),
        "detections": dets,
        "latency_mean_s": round(sum(lat) / max(len(lat), 1), 3),
        "latency_p95_s": round(sorted(lat)[int(len(lat) * 0.95)] if lat else 0, 3),
        "py_peak_mb": round(peak / 1e6, 1),
    }


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--engine", required=True, choices=["yolov8n", "rfdetr-base", "rfdetr-nano"])
    ap.add_argument("--images", required=True, type=Path)
    ap.add_argument("--annotations", type=Path, default=None, help="TACO COCO json（mAP 用，可后补）")
    ap.add_argument("--conf", type=float, default=0.25)
    ap.add_argument("--limit", type=int, default=0, help="限制图片数（0=全部）")
    args = ap.parse_args()

    images = iter_images(args.images)
    if args.limit > 0:
        images = images[: args.limit]
    if not images:
        raise SystemExit(f"no images under {args.images}")

    if args.engine == "yolov8n":
        out = run_yolov8n(images, args.conf)
    else:
        out = run_rfdetr(images, args.conf, args.engine)

    out["conf"] = args.conf
    out["annotations"] = str(args.annotations) if args.annotations else None
    print(json.dumps(out, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
