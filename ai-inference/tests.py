"""
AI推理服务 - 测试入口
"""

import sys
import os

# 确保 app 目录在路径中
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from fastapi.testclient import TestClient
from app.main import app


client = TestClient(app)


def test_root():
    """测试根路径"""
    response = client.get("/")
    assert response.status_code == 200
    data = response.json()
    assert data["status"] == "ok"
    assert data["service"] == "ai-inference"


def test_health():
    """测试健康检查"""
    response = client.get("/health")
    assert response.status_code == 200
    data = response.json()
    assert "model_loaded" in data


def test_recognize_image():
    """测试图像识别接口（mock模式）"""
    import base64
    from PIL import Image as PILImage
    import io

    # 创建一张测试图片
    img = PILImage.new('RGB', (100, 100), color='red')
    buffer = io.BytesIO()
    img.save(buffer, format='JPEG')
    image_bytes = buffer.getvalue()
    image_base64 = base64.b64encode(image_bytes).decode('utf-8')

    payload = {
        "image_base64": image_base64,
        "user_id": 1,
    }

    response = client.post("/api/v1/inference/recognize", json=payload)
    assert response.status_code == 200
    data = response.json()
    assert data["success"] is True


def test_recognize_invalid_image():
    """测试无效图片"""
    payload = {
        "image_base64": "invalid_base64_data!!!",
        "user_id": 1,
    }

    response = client.post("/api/v1/inference/recognize", json=payload)
    assert response.status_code == 200
    data = response.json()
    assert data["success"] is False


def test_batch_recognize():
    """测试批量识别接口"""
    import base64
    from PIL import Image as PILImage
    import io

    images = []
    for i in range(3):
        img = PILImage.new('RGB', (100, 100), color=(i*50, 100, 100))
        buffer = io.BytesIO()
        img.save(buffer, format='JPEG')
        image_bytes = buffer.getvalue()
        image_base64 = base64.b64encode(image_bytes).decode('utf-8')
        images.append({
            "image_base64": image_base64,
            "user_id": 1,
        })

    payload = {"images": images}

    response = client.post("/api/v1/inference/recognize/batch", json=payload)
    assert response.status_code == 200
    data = response.json()
    assert data["success"] is True
    assert len(data["results"]) == 3


if __name__ == "__main__":
    print("Running tests...")
    test_root()
    print("✓ test_root passed")

    test_health()
    print("✓ test_health passed")

    test_recognize_image()
    print("✓ test_recognize_image passed")

    test_recognize_invalid_image()
    print("✓ test_recognize_invalid_image passed")

    test_batch_recognize()
    print("✓ test_batch_recognize passed")

    print("\nAll tests passed!")
