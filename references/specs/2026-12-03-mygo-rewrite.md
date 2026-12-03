# 设计：v2 架构（MyGo + Go 后端）

> 状态：**待批准**（brainstorming HARD-GATE：批准后才写实现代码）
> 日期：2026-12-03
> 决策依据：m03671「整个切换到 mygo 框架，后端用 go 驱动，数据存储/计算/管理等都用 go 来完成。数据获取脚本放进软件设置页面」，m03727「按 go 方案走，体积增加太多」，m03765「用 mygo 吧，设计更现代」。

---

## 1. 背景：为什么必须换

v1.2.5 的形态是 **C# WinForms + WebView2 壳 + 进程内 HTTP 服务 + Vue 前端**。壳层用 `new TcpListener(IPAddress.Loopback, 0)` 让系统分配随机端口，页面地址因此每次启动都不同（`http://127.0.0.1:58841/` → 下次 `http://127.0.0.1:61234/`）。

**浏览器把存储按 origin 隔离。** 端口一变，origin 就变，`IndexedDB` 与 `localStorage` 全部换成一个空库。这解释了用户反复报告的「软件重新启动，记录的数据就没了」——不是 IndexedDB 不可靠，而是**我们让 origin 每次都变**。此前把原因归到「浏览器存储不稳」是误判。

结论：前端存储方案在这个壳里从一开始就站不住。把数据所有权交给 Go，落到用户目录的文件里，是唯一可靠解。

同时用户的三个诉求也要求后端出面：

| 诉求 | 现状 | v2 做法 |
|---|---|---|
| 数据不再丢 | 前端 IndexedDB（origin 会变） | Go 写 `owns.json`，原子替换 |
| 同步脚本进设置页 | `node scripts/*.ts` 命令行 | Go 实现同一套管线，设置页按钮触发 |
| 一个完整的应用 | 壳 + 外挂 node 服务 | 单一 exe，Go 管全部 |

## 2. 目标与非目标

**目标**

1. 单一可执行文件，Go 后端 + 内嵌 Vue 前端，不依赖外部进程、不开端口、不需要 Node。
2. 已拥有数据落在 Go 管理的用户目录文件里，**任何一次写入都立即落盘**，重启、换版本、重装都不丢。
3. 遗物掉落与版本索引的抓取搬进应用内设置页，联网即可更新，无需重装。
4. 前端沿用现有 Vue 3 + Vite 代码与全部交互契约（单击复制、Alt+单击 chip、中英对照、中文-only、稀有度铜/银/金）。
5. 数据管线用 Go 重写，且**输出与现有 `data/*.json` 语义级全字段等价**（黄金测试门槛：解析后比对全部字段，忽略 `generatedAt`）。

**非目标**

- 不改数据来源与中文名铁律（既不推导、也不拼接、也不用国服译名）。
- 不重写界面为原生 UI（MyGo 的 `ui` 包）——4012 行前端与全部交互契约会被推翻，收益为零。
- 不做多窗口、多标签、自动更新（后者留作后续可选项）。
- 不做网页版部署。v2 只有桌面应用。

## 3. 选型结论（已完成调研，不再讨论）

| 方案 | 体积 | 结论 |
|---|---|---|
| Electron | exe 85MB / 安装后 200MB+ | 架构最简单但体积不可接受，用户 m03727 否决 |
| Node + 系统 WebView | 后端 50MB 起 | 结构上不成立；gluon 停更三年，neutralino 的 Node 只能作子进程 |
| Wails v3 | 12–20MB | 可行备选，DX 成熟，但用户选了 MyGo |
| **MyGo v0.11.1** | **12–20MB** | **选定**：API 设计更现代（`mygo.Bind` 类型化 IPC + `NewEvent[T]` 类型化事件），文档齐全（含 `docs-zh/`），官方示例直接给出「JSON 存用户目录」的范式 |

MyGo 与本项目的契合点（已读 `docs/frontend.md`、`docs/cli.md`、`examples/todo` 源码确认）：

