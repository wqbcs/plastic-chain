# -*- coding: utf-8 -*-
"""按分镜批量合成旁白配音（edge-tts 神经男声）。"""
import os, subprocess, json, time

BASE = os.path.dirname(os.path.abspath(__file__))
ASSETS = os.path.join(BASE, "assets")
os.makedirs(ASSETS, exist_ok=True)

VOICE = "zh-CN-YunxiNeural"
RATE = "-5%"

SHOTS = {
    "S1": "大家好，这里是塑链，一个面向循环再生塑料的数字孪生与溯源系统。它把每一件再生塑料的来源、材质、碳足迹和流转记录，沉淀成可追溯、可验真的数字产品护照。",
    "S2": "用户用 AI 识别就能完成投递回收，每一次回收行为，都会同步计入个人碳账户和积分。",
    "S3": "地图模块接入了高德地图，基于当前位置展示附近的回收点，并且按距离从近到远排序。",
    "S4": "回收点还支持按材质筛选，PET、HDPE、PP 这些常见品类，都能一键筛出来。",
    "S5": "地图上叠加了服务圈图层。切到运营视角，用千舆实测的十五分钟步行等时圈数据做覆盖洞察，就能找出还没覆盖到的区域。",
    "S6": "溯源时间轴完整记录再生材料的流转：从回收、分拣，到再加工，每一步都有据可查。",
    "S7": "消费者扫一下码，就能查看数字产品护照：产品名称、材质、碳足迹、流转记录一目了然，印章加上内容完整性，双重验真。",
    "S8": "在证书中心，再生材料的碳减排和认证凭证可以集中管理。",
    "S9": "运营后台提供看板、用户、回收点、兑换订单和调度看板等管理能力，日常运营都在这里。",
    "S10": "回收点管理可以维护网点位置、服务半径，还有可回收的材质类型。",
    "S11": "在篡改演示态下，同一批次的碳足迹一旦被改动，验真结果立刻转为异常——链路的防篡改能力，看得见。",
    "S12": "960 公斤再生塑料、192.4 公斤碳减排，在这套系统里，每一次回收都有记录、可验真。用可追溯、可验真的数据，连接回收与再生的每一环。谢谢观看。",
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
    last = None
    for attempt in range(3):
        try:
            subprocess.run(
                ["edge-tts", "--voice", VOICE, "--rate="+RATE,
                 "--text", text, "--write-media", out],
                check=True, capture_output=True, text=True)
            last = None
            break
        except subprocess.CalledProcessError as e:
            last = e
            time.sleep(2 + attempt * 2)
    if last is not None:
        raise last
    durations[sid] = round(probe_duration(out), 2)
    print(sid, durations[sid], "s", os.path.getsize(out), "bytes")

print("TOTAL", round(sum(durations.values()), 2), "s")
with open(os.path.join(ASSETS, "narration-durations.json"), "w", encoding="utf-8") as f:
    json.dump(durations, f, ensure_ascii=False, indent=2)
