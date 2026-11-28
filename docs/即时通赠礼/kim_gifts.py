# -*- coding: utf-8 -*-
"""Warframe 即时通(KIM)赠礼对照表 -> xlsx"""
import xlsxwriter

OUT = r"E:\AGENT\Default\Warframe即时通_赠礼对照表.xlsx"

# 每人：用户名, 姓名, 生日, 喜欢什么, 20档, 10档, 5档, 送法
CHARS = [
    ("Broadsword", "亚瑟", "11月3日", "爱做饭；实用派；早起叫不醒全队",
     ["即时烹™ 烤面包机", "即时通™ 广播系统", "即时烹™ 小烤箱", "即时烹™ 微波炉"],
     ["绿色大猩猩™ 丙烷罐"],
     ["即时用™ 金属钥匙扣系列", "即时用™ 金属饭盒"],
     "四个20里先拿小烤箱(库存1)；之后记事/做饭类轮着送"),
    ("Salem", "埃莉诺", "11月2日", "怀念记者生涯；想接触自然；爱深聊",
     ["即时用™ 吊挂式花盆"],
     ["文房雅玩™ 记事本"],
     ["文房雅玩™ 活页夹", "文房雅玩™ 钢笔", "文房雅玩™ 铅笔", "即时用™ 枕头"],
     "花盆唯一20且库存1，优先；其余用纸笔类补"),
    ("Belladona ~{@", "莱蒂西娅", "2月14日", "咖啡续命；养宠物鼠；医疗兵；讨厌被浪费时间",
     ["即时烹™ 咖啡机"],
     ["即时用™ 医疗包"],
     ["文房雅玩™ 咖啡杯", "即时用™ 咖啡杯", "即时用™ 枕头", "即时用™ 纸板箱"],
     "咖啡机一次性拿下；之后医疗包+杯子"),
    ("H16h V0l7463", "阿米尔", "5月23日", "机器人、游戏、科技；话多；怕被嘲笑",
     ["即时灵™ 无线耳机", "即时通™ 曲棍球台"],
     ["即时通™ 256图形处理器", "即时享™ 游戏系统", "即时享™ 游戏显示器", "即时通™ 840高清电视"],
     ["—"],
     "最省心：科技/游戏类必中；10档多，可连送几天"),
    ("xX GLIMMER Xx", "碧", "7月10日", "On-lyne粉丝；机车/机械师；怕被当成花瓶",
     ["线上时代《男孩们归来》", "即时灵™ 无线耳机", "即时通™ 扬声器系统", "泽威拉电动车™"],
     ["—"],
     ["即时用™ 汽油罐（大）", "即时用™ 各种路标"],
     "四件20全是库存1，最需规划；耳机与阿米尔抢库存"),
    ("Soldja1Shot1kil", "昆西", "12月4日", "打英择谛海报；靠跟本地人换货；爱调情",
     ["即时通™ 数码摄影机"],
     ["即时通™ 音视频接收器", "即时通™ 扬声器"],
     ["即时通™ 移动电话", "文房雅玩™ 即印海报", "《战友结社》系列录像带"],
     "影视/海报类最对味；贵价电子货=他的生意本钱"),
]

