# Changelog

本项目的所有重要变更都记录在这里。

格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

**发版规则（必须遵守）**

1. 发版前把仓库根 `version.json` 的 `version` 改成新版本号。
2. 在**两份**文档顶部各新增一节 `## [x.y.z] - YYYY-MM-DD`：
   - `CHANGELOG.user.md` —— 用户视角，写「能看到什么变化」（编进程序、Release 正文都取这份）；
   - `CHANGELOG.md`（本文件）—— 开发记录，写清 `新增 / 变更 / 修复 / 移除`。
3. 重新构建应用（`node scripts/build-local.ts` → `node scripts/build-app.mjs` → `node scripts/app-check.ts`）。
4. 提交后打同名 tag：`node scripts/release.ts -m "一句话说明"`，再上传发布：`node scripts/release-gh.mjs`。
   - 脚本会校验 version.json 与 CHANGELOG 顶部条目是否一致、工作区是否干净、
     CHANGELOG 里是否真的有这一节的正文，然后提交 CHANGELOG 并创建 `v<版本>` tag。
   - tag 已存在会被拒绝，不会悄悄覆盖。
5. 想只检查不写：`node scripts/release.ts --check`、`node scripts/release-gh.mjs --dry`。

版本号与产物的关系：产物名固定为 `release/WarframeRelicDB.exe`（v2.5.0 起不带版本号，应用内一键更新按这个名字原地替换）。
版本号写在 PE 版本资源、`--version` 输出与 git tag 上（`main.appVersion` 由 `-ldflags` 注入）。
v2.0.0–v2.4.0 的产物名是 `WarframeRelicDB-v<版本>.exe`，v1.2.x 及更早是 `WarframeRelicDesktop-v<版本>.exe`。

---

## [2.5.4] - 2026-12-20

数据同步到游戏更新 45：遗物 800 → 840，物品 176 → 180，可凑齐 51 → 75。

### 变更

- **数据同步**：`node scripts/sync-data.mjs` 重新抓取 `Module:Void/data`（`data/raw/void-data.lua`）、`Module:DropTables/data`、`Module:Missions/data` 与六个版本模块。新增 40 个遗物（古纪 10 / 前纪 11 / 中纪 8 / 后纪 11），在库遗物 41 → 63（古纪 8→14、前纪 9→15、中纪 9→14、后纪 14→19、安魂 1→1）；新增 4 件物品：Kullervo Prime、Rauta Prime、Vitrica Prime（版本 45）与 Vadarya（1 个部件 Stock，来自 Axi C14）。部件行 607 → 619；有出处的遗物 60 → 82，在库有出处 36 → 58；facets 地图 29 → 31、任务类型 46 → 52；中文名 116 → 116（覆盖率 116/180）。
- **`cmd/regen/main.go`**：`-fetch` 不带 `-only` 时不再报错（只有 `-only names` 才拒绝联网），可以一步重新抓取 relics + versions 并重算。
- **`scripts/sync-data.mjs`**：给子进程设 `GOTMPDIR=.tools/gotmp`，避免受限环境里 Go 在 `%TEMP%` 建 work dir 被拒。
- **`internal/selftest/selftest.go`**：三条 IPC 自检的期望条数改成从内嵌 `relics.json` 的 `stats.totalRelics` / `totalItems` 与 `versions.json` 的 `meta.matched` 读取，不再写死 800/176/162。
- **分类**：`internal/pipeline/constants.go` 的近战名单补 `Vitrica`（`Vitrica Prime` 归「近战」）。
- **测试基线**：`internal/app`、`internal/dataset`、`internal/pipeline` 的黄金测试与计数断言更新（840 遗物 / 63 在库 / 777 入库 / 180 物品 / 75 可凑齐 / 165 版本条目 / 60 版本组 / 82 有出处 / 58 在库有出处 / 中文名缺 64）；`scripts/smoke-test.ts` 计数与文案 800→840、41→63、176→180、51→75、607→619。
- **文档**：`README.md` 与 `references/01/02/06` 的当前计数同步刷新（165/180 版本覆盖、60 个版本 tab、缺中文 64 件 = 52 战甲 + 8 安魂 MOD + `Forma` + 3 件新物品、15 件无版本含 `Vadarya`）。
- **数据备注**：新 4 件物品在灰机 `data/fixtures/userdict.json`（2026-11-28 快照）里没有中文名；灰机 API 当前对代理与直连、Chrome UA 均返回 Cloudflare 403 人机挑战，快照未更新，按规则保持英文显示。上游 `void-data.lua` 里 Axi C14 的一条 Common 写作 `Item = "Vadarya"`（其他文件名带 `Prime`），按上游原样收录，待上游修正后下次同步自然归一。

---

## [2.5.3] - 2026-12-05

复制用的中文部件名去掉尾部「蓝图」；Release 改由 CI 发布。

### 变更

- **`stripBlueprintCN(partCN)`**（`src/core/format.ts`）：只剥中文尾缀 `蓝图`，幂等；`partCopyCN` 改用它，所以部件表、按版本视图、详情抽屉三处复制一起变了。部件名就是「蓝图」时剥完为空，回退成只给物品名。`partCopyEN` **一行没改**，英文原名保留 `Blueprint`（两份对照才有意义）。
- **掉落 chip 的复制**（`src/components/cells.ts` 的 `dropChip`）：显示仍用 `dFull(d)`，复制改用 `stripBlueprintCN(text)`。`fullCN` 为 null 时是英文全名，正则不匹配，不受影响。
- **Release 交给 CI**：新增 `.github/workflows/release.yml`，推 `v*` tag 触发——windows-latest 上装 pnpm/node 22/go 1.27.3，`node scripts/build-app.mjs` 构建、`release\WarframeRelicDB.exe --selftest` 自检、`node scripts/release-gh.mjs` 发布（`GH_TOKEN` 用 `secrets.GITHUB_TOKEN`，`permissions: contents: write`）。`workflow_dispatch` 留给「tag 推上去但构建失败」的补救。
- **`scripts/build-app.mjs` 兼容 CI 的 Go**：原来无条件把 `GOROOT/GOPATH/GOCACHE` 指向 `.tools/`，在 runner 上会因为 `.tools` 不存在而失败；现在 `EXTERNAL_GO = Boolean(process.env.GOROOT)`，有现成的 Go 就继承环境、`go` 走 PATH，没有才落 `.tools`，工具链存在性检查也跟着分支。
- **构建/自检在受限环境里也能跑**：go build 会在 $env:TEMP 下建 work dir，某些环境对子进程拒绝写；scripts/build-app.mjs 与 scripts/go-env.ps1 现在都设 GOTMPDIR=.tools/gotmp。--selftest 原来把 os.TempDir() 当临时根，同样会被拒（3 项已拥有检查直接 FAIL），main.go 新增 selftestTempDir()：先试 exe 同级的 .selftest、再退回系统临时目录；.selftest/ 进 .gitignore。- `scripts/locale-check.ts` 第 [12] 组加 2 条（workflow 存在且要 `contents: write`、真的构建并自检同一个 exe），第 [13] 组加 3 条（`系统蓝图`/`头部神经光元蓝图`/`枪托蓝图` 的剥离、`蓝图` 剥完只给物品名、英文保留 `Blueprint`），并把「掉落 chip 可复制」改成要求 `copyText` + `stripBlueprintCN(text)`。总数 108 → 113。

