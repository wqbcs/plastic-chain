# -*- coding: utf-8 -*-
"""按分镜批量合成旁白配音（edge-tts 神经男声），并收集句号级 SentenceBoundary 时间戳。

产出：
- assets/narration-<sid>.mp3        旁白音频（与边界同源合成，避免时间轴错位）
- assets/narration-durations.json    各段时长（秒）
- assets/narration-boundaries.json   句号级边界：{sid: [{off, dur, text}, ...]}
  off/dur 相对该段音频起点（秒），供字幕按真实句边界对齐，而非按字数比例分摊。
"""
import os, json, time, subprocess, asyncio
import edge_tts

BASE = os.path.dirname(os.path.abspath(__file__))
ASSETS = os.path.join(BASE, "assets")
os.makedirs(ASSETS, exist_ok=True)

VOICE = "zh-CN-YunxiNeural"
RATE = "-5%"
FP = r"D:\ffmpeg\ffmpeg-8.1-full_build\bin\ffprobe.exe"

SHOTS = {
    "H0": "先看结论：这批再生塑料，验真通过。",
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
        [FP, "-v", "error", "-show_entries", "format=duration", "-of", "json", path],
        capture_output=True, text=True, check=True)
    return float(json.loads(out.stdout)["format"]["duration"])


async def synthesize(text, out):
    """一次流式合成：写音频，同时收集句号级边界。"""
    comm = edge_tts.Communicate(text, VOICE, rate=RATE)
    bounds = []
    with open(out, "wb") as f:
        async for chunk in comm.stream():
            if chunk["type"] == "audio":
                f.write(chunk["data"])
            elif chunk["type"] == "SentenceBoundary":
                bounds.append({
                    "off": round(chunk["offset"] / 1e7, 3),
                    "dur": round(chunk["duration"] / 1e7, 3),
                    "text": chunk["text"],
                })
    return bounds


async def main():
    durations, boundaries = {}, {}
    for sid, text in SHOTS.items():
        out = os.path.join(ASSETS, f"narration-{sid}.mp3")
        bounds = None
        for attempt in range(3):
            try:
                bounds = await synthesize(text, out)
                break
            except Exception as e:
                print(sid, "retry", attempt, repr(e))
                time.sleep(2 + attempt * 2)
        if bounds is None:
            raise SystemExit(f"{sid} TTS 合成失败")
        durations[sid] = round(probe_duration(out), 2)
        boundaries[sid] = bounds
        print(sid, durations[sid], "s", len(bounds), "句边界")

    print("TOTAL", round(sum(durations.values()), 2), "s")
    with open(os.path.join(ASSETS, "narration-durations.json"), "w", encoding="utf-8") as f:
        json.dump(durations, f, ensure_ascii=False, indent=2)
    with open(os.path.join(ASSETS, "narration-boundaries.json"), "w", encoding="utf-8") as f:
        json.dump(boundaries, f, ensure_ascii=False, indent=2)


asyncio.run(main())