# 全部礼物：名称, 好感档, 库存, 售价, 适配对象, 说明
ITEMS = [
    ("即时烹™ 烤面包机", 20, 2, 20000, "亚瑟", "四组电热管十档加热，完美早餐"),
    ("即时通™ 广播系统", 20, 1, 20000, "亚瑟", "全队叫人起床神器"),
    ("即时烹™ 小烤箱", 20, 1, 20000, "亚瑟", "无完整厨房也能做复杂料理"),
    ("即时烹™ 微波炉", 20, 1, 20000, "亚瑟", "智能解冻+10秒爆米花"),
    ("绿色大猩猩™ 丙烷罐", 10, 2, 20000, "亚瑟", "给烤炉/小烤箱供气"),
    ("即时用™ 金属钥匙扣系列", 5, 4, 20000, "亚瑟 · 通用", "一盒100个，凑数用"),
    ("即时用™ 吊挂式花盆", 20, 1, 20000, "埃莉诺", "把自然带进室内"),
    ("文房雅玩™ 记事本", 10, 2, 20000, "埃莉诺", "一包10本横线本"),
    ("文房雅玩™ 活页夹", 5, 4, 20000, "埃莉诺 · 通用", "一包5份"),
    ("文房雅玩™ 钢笔", 5, 4, 20000, "埃莉诺 · 通用", "一包50支，蓝黑随机"),
    ("文房雅玩™ 铅笔", 5, 4, 20000, "埃莉诺 · 通用", "一包100支，不含卷笔刀"),
    ("即时用™ 枕头", 5, 4, 20000, "埃莉诺 · 莱蒂 · 通用", "最百搭的5档"),
    ("即时烹™ 咖啡机", 20, 1, 20000, "莱蒂西娅", "专利“偷喝一杯”功能"),
    ("即时用™ 医疗包", 10, 2, 20000, "莱蒂西娅", "她总缺这些东西"),
    ("文房雅玩™ 咖啡杯（纸杯）", 5, 4, 20000, "莱蒂西娅", "一包200个，可降解"),
    ("即时用™ 咖啡杯（马克杯）", 5, 4, 20000, "莱蒂西娅", "两件套"),
    ("即时用™ 纸板箱", 5, 4, 20000, "莱蒂西娅 · 通用", "给她的宠物鼠用"),
    ("即时灵™ 无线耳机", 20, 1, 20000, "阿米尔 · 碧", "⚠两人共用，只能送一次库存"),
    ("即时通™ 曲棍球台", 20, 1, 20000, "阿米尔", "桌上曲棍球"),
    ("即时通™ 256图形处理器", 10, 2, 20000, "阿米尔", "支持VHS与复合输出"),
    ("即时享™ 游戏系统", 10, 2, 20000, "阿米尔", "街机进客厅"),
    ("即时享™ 游戏显示器", 10, 2, 20000, "阿米尔", "只兼容即时享系统"),
    ("即时通™ 840高清电视", 10, 4, 20000, "阿米尔", "顶级CRT，4:3比例"),
    ("线上时代《男孩们归来》", 20, 1, 20000, "碧", "经典曲目+混音"),
    ("即时通™ 扬声器系统", 20, 1, 20000, "碧", "带放大器一体式"),
    ("泽威拉电动车™", 20, 1, 20000, "碧", "原子摩托的工程团队打造"),
    ("即时用™ 汽油罐（大）", 5, 4, 20000, "碧", "机车/电动车燃料"),
    ("即时用™ 各种路标", 5, 4, 20000, "碧", "凑数"),
    ("即时通™ 数码摄影机", 20, 1, 20000, "昆西", "多晶硅LCD，邻里焦点"),
    ("即时通™ 音视频接收器", 10, 2, 15000, "昆西", "全场唯一15,000的礼物"),
    ("即时通™ 扬声器", 10, 2, 20000, "昆西", "单个500瓦，需接收器"),
    ("即时通™ 移动电话", 5, 4, 20000, "昆西", "终身坚不可摧"),
    ("文房雅玩™ 即印海报", 5, 4, 20000, "昆西", "英择谛海报=他的靶子"),
    ("《战友结社》系列录像带", 5, 4, 20000, "昆西", "6盘一盒"),
    ("即时用™ 枕头", None, 0, 0, "", ""),  # placeholder replaced below
]
# 去重：枕头已在前面列出
ITEMS = [i for i in ITEMS if i[0] != "即时用™ 枕头" or i[1] is not None]
ITEMS = [i for i in ITEMS if i[1] is not None]

UNIVERSAL = [
    ("文房雅玩™ 荧光笔", 4, "一包50支多彩"),
    ("文房雅玩™ 便利贴", 4, "一包100张"),
    ("文房雅玩™ 鼠标垫", 4, "50个黑色"),
    ("文房雅玩™ 高级计算器", 2, "保存两项历史运算"),
    ("即时用™ 灭火器", 2, "应急"),
    ("即时灵！™ 派对灯", 1, "兼作探照灯"),
    ("即时用™ 派对纸帽", 4, "派对"),
    ("即时用™ 披萨盒", 2, "不含披萨"),
    ("即时用™ 自行车", 1, "即时用™ 自行车"),
    ("即时用™ 金属饭盒", 2, "带饭用"),
    ("即时用™ 汽油罐（小）", 4, "比大罐小"),
    ("文房雅玩™ 办公电话", 1, "九条保留线"),
    ("即时灵！™ 手提音响", 2, "响彻街区"),
    ("即时灵！™ 便携式电视机", 2, "带调谐器"),
]