---
## [2.5.2] - 2026-12-05

修应用内更新的下载超时：`http.Client.Timeout` 覆盖整个响应体读取，10 秒必然掐断十几 MB 的下载。

### 修复

- **下载不再被整体超时掐断**：`internal/updater/updater.go` 新增 `(*Client) Downloader()`，返回不设整体 `Timeout` 的客户端（只保留分段超时：TLS 握手 20s、等响应头 60s、`ExpectContinue` 5s，Transport 由 `http.DefaultTransport` 克隆以保留环境代理）；`Latest()` 仍用 10 秒的 `(*Client).HTTP`。`internal/app/update.go` 的下载从 `updateHTTPClient()` 改走 `downloadHTTPClient()`（并删掉前者）。
- **下载中断的报错带进度**：`internal/updater/apply.go` 新增 `downloadInterrupt(err, written, total)` 与 `humanBytes`，把 `io.Copy` 的中断翻译成「下载超时（已写入 4.7 MB / 共 15.8 MB）。网络太慢或连接被中断……」/「下载被取消（已写入 …）」/「下载中断（已写入 …）」；`Sync`/`Close` 失败也带上已写入字节数；大小不符的提示从裸字节数改成 MB。
- 测试：`TestDownloaderIgnoresSlowPeer`（慢对端分四批共约 320ms：40ms 整体超时的客户端必失败且错误里含「超时」、`Downloader()` 能下完且字节数正确、失败不留正式文件）、`TestDownloadInterruptReportsProgress`（`Hijacker` 半途断开：错误里必须含「已写入」，不留正式文件）。
- `scripts/locale-check.ts` 第 [12] 组加 3 条守卫：下载走 `(*Client) Downloader()` 且应用层调 `downloadHTTPClient()`、查询与下载两套超时不可合并（`apiTimeout` 只给 API 客户端）、`downloadInterrupt` 存在且报错含「已写入」。总数 105 → 108。

### 变更

- `references/05-应用与构建.md` 新增「更新的两个超时（别合并）」表格，写清两个客户端各自的时间预算与那个经典报错的出处。

---

## [2.5.1] - 2026-12-04

部件名复制补上物品前缀；应用内的更新日志改成用户视角。

### 修复

- **复制部件名不再丢物品前缀**：以前部件表、按版本视图、详情抽屉三处的 `data-copy` 直接是 `p.partCN`，
  粘出去只有「刀刃」。现在统一走 `src/core/format.ts` 新增的
  `partCopyCN(item, itemCN, partCN)` 与 `partCopyEN(item, part, full)`：中文是「物品名 + 一个空格 + 部件名」，
  英文优先 `full`、没 `full` 再拼。物品名走 `dItem`，所以未译物品退化成英文名（与界面显示一致）；
  部件名为空的那 11 行（掉落物本身，如 `Ayatan Amber Star`）只给物品名，不留尾随空格。

### 变更

- **应用内更新日志改成用户视角**：新增 `CHANGELOG.user.md`，抬头写明三条写法规矩（写用户能感知的变化、
  一节一件事、没有的分类不写）。`main.go` 的 `//go:embed` 改嵌这一份，
  `scripts/release-gh.mjs` 的 Release 正文也取它；开发视角的完整记录仍在本文件。
- `check:locale` 从 94 项扩到 **105 项**：第 [13] 组 9 条——`partCopyCN`/`partCopyEN` 用真模块跑五组用例、
  三处调用点都改了、没有「只复制部件名」的残留、用户视角日志存在、程序内嵌的是用户那份、
  正文里不许出现开发术语、抬头有写法规矩。
- `scripts/locale-check.ts` 顶部新增 `module.registerHooks`，把 `@/` 与 `@shared/` 映射到真实文件
  （第 [13] 组要 import `src/core/format.ts`，它引 `@shared/constants.ts`，Node 不认识别名）。

---

## [2.5.0] - 2026-12-04

搬到 GitHub，并加上应用内更新。

### 新增

- **应用内检查更新 + 一键更新**：设置页「关于」区新增「检查更新」。有新版时显示版本号、体积与发布说明，点「下载并重启」就下载新 exe、替换自己、重启。
  - 网络请求全在 Go 侧（`internal/updater`），前端只调 `API.CheckUpdate` / `API.ApplyUpdate`。
  - **启动时不联网**：只有用户点了「检查更新」才会访问 `api.github.com`。
  - Windows 不允许覆盖正在运行的 exe，所以替换是「改名让位」：当前 exe 变成 `WarframeRelicDB.exe.old`，新文件补上原名；下次启动时 `CleanupOldExe()` 删掉 `.old`。
  - 下载先写 `.part`、校验大小与 `MZ` 文件头（挡住代理返回的 HTML）、再原子改名；换名失败会回滚。
- 发版脚本 `scripts/release-gh.mjs`：用 `gh release create` 把 `release/WarframeRelicDB.exe` 传到 GitHub Release，正文自动取 CHANGELOG 对应小节。
- `LICENSE`（MIT）与面向 GitHub 访客重写的 `README.md`。

### 变更

- **构建产物改名 `WarframeRelicDB.exe`（不再带版本号）**：一键更新按固定文件名原地替换自己。版本号改由 PE 版本资源、`--version` 输出与 git tag 承载。
- 版本号不再出现在文件名里，`release/` 里始终只有一个 exe，不随发版堆积。
- `check:locale` 从 88 项扩到 **94 项**，新增「应用内更新」一组（产物名不带版本号、仓库与资产名一致、替换用改名而非覆盖、启动清理 `.old`、启动不联网、设置页两个按钮）。

### 修复

- 版本比较不再用 `strconv.Atoi`：超长数字段（`999999999999999999999`）会溢出，旧写法据此判成「比 2 小」。
- `ParseTag` 不再假定版本号在开头：`release-2.5.1` 这种标签也能解析出 `2.5.1`。

---

## [2.4.0] - 2026-12-04

数据不再由应用去抓：同步搬到项目里，数据随版本发布。

### 变更

- **应用内数据同步下线**：设置页不再有「更新数据」与「中文名快照」两栏，`API.Sync`、
  `API.ImportNames`、`sync:progress` 事件一并删除。设置页现在只有「数据状态 / 已拥有 / 关于」。
  原因：数据本来就该随版本发布，而应用内同步会让每台机器各自去抓 wiki（一次约 3 MB、
  十几次请求）——用户越多对 wiki 的负担越大，而且每台机器的数据版本都不一样，出了问题
  很难复现。
- **同步改在项目里做**：`node scripts/sync-data.mjs`（等价 `go run ./cmd/regen -fetch`）
  抓最新快照 → 重生成 `data/{names,relics,versions}.json` → 打印 `git diff` 摘要，核对后提交、
  再打包。加 `--offline` 只用已有快照重生成，`--only relics|versions|names` 只跑一条线。
