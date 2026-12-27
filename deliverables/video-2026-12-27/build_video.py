# -*- coding: utf-8 -*-
"""塑链演示视频合成：静态帧 + 旁白拼接成 body，再用 ASS 字幕烧录并混入背景乐。"""
import os, json, subprocess, tempfile, shutil

BASE = os.path.dirname(os.path.abspath(__file__))
CLIPS = os.path.join(BASE, "clips")
ASSETS = os.path.join(BASE, "assets")
SEG = os.path.join(BASE, "segments")
os.makedirs(SEG, exist_ok=True)

FF = r"D:\ffmpeg\ffmpeg-8.1-full_build\bin\ffmpeg.exe"
FP = r"D:\ffmpeg\ffmpeg-8.1-full_build\bin\ffprobe.exe"
FONT = r"C:\Windows\Fonts\simhei.ttf"

W, H = 720, 934
TAIL = 0.6
FPS = 30

SHOTS = [
    ("S1", "S1.png", "narration-S1.mp3",
     "塑链，循环再生数字孪生系统。它把每一件再生塑料的来源、材质、碳足迹和流转记录，沉淀为可追溯、可验真的数字产品护照。"),
    ("S2", "S2.png", "narration-S2.mp3",
     "用户可以通过 AI 识别完成投递回收，回收行为同步计入个人碳账户与积分。"),
    ("S3", "S3.png", "narration-S3.mp3",
     "地图模块接入高德地图，基于当前位置展示附近回收点，并按距离排序。"),
    ("S4", "S4.png", "narration-S4.mp3",
     "支持按 PET、HDPE、PP 等材质筛选回收点。"),
    ("S5", "S5.png", "narration-S5.mp3",
     "地图上叠加服务圈图层；切换到运营视角，用千舆实测的等时圈数据呈现覆盖洞察，识别尚未覆盖的区域。"),
    ("S6", "S6.png", "narration-S6.mp3",
     "溯源链路完整记录再生材料从回收、分拣到再加工的流转过程。"),
    ("S7", "S7.png", "narration-S7.mp3",
     "消费者扫码即可查看数字产品护照：产品名称、材质、碳足迹与流转记录，印章与内容双重验真。"),
    ("S8", "S8.png", "narration-S8.mp3",
     "证书中心集中管理再生材料的碳减排与认证凭证。"),
    ("S9", "S9.png", "narration-S9.mp3",
     "运营后台提供看板、用户、回收点、兑换订单与调度看板等管理能力。"),
    ("S10", "S10.png", "narration-S10.mp3",
     "回收点管理维护网点位置、服务半径与可收材质。"),
    ("S11", "S11.png", "narration-S11.mp3",
     "在篡改演示态，同一批次的碳足迹被改动后，验真结果转为异常，直观呈现链路的防篡改能力。"),
    ("S12", "S12.png", "narration-S12.mp3",
     "塑链，用可追溯、可验真的数据，连接回收与再生的每一环。"),
]

def probe_dur(path):
    out = subprocess.run([FP, "-v", "error", "-show_entries", "format=duration",
                          "-of", "json", path], capture_output=True, text=True, check=True)
    return float(json.loads(out.stdout)["format"]["duration"])

