# 灰机 wiki 抓取方法

中文名与星系名全部来自灰机 wiki（`warframe.huijiwiki.com`），**绝不手写、不猜、不补**。

## 为什么必须用「人工抓取 + 快照」

灰机 wiki 对本机 `node` / `python` / `curl` / `Invoke-WebRequest` 直连**一律返回
Cloudflare 403**（`请稍候…` 挑战页）。只有带浏览器指纹的抓取通道能取回内容。

所以流程是：**人工（或带指纹的工具）抓取 → 落到 `data/fixtures/*.json` → 脚本做纯本地换算**。
脚本本身从不联网访问灰机，这样也保证了构建可复现。

---

## 1. `Data:UserDict.json`（社区词库，**优先来源**）

页面原文 349,909 字节。**`action=raw` 只能拿到前约 100 KB，会被截断，不要试图抓整页。**

正确做法是让 wiki 自己求值：`模块:Translate` 导出 `ToChineseCI`，模板 `{{Ch|英文名}}`
就是它的封装。用 `action=parse` 的 `text=` 参数在沙箱里跑模板，逐个名字拿返回值：

```
GET https://warframe.huijiwiki.com/api.php
      ?action=parse
      &contentmodel=wikitext
      &prop=text
      &format=json
      &formatversion=2
      &text=@@%7B%7BCh|Cedo%20Prime%7D%7D|@@%7B%7BCh|Voruna%20Prime%7D%7D...
```

- 每个名字前面加 `@@` 当分隔符，返回 HTML 里按 `@@` 切开即可。
- 返回中文 → 收录；返回英文原名 → 该词条没有中文，交给 `Data:DictCY.tabx` 兜底。
- 每批 44 个名字，URL 约 1.5 KB，稳定可靠。

### ⚠ 两个必须避开的 URL 编码坑

| 字符 | 必须写成 | 不写会怎样 |
| --- | --- | --- |
| `#` | `%23` | 被当成 URL 锚点，后面的内容全被截掉 |
| `&` | `%26` | MediaWiki 当成下一个查询参数，`Cobra & Crane Prime` 之后整批丢失 |

### 快照格式（`data/fixtures/userdict.json`）

```json
{
  "source": "https://warframe.huijiwiki.com/wiki/模块:Translate（数据页 Data:UserDict.json，社区词库）",
  "method": "api.php?action=parse&contentmodel=wikitext&prop=text + {{Ch|<英文名>}} 逐名解析",
  "fetchedAt": "2026-11-28",
  "note": "仅收录返回值为中文的条目；与英文同名、或返回英文的条目视为无中文，不收录。",
  "stats": { "total": 176, "translated": 116, "sameAsEnglish": 60 },
  "items": { "Cedo Prime": "塞多Prime" }
}
```

---

## 2. `Data:DictCY.tabx`（官方对照表，**兜底来源，当前贡献 0 条**）

```
action=parse&page=Data%3ADictCY.tabx&prop=wikitext
```

返回的是一段 JSON 字符串（`{"description":…,"schema":…,"data":[[英文名, 国际服名, 国服名, 类型, …], …]}`），
共 1186 行。解析后：

- **只取 `data[i][0]`（英文）与 `data[i][1]`（国际服名）**
- **国服列（`data[i][2]`）一律不用**

当前它对 Prime 物品的实际贡献是 **0 条**：Prime 战甲与登陆艇的国际服名称直接写英文
（国际服不翻译），Prime 武器则基本与社区词库重合。它贡献的 976 条译名是普通武器的，
不在遗物库里。

**为什么仍然保留它**：它是唯一的官方对照表，未来如果要补中文名缺口（比如找官方对
某个 Prime 物品的定名）这是最权威的入口。所以它放在 **`archive/dictcy.json`**——
**提交进 git，但不进入任何产物**（不进 `dist/`，也不进 exe 的 `warframe.bundle.zip`）。
它只在构建期被 `internal/pipeline/names.go`（`BuildNames`）读取。详见 [archive/README](../archive/README.md)。

### 快照格式（`archive/dictcy.json`）

```json
{
  "source": "https://warframe.huijiwiki.com/wiki/数据:DictCY.tabx",
  "fetchedAt": "2026-11-28",
  "rows": [{ "en": "Cedo", "intl": "塞多", "cn": "圣装塞多", "type": "…" }]
}
```

---

## 3. 星球 / 任务类型（页面重定向）

```
api.php?action=query&titles=<英文页名, 用 | 分隔>&redirects=1&format=json&formatversion=2
```

`query.redirects[].from/to` 就是「英文页名 → 中文页名」的权威映射（一次最多 50 个标题）。

- 带 `tofragment` 的条目（`Hell-Scrub → 生存#地狱净化`）要拼成「生存（地狱净化）」。
- 节点名（Akkad / Hepit…）灰机基本是英文标题，**没有可靠中文源，一律不收录**。

### 快照格式（`data/fixtures/redirects.json`）

```json
{
  "source": "https://warframe.huijiwiki.com/api.php?action=query&redirects=1",
  "fetchedAt": "2026-11-28",
  "planets": { "Earth": "地球" },
  "missionTypes": { "Survival": "生存" },
  "notFound": []
}
```

---

## 4. 抓完之后

```powershell
# 新快照要变成仓库基线，只有一条路：先在应用内「导入中文名快照」再同步一次遗物，
# 然后把 %AppData%\WarframeRelicDB\data\*.json 拷回 data/。
node scripts/locale-check.ts   # 断言中文名策略没被破坏
node scripts/smoke-test.ts     # 断言 relics.json 的 *CN 字段与 names.json 一致
go test ./...                  # 黄金测试：语义级全字段比对（忽略 meta.generatedAt）
```

改完仓库里的 `data/*.json` 后重跑 `go test ./...`（黄金测试做语义级全字段比对，忽略 `meta.generatedAt`）与 `node scripts/smoke-test.ts`。应用内同步写的是 `%AppData%\WarframeRelicDB\data\`，改仓库基线要手工拷回（见 [数据来源与管线](01-数据来源与管线.md) 第 5 节）。

---

## 附：通用「灰机 wiki 怎么查条目」

除了抓中文名，偶尔需要人工去灰机查资料。要点：

- **不要抓 HTML 页面**（`/wiki/XXX`）。正文大部分由模板 + `{{#Html:Ajaxload}}` 在客户端渲染，
  HTML 版常出现内容截断、表格退化、导航条淹没正文。用纯 wikitext。
- 首选 `https://warframe.huijiwiki.com/wiki/<页面名>?action=raw`，一次拿全页 wikitext，不走 API。
- 或者 API：`api.php?action=parse&page=<页面名>&prop=wikitext&format=json`，
  单节用 `&section=0`，逐节抓比 `section=0|1` 更稳。
- **失效写法**：`api.php?action=raw`（报 `badvalue`）、`prop=text`（返回整页 HTML，噪音大）。
- **`list=categorymembers` 恒为空**（分类是手动维护的，大量条目没挂）→ 改用
  `list=search` + `intitle:` 收敛。中文分词很松，别信 `totalhits`。
- `?action=raw` 返回 200 但正文只有一行 `#REDIRECT [[目标页]]` → 这是重定向，立刻抓目标页。
- 中文页名 URL 编码错一个字就 404（空 body），别手写编码，从 opensearch 返回的 URL 里抄，
  或者干脆用 API（API 不吃页面名编码）。