- `cmd/regen` 增加 `-fetch` 与 `-only versions`，并补上 `versions.json` 的生成（此前只有运行时
  同步能写它）；新增 `internal/pipeline/snapshots.go` 集中声明快照模块与缓存文件名，避免脚本
  与 `LoadRaw` 各抄一份而分叉。
- 设置页「数据状态」多一行「中文名基线」（内嵌 / 缺失），并注明数据是打包时烘进程序的。
- `--selftest` 从 8 项回到 7 项：去掉「离线同步遗物到临时目录」那一项（同步已不在应用里）。
- `data/versions.json` 重新生成，缩进与 `names.json`、`relics.json` 统一为 1 空格（内容零变化，
  旧文件是 v1 遗留的 2 空格）。

### 移除

- `API.Sync` / `API.ImportNames` / `sync:progress` / `WithRawDir`，以及 `internal/app/api_sync_test.go`
  的 453 行同步测试。
- 应用写 `<userData>/data/*.json` 的行为。旧版留下的文件仍会被读取（升级后画面不跳变），
  只是不再覆盖。
- 中文名快照的导入入口。`names.json` 现在是纯构建期输入，更新中文名要改
  `data/fixtures/`（社区词库）或 `archive/dictcy.json`（官方对照表）后重跑管线。

### 体积

- exe 从 16,796,160 字节（16.02 MB）降到 15,051,264 字节（14.35 MB）：走掉的是一整套 HTTP
  抓取与 JSON 解析（`net/http`、`encoding/json`）。

---

## [2.3.1] - 2026-12-04

去掉详情抽屉里的「中英对照」表。

### 变更

- **详情抽屉不再有「中英对照」表**：它把页面已有的字段又排了一遍（类型 / 中文 / 英文原名三列），
  抽屉因此变长一大截，而这些字段在正文里已经出现过。核对英文原名本来就用 `Ctrl+单击` 复制，
  所以整段删掉：`DetailDrawer.vue` 的 `TransRow` / `transRows` / `transStats` 与对应模板、
  `style.css` 的 `.trtable*` / `.tren` / `.trnone` / `.trnote` 规则一并移除（`.transtat` 保留，
  掉落段与部件出处段的小字还在用）。
  - 物品详情抽屉的小节现在只有「基本信息 → 部件出处」。
  - 查不到中文名的条目仍按英文原名显示，不推导、不拼接（中文名铁律不变）。
- `src/core/features.ts` 里遗物库的描述去掉「中英对照」四个字。
- `scripts/locale-check.ts` 的第 [3] 组换成「对照表已删除」的守卫（4 条：抽屉里没有对照表实现、
  样式里没有对照表规则、抽屉仍有掉落段与数量控件、`Ctrl+单击` 复制英文原名仍在），
  总数 93 → 86 项。

### 修复

- 无。这一版只做减法，`--selftest` 仍是 8 项。

---

## [2.3.0] - 2026-12-04

每个版本首次打开时弹出更新日志，含全部历史版本。

### 新增

- **每个版本首次打开时弹更新日志（含全部历史版本）**：`CHANGELOG.md` 由 `main.go` 的
  `//go:embed` 编进 exe（装好的程序边上没有这个文件，所以不能读外部文件），弹窗按版本
  分段、最新在最前，当前版本标「正在使用」。
  - **只在每个版本第一次打开时弹**：`API.MarkVersionSeen` 把版本号写进
    `%AppData%\WarframeRelicDB\ui-state.json`。刻意不用 `localStorage`——开发态
    `devUrl` 与构建后的 `mygo://` 是不同 origin，浏览器存储会各记各的，同一台机器
    会反复弹（和 v1 随机端口把 IndexedDB 换库是同一类病）。
  - 用户目录不可写时：读返回空状态、写返回错误，日志照弹，只是下次还会弹。
  - 设置页「关于」里新增「重新查看更新日志」，随时打开同一个弹窗。
- 新增三个 IPC：`API.Changelog`（内嵌原文）、`API.UiState`、`API.MarkVersionSeen`。
- `--selftest` 增加第 8 项「更新日志已内嵌」：只验它真被编进程序、能解析出版本号与小节，
  不验文案（装好的 exe 缺这一项就等于功能整体失效，所以必须进自检）。

### 变更

- `scripts/locale-check.ts` 增加第 [11] 组「更新日志」共 16 条断言（61 → 93 项）：
  实现口径（捕获阶段 `Esc`、`App.vue` 挂载、无 `v-html`）加上用真模块跑
  `parseChangelog` / `parseInline` 的样例。
- 弹窗里的 Markdown 折行拼接：续行两侧都是中文/全角标点时**不补空格**，
  避免出现「…拥有数量， 和部件」这种空隙。

### 修复

- 弹窗行内语法只认最常用的三种（`**粗体**`、`` `代码` ``、`[文本](链接)`），拆成片段后
  **白名单渲染**，绝不把原文当 HTML 塞进节点；认不出的语法原样显示。

---

## [2.2.0] - 2026-12-04

遗物详情抽屉的掉落表可以标记数量了，并且挪到了出处前面。

### 新增

- **遗物详情抽屉的掉落表支持标记数量**：每一项掉落前面都有 `− 1 +`，标记的就是该物品该部件的拥有数量，
  和部件表、物品抽屉、按版本视图里的控件写的是同一份记录。标题右侧显示「N/6 已凑齐」，一眼看出这颗遗物还剩几件。
- 掉落的显示方式相应改成一行一项（稀有 → 罕见 → 常见），左侧是稀有度小标签。原来一组挤在一行的 chip
  放不下数量控件，拆成行之后反而更像一张「掉落表」。

### 变更

- **抽屉小节顺序**：遗物详情从「基本信息 → 出处 → 掉落」改为「基本信息 → **掉落** → 出处」。
  打开抽屉主要是看这几件缺不缺，出处是查到缺的那件之后才关心的。

### 修复

- 掉落段的稀有度分组改为读 `relic.drops`（带 `part`/`rarity` 的完整体），不再用 `relic.rare/uncommon/common`
  那三个精简列表——`RelicDropBrief` 没有部件名，算不出拥有记录的键。

---

## [2.1.1] - 2026-12-03

详情抽屉不再记浏览历史，只保留当前打开的那一个。

### 变更

- **详情抽屉去掉浏览历史**：以前在抽屉里点开别的遗物或物品会压栈，顶部留一个「‹ 返回 <上一项标题>」按钮，可以一路退回去。
  实际用不上——想对照两个遗物，直接再搜一次比在历史里翻更快，而那个按钮默认不显示标题就说不清在返回什么。
  现在打开新的一项直接替换旧的，关掉就是关掉；`DrawerEntry` 由 `drawerStack: DrawerEntry[]` 变成 `drawerEntry: DrawerEntry | null`，
  `drawerBack()` 一并删掉。

### 已知取舍

- 跳转不可回退：在遗物详情里点进某个物品后，只能重新从列表或搜索进那个遗物。抽屉本身仍支持遗物 ↔ 物品互跳，只是没有「回去」。

---

## [2.1.0] - 2026-12-03