- 构建时前端内嵌，生产环境从 `mygo://localhost/`（Windows 上是 `http://mygo.localhost`）服务；**无扩展名的路径回退 `index.html`**，vue-router 的 history 模式可用。
- 官方明确建议「珍惜的数据交给 Go，例如用户目录里的文件，通过绑定方法交给页面」——正是本设计。
- `App.Path(mygo.PathUserData)` = `%AppData%\<应用名>`，首次使用时自动创建，不再自己猜路径。
- `mygo.Bind(v)` 把 Go 方法变成前端可调用的类型化函数；`mygo.NewEvent[T]` 广播变更（多窗口/多页面同步）。
- `mygo.Dialog.Open/Save` 提供原生文件对话框，导入导出 JSON 不必自己拼 UI。
- 无 cgo，`CGO_ENABLED=0` 默认，Windows 用 WebView2（与现状一致）。

## 4. 目标架构

```
┌───────────────────────── WarframeRelicDB.exe ─────────────────────────┐
│                                                                        │
│  Go 主进程（main.go → mygo.App.Run）                                   │
│  ┌──────────────┐  ┌──────────────┐  ┌───────────────┐  ┌───────────┐ │
│  │ internal/app │  │ internal/    │  │ internal/     │  │ internal/ │ │
│  │  API（绑定）  │→ │ dataset      │  │ owns（存储）   │  │ pipeline  │ │
│  │              │  │ 内嵌+覆盖加载 │  │ 原子写 owns.json│  │ 三条管线  │ │
│  └──────┬───────┘  └──────┬───────┘  └───────┬───────┘  └─────┬─────┘ │
│         │                 │                  │                │       │
│         │  //go:embed     │                  │ PathUserData    │ HTTP  │
│         │  dist/          │ data/*.json      │ %AppData%\...   │ 出网  │
│         ↓                 ↓                  ↓                ↓       │
│  ┌──────────────────────────────────┐   ┌─────────────┐  ┌──────────┐ │
│  │ WebView2 页面 mygo://localhost/  │   │ owns.json   │  │ 灰机/官方 │ │
│  │ Vue 3 + Vite 构建产物             │   │ owns.json.bak│ │ wiki      │ │
│  └──────────────────────────────────┘   └─────────────┘  └──────────┘ │
│                    ↕ window.mygo（类型化 IPC，无 HTTP、无端口）        │
└────────────────────────────────────────────────────────────────────────┘
```

关键变化：

- **没有 HTTP 服务**。`LocalServer.cs` 778 行手写 TCP HTTP 全部删除，`/api/*` 端点变成 Go 方法。少了端口、少了 origin 漂移、少了穿越与 MIME 的坑。
- **没有前端存储**。IndexedDB / localStorage 相关 414 行 `owns.ts` 收缩为薄封装。
- **没有 Node 运行时**。数据管线在 Go 里，设置页按钮直接调。

## 5. 仓库结构

```
wiki/
├── go.mod                        module warframe-relicdb（go 1.27）
├── go.sum
├── main.go                       mygo.App 启动、绑定、菜单、窗口
├── version.json                  发版号唯一来源（从 desktop/ 移上来）
├── mygo.config.ts                仅 `mygo dev`/`mygo build` 用；我们自带构建，可选
├── index.html                    （不变）
├── src/                          Vue 前端（大部分不变，见 §11）
├── data/                         relics.json / versions.json / names.json（构建期产物，入库）
├── archive/dictcy.json           归档，不打包（不变）
├── internal/
│   ├── app/       api.go         API 类型 + 绑定方法 + 事件声明
│   ├── dataset/   dataset.go     内嵌数据 + 磁盘覆盖 + 内存缓存 + 统计
│   ├── owns/      store.go       owns.json 原子写、备份、迁移
│   ├── pipeline/  lua.go         Lua 表字面量解析
│   │              wiki.go        action=raw 抓取（UA、超时、重试）
│   │              relics.go      Module:Void + DropTables + Missions
│   │              names.go       UserDict / DictCY / redirects
│   │              versions.go    6 个数据模块的 Introduced
│   └── selftest/  selftest.go    --selftest 无窗口自检
├── scripts/                      仅保留 Node 侧开发者脚本（见 §12）
└── references/                   文档（本设计落在 specs/）
```

