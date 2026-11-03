"""
AI推理服务 - Dockerfile
"""
FROM python:3.11-slim AS builder

# 设置环境变量
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1 \
    PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple

# 推理线程必须与代码（AI_INFERENCE_THREADS / torch.set_num_threads）一致。
# OMP_NUM_THREADS 必须在 import torch 之前生效，只能由镜像环境给出。
# 依据 ADR-027 §9.3：16 线程（默认）在 6P+8E 混合核上 p95 1.444s、尖峰 26.3%；
# 4 线程 p95 0.165s、尖峰 0%。容器 CPU limit 需 ≥4 核，否则仍会超额订阅。
ENV OMP_NUM_THREADS=4 \
    MKL_NUM_THREADS=4

# 安装系统依赖
RUN apt-get update && apt-get install -y \
    gcc \
    g++ \
    && rm -rf /var/lib/apt/lists/*

# 复制依赖文件并安装 Python 包
WORKDIR /app
COPY requirements.txt .
RUN pip install --upgrade pip && \
    pip install -r requirements.txt

# ======================== Runtime ========================
FROM python:3.11-slim

WORKDIR /app

# 复制已安装的包
COPY --from=builder /usr/local/lib/python3.11/site-packages \
    /usr/local/lib/python3.11/site-packages
COPY --from=builder /usr/local/bin /usr/local/bin

# 创建模型目录和日志目录
RUN mkdir -p models logs

# 复制应用代码
COPY . .

# 暴露端口
EXPOSE 8000

# 健康检查
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD python -c "import requests; r = requests.get('http://localhost:8000/health'); exit(0 if r.status_code == 200 else 1)"

# 启动命令
CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8000"]