新增页内全文查找（Ctrl+F），并修掉 Prime 物品中文名里中英之间缺空格的问题。

### 新增

- **页内查找 `Ctrl+F` / `Cmd+F`**：桌面版没有浏览器工具栏，所以自己实现。打开后
  在页面文字里实时匹配、**高亮全部命中**，右侧显示「当前/总数」或「无结果」。
  `Enter` / `↓` 下一个、`Shift+Enter` / `↑` / `F3` / `Shift+F3` 上一个、`Esc` 关闭。
  挂在 `App.vue` 上，所以**所有路由**都能用（含按版本视图与设置页，这两个页面没有任何搜索框）。
  - 高亮走 **CSS Custom Highlight API**（`CSS.highlights` + `::highlight()`），
    不往 DOM 插 `<mark>`：插标签会和 Vue 的文本 patch 抢节点，删节点时会报
    「不是我的子节点」。引擎不支持时降级为只计数不高亮。
  - 查找条自身带 `data-find-skip`、`<script>/<style>/<input>` 与非可见文本
    （折叠起来的筛选项等）不参与匹配，避免计数虚高到看不见的地方。
  - `Esc` 监听在 capture 阶段：先关查找条，不会顺手把详情抽屉也关掉。
  - 与工具栏那个 `#search`（筛表格用）是两件事，互不影响。
- `src/core/find.ts` 的 `matchOffsets(text, needle)` 是纯函数，`scripts/locale-check.ts`
  直接测它（大小写、中文、编号、空查找词五组），不依赖浏览器。
- **`cmd/regen`**：从快照重新生成 `data/names.json` 与 `data/relics.json` 的开发期命令
  （v2 把管线翻成 Go 时留下的缺口，这次补上）：
  `go run ./cmd/regen`，可用 `-only names|relics` 只做一半。

### 修复

- **Prime 物品中文名的中英之间补空格**：原来是「迅发电浆炮Prime」，游戏内写法是
  「迅发电浆炮 Prime」。灰机词库给的就是紧贴的形式，所以修在数据生成侧 ——
  `internal/pipeline/names.go` 新增 `spacedCN()`，按「汉字 ↔ 拉丁字母/数字之间恰好一个
  空格」统一处理，`itemCN` 读取时也幂等地补一次；`fullCN` = `itemCN + " " + partCN` 随之正确。
  于是**界面文案、`data-copy` 复制出来的文本、CSV 导出三处天然一致**，前端不需要各自处理。
  重新生成了 `data/names.json`（116 条）与 `data/relics.json`（物品 116 处、全名 390 处），
  并用脚本核对过：除空格与 `generatedAt` 外**零语义差异**。
  - 边界有意保持不动：`MK1-斯特朗`（拉丁→连字符→汉字）、`眼镜蛇&鹤 Prime`（符号两侧）、
    已经带空格的名字（不重复补、也不合并多余空格）。
- `scripts/locale-check.ts` 新增第 [9][10] 两组共 15 条断言：查找功能的实现口径
  （用 Highlight API、不改 DOM、capture 阶段 Esc、App 挂载、样式齐全、`matchOffsets` 行为）
  与「中英之间必须有空格」（扫 `relics.json` 的物品/部件/全名/掉落 + `names.json`）。

### 变更

- `internal/pipeline/names_test.go` 新增 `TestSpacedCN`（幂等、符号、连字符、数字、首尾空白 12 组）；
  原 `TestBuildNamesWithoutUserDict` 的期望值改为补过空格的 `灰烬之灵 Prime`。
- 文档：`references/04` 增加页内查找契约，`references/02` 写明「空格是数据的一部分」，
  `README.md` 增加「页内查找（Ctrl+F）」小节。

## [2.0.2] - 2026-12-03

**外观补丁**：v2.0.0 换框架后丢了 exe 图标，并多出一条没用的默认菜单栏。

### 修复

- **exe 图标回来了**：v2.0.0 用纯 `go build`，而 Go 不会给 Windows 可执行文件塞图标
  （资源只能靠主包旁边的 `.syso` 由链接器带进去）。现在构建时用 `go-winres` 生成
  `rsrc_windows_amd64.syso`，图标本身由 `scripts/gen-icon.ps1` 现画
  （深色圆角渐变块 + 金色 W，16/24/32/48/64/128/256 共 7 个尺寸），沿用 v1 桌面版的外观，
  不依赖任何外部素材。
- **顺带补上 PE 版本信息**：同一个 `.syso` 里带 `VS_VERSIONINFO`，文件属性里能看到
  版本号、产品名与说明；另外带上 GUI + DPI 感知的 manifest。
- **去掉默认菜单栏**：`mygo.App.SetMenu(nil)`。上一版把 MyGo 的默认菜单（文件 / 编辑 /
  视图 / 窗口）挂了出来，界面上多一行占位。

### 变更

- 构建流程多一步 Windows 资源生成：`scripts/build-app.mjs` 在 `go build` 前自动
  1）缺 `resources/icon.ico` 就跑 `scripts/gen-icon.ps1`；2）缺 `go-winres` 就用
  `go install github.com/tc-hib/go-winres@v0.3.3` 装进 `.tools/gopath/bin`；
  3）按 `version.json` 的版本号生成 `rsrc_windows_amd64.syso`（已加入 `.gitignore`）。

### 已知取舍

- 菜单没了，也就没有菜单项提供的 F5 / Ctrl+R 刷新入口（生产构建本来也关着 inspector，
  F5 早就不生效）。页面要刷新只能重启应用；数据更新走设置页「更新数据」，不依赖刷新。

---

## [2.0.1] - 2026-12-03

**数据安全补丁**：修掉评审复现的两条静默丢数据路径。「不丢用户数据」是这次换框架的
唯一理由，这两条必须先修。

### 修复

- **主文件缺失时也会回看 `.bak`**：`owns.json` 不存在（被手工删/移、清理 AppData，或上次
  启动从备份恢复后没回写）不再直接以空库启动；只要 `.bak` 能解析且有条目就采用，并**立即
  回写主文件**。`Open` 从备份恢复成功后同样立即持久化，消掉「界面有数据、磁盘上只有备份」
  的窗口期。
- **导入空备份不再清空记录**：`{"entries":[]}` 这类合法空文档以前能通过校验，`replace`
  会把全部记录写成空却报「已取消导入」。现在按解析后的条目数判断，`replace` / `merge`
  遇到空备份都拒绝写盘并返回明确的中文错误；前端零计数时如实说「没有写入任何记录」。
- **版本索引同步后立即刷新**：设置页同步 `versions` 成功后强制重载版本索引（此前
  `loadVersions()` 命中缓存直接返回，「按版本」视图要重启才更新）。
- **缺 WebView2 Runtime 不再「双击没反应」**：启动时探测 `mygo.WebViewAvailable()`，
  不可用就弹原生中文对话框说明（Windows 11 自带；更早系统需安装 WebView2 Runtime）后
  正常退出。

### 变更

- `owns.Snapshot` 新增 `recovered` 字段（`backup` / `corrupt` / 空）：本次启动发生过备份
  恢复时，设置页「已拥有」与「已拥有」面板显示黄色提示（每次启动各显示一次，当次会话内可关闭）。前端契约同步
  `shared/types.ts`。
