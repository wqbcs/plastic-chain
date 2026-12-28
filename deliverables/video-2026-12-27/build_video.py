# -*- coding: utf-8 -*-
"""塑链演示视频合成 v2：片头板 + 12 镜（旁白/字幕/小节标题）+ 片尾板，混背景乐。"""
import os, json, subprocess, tempfile

BASE = os.path.dirname(os.path.abspath(__file__))
CLIPS = os.path.join(BASE, "clips")
ASSETS = os.path.join(BASE, "assets")
SEG = os.path.join(BASE, "segments")
os.makedirs(SEG, exist_ok=True)

FF = r"D:\ffmpeg\ffmpeg-8.1-full_build\bin\ffmpeg.exe"
FP = r"D:\ffmpeg\ffmpeg-8.1-full_build\bin\ffprobe.exe"

W, H = 720, 934
TAIL = 0.6
FPS = 30
INTRO_DUR = 3.6
OUTRO_DUR = 3.2

# sid, 帧, 旁白, 小节标题(顶部), 字幕(底部)
SHOTS = [
    ("S1", "S1.png", "narration-S1.mp3", "项目概览",
     "大家好，这里是塑链，一个面向循环再生塑料的数字孪生与溯源系统。它把每一件再生塑料的来源、材质、碳足迹和流转记录，沉淀成可追溯、可验真的数字产品护照。"),
    ("S2", "S2.png", "narration-S2.mp3", "AI 回收",
     "用户用 AI 识别就能完成投递回收，每一次回收行为，都会同步计入个人碳账户和积分。"),
    ("S3", "S3.png", "narration-S3.mp3", "附近回收点 · 高德地图",
     "地图模块接入了高德地图，基于当前位置展示附近的回收点，并且按距离从近到远排序。"),
    ("S4", "S4.png", "narration-S4.mp3", "材质筛选",
     "回收点还支持按材质筛选，PET、HDPE、PP 这些常见品类，都能一键筛出来。"),
    ("S5", "S5.png", "narration-S5.mp3", "服务圈 · 覆盖洞察",
     "地图上叠加了服务圈图层。切到运营视角，用千舆实测的十五分钟步行等时圈数据做覆盖洞察，就能找出还没覆盖到的区域。"),
    ("S6", "S6.png", "narration-S6.mp3", "溯源时间轴",
     "溯源时间轴完整记录再生材料的流转：从回收、分拣，到再加工，每一步都有据可查。"),
    ("S7", "S7.png", "narration-S7.mp3", "数字产品护照 · 双重验真",
     "消费者扫一下码，就能查看数字产品护照：产品名称、材质、碳足迹、流转记录一目了然，印章加上内容完整性，双重验真。"),
    ("S8", "S8.png", "narration-S8.mp3", "证书中心",
     "在证书中心，再生材料的碳减排和认证凭证可以集中管理。"),
    ("S9", "S9.png", "narration-S9.mp3", "运营后台看板",
     "运营后台提供看板、用户、回收点、兑换订单和调度看板等管理能力，日常运营都在这里。"),
    ("S10", "S10.png", "narration-S10.mp3", "回收点管理",
     "回收点管理可以维护网点位置、服务半径，还有可回收的材质类型。"),
    ("S11", "S11.png", "narration-S11.mp3", "防篡改验真",
     "在篡改演示态下，同一批次的碳足迹一旦被改动，验真结果立刻转为异常——链路的防篡改能力，看得见。"),
    ("S12", "S12.png", "narration-S12.mp3", "收尾",
     "塑链，用可追溯、可验真的数据，连接回收与再生的每一环。谢谢观看。"),
]

INTRO_BG = os.path.join(ASSETS, "intro-bg.png")
INTRO_TITLE = "塑链"
INTRO_SUB = "循环再生数字孪生溯源系统"
OUTRO_TITLE = "感谢观看"
OUTRO_SUB = "用可追溯、可验真的数据，连接回收与再生的每一环"

def probe_dur(path):
    out = subprocess.run([FP, "-v", "error", "-show_entries", "format=duration",
                          "-of", "json", path], capture_output=True, text=True, check=True)
    return float(json.loads(out.stdout)["format"]["duration"])

