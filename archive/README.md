# archive/ —— 归档资料（提交进 git，但不进入任何产物）

这个目录放**当前构建用不上、但将来可能需要**的资料。它的存在是一条约定：

> **`archive/` 下的任何东西都不会被打包**（不进 `dist/`，也不进 exe 内嵌的
> `//go:embed all:dist` 与 `data/*.json`）。`main.go` 只内嵌 `dist/` 与
> `data/{relics,versions,names}.json`，所以这里天然与产物隔离。
> 往这里放东西时不要顺便改 `main.go` 的 embed 去打包它。

## 当前内容

### `dictcy.json` —— 灰机 `Data:DictCY.tabx` 的解析快照

| 项 | 值 |
| --- | --- |
| 来源 | `https://warframe.huijiwiki.com/wiki/数据:DictCY.tabx`（`action=parse&prop=wikitext`，返回一段 JSON 字符串） |
| 抓取日期 | 2026-11-28 |
| 规模 | 1186 行 |
| 结构 | `{ source, fetchedAt, rows: [{ en, intl, cn, type }] }`，只保留 `data[i][0]`（英文）、`data[i][1]`（国际服名）、`data[i][2]`（国服名，仅参考，代码里不用） |

**它是中文名的次选来源**：`internal/pipeline/names.go` 的 `BuildNames` 在社区词库
（`data/fixtures/userdict.json`）没有给出中文名时，才从这里的「国际服名称」列兜底
（路径常量是 `internal/pipeline/names.go` 的 `namesDictCYPath = "archive/dictcy.json"`）。

**当前对 Prime 物品的贡献是 0 条**：Prime 战甲与登陆艇的国际服名称直接写英文
（国际服不翻译），Prime 武器则基本与社区词库重合。它贡献的 976 条译名是普通武器的，
不在遗物库里。

**为什么还留着**：它是唯一的官方对照表。将来若要补中文名缺口（60 件物品未译），
这是最权威的入口。删掉它等于丢掉唯一线索，而它只有 165 KB。

抓取与解析方法见 [灰机 wiki 抓取方法](../references/03-灰机wiki抓取方法.md)。

## 怎么刷新它

1. 浏览器打开上面的 URL，拿到 `action=parse` 返回的 JSON，取出 `parse.wikitext["*"]`。
2. 解析成上述结构（`data[i][0..2]` 分别是英文 / 国际服名 / 国服名）。
3. 覆盖 `archive/dictcy.json`，然后跑 `go test ./...`（黄金测试会重新生成 `names.json`
   并与仓库里的逐字节比对）与 `node scripts/locale-check.ts`，确认中文名与覆盖率没有意外变化。
   要让新对照表真正进入 `data/names.json` / `data/relics.json`，得在应用内导入快照后同步、
   再把 `%AppData%\WarframeRelicDB\data\*.json` 拷回仓库（见
   [数据来源与管线](../references/01-数据来源与管线.md) 第 5 节）。

细节与两个 URL 编码坑见 [灰机 wiki 抓取方法](../references/03-灰机wiki抓取方法.md)。
