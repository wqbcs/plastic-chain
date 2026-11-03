# 4 类塑料检测数据集工具链（PET / HDPE / PP / PS）

> 定位：**只做数据校验、切分、导出与统计**，不做下载、不做训练。
> 真实图片与导出产物都不入版本库（见 `.gitignore`）；仓库只保留目录约定、模板与工具。
> 标注规则见 [`docs/plans/annotation-protocol-4class-2026-11-03.md`](../../docs/plans/annotation-protocol-4class-2026-11-03.md)。

## 目录约定

```
ai-inference/dataset/
├── images/                    真实图片（.gitignore 排除，仅保留 .gitkeep）
├── annotations/instances.json COCO 子集标注（唯一标注源；提交的是空模板）
├── splits/                    split.py 产物：train.txt / val.txt / test.txt / split_stats.json
├── exports/                   export.py / stats.py 产物（nanodet/、dataset-stats.md）
├── LICENSE.md                 来源许可台账（逐图/逐数据集登记，先登记再入库）
├── validate.py                硬约束校验（训练前门禁）
├── split.py                   确定性 70/15/15 分层切分
├── export.py                  COCO → NanoDet txt + 回读校验
├── stats.py                   Markdown 统计（长尾/不均衡提示）
└── tests/                     程序生成极小 PNG/JPEG 的 pytest 用例（不落二进制 fixture）
```

## 数据流转

```
采集/转标 → 写入 images/ + annotations/instances.json
   → validate.py        （硬约束门禁，失败即停）
   → split.py           （图片级 70/15/15，落盘 splits/）
   → export.py          （转 NanoDet txt，写完立刻回读比对）
   → stats.py           （出数据集统计，随训练报告归档）
```

顺序不可交换：`split.py` / `export.py` / `stats.py` 都会先调用 `validate_dataset`，数据不合格直接拒绝执行。这样"带病数据"不可能进入训练。

## 命令

```bash
# 1) 校验（退出码 0 通过 / 1 存在硬约束错误）
python ai-inference/dataset/validate.py --root ai-inference/dataset

# 2) 切分（seed 固定 → 结果可复现）
python ai-inference/dataset/split.py --root ai-inference/dataset --seed 20261103

# 3) 导出 NanoDet txt（写完后自动回读，逐框与 COCO 源比对）
python ai-inference/dataset/export.py --root ai-inference/dataset --force

# 4) 统计（默认写 exports/dataset-stats.md；--out - 打印到 stdout）
python ai-inference/dataset/stats.py --root ai-inference/dataset

# 测试（不新增依赖，Pillow 已在 ai-inference/requirements.txt）
python -m pytest ai-inference/dataset/tests -q
```

## 硬约束（validate.py）

| 编号 | 约束 | 为什么是硬约束 |
|------|------|----------------|
| 1 | `annotations/instances.json` 可解析，含 images/annotations/categories | 标注源缺失时后续全部无意义 |
| 2 | 类别白名单**恰为** PET/HDPE/PP/PS | 多一类会让 class_id 错位，少一类则该类永远学不到 |
| 3 | `image_id` / `annotation_id` 唯一；标注指向存在的图；`category_id` 在白名单内 | 唯一性缺失会让评估重复计分 |
| 4 | bbox `[x,y,w,h]`：w>0、h>0、x≥0、y≥0、x+w≤width、y+h≤height | 越界框会把"背景"教成目标 |
| 5 | 图片存在、Pillow 可解码、实际尺寸与声明一致 | 尺寸不一致时归一化坐标全部错位 |
| 6 | 按 SHA256 检测重复图（同内容不同文件名也算） | 重复图跨 split 会造成训练/评估泄漏 |
| 7 | `splits/*.txt` 同一图片不得出现在两个集合 | 泄漏会让 mAP 虚高，且 loss 曲线看不出来 |

错误信息均带定位，例如：

```
[ERROR] annotations[0] (id=1, image_id=1, file=a.png): bbox=[40, 10, 30, 10] 越界：右下角 (70.0, 20.0) 超出图片 64x48
[ERROR] images (id=2, file=copy.png): 与 images (id=1, file=orig.png) 文件内容完全相同 sha256=8aa62d467774a473…（重复图会造成训练/评估泄漏）
[ERROR] splits/train.txt 与 splits/val.txt 都列出 'leak.png'（同一图片跨集合泄漏，会让评估指标虚高）
```

无标注图片、某类 0 实例、图片未纳入拆分只作为 `[WARN]`，不影响退出码——它们代表"数据不够"，而不是"数据错误"。

## 切分（split.py）

- 分层键 = 图片内**最稀有**类别（多标签图按稀有类归属），让小类在 val/test 有出现机会；
- 同一分层键内 `random.Random(f"{seed}:{key}")` 洗牌，seed 固定即可复现；
- 配额用最大余数法，n ≥ 3 时强制 val/test 各至少 1 张；
- 写盘前自检集合互斥，发现重复直接抛错；
- 输出 `splits/train.txt|val.txt|test.txt`（每行一个 `file_name`）与 `splits/split_stats.json`（seed、计数、逐类分布）。

## 导出格式（export.py）

```
exports/nanodet/
├── classes.txt          行号即 class_id（PET/HDPE/PP/PS），对应 NanoDet 的 class_names
├── class_map.json       类名 → class_id
├── labels/<stem>.txt    `class_id cx cy w h`，归一化到 [0,1]；无标注图写 0 字节空文件
├── train.txt / val.txt / test.txt   每行 `images/<file_name>`（相对 dataset 根）
├── negatives.txt        无标注图片清单
└── manifest.json        源文件 SHA256、类别映射、计数
```

- bbox 换算：`cx=(x+w/2)/W`、`cy=(y+h/2)/H`、`w'=w/W`、`h'=h/H`；
- 空标注不丢图：写空 txt 并列入 `negatives.txt`，是否作为负样本由训练配置决定；
- 导出后**立即回读**：行数、列数、class_id 范围、归一化范围、逐框与 COCO 源比对（容差 1e-6），任一不符即退出码 1。

> 诚实边界：vendored 的 NanoDet 只保留推理部分（无 dataset loader）。txt 行格式与 YOLOv5/NanoDet 自定义 txt 数据集一致；训练侧需按 `classes.txt` 配 `num_classes`。导出不复制图片二进制，`train.txt` 以 dataset 根为基准。

## 当前状态与已知边界

- 仓库内 `annotations/instances.json` 是**空模板**（0 图 0 标注），只用于固定目录契约；真实数据按 `LICENSE.md` 登记后本地填充，不入库。
- 本工具链是 **4 类 MVP**；`ai-inference/config.yaml` 的 `NUM_DETECTION_CLASSES: 8` 与 8 类权重属于后续阶段。4 类模型上线前必须同步该配置与类别自证（否则引擎会按 8 类拒载 4 类权重）。
- 未覆盖：真实数据下载、训练、mAP 计算、`iscrowd` 语义统计、跨数据集去重（仅同内容哈希去重）。这些不属于本轮范围。