删除：`desktop/`（8 个 C# 文件、ps1、tools、vendors 62MB）、`server/`（node 后端）、`scripts/sync-relics.ts`、`scripts/build-names.ts`、`scripts/build-versions.ts`、`scripts/lib/lua-parse.ts`（由 Go 版取代）、`scripts/dev.ts`。

## 6. 通信契约（Go ↔ 前端）

绑定一个类型，前端得到同名命名空间：

```go
// internal/app/api.go
type API struct { /* dataset, owns, pipeline 依赖 */ }

func (a *API) Dataset(ctx context.Context) (*dataset.Dataset, error)
func (a *API) Status(ctx context.Context) (dataset.Status, error)
func (a *API) Versions(ctx context.Context) (*dataset.VersionsFile, error)

func (a *API) Owns(ctx context.Context) (owns.Snapshot, error)          // {engine, counts: {key:count}}
func (a *API) SetOwn(ctx context.Context, item, part string, count int) error
func (a *API) ExportOwns(ctx context.Context) (string, error)          // 原生保存对话框
func (a *API) ImportOwns(ctx context.Context) (owns.ImportResult, error) // 原生打开对话框
func (a *API) ClearOwns(ctx context.Context) error

func (a *API) Sync(ctx context.Context, target string) (pipeline.SyncResult, error) // "relics" | "versions"
func (a *API) ImportNames(ctx context.Context) (pipeline.NamesResult, error)
func (a *API) Info(ctx context.Context) (AppInfo, error)               // 版本、路径、大小
```

事件：

```go
var OwnsChanged = mygo.NewEvent[owns.Snapshot]("owns:changed")
var SyncProgress = mygo.NewEvent[pipeline.Progress]("sync:progress")
```

前端桥（**不引入 `mygo-runtime` npm 依赖**，前端保持零运行时依赖）：

```ts
// src/core/bridge.ts
type MygoWindow = { mygo?: { call: (m: string, ...a: unknown[]) => Promise<unknown>; on: (e: string, f: (v: unknown) => void) => () => void } }
export const hasBridge = typeof (window as MygoWindow).mygo?.call === 'function'
export function call<T>(method: string, ...args: unknown[]): Promise<T>
export function on<T>(event: string, fn: (v: T) => void): () => void
```

`hasBridge === false` 时（用 `vite` 直接在浏览器里调样式）走内置 mock：数据从 `/data/relics.json` fetch，已拥有放内存。**保留浏览器可调试能力**，这对沙箱里无法截图时的验证很重要。

## 7. 数据层

- `//go:embed data/relics.json data/versions.json` 打进 exe（`relics.json` 3.3MB）。
- `data/names.json` **不内嵌**（构建期中间产物；中文名已烘进 relics.json 的 `itemCN`/`partCN`）。
- 运行时覆盖：若 `PathUserData/data/relics.json` 存在且 `meta.generatedAt` 不早于内嵌版本，则用它。设置页同步写到这里 → **更新数据不需要换 exe**。
- 启动时解析一次，缓存在内存（3.3MB JSON 约 40ms），之后所有查询走结构体。
- 结构体字段用 `json:"nameCN"` 之类标签镜像现有 `shared/types.ts`，保证前端拿到的形状与现在完全一致。加固项：加一条 `scripts/type-parity` 检查（解析 Go struct tag 与 TS interface 字段并比对），防止两侧漂移。

## 8. 存储层（已拥有）

**路径**：`mygo.App.Path(mygo.PathUserData)` → Windows `%AppData%\WarframeRelicDB`，由 MyGo 创建，不再自己探测。

**文件** `owns.json`：

```json
{
  "app": "warframe-relicdb",
  "kind": "owns",
  "version": 2,
  "updatedAt": "2026-12-03T12:00:00Z",
  "entries": { "Ash Prime|Neuroptics": 1, "Ash Prime|Blueprint": 2 }
}
```

**写盘协议**（`internal/owns`）：

1. 改内存镜像（`sync.Mutex` 保护，键数上限 607，微秒级）。
2. 序列化 → 写 `owns.json.tmp` → `f.Sync()` → `os.Rename(tmp, owns.json)`（Windows 上 `Rename` 对已存在文件是原子替换）。
3. 首次替换前把旧文件复制为 `owns.json.bak`（仅当内容有变化）。
4. 广播 `OwnsChanged`。

