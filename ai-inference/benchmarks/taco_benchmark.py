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


def run_nanodet(images: list[Path], conf: float, vendor_path: Path,
                ckpt_path: Path, input_size: int,
                dump_preds: Path | None = None, images_root: Path | None = None) -> dict:
    """NanoDet-Plus（Apache-2.0）官方 PyTorch 推理路径，隔离 venv 运行。

    仅依赖 torch/cv2/numpy/yaml；nanodet.model.head 会链入 nanodet.util，
    其 check_point/logger/visualization 在导入期引用 pl/lightning_fabric/
    pycocotools/matplotlib/termcolor——这些符号在推理路径上从不被调用
    （load_model_weight 已在本函数内等价复刻），故以 sys.modules 桩满足导入，
    避免在评估环境安装与 torch 2.x 不兼容的 pytorch-lightning 1.9。
    偏离官方 demo 的两处显式声明：
    1. collate 用单样本等价实现（官方 naive_collate 依赖已删除的 torch._six，
       单样本语义恒等，不影响计算图）；
    2. model.inference 的 print 计时噪声剔除（forward+post_process 调用序列不变）。
    """
    import sys
    import types

    def _stub(name: str, attrs: dict | None = None) -> types.ModuleType:
        mod = types.ModuleType(name)
        for k, v in (attrs or {}).items():
            setattr(mod, k, v)
        sys.modules[name] = mod
        return mod

    def _identity(fn=None, **_kw):
        return fn if fn is not None else (lambda f: f)

    import torch  # 桩基类需要 nn.Module

    _stub("pytorch_lightning", {"__version__": "stub-import-only",
                                "LightningModule": torch.nn.Module, "Logger": object})
    _stub("pytorch_lightning.loggers", {"Logger": object})
    _stub("pytorch_lightning.loggers.logger", {"rank_zero_experiment": _identity})
    _stub("pytorch_lightning.utilities", {"rank_zero_only": _identity})
    _stub("lightning_fabric")
    _stub("lightning_fabric.utilities")
    _stub("lightning_fabric.utilities.cloud_io", {"get_filesystem": lambda *a, **k: None})
    _stub("termcolor", {"colored": lambda s, *a, **k: s})
    _pc = _stub("pycocotools")
    _pc.mask = _stub("pycocotools.mask")
    _mpl = _stub("matplotlib")
    _mpl.figure = _stub("matplotlib.figure", {"Figure": object})
    _mpl.backends = _stub("matplotlib.backends")
    _mpl.backends.backend_agg = _stub("matplotlib.backends.backend_agg",
                                      {"FigureCanvasAgg": object})

    sys.path.insert(0, str(vendor_path))
    import cv2
    import torch
    import yaml
    from nanodet.data.batch_process import stack_batch_img
    from nanodet.data.transform.pipeline import Pipeline
    from nanodet.model.arch import build_model

    class CfgNode(dict):
        def __getattr__(self, k):
            try:
                return self[k]
            except KeyError:
                raise AttributeError(k)  # deepcopy/dunder 探测需要 AttributeError

    def wrap(o):
        if isinstance(o, dict):
            node = CfgNode()
            for k, v in o.items():
                node[k] = wrap(v)
            return node
        if isinstance(o, list):
            return [wrap(x) for x in o]
        return o

    cfg_file = vendor_path / "config" / "nanodet-plus-m_416.yml"
    cfg = wrap(yaml.safe_load(cfg_file.read_text(encoding="utf-8")))

    model = build_model(cfg.model)
    ckpt = torch.load(str(ckpt_path), map_location="cpu", weights_only=True)

    # 忠实复刻 nanodet.util.check_point.load_model_weight 的重命名与形状核对，
    # 只把 logger.log 换成本地计数，便于断言权重加载完整性。
    state = dict(ckpt["state_dict"])
    for k in ckpt["state_dict"]:
        if k.startswith("avg_model."):
            state[k[4:]] = state.pop(k)  # 'avg_model.' → 'model.'
    if next(iter(state)).startswith("module."):
        state = {k[7:]: v for k, v in state.items()}
    if next(iter(state)).startswith("model."):
        state = {k[6:]: v for k, v in state.items()}
    model_state = model.state_dict()
    mismatched = [k for k in state if k in model_state and state[k].shape != model_state[k].shape]
    dropped = [k for k in state if k not in model_state]
    missing = [k for k in model_state if k not in state]
    for k in mismatched:
        state[k] = model_state[k]
    for k in missing:
        state[k] = model_state[k]
    model.load_state_dict(state, strict=False)
    model.eval()
    load_report = {"shape_mismatch": len(mismatched), "dropped": len(dropped),
                   "missing_filled": len(missing)}

    pipeline = Pipeline(cfg.data.val.pipeline, cfg.data.val.keep_ratio)
    size = [input_size, input_size]

    def infer_one(p: Path):
        img = cv2.imread(str(p))
        img_info = {"id": 0, "file_name": p.name,
                    "height": img.shape[0], "width": img.shape[1]}
        meta = dict(img_info=img_info, raw_img=img, img=img)
        meta = pipeline(None, meta, size)
        meta["img"] = torch.from_numpy(meta["img"].transpose(2, 0, 1))
        # 单样本 collate（等价 naive_collate([meta])：数值→tensor([v])，其余→[v]，
        # post_process 依赖 img_info.height/width/id 为张量、warp_matrix 为 list）
        meta = {
            k: (
                {kk: (torch.tensor([vv]) if isinstance(vv, (int, float)) else [vv])
                 for kk, vv in v.items()}
                if isinstance(v, dict)
                else [v]
            )
            for k, v in meta.items()
        }
        meta["img"] = stack_batch_img(meta["img"], divisible=32)
        with torch.no_grad():
            preds = model(meta["img"])
            return model.head.post_process(preds, meta)

    # 延迟关：tracemalloc 全程关闭（它会逐分配插桩，把 head 解码的大量小张量
    # 操作放大数倍，测出来的不是模型延迟而是插桩开销）。
    lat = []
    dets = 0
    pred_dump = []
    for i, p in enumerate(images):
        t0 = time.time()
        results = infer_one(p)
        if i >= 3:  # 前 3 张预热
            lat.append(time.time() - t0)
        # post_process 返回 {img_id: {cls: [[x1,y1,x2,y2,score], ...]}}
        for per_img in results.values():
            for rows in per_img.values():
                dets += sum(1 for r in rows if len(r) >= 5 and r[4] >= conf)
            if dump_preds is not None:
                rel = str(p.relative_to(images_root)).replace("\\", "/") \
                    if images_root else p.name
                for cls_id, rows in per_img.items():
                    for r in rows:
                        pred_dump.append({"file": rel, "coco_cls": int(cls_id),
                                          "bbox": [float(x) for x in r[:4]],
                                          "score": float(r[4])})

    # 内存关：单独一轮（前 5 张）开 tracemalloc 取 Python 侧峰值。
    tracemalloc.start()
    for p in images[:5]:
        infer_one(p)
    peak = tracemalloc.get_traced_memory()[1]
    tracemalloc.stop()
    if dump_preds is not None:
        dump_preds.write_text(json.dumps(pred_dump), encoding="utf-8")
    return {
        "engine": f"nanodet-plus-m@{input_size}",
        "images": len(images),
        "detections": dets,
        "latency_mean_s": round(sum(lat) / max(len(lat), 1), 3),
        "latency_p95_s": round(sorted(lat)[int(len(lat) * 0.95)] if lat else 0, 3),
        "latencies_s": [round(x, 3) for x in lat],
        "torch_threads": torch.get_num_threads(),
        "py_peak_mb": round(peak / 1e6, 1),
        "weight_load": load_report,
    }