wb = xlsxwriter.Workbook(OUT)

BR = wb.add_format({"bold": True, "bg_color": "#1F3864", "font_color": "white",
                    "border": 1, "align": "center", "valign": "vcenter", "text_wrap": True})
TITLE = wb.add_format({"bold": True, "font_size": 15, "font_color": "#1F3864"})
SUB = wb.add_format({"font_color": "#666666", "font_size": 9})
CELL = wb.add_format({"border": 1, "valign": "top", "text_wrap": True})
CEN = wb.add_format({"border": 1, "valign": "vcenter", "align": "center"})
NAME = wb.add_format({"border": 1, "bold": True, "valign": "vcenter", "align": "center", "bg_color": "#EEF2F8"})
F20 = wb.add_format({"border": 1, "valign": "top", "text_wrap": True, "bg_color": "#FFF0D6"})
F10 = wb.add_format({"border": 1, "valign": "top", "text_wrap": True, "bg_color": "#EAF4FF"})
F5 = wb.add_format({"border": 1, "valign": "top", "text_wrap": True, "bg_color": "#F1F1F1"})
WARN = wb.add_format({"border": 1, "valign": "top", "text_wrap": True, "font_color": "#C00000"})
NUM = wb.add_format({"border": 1, "align": "center", "valign": "vcenter"})
MONEY = wb.add_format({"border": 1, "align": "right", "valign": "vcenter", "num_format": "#,##0"})
H20 = wb.add_format({"bold": True, "border": 1, "align": "center", "bg_color": "#FFF0D6"})
H10 = wb.add_format({"bold": True, "border": 1, "align": "center", "bg_color": "#EAF4FF"})
H5 = wb.add_format({"bold": True, "border": 1, "align": "center", "bg_color": "#F1F1F1"})

# ---------- Sheet 1: 六人速查 ----------
ws = wb.add_worksheet("六人速查")
ws.hide_gridlines(2)
ws.set_column("A:A", 11)
ws.set_column("B:B", 12)
ws.set_column("C:C", 9)
ws.set_column("D:D", 20)
ws.set_column("E:E", 30)
ws.set_column("F:F", 28)
ws.set_column("G:G", 26)
ws.set_column("H:H", 30)
ws.merge_range("A1:H1", "Warframe 即时通 · 六人组赠礼速查", TITLE)
ws.merge_range("A2:H2", "好感只升不降｜每人对每件物品库存独立｜每日 UTC 0:00(北京 08:00) 重置｜聊天后送礼次数重置，一天最多可送3次", SUB)
hdr = ["用户名", "姓名", "生日", "喜好", "20 好感（最优先）", "10 好感", "5 好感（凑数）", "送礼思路"]
for c, h in enumerate(hdr):
    ws.write(2, c, h, BR)
r = 3
for user, name, bday, like, g20, g10, g5, tip in CHARS:
    ws.set_row(r, 74)
    ws.write(r, 0, user, CELL)
    ws.write(r, 1, name, NAME)
    ws.write(r, 2, bday, CEN)
    ws.write(r, 3, like, CELL)
    ws.write(r, 4, "\n".join("· " + x for x in g20), F20)
    ws.write(r, 5, "\n".join("· " + x for x in g10) if g10 != ["—"] else "—", F10)
    ws.write(r, 6, "\n".join("· " + x for x in g5), F5)
    fmt = WARN if "抢" in tip else CELL
    ws.write(r, 7, tip, fmt)
    r += 1

ws.write(r + 1, 0, "⚠ 唯一库存冲突：即时灵™ 无线耳机 —— 阿米尔 20 档、碧 20 档，库存仅 1，先决定给谁", WARN)
ws.merge_range(r + 1, 0, r + 1, 7,
               "⚠ 唯一库存冲突：即时灵™ 无线耳机 —— 阿米尔 20 档与碧 20 档共用，库存仅 1，先决定给谁", WARN)

