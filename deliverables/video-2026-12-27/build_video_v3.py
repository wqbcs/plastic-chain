# -*- coding: utf-8 -*-
"""塑链演示录屏 v3：关键帧 + Ken Burns 缓推 + 胶囊标题/分句旁白字幕，混背景乐。

帧来源：segments/frames/<sid>/f00.png（S4 含 f01 联动帧）。
旁白：assets/narration-<sid>.mp3（H0 钩子 + S1-S11 + S12 片尾）。
字幕规格按灵光裁决（storyboard-v3-draft.md）：胶囊标题切入 1.5s 淡出；
底部跟随式字幕按标点分句逐句上屏，每句最多两行、单行 ≤18 字。
"""
import os, re, json, subprocess, tempfile, shutil
from PIL import Image, ImageDraw

BASE = os.path.dirname(os.path.abspath(__file__))
ASSETS = os.path.join(BASE, "assets")
FRAMES = os.path.join(BASE, "segments", "frames")
SEG = os.path.join(BASE, "segments", "v3")
os.makedirs(SEG, exist_ok=True)

FF = r"D:\ffmpeg\ffmpeg-8.1-full_build\bin\ffmpeg.exe"
FP = r"D:\ffmpeg\ffmpeg-8.1-full_build\bin\ffprobe.exe"

W, H = 720, 934
FPS = 30
TAIL = 0.5
BG = "0xF4F1EA"            # 页面浅米背景，pad 补边用
BG_RGB = (244, 241, 234)  # 同上的 RGB 三元组，指针擦除浅色页填充用
INTRO_DUR = 3.6
OUTRO_DUR = 3.6

# 这些帧内容贴顶渲染（纵向不居中 pad）：底部漏斗/卡可见行抬到字幕安全区之上，避免常驻字幕压住卡底文字
TOP_ALIGN = {"S9"}

# sid, 帧文件(相对 frames), 旁白, 胶囊标题, 旁白字幕, 额外停留 s
# S4 拆 a/b 两帧做材质联动快切
SHOTS = [
    ("H0", "S7/f00.png", "narration-H0.mp3", "验真通过",
     "先看结论：这批再生塑料，验真通过。", 0.0),
    ("S1", "S1/f00.png", "narration-S1.mp3", "项目概览",
     "大家好，这里是塑链，一个面向循环再生塑料的数字孪生与溯源系统。它把每一件再生塑料的来源、材质、碳足迹和流转记录，沉淀成可追溯、可验真的数字产品护照。", 0.0),
    ("S2", "S2/f00.png", "narration-S2.mp3", "AI 回收",
     "用户用 AI 识别就能完成投递回收，每一次回收行为，都会同步计入个人碳账户和积分。", 0.0),
    ("S3", "S3/f00.png", "narration-S3.mp3", "附近回收点",
     "地图模块接入了高德地图，基于当前位置展示附近的回收点，并且按距离从近到远排序。", 0.8),
    ("S4a", "S4/f00.png", "narration-S4.mp3", "材质筛选",
     "回收点还支持按材质筛选，PET、HDPE、PP 这些常见品类，都能一键筛出来。", 0.0),
    ("S4b", "S4/f01.png", None, None, None, 0.0),
    ("S5", "S5/f00.png", "narration-S5.mp3", "服务圈洞察",
     "地图上叠加了服务圈图层。切到运营视角，用千舆实测的十五分钟步行等时圈数据做覆盖洞察，就能找出还没覆盖到的区域。", 0.8),
    ("S6", "S6/f00.png", "narration-S6.mp3", "溯源时间轴",
     "溯源时间轴完整记录再生材料的流转：从回收、分拣，到再加工，每一步都有据可查。", 0.8),
    ("S7", "S7/f00.png", "narration-S7.mp3", "数字产品护照",
     "消费者扫一下码，就能查看数字产品护照：产品名称、材质、碳足迹、流转记录一目了然，印章加上内容完整性，双重验真。", 0.8),
    ("S8", "S8/f00.png", "narration-S8.mp3", "证书中心",
     "在证书中心，再生材料的碳减排和认证凭证可以集中管理。", 0.0),
    ("S9", "S9/f00.png", "narration-S9.mp3", "运营看板",
     "运营后台提供看板、用户、回收点、兑换订单和调度看板等管理能力，日常运营都在这里。", 0.0),
    ("S10", "S10/f00.png", "narration-S10.mp3", "回收点管理",
     "回收点管理可以维护网点位置、服务半径，还有可回收的材质类型。", 0.0),
    ("S11", "S11/f00.png", "narration-S11.mp3", "防篡改验真",
     "在篡改演示态下，同一批次的碳足迹一旦被改动，验真结果立刻转为异常——链路的防篡改能力，看得见。", 1.2),
]

