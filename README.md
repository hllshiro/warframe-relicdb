# Warframe 资料站

Vite + Vue 3 + TypeScript 构建的 Warframe 资料站。前后端都在同一个仓库里，**直接用 Node 运行**
（Node 22.6+ 原生支持 TypeScript 类型擦除，生产环境不需要构建后端）。

当前包含一个功能模块：

| 功能 | 路由 | 内容 |
| --- | --- | --- |
| 遗物数据库 | `/relics`、`/relics/parts`、`/relics/items` | 800 个遗物（41 个在库）、176 个 Prime 物品、607 个部件；多维筛选 / 详情抽屉 / CSV 导出 |
| 按版本浏览 | `/relics/versions` | 162 件 Prime 物品按发布版本（59 个）分 tab，版本从新到旧；tab 内列出物品 → 零件 → 零件出处遗物 |

界面**只显示中文**：没有中英并列的开关，也没有原文模式。想核对英文原名时——
详情抽屉底部有「中英对照」表（中文 ↔ 英文原名，未收录的标「未译」）；
所有游戏文本**单击即复制**，`Ctrl+单击` 复制英文原名（见下文「点击复制与中英对照」）。

**已拥有**：每个部件可以单独记拥有数量（`− 数量 +`），物品的部件全齐才显示「✓ 已凑齐」；
筛选面板的「拥有情况」可选 `全部 / 仅已拥有 / 隐藏已拥有`。记录存在本机，
工具栏「已拥有」面板可导出/导入 JSON 备份（见下文「已拥有」）。

架构预留了多模块扩展：再加功能只要在 `src/core/features.ts` 注册一项、新建
`src/features/<id>/` 目录，导航、路由、静态服务都会自动跟着变。

---

## 快速开始

```bash
pnpm install          # 安装依赖
pnpm dev              # 开发：Vite(4173) + API(4173)，打开 http://127.0.0.1:4173/
pnpm build            # 构建前端到 dist/
pnpm start            # 生产：Node 服务器，打开 http://127.0.0.1:4173/
```

局域网访问：`pnpm start` 默认监听 `0.0.0.0:4173`，同网段设备用 `http://<本机IP>:4173/` 即可。`pnpm dev` 时 Vite 也用 4173（strictPort，不自动顺延），与生产服务不能同时开。

### 数据同步

```bash
pnpm sync             # 在线拉取 wiki.warframe.com 的 Module:Void/data 等 → 重写 data/relics.json
pnpm sync:offline     # 用 data/raw/*.lua 缓存重新解析（不联网）
pnpm names            # 用 data/fixtures/*.json 重新生成 data/names.json（中文名字典）
pnpm versions         # 在线拉取各数据模块的 Introduced 字段 → 重写 data/versions.json（按版本视图用）
```

网页上的「重新同步数据」按钮 = `POST /api/sync`，效果等同 `pnpm sync`。
**纯 nginx 静态托管时没有 `/api/sync`**，那种部署方式必须手动跑 `pnpm sync`。

### 校验

```bash
pnpm typecheck        # vue-tsc（前端）+ tsc（server/scripts）
pnpm smoke            # 冒烟测试：数据契约 + 中文名策略 + facets + 版本索引 + API + offline 同步
pnpm check:locale     # 中文-only 改造核对：无英文残留 + data-copy 覆盖 + 中英对照表复算
pnpm check:versions   # 按版本视图的分类顺序核对（战甲 → 主手 → 副手 → 近战 → 其他）
```

### 点击复制与中英对照

所有**游戏文本**（物品名、部件名、遗物名、档位、地图、任务类型、出处、掉落）都可以复制，
界面按钮/标题等说明文字**不在**复制范围：

| 操作 | 效果 |
| --- | --- |
| 单击 | 复制该文本（右下角弹出「已复制 …」，元素闪一下金色） |
| `Ctrl` / `Cmd` + 单击 | 复制**英文原名**（元素上有 `data-copy-en` 时） |
| `Alt` + 单击可点的 chip | 执行 chip 原本的动作（打开详情 / 聚焦出处） |

