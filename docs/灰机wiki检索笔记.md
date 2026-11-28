---
name: warframe-huijiwiki
description: 检索非官方 Warframe 中文维基（warframe.huijiwiki.com，灰机wiki）的页面，包括武器/战甲/MOD/任务/角色等条目。当用户给 huijiwiki 链接、提到"灰机wiki/Warframe中文维基"、或要求查询星际战甲相关物品、机制、掉落、配卡数据时使用。
---

# Warframe 灰机 wiki 检索

站点：`https://warframe.huijiwiki.com`（MediaWiki + 灰机定制扩展，语言 中文，条目名多为**英文原文**）。

## 关键结论（先看这里）

**不要抓 HTML 页面**（`/wiki/XXX`）。条目的正文大部分由模板 + `{{#Html:Ajaxload}}` 在客户端渲染，HTML 版常出现内容截断、表格退化、导航条淹没正文。**用两种方式取纯 wikitext**：

1. `https://warframe.huijiwiki.com/wiki/<页面名>?action=raw` —— **首选**，一次拿全页 wikitext，不走 API。
2. API：`https://warframe.huijiwiki.com/api.php?action=parse&page=<页面名>&prop=wikitext&format=json`
   - 单节：追加 `&section=0`（=引言/信息框那段）
   - 逐节抓比 `section=0|1` 更稳；节号从 0 起
   - `redirects=1` 处理重定向；`prop=categories|links|templates` 可查分类/链出/模板

**失效写法（别用）**：
- `api.php?action=raw` → `badvalue: Unrecognized value for parameter "action": raw`
- `&_referrer=` 对 action=parse 无意义（只会产生 `Unrecognized parameter` warning），仅 opensearch 需要
- `prop=text` 返回整页 HTML（含全站战甲导航条，几十 KB 噪音），仅调试用
- **`list=categorymembers` 恒为空**：`?action=query&list=categorymembers&cmtitle=Category:堕落MOD` 返回 `{"categorymembers":[]}`，`Category:Orokin` 才有内容（分类是本 wiki 手动维护的，大量条目没挂分类）。**别指望分类枚举，改用 `list=search` + `intitle:`**
- `list=allcategories&acprefix=<前缀>` 仅用于粗查分类名存在与否

## 标准检索流程

```
① 定位页面名
   https://warframe.huijiwiki.com/api.php?action=opensearch&format=json&formatversion=2&search=<关键词>&limit=10&suggest=true&_referrer=warframe.huijiwiki.com
   → JSON [查询词, [标题...], [描述...], [URL...]]
   中文关键词可搜，但主条目标题通常是英文。

①' 兜底检索（opensearch 无结果/结果太杂时）
   https://warframe.huijiwiki.com/api.php?action=query&list=search&srsearch=<词>&format=json&srlimit=10
   前缀限定最准：srsearch=intitle:堕落  → 39 条；intitle:卡 → 54 条
   ⚠ 中文分词很松，搜「堕落卡」totalhits=606 全是噪音；别信 totalhits，靠 intitle: 收敛
   ⚠ 玩家口语（如「堕落卡」）不等于条目名（正解是「堕落MOD」）——先猜正式名再搜

② 取正文
   https://warframe.huijiwiki.com/wiki/<标题>?action=raw
   特殊字符 URL 编码：Khora 组合包 → Khora_%E7%BB%84%E5%90%88%E5%8C%85

③ 正文不够（数据在子页）
   战甲/武器主条目只放简介+制作需求，技能、MOD、配装都在子页：
   <页名>/Abilities | /Prime | /Patch History | /Equip | /Media
   /wiki/<页名>/Abilities?action=raw
```

## 页面结构规律（以战甲 Khora 为例）

