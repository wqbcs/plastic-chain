"""
AI推理服务 - FastAPI 主应用

修复记录（2026-10-02）：
  1. 原实现 import 了 inference / train / health 三个 router 却**从未注册**，
     服务实际只暴露 "/" 与 "/health"，后端调用的 /api/v1/inference/recognize
     恒返回 404 —— AI 识别能力对外 100% 不可用且是静默的。已补齐注册。
  2. 原 startup 调用 setup_logging(config)，但 AppConfig 没有 logging 字段，
     AttributeError 直接把启动打挂。已补 LoggingConfig。
  3. 原 /health 无条件返回 healthy，与"模型是否加载"无关 —— 健康检查在撒谎。
     现改为真实 readiness：模型未加载时返回 503 + degraded。
"""

import logging
import os
import sys
from contextlib import asynccontextmanager
from logging.handlers import RotatingFileHandler
from pathlib import Path

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse

# 确保 app 目录在路径中
sys.path.insert(0, str(Path(__file__).parent))

from app.config import AppConfig, load_config, allow_mock_from_env  # noqa: E402
from app.engine import ENGINE_NANODET, get_shared_engine, engine_status  # noqa: E402
from app.endpoints.inference import router as inference_router  # noqa: E402
from app.endpoints.train import router as train_router  # noqa: E402
from app.endpoints.health import router as health_router  # noqa: E402


logger = logging.getLogger(__name__)

# 进程级配置：模块加载时给出默认值，启动阶段被 load_config 覆盖
config: AppConfig = AppConfig()


def setup_logging(cfg: AppConfig):
    """配置日志系统（不再读取不存在的字段）。"""
    log_level = getattr(logging, str(cfg.logging.level).upper(), logging.INFO)

    root_logger = logging.getLogger()
    root_logger.setLevel(log_level)
    for h in list(root_logger.handlers):
        root_logger.removeHandler(h)

    fmt = logging.Formatter('%(asctime)s [%(levelname)s] %(name)s: %(message)s')

    console_handler = logging.StreamHandler()
    console_handler.setLevel(log_level)
    console_handler.setFormatter(fmt)
    root_logger.addHandler(console_handler)

    try:
        log_dir = Path("./logs")
        log_dir.mkdir(exist_ok=True)
        log_file = log_dir / Path(cfg.logging.log_file).name
        file_handler = RotatingFileHandler(log_file, maxBytes=10 * 1024 * 1024, backupCount=5)
        file_handler.setLevel(log_level)
        file_handler.setFormatter(fmt)
        root_logger.addHandler(file_handler)
    except OSError as exc:  # 日志目录不可写不应让服务起不来
        root_logger.warning("文件日志不可用，仅输出到控制台: %s", exc)


def current_engine():
    """按当前配置取（或复用）共享引擎。"""
    return get_shared_engine(
        model_path=config.ai.nanodet_model_path,
        model_config_path=config.ai.nanodet_config_path,
        device=config.ai.device,
        allow_mock=allow_mock_from_env(config),
        inference_threads=config.ai.inference_threads,
    )


@asynccontextmanager
async def lifespan(app: FastAPI):
    """启动时加载配置并预热模型。"""
    global config
    config = load_config()
    setup_logging(config)

    name, version, load_error = engine_status(current_engine())
    if name == ENGINE_NANODET:
        logger.info("AI 推理服务启动完成：engine=nanodet model_version=%s", version)
    else:
        # 能力缺失必须在启动日志里可见，而不是等到用户请求才暴露。
        logger.error(
            "AI 推理服务启动完成但识别能力不可用：engine=%s reason=%s "
            "（AI_ALLOW_MOCK=%s）。/api/v1/inference/recognize 将返回 503。",
            name, load_error, allow_mock_from_env(config),
        )
    yield


app = FastAPI(
    title="Plastic Chain AI Inference Service",
    description="塑链·循环数字孪生系统 - AI推理服务（结果携带 engine/model_version 溯源）",
    version="1.1.0",
    docs_url="/docs",
    redoc_url="/redoc",
    lifespan=lifespan,
)

# CORS
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

# ---- 路由注册（修复：此前三个 router 均未注册）----
app.include_router(inference_router)
app.include_router(train_router)
app.include_router(health_router)


def readiness_payload() -> tuple:
    """返回 (payload, http_status)：模型没加载就不是 healthy。"""
    name, version, load_error = engine_status(current_engine())
    healthy = name == ENGINE_NANODET
    payload = {
        "status": "healthy" if healthy else "degraded",
        "service": "ai-inference",
        "version": "1.1.0",
        "engine": name,
        "model_version": version,
        "model_loaded": healthy,
        "allow_mock": allow_mock_from_env(config),
    }
    if load_error:
        payload["load_error"] = load_error
    return payload, (200 if healthy else 503)


@app.get("/", tags=["Health"])
async def root():
    """根路径：服务身份 + 识别能力状态。"""
    payload, _ = readiness_payload()
    return payload


# 说明：/health 与 /ready 由 app.endpoints.health 提供（注册顺序在前，优先生效）。
# 此处不再重复定义同名路由，避免出现"定义存在但永不命中"的死路由。


# ======================== 统一错误处理 ========================

@app.exception_handler(Exception)
async def global_exception_handler(request, exc):
    """全局异常处理器：给出机器可读错误码，而不是裸串。"""
    logger.error("Unhandled exception: %s", exc, exc_info=True)
    return JSONResponse(
        status_code=500,
        content={"code": 5000, "message": "Internal server error"},
    )


if __name__ == "__main__":
    import uvicorn

    host = os.getenv("HOST", "0.0.0.0")
    port = int(os.getenv("PORT", "8000"))

    uvicorn.run("app.main:app", host=host, port=port, reload=False, workers=1)