实现：任意元素加 `data-copy="文本"` 即可，`src/core/copy.ts` 在 `App.vue` 里挂一次全局委托监听，
不需要逐个绑定。拖选文字时不抢复制；剪贴板 API 不可用时回落到 `execCommand`。

中英对照表在详情抽屉底部，由页面已有字段直接生成（物品 `itemCN↔item`、部件 `partCN↔part`、
地图 `planetCN↔planet`、任务类型 `typeCN↔type`）。**遗物名官方没有中文译名**，所以不出现在表里；
查不到的条目显示红色「未译」，绝不推导或拼接译名（沿用中文名铁律）。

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
| 工具栏「已拥有」面板 | 导出/导入 JSON 备份、清空、查看当前存储引擎 |

判定规则：**该物品所有部件的数量都 ≥ 1 才算「已凑齐」**（`PART_NEED = 1`）。
遗物视图判断的是「它掉落的物品是否都已凑齐」，部件视图看该部件，物品视图看整件物品。
按版本视图是**标记用得最多的场景**，所以每个部件前都直接放了数量控件，不受筛选影响。

记录保存在本机，不进 `data/*.json`（那份文件每次同步都会被重写）：
IndexedDB（库 `relicdb` / 仓库 `owns`）优先，不可用时降级 `localStorage['relicdb.owns']`，
再不行仅内存——面板第一行会如实显示当前用的是哪个。换机器或清缓存前记得导出备份。

### 桌面版（Windows exe，单文件 + 发版号）

```powershell
node scripts/build-local.ts                                          # 先出 dist/
powershell -ExecutionPolicy Bypass -File desktop\build-desktop.ps1    # 产物：desktop/dist/ 里只有一个 exe
desktop\dist\WarframeRelicDesktop-v1.0.0.exe --selftest               # 无界面自检，末行 RESULT OK
desktop\dist\WarframeRelicDesktop-v1.0.0.exe --webview-selftest       # 真起窗口 + 真初始化 WebView2
```

（等价：`pnpm desktop` / `pnpm desktop:check` —— 后者自动找 dist 里带版本号的那个 exe 跑 `--selftest`。）

**发版号**只有一个来源：`desktop/version.json` 的 `version`。发新版本时改这一行再构建即可；
也可以用 `-Version 1.2.0` 临时覆盖某一次构建。版本号会落到三处：

| 位置 | 表现 |
| --- | --- |
| exe 文件名 | `WarframeRelicDesktop-v1.0.0.exe` |
| exe 文件属性 | 文件版本 / 产品版本 `1.0.0.0`，描述「Warframe 资料站（桌面版）v1.0.0」 |
| 运行时 | 窗口标题「Warframe 资料站 1.0.0」、帮助→关于、`/api/health` 的 `version` 字段 |

用系统自带的 .NET Framework csc 编译 WinForms + WebView2 壳，**不需要 .NET SDK / Electron**。
产物是**单个约 1.4 MB 的 exe**：站点、数据、WebView2 两个托管 dll、原生 loader、图标全部内嵌，**拷走这一个文件就能用**；
目标机器只需装有 WebView2 Runtime。首次运行会把站点解到 `%LOCALAPPDATA%\WarframeRelicDesktop\bundle-<指纹>\`（不可写时退到 `%TEMP%`）。
壳内自带 `127.0.0.1` 随机端口的只读服务（静态资源 + `index.html` 回退 + `/api/health|status|relics|versions`），
`/api/sync` 固定返回 501 —— 数据更新要在有 Node.js 的机器上同步后重新构建。详见 [桌面版文档](references/05-桌面版.md)。

> 桌面版是**唯一的分发形态**：网页版服务（`node server/index.ts`，4173 端口）已停用，不再对外起服务。
> 本地开发仍可用 `pnpm dev` 临时拉起 Vite + API 调试。

### 发版流程（CHANGELOG + tag 是硬要求）

每次发版都必须写 CHANGELOG 并打 tag，缺一步 `scripts/release.ts` 会拒绝：

```powershell
# 1) 改发版号（唯一来源）
notepad desktop\version.json          # "version": "1.0.1"