def ass_time(t):
    h = int(t // 3600); m = int((t % 3600) // 60); s = t % 60
    return f"{h}:{m:02d}:{s:05.2f}"

# ---- 阶段 1：12 镜段（静态帧 + 旁白）----
seg_files, durations = [], {}
for sid, img, narr, section, cap in SHOTS:
    dur = round(probe_dur(os.path.join(ASSETS, narr)) + TAIL, 3)
    durations[sid] = dur
    out = os.path.join(SEG, f"{sid}.mp4")
    seg_files.append(out)
    vf = (f"scale={W}:{H}:force_original_aspect_ratio=decrease,"
          f"pad={W}:{H}:(ow-iw)/2:(oh-ih)/2:black,format=yuv420p,fade=t=in:st=0:d=0.35,fade=t=out:st={dur-0.35:.3f}:d=0.35")
    cmd = [FF, "-y", "-loop", "1", "-framerate", str(FPS), "-i", os.path.join(CLIPS, img),
           "-i", os.path.join(ASSETS, narr), "-t", f"{dur:.3f}", "-vf", vf,
           "-af", f"apad=pad_dur={TAIL}", "-t", f"{dur:.3f}",
           "-c:v", "libx264", "-pix_fmt", "yuv420p", "-r", str(FPS),
           "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2", "-shortest", out]
    print("render", sid, f"{dur:.2f}s")
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode != 0:
        print(r.stderr[-1500:]); raise SystemExit(f"ffmpeg failed {sid}")

# ---- 阶段 2：片头 / 片尾板（背景图 + 静音）----
def make_board(bg, dur, out):
    vf = (f"scale={W}:{H}:force_original_aspect_ratio=increase,"
          f"crop={W}:{H},format=yuv420p,fade=t=in:st=0:d=0.4")
    cmd = [FF, "-y", "-loop", "1", "-framerate", str(FPS), "-i", bg,
           "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=44100",
           "-t", f"{dur:.3f}", "-vf", vf,
           "-c:v", "libx264", "-pix_fmt", "yuv420p", "-r", str(FPS),
           "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2", "-shortest", out]
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode != 0:
        print(r.stderr[-1500:]); raise SystemExit("board failed")

intro = os.path.join(SEG, "intro.mp4")
outro = os.path.join(SEG, "outro.mp4")
make_board(INTRO_BG, INTRO_DUR, intro)
make_board(INTRO_BG, OUTRO_DUR, outro)

# ---- 阶段 3：concat intro + 12 镜 + outro ----
ordered = [intro] + seg_files + [outro]
list_file = os.path.join(SEG, "concat.txt")
with open(list_file, "w", encoding="utf-8") as f:
    for s in ordered:
        f.write(f"file '{s.replace(chr(92), '/')}'\n")

body = os.path.join(BASE, "body.mp4")
subprocess.run([FF, "-y", "-f", "concat", "-safe", "0", "-i", list_file,
                 "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", body],
                check=True, capture_output=True, text=True)

# ---- 阶段 4：ASS（片头/片尾标题 + 每镜小节标题 + 字幕）----
tmp = tempfile.mkdtemp(prefix="slvideo_")
ass_path = os.path.join(tmp, "subs.ass")
head = [
    "[Script Info]", "ScriptType: v4.00+",
    f"PlayResX: {W}", f"PlayResY: {H}", "ScaledBorderAndShadow: yes", "",
    "[V4+ Styles]",
    "Format: Name, Fontname, Fontsize, PrimaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding",
    "Style: IntroTitle,SimHei,58,&H00FFFFFF,&H001E4D3A,&H001E4D3A,1,0,0,0,100,100,0,0,1,0,0,5,60,60,300,1",
    "Style: IntroSub,SimHei,26,&H00CFE8D8,&H001E4D3A,&H001E4D3A,0,0,0,0,100,100,0,0,1,0,0,5,60,60,380,1",
    "Style: OutroTitle,SimHei,46,&H00FFFFFF,&H001E4D3A,&H001E4D3A,1,0,0,0,100,100,0,0,1,0,0,5,60,60,360,1",
    "Style: OutroSub,SimHei,24,&H00CFE8D8,&H001E4D3A,&H001E4D3A,0,0,0,0,100,100,0,0,1,0,0,5,60,60,430,1",
    "Style: Section,SimHei,22,&H00FFFFFF,&H001E4D3A,&H991E4D3A,1,0,0,0,100,100,0,0,3,2,0,8,30,30,26,1",
    "Style: Caption,SimHei,24,&H00FFFFFF,&H00000000,&H99000000,0,0,0,0,100,100,0,0,3,2,0,2,40,40,90,1",
    "", "[Events]",
    "Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text",
]

def wrap_cn(text, width=20):
    parts, line = [], ""
    for ch in text:
        line += ch
        if len(line) >= width:
            parts.append(line); line = ""
    if line:
        parts.append(line)
    # 避免末行只剩 1–2 个字符（孤行/孤标点）：从上行借 2 字
    if len(parts) >= 2 and len(parts[-1]) <= 2:
        last = parts[-2][-2:]
        parts[-2] = parts[-2][:-2]
        parts[-1] = last + parts[-1]
    return "\\N".join(parts)

events = []
# 片头
events.append(f"Dialogue: 0,{ass_time(0)},{ass_time(INTRO_DUR)},IntroTitle,,0,0,0,,{INTRO_TITLE}")
events.append(f"Dialogue: 0,{ass_time(0)},{ass_time(INTRO_DUR)},IntroSub,,0,0,0,,{INTRO_SUB}")

# 12 镜，时间轴接在片头后
cursor = INTRO_DUR
for sid, img, narr, section, cap in SHOTS:
    d = durations[sid]
    events.append(f"Dialogue: 0,{ass_time(cursor)},{ass_time(cursor+d)},Section,,0,0,0,,{section}")
    events.append(f"Dialogue: 0,{ass_time(cursor)},{ass_time(cursor+d)},Caption,,0,0,0,,{wrap_cn(cap)}")
    cursor += d

# 片尾
events.append(f"Dialogue: 0,{ass_time(cursor)},{ass_time(cursor+OUTRO_DUR)},OutroTitle,,0,0,0,,{OUTRO_TITLE}")
events.append(f"Dialogue: 0,{ass_time(cursor)},{ass_time(cursor+OUTRO_DUR)},OutroSub,,0,0,0,,{OUTRO_SUB}")

total = round(cursor + OUTRO_DUR, 3)
with open(ass_path, "w", encoding="utf-8-sig") as f:
    f.write("\n".join(head + events) + "\n")

# ---- 阶段 5：烧字幕 + 混背景乐 ----
bg = os.path.join(ASSETS, "bg-music.mp3")
final = os.path.join(BASE, "塑链项目展示讲解视频.mp4")
cmd = [FF, "-y", "-i", body, "-i", bg,
       "-filter_complex",
       f"[0:v]ass=subs.ass[v];"
       f"[1:a]volume=0.16,afade=t=in:st=0:d=1.5,atrim=0:{total:.3f}[bg];"
       f"[0:a][bg]amix=inputs=2:duration=first:dropout_transition=2[a]",
       "-map", "[v]", "-map", "[a]", "-c:v", "libx264", "-pix_fmt", "yuv420p",
       "-c:a", "aac", "-b:a", "160k", final]
r = subprocess.run(cmd, capture_output=True, text=True, cwd=tmp)
if r.returncode != 0:
    print(r.stderr[-2000:]); raise SystemExit("final mux failed")

import shutil
shutil.rmtree(tmp, ignore_errors=True)
print("FINAL", final, os.path.getsize(final), "bytes", round(total, 2), "s")
with open(os.path.join(ASSETS, "segment-durations.json"), "w", encoding="utf-8") as f:
    json.dump({"intro": INTRO_DUR, "shots": durations, "outro": OUTRO_DUR, "total": total},
              f, ensure_ascii=False, indent=2)
