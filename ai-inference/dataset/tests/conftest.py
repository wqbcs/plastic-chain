"""让 dataset 包与测试夹具可被导入（不依赖仓库根目录的 sys.path 配置）。"""

from __future__ import annotations

import sys
from pathlib import Path

_AI_ROOT = Path(__file__).resolve().parents[2]   # ai-inference/
_TESTS_DIR = Path(__file__).resolve().parent
for _path in (str(_AI_ROOT), str(_TESTS_DIR)):
    if _path not in sys.path:
        sys.path.insert(0, _path)