def ass_time(t):
    h = int(t // 3600); m = int((t % 3600) // 60); s = t % 60
    return f"{h}:{m:02d}:{s:05.2f}"

# ---- 阶段 1：逐段静态帧 + 旁白（无字幕）----
seg_files, durations = [], {}
for sid, img, narr, sub in SHOTS:
    img_path = os.path.join(CLIPS, img)
    narr_path = os.path.join(ASSETS, narr)
    dur = probe_dur(narr_path) + TAIL
    durations[sid] = round(dur, 2)
    out = os.path.join(SEG, f"{sid}.mp4")
    seg_files.append(out)
    vf = (f"scale={W}:{H}:force_original_aspect_ratio=decrease,"
          f"pad={W}:{H}:(ow-iw)/2:(oh-ih)/2:black,format=yuv420p")
    cmd = [FF, "-y", "-loop", "1", "-framerate", str(FPS), "-i", img_path,
           "-i", narr_path, "-t", f"{dur:.3f}", "-vf", vf,
           "-af", f"apad=pad_dur={TAIL}", "-t", f"{dur:.3f}",
           "-c:v", "libx264", "-pix_fmt", "yuv420p", "-r", str(FPS),
           "-c:a", "aac", "-b:a", "128k", "-shortest", out]
    print("render", sid, f"{dur:.2f}s")
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode != 0:
        print(r.stderr[-1500:]); raise SystemExit(f"ffmpeg failed {sid}")

list_file = os.path.join(SEG, "concat.txt")
with open(list_file, "w", encoding="utf-8") as f:
    for s in seg_files:
        f.write(f"file '{s.replace(chr(92), '/')}'\n")

body = os.path.join(BASE, "body.mp4")
subprocess.run([FF, "-y", "-f", "concat", "-safe", "0", "-i", list_file,
                 "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", body],
                check=True, capture_output=True, text=True)

total = sum(durations.values())
print("total body", round(total, 2), "s")

# ---- 阶段 2：ASS 字幕（落 ASCII 临时目录，规避中文路径/盘符冒号解析）----
tmp = tempfile.mkdtemp(prefix="slvideo_")
ass_path = os.path.join(tmp, "subs.ass")
head = [
    "[Script Info]",
    "ScriptType: v4.00+",
    f"PlayResX: {W}", f"PlayResY: {H}",
    "ScaledBorderAndShadow: yes",
    "",
    "[V4+ Styles]",
    "Format: Name, Fontname, Fontsize, PrimaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding",
    "Style: Default,SimHei,24,&H00FFFFFF,&H00000000,&H99000000,0,0,0,0,100,100,0,0,3,2,0,2,40,40,90,1",
    "",
    "[Events]",
    "Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text",
]

def wrap_cn(text, width=19):
    """按固定字数折行，用 ASS 换行标记 \\N。"""
    parts, line = [], ""
    for ch in text:
        line += ch
        if len(line) >= width:
            parts.append(line); line = ""
    if line:
        parts.append(line)
    return "\\N".join(parts)

events = []
cursor = 0.0
for sid, img, narr, sub in SHOTS:
    d = durations[sid]
    events.append(f"Dialogue: 0,{ass_time(cursor)},{ass_time(cursor+d)},Default,,0,0,0,,{wrap_cn(sub)}")
    cursor += d
with open(ass_path, "w", encoding="utf-8-sig") as f:
    f.write("\n".join(head + events) + "\n")

# ---- 阶段 3：烧字幕 + 混背景乐 ----
bg = os.path.join(ASSETS, "bg-music.mp3")
final = os.path.join(BASE, "塑链项目展示讲解视频.mp4")
# 切到临时目录执行，滤镜里只用相对文件名，规避盘符冒号/中文路径解析
ass_filter = "ass=subs.ass"
cmd = [FF, "-y", "-i", body, "-i", bg,
       "-filter_complex",
       f"[0:v]{ass_filter}[v];"
       f"[1:a]volume=0.16,afade=t=in:st=0:d=1.5,atrim=0:{total:.3f}[bg];"
       f"[0:a][bg]amix=inputs=2:duration=first:dropout_transition=2[a]",
       "-map", "[v]", "-map", "[a]", "-c:v", "libx264", "-pix_fmt", "yuv420p",
       "-c:a", "aac", "-b:a", "160k", final]
r = subprocess.run(cmd, capture_output=True, text=True, cwd=tmp)
if r.returncode != 0:
    print(r.stderr[-2000:]); raise SystemExit("final mux failed")

shutil.rmtree(tmp, ignore_errors=True)
print("FINAL", final, os.path.getsize(final), "bytes")
with open(os.path.join(ASSETS, "segment-durations.json"), "w", encoding="utf-8") as f:
    json.dump(durations, f, ensure_ascii=False, indent=2)