def run_picodet(images: list[Path], conf: float, vendor_path: Path,
                weights_path: Path, input_size: int,
                dump_preds: Path | None = None, images_root: Path | None = None) -> dict:
    """PicoDet-S（Apache-2.0）官方 dygraph 推理路径，隔离 venv 运行。

    ppdet/__init__ 会链入 engine/slim/MOT 全家桶（visualdl/paddleslim/lapx 等
    与推理无关的重依赖），故把 ppdet、ppdet.modeling 及其六个子包做成
    命名空间壳（__path__ 指向真实目录、__init__ 不执行），只加载 PicoDet
    推理真正经过的模块：core.workspace（真配置系统，含 _BASE_/!tag 解析）、
    architectures.meta_arch/picodet、backbones.lcnet、necks.csp_pan/lc_pan、
    heads.gfl_head/simota_head/pico_head、assigners.utils、post_process。
    前处理按 configs/picodet/_base_/picodet_640_reader.yml 的 TestReader
    手工等价实现（Decode(BGR→RGB) → Resize(640,INTER_LINEAR,不保持比例)
    → NormalizeImage(is_scale: /255 后 (x-mean)/std) → Permute），
    scale_factor 与官方 EvalReader 口径一致，声明于此以便审计。
    """
    import sys
    import types

    import cv2
    import numpy as np

    repo_pkg = vendor_path / "ppdet"

    def _ns(name: str) -> None:
        parts = name.split(".")
        mod = types.ModuleType(name)
        mod.__path__ = [str(repo_pkg.joinpath(*parts[1:]))]
        sys.modules[name] = mod

    for ns in ["ppdet", "ppdet.modeling", "ppdet.modeling.architectures",
               "ppdet.modeling.heads", "ppdet.modeling.backbones",
               "ppdet.modeling.necks", "ppdet.modeling.assigners",
               "ppdet.modeling.transformers",
               # gfl_head 只需 data.transform.atss_assigner.bbox_overlaps，
               # data/__init__ 会链入 dataset/download(requests) 全家桶
               "ppdet.data", "ppdet.data.transform",
               # 配置里的 !CosineDecay/!LinearWarmup 标签由 optimizer.py 的
               # @serializable 注册，需先导入该模块（自身依赖很轻）
               "ppdet.optimizer",
               # PicoHeadV2 __inject__ 的 loss/assigner 类需要注册（losses 包
               # __init__ 全家桶跳过，只载三件）
               "ppdet.modeling.losses"]:
        _ns(ns)

    import paddle

    paddle.set_device("cpu")
    from ppdet.core.workspace import create, load_config

    # post_process.py 从 transformers 包再导出 bbox_cxcywh_to_xyxy（真身在
    # transformers/utils.py），壳包不含 __init__ 的再导出，先手工注入。
    import ppdet.modeling.transformers.utils as _tutils

    sys.modules["ppdet.modeling.transformers"].bbox_cxcywh_to_xyxy = (
        _tutils.bbox_cxcywh_to_xyxy)

    # 触发 @register：PicoDet 架构 + LCNet/LCPAN/PicoHeadV2 及其依赖头
    import ppdet.modeling.architectures.meta_arch  # noqa: F401
    import ppdet.modeling.architectures.picodet  # noqa: F401
    import ppdet.modeling.backbones.lcnet  # noqa: F401
    import ppdet.modeling.necks.csp_pan  # noqa: F401
    import ppdet.modeling.necks.lc_pan  # noqa: F401
    import ppdet.modeling.heads.gfl_head  # noqa: F401
    import ppdet.modeling.heads.simota_head  # noqa: F401
    import ppdet.modeling.heads.pico_head  # noqa: F401
    import ppdet.modeling.assigners.utils  # noqa: F401
    import ppdet.optimizer.optimizer  # noqa: F401 注册 !CosineDecay 等标签
    import ppdet.modeling.losses.varifocal_loss  # noqa: F401 VarifocalLoss
    import ppdet.modeling.losses.gfocal_loss  # noqa: F401 DistributionFocalLoss
    import ppdet.modeling.losses.iou_loss  # noqa: F401 GIoULoss
    import ppdet.modeling.assigners.atss_assigner  # noqa: F401 ATSSAssigner
    import ppdet.modeling.assigners.task_aligned_assigner  # noqa: F401

    cfg = load_config(str(vendor_path / "configs" / "picodet"
                        / "picodet_s_416_coco_lcnet.yml"))
    # 口径 640：PicoHeadV2 的 __shared__ eval_size 决定锚点网格（416→3598 点，
    # 640→8500 点），等价官方 CLI `-o eval_size=[640,640]`
    cfg["eval_size"] = [input_size, input_size]
    model = create("PicoDet")
    model.eval()

    state = paddle.load(str(weights_path))
    if not isinstance(state, dict) or "state_dict" in state:
        state = state.get("state_dict", state)
    model_state = model.state_dict()
    unexpected = [k for k in state if k not in model_state]
    missing = [k for k in model_state if k not in state]
    shape_bad = [k for k in state if k in model_state
                 and tuple(state[k].shape) != tuple(model_state[k].shape)]
    model.set_state_dict({k: v for k, v in state.items()
                          if k in model_state and k not in shape_bad})
    # missing 键核验：PicoHeadV2 对每个头卷积同时经 add_sublayer("head_clsN")
    # 与 LayerList("head_cls_list.N") 双注册——zoo ckpt 只带旧键名 head_clsN，
    # 已加载；state_dict 里 head_cls_list.N 是同一张量的别名视图，故表现为
    # 「missing」。missing 必须全部属于该别名族，且别名两侧张量值相等
    # （证明 ckpt 值确实进了模型，而非静默丢层）。
    import re as _re

    alias_verified = 0
    for k in missing:
        m = _re.fullmatch(r"head\.head_(cls|reg)_list\.(\d+)\.(weight|bias)", k)
        if not m:
            raise RuntimeError(f"非别名 missing 键（真丢层）: {k}")
        twin = f"head.head_{m.group(1)}{m.group(2)}.{m.group(3)}"
        if twin not in state:
            raise RuntimeError(f"别名的 ckpt 侧键不存在（真丢层）: {twin}")
        cur = model.state_dict()
        # 别名两侧同为模型内同一张量；再与 ckpt 侧旧键值比对，证明值已落到模型
        if not bool((cur[k].numpy() == state[twin].numpy()).all()):
            raise RuntimeError(f"别名张量与 ckpt 不等（加载未生效）: {k} vs {twin}")
        alias_verified += 1
    load_report = {"unexpected": len(unexpected),
                   "alias_missing_verified": alias_verified,
                   "shape_mismatch": len(shape_bad)}

    mean = np.array([0.485, 0.456, 0.406], dtype=np.float32)
    std = np.array([0.229, 0.224, 0.225], dtype=np.float32)

    def infer_one(p: Path):
        im = cv2.imread(str(p))
        im = cv2.cvtColor(im, cv2.COLOR_BGR2RGB).astype(np.float32)
        h, w = im.shape[:2]
        im = cv2.resize(im, (input_size, input_size), interpolation=cv2.INTER_LINEAR)
        scale_factor = np.array([[input_size / h, input_size / w]], dtype=np.float32)
        im = (im / 255.0 - mean) / std
        im = im.transpose(2, 0, 1)[None].astype(np.float32)
        inputs = {"image": paddle.to_tensor(im),
                  "scale_factor": paddle.to_tensor(scale_factor)}
        with paddle.no_grad():
            out = model(inputs)  # get_pred 返回 {'bbox': [M,6], 'bbox_num': [1]}
        return out["bbox"].numpy(), int(out["bbox_num"].numpy()[0])

    lat = []
    dets = 0
    pred_dump = []
    for i, p in enumerate(images):
        t0 = time.time()
        bboxes, n = infer_one(p)
        if i >= 3:  # 前 3 张预热
            lat.append(time.time() - t0)
        if n > 0:
            dets += int((bboxes[:n, 1] >= conf).sum())
            if dump_preds is not None:
                rel = str(p.relative_to(images_root)).replace("\\", "/") \
                    if images_root else p.name
                for row in bboxes[:n]:
                    pred_dump.append({"file": rel, "coco_cls": int(row[0]),
                                      "bbox": [float(x) for x in row[2:6]],
                                      "score": float(row[1])})

    tracemalloc.start()
    for p in images[:5]:
        infer_one(p)
    peak = tracemalloc.get_traced_memory()[1]
    tracemalloc.stop()
    if dump_preds is not None:
        dump_preds.write_text(json.dumps(pred_dump), encoding="utf-8")
    return {
        "engine": f"picodet-s-lcnet@{input_size}",
        "images": len(images),
        "detections": dets,
        "latency_mean_s": round(sum(lat) / max(len(lat), 1), 3),
        "latency_p95_s": round(sorted(lat)[int(len(lat) * 0.95)] if lat else 0, 3),
        "latencies_s": [round(x, 3) for x in lat],
        "py_peak_mb": round(peak / 1e6, 1),
        "weight_load": load_report,
    }