**读盘**：主文件不存在 → 先尝试 `.bak`（能解析且有条目就采用，并立即回写主文件）；`.bak` 也不可用 → 空库。解析失败 → 先尝试 `.bak`：有可用备份就先把它装进内存、把坏主文件改名为 `owns.json.corrupt-<时间戳>` 留档，再回写主文件；无可用备份则改名留档并以空库启动。全程只记日志、不阻塞启动。

**兼容旧格式**：现有导出文件 `{app,kind,version:1,exportedAt,entries:[{key,count,at}]}` 在导入时自动识别（数组 vs 对象）。

**为什么不用 SQLite**：≤607 个键、单进程、单写者。JSON + 原子 rename 的复杂度与依赖都更低；MyGo 的 SQLite 插件还要引入原生模块。

## 9. 数据管线（Go 移植）

沿用现有三线，只换语言：

| 管线 | 现有 TS | Go | 数据源 |
|---|---|---|---|
| 遗物掉落 | `sync-relics.ts` 988 行 + `lua-parse.ts` 381 行 | `pipeline/{lua,wiki,relics}.go` | `wiki.warframe.com` 的 `Module:Void/data`、`Module:DropTables/data`、`Module:Missions/data`，`action=raw` |
| 中文名 | `build-names.ts` 257 行 | `pipeline/names.go` | `data/fixtures/userdict.json`（快照）、`archive/dictcy.json`、`data/fixtures/redirects.json` |
| 版本索引 | `build-versions.ts` 177 行 | `pipeline/versions.go` | 6 个 `Module:*/data` 的 `Introduced` 字段 |

移植可行性已实测：四个 TS 文件**零第三方依赖**、无 lookahead/lookbehind/命名捕获/反向引用（Go 的 RE2 完全兼容）、`fetch` 只出现 2 次且都带自定义 UA。

**黄金测试（唯一的正确性门槛）**：

```
go test ./internal/pipeline/...   # 黄金测试：从 data/raw/*.lua + fixtures 离线重算
→ 与仓库里的 data/relics.json、data/versions.json、data/names.json 语义级全字段相等（忽略 meta.generatedAt）
```

必须先做到 0 差异，才允许删除 TS 版脚本。

**在线 vs 离线**：`-offline` 读本地 `data/raw/*.lua`；在线模式抓 `action=raw`（UA 与超时策略照抄现状）。灰机 `Data:DictCY` 依旧被 Cloudflare 403 拦，所以**中文名只能手动导入快照**，设置页对此明说，不做假按钮。

## 10. 设置页

新增 `src/features/settings/SettingsFeature.vue`，路由 `/settings`，在 `src/core/features.ts` 注册（现有 FEATURES 表驱动导航，会自动出现在顶栏与路由中）。

分区：

1. **数据状态** — 遗物数 / 物品数 / `meta.generatedAt` / 当前生效数据的来源（内嵌 or 用户目录 + 绝对路径）。
2. **更新数据** — 两个按钮：「同步遗物掉落」「同步版本索引」。点击后 `API.Sync(...)`，通过 `SyncProgress` 事件显示阶段与结果（条目数、耗时、写入路径）。失败给出明确原因（无网络 / 站点改版 / 解析失败）。
3. **中文名快照** — 「导入 UserDict 快照」按钮（`API.ImportNames` 走原生打开对话框），并说明为什么不能自动抓（Cloudflare 拦截）。
4. **已拥有数据** — 存储路径（可复制）、导出 JSON、导入 JSON、清空（二次确认）。原来的 `OwnPanel.vue` 保留，改为调用这些方法。
5. **关于** — 应用版本、构建时间、Go 版本、WebView2 版本、数据版本。

## 11. 前端改造清单

