#!/usr/bin/env python3
"""
独立验证一份塑链数字产品护照的对外签名 —— **故意不复用本项目的任何代码**。

存在意义：如果「可离线验证」只能用我们自己的 tools/verify-offline.mjs 来验，
那第三方信任的仍然是我们的工具，而不是数学。这个脚本只用 Python 标准库
（json / hashlib，连 openssl 都不用），按 ADR-032 写明的算法自己实现了一遍
JCS 规范化、长度框定、SHA-256 与 Ed25519 验签（RFC 8032 参考实现）。

用法：
    python verify_without_our_code.py <passport.json> [jwks.json]

    passport.json 可以就是接口原始响应（含 data.dpp / data.signatures），
    也可以是只含 {"dpp": {...}, "signatures": [...]} 的对象。

退出码：0 = 签名有效；1 = 无效 / 无法验证（并打印原因）。
"""

import base64
import hashlib
import json
import sys

# ---------------------------------------------------------------------------
# 1) JCS（RFC 8785）里本项目用到的那部分：键按 UTF-16 code unit 排序，
#    字符串按 JSON 转义，数字用最短往返表示（Python 的 repr 与 ECMAScript 在
#    本项目载荷范围内一致 —— 载荷里的数字都是常规量级的测量值）。
# ---------------------------------------------------------------------------
def jcs(value):
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (int, float)):
        if isinstance(value, float) and value.is_integer() and abs(value) < 1e21:
            return str(int(value))
        return repr(value)
    if isinstance(value, str):
        return json.dumps(value, ensure_ascii=False)
    if isinstance(value, list):
        return "[" + ",".join(jcs(v) for v in value) + "]"
    if isinstance(value, dict):
        # null 要保留（JSON 里没有 undefined 这回事），只按 UTF-16 code unit 排序键
        keys = sorted(value.keys(), key=lambda s: s.encode("utf-16-be"))
        return "{" + ",".join(json.dumps(k, ensure_ascii=False) + ":" + jcs(value[k]) for k in keys) + "}"
    raise TypeError("JCS 不支持的类型: %r" % type(value))


def frame(text: str) -> bytes:
    body = text.encode("utf-8")
    return len(body).to_bytes(8, "big") + body


# 参与签名的字段：剔除平台内部印章字段（seal_hash / algo / payload_hash）。
# 这三项属于 HMAC 层与链维护，不是「对外承诺」的一部分。
def signable_fields(view: dict) -> dict:
    out = dict(view)
    for k in ("seal_hash", "algo", "payload_hash", "lang"):
        out.pop(k, None)
    # 展示层字段（*_display）是翻译产物，不参与签名：同一份护照在中文页与英文页
    # 若得到两份不同签名，第三方跨语言比对会把正常本地化误判成篡改。
    for k in [k for k in out if k.endswith("_display")]:
        out.pop(k, None)
    return out


def signing_payload(view: dict, signed_at: str, kid: str) -> bytes:
    msg = frame(jcs(signable_fields(view))) + frame(signed_at) + frame(kid)
    return hashlib.sha256(msg).digest()


# ---------------------------------------------------------------------------
# 2) Ed25519 验签（RFC 8032 §5.1.7 参考实现，纯整数运算）
# ---------------------------------------------------------------------------
P = 2**255 - 19
D = -121665 * pow(121666, P - 2, P) % P
L = 2**252 + 27742317777372353535851937790883648493
I = pow(2, (P - 1) // 4, P)


def _xrecover(y):
    xx = (y * y - 1) * pow(D * y * y + 1, P - 2, P)
    x = pow(xx, (P + 3) // 8, P)
    if (x * x - xx) % P != 0:
        x = (x * I) % P
    if x % 2 != 0:
        x = P - x
    return x


BY = 4 * pow(5, P - 2, P) % P
BX = _xrecover(BY)
B = (BX % P, BY % P)


def _edwards(P1, P2):
    x1, y1 = P1
    x2, y2 = P2
    k = D * x1 * x2 * y1 * y2 % P
    x3 = (x1 * y2 + x2 * y1) * pow(1 + k, P - 2, P) % P
    y3 = (y1 * y2 + x1 * x2) * pow(1 - k, P - 2, P) % P
    return (x3, y3)


def _scalarmult(Pt, e):
    if e == 0:
        return (0, 1)
    Q = _scalarmult(Pt, e // 2)
    Q = _edwards(Q, Q)
    if e & 1:
        Q = _edwards(Q, Pt)
    return Q


def _decodepoint(s: bytes):
    y = int.from_bytes(s, "little") & ((1 << 255) - 1)
    x = _xrecover(y)
    if x & 1 != (s[31] >> 7) & 1:
        x = P - x
    return (x, y)


def ed25519_verify(public_key: bytes, signature: bytes, message: bytes) -> bool:
    if len(signature) != 64 or len(public_key) != 32:
        return False
    R = _decodepoint(signature[:32])
    A = _decodepoint(public_key)
    S = int.from_bytes(signature[32:], "little")
    if S >= L:
        return False
    h = int.from_bytes(hashlib.sha512(signature[:32] + public_key + message).digest(), "little") % L
    return _scalarmult(B, S) == _edwards(R, _scalarmult(A, h))


# ---------------------------------------------------------------------------
# 3) 主流程
# ---------------------------------------------------------------------------
def b64url(s: str) -> bytes:
    s = (s or "").replace("-", "+").replace("_", "/")
    return base64.b64decode(s + "=" * (-len(s) % 4))


def load(path):
    with open(path, "r", encoding="utf-8") as f:
        return json.load(f)


def main(argv):
    if len(argv) < 2:
        print(__doc__)
        return 2
    raw = load(argv[1])
    body = raw.get("data", raw)  # 兼容接口原始响应与裁剪后的对象
    view = body.get("dpp") or body.get("passport") or {}
    sigs = body.get("signatures") or []
    if not view:
        print("✗ 这份文件里没有护照字段（dpp）")
        return 1
    if not sigs:
        print("✗ 没有对外签名：这份记录只能由平台自己验证（历史记录）")
        return 1

    sig = sigs[0]
    if sig.get("algo") != "ED25519-JCS-V1":
        print("✗ 不认识的算法：%s" % sig.get("algo"))
        return 1

    if len(argv) >= 3:
        jwks = load(argv[2])
    else:
        print("✗ 需要公钥集文件（jwks.json），否则无从验证 —— 缺公钥不等于签名无效")
        return 1
    keys = [k for k in jwks.get("keys", []) if k.get("kid") == sig.get("kid")]
    if not keys:
        print("✗ 公钥集里没有 kid=%s，无法验证（不等于签名无效）" % sig.get("kid"))
        return 1

    payload = signing_payload(view, sig.get("signed_at"), sig.get("kid"))
    ok = ed25519_verify(b64url(keys[0]["x"]), b64url(sig.get("sig")), payload)
    if ok:
        print("✓ 签名有效：字段、时间点、签发密钥(%s)都对得上" % sig.get("kid"))
        return 0
    print("✗ 签名无效：载荷 / 时间点 / kid 至少有一处被改过")
    return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv))
