"""NanoDet 推理子集（Apache-2.0，见 LICENSE / NOTICE.md）。

上游 ``__init__.py`` 会 import ``nanodet.__about__``（打包元数据），
本子集不打包发布，故改为最小实现；其余文件保持上游原样。
"""

import os

_PACKAGE_ROOT = os.path.dirname(__file__)
_PROJECT_ROOT = os.path.dirname(_PACKAGE_ROOT)