- `{{Warframe/DE|name=...}}` — 信息框数据源
- `{{Quote|...|[[Lotus]]}}` — 台词
- `'''发布时间：'''2018年4月20日` — 直接写在 wikitext 里
- `{{BuildRequire/Warframe|...}}` — 制作材料：`market`（商店白金价）、`blueprint`、`helmet/chassis/systemsbuild1..4` + `amount` + `*buildcredits`（各 15000 现金）、`buildresourceamount`（部件数）
- `{{Acquisition|...}}` — 获取方式，带 `[[页面|中文名]]` 内链（如 `[[Sanctuary Onslaught|圣殿突袭]]`）
- `==小常识{{anchor|Trivia}}==` — 冷知识
- 尾部：`{{#set:icon=...}}`、`{{WarframeNav}}`、`[[分类:战甲]]`、`[[en:Khora]]`、`{{#Html:Ajaxload}}`
- 子页 `Khora/Abilities`：`=={{被动名称|驯化}}==` + `{{:Whipclaw|cardonly}}` 这类**跨页面 transclude**，真实数据在独立条目（如 `Whipclaw`）；`{{AbilityModBenefits}}` 给出各技能吃哪些属性（Strength/Duration/Range）

通用结构：`{{Infobox}}`/专用模板 → 引言 → `==xxx==` 分节（`{{anchor|英文}}`）→ `{| class="wikitable mw-collapsible"` 表格 → 分类与跨语言链接。

## 抽取与总结注意

- 翻译提示要忽略：`Entrati（翻译提示：阿尔布雷希特•英择谛）` → 直接写标准译名。
- 折叠表格 `mw-collapsible mw-collapsed` 在 `action=raw` 下完整可取；HTML 版可能截断。
- 掉率/数值通常不在主条目，而在物品自己的条目或 `Module:` 数据里；先搜再抓。
- **`?action=raw` 返回 200 但正文只有一行 `#REDIRECT [[目标页]]`（或 `#重定向`）→ 这是重定向，不是空页**，立刻抓目标页。已知：`Orokin_Vault` → `火卫二#Orokin宝库`、`Dragon_Key` → `龙钥`、`Corrupted` → `堕落者`、`Orokin_Derelict` → `被遗弃的Orokin船只`。
- **中文页名 URL 编码错一个字就 404（空 body）**：`龙钥` = `%E9%BE%99%E9%92%A5`（钥 U+94A5）。别手写编码，从 opensearch 返回的 URL 里抄，或用 API 取 wikitext（API 不吃页面名编码）。
- `parse&prop=categories` 能拿到真实分类（`堕落者` → `敌人`/`堕落者`/`更新8`），比 categorymembers 可靠。
- 掉落表常用 `{{MissionDropByTier|<Tier名>}}` 模板（如 `dv` = Orokin宝库），实际数据在数据模块里，raw 拿不到表体 → 需要具体概率时另找来源。

## 实战记录：堕落MOD 出处（验证本方法论）

- 口语「堕落卡」= 正式条目「堕落MOD」（Corrupted Mods）。
- 出处：**火卫二（Deimos）遗迹任务的 Orokin 宝库**。开宝库要「龙钥」，开时消耗；每次任务结算只给 **1 张**堕落MOD。
- 宝库不出现在**刺杀**和**防御**任务。拿到文物后全图敌人变堕落单位（Corrupted），携带者随机获得一种龙钥负效果（若不是开锁者拿文物，则叠加两种 → 可能双重蹒跚 = 移速降到 25%）。负效果持续到撤离。
- 龙钥 4 种（氏族道场 **Orokin实验室** 研究蓝图；制造 500 现金 + 250 铁氧体 + 10 虚空残渣，1 分钟）：
  | 龙钥 | 负面 |
  |---|---|
  | 残血 | −75% 生命总量 |
  | 腐朽 | −75% 护盾总量（护盾保险最多 0.33 秒） |
  | 熄灭 | −75% 武器基础伤害总量 |
  | 蹒跚 | −50% 移动速度 |
- 应对：Inaros/Nidus 无护盾适合带腐朽；Volt 加速/Unairu「不动如山」抵蹒跚；熄灭**不影响**战甲技能伤害、不影响固定伤害MOD（Concealed Explosives、Thunderbolt），但扫描极慢；用指挥官可直接规避龙钥负面。
- 更新 23.10 起可同时带 4 把龙钥 → **单人必开**；龙钥在无尽回廊/双衍王境/孤独纪事中无效。
- 常用节点：火卫二 **捕获 Horend**（最简单）；星察登陆艇「Orokin之眼」可标记宝库。
- 堕落MOD 是**双属性**（一增一减），**不能通过「转换」获得**。
- 沿革：Orokin Derelict 在更新 29（2020-08-25）前是独立星图地点，之后并入火卫二并取消进入钥匙。