- `ImportOwns` 用户取消对话框时返回 `canceled: true`，与「备份里没有任何记录」（错误）
  区分开，界面不再把两者混为一谈。
- **删除死代码**：`src/core/owns.ts` 的 `partFilledOf()` / `itemComplete()` 与
  `selftest.Options.SkipGUI`。
- **清空后不再留下可复活的旧备份**：`Clear()` 写盘成功后会删掉 `.bak`；恢复时只采用
  「有条目」的备份；主文件损坏但备份可用时，先把坏文件改名为 `owns.json.corrupt-<纳秒>`
  留档再回写（v2.0.0 只在没有备份的分支留档）。
- `scripts/render-check.ts` 顺序有误时以非零码退出，`pnpm check:render` 不再永远「成功」。

### 文档

- README 补「需要 WebView2 Runtime（Win11 自带）」；`-ldflags` 示例补
  `-X github.com/egoist/mygo.production=1`；`relics.json` 大小改为实测 3,460,758 B。
- 4 处「黄金测试逐字节比对」改为「语义级全字段比对（忽略 `generatedAt`）」；删掉不存在的
  `mygo.SetPath`、`scripts/desktop-check.ts`、`cmd/pipeline` 说法；`merge` 措辞改为
  「只补更大的值」。

---

## [2.0.0] - 2026-12-03