| 文件 | 动作 | 规模 |
|---|---|---|
| `src/core/bridge.ts` | 新增：`call` / `on` / `hasBridge` / mock | 新增 ~90 行 |
| `src/features/relics/api.ts` | 重写内部实现为桥调用，**4 个函数签名不变** | 改 ~40 行 |
| `src/core/http.ts` | 删除（`getJSON`/`postJSON`/`HttpError` 不再需要） | -25 行 |
| `src/core/owns.ts` | 414 行 → ~150 行：Go 存储的薄封装，对外 API（`ownCounts`/`ownCount`/`setOwn`/`bumpOwn`/`partFilled`/`itemOwned`/`ownedEntryCount`/`ownedItemCount`/`ownEngine`）**全部保留** | 重写 |
| `src/features/settings/*` | 新增设置页 + 样式 | 新增 ~350 行 |
| `src/core/features.ts` | 注册 settings | +12 行 |
| `src/App.vue` | 若导航是硬编码则加设置入口（当前由 FEATURES 生成，预计零改） | 0 |
| `src/features/relics/RelicsFeature.vue` | `initOwnsStore()` 改为 `await owns.init()`；订阅 `owns:changed` | ~5 行 |
| `src/features/relics/components/ToolbarBar.vue` | 「重新同步数据」按钮改为跳 `/settings`（应用内不再需要 HTTP 刷新） | ~10 行 |
| `src/features/relics/views/VersionsView.vue` 等 | 不动 | 0 |

**交互契约全部保留**（`references/04` 记录的清单逐条适用）：只显示中文、档位四词不出现、单击复制、Ctrl+单击英文、Alt+单击 chip、`noRowClick`、抽屉栈、中英对照、CSV 列、`COLLAPSED_LIMIT=18`、稀有度铜/银/金、`.empty-block` 类名。

## 12. 构建与发版

**前端**：`node scripts/build-local.ts` → `dist/`（沙箱里 `vite build` 因 spawn EPERM 不可用，这个绕行脚本必须保留）。

**打包**（不需要 mygo CLI，也不需要 Bun）：

```go
// main.go
//go:embed all:dist
var distFS embed.FS
// ...
web, _ := fs.Sub(distFS, "dist")
mygo.SetFrontend(web)
```

```powershell
go build -trimpath -tags mygo_noinspector -ldflags "-s -w -H=windowsgui -X main.appVersion=$v -X github.com/egoist/mygo.production=1" -o desktop/dist/WarframeRelicDB-v$v.exe .
```

可选：`go install github.com/egoist/mygo/cmd/mygo@v0.11.1` 提供 `mygo dev`（热重载）与 `mygo build`（NSIS 安装包）。二者都是**锦上添花**，不是构建链的必要环节——这点很重要，因为沙箱里 CLI 可能跑不动。

**发版流程**（保持既有铁律：CHANGELOG + tag）：

1. 改 `version.json` + `CHANGELOG.md` 新段。
2. `node scripts/build-local.ts` → `go build ...` → `release/WarframeRelicDB-v<版本>.exe`。
3. `node scripts/app-check.ts`（跑新 exe 的 `--selftest`，末行 `RESULT OK`）。
4. `node scripts/release.ts` 或手动 `git commit` + `git tag -a`。

**体积预期**：Go 静态 ~4MB + 前端 ~0.5MB + gzip 数据 ~0.25MB ≈ **5–6MB**（对比现状 1.4MB）。用户已接受该代价。

## 13. 旧数据迁移

旧版数据在 WebView2 的 IndexedDB 里，而 origin 含随机端口，**已无法定位**，实际等同丢失（这是既成事实，用户已决定换方案）。

给用户留的补救路径：

- 设置页「导入 JSON」接受旧版导出的备份文件（`{kind:"owns",version:1,entries:[...]}` 两种格式都识别）。
- 不提供“扫描旧 WebView2 profile”这种高风险迁移——收益低、bug 面大。

## 14. 验证与验收

沙箱里**无法目视 GUI**（headless 浏览器被拦），所以验证分三层：

| 层 | 手段 | 门槛 |
|---|---|---|
| 单元 | `go test ./...`（owns 原子写/损坏恢复、管线解析、版本归并、Lua 解析） | 全绿 |
| 数据一致性 | 管线黄金测试（§9） | 0 差异 |
| 应用自检 | `WarframeRelicDB.exe --selftest`：无窗口跑数据加载、绑定调用、owns 读写与重启持久化、管线离线重算 | 全绿，输出 `RESULT OK pass=N fail=0` |
| 前端静态 | 保留 `scripts/smoke-test.ts`（43 项）/`locale-check.ts`（48 项）/`render-check.ts`（59 项），只读 JSON 与源码，不依赖服务端 | 全绿 |
| 人工 | 用户实际打开 exe 验收窗口、样式、交互 | 用户确认 |