# 句号级旁白边界（与音频同源合成）：{sid: [{off, dur, text}, ...]}
BOUNDARIES = {}
_bp = os.path.join(ASSETS, "narration-boundaries.json")
if os.path.exists(_bp):
    with open(_bp, encoding="utf-8") as f:
        BOUNDARIES = json.load(f)

INTRO_BG = os.path.join(ASSETS, "intro-bg.png")
INTRO_TITLE = "塑链"
INTRO_SUB = "循环再生数字孪生溯源系统"
# 片尾：slogan 作主文字，片内数字行压价值，感谢观看降级为底部小字
OUTRO_TITLE = "用可追溯、可验真的数据"
OUTRO_TITLE2 = "连接回收与再生的每一环"
OUTRO_SUB = "960 kg 再生塑料 · 192.4 kg 碳减排"
OUTRO_THANKS = "感谢观看"


def probe_dur(path):
    out = subprocess.run([FP, "-v", "error", "-show_entries", "format=duration",
                          "-of", "json", path], capture_output=True, text=True, check=True)
    return float(json.loads(out.stdout)["format"]["duration"])


def ass_time(t):
    h = int(t // 3600); m = int((t % 3600) // 60); s = t % 60
    return f"{h}:{m:02d}:{s:05.2f}"


# 这些字是常见双字词的「首字」，不宜落在行末（否则会把词拆到两行）
_WORD_HEAD = set("足记材凭护分加回再塑减验溯流产碳时完签批网半品订看调洞圈覆区为账积入取扫印切循重认异链能价数环防篡改迹与")
_PUNCT = "，。；：、！？,.;:!?"


def wrap_cn(text, width=16):
    parts, line = [], ""
    i = 0
    while i < len(text):
        line += text[i]
        if len(line) >= width:
            # 优先在本行最后一个标点处断句
            cut = max(line.rfind(p) for p in _PUNCT)
            if cut >= 0 and cut >= 6:
                parts.append(line[:cut + 1]); line = line[cut + 1:]
            elif line[-1] in _WORD_HEAD and len(line) > 1:
                # 末字是词首字，把它挪到下一行，避免拆词
                parts.append(line[:-1]); line = line[-1]
            else:
                parts.append(line); line = ""
        i += 1
    if line:
        parts.append(line)
    # 末行不足 4 字则回并到上一行，避免孤字/两字折行
    if len(parts) >= 2 and len(parts[-1]) < 4:
        parts[-2] = parts[-2] + parts[-1]
        parts.pop()
    return "\\N".join(parts)


def split_clauses(text):
    """按标点切短句（保留标点），用于逐句上屏的字幕条；数字内小数点不切。"""
    guarded = re.sub(r"(\d)\.(\d)", lambda m: m.group(1) + "\uE000" + m.group(2), text)
    parts = re.findall(r"[^，。；：,.;:！!？?]+[，。；：,.;:！!？?]?", guarded)
    return [p.strip().replace("\uE000", ".") for p in parts if p.strip()]


def group_by_sentence(clauses):
    """逗号/句号小句按句末点号（。！？）归成句组，每组对应一条旁白边界。"""
    groups, cur = [], []
    for cl in clauses:
        cur.append(cl)
        if cl and cl[-1] in "。！？!?":
            groups.append(cur)
            cur = []
    if cur:
        groups.append(cur)
    return groups


# ---- 帧后处理：抹除硬件鼠标蓝色箭头（截图工具捕获的系统指针，CSS 去不掉）----
# 说明：校名/地址已在浏览器截帧前用文本替换脱敏；此处只清掉蓝色指针及其浅蓝灰晕。
from collections import Counter


def _is_core_blue(r, g, b):
    return b > 130 and b - r > 25 and b - g > 5 and r < 200 and g < 215


def _is_haze(r, g, b):
    # 指针抗锯齿/阴影留下的浅蓝灰晕（比核心蓝弱），仅在核心块邻近纳入
    return b - r > 10 and b - g > 3 and 110 < r < 238 and b > 120


def _is_gray_haze(r, g, b):
    # 指针留下的中性灰投影（低饱和、亮度居中），与暖米白/白卡片区分开，采样时排除
    return (max(r, g, b) - min(r, g, b) < 12) and 170 < (r + g + b) / 3 < 240


def _mode_color(pixels, q=16):
    if not pixels:
        return (244, 241, 234)
    buckets = {}
    for c in pixels:
        key = tuple((v // q) * q for v in c)
        buckets.setdefault(key, []).append(c)
    top = max(buckets.values(), key=len)
    n = len(top)
    return tuple(round(sum(c[i] for c in top) / n) for i in range(3))


def _flood(px_mask, w, h, x, y, seen):
    stack = [(x, y)]; seen[y * w + x] = 1; comp = []
    while stack:
        cx, cy = stack.pop(); comp.append((cx, cy))
        for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
            nx, ny = cx + dx, cy + dy
            if 0 <= nx < w and 0 <= ny < h:
                ni = ny * w + nx
                if px_mask[ni] and not seen[ni]:
                    seen[ni] = 1; stack.append((nx, ny))
    return comp


def erase_pointer(im):
    px = im.load()
    w, h = im.size
    # 全图主导背景色（米白页 / 深绿侧栏各自的主色），局部采样被残蓝拉偏时回退到它
    global_bg = _mode_color([px[x, y] for y in range(0, h, 2) for x in range(0, w, 2)])
    core = bytearray(w * h)
    for y in range(h):
        for x in range(w):
            r, g, b = px[x, y]
            if _is_core_blue(r, g, b):
                core[y * w + x] = 1
    seen = bytearray(w * h)
    dr = ImageDraw.Draw(im)
    for y in range(h):
        for x in range(w):
            idx = y * w + x
            if not core[idx] or seen[idx]:
                continue
            comp = _flood(core, w, h, x, y, seen)
            if len(comp) > 2500:
                continue
            cxs = [c[0] for c in comp]; cys = [c[1] for c in comp]
            x0, x1, y0, y1 = min(cxs), max(cxs), min(cys), max(cys)
            if x1 - x0 > 80 or y1 - y0 > 80:
                continue
            # 核心块本身即为箭头主体；浅晕极淡，不再外扩并入，避免把背景圈进填充区
            halo = set(comp)
            hxs = [c[0] for c in halo]; hys = [c[1] for c in halo]
            bx0, bx1, by0, by1 = min(hxs), max(hxs), min(hys), max(hys)
            gavg = sum(global_bg) / 3
            # 邻域环带（bbox 外扩 5px 的矩形环）采样，排除指针核心蓝与浅蓝灰晕本身，
            # 避免把抗锯齿晕/阴影算进背景众数；非蓝像素不足时回退全局/固定背景色。
            ring, ring_total = [], 0
            RING = 12
            for ry in range(max(0, by0 - RING), min(h, by1 + RING + 1)):
                for rx in range(max(0, bx0 - RING), min(w, bx1 + RING + 1)):
                    if bx0 <= rx <= bx1 and by0 <= ry <= by1:
                        continue
                    r, g, b = px[rx, ry]
                    ring_total += 1
                    if _is_core_blue(r, g, b) or _is_haze(r, g, b) or _is_gray_haze(r, g, b):
                        continue
                    ring.append((r, g, b))
            local_bg = _mode_color(ring) if ring else global_bg
            if gavg < 150:
                # 深色侧栏：沿用邻域局部色（侧栏有层级阴影，不能用全局色盖平）
                bg = local_bg
            elif ring and len(ring) >= ring_total * 0.3:
                # 浅色页：用邻域非蓝众数（白卡片 / 米白页面各自贴合）
                bg = local_bg
            else:
                # 邻域被指针占满、取不到可靠背景时，回退固定米白
                bg = BG_RGB
            dr.rectangle((bx0 - 3, by0 - 3, bx1 + 3, by1 + 3), fill=bg)
    return im

# 清理后的帧写到独立临时目录，不覆盖原始截图（后处理可幂等重跑）
CLEAN = os.path.join(SEG, "clean")
shutil.rmtree(CLEAN, ignore_errors=True)
os.makedirs(CLEAN, exist_ok=True)
for name in os.listdir(FRAMES):
    d = os.path.join(FRAMES, name)
    if not os.path.isdir(d):
        continue
    od = os.path.join(CLEAN, name)
    os.makedirs(od, exist_ok=True)
    for fn in os.listdir(d):
        if fn.lower().endswith(".png"):
            im = Image.open(os.path.join(d, fn)).convert("RGB")
            erase_pointer(im)
            if name == "S5":  # 服务圈帧：裁掉底部半露的第二张卡，避免常驻字幕压住卡标题
                im = im.crop((0, 0, im.width, 730))
            if name == "S9":  # 后台帧：裁掉视口下缘被横切的「待核验」半行，只留完整的「已通过」行
                im = im.crop((0, 0, im.width, 786))
            im.save(os.path.join(od, fn))
print("pointer erased ->", CLEAN)

# ---- 阶段 1：逐镜渲染（帧 + Ken Burns 缓推 + 旁白）----
seg_files, durations = [], {}
for sid, rel, narr, title, cap, extra in SHOTS:
    img = os.path.join(CLEAN, rel)
    if narr is None:  # S4b 联动帧，复用 S4a 时长的一半，无独立音频
        dur = round(durations["S4a"] / 2, 3)
        out = os.path.join(SEG, f"{sid}.mp4")
        durations[sid] = dur
        vf = (f"scale={W}:{H}:force_original_aspect_ratio=decrease,"
              f"pad={W}:{H}:(ow-iw)/2:(oh-ih)/2:{BG},format=yuv420p,"
              f"zoompan=z='min(1.0+0.04*on/{max(1,int(dur*FPS)-1)},1.04)':d=1:s={W}x{H}:fps={FPS},"
              f"fade=t=in:st=0:d=0.25,fade=t=out:st={dur-0.25:.3f}:d=0.25")
        cmd = [FF, "-y", "-loop", "1", "-framerate", str(FPS), "-i", img,
               "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=44100",
               "-t", f"{dur:.3f}", "-vf", vf,
               "-c:v", "libx264", "-pix_fmt", "yuv420p", "-r", str(FPS),
               "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2", "-shortest", out]
        r = subprocess.run(cmd, capture_output=True, text=True)
        if r.returncode != 0:
            print(r.stderr[-1500:]); raise SystemExit(f"ffmpeg failed {sid}")
        seg_files.append(out)
        continue

    dur = round(probe_dur(os.path.join(ASSETS, narr)) + TAIL + extra, 3)
    durations[sid] = dur
    out = os.path.join(SEG, f"{sid}.mp4")
    seg_files.append(out)
    frames = max(1, int(dur * FPS))
    vpad = "0" if sid in TOP_ALIGN else "(oh-ih)/2"
    vf = (f"scale={W}:{H}:force_original_aspect_ratio=decrease,"
          f"pad={W}:{H}:(ow-iw)/2:{vpad}:{BG},format=yuv420p,"
          f"zoompan=z='min(1.0+0.04*on/{frames-1},1.04)':d=1:s={W}x{H}:fps={FPS},"
          f"fade=t=in:st=0:d=0.25,fade=t=out:st={dur-0.25:.3f}:d=0.25")
    cmd = [FF, "-y", "-loop", "1", "-framerate", str(FPS), "-i", img,
           "-i", os.path.join(ASSETS, narr), "-t", f"{dur:.3f}", "-vf", vf,
           "-af", f"apad=whole_dur={dur:.3f}", "-t", f"{dur:.3f}",
           "-c:v", "libx264", "-pix_fmt", "yuv420p", "-r", str(FPS),
           "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2", "-shortest", out]
    print("render", sid, f"{dur:.2f}s")
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode != 0:
        print(r.stderr[-1500:]); raise SystemExit(f"ffmpeg failed {sid}")

# 回填每段实际时长，ASS 时间轴与画面段严格对齐（避免字幕残留进片尾板）
for sid, rel, narr, title, cap, extra in SHOTS:
    out = os.path.join(SEG, f"{sid}.mp4")
    durations[sid] = round(probe_dur(out), 3)

# ---- 阶段 2：片头 / 片尾板（片尾板挂 S12 价值句旁白）----
S12_CAP = ("960 公斤再生塑料、192.4 公斤碳减排，在这套系统里，每一次回收都有记录、可验真。"
           "用可追溯、可验真的数据，连接回收与再生的每一环。谢谢观看。")
S12_NARR = os.path.join(ASSETS, "narration-S12.mp3")
OUTRO_DUR = round(probe_dur(S12_NARR) + 0.6, 3)


def make_board(bg, dur, out, audio=None):
    vf = (f"scale={W}:{H}:force_original_aspect_ratio=increase,"
          f"crop={W}:{H},format=yuv420p,fade=t=in:st=0:d=0.4")
    inputs = ["-y", "-loop", "1", "-framerate", str(FPS), "-i", bg]
    if audio:
        inputs += ["-i", audio]
        af = ["-af", f"apad=whole_dur={dur:.3f}"]
    else:
        inputs += ["-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=44100"]
        af = []
    cmd = [FF] + inputs + ["-t", f"{dur:.3f}", "-vf", vf] + af + [
        "-c:v", "libx264", "-pix_fmt", "yuv420p", "-r", str(FPS),
        "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2", "-shortest", out]
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode != 0:
        print(r.stderr[-1500:]); raise SystemExit("board failed")


intro = os.path.join(SEG, "intro.mp4")
outro = os.path.join(SEG, "outro.mp4")
make_board(INTRO_BG, INTRO_DUR, intro)
make_board(INTRO_BG, OUTRO_DUR, outro, audio=S12_NARR)

# ---- 阶段 3：concat ----
ordered = [intro] + seg_files + [outro]
list_file = os.path.join(SEG, "concat.txt")
with open(list_file, "w", encoding="utf-8") as f:
    for s in ordered:
        f.write(f"file '{s.replace(chr(92), '/')}'\n")

body = os.path.join(BASE, "body-v3.mp4")
subprocess.run([FF, "-y", "-f", "concat", "-safe", "0", "-i", list_file,
                 "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", body],
               check=True, capture_output=True, text=True)

# ---- 阶段 4：ASS 字幕（胶囊标题 1.5s 淡出 + 底部跟随式旁白字幕）----
tmp = tempfile.mkdtemp(prefix="slv3_")
ass_path = os.path.join(tmp, "subs.ass")
# 深绿 #0E3B2E 85% 不透明度；黑底 50% 跟随文字宽度
head = [
    "[Script Info]", "ScriptType: v4.00+",
    f"PlayResX: {W}", f"PlayResY: {H}", "ScaledBorderAndShadow: yes", "",
    "[V4+ Styles]",
    "Format: Name, Fontname, Fontsize, PrimaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding",
    # 片头大标题
    "Style: IntroTitle,SimHei,54,&H00FFFFFF,&H001E4D3A,&H001E4D3A,1,0,0,0,100,100,0,0,1,0,0,5,60,60,300,1",
    "Style: IntroSub,SimHei,25,&H00CFE8D8,&H001E4D3A,&H001E4D3A,0,0,0,0,100,100,0,0,1,0,0,5,60,60,380,1",
    "Style: OutroTitle,SimHei,40,&H00FFFFFF,&H001E4D3A,&H001E4D3A,1,0,0,0,100,100,0,0,1,0,0,5,60,60,280,1",
    "Style: OutroSub,SimHei,24,&H00CFE8D8,&H001E4D3A,&H001E4D3A,1,0,0,0,100,100,0,0,1,0,0,5,60,60,372,1",
    "Style: OutroThanks,SimHei,24,&H00CFE8D8,&H001E4D3A,&H001E4D3A,0,0,0,0,100,100,0,0,1,0,0,5,60,60,398,1",
    # 胶囊标题：左上(7)，深绿底框 85%，白字 22px，框内边距 Outline=8
    "Style: Title,SimHei,22,&H00FFFFFF,&H262E3B0E,&H262E3B0E,1,0,0,0,100,100,0,0,3,8,0,7,32,32,48,1",
    # 旁白字幕：底部(2)，白字 25px，黑底 50% 跟随文字宽度（不通栏），距底 64 落 pad 安全区，轻阴影
    "Style: Caption,SimHei,25,&H00FFFFFF,&H00000000,&H80000000,0,0,0,0,100,100,0,0,3,5,1,2,24,24,64,1",
    "", "[Events]",
    "Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text",
]

events = []
events.append(f"Dialogue: 0,{ass_time(0)},{ass_time(INTRO_DUR)},IntroTitle,,0,0,0,,{INTRO_TITLE}")
events.append(f"Dialogue: 0,{ass_time(0)},{ass_time(INTRO_DUR)},IntroSub,,0,0,0,,{INTRO_SUB}")

cursor = INTRO_DUR
for sid, rel, narr, title, cap, extra in SHOTS:
    d = durations[sid]
    if title:
        events.append(
            f"Dialogue: 0,{ass_time(cursor)},{ass_time(cursor+d)},Title,,0,0,0,,"
            f"{{\\fad(0.2,1.5)}}{title}")
    if cap:
        clauses = split_clauses(cap)
        bounds = BOUNDARIES.get(sid, [])
        groups = group_by_sentence(clauses)
        if bounds and len(groups) == len(bounds):
            # 句号句按真实边界 off/dur 对齐；句内逗号小句在句时长内按字数细分
            for gi, group in enumerate(groups):
                b = bounds[gi]
                g_off = cursor + b["off"]
                g_dur = b["dur"]
                glen = sum(len(c) for c in group)
                cc = g_off
                for cl in group:
                    cd = g_dur * len(cl) / glen
                    events.append(
                        f"Dialogue: 0,{ass_time(cc)},{ass_time(cc+cd)},Caption,,0,0,0,,{wrap_cn(cl)}")
                    cc += cd
        else:
            # 无边界或组数不符：回退整段按字数比例分摊
            total_len = sum(len(c) for c in clauses)
            cc = cursor
            for cl in clauses:
                cd = d * len(cl) / total_len
                events.append(
                    f"Dialogue: 0,{ass_time(cc)},{ass_time(cc+cd)},Caption,,0,0,0,,{wrap_cn(cl)}")
                cc += cd
    cursor += d

events.append(f"Dialogue: 0,{ass_time(cursor)},{ass_time(cursor+OUTRO_DUR)},OutroTitle,,0,0,0,,{OUTRO_TITLE}\\N{OUTRO_TITLE2}")
events.append(f"Dialogue: 0,{ass_time(cursor)},{ass_time(cursor+OUTRO_DUR)},OutroSub,,0,0,0,,{OUTRO_SUB}")
events.append(f"Dialogue: 0,{ass_time(cursor)},{ass_time(cursor+OUTRO_DUR)},OutroThanks,,0,0,0,,{OUTRO_THANKS}")
# 片尾板不再烧录复读字幕条：屏上 slogan/数字行已独立承载价值表达，避免与旁白逐字重复。

total = round(cursor + OUTRO_DUR, 3)
with open(ass_path, "w", encoding="utf-8-sig") as f:
    f.write("\n".join(head + events) + "\n")

# ---- 阶段 5：烧字幕 + 混背景乐 ----
bg = os.path.join(ASSETS, "bg-music.mp3")
final = os.path.join(BASE, "塑链项目展示讲解视频-v3.mp4")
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

shutil.rmtree(tmp, ignore_errors=True)
print("FINAL", final, os.path.getsize(final), "bytes", round(total, 2), "s")
with open(os.path.join(ASSETS, "segment-durations-v3.json"), "w", encoding="utf-8") as f:
    json.dump({"intro": INTRO_DUR, "shots": durations, "outro": OUTRO_DUR, "total": total},
              f, ensure_ascii=False, indent=2)
