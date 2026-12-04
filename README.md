# Warframe 资料站

Go + [MyGo](https://github.com/egoist/mygo) + Vite + Vue 3 + TypeScript 构建的 Warframe 资料站。
**后端、数据管线、窗口壳都在同一个 Go 进程里**，产物是**一个 exe**；前端与 Go 之间走进程内
IPC，没有 HTTP 服务、不监听端口。

当前包含一个功能模块：

| 功能 | 路由 | 内容 |
| --- | --- | --- |
| 遗物数据库 | `/relics`、`/relics/parts`、`/relics/items` | 800 个遗物（41 个在库）、176 个 Prime 物品、607 个部件；多维筛选 / 详情抽屉 / CSV 导出 |
| 按版本浏览 | `/relics/versions` | 162 件 Prime 物品按发布版本（59 个）分 tab，版本从新到旧；tab 内列出物品 → 零件 → 零件出处遗物 |

界面**只显示中文**：没有中英并列的开关，也没有原文模式。想核对英文原名时——
所有游戏文本**单击即复制**，`Ctrl+单击` 复制英文原名（见下文「点击复制」）。

**已拥有**：每个部件可以单独记拥有数量（`− 数量 +`），物品的部件全齐才显示「✓ 已凑齐」；
筛选面板的「拥有情况」可选 `全部 / 仅已拥有 / 隐藏已拥有`。记录由 Go 存在本机
（`%AppData%\WarframeRelicDB\owns.json`），工具栏「已拥有」面板可导出/导入 JSON 备份。

架构预留了多模块扩展：再加功能只要在 `src/core/features.ts` 注册一项、新建
`src/features/<id>/` 目录，导航与路由会自动跟着变。

---

## 快速开始

```powershell
pnpm install                                 # 前端依赖

# 开发（两个终端）
pnpm dev:web                                 # 终端 1：Vite，http://127.0.0.1:4173/
. scripts\go-env.ps1; go run . -dev-url http://localhost:4173
                                             # 终端 2：Go 进程 + 窗口，前端直连 Vite

# 构建
node scripts/build-local.ts                  # 前端 → dist/
node scripts/build-app.mjs                   # → release/WarframeRelicDB-v<版本>.exe
node scripts/app-check.ts                    # 自动挑最新 exe 跑 --selftest，末行 RESULT OK
```

`-dev-url` 是必须的：前端的桥（`window.mygo`）由 Go 进程注入，**只开 Vite 打开浏览器**会看到
「不在应用内运行」的报错——这是刻意的，没有降级路径。

### 数据同步

数据更新**在应用内**完成（设置页「更新数据」），不需要 Node.js：

| 动作 | 行为 |
| --- | --- |
| 同步遗物掉落 | 拉 wiki 三个 Lua 模块 → 重跑管线 → 写 `<userData>/data/relics.json` → 重新加载 |
| 同步版本索引 | 拉六个数据模块的 `Introduced` → 写 `<userData>/data/versions.json` |
| 导入中文名快照 | 选 JSON → 校验（≥ 500 条、≥ 50 条中文名）→ 写 `<userData>/data/names.json` |

`<userData>` = `%AppData%\WarframeRelicDB`。中文名是**烘进**遗物数据的，所以导入快照之后
还要再点一次「同步遗物掉落」才在界面上生效（设置页写了这句提示）。

要更新**仓库里的内嵌基线** `data/*.json`：同步后把 `%AppData%\WarframeRelicDB\data\*.json`
拷回仓库 `data/`，再跑 `go test ./...` 与 `node scripts/smoke-test.ts`（或 `pnpm smoke`；黄金测试会比对管线产出）。

### 校验

```powershell
pnpm typecheck       # vue-tsc（前端）+ tsc（scripts / shared）
pnpm smoke           # 冒烟测试：数据契约 + 中文名策略 + facets + 版本索引 + 分类排序（30 项）
pnpm check:locale    # 中文-only / 点击复制 / 页内查找 / 中英空格 / 更新日志 / 旧架构不得回来（86 项）
pnpm check:versions  # 按版本视图的分类顺序核对（59/59 个 tab）
. scripts\go-env.ps1; go vet ./...; go test ./...    # Go 静态检查 + 单元/黄金测试（6 个包）
```

pnpm 不可用时（本机是 Volta error）直接跑脚本，效果一致：`node scripts/smoke-test.ts`、
`node scripts/locale-check.ts`、`node scripts/render-check.ts`、
`node node_modules/vue-tsc/bin/vue-tsc.js --noEmit -p tsconfig.app.json`、
`node node_modules/typescript/bin/tsc --noEmit -p tsconfig.node.json`。

`go test` 需要 `dist/index.html`（`main.go` 有 `//go:embed all:dist`），裸克隆后先跑一次
`node scripts/build-local.ts`。

### 点击复制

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

### 页内查找（Ctrl+F）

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

### 已拥有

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
node scripts/build-app.mjs                       # 生成 Windows 图标/版本资源 + 编译 → release/WarframeRelicDB-v<版本>.exe
release\WarframeRelicDB-v2.0.2.exe --version     # 打印注入的发版号
release\WarframeRelicDB-v2.0.2.exe --selftest    # 无界面自检，8 项，末行 RESULT OK pass=8 fail=0 skip=0
```

> 需要 WebView2 Runtime（Windows 11 自带；Windows 10 及更早的系统要先装
> Microsoft Edge WebView2 Runtime），缺它双击 exe 会弹中文提示后退出。

`build-app.mjs` 自己设好 `GOROOT/GOPATH/GOCACHE/GOPROXY/CGO_ENABLED=0`（Go 装在仓库内
`.tools/go`，不在 PATH 里），用
`-ldflags "-s -w -H=windowsgui -X main.appVersion=<version> -X github.com/egoist/mygo.production=1"` 编译。`-H=windowsgui` 让双击启动
不带控制台黑窗，但从终端启动时 stdout 仍被继承。

**发版号唯一来源**：仓库根 `version.json` 的 `version`。它落在 exe 文件名、exe 属性里的
`FileVersion`（v2.0.2 起由 `go-winres` 写进 PE 资源）、`--version`、`--selftest` 与设置页「关于」里。

`--selftest` 不建窗口、不碰真实用户目录（需要落盘的检查项各自在 `os.TempDir()` 下建临时
目录、跑完即删），8 项检查覆盖内嵌
数据集/状态/版本索引、用 `data/raw/` 离线重跑一次遗物同步（条目数不减、`Revision` +1、中文名仍在、
内嵌字节不变）、`owns.json` 的写入/重启/损坏恢复。找不到 `data/raw` 时同步那项输出 `SKIP`
（`RESULT OK pass=6 fail=0 skip=1`），不算失败。

> 应用是**唯一的分发形态**。旧的 C# WebView2 壳、`node server/index.ts` HTTP 服务与全部
> TS 数据管线已在 2.0.0 删除（历史见 [CHANGELOG](CHANGELOG.md) 的 `## [2.0.0]`）。

### 发版流程（CHANGELOG + tag 是硬要求）

每次发版都必须写 CHANGELOG 并打 tag，缺一步 `scripts/release.ts` 会拒绝：

```powershell
# 1) 改发版号（唯一来源）
notepad version.json                  # "version": "2.0.1"

# 2) 在 CHANGELOG.md 顶部写一节
#    ## [2.0.1] - 2026-12-05
#    ### 修复
#    - ...

# 3) 重新构建
node scripts/build-local.ts
node scripts/build-app.mjs
node scripts/app-check.ts

# 4) 提交改动后发版
git add -A; git commit -m "fix: ..."
node scripts/release.ts --check               # 只校验：版本号 / CHANGELOG / tag 冲突 / 工作区
node scripts/release.ts -m "修复 xxx"          # 校验 → 提交 CHANGELOG → 打 v<版本> tag
```

规则细节：

- **版本号只有一个来源**：根 `version.json`。`release.ts`、`build-app.mjs` 都读它。
- **CHANGELOG 必须有对应章节**：`## [x.y.z]` 要能在 `CHANGELOG.md` 里找到，且正文必须有
  `### 新增/变更/修复/移除` 之类的小节、不少于 40 字符。
- **tag 名就是 `v<版本>`**，annotated tag；已存在会拒绝。
- **工作区必须干净**（只允许未跟踪文件）。
- 沙箱等禁止 Node spawn 的环境里，`release.ts` 会做完文件级校验并提示手动执行
  `git tag -a v<版本> -m "..."`。
- 完整历史见 [CHANGELOG.md](CHANGELOG.md)。

---

## 目录结构

```
warframe-wiki/
├─ main.go                  # 入口：embed dist/ 与 data/、窗口（无菜单栏）、--selftest/--version/--dev-url
├─ internal/
│  ├─ app/                  # IPC 后端：Dataset/Status/Versions/Info/Sync/ImportNames + 已拥有
│  ├─ dataset/              # 内嵌 vs 用户目录数据的读取、状态与 Golden 解析
│  ├─ owns/                 # 已拥有存储（原子写 + .bak + 损坏留档）
│  ├─ pipeline/             # 三条数据管线 + Lua 解析 + wiki 模块抓取 + 黄金测试
│  └─ selftest/             # --selftest 的 8 项检查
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
│     └─ settings/          # 设置页：数据状态 / 更新数据 / 中文名快照 / 已拥有 / 关于
├─ scripts/                 # 校验、构建与发版（不产出 data/）
│  ├─ build-local.ts        # 沙箱友好的前端构建（esbuild 垫片）
│  ├─ build-app.mjs         # ★ 图标/版本资源 + go build → release/WarframeRelicDB-v<版本>.exe
│  ├─ gen-icon.ps1          # 画 resources/icon.ico（System.Drawing，7 个尺寸）
│  ├─ app-check.ts          # 自动挑 release/ 里最新 exe 跑 --selftest
│  ├─ smoke-test.ts         # 冒烟测试（30 项）
│  ├─ locale-check.ts       # 中文-only / 点击复制 / 页内查找 / 中英空格 / 更新日志 / 旧架构（86 项）
│  ├─ render-check.ts       # 按版本视图的分类顺序核对（59 个 tab）
│  ├─ release.ts            # ★ 发版：校验 version + CHANGELOG → 提交 → 打 tag
│  ├─ setup-go.mjs          # 下载仓库内 Go 工具链到 .tools/
│  ├─ go-env.ps1            # 把 .tools/go 塞进当前 PowerShell 的 PATH
│  ├─ esbuild-local-shim.mjs
│  └─ lib/paths.ts          # 校验脚本用的三个数据文件路径
├─ data/                    # 内嵌基线（进 exe）
│  ├─ relics.json           # 前端唯一数据源（3,460,758 B，约 3.3MB）
│  ├─ names.json            # 官方中文名字典（导入校验的基线）
│  ├─ versions.json         # Prime 物品 → 发布版本索引
│  ├─ raw/*.lua             # wiki 模块原文（黄金测试与 --selftest 的离线输入，白名单提交）
│  └─ fixtures/*.json       # 灰机抓取结果的快照（userdict / redirects）
├─ archive/dictcy.json      # 灰机官方对照表（归档，不进产物）
├─ release/                 # exe 产物（gitignore）
├─ .tools/                  # 仓库内 Go SDK 与缓存（gitignore）
└─ CHANGELOG.md             # ★ 每次发版都必须新增一节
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
| `API.Sync` | 同步 `relics` 或 `versions`（进度走 `sync:progress` 事件） |
| `API.ImportNames` | 弹文件框导入中文名快照 |
| `API.Owns` / `API.SetOwn` / `API.ClearOwns` | 已拥有 读 / 写 / 清 |
| `API.ExportOwns` / `API.ImportOwns` | 已拥有 导出 / 导入（导入支持 `replace` 整份替换、`merge` 只补更大的值） |

事件：`sync:progress`（`{ target, stage, done, total }`）、`owns:changed`（`owns.Snapshot`）。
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
  不推导、不拼接、不使用国服译名。当前 176 个物品里 **116 个有中文名**。
  未收录清单见 `data/relics.json` 的 `meta.cnCoverage.missing`
  （60 个 = 51 个战甲（国际服战甲名不翻译）+ 8 个安魂 MOD + `Forma`）。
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
- 仓库内嵌基线 `data/*.json` 没有一条命令能直接重新生成：管线只写
  `%AppData%\WarframeRelicDB\data\`，更新基线要手工拷回（见「数据同步」）。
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
- 当前覆盖率 **162/176**：14 个没有版本的是 13 个非发行物（`Forma`、`Kuva`、`Riven Sliver`、`Ayatan Amber Star`、`Exilus Weapon Adapter`、8 个安魂 MOD）与 `Kavasa Prime`。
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
