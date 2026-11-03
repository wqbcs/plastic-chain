"""4 类塑料检测数据集工具链（PET / HDPE / PP / PS）。

模块：
    validate   COCO 子集硬约束校验（训练前门禁）
    split      确定性 70/15/15 分层切分（图片级不跨集合）
    export     COCO → NanoDet txt 训练格式 + 回读校验
    stats      生成 Markdown 数据集统计（长尾与不均衡提示）

设计边界：只做数据校验/切分/导出，不做下载、不做训练。真实图片不入版本库。
"""
