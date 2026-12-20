# Warframe 资料库

> 查遗物掉什么、某件 Prime 的零件在哪个遗物里、还差哪几个部件——一个 exe，离线可用。

Windows 桌面应用，Go + [MyGo](https://github.com/egoist/mygo) 做壳与后端，Vue 3 + TypeScript 做界面。
**单文件、免安装、无账号、无遥测**：后端、数据管线、窗口壳都在同一个 Go 进程里，前端走进程内
IPC，没有 HTTP 服务、不监听端口。

## 下载

| | |
| --- | --- |
| 最新版本 | [**Releases**](https://github.com/hllshiro/warframe-relicdb/releases/latest) |
| 文件 | `WarframeRelicDB.exe`（单文件，约 15 MB） |
| 系统要求 | Windows 10 1809+ / Windows 11；需要 [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)（Win11 与更新过的 Win10 自带） |
| 安装 | 不需要。下载后双击即可运行，卸载就是删掉这个 exe |
| 更新 | 应用内「设置 → 关于 → 检查更新」，发现新版可**一键下载并重启**；也可以直接下新版覆盖（数据在 `%AppData%\WarframeRelicDB`，覆盖 exe 不会丢） |

数据是打包时**烘进程序**的，所以完全离线可用；应用不会自己去抓 wiki（见「数据同步」）。

唯一会联网的地方是「设置 → 关于 → 检查更新」：点它才请求 `api.github.com`，启动时一次请求都不发。

## 功能

| 功能 | 路由 | 内容 |
| --- | --- | --- |
| 遗物表 | `/relics` | 840 个遗物（63 个当前在库），按档位 / 稀有度 / 地图 / 任务类型多维筛选 |
| 部件表 | `/relics/parts` | 619 个 Prime 部件，看某部件出自哪些遗物 |
| 物品总览 | `/relics/items` | 180 件 Prime 物品，75 件当前可凑齐 |
| 按版本浏览 | `/relics/versions` | 165 件物品按发布版本分 60 个 tab（新→旧），每个版本列出物品 → 零件 → 出处遗物 |

共同能力：详情抽屉（点击行）、CSV 导出、单击复制游戏文本、`Ctrl+F` 页内查找、
**已拥有**计数（部件级，见下）、每个版本首次打开时弹更新日志。

界面**只显示中文**：没有中英并列开关，也没有原文模式。需要核对英文原名时，`Ctrl+单击` 复制。

### 已拥有

每个部件单独记数量（`− 数量 +`），同一件物品的部件**全齐**才算「✓ 已凑齐」——差一个仍然显示，
方便继续刷。筛选面板的「拥有情况」可选 `全部 / 仅已拥有 / 隐藏已拥有`；按版本视图里已凑齐的
卡片会半透明。记录由 Go 原子写入 `%AppData%\WarframeRelicDB\owns.json`，工具栏「已拥有」面板
与设置页都能导出/导入 JSON 备份。

### 快捷键与鼠标

| 操作 | 效果 |
| --- | --- |
| `Ctrl+F` | 页内查找（全部命中高亮，`Enter` / `Shift+Enter` 或 ↑↓ 跳转，`Esc` 关闭） |
| `F3` / `Shift+F3` | 下一个 / 上一个命中 |
| 单击游戏文本 | 复制中文（如 `古纪 A1`、`后纪 S21`、`古纪 G14 · 虚空 · 虚空裂缝生存`） |
| `Ctrl+单击` | 复制英文原名 |
| `Alt+单击` 遗物/物品名 | 打开详情抽屉（不按 Alt 时只是复制） |
| `/` | 聚焦表格筛选框（仅遗物/部件/物品视图） |
| `Esc` | 关查找条 / 关抽屉 / 退出筛选框 |

## 隐私

没有账号、没有遥测、没有日志上传。唯一的外发请求是「检查更新」时访问 `api.github.com`
（也可以在 hosts 或路由器层面禁掉，禁用后只是检查更新不可用，其余功能不受影响）。

## 数据来源

- 遗物与掉落：[WARFRAME Wiki](https://wiki.warframe.com/) 的 `Module:Void/data`、`Module:Void/DropTables`、`Module:Void/DropTables/Missions`。
- 发布版本：Wiki 的六个数模块的 `Introduced` 字段。
- 中文名：灰机 wiki 的社区词库 `Data:UserDict`（优先）与官方对照表 `Data:DictCY`（兜底）。
- **只使用既有中文名，查不到就留空**，不推导、不拼接、不用国服译名；当前 116/180 件物品有中文名，缺的 64 件按英文原名显示。

数据来源与管线的细节见 [数据来源与管线](references/01-数据来源与管线.md)。

---

## 从源码构建

```powershell
pnpm install                                 # 前端依赖

# 开发（两个终端）
pnpm dev:web                                 # 终端 1：Vite，http://127.0.0.1:4173/
. scripts\go-env.ps1; go run . -dev-url http://localhost:4173
                                             # 终端 2：Go 进程 + 窗口，前端直连 Vite

# 构建
node scripts/build-local.ts                  # 前端 → dist/
node scripts/build-app.mjs                   # → release/WarframeRelicDB.exe
node scripts/app-check.ts                    # 自动挑最新 exe 跑 --selftest，末行 RESULT OK
```

`-dev-url` 是必须的：前端的桥（`window.mygo`）由 Go 进程注入，**只开 Vite 打开浏览器**会看到
「不在应用内运行」的报错——这是刻意的，没有降级路径。

### 数据同步

**数据随版本发布，应用里没有「同步」按钮**（v2.4.0 起）。发版前在项目里跑一次同步，
把新快照提交进仓库，再打包 —— 这样用户量再大也不会各自去抓 wiki，exe 里的数据
也永远与版本对得上：

```powershell
node scripts/sync-data.mjs              # 抓 wiki 最新快照 → 重生成 data/*.json → 打印改动
node scripts/sync-data.mjs --offline    # 只用 data/ 下已有快照重生成（不联网）
node scripts/sync-data.mjs --only relics
```

它等价于 `go run ./cmd/regen -fetch`（见 `cmd/regen/main.go` 的文件头），
做的三步是：拉三个遗物 Lua 模块与六个版本数据模块 → 写 `data/raw/` 快照 → 重生成
`data/{names,relics,versions}.json`。中文名**不联网**：灰机 wiki 拦自动抓取，只能人工
更新 `data/fixtures/` 与 `archive/` 的快照（见 `references/03-灰机wiki抓取方法.md`）。

同步完请核对 `git diff data/` 再提交，然后跑 `go test ./...`（黄金测试会比对管线产出）。

### 校验

```powershell
pnpm typecheck       # vue-tsc（前端）+ tsc（scripts / shared）
pnpm smoke           # 冒烟测试：数据契约 + 中文名策略 + facets + 版本索引 + 分类排序（30 项）
pnpm check:locale    # 中文-only / 点击复制 / 页内查找 / 中英空格 / 更新日志 / 旧架构不得回来（108 项）
pnpm check:versions  # 按版本视图的分类顺序核对（59/59 个 tab）
. scripts\go-env.ps1; go vet ./...; go test ./...    # Go 静态检查 + 单元/黄金测试（6 个包）
```

pnpm 不可用时（本机是 Volta error）直接跑脚本，效果一致：`node scripts/smoke-test.ts`、
`node scripts/locale-check.ts`、`node scripts/render-check.ts`、
`node node_modules/vue-tsc/bin/vue-tsc.js --noEmit -p tsconfig.app.json`、
`node node_modules/typescript/bin/tsc --noEmit -p tsconfig.node.json`。

`go test` 需要 `dist/index.html`（`main.go` 有 `//go:embed all:dist`），裸克隆后先跑一次
`node scripts/build-local.ts`。

### 点击复制的实现

所有**游戏文本**（物品名、部件名、遗物名、档位、地图、任务类型、出处、掉落）都可以复制，
界面按钮/标题等说明文字**不在**复制范围：

| 操作 | 效果 |
| --- | --- |
| 单击 | 复制该文本（右下角弹出「已复制 …」，元素闪一下金色） |
| `Ctrl` / `Cmd` + 单击 | 复制**英文原名**（元素上有 `data-copy-en` 时） |
| `Alt` + 单击可点的 chip | 执行 chip 原本的动作（打开详情 / 聚焦出处） |

实现：任意元素加 `data-copy="文本"` 即可，`src/core/copy.ts` 在 `App.vue` 里挂一次全局委托监听，
不需要逐个绑定。拖选文字时不抢复制；剪贴板 API 不可用时回落到 `execCommand`。

界面只显示中文；**英文原名不进正文**，需要时用 `Ctrl+单击` 复制（元素上有 `data-copy-en` 时）。
v2.3.1 起详情抽屉里不再有「中英对照」表——它把同一份数据排了两遍，抽屉因此变长，
而核对英文原名本来就用复制解决。查不到中文的条目仍显示「未译」，绝不推导或拼接译名。

中文名里的空格是**数据本身**带的：「迅发电浆炮 Prime」，不是前端拼的。灰机词库给的是紧贴的
「迅发电浆炮Prime」，由 Go 管线 `spacedCN()` 在生成时按「汉字 ↔ 拉丁字母/数字之间恰好一个空格」
补好，所以界面、复制、CSV 三处天然一致。

### 页内查找的实现

桌面版没有浏览器工具栏，所以 Ctrl+F 是自己实现的，**所有页面都能用**（含按版本视图与设置页）：

| 操作 | 效果 |
| --- | --- |
| `Ctrl` / `Cmd` + `F` | 打开右上角查找条并聚焦 |
| 输入 | 实时匹配、**高亮全部命中**，右侧显示「当前/总数」或「无结果」 |
| `Enter` / `↓` | 下一个（绕回） |
| `Shift` + `Enter` / `↑` / `F3` / `Shift` + `F3` | 上一个 |
| `Esc` | 关闭并清除高亮（先关查找条，不会连带关掉详情抽屉） |

实现在 `src/core/find.ts` + `src/components/FindBar.vue`，高亮走 CSS Custom Highlight API
（`CSS.highlights`），**不往 DOM 插 `<mark>`** —— 插标签会和 Vue 的文本 patch 抢节点。
注意它与工具栏那个 `#search`（筛表格用）是两件事，互不影响。

### 已拥有的实现

每个**部件**可以单独记拥有数量——因为实际刷取就是一部件一部件地刷，
「只差系统蓝图」不该让整件物品显示成没刷过。

| 位置 | 能做什么 |
| --- | --- |
| 部件视图 `/relics/parts` | 「拥有」列：`− 数量 +`，点 `+` 从无到 1，可排序 |
| 物品总览 `/relics/items` | 「拥有进度」列：`2/4` 或 `✓ 已凑齐`，可排序 |
| 物品详情抽屉 | 每个部件旁直接加减，标题旁显示「已凑齐 2/4 个部件」 |
| 按版本视图 | 每个部件前都有 `− 1 +`，卡片头显示 `2/4` 或 `✓ 已凑齐`，版本头显示「已凑齐 N/M」；右上有「已拥有」面板入口 |
| 筛选面板「拥有情况」 | `全部` / `仅已拥有` / `隐藏已拥有`（默认全部） |
| 工具栏「已拥有」面板 | 导出/导入 JSON 备份、清空、查看数据文件路径 |

判定规则：**该物品所有部件的数量都 ≥ 1 才算「已凑齐」**（`PART_NEED = 1`）。
遗物视图判断的是「它掉落的物品是否都已凑齐」，部件视图看该部件，物品视图看整件物品。
按版本视图是**标记用得最多的场景**，所以每个部件前都直接放了数量控件，不受筛选影响。

记录由 Go 写 `%AppData%\WarframeRelicDB\owns.json`（临时文件 + rename 原子替换，`.bak` 兜底，
损坏时改名留档而不是删除）。点 `+` 时前端先改内存镜像（要立刻有反应）再调 `API.SetOwn`，
失败回滚；Go 成功后广播 `owns:changed`，前端以它为准。换机器或重装前记得导出备份。

### 应用与打包

```powershell
node scripts/build-local.ts                      # 先出 dist/（main.go 有 //go:embed all:dist）
node scripts/build-app.mjs                       # 生成 Windows 图标/版本资源 + 编译 → release/WarframeRelicDB.exe
release\WarframeRelicDB.exe --version     # 打印注入的发版号
release\WarframeRelicDB.exe --selftest    # 无界面自检，7 项，末行 RESULT OK pass=7 fail=0 skip=0
```

> 需要 WebView2 Runtime（Windows 11 自带；Windows 10 及更早的系统要先装
> Microsoft Edge WebView2 Runtime），缺它双击 exe 会弹中文提示后退出。

`build-app.mjs` 自己算好构建环境：本地用仓库内 `.tools/go` 那份 Go（不在 PATH 里），
缓存（`GOCACHE`/`GOMODCACHE`/`GOTMPDIR`）也一律收进 `.tools/`；CI 里直接用
`actions/setup-go` 放进 PATH 的 `go`。编译参数固定
`-ldflags "-s -w -H=windowsgui -X main.appVersion=<version> -X github.com/egoist/mygo.production=1"`，
`-H=windowsgui` 让双击启动不带控制台黑窗，但从终端启动时 stdout 仍被继承。

**发版号唯一来源**：仓库根 `version.json` 的 `version`。它落在 exe 属性里的
`FileVersion`（v2.0.2 起由 `go-winres` 写进 PE 资源）、`--version`、`--selftest` 与设置页「关于」里。
**exe 文件名不含版本号**（v2.5.0 起固定为 `WarframeRelicDB.exe`），因为应用内「一键更新」要按
固定文件名原地替换自己。

`--selftest` 不建窗口、不碰真实用户目录（需要落盘的检查项各自在 `os.TempDir()` 下建临时
目录、跑完即删），7 项检查覆盖内嵌
数据集/状态/版本索引、用 `data/raw/` 离线重跑一次遗物同步（条目数不减、`Revision` +1、中文名仍在、
内嵌字节不变）、`owns.json` 的写入/重启/损坏恢复。找不到 `data/raw` 时同步那项输出 `SKIP`
（`RESULT OK pass=6 fail=0 skip=1`），不算失败。

> 应用是**唯一的分发形态**。旧的 C# WebView2 壳、`node server/index.ts` HTTP 服务与全部
> TS 数据管线已在 2.0.0 删除（历史见 [CHANGELOG](CHANGELOG.md) 的 `## [2.0.0]`）。

### 发版流程（改号 + 两份 CHANGELOG + tag + push）

本地只做四件事；构建、自检、上传 GitHub Release 全由 CI 完成
（`.github/workflows/release.yml`，推 `v*` tag 触发）。

```powershell
# 1) 改发版号（唯一来源）
notepad version.json                  # "version": "2.5.4"

# 2) 在 CHANGELOG.user.md（用户视角 → 弹出窗与 Release 正文）与
#    CHANGELOG.md（开发视角）顶部各写一节
#    ## [2.5.4] - 2026-12-05
#    ### 修复
#    - ...

# 3) 校验、提交、打 tag、推送
node scripts/release.ts --check       # 只校验：版本号 / CHANGELOG / tag 冲突 / 工作区
git add -A; git commit -m "fix: ..."
git tag -a v2.5.4 -m "v2.5.4"
git push origin main
git push origin v2.5.4

# 4) 看 CI（约 2 分钟）；成功后核验
gh run watch
gh release view v2.5.4
```

为什么上传交给 CI：Release 的创建与资产上传都走 GitHub API，本机要有可用的网络出口与
凭据（这台机器上本机 `gh` 会被审核侧拦）；Actions 里的 `GITHUB_TOKEN` 天然可用，
本机就只剩「改号 + 写日志 + 打 tag」这些文件级工作。

规则细节：

- **版本号只有一个来源**：根 `version.json`。`release.ts`、`build-app.mjs`、CI 都读它。
- **两份 CHANGELOG 都要有 `## [x.y.z]` 小节**：`CHANGELOG.md` 是开发视角的完整记录，
  `CHANGELOG.user.md` 只写用户能感知的变化；Release 正文与程序内的更新日志弹窗都取后者。
- **tag 名就是 `v<版本>`**，annotated tag；已存在会拒绝（`release.ts` 校验与 CI 的
  `gh release create` 都按这个约定）。
- **产物名固定 `release/WarframeRelicDB.exe`**，不带版本号 —— 应用内「一键更新」按固定
  文件名原地替换自己。
- 想本地出一份包（不发布）：`node scripts/build-app.mjs`，产物在 `release/`（gitignore）。
- 完整历史见 [CHANGELOG.md](CHANGELOG.md)。

---

## 目录结构

```
warframe-wiki/
├─ main.go                  # 入口：embed dist/ 与 data/、窗口（无菜单栏）、--selftest/--version/--dev-url
├─ internal/
│  ├─ app/                  # IPC 后端：Dataset/Status/Versions/Info + 已拥有 + 更新日志
│  ├─ dataset/              # 内嵌 vs 用户目录数据的读取、状态与 Golden 解析
│  ├─ owns/                 # 已拥有存储（原子写 + .bak + 损坏留档）
│  ├─ pipeline/             # 三条数据管线 + Lua 解析 + wiki 模块抓取 + 黄金测试
│  └─ selftest/             # --selftest 的 7 项检查
├─ index.html               # Vite 入口
├─ vite.config.ts           # 别名 @ → src、@shared → shared；端口 4173 只服务前端开发
├─ tsconfig*.json           # app(DOM) / node(scripts 与 shared) 两套配置
├─ version.json             # ★ 发版号唯一来源
├─ shared/                  # 前后端共享：类型与常量（唯一真相源）
│  ├─ types.ts              # RelicDataset / Relic / PrimeItem / IPC 响应类型
│  └─ constants.ts          # 档位、稀有度、部件中文名、localStorage 键
├─ src/
│  ├─ main.ts               # createApp + router
│  ├─ App.vue               # 外壳；多个功能时自动出现顶部功能导航
│  ├─ router.ts             # 由 FEATURES 注册表生成路由
│  ├─ style.css             # 全局样式（暗色主题）
│  ├─ core/                 # 与业务无关的基础设施
│  │  ├─ features.ts        # ★ 功能注册表：新增模块从这里开始
│  │  ├─ bridge.ts          # ★ 与 Go 的唯一通道（call / on / isCallError）
│  │  ├─ copy.ts            # ★ 点击复制：全局 data-copy 委托监听 + toast
│  │  ├─ owns.ts            # ★ 已拥有：镜像 Go 的 owns.json，写入走 API.SetOwn
│  │  ├─ format.ts          # dItem / dFull / dPlanet / 概率与日期格式化
│  │  ├─ sort.ts            # 遗物自然排序（档位 → 字母 → 数字）
│  │  └─ csv.ts             # CSV / JSON 导出（带 BOM）
│  ├─ components/           # DataTable / cells / OwnStep / LocList / DropChips / RelicChipList
│  └─ features/
│     ├─ relics/            # RelicsFeature.vue / api.ts / store.ts / columns.ts / versions.ts
│     │  ├─ components/     # ViewTabs / ToolbarBar / FilterPanel / FilterRow / ChipBar
│     │  │                  # ActivePills / AppFooter / DetailDrawer / OwnPanel
│     │  └─ views/          # RelicsView / PartsView / ItemsView / VersionsView
│     └─ settings/          # 设置页：数据状态 / 已拥有 / 关于
├─ scripts/                 # 校验、构建与发版（不产出 data/）
│  ├─ build-local.ts        # 沙箱友好的前端构建（esbuild 垫片）
│  ├─ build-app.mjs         # ★ 图标/版本资源 + go build → release/WarframeRelicDB.exe
│  ├─ gen-icon.ps1          # 画 resources/icon.ico（System.Drawing，7 个尺寸）
│  ├─ app-check.ts          # 自动挑 release/ 里最新 exe 跑 --selftest
│  ├─ smoke-test.ts         # 冒烟测试（30 项）
│  ├─ locale-check.ts       # 中文-only / 点击复制 / 页内查找 / 中英空格 / 更新日志 / 旧架构（113 项）
│  ├─ render-check.ts       # 按版本视图的分类顺序核对（59 个 tab）
│  ├─ release.ts            # ★ 发版校验：version + 两份 CHANGELOG + tag 冲突 + 工作区
│  ├─ release-gh.mjs        # ★ 建 GitHub Release 并上传 exe（CI 调用；正文取 CHANGELOG.user.md）
│  ├─ setup-go.mjs          # 下载仓库内 Go 工具链到 .tools/
│  ├─ go-env.ps1            # 把 .tools/go 塞进当前 PowerShell 的 PATH
│  ├─ esbuild-local-shim.mjs
│  └─ lib/paths.ts          # 校验脚本用的三个数据文件路径
├─ .github/workflows/       # CI：release.yml（推 v* tag → 构建 + 自检 + 发布）
├─ references/              # 设计/计划/数据管线/应用发版文档与验收记录
├─ data/                    # 内嵌基线（进 exe）
│  ├─ relics.json           # 前端唯一数据源（3,460,758 B，约 3.3MB）
│  ├─ names.json            # 官方中文名字典（导入校验的基线）
│  ├─ versions.json         # Prime 物品 → 发布版本索引
│  ├─ raw/*.lua             # wiki 模块原文（黄金测试与 --selftest 的离线输入，白名单提交）
│  └─ fixtures/*.json       # 灰机抓取结果的快照（userdict / redirects）
├─ archive/dictcy.json      # 灰机官方对照表（归档，不进产物）
├─ release/                 # exe 产物（gitignore）
├─ .tools/                  # 仓库内 Go SDK 与缓存（gitignore）
├─ CHANGELOG.user.md        # ★ 用户视角的更新日志（编进程序、Release 正文）
└─ CHANGELOG.md             # ★ 开发视角的完整记录
```

---

## 新增一个功能模块

1. 新建 `src/features/<id>/`，写一个根组件（例如 `FooFeature.vue`）。
2. 在 `src/core/features.ts` 的 `FEATURES` 里追加：

```ts
{
  id: 'foo',
  title: '某功能',
  description: '一句话说明',
  routes: [{ name: 'foo', title: '某功能', path: '/foo', load: () => import('../features/foo/FooFeature.vue') }],
}
```

3. 需要后端就在 `internal/app/api.go` 给 `*API` 加方法（Go 方法名就是 IPC 方法名），
   前端用 `src/core/bridge.ts` 的 `call()` 包一层；跨进程推送用 `mygo.NewEvent[T]` + `on()`。
4. 需要在顶部导航出现：`FEATURES.length > 1` 时 `App.vue` 会自动渲染 `.featnav`。

---

## IPC（没有 HTTP API）

页面与后端在同一个进程里，通过 `src/core/bridge.ts` 的 `call(method, …args)` 调用
`window.mygo.call`。方法名是「Go 类型名.方法名」：

| 方法 | 说明 |
| --- | --- |
| `API.Dataset` / `API.Status` / `API.Versions` | 数据集 / 状态 / 版本索引 |
| `API.Info` | 版本、Go 版本、数据目录、已拥有文件、条数、中文名来源 |
| `API.Changelog` / `API.UiState` / `API.MarkVersionSeen` | 更新日志与「哪个版本已经看过」 |
| `API.Owns` / `API.SetOwn` / `API.ClearOwns` | 已拥有 读 / 写 / 清 |
| `API.ExportOwns` / `API.ImportOwns` | 已拥有 导出 / 导入（导入支持 `replace` 整份替换、`merge` 只补更大的值） |

事件：`owns:changed`（`owns.Snapshot`）。
Go 返回 error 时 Promise 以 `CallError` reject。完整签名与用户数据目录见
[应用与构建](references/05-应用与构建.md)。

---

## 数据来源与中文名策略

- **遗物 / 掉落 / 出处**：`wiki.warframe.com` 的 `Module:Void/data`（遗物与掉落）、
  `Module:DropTables/data`（各任务掉落概率）、`Module:Missions/data`（节点等级与任务类型）。
- **中文名**（按优先级）：
  1. 物品 ← 灰机 wiki **`Data:UserDict.json`**（社区词库，经 `模块:Translate` 的
     `{{Ch|英文名}}` 逐名求值；返回中文才收录，返回英文视为没有中文）；
  2. 物品 ← 灰机 wiki `Data:DictCY.tabx` 的「**国际服名称**」列（词库没有时兜底）；
  3. 地图 / 任务类型 ← 灰机 wiki 页面重定向（英文页名 → 中文页名）。
- **规则（严格）**：只使用既有中文名。查不到就留 `null`，界面只显示英文；
  不推导、不拼接、不使用国服译名。当前 180 个物品里 **116 个有中文名**。
  未收录清单见 `data/relics.json` 的 `meta.cnCoverage.missing`
  （64 个 = 52 个战甲（国际服战甲名不翻译）+ 8 个安魂 MOD + `Forma` + 3 件暂无中文名的新物品）。
- **只有中文显示**：英文原名只能靠 `Ctrl+单击` 复制查看（详情抽屉的中英对照表已在 v2.3.1 去掉）。

---

## 环境要求

- **Go 1.27.3+**：不用自己装，`node scripts/setup-go.mjs` 会把工具链放进仓库 `.tools/go`；
  手动跑 go 命令前先 `. scripts\go-env.ps1`
- **Node >= 22.6**（脚本与 `build-local.ts` 直接跑 `.ts`）
- **pnpm >= 10**
- 国内网络下若 `pnpm install` 下载失败，先配置镜像：
  `pnpm config set registry https://registry.npmmirror.com`
- Go 模块走 `https://goproxy.cn` 打头（`go-env.ps1` 与 `build-app.mjs` 都设了），可用 `GOPROXY` 覆盖

> 注意：本仓库的 `.npmrc` 设了 `node-linker=hoisted`。pnpm 默认的符号链接布局在部分 Windows
> 环境下会让 `vue-tsc` 找不到 `@volar/*` 依赖，扁平布局可以规避。

---

## 与旧版（v1 / v1.2.x）的关系

- **v1**：单个 `index.html`（62 KB）里塞下全部 HTML/CSS/JS + `sync.mjs` + `serve.mjs`，
  已整体删除。
- **v1.2.x**：Vite + Vue 3 前端 + Node HTTP 服务 + C# WebView2 桌面壳 + TS 数据管线。
  这些在 **2.0.0** 全部删除，换成 Go 后端 + MyGo 壳 + Go 管线；`data/*.json` 的字段契约
  与前端交互**没有变**（黄金测试与 `locale-check` 锁住了这一点）。

历史见 [版本历史](references/06-验证与发版.md#5-版本历史) 与 [CHANGELOG](CHANGELOG.md)。

## 已知限制

- 在纯浏览器里打开前端（不经 `-dev-url`）会用不了：桥由 Go 注入，`call()` 直接 reject，
  `data/` 也不在前端产物里。
- 中文名只能靠灰机 wiki 的快照：`data/fixtures/userdict.json`（社区词库，优先）与
  `archive/dictcy.json`（官方对照表，兜底，**归档不进产物**）。
  该站对 node/python 直连返回 Cloudflare 403，刷新快照需人工用浏览器抓取。
  `userdict.json` 的抓取方式：`api.php?action=parse&contentmodel=wikitext&prop=text`
  + `{{Ch|英文名}}` 逐名求值（见 [灰机 wiki 抓取方法](references/03-灰机wiki抓取方法.md)，
  避开 350KB 原文抓不全的问题）。
- 已拥有是单实例约定，没有跨进程文件锁。
- 移动端未适配（布局按 ≥1400px 宽设计）。

---

## 按版本视图的数据来源

`data/versions.json` 由 `internal/pipeline/versions.go` 生成：抓取 WARFRAME Wiki 下列数据模块的
`Introduced` 字段（`api.php?action=parse&page=<页名>&prop=wikitext`）：

| 模块 | 覆盖 |
| --- | --- |
| `Module:Warframes/data` | 战甲、Archwing |
| `Module:Weapons/data/primary` | 主武器 |
| `Module:Weapons/data/secondary` | 副武器 |
| `Module:Weapons/data/melee` | 近战 |
| `Module:Weapons/data/archwing` | Archwing 武器 |
| `Module:Companions/data` | 守护、同伴 |

要点：

- 条目名优先取**显式键名**（`["Ash Prime"] = { ..., Link = "Ash" }` 的 `Link` 是基础名，用它会把所有 Prime 塌缩到基础名）。
- 版本号归一化：去掉末尾 `.0` 段（`44.0` 与 `44` 合并），比较时按数字逐段倒序；非数字版本（如 `The Silver Grove 3`）排在最后。
- 当前覆盖率 **165/180**：15 个没有版本的是 13 个非发行物（`Forma`、`Kuva`、`Riven Sliver`、`Ayatan Amber Star`、`Exilus Weapon Adapter`、8 个安魂 MOD）、`Kavasa Prime` 与 `Vadarya`。
- 遗物的 `introduced` 是**遗物**的引进版本，不是物品发布版本，所以不能拿它给物品分组。

---

## 文档

正式文档都在 [`references/`](references/00-索引.md)，按主题组织：

| 文档 | 讲什么 |
| --- | --- |
| [数据来源与管线](references/01-数据来源与管线.md) | 三条数据线、取源顺序、中文名铁律、fixtures 快照 |
| [数据结构](references/02-数据结构.md) | `relics.json` / `names.json` / `versions.json` 的完整字段契约与词表 |
| [灰机 wiki 抓取方法](references/03-灰机wiki抓取方法.md) | 中文名怎么抓、两个 URL 编码坑 |
| [架构与交互契约](references/04-架构与交互契约.md) | 功能注册、状态管理、必须保留的交互、IPC 方法表、踩坑记录 |
| [应用与构建](references/05-应用与构建.md) | 单 exe 构建、发版号注入、用户数据目录、自检、打包坑表 |
| [验证与发版](references/06-验证与发版.md) | 校验脚本覆盖范围、发版流程、git 约定、待办、版本历史 |

---

## 许可与致谢

- 本项目源码以 MIT 许可发布，见 [LICENSE](LICENSE)。
- Warframe 与其中的名称、图标、数据归 Digital Extremes 所有；本项目是非官方粉丝工具，与 DE 无关。
- 数据来自 [WARFRAME Wiki](https://wiki.warframe.com/)（Fandom）与 [灰机 wiki](https://warframe.huijiwiki.com/) 的社区整理。
- 桌面壳用的是 [MyGo](https://github.com/egoist/mygo)（Go + 系统 WebView2）。