# ---------- Sheet 2: 全部礼物 ----------
ws2 = wb.add_worksheet("全部礼物清单")
ws2.hide_gridlines(2)
ws2.set_column("A:A", 30)
ws2.set_column("B:B", 9)
ws2.set_column("C:C", 7)
ws2.set_column("D:D", 10)
ws2.set_column("E:E", 22)
ws2.set_column("F:F", 34)
ws2.merge_range("A1:F1", "直礼网全部礼物（按好感档从高到低）", TITLE)
ws2.merge_range("A2:F2", "库存为该物品全局库存（每人独立计算）；未标注对象的为通用 5 档，谁都能送", SUB)
for c, h in enumerate(["礼物名称", "好感", "库存", "售价(霍币)", "让谁满意", "说明"]):
    ws2.write(2, c, h, BR)

ordered = sorted(ITEMS, key=lambda x: -x[1])
r2 = 3
for nm, ch, stock, price, who, desc in ordered:
    fmt = F20 if ch == 20 else (F10 if ch == 10 else F5)
    if "⚠" in desc:
        fmt = WARN
    ws2.write(r2, 0, nm, fmt)
    ws2.write(r2, 1, ch, H20 if ch == 20 else (H10 if ch == 10 else H5))
    ws2.write(r2, 2, stock, NUM)
    ws2.write(r2, 3, price, MONEY)
    ws2.write(r2, 4, who, CELL)
    ws2.write(r2, 5, desc, fmt)
    r2 += 1

r2 += 1
ws2.write(r2, 0, "通用 5 档（六人都不挑，只值 5 点，留着填空）", BR)
ws2.merge_range(r2, 0, r2, 5, "通用 5 档（六人都不挑，只值 5 点，留着填空）", BR)
r2 += 1
for nm, stock, desc in UNIVERSAL:
    ws2.write(r2, 0, nm, F5)
    ws2.write(r2, 1, 5, H5)
    ws2.write(r2, 2, stock, NUM)
    ws2.write(r2, 3, 20000, MONEY)
    ws2.write(r2, 4, "通用", CELL)
    ws2.write(r2, 5, desc, F5)
    r2 += 1

# ---------- Sheet 3: 机制 ----------
ws3 = wb.add_worksheet("机制要点")
ws3.hide_gridlines(2)
ws3.set_column("A:A", 16)
ws3.set_column("B:B", 78)
ws3.merge_range("A1:B1", "机制要点与常见坑", TITLE)
rows = [
    ("每日三渠道", "聊天 1 次｜送礼 1 次｜赏金随行 1 次。全部 UTC 0:00 重置（北京 08:00）。"),
    ("聊天", "金色闪亮选项大概率涨好感；严肃/沉重对话不发光，但也可能涨。聊砸不掉级。"),
    ("送礼", "合口味才涨；聊天结束后送礼次数会重置，生日留言也会重置 → 时机对一天可送 3 次。"),
    ("赏金", "必定涨，数值固定不看难度；必须是已在即时通做完自我介绍的人。若该成员是任务通讯员则不会被分到。"),
    ("好感等级", "平淡 → 友好 → 喜欢 → 信任 → 亲密 → 挚友/热恋。"),
    ("解锁要求", "4 级六人组集团要求六人全部达到「喜欢」。恋爱可选，但等级是硬的。"),
    ("约会门槛", "碧/阿米尔/昆西 信任；亚瑟/莱蒂西娅/埃莉诺 亲密。同一时间只能约会一人。"),
    ("初见", "必须先完成自我介绍对话，才能聊天、送礼、赏金随行。"),
    ("重置", "「忘却」会清空所有人对话历史与好感，每 4 周冬季可选项之一，慎用。"),
    ("生日", "档案内可看；日历时序在后房或作战基地才能翻。"),
]
for i, (k, v) in enumerate(rows):
    ws3.write(i + 2, 0, k, NAME)
    ws3.write(i + 2, 1, v, CELL)
    ws3.set_row(i + 2, 30)

wb.close()
print("OK:", OUT)