`--selftest` 的设计要点：`main` 把 `selftest.Options{TempDir: os.TempDir(), Data: 内嵌 dataFS}` 传进去，需要落盘的检查项各自 `os.MkdirTemp(opts.TempDir, ...)` 建临时目录、跑完即删，不污染真实数据；不创建窗口，因此不需要图形会话。

## 15. 风险与对策

| 风险 | 等级 | 对策 |
|---|---|---|
| MyGo 是 v0.x，API 可能破坏性变动 | 中 | `go.mod` 锁 `v0.11.1`；升级单独评估并跑全套自检 |
| 沙箱里 `go build` 不可用 | ~~高~~ **已消除** | 已实测：Go 1.27.4 下载解压、`go build` 成功产出 2.4MB exe |
| 需要 Bun / npm CLI | 低 | 设计上不依赖：`mygo.SetFrontend` + `embed` 直接 `go build`；前端仍由我们的 Vite 构建 |
| 管线移植出错 | 高 | 黄金测试 0 差异才准删 TS 版 |
| 体积从 1.4MB 涨到 5–6MB | 低 | 用户已明确接受 |
| 前端在无桥环境（浏览器直开）白屏 | 中 | `hasBridge` 分支 + mock 数据源 |
| WebView2 Runtime 缺失 | 低 | 与现状相同；`mygo.WebViewAvailable()` 探测并提示 |
| 删除 `server/` 后无法在浏览器访问站点 | 低 | 只有桌面应用是目标；开发时用 vite 直开（mock 模式） |

## 16. 里程碑

| 阶段 | 内容 | 完成判据 |
|---|---|---|
| **M0 脚手架** | `go.mod`、`main.go`（App.SetName、SetFrontend、Bind 一个 `Ping`）、嵌入一个占位 `dist/` | `go build` 出 exe，双击能开窗口并显示现有前端首页 |
| **M1 只读** | `internal/dataset` 内嵌并解析 `data/*.json`、`API.Dataset/Status/Versions`、前端 `bridge.ts` + `api.ts` 改造 | 四个视图在真实 exe 里正常渲染，数据与现在一致 |
| **M2 存储** | `internal/owns`、`API.Owns/SetOwn/Clear/Export/Import`、前端 `owns.ts` 重写、`OwnsChanged` 事件 | 部件数量可标记；**关掉 exe 再开，数据仍在**；`--selftest` 覆盖重启持久化 |
| **M3 管线** | `internal/pipeline` 四个文件、`internal/selftest` 的离线重算检查、黄金测试 | 离线重算与仓库数据 0 差异 |
| **M4 设置页** | `/settings` 五个分区、同步按钮与进度事件 | 点按钮能真的更新数据；中文名只能导入快照 |
| **M5 清理发版** | 删 `desktop/`、`server/`、TS 管线；更新 `references/`、`README`、`CHANGELOG` | v2.0.0 exe + tag；文档与代码一致 |

每阶段结束都跑：`go vet ./...`、`go test ./...`、前端三连、`--selftest`。

## 17. 待确认（请批准或指出问题）

1. **发版号**：这次是架构换代，建议 **v2.0.0**（现有数据格式兼容，升级只需重开 exe）。同意吗？
2. **打包范围**：先只出单文件 exe，不生成 NSIS 安装包（安装包需要 mygo CLI 下载 NSIS，多一层不确定性）。可以吗？
3. **中文名仍然只能手动导入快照**（灰机 Cloudflare 拦截，自动抓会 403）。接受这个限制吗？
4. **删除 Node 后端与网页版能力**：`server/` 与 `http://127.0.0.1:4173` 的浏览器访问将永久消失，只剩桌面应用。确认？
5. **已拥有的粒度**保持“部件级数量”，设置页新增“清空全部”二次确认。确认？

> 批准后我会用 `writing-plans` 把 M0–M5 拆成可执行的任务清单，然后从 M0 开始实现。
