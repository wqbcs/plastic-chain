"""
AI推理服务 - FastAPI 主应用
"""

import os
import sys
import logging
from logging.handlers import RotatingFileHandler
from pathlib import Path

from fastapi import FastAPI, Depends, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse

# 确保 app 目录在路径中
sys.path.insert(0, str(Path(__file__).parent))

from app.config import load_config
from app.endpoints.inference import router as inference_router
from app.endpoints.train import router as train_router
from app.endpoints.health import router as health_router


# ======================== 日志初始化 ========================

def setup_logging(config):
    """配置日志系统"""
    log_level = getattr(logging, config.logging.get('LEVEL', 'INFO'))

    # 根logger
    root_logger = logging.getLogger()
    root_logger.setLevel(log_level)

    # 控制台handler
    console_handler = logging.StreamHandler()
    console_handler.setLevel(log_level)
    console_format = logging.Formatter('%(asctime)s [%(levelname)s] %(name)s: %(message)s')
    console_handler.setFormatter(console_format)
    root_logger.addHandler(console_handler)

    # 文件handler（轮转）
    log_dir = Path("./logs")
    log_dir.mkdir(exist_ok=True)
    log_file = log_dir / (config.logging.get('LOG_FILE', 'inference.log').split('/')[-1])

    file_handler = RotatingFileHandler(log_file, maxBytes=10*1024*1024, backupCount=5)
    file_handler.setLevel(log_level)
    file_handler.setFormatter(logging.Formatter('%(asctime)s [%(levelname)s] %(name)s: %(message)s'))
    root_logger.addHandler(file_handler)


# ======================== FastAPI 应用 ========================

app = FastAPI(
    title="Plastic Chain AI Inference Service",
    description="塑链·循环数字孪生系统 - AI推理服务",
    version="1.0.0",
    docs_url="/docs",
    redoc_url="/redoc",
)

# CORS
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)


@app.on_event("startup")
async def startup_event():
    """启动时加载配置、模型等"""
    global config
    config = load_config()
    setup_logging(config)
    logging.getLogger(__name__).info(f"AI Inference Service starting... Config loaded from config.yaml")


@app.get("/", tags=["Health"])
async def root():
    """根路径健康检查"""
    return {"status": "ok", "service": "ai-inference", "version": "1.0.0"}


@app.get("/health", tags=["Health"])
async def health_check():
    """详细健康检查"""
    from app.engine import PlasticRecognitionEngine
    engine = PlasticRecognitionEngine()
    is_loaded = engine.model is not None

    return {
        "status": "healthy" if is_loaded else "degraded",
        "model_loaded": is_loaded,
        "config": {
            "device": config.ai.device,
            "conf_threshold": config.ai.conf_threshold,
        }
    }


# ======================== 统一错误处理 ========================

@app.exception_handler(Exception)
async def global_exception_handler(request, exc):
    """全局异常处理器"""
    logging.getLogger(__name__).error(f"Unhandled exception: {exc}", exc_info=True)
    return JSONResponse(
        status_code=500,
        content={"detail": "Internal server error"}
    )


if __name__ == "__main__":
    import uvicorn
    config = load_config()
    setup_logging(config)

    host = os.getenv("HOST", "0.0.0.0")
    port = int(os.getenv("PORT", "8000"))

    uvicorn.run(
        "app.main:app",
        host=host,
        port=port,
        reload=False,
        workers=1,
    )
