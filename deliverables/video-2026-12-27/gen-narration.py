# -*- coding: utf-8 -*-
"""按分镜批量合成旁白配音（edge-tts 神经男声）。"""
import os, subprocess, json

BASE = os.path.dirname(os.path.abspath(__file__))
ASSETS = os.path.join(BASE, "assets")
os.makedirs(ASSETS, exist_ok=True)

VOICE = "zh-CN-YunxiNeural"
RATE = "-5%"

SHOTS = {
    "S1": "塑链，循环再生数字孪生系统。它把每一件再生塑料的来源、材质、碳足迹和流转记录，沉淀为可追溯、可验真的数字产品护照。",
    "S2": "用户可以通过 AI 识别完成投递回收，回收行为同步计入个人碳账户与积分。",
    "S3": "地图模块接入高德地图，基于当前位置展示附近回收点，并按距离排序。",
    "S4": "支持按 PET、HDPE、PP 等材质筛选回收点。",
    "S5": "地图上叠加服务圈图层；切换到运营视角，用千舆实测的等时圈数据呈现覆盖洞察，识别尚未覆盖的区域。",
    "S6": "溯源链路完整记录再生材料从回收、分拣到再加工的流转过程。",
    "S7": "消费者扫码即可查看数字产品护照：产品名称、材质、碳足迹与流转记录，印章与内容双重验真。",
    "S8": "证书中心集中管理再生材料的碳减排与认证凭证。",
    "S9": "运营后台提供看板、用户、回收点、兑换订单与调度看板等管理能力。",
    "S10": "回收点管理维护网点位置、服务半径与可收材质。",
    "S11": "在篡改演示态，同一批次的碳足迹被改动后，验真结果转为异常，直观呈现链路的防篡改能力。",
    "S12": "塑链，用可追溯、可验真的数据，连接回收与再生的每一环。",
}

def probe_duration(path):
    out = subprocess.run(
        ["D:\\ffmpeg\\ffmpeg-8.1-full_build\\bin\\ffprobe.exe", "-v", "error",
         "-show_entries", "format=duration", "-of", "json", path],
        capture_output=True, text=True, check=True)
    return float(json.loads(out.stdout)["format"]["duration"])

durations = {}
for sid, text in SHOTS.items():
    out = os.path.join(ASSETS, f"narration-{sid}.mp3")
    subprocess.run(
        ["edge-tts", "--voice", VOICE, "--rate="+RATE,
         "--text", text, "--write-media", out],
        check=True)
    durations[sid] = round(probe_duration(out), 2)
    print(sid, durations[sid], "s", os.path.getsize(out), "bytes")

print("TOTAL", round(sum(durations.values()), 2), "s")
with open(os.path.join(ASSETS, "narration-durations.json"), "w", encoding="utf-8") as f:
    json.dump(durations, f, ensure_ascii=False, indent=2)