def _maybe_start_keepalive():
    """共享 Windows 工作站保活开关（TACO_BENCH_KEEPALIVE=1 时启用）。

    实测病灶（2026-11-03，Ultra 9 285H + Win11 平衡电源）：推理线程空闲 ~1s
    后，下一次 fwd 会被 Windows 混合架构调度/停核惩罚 10-500 倍（紧循环
    0.08s vs 间隔后 5-100s）。本开关起一个守护线程每 20ms 做一次小矩阵乘，
    让推理线程保持调度热度——只影响计时环境，不改变模型计算；最终数值仍须
    在 Linux 部署宿主上以默认（关闭）状态复测确认。
    """
    import os
    if os.environ.get("TACO_BENCH_KEEPALIVE") != "1":
        return
    import threading

    def _spin():
        import numpy as np
        a = np.random.rand(64, 64)
        while True:
            for _ in range(20):
                a = a @ a * 0 + np.random.rand(64, 64) * 1e-6
            time.sleep(0.02)

    threading.Thread(target=_spin, daemon=True).start()


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--engine", required=True,
                    choices=["yolov8n", "rfdetr-base", "rfdetr-nano",
                             "nanodet-plus", "picodet-s"])
    ap.add_argument("--images", required=True, type=Path)
    ap.add_argument("--annotations", type=Path, default=None, help="TACO COCO json（mAP 用，可后补）")
    ap.add_argument("--conf", type=float, default=0.25)
    ap.add_argument("--limit", type=int, default=0, help="限制图片数（0=全部）")
    ap.add_argument("--vendor-path", type=Path, default=None,
                    help="nanodet 仓库路径（engine=nanodet-plus 必填）")
    ap.add_argument("--weights", type=Path, default=None,
                    help="nanodet ckpt 路径（engine=nanodet-plus 必填）")
    ap.add_argument("--input-size", type=int, default=640,
                    help="输入边长（口径默认 640；NanoDet 官方为 416，可作补充数据点）")
    ap.add_argument("--dump-preds", type=Path, default=None,
                    help="逐图预测框导出 json（mAP 评估用；含全分数段，不按 conf 截断）")
    args = ap.parse_args()
    _maybe_start_keepalive()

    images = iter_images(args.images)
    if args.limit > 0:
        images = images[: args.limit]
    if not images:
        raise SystemExit(f"no images under {args.images}")

    if args.engine == "yolov8n":
        out = run_yolov8n(images, args.conf)
    elif args.engine == "nanodet-plus":
        if not args.vendor_path or not args.weights:
            raise SystemExit("nanodet-plus 需要 --vendor-path 与 --weights")
        out = run_nanodet(images, args.conf, args.vendor_path, args.weights,
                          args.input_size, args.dump_preds, args.images)
    elif args.engine == "picodet-s":
        if not args.vendor_path or not args.weights:
            raise SystemExit("picodet-s 需要 --vendor-path 与 --weights")
        out = run_picodet(images, args.conf, args.vendor_path, args.weights,
                          args.input_size, args.dump_preds, args.images)
    else:
        out = run_rfdetr(images, args.conf, args.engine)

    out["conf"] = args.conf
    out["annotations"] = str(args.annotations) if args.annotations else None
    print(json.dumps(out, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
