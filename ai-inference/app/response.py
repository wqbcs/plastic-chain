"""
AI推理服务 - 统一响应封装
"""


def success_response(data=None, message="success", code=200):
    """成功响应"""
    return {
        "code": code,
        "message": message,
        "data": data,
    }


def error_response(message="error", code=500, data=None):
    """错误响应"""
    return {
        "code": code,
        "message": message,
        "data": data,
    }


def paginated_response(items, total, page=1, page_size=20):
    """分页响应"""
    return {
        "code": 200,
        "message": "success",
        "data": {
            "items": items,
            "pagination": {
                "page": page,
                "page_size": page_size,
                "total": total,
                "total_pages": (total + page_size - 1) // page_size if page_size > 0 else 0,
            }
        }
    }