**架构重写**：后端、数据管线与窗口壳全部从「Node HTTP 服务 + C# WebView2 壳」换成
**单个 Go 进程**（[MyGo](https://github.com/egoist/mygo) 提供窗口与 IPC）。接口契约、
`data/*.json` 的字段、界面交互都没有变。

### 新增

- **Go 后端**（`internal/`）：`app`（IPC 方法）、`dataset`（内嵌 vs 用户目录数据）、
  `owns`（已拥有存储）、`pipeline`（三条数据管线 + Lua 解析 + 模块抓取）、`selftest`。
- **MyGo 单文件应用**：`main.go` 用 `//go:embed all:dist` 与 `//go:embed data/*.json`
  把前端与数据烘进 exe，`mygo.SetFrontend` 直接伺服，页面与 Go 走 `window.mygo.call`。
  **不再有 HTTP 服务，也不监听任何端口。**
- **设置页**：数据状态 / 更新数据（遗物掉落、版本索引）/ 中文名快照 / 已拥有 / 关于。
  数据更新和中文名导入都在应用内完成，不需要 Node.js。
- **已拥有改由 Go 持久化**：`%AppData%\WarframeRelicDB\owns.json`，临时文件 + rename 原子
  替换，`.bak` 兜底，损坏时改名 `owns.json.corrupt-<时间戳>` 留档而不是删除。
- **`--selftest`**：7 项无界面自检（内嵌数据集/状态/版本索引、用 `data/raw/` 离线重跑一次
  遗物同步、`owns.json` 写入/重启/损坏恢复），写盘重定向到临时目录。
- **黄金测试**：管线产出与仓库 `data/*.json` 逐字节比对（忽略 `meta.generatedAt` /
  `meta.generatedBy`），`data/raw/*.lua` 是唯一离线输入。
- **构建与发版脚本**：`scripts/build-app.mjs`（自己设 Go 环境，出包参数
  `go build -trimpath -tags mygo_noinspector -ldflags "-s -w -H=windowsgui -X main.appVersion=<ver> -X github.com/egoist/mygo.production=1"`，
  两个生产标记关掉开发态的 inspector 与 `MYGO_DEV*` 环境变量）、`scripts/app-check.ts`
  （自动挑最新 exe 跑自检）、`scripts/setup-go.mjs` / `scripts/go-env.ps1`（仓库内 Go 工具链）。

### 变更

- **单文件体积从 1.4 MB 量级变成 16,652,800 字节（15.88 MB）**（`release/WarframeRelicDB-v2.0.0.exe`
  的实测字节数）。变大是因为前端产物、遗物数据、版本索引与中文名词库全部被 `//go:embed`
  内嵌进这一个 exe，**单文件自包含**：不再需要外部的 WebView2 托管 dll，也不需要旁边的
  `data/` 目录。拷走一个文件就能用，是这次换壳换来的代价与好处。
- **构建方式**：两步 `node scripts/build-local.ts` → `node scripts/build-app.mjs`
  （脚本自己设 Go 环境，并会先跑一遍前端构建），验收统一用 `node scripts/app-check.ts`；
  不再有 `pnpm run desktop` / `desktop/build-desktop.ps1` 那套 C# 工具链。
- 前端数据获取从 `fetch('/api/…')` 改为 IPC：`src/core/bridge.ts` 的
  `call()` / `on()`，错误统一成 `CallError`。
- 已拥有从前端 IndexedDB → localStorage → 内存三级存储改成 Go 文件 + 前端镜像
  （先改镜像保证手感，写入失败回滚，`owns:changed` 事件为准）。
- 发版号唯一来源从 `desktop/version.json` 改成**仓库根 `version.json`**。
- 数据基线的更新方式：不再有命令行管线，改为应用内同步后把
  `%AppData%\WarframeRelicDB\data\*.json` 拷回仓库。
- `vite.config.ts` 去掉 `/api` 代理，4173 只服务前端开发（`-dev-url` 用）。
- `scripts/locale-check.ts` 从 48 项扩到 **61 项**，新增「设置页是数据更新的唯一入口」
  与「旧架构不得回来（无 `http.ts` / `fetch(` / `/api` / IndexedDB / `server/` / `desktop/` /
  已删的 TS 管线 / vite 代理）」两组断言。

### 修复

- **已拥有数据重启后丢失**。根因在旧桌面壳：每次启动都起一个**随机端口**的本地服务，
  页面 origin 随之变化，`localStorage` / IndexedDB 就换库了 —— 已拥有记在一个再也不会
  被打开的 origin 下。**这不是浏览器存储本身不可靠**（存储一直好好写进了磁盘），
  而是应用自己每次启动都换了一个 origin。现在已拥有由 Go 写 `%AppData%\WarframeRelicDB\owns.json`
  （原子替换 + `.bak` 兜底），与端口/origin 无关，重启与升级都不丢。
- 已拥有损坏留档原来用秒级时间戳，同一秒内两次损坏会互相覆盖 → 改为纳秒时间戳。
- `API.ImportNames` 导入中文名快照后不会立刻生效（中文名是烘进遗物数据的）→ 设置页两处文案
  写明「下次同步遗物掉落时生效」，并用 `locale-check` 锁住这句话。
- `--selftest` 的 `RESULT` 行补上 `skip=N`，SKIP 文案补上「试过的路径」，便于排障。
- `hasCJK` 原来在 `internal/app` 与 `internal/pipeline` 各有一份、判定范围还不一致
  （`unicode.Han` vs `U+3400–U+9FFF`）→ 统一导出 `pipeline.HasCJK`。
- 自检写坏 `owns.json` 时用字面量拼路径 → 改用 `owns.Store.Path()`。
- wiki 模块抓取的 HTML 拦截判断没 trim BOM → 先 trim 再判断。
- 删除 Lua 解析器里的死字段 `moduleScan.hasFunction`。

### 移除

- **网页版**：4173 端口的 Node 服务与 `/api/*` HTTP 接口整体移除（含 `desktop/` 壳内起的
  本地只读服务）。**桌面版是本项目唯一的分发形态**，浏览器里打开 `http://127.0.0.1:4173`
  不再有应用；4173 只剩 Vite 开发服务器（`--dev-url` 用）。
- `server/`：Node HTTP 服务端（`index.ts` / `http.ts` / `store.ts` / `config.ts` /
  `api/relics.ts` / `api/versions.ts`）。
- `desktop/`：C# WebView2 壳（`Program` / `MainForm` / `LocalServer` / `EmbeddedAssets` /
  `WebView2Bootstrap` / `NativeMethods` / `BuildInfo` / `KeysPreview` / `DesktopTools` /
  `build-desktop.ps1` / `download.cjs`）与磁盘上的 `vendors/`、`dist/`、`assets/` 缓存。
- TS 数据管线：`scripts/sync-relics.ts`、`scripts/build-names.ts`、`scripts/build-versions.ts`、
  `scripts/dev.ts`、`scripts/desktop-check.ts`、`scripts/lib/lua-parse.ts`。
- `pnpm sync` / `sync:offline` / `names` / `versions` / `dev` / `start` / `preview` /
  `desktop` / `desktop:check` 脚本与 `/api` 相关死配置。
- 前端 IndexedDB / localStorage 的已拥有存储与 `src/core/http.ts`。

### 已知限制

- **中文名词库无法自动抓取**：灰机 wiki 的 `Data:DictCY` 有 Cloudflare 拦截，脚本抓不到，
  只能手动把快照 JSON 导入（设置页「中文名快照」）。导入后还要再点一次「同步遗物掉落」
  才在界面上生效（中文名是烘进遗物数据的）。
- **同步需要联网**：设置页的「同步遗物掉落」「同步版本索引」直接拉 wiki 的 Lua 模块。
  断网或 wiki 不可达时同步只会失败并报错，没有离线的替代数据源（内嵌基线是只读的，
  `--selftest` 用 `data/raw/` 离线重跑是唯一的离线通道）。
- **单实例应用**：`%AppData%\WarframeRelicDB\owns.json` 没有跨进程文件锁，
  同时开两个实例各自写盘会互相覆盖已拥有记录 —— 请只开一个。

## [1.2.5] - 2026-12-05

数量控件「特别大」的**真正**原因：类名撞车，`.empty` 与 `.ownstep.empty` 同名。

### 修复

- **行首 `+` 是个巨大的方块**：数量控件的空状态写的是 `class="ownstep empty"`，
  而全局的空列表提示块规则叫 `.empty { padding: 60px 20px; text-align: center }`。
  两个规则命中了同一个元素 —— 那个 16px 的 `+` 被套上 60px 上下内边距并居中，
  于是渲染成一个巨大的方框。**控件尺寸从来就没错**。
  修法：空列表提示块改用专用类名 `.empty-block`，所有调用处
  （`DataTable.ts`、`RelicsFeature.vue`、`VersionsView.vue`）同步改名。
- 回退 v1.2.2~v1.2.4 期间为「修加号」引入的无效改动：
  `.vp-own-box` 中间层已删除，`.vp-own` 的 `padding !important` 已去掉（保留为普通声明）。

### 变更

- `locale-check.ts` 从 47 项扩到 **48 项**，新增断言
  「空列表提示块用专用类名 `.empty-block`，src/style.css 不能有裸 `.empty` 规则」。

### 反思

- 这个问题连改四版：v1.2.1 改按钮尺寸、v1.2.2 加定高壳、v1.2.3 改格子对齐、
  v1.2.4 去掉 `!important` —— 全都没碰到真正的根因。每次都是「看到现象猜原因」，
  没有去查**这个元素上到底还有哪些规则命中**。
  教训：像素级问题先做「命中规则枚举」（DevTools 的 Styles 面板 / 或搜同名类名），
  再谈布局；类名用通用词（`empty`、`active`、`on`）时尤其容易和其它模块撞。

---

## [1.2.4] - 2026-12-03

数量控件「看着特别大」的真正原因：`!important` 把格子自己的上下内边距清零了。

### 修复

- **行首 `+` 悬在空白里、显得特别大**：v1.2.2 起 `.vp-own` 写的是
  `padding-left: 8px !important; padding-right: 4px !important;`。
  `!important` 盖过**同一条简写里的其它分量**，把 `.vparts td` 的
  `padding-top / padding-bottom` 一起清成 0 —— 格子里一点留白都没有，
  那个恒定 16×16 的 `+` 就孤零零悬在一行很高的空白里。
  去掉两个 `!important`，左右内边距改成普通声明（6px），
  上下内边距继续由 `.vparts td` 提供。
- 顺手回退 v1.2.2 / v1.2.3 引入的 `.vp-own-box` 中间层：格子自己就是对齐单位，
  多套一层只会让「到底谁在撑高度」更难看清，那几个版本正是被它带偏的。

### 变更

- `locale-check.ts` 从 46 项扩到 **47 项**，新增断言
  「部件表局部样式不用 `!important` 改 padding」——
  `!important` 作用在简写属性上会连带盖掉其它分量，这类 bug 极难从截图反推。

### 反思

- 这个问题连续改了三版（v1.2.1 改按钮尺寸、v1.2.2 加定高壳、v1.2.3 改格子对齐）
  都没修对，因为每一版都在调**控件本身**，没有去核对格子自己的 `padding` 是否还在。
  教训：先验证「盒子有没有被别处改写」，再动盒子里的东西。

---

## [1.2.3] - 2026-12-03

按版本视图里数量控件位置错乱（掉到下一行、跨行重叠）的修复。

### 修复

- **数量控件掉到下一行、相邻两行重叠**：v1.2.2 给数量控件外面加了一层
  `.vp-own-box { height: 18px }`。但 `<td>` 默认是 `vertical-align: middle`，
  18px 的盒子相比这一行的文字高度**多出 4px 还偏上**，于是控件从行内文字的位置
  往下掉，多出的一截压到了下一行的边框上，看起来就是「重叠到一起」。
  正确做法不是给控件加壳去扛，而是**让格子自己对齐**：
  - `.vparts td` 统一 `vertical-align: middle`，各列与文字中线对齐；
  - `.vp-own` 改成 `vertical-align: top` + 左右内边距收窄，控件钉在行首；
  - 去掉多余的那层定高壳子，`.vp-own-box` 只留 `inline-flex` 居中。
- `locale-check.ts` 对应断言换成「`.vp-own` 必须是 `vertical-align: top`」，
  防止有人把格子对齐改回去。

---

## [1.2.2] - 2026-12-03

按版本视图里「空状态的加号」变成一个竖长条的回归修复。

### 修复

- **数量为 0 时的 `+` 被拉成竖长条**：`.vp-own` 是 `<td>`，行高由同一行最高的那一格决定
  （出处 chip 换行成两排时能有两三行高）。`<td>` 里的 `.ownstep` 是 `inline-flex`，
  它自己高度没错，但**居中的 `+` 落格子的垂直中线上**，于是看着像一条细长的竖线，
  跟隔壁「有数量」的紧凑控件对比差异极大。
  v1.2.0/v1.2.1 修的是按钮字号与内边距，方向就不对。
  现在格子里加了一层 `.vp-own-box`：定死 18px 高、`align-items: flex-start`，
  控件永远贴着格子左上角，外界行高再怎么变都不影响它。

### 变更

- `locale-check.ts` 从 44 项扩到 **46 项**，新增两条防回归断言：
  「数量控件不用 `<button>`」（改回 button 就会被全局样式撑大）、
  「按版本视图数量控件有定高占位」（`.vp-own-box` 必须是 18px 高）。
- `locale-check.ts` 的源码收集原先只认 `.ts` / `.vue`，现在也收 `.css` ——
  上面那条样式断言正是靠它才读得到 `style.css`。

---

## [1.2.1] - 2026-12-03

修两个 v1.2.0 里没解决干净的问题：数量为 0 时加号仍然偏大；换 exe 版本后已拥有记录读不到。

### 修复

- **数量为 0 时的加号仍然偏大**：v1.2.0 只是用更高特异性的选择器把全局
  `button { padding: 6px 10px; font-size: 13px }` 压回去，属于「赌别处不再冒规则」。
  现在 `ownStepper()` 的 `+` / `−` 改成 `span[role=button]`（带 `tabindex` 与
  Enter/Space 键盘处理），**根本命中不了 `button` 选择器**；`.ownstep` 容器定死
  `height: 18px`，子元素定死 16×16，尺寸不再依赖任何覆盖顺序。
- **换 exe 版本后已拥有记录读不到**：记录存在 WebView2 的 IndexedDB 里，而
  IndexedDB 挂在 userDataFolder 下。原先 `EmbeddedAssets`（解包目录）与
  `MainForm`（WebView2 数据目录）**各自独立探测「%LOCALAPPDATA% → %TEMP% → exe 同级」
  哪处能写**，两边的可写性判断一旦不一致，数据目录就会漂走。
  现在统一由 `EmbeddedAssets.UserDataRoot()` 给出固定根，两边都从它取，
  不会再出现「程序自己把数据搬到别处」。
  另外启动时若发现另一处残留的 userDataFolder（含 `EBWebView`），会写进
  `startup.log` 提示，并说明迁移办法（旧版本导出 JSON → 新版本导入）。

### 说明

- 已落在旧目录里的记录**不会自动搬**：搬 IndexedDB 目录的风险远大于收益，
  跨版本迁移请走「已拥有」面板的导出 / 导入 JSON。
- `desktop/tools/DesktopTools.cs` 的 `set-version` 仍可用于核对 PE 属性。

---

## [1.2.0] - 2026-12-03

已拥有功能：按部件记录数量，物品凑齐才算「已拥有」，可按它筛选。

### 新增

- **已拥有（部件级数量记录）**：物品的每个部件可单独记录拥有数量，适合「只差系统蓝图」这种一部件一部件刷的情况。
  - 数据存在本机：IndexedDB（库 `relicdb` / 仓库 `owns`）优先，不可用时降级 `localStorage['relicdb.owns']`，再不行仅内存，面板会如实显示当前引擎。
  - 部件表新增「拥有」列（`− 数量 +`，可排序），物品总览新增「拥有进度」列（`2/4` 或 `✓ 已凑齐`）。
  - 物品详情抽屉的每个部件旁可直接加减数量，标题旁显示「已凑齐 2/4 个部件」。
  - 按版本视图（标记用得最多的场景）：每个部件前有 `− 1 +` 数量控件，卡片头显示 `2/4` 进度或 `✓ 已凑齐`，版本头显示「已凑齐 N/M」并带「已拥有」面板入口；已凑齐的卡片半透明，方便继续刷剩下的。
  - 工具栏「已拥有」面板：导出/导入 JSON 备份、导入可合并或清空后覆盖、一键清空；面板里说明判定规则与存储引擎。
  - CSV 同步增加「拥有数量」「拥有进度」两列。
- **筛选条件「拥有情况」**：单选 `全部` / `仅已拥有` / `隐藏已拥有`，默认 `全部`。
  遗物视图按「掉落里的物品是否都已凑齐」判定，部件视图看该部件，物品视图看整件物品。
- `versions.ts` 新增纯函数 `itemProgress()` / `groupProgress()`（`isFilled` 由调用方注入），收集进度只有一份判定逻辑，且可被脚本直接测试。
- `locale-check.ts` 从 31 项扩到 **44 项**，新增「已拥有」一组断言（键格式、判定规则、存储降级、数量控件不得带 `data-copy`、按版本视图的标记与面板入口）。

### 修复

- 数量为 0 时的 `+` 按钮被全局 `input/select/button` 的 `padding: 6px 10px` 与 13px 字号撑成一个大方块（`.ownbtn` 与全局规则特异性相同且样式未压回）。改为 `.ownstep .ownbtn` 提高特异性并显式回到 16×16，同时压掉全局 `button:hover` 的边框变色以免抖动。

### 待办

- 出处覆盖率只有 60/800，缺旧掉落表数据源。
- 节点名没有中文，需要新的数据源（不能用拼音或翻译猜）。
- 缺单元测试框架，目前只有 `smoke-test.ts` 等集成自检。

---

## [1.1.0] - 2026-11-29

档位定名纠正、遗物名中文化、文档重做与旧资源清理。

### 新增

- `references/` 六篇正式文档：数据来源与管线、数据结构、灰机 wiki 抓取方法、架构与交互契约、桌面版、验证与发版。按主题组织，取代原先按时间堆叠的临时文档。
- `archive/` 目录：归档资料，**提交进 git 但不进入任何产物**。首个成员是 `archive/dictcy.json`（灰机 `Data:DictCY.tabx` 快照），保留原因见 `archive/README.md`。
- `Relic.nameCN` 字段：中文遗物名（如 `后纪 A21`），由 `sync-relics.ts` 的 `cnRelicName()` 写入；前端用 `dRelic()` 兜底，CSV 新增「中文遗物」列。
- 校验加码：`locale-check.ts` 从 25 项扩到 **31 项**，新增「档位单词不得出现在界面」「稀有度用词」两组断言。

### 变更

- **稀有度配色对齐游戏内**：常见＝铜、罕见＝银、稀有＝金（此前是灰 / 青 / 黄）。
  `--common/--uncommon/--rare` 三个变量改值，掉落 chip 与部件表徽标同步；
  散落在 `cells.ts` 与 `VersionsView.vue` 里重复的 `Rare?'r':'Uncommon'?'u':'c'` 判断收敛为 `cells.ts` 的 `rarityClass()`。
- **档位定名纠正**：`Lith 古纪 / Meso 前纪 / Neo 中纪 / Axi 后纪 / Requiem 安魂`。此前 `Meso` 与 `Neo` 的中文名被对调，导致按版本视图里 Citrine Prime 四部位的遗物档位整体错位。
- **稀有度改词**：`Uncommon` 由「少见」改为「罕见」，与「常见」「稀有」构成从低到高的一组；数据里 1598 处写死的 `rarityCN` 同步修正。
- **遗物名全面中文化**：界面、筛选、chip、抽屉、CSV 一律显示 `古纪 A1` 形式，`Lith / Meso / Neo / Axi` 不再出现在任何位置（`Vanguard` 4 个无中文档位的遗物保持原名）。

### 修复

- 部件表「出处遗物」、筛选项「出处遗物」、抽屉标题与相邻导航、`RelicChipList` 里的遗物名都只读英文 `name`，现已统一走中文名。

### 移除

- `legacy-v1/`（v1 旧版实现 23 个文件）、`docs/历史数据/`、`docs/调研脚本/`、`docs/即时通赠礼/`、`docs/screenshots/`、`docs/` 下全部文档（含 `交接文档.md`）。
- `data/fixtures/dictcy.json` 迁至 `archive/dictcy.json`（`PATHS.fixtureDictCY` 同步）。

---

## [Unreleased]

### 新增

- **已拥有（部件级数量记录）**：物品的每个部件可单独记录拥有数量，适合「只差系统蓝图」这种一部件一部件刷的情况。
  - 数据存在本机：IndexedDB（库 `relicdb` / 仓库 `owns`）优先，不可用时降级 `localStorage['relicdb.owns']`，再不行仅内存，面板会如实显示当前引擎。
  - 部件表新增「拥有」列（`− 数量 +`，可排序），物品总览新增「拥有进度」列（`2/4` 或 `✓ 已凑齐`）。
  - 物品详情抽屉的每个部件旁可直接加减数量，标题旁显示「已凑齐 2/4 个部件」。
  - 按版本视图（标记用得最多的场景）：每个部件前有 `− 1 +` 数量控件，卡片头显示 `2/4` 进度或 `✓ 已凑齐`，版本头显示「已凑齐 N/M」并带「已拥有」面板入口；已凑齐的卡片半透明，方便继续刷剩下的。
  - 工具栏「已拥有」面板：导出/导入 JSON 备份、导入可合并或清空后覆盖、一键清空；面板里说明判定规则与存储引擎。
  - CSV 同步增加「拥有数量」「拥有进度」两列。
- **筛选条件「拥有情况」**：单选 `全部` / `仅已拥有` / `隐藏已拥有`，默认 `全部`。
  遗物视图按「掉落里的物品是否都已凑齐」判定，部件视图看该部件，物品视图看整件物品。
- `locale-check.ts` 从 31 项扩到 **41 项**，新增「已拥有」一组断言（键格式、判定规则、存储降级、数量控件不得带 `data-copy`）。

### 待办

- 出处覆盖率只有 60/800，缺旧掉落表数据源。
- 节点名没有中文，需要新的数据源（不能用拼音或翻译猜）。
- 缺单元测试框架，目前只有 `smoke-test.ts` 等集成自检。

---

## [1.0.0] - 2026-11-28

首个打包分发的正式版本：Warframe 遗物数据库，提供单文件 Windows 桌面版。

### 新增

- **遗物数据库**：800 个遗物（41 个当前在库）、176 件 Prime 物品、607 个部件行、60 个有出处数据；
  四视图 `/relics`（遗物表）、`/relics/parts`（部件）、`/relics/items`（物品总览）、`/relics/versions`（按版本，59 个 tab）。
- **多维筛选**：档位 / 稀有度 / 状态 / 刷取地点 / 任务类型 / 可获得性，可按列排序、详情抽屉、CSV 导出。
- **中文名体系**：灰机 wiki UserDict 优先、DictCY「国际服名称」兜底、再走重定向，
  覆盖 116/176 件物品；**只使用既有中文名，查不到留空，绝不推导或拼接**。
- **界面只显示中文**：移除 `cn/raw/both` 三语切换，档位显示「古纪 / 前纪 / 中纪 / 后纪 / 安魂」。
- **中英对照**：详情抽屉底部提供中英对照表（物品 / 部件 / 地图 / 任务类型），缺中文显示「未译」。
- **游戏文本单击复制**：单击复制中文名，`Ctrl/⌘ + 单击` 复制英文原名，`Alt + 单击` 执行 chip 原本动作。
- **按版本视图排序**：tab 内物品按 战甲 → 主手 → 副手 → 近战 → 其他 排列。
- **按版本视图**：按 Prime 物品发布版本倒序分 tab，徽标区分分类。
- **WebView2 桌面版**：单个约 1.4 MB 的 exe，站点、数据、WebView2 托管 dll、原生 loader、图标全部内嵌，
  拷走一个文件即可用；壳内起 `127.0.0.1` 随机端口的只读服务（静态资源 + SPA 回退 + `/api/health|status|relics|versions`）。
- **发版号机制**：`desktop/version.json` 是唯一来源，写进 exe 文件名、PE 文件属性、窗口标题、`/api/health`。
- **自检脚本**：`--selftest`（8 项）、`--webview-selftest`、`smoke-test.ts`（43 项）、
  `locale-check.ts`（25 项）、`render-check.ts`（59 个 tab 顺序）、`desktop-check.ts`。
- **git 仓库**：初始化本地仓库，`.gitignore` 排除 `node_modules`、`dist`、`desktop/vendors`、桌面版产物。

### 变更

- 开发端口统一为 Vite 默认的 **4173**（`strictPort`，不再自动顺延）。
- 分发形态改为**只有桌面版单文件 exe**，网页版 4173 服务不再常驻；本地开发用 `pnpm dev` 临时拉起。
- 桌面版 exe 文件名带发版号：`WarframeRelicDesktop-v1.0.0.exe`。

### 修复

- **全站黑屏**（`Uncaught ReferenceError: process is not defined`）：沙箱构建缺少 define / DCE，
  production 包里残留 267 处 `process.env.NODE_ENV`；`scripts/build-local.ts` 显式 `define` 并在 `generateBundle` 兜底替换。
- **档位显示英文**：详情抽屉对照表与按版本视图仍读 `tier`，改为查 `TIER_CN`，只有 `Requiem` 自带 `tierCN` 的问题一并解决。
- **桌面版在受限环境启动失败**：`%LOCALAPPDATA%` 不可写时依次回退 `%TEMP%` → exe 同级；
  `new HttpListener()` 抛 `PlatformNotSupportedException`，改为手写 `TcpListener` 实现 HTTP/1.1。
- **WebView2 loader 加载失败**（`DllNotFoundException 0x8007007E`）：改为把原生 loader 解到临时目录后
  `LoadLibraryEx` 预加载，托管 `P/Invoke` 即可命中已加载模块。
- **CSV / 数据同步**：`/api/sync` 在桌面版壳里固定返回 501，并提示在有 Node.js 的机器上重新同步构建。

### 移除

- `src/components/LangBar.vue` 与 `LangMode = 'cn' | 'raw' | 'both'`，`LANG_MODES` 常量、`STORAGE_KEYS.lang` 一并删除。
- 稀有度、部件列的英文副标题（`.suben`）。