# 2) 在 CHANGELOG.md 顶部写一节
#    ## [1.0.1] - 2026-12-01
#    ### 修复
#    - ...

# 3) 重新构建
node scripts/build-local.ts
powershell -ExecutionPolicy Bypass -File desktop\build-desktop.ps1

# 4) 提交改动后发版
git add -A; git commit -m "fix: ..."
node scripts/release.ts --check               # 只校验：版本号 / CHANGELOG / tag 冲突 / 工作区
node scripts/release.ts -m "修复 xxx"          # 校验 → 提交 CHANGELOG → 打 v1.0.1 tag
```

规则细节：

- **版本号只有一个来源**：`desktop/version.json`。exe 名、PE 文件属性、窗口标题、`--selftest`、`/api/health` 都从它来。
- **CHANGELOG 必须有对应章节**：`## [x.y.z]` 要能在 `CHANGELOG.md` 里找到，且正文必须有 `### 新增/变更/修复/移除` 之类的小节、不少于 40 字符。
- **tag 名就是 `v<版本>`**，annotated tag；已存在会拒绝，防止悄悄覆盖。
- **工作区必须干净**（只允许未跟踪文件），避免把半成品打进 tag。
- 沙箱等禁止 Node spawn 的环境里，`release.ts` 会做完文件级校验并提示你手动执行 `git tag -a v<版本> -m "..."`。
- 完整历史见 [CHANGELOG.md](CHANGELOG.md)。

---

## 目录结构

