#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Build the embedded Chinese-English dictionary (about 4000 entries).

Sources:
  * HSK 3.0 word data (itsyujay/hsk3-vocabulary, CC BY 4.0)
  * SUBTLEX-CH word frequencies (Cai & Brysbaert, 2010) for ranking HSK 5-6 words
  * Hand-curated additions/overrides for common words, tech terms and single
    characters whose dictionary senses would be misleading in isolation.

Output: internal/dict/data/dict.tsv
Format: zh <TAB> primary_english <TAB> revkey1|revkey2|...
"""
from __future__ import annotations

import argparse
import csv
import re
import sys
import unicodedata
from collections import defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
HSK_CSV = ROOT / "third_party" / "hsk3-vocabulary" / "hsk3_words.csv"
SUBTLEX_TSV = ROOT / "third_party" / "subtlex-ch" / "SUBTLEX_CH_131210_CE.utf8"
OUT_TSV = ROOT / "internal" / "dict" / "data" / "dict.tsv"
TOTAL = 4000

# ---------------------------------------------------------------------------
# Hand-curated entries: "中文|英文释义1; 英文释义2". First gloss is the output.
# These entries take precedence over HSK entries with the same headword.
# ---------------------------------------------------------------------------
CURATED_SINGLE = r"""
一|one
二|two
两|two; both
三|three
四|four
五|five
六|six
七|seven
八|eight
九|nine
十|ten
百|hundred
千|thousand
万|ten thousand
零|zero
半|half
我|I; me
你|you
您|you
他|he; him
她|she; her
它|it
我们|we; us
你们|you
他们|they; them
她们|they
它们|they
大家|everyone; everybody
自己|oneself
别人|other people; others
谁|who
什么|what
哪|which; where
哪儿|where
哪里|where
这|this
那|that
这些|these
那些|those
这里|here
那里|there
这儿|here
那儿|there
年|year
月|month
日|day; date
天|day; sky
今天|today
明天|tomorrow
昨天|yesterday
现在|now
时候|time; moment; when
时间|time
早|early; morning
晚|late; evening
早上|morning
晚上|evening; night
上午|morning
下午|afternoon
中午|noon
小时|hour
分钟|minute
分|minute; point
秒|second
周|week
星期|week
点|o'clock; a little; point
久|long
先|first; in advance
前|front; before
后|after; behind; back
里|inside; in
外|outside
上|up; on; above
下|down; below
左|left
右|right
东|east
南|south
西|west
北|north
中|middle; in
中间|middle
旁边|side; beside
不|not; no
没|not; have not
很|very
太|too; extremely
都|all; both
也|also; too
和|and; with
跟|with; and
但|but; yet
就|then; just
只|only; just
再|again
又|again; also
还|still; also
最|most
更|even more; more
别|don't
请|please; invite
是|be; yes
有|have; there is
在|at; in; be at
到|arrive; reach
给|give
比|than; compare
为|for; in order to
对|right; correct; toward
错|wrong; mistake
来|come
去|go
回|return; go back
吃|eat
喝|drink
睡|sleep
走|walk; go
跑|run
看|look; watch; see; read
听|listen; hear
说|speak; say; talk
讲|speak; tell
问|ask
读|read; study
写|write
学|learn; study
教|teach
买|buy
卖|sell
拿|take; hold
放|put; place
开|open; drive; turn on
关|close; turn off
做|do; make
用|use
想|think; want; miss
要|want; need
会|can; know how to
能|can; be able to
可以|can; may
爱|love
喜欢|like
怕|fear; be afraid
哭|cry
笑|laugh; smile
唱|sing
跳|jump; dance
飞|fly
游|swim
洗|wash
穿|wear; put on
找|look for; find
等|wait
坐|sit
站|stand
住|live; stay
带|bring; carry
帮|help
让|let; make
叫|call; be called
玩|play; have fun
试|try; test
选|choose
换|change; exchange
忘|forget
记|remember
懂|understand
知道|know
觉得|feel; think
希望|hope; wish
需要|need
开始|start; begin
结束|end; finish
工作|work; job
学习|study; learn
睡觉|sleep
起床|get up
吃饭|eat; have a meal
说话|speak; talk
告诉|tell
回答|answer; reply
帮助|help
发现|find; discover
决定|decide
准备|prepare
使用|use
进行|carry out; conduct
完成|complete; finish
参加|join; take part in
介绍|introduce
讨论|discuss
解释|explain
翻译|translate; translation
输入|input; enter
输出|output
好|good; fine; well
坏|bad; broken
大|big; large
小|small; little
多|many; much
少|few; little
高|tall; high
低|low
长|long
短|short
新|new
旧|old
老|old
年轻|young
快|fast; quick
慢|slow
冷|cold
热|hot
暖|warm
忙|busy
累|tired
饿|hungry
渴|thirsty
胖|fat; chubby
瘦|thin; slim
美|beautiful
漂亮|pretty; beautiful
丑|ugly
难|difficult; hard
容易|easy
真|real; true
假|fake; false
贵|expensive
便宜|cheap
干净|clean
脏|dirty
安静|quiet
吵|noisy
亮|bright
暗|dark
黑|black; dark
白|white
红|red
黄|yellow
蓝|blue
绿|green
紫|purple
灰|gray
甜|sweet
酸|sour
苦|bitter
辣|spicy
咸|salty
香|fragrant; delicious
好吃|delicious; tasty
好玩|fun; amusing
有趣|interesting
无聊|bored; boring
开心|happy
高兴|happy; glad
快乐|happy; joyful
难过|sad
生气|angry
着急|worried; anxious
紧张|nervous
害怕|afraid; scared
舒服|comfortable
困|sleepy
人|person; people
水|water
火|fire
山|mountain
河|river
湖|lake
海|sea
树|tree
花|flower
草|grass
猫|cat
狗|dog
鱼|fish
鸟|bird
猪|pig
牛|cow; ox
羊|sheep; goat
马|horse
鸡|chicken
车|car; vehicle
船|boat; ship
书|book
笔|pen
纸|paper
门|door
窗|window
床|bed
桌|table; desk
家|home; family
国|country
钱|money
雨|rain
雪|snow
风|wind
云|cloud
电|electricity
灯|lamp; light
手机|phone; mobile phone
电话|phone; call
电脑|computer
网络|internet; network
饭|meal; rice
菜|dish; vegetable
肉|meat
蛋|egg
奶|milk
茶|tea
咖啡|coffee
药|medicine
医院|hospital
学校|school
老师|teacher
学生|student
朋友|friend
医生|doctor
店|shop; store
路|road; way
街|street
城市|city
房|house
房间|room
票|ticket
字|character; word
词|word
句子|sentence
话|speech; words
声|sound; voice
颜色|color
名字|name
天气|weather
太阳|sun
月亮|moon
星星|star
问题|question; problem
事|matter; thing
东西|thing; stuff
地方|place
世界|world
生活|life
机会|chance; opportunity
办法|way; method
原因|reason; cause
结果|result
意思|meaning
感觉|feeling
想法|idea
主意|idea; plan
计划|plan
目标|goal
目的|purpose
心|heart; mind
手|hand
脚|foot
头|head
眼睛|eye
耳朵|ear
嘴|mouth
脸|face
身体|body
头发|hair
衣服|clothes
鞋|shoes
帽子|hat
包|bag
钱包|wallet
键盘|keyboard
鼠标|mouse
屏幕|screen
文件|file
邮件|email
密码|password
账号|account
软件|software
硬件|hardware
网站|website
网页|web page
程序|program
数据|data
系统|system
模型|model
英语|English
中文|Chinese
英文|English
汉语|Chinese
单词|word; vocabulary
词典|dictionary
次|time; occurrence
考|test; examine; check
号|number; date
块|piece; yuan
岁|years old
刚|just now; barely
才|only then; just
队|team
查|check; look up
装|install; pretend
遍|time; everywhere
克|gram; overcome
封|seal
挺|quite; very
"""

# Multi-character additions/overrides: everyday phrases, modern tech/work terms.
CURATED_MULTI = r"""
你好|hello; hi
您好|hello
早上好|good morning
下午好|good afternoon
晚上好|good evening
晚安|good night
好的|okay; all right
太棒了|awesome; great
太好了|great; wonderful
辛苦了|thanks for your hard work
麻烦你了|sorry to trouble you
拜托|please; I beg you
没事儿|it's nothing; no problem
没事|it's nothing; no problem
不客气|you're welcome
没关系|it's okay; never mind
不谢|you're welcome
当然可以|of course
没问题|no problem
请进|come in please
请坐|please have a seat
慢走|take care
一路顺风|have a good trip
一路平安|have a safe trip
怎么了|what's wrong
为什么|why
怎么办|what should I do
什么时候|when
在哪里|where
多少钱|how much
多久|how long
人工智能|artificial intelligence; AI
大模型|large language model
大语言模型|large language model
机器学习|machine learning
深度学习|deep learning
神经网络|neural network
自然语言处理|natural language processing
提示词|prompt
提示工程|prompt engineering
生成式人工智能|generative AI
聊天机器人|chatbot
智能助手|AI assistant
语音识别|speech recognition
图像识别|image recognition
云计算|cloud computing
大数据|big data
区块链|blockchain
元宇宙|metaverse
虚拟现实|virtual reality
增强现实|augmented reality
自动驾驶|autonomous driving
电动汽车|electric vehicle; EV
新能源汽车|new energy vehicle
高铁|high-speed rail
二维码|QR code
扫码|scan the code; scan a QR code
网购|online shopping
直播|live streaming; livestream
短视频|short video
视频|video
音频|audio
电子邮件|email
短信|text message; SMS
下载|download
上传|upload
安装|install
卸载|uninstall
更新|update
升级|upgrade
备份|backup
浏览器|browser
搜索引擎|search engine
数据库|database
服务器|server
操作系统|operating system
显示器|monitor
摄像头|camera; webcam
耳机|headphones; earphones
充电器|charger
充电宝|power bank
数据线|data cable
用户名|username
验证码|verification code
链接|link
插件|plugin
驱动|driver
死机|crash; freeze
卡顿|lag; stutter
重启|restart
刷新|refresh
复制|copy
粘贴|paste
剪切|cut
撤销|undo
删除|delete
保存|save
搜索|search
点击|click
登录|log in; login
注册|register; sign up
退出|exit; log out
发布|release; publish
上线|launch; go live
下线|offline; take down
版本|version
功能|feature; function
界面|interface; UI
交互|interaction
体验|experience
用户|user
客户|customer; client
反馈|feedback
优化|optimize; optimization
迭代|iterate; iteration
测试|test; testing
开发|develop; development
设计|design
产品|product
运营|operations
需求|requirement; demand
项目|project
任务|task
会议|meeting
汇报|report; report to
总结|summary; summarize
复盘|review; retrospect
进度|progress
排期|schedule
截止日期|deadline
会议纪要|meeting minutes
文档|document
表格|spreadsheet; table
演示文稿|presentation; slides
加油|come on; keep it up; refuel
突然|suddenly; sudden
发挥|bring into play; give full play to
启示|inspiration; enlighten
只好|have to; be forced to
看似|seem; seemingly
建立|build; establish
表明|show; indicate; make clear
观众|audience; spectator
欢乐|joyful; happy
"""

# Extra glosses for HSK words whose dictionary definition uses a grammar label
# instead of a useful standalone translation. These replace the HSK entry only
# when listed here (headword must still be in HSK L1-6).
BLOCK_HSK = {
    "的话", "似的", "不成", "得了", "嘛", "啦", "之乎者也",
}

# Words that should not be indexed as English -> Chinese keys.
STOP_KEYS = set("""
a an the to of in on at for and or but if is am are was were be been being do does did done
this that these those it its he him his she her hers they them their we us our you your i me my mine
as by with from not no yes so than then too very can could will would shall should may might must
there here when where what which who whom whose why how also only just some any all both each every
other another such own same up down out off over under again more most less least few many much
sb sth oneself ourselves themselves yourself yourselves himself herself itself
""".split())

# Proper nouns / tokens that keep their capitalization inside glosses.
PROPER_WORDS = set("""
I I'm I've I'd I'll China Chinese Beijing Shanghai Mandarin English New Year Spring Festival
Sunday Monday Tuesday Wednesday Thursday Friday Saturday TV QR AI EV UI WeChat Alipay Taobao
Douyin Weibo Asia Africa Europe Antarctica National Day Western East Asian Earth Internet
Mrs Mr Ms Miss Dr
""".split())

USAGE_RE = re.compile(
    r"(?i)(^|\b)("
    r"particle|marker|measure word|measure for|classifier|nominalizer|"
    r"suffix|prefix|structural|used before|used after|used when|used between|"
    r"used to indicate|as in|short for|variant of"
    r")\b"
)
HAN_RE = re.compile(r"[\u3400-\u9fff]")
WORD_RE = re.compile(r"^[a-z][a-z' -]*$")


def clean_segment(raw: str) -> str | None:
    """Turn one dictionary gloss segment into a concise English translation."""
    seg = raw.strip()
    if not seg:
        return None
    seg = seg.replace("’", "'").replace("“", '"').replace("”", '"')
    if USAGE_RE.search(seg):
        return None
    # Drop parenthetical usage notes and Chinese annotations.
    seg = re.sub(r"\([^)]*\)", "", seg)
    seg = re.sub(r"\[[^\]]*\]", "", seg)
    seg = re.sub(r"\s+", " ", seg).strip(" \t.,;:!?\"")
    if not seg or HAN_RE.search(seg):
        return None
    if USAGE_RE.search(seg):
        return None
    # Remove leading "to " for verb glosses.
    seg = re.sub(r"^to\s+", "", seg, flags=re.I)
    # Remove a leading lowercase article "the " (the Internet -> Internet, the moon -> moon).
    m = re.match(r"^the\s+([a-z].*)$", seg)
    if m:
        seg = m.group(1)
    seg = seg.strip(" \t.,;:!?\"'")
    if not seg:
        return None
    # Prefer the first comma-separated alternative for concise output.
    if ", " in seg:
        first = seg.split(", ", 1)[0].strip()
        if len(first) >= 2 and not first.endswith(" etc"):
            seg = first
    seg = re.sub(r"\s+", " ", seg).strip(" \t.,;:!?\"'")
    if not seg or len(seg) > 40:
        return None
    if not re.search(r"[A-Za-z]", seg):
        return None
    # Reject sentences / usage explanations.
    if seg.endswith("...") or "..." in seg or ":" in seg or ";" in seg:
        return None
    if len(seg.split()) > 6:
        return None
    return seg


def clean_gloss(gloss: str) -> tuple[str, list[str]] | None:
    """Return (primary, cleaned_alternatives) or None if not usable."""
    cleaned: list[str] = []
    for part in gloss.split(";"):
        c = clean_segment(part)
        if c and c.lower() not in {x.lower() for x in cleaned}:
            cleaned.append(c)
    if not cleaned:
        return None
    primary = cleaned[0]
    return primary, cleaned


def rev_candidates(cleaned: list[str]) -> list[tuple[str, int]]:
    """Generate (english key, rank) pairs. rank 0 = primary, 1 = secondary."""
    out: list[tuple[str, int]] = []
    seen: set[str] = set()
    for idx, phrase in enumerate(cleaned):
        base_rank = 0 if idx == 0 else 1
        variants = [phrase]
        # "a bit", "the Internet" style: also index without leading article.
        low = phrase.lower()
        for art in ("a ", "an ", "the "):
            if low.startswith(art) and len(low) > len(art) + 1:
                variants.append(phrase[len(art):])
        # Comma-separated alternatives inside one cleaned segment.
        if ", " in phrase:
            variants.extend(p.strip() for p in phrase.split(", "))
        for v in variants:
            v = v.strip()
            if not v or HAN_RE.search(v):
                continue
            # Drop parenthetical leftovers just in case.
            v = re.sub(r"\([^)]*\)", "", v).strip()
            if not v:
                continue
            # Keep original case for proper nouns, lowercase for indexing.
            key = v.lower()
            key = re.sub(r"\s+", " ", key).strip(" -'")
            if not key or key in STOP_KEYS or key in seen:
                continue
            if len(key) > 24 or len(key.split()) > 3:
                continue
            if not WORD_RE.match(key):
                continue
            if key in {"sb", "sth"} or key.startswith("-") or key.endswith("-"):
                continue
            seen.add(key)
            out.append((key, base_rank))
    return out


def format_key(key: str) -> str:
    """Restore capitalization for proper nouns / pronoun I."""
    words = key.split(" ")
    fixed = []
    for i, w in enumerate(words):
        if w == "i":
            fixed.append("I")
        elif w == "i'm":
            fixed.append("I'm")
        elif w in {"china", "chinese", "beijing", "shanghai", "mandarin", "english"}:
            fixed.append(w.capitalize())
        elif w in {"wechat", "alipay", "taobao", "douyin", "weibo", "internet", "earth", "ai", "ev", "ui", "qr"}:
            # Common tech acronyms / brand names keep canonical spelling.
            fixed.append({"wechat": "WeChat", "alipay": "Alipay", "taobao": "Taobao", "douyin": "Douyin",
                          "weibo": "Weibo", "internet": "Internet", "earth": "Earth", "ai": "AI",
                          "ev": "EV", "ui": "UI", "qr": "QR"}[w])
        else:
            fixed.append(w)
    return " ".join(fixed)


def parse_curated(text: str) -> list[dict]:
    entries: list[dict] = []
    seen: set[str] = set()
    for lineno, line in enumerate(text.strip().splitlines(), 1):
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        if "|" not in line:
            raise ValueError(f"bad curated line {lineno}: {line!r}")
        zh, gloss = [x.strip() for x in line.split("|", 1)]
        if zh in seen:
            raise ValueError(f"duplicate curated headword: {zh}")
        seen.add(zh)
        parsed = clean_gloss(gloss)
        if not parsed:
            raise ValueError(f"curated gloss unusable: {zh} | {gloss}")
        primary, cleaned = parsed
        primary = format_key(primary.lower()) if primary.islower() else primary
        entries.append({
            "zh": zh, "primary": primary, "cleaned": cleaned,
            "source": "curated", "group": 0, "level": 0, "order": len(entries),
        })
    return entries


def load_subtlex(path: Path) -> dict[str, int]:
    counts: dict[str, int] = {}
    with path.open("r", encoding="utf-8-sig", newline="") as f:
        reader = csv.DictReader(f, delimiter="\t")
        for row in reader:
            w = (row.get("Word") or "").strip()
            try:
                c = int(float(row.get("WCount") or 0))
            except ValueError:
                c = 0
            if w and c > counts.get(w, 0):
                counts[w] = c
    return counts


def load_hsk(path: Path) -> list[dict]:
    rows: list[dict] = []
    with path.open("r", encoding="utf-8-sig", newline="") as f:
        for r in csv.DictReader(f):
            if r["level"] not in {"1", "2", "3", "4", "5", "6"}:
                continue
            rows.append({
                "zh": r["hanzi"].strip(),
                "gloss": r["en"].strip(),
                "level": int(r["level"]),
                "no": int(r["no"]),
            })
    return rows


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--total", type=int, default=TOTAL)
    args = ap.parse_args()

    curated = parse_curated(CURATED_SINGLE) + parse_curated(CURATED_MULTI)
    curated_zh = {e["zh"] for e in curated}
    curated_single_count = sum(1 for e in curated if len(e["zh"]) == 1)
    print(f"curated entries: {len(curated)} (single-char: {curated_single_count})")

    counts = load_subtlex(SUBTLEX_TSV)
    rows = load_hsk(HSK_CSV)

    # Deduplicate by headword, keeping the first (lowest-level, highest-priority) entry.
    unique: list[dict] = []
    seen: set[str] = set()
    for r in rows:
        if r["zh"] in seen:
            continue
        seen.add(r["zh"])
        unique.append(r)

    # Multi-character HSK candidates only: single characters are curated by hand.
    hsk_multi: list[dict] = []
    skipped = {"curated": 0, "single": 0, "usage": 0, "long": 0, "blocked": 0}
    for r in unique:
        zh = r["zh"]
        if len(zh) < 2:
            skipped["single"] += 1
            continue
        if zh in curated_zh:
            skipped["curated"] += 1
            continue
        if zh in BLOCK_HSK:
            skipped["blocked"] += 1
            continue
        parsed = clean_gloss(r["gloss"])
        if not parsed:
            skipped["usage"] += 1
            continue
        primary = parsed[0]
        # Output primary should stay concise; fall back to the next valid gloss if not.
        primary = format_key(primary.lower()) if primary.islower() else primary
        if len(primary) > 36 or len(primary.split()) > 5:
            skipped["long"] += 1
            continue
        hsk_multi.append({
            "zh": zh, "primary": primary, "cleaned": parsed[1],
            "source": f"HSK{r['level']}", "group": 1, "level": r["level"],
            "order": len(hsk_multi), "wcount": counts.get(zh, 0),
        })

    target_hsk = args.total - len(curated)
    if target_hsk <= 0:
        raise SystemExit("curated entries exceed target total")
    core = [e for e in hsk_multi if e["level"] <= 4]
    upper = [e for e in hsk_multi if e["level"] >= 5]
    # Rank HSK 5-6 words by subtitle frequency (descending), then level and original order.
    upper.sort(key=lambda e: (-e["wcount"], e["level"], e["order"]))
    need = target_hsk - len(core)
    if need < 0 or need > len(upper):
        raise SystemExit(f"cannot fill target: need={need}, upper available={len(upper)}")
    chosen_hsk = core + upper[:need]
    chosen_hsk.sort(key=lambda e: (e["level"], e["order"]))

    entries = curated + chosen_hsk
    if len(entries) != args.total:
        raise SystemExit(f"expected {args.total} entries, got {len(entries)}")

    # Build English -> Chinese index. Lower tuple wins.
    # Only unambiguous, concise English keys are indexed.
    best: dict[str, tuple[tuple[int, int, int], str]] = {}
    for idx, e in enumerate(entries):
        cands = rev_candidates(e["cleaned"])
        for key, rank in cands:
            score = (e["group"], rank, idx)
            if key not in best or score < best[key][0]:
                best[key] = (score, e["zh"])

    # Extra hand-written reverse keys for curated tech/brand terms where the
    # lowercased key would be ambiguous or the acronym is more natural.
    extra_rev = {
        "AI": "人工智能", "EV": "电动汽车", "QR code": "二维码", "UI": "界面",
        "WeChat": "微信", "Alipay": "支付宝", "Taobao": "淘宝", "Douyin": "抖音",
        "Weibo": "微博", "LLM": "大模型", "NLP": "自然语言处理",
    }
    for k, zh in extra_rev.items():
        if any(e["zh"] == zh for e in entries) and k.lower() not in best:
            best[k.lower()] = ((0, 0, -1), zh)

    per_entry: dict[str, list[str]] = defaultdict(list)
    for key, (_, zh) in best.items():
        per_entry[zh].append(key)

    OUT_TSV.parent.mkdir(parents=True, exist_ok=True)
    with OUT_TSV.open("w", encoding="utf-8", newline="\n") as f:
        f.write("# TypeTranslate local dictionary (4000 entries)\n")
        f.write("# Sources: HSK 3.0 word data by Yujay (hanzidrill.com/open-data), CC BY 4.0; SUBTLEX-CH (Cai & Brysbaert, 2010); curated additions.\n")
        f.write("# Columns: zh<TAB>primary_english<TAB>english_reverse_keys\n")
        for e in entries:
            keys = sorted(per_entry.get(e["zh"], []), key=lambda k: (len(k), k))
            f.write(f"{e['zh']}\t{e['primary']}\t{'|'.join(keys)}\n")

    # ---------------- report ----------------
    print(f"HSK multi candidates: {len(hsk_multi)} (skipped: {skipped})")
    print(f"HSK core L1-4 multi: {len(core)}, L5-6 upper taken: {need} of {len(upper)}")
    print(f"total entries: {len(entries)} -> {OUT_TSV.relative_to(ROOT)} ({OUT_TSV.stat().st_size} bytes)")
    print(f"reverse keys: {len(best)}")
    dups = {k: v for k, v in best.items() if False}
    single_total = sum(1 for e in entries if len(e["zh"]) == 1)
    print(f"single-char entries: {single_total}, multi-char entries: {len(entries) - single_total}")
    print("cutoff WCount (HSK5-6 last taken):", upper[need - 1]["wcount"] if need else "n/a")
    print("\n--- spot checks (zh -> en) ---")
    zh_map = {e["zh"]: e["primary"] for e in entries}
    for zh in ["你好", "苹果", "电脑", "学习", "工作", "后", "还", "只", "考", "一块儿", "一直", "通过",
               "加油", "人工智能", "大模型", "下载", "会议纪要", "谢谢", "对不起", "没关系", "晚安", "马上", "突然"]:
        print(f"  {zh}: {zh_map.get(zh, 'MISSING')}")
    print("\n--- spot checks (en -> zh) ---")
    for key in ["hello", "apple", "computer", "study", "learn", "good", "important", "ai", "download", "meeting", "model", "prompt", "log in", "thank you", "good night", "only", "after", "still", "test", "translate"]:
        b = best.get(key)
        print(f"  {key}: {b[1] if b else 'MISSING'}")
    # Fail loudly on missing critical words.
    must_zh = ["你好", "谢谢", "苹果", "电脑", "人工智能", "大模型", "下载", "翻译", "后", "只"]
    missing = [w for w in must_zh if w not in zh_map]
    if missing:
        raise SystemExit(f"critical zh entries missing: {missing}")
    must_rev = ["hello", "apple", "computer", "study", "good", "download", "artificial intelligence", "ai", "thank you"]
    missing_rev = [k for k in must_rev if k not in best]
    if missing_rev:
        raise SystemExit(f"critical reverse keys missing: {missing_rev}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