```
warframe-wiki/
├─ index.html               # Vite 入口
├─ vite.config.ts           # 别名 @ → src、@shared → shared；/api 代理到 4173
├─ tsconfig*.json           # app(DOM) / node(服务端与脚本) 两套配置
├─ shared/                  # 前后端共享：类型与常量（唯一真相源）
│  ├─ types.ts              # RelicDataset / Relic / PrimeItem / API 响应类型
│  └─ constants.ts          # 档位、稀有度、部件中文名、localStorage 键
├─ src/
│  ├─ main.ts               # createApp + router
│  ├─ App.vue               # 外壳；多个功能时自动出现顶部功能导航
│  ├─ router.ts             # 由 FEATURES 注册表生成路由
│  ├─ style.css             # 全局样式（暗色主题）
│  ├─ core/                 # 与业务无关的基础设施
│  │  ├─ features.ts        # ★ 功能注册表：新增模块从这里开始
│  │  ├─ http.ts            # getJSON / postJSON
│  │  ├─ lang.ts            # 显示语言（已固定为中文，仅保留类型兼容）
│  │  ├─ copy.ts            # ★ 点击复制：全局 data-copy 委托监听 + toast
│  │  ├─ owns.ts            # ★ 已拥有：部件级数量记录（IndexedDB → localStorage → 内存）
│  │  ├─ format.ts          # dItem / dFull / dPlanet / 概率与日期格式化
│  │  ├─ sort.ts            # 遗物自然排序（档位 → 字母 → 数字）
│  │  └─ csv.ts             # CSV / JSON 导出（带 BOM）
│  ├─ components/           # 通用组件
│  │  ├─ DataTable.ts       # 可排序表格（吸顶首列、行点击、空状态）
│  │  ├─ cells.ts           # 单元格片段：档位/稀有度/出处/掉落/遗物 chip（均带 data-copy）+ 数量控件
│  │  ├─ OwnStep.ts         # 部件数量控件的组件包装（抽屉里用）
│  │  ├─ LocList.ts         # 出处列表（最多 3 条 + 更多）
│  │  ├─ DropChips.ts       # 掉落物 chips
│  │  └─ RelicChipList.ts   # 遗物 chips
│  └─ features/relics/      # 遗物数据库模块
│     ├─ RelicsFeature.vue  # 模块外壳（页头 + 表格 + 状态栏 + 抽屉）
│     ├─ api.ts             # 四个接口调用（数据集 / 状态 / 同步 / 版本）
│     ├─ store.ts           # ★ 全部状态与筛选逻辑（响应式，无 Pinia）
│     ├─ columns.ts         # 三个视图的列定义 + CSV 行映射
│     ├─ versions.ts        # 按版本视图的纯计算：版本分组 → 物品 → 零件
│     ├─ components/        # ViewTabs / ToolbarBar / FilterPanel / FilterRow
│     │                     # ChipBar / ActivePills / AppFooter / DetailDrawer / OwnPanel
│     └─ views/             # RelicsView / PartsView / ItemsView / VersionsView
├─ server/                  # 生产服务器（node:http，零依赖）
│  ├─ index.ts              # 路由分发 + 静态资源 + SPA 回退 + 优雅退出
│  ├─ http.ts               # sendJSON / gzip / 静态文件 / 防目录穿越
│  ├─ store.ts              # 数据集缓存（按 mtime+size 失效）
│  ├─ config.ts             # 路径与 PORT/HOST
│  ├─ api/relics.ts         # /api/health /status /relics /sync
│  └─ api/versions.ts       # /api/versions（按版本视图的版本索引）
├─ scripts/                 # 数据管线（node 直跑 .ts）
│  ├─ sync-relics.ts        # 拉取 wiki 模块 → 解析 → 合并出处 → 写 relics.json
│  ├─ build-names.ts        # 灰机 UserDict（优先）+ DictCY + 页面重定向 → names.json
│  ├─ build-versions.ts     # wiki 各数据模块 Introduced 字段 → versions.json
│  ├─ dev.ts                # 并行启动 Vite 与 API
│  ├─ smoke-test.ts         # 冒烟测试
│  ├─ locale-check.ts       # 中文-only / 点击复制 / 中英对照 / 已拥有 静态校验（41 项）
│  ├─ render-check.ts       # 按版本视图的分类顺序核对（59 个 tab）
│  ├─ desktop-check.ts      # 自动挑 dist 里带版本号的 exe 跑 --selftest
│  ├─ release.ts            # ★ 发版：校验 version + CHANGELOG → 提交 → 打 tag
│  └─ lib/{lua-parse,paths}.ts
├─ data/
│  ├─ relics.json           # 生成物：前端与 API 的唯一数据源（约 3.1MB / gzip 后 ~500KB）
│  ├─ names.json            # 生成物：官方中文名字典
│  ├─ versions.json         # 生成物：Prime 物品 → 发布版本索引
│  ├─ raw/*.lua             # wiki 模块原文缓存（offline 同步用）
│  └─ fixtures/*.json       # 灰机抓取结果的快照（userdict / dictcy / redirects）
├─ desktop/                 # WebView2 桌面壳（WinForms + 进程内只读服务）
│  ├─ src/                  # Program / MainForm / LocalServer / EmbeddedAssets / WebView2Bootstrap / KeysPreview / NativeMethods
│  ├─ tools/DesktopTools.cs # 构建期：生成图标、建快捷方式、读回版本信息
│  ├─ build-desktop.ps1     # 一键构建（打资源包 + csc 内嵌 + rcedit）
│  ├─ version.json          # ★ 发版号唯一来源
│  ├─ vendors/              # 构建依赖缓存（WebView2 SDK / rcedit，已 gitignore）
│  └─ dist/                 # 产物：只有 WarframeRelicDesktop-v<版本>.exe（单文件，已 gitignore）
├─ CHANGELOG.md             # ★ 每次发版都必须新增一节
└─ docs/                    # 调研笔记、历史脚本与数据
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

3. 需要后端接口时在 `server/api/` 加处理函数，并在 `server/index.ts` 的 `route()` 里挂上。
4. 需要在顶部导航出现：`FEATURES.length > 1` 时 `App.vue` 会自动渲染 `.featnav`。

---

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 存活检查，返回 uptime 与 node 版本 |
| GET | `/api/status` | 数据集状态：路径、字节数、修改时间、年龄、stats |
| GET | `/api/relics` | 完整数据集（gzip 后约 500KB） |
| POST | `/api/sync` | 触发在线同步；并发时返回 409 |
| GET | `/api/versions` | Prime 物品的发布版本索引；缺 `data/versions.json` 时返回 404 并提示 `pnpm versions` |

所有 `/api/*` 响应都带 `cache-control: no-store`。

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
  不推导、不拼接、不使用国服译名。当前 176 个物品里 **116 个有中文名**
  （116 个来自社区词库，对照表是其中的子集）。
  未收录清单见 `data/relics.json` 的 `meta.cnCoverage.missing`
  （60 个 = 55 个战甲国际服不翻译 + 8 个安魂符号 + `Forma`）。
- **只有中文显示**：界面不再提供原文模式或中英并列；英文原名通过详情抽屉的
  中英对照表与 `Ctrl+单击` 复制查看（见「点击复制与中英对照」）。

---

## 环境要求

- Node >= 22.6（生产直接用 `node server/index.ts` 跑，无需 tsc 编译）
- pnpm >= 10
- 国内网络下若 `pnpm install` 下载失败，先配置镜像：
  `pnpm config set registry https://registry.npmmirror.com`

> 注意：本仓库的 `.npmrc` 设了 `node-linker=hoisted`。pnpm 默认的符号链接布局在部分 Windows
> 环境下会让 `vue-tsc` 找不到 `@volar/*` 依赖，扁平布局可以规避。

---

## 与旧版（v1）的关系

改造前的单文件版本（`index.html` 一个文件里塞下全部 HTML/CSS/JS + `sync.mjs` + `serve.mjs`）
已整体删除，不再维护（v1 的历史见 [版本历史](references/06-验证与发版.md#4-版本历史)）。

新版的筛选逻辑（行首类别名与 `+N 个` 同一套展开逻辑、COLLAPSED_LIMIT=18、
localStorage 键 `relicdb.expand` / `relicdb.sort`）与旧版完全一致，视觉样式也沿用，
所以迁移后操作手感不变（旧版的 `relicdb.lang` 语言开关已随中文-only 改造移除，残留值会被忽略）。

## 已知限制

- `vite build` 需要 esbuild 子进程；在受限沙箱（禁止 spawn）里会报 `Error: spawn EPERM`，
  需要普通终端权限运行。
- 中文名只能靠灰机 wiki 的快照：`data/fixtures/userdict.json`（社区词库，优先）与
  `archive/dictcy.json`（官方对照表，兜底，**归档不进产物**）。
  该站对 node/python 直连返回 Cloudflare 403，刷新快照需人工用浏览器抓取。
  `userdict.json` 的抓取方式：`api.php?action=parse&contentmodel=wikitext&prop=text`
  + `{{Ch|英文名}}` 逐名求值（见 [灰机 wiki 抓取方法](references/03-灰机wiki抓取方法.md)，
  避开 350KB 原文抓不全的问题）。


---

## 按版本视图的数据来源

`data/versions.json` 由 `scripts/build-versions.ts` 生成：抓取 WARFRAME Wiki 下列数据模块的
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
- 当前覆盖率 **162/176**：14 个没有版本的是 12 个非发行物（`Forma`、`Kuva`、`Riven Sliver`、`Ayatan Amber Star`、`Exilus Weapon Adapter`、8 个安魂符号）与 `Kavasa Prime`。
- 遗物的 `introduced` 是**遗物**的引进版本，不是物品发布版本，所以不能拿它给物品分组。

---

## 文档

正式文档都在 [`references/`](references/00-索引.md)，按主题组织：

| 文档 | 讲什么 |
| --- | --- |
| [数据来源与管线](references/01-数据来源与管线.md) | 三条数据线、取源顺序、中文名铁律、fixtures 快照 |
| [数据结构](references/02-数据结构.md) | `relics.json` / `names.json` / `versions.json` 的完整字段契约与词表 |
| [灰机 wiki 抓取方法](references/03-灰机wiki抓取方法.md) | 中文名怎么抓、两个 URL 编码坑 |
| [架构与交互契约](references/04-架构与交互契约.md) | 功能注册、状态管理、必须保留的交互、服务端、踩坑记录 |
| [桌面版](references/05-桌面版.md) | 单文件 exe 构建、发版号、内嵌原理、壳内服务、快捷键 |
| [验证与发版](references/06-验证与发版.md) | 校验脚本覆盖范围、发版流程、git 约定、待办、版本历史 |
