# v2 架构（MyGo + Go 后端）实施计划

> **给自动化执行者：** 必需子技能：`subagent-driven-development`（推荐）或 `executing-plans`，按任务逐条实现。步骤用复选框（`- [ ]`）跟踪。

**目标：** 把 C# WinForms + WebView2 壳 + Node 后端 + Vue 前端的组合，换成单个 MyGo（Go）应用：内置 Vue 前端、Go 管理数据与已拥有存储、抓取管线搬进应用内设置页。

**架构：** Go 进程用 `mygo.SetFrontend` 伺服内嵌的 Vite 构建产物；页面与 Go 之间走 `window.mygo.call` 的类型化 IPC，不再有 HTTP 服务和端口。已拥有数据由 Go 写入 `%AppData%\WarframeRelicDB\owns.json`（临时文件 + rename 原子替换 + `.bak` 兜底）。三条数据抓取管线用 Go 重写，并有「与仓库现有 JSON 逐字节等价」的黄金测试把关。

**技术栈：** Go 1.27.4、MyGo `v0.11.1`（`CGO_ENABLED=0`）、Vue 3 + Vite 6 + TypeScript（现有代码）、Windows WebView2 Runtime、Node 仅作开发工具（前端构建与校验脚本）。

**规格：** [`references/specs/2026-12-03-mygo-rewrite.md`](../specs/2026-12-03-mygo-rewrite.md)

> 计划落到 `references/plans/`（不是 `docs/superpowers/plans/`）：本项目在 v1.1.0 已把 `docs/` 整体拆除、统一用 `references/`，遵循既有约定。

## 全局约束

- **Go 工具链位置**：`wiki/.tools/go`（GOROOT），`GOPATH`/`GOMODCACHE`/`GOCACHE` 都在 `wiki/.tools/` 下；`.tools/` 已在 `.gitignore`。首次使用跑 `node scripts/setup-go.mjs`，交互式会话用 `. .\scripts\go-env.ps1` 加载环境。
- **Go 版本**：1.27.4（MyGo 要求 ≥1.27）。`go.mod` 写 `go 1.27`。
- **MyGo 版本锁定**：`github.com/egoist/mygo v0.11.1`，不得浮动升级。
- **禁止 cgo**：`CGO_ENABLED=0`，不得 `import "C"`。
- **前端不新增运行时依赖**：不引入 `mygo-runtime`、不引入 Bun；前端仍是 Vue 3 + vue-router，零运行时 npm 依赖。
- **前端构建只走** `node scripts/build-local.ts`（沙箱里 `vite build` 会因 spawn EPERM 失败），产物 `dist/`。
- **不监听任何端口**，不新增 HTTP 服务。
- **数据格式不得变**：`data/relics.json` / `data/versions.json` / `data/names.json` 的字段与取值必须与现有文件等价（黄金测试把关）。
- **中文名铁律**：只用既有中文名，查不到留 `null`；不推导、不拼接、不用国服译名。
- **交互契约逐条保留**（`references/04-架构与交互契约.md`）：界面只显示中文；`Lith/Meso/Neo/Axi` 四词不出现；单击复制、Ctrl/Cmd+单击复制英文、Alt+单击执行 chip 原动作；新控件不得带 `data-copy`；`noRowClick`；抽屉栈与中英对照表；CSV 列；`COLLAPSED_LIMIT=18`；稀有度铜/银/金；空列表提示块类名是 `.empty-block`。
- **所有用户数据写入必须原子**：临时文件 → `Sync()` → `os.Rename`。
- **版本号唯一来源**：仓库根 `version.json` 的 `version` 字段。
- **沙箱限制**：无法目视 GUI（headless 浏览器被拦）；GUI 正确性靠 `--selftest` + 用户人工验收。
- **每个任务结束必须跑**：`go vet ./...`、`go test ./...`、`node node_modules/vue-tsc/bin/vue-tsc.js --noEmit -p tsconfig.app.json`（改了前端时）。

## 审查重点

以下五类输入/故障是规格隐含、但自然写出的测试很容易漏掉的，按最可能出问题排序。每条都已绑定到拥有该代码的任务的测试步骤。

1. **`owns.json` 被外部改坏（半截写入、断电、手改）** → 应用必须照常启动，数据退化到 `.bak`，最坏情况以空库启动并把坏文件改名留档，**绝不覆盖成空库**。
2. **用户目录不可写（只读 profile、被安全软件锁、磁盘满）** → 设置页与启动都要给出明确报错并进入只读模式，不能静默丢数据。
3. **同步中途断网，或 wiki 改版返回 HTML 而不是 Lua** → 必须报错，且**不得写坏已有数据文件**（先写临时文件，校验通过才替换）。
4. **用户目录里的数据比内嵌数据更旧** → 必须用较新的那份，不能静默用旧的（否则「同步过又变回去」）。
5. **首次启动没有 `owns.json`，以及导入 v1 导出的数组格式备份** → 都要得到正确的空库/迁移后数据，不报错。

---

## 文件结构

**新建**

| 路径 | 职责 |
|---|---|
| `go.mod` / `go.sum` | 模块 `warframe-relicdb`，唯一依赖 `github.com/egoist/mygo` |
| `version.json` | 发版号唯一来源（从 `desktop/version.json` 移来） |
| `main.go` | 进程入口：设置应用名、绑定 `API`、注册前端 FS、菜单、窗口、`--selftest`/`--version` 分发 |
| `internal/dataset/dataset.go` | 数据类型（镜像 `shared/types.ts`）、内嵌/覆盖加载、状态统计 |
| `internal/dataset/versions.go` | `versions.json` 的类型与加载 |
| `internal/owns/store.go` | 已拥有存储：原子写、`.bak`、损坏自愈、导入导出 |
| `internal/pipeline/lua.go` | Lua 表字面量解析 |
| `internal/pipeline/wiki.go` | `action=raw` 抓取（UA、超时、HTML 误判） |
| `internal/pipeline/relics.go` | 遗物掉落线 |
| `internal/pipeline/versions.go` | 版本索引线 |
| `internal/pipeline/names.go` | 中文名线（只读 fixtures） |
| `internal/app/api.go` | `API` 类型与全部绑定方法 |
| `internal/selftest/selftest.go` | `--selftest` 的检查项 |
| `src/core/bridge.ts` | 前端 IPC 薄封装 + 无桥降级 |
| `src/features/settings/SettingsFeature.vue` | 设置页 |
| `scripts/build-app.mjs` | 构建总入口：读版本号 → 编译 Go → 产出 `release/` |
| `scripts/app-check.ts` | 跑 `release/` 里最新 exe 的 `--selftest` |

**重写**

| 路径 | 变化 |
|---|---|
| `src/features/relics/api.ts` | 4 个函数签名不变，内部改走 IPC |
| `src/core/owns.ts` | 414 行 → 约 150 行；对外导出名全部保持 |
| `scripts/smoke-test.ts` | 删掉服务端相关两组，改为读 Go 数据 |

**删除（第 12 个任务）**

`desktop/`（8 个 `.cs`、`build-desktop.ps1`、`tools/`、`download.cjs`、`vendors/`）、`server/`、`scripts/{sync-relics,build-names,build-versions,dev,desktop-check}.ts`、`scripts/lib/lua-parse.ts`

**不动**

`src/features/relics/` 下除 `api.ts` 外的全部文件、`src/components/`、`shared/types.ts`、`shared/constants.ts`、`src/style.css`（除设置页新增样式）、`data/`、`archive/`、`scripts/{locale-check,render-check,release,build-local}.ts`

---

### Task 1: Go 模块骨架与版本号

**文件：**
- 新建：`go.mod`、`version.json`、`scripts/build-app.mjs`
- 修改：`scripts/release.ts`（读版本号的路径改成仓库根）、`.gitignore`（补 `release/`）
- 测试：`version_test.go`

`.gitignore` 里 `.tools/` 与 `build/` 已在前置步骤加好；本任务只补一行 `release/`（构建产物目录）。

**接口：**
- 产出：`main.appVersion`（`string`，`-ldflags "-X main.appVersion=..."` 注入，默认 `"0.0.0-dev"`）；`scripts/build-app.mjs` 读 `version.json` 的 `version` 字段作为该值。

- [ ] **步骤 1：把发版号挪到根目录**

`git mv desktop/version.json version.json`，内容保持 `{"version":"1.2.5","note":"..."}`。
同时在 `.gitignore` 末尾追加一行 `release/`（`scripts/build-app.mjs` 的产物目录）。

顺手把 `scripts/release.ts` 里读版本号的路径从 `desktop/version.json` 改成仓库根 `version.json`。

- [ ] **步骤 2：写失败的测试 `version_test.go`**

```go
package main

import "testing"

func TestAppVersionFallsBack(t *testing.T) {
	if appVersion == "" {
		t.Fatal("appVersion 不能为空，默认应为 0.0.0-dev")
	}
}
```

- [ ] **步骤 3：跑测试确认失败**

运行：`. .\scripts\go-env.ps1; go test .` — 预期 `undefined: appVersion`（目录里只有测试文件，`appVersion` 还不存在）。

- [ ] **步骤 4：建 `go.mod` 与最小 `main.go`**

```go
package main

// appVersion 由 scripts/build-app.mjs 用 -ldflags "-X main.appVersion=..." 注入。
var appVersion = "0.0.0-dev"

func main() { /* Task 2 填 */ }
```

`go mod init warframe-relicdb`，然后 `go get github.com/egoist/mygo@v0.11.1` 并 `go mod tidy`。

- [ ] **步骤 5：写 `scripts/build-app.mjs`**

职责（签名即约定）：

```js
// 用法：node scripts/build-app.mjs [--skip-web] [--out release]
// 1. 读 version.json → version
// 2. 除非 --skip-web，先跑 node scripts/build-local.ts
// 3. 设置 GOROOT/GOPATH/GOMODCACHE/GOCACHE/CGO_ENABLED=0/GOFLAGS=-modcacherw
//    （与 scripts/go-env.ps1 保持一致；工具链在 .tools/go）
// 4. go build -trimpath -tags mygo_noinspector \
//      -ldflags "-s -w -X main.appVersion=<version>" \
//      -o <out>/WarframeRelicDB-v<version>.exe .
// 5. 打印产物路径与字节数
```

子进程一律 `stdio: 'inherit'`（沙箱里带管道会 EPERM）。

- [ ] **步骤 6：跑测试确认通过**

运行：`. .\scripts\go-env.ps1; go test .` — 预期 `ok warframe-relicdb`。

- [ ] **步骤 7：提交**

```bash
git add go.mod go.sum version.json main.go version_test.go scripts/build-app.mjs .gitignore desktop/build-desktop.ps1 scripts/release.ts
git commit -m "build(go): 建立 Go 模块骨架，发版号移到仓库根"
```

---

### Task 2: MyGo 窗口与内嵌前端

**文件：**
- 修改：`main.go`、`.gitignore`
- 新建：`internal/selftest/selftest.go`、`scripts/app-check.ts`
- 测试：`internal/selftest/selftest_test.go`

**接口：**
- 产出：`selftest.Run(opts selftest.Options) int`（返回失败数，0 表示全过）；`selftest.Checker` 的 `Check(name string, ok bool, detail string)`。
- 产出：exe 支持 `--version`（打印 `appVersion`）与 `--selftest`（不建窗口，打印逐项结果与末行 `RESULT OK pass=N fail=0`）。

- [ ] **步骤 1：写失败的测试 `internal/selftest/selftest_test.go`**

```go
package selftest

import (
	"strings"
	"testing"
)

func TestCheckerCountsFailures(t *testing.T) {
	c := &Checker{}
	c.Check("ok", true, "")
	c.Check("bad", false, "boom")
	if c.Pass != 1 || c.Fail != 1 {
		t.Fatalf("pass=%d fail=%d", c.Pass, c.Fail)
	}
	var sb strings.Builder
	c.Report(&sb)
	if !strings.Contains(sb.String(), "RESULT FAIL pass=1 fail=1") {
		t.Fatalf("report = %q", sb.String())
	}
}
```

- [ ] **步骤 2：跑测试确认失败**

运行：`. .\scripts\go-env.ps1; go test ./internal/selftest -v` — 预期 `undefined: Checker`。

- [ ] **步骤 3：实现 `Checker`**

```go
type Checker struct{ Pass, Fail int }
func (c *Checker) Check(name string, ok bool, detail string)
func (c *Checker) Report(w io.Writer)
type Options struct{ TempDir string; SkipGUI bool }
func Run(opts Options) int
```

`Check` 成功打印 `PASS  <name>`（`detail` 非空时追加 ` — <detail>`），失败打印 `FAIL  <name> — <detail>` 并 `Fail++`。`Report` 末行 `RESULT OK pass=N fail=0` 或 `RESULT FAIL pass=N fail=M`。

- [ ] **步骤 4：跑测试确认通过**

运行：`. .\scripts\go-env.ps1; go test ./internal/selftest -v` — 预期 PASS。

- [ ] **步骤 5：`main.go` 接入 MyGo**

```go
//go:embed all:dist
var distFS embed.FS

var (
	showVersion = flag.Bool("version", false, "打印版本号后退出")
	runSelftest = flag.Bool("selftest", false, "跑自检，不开窗口")
	devURL      = flag.String("dev-url", "", "开发用：让窗口加载这个 URL（如 http://localhost:5173），并跳过硬编码前端")
)

func main() {
	flag.Parse()
	if *showVersion {
		fmt.Println(appVersion)
		return
	}
	if *runSelftest {
		os.Exit(selftest.Run(selftest.Options{TempDir: os.TempDir()}))
	}

	mygo.App.SetName("WarframeRelicDB")

	if *devURL == "" {
		sub, err := fs.Sub(distFS, "dist")
		if err != nil {
			log.Fatalf("内嵌前端缺失：%v", err)
		}
		mygo.SetFrontend(sub)
	}
	// Task 4 填：mygo.Bind(app.NewAPI(...))

	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "文件", Submenu: []*mygo.MenuItem{{Role: mygo.RoleClose}}},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleViewMenu}, // 自带重新加载与缩放，生产环境唯一的刷新入口
			{Role: mygo.RoleWindowMenu},
		}))
		url := "/"
		if *devURL != "" {
			url = *devURL
		}
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Warframe 资料站", Width: 1280, Height: 860,
			MinWidth: 960, MinHeight: 600,
			BackgroundColor: "light-dark(#f7f7f8, #131722)",
			URL:             url,
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

`--dev-url` 是前端的热更新通道：先 `npx vite`（或 `node node_modules/vite/bin/vite.js`），再 `go run . --dev-url=http://localhost:5173`，此时页面由 Vite 提供、**IPC 仍然走真实 Go 后端**，改 Vue 文件即时生效。构建产物永远不带这个参数。

- [ ] **步骤 6：`dist/` 缺失时的构建守卫**

`//go:embed all:dist` 在 `dist/` 不存在时编译失败。在 `scripts/build-app.mjs` 的启动处加检查：`dist/index.html` 不存在且未传 `--skip-web` 时先跑前端构建；仍不存在则报错退出并提示「先跑 node scripts/build-local.ts」。同时确认 `.gitignore` 里 `dist/` 仍被忽略。

- [ ] **步骤 7：写 `scripts/app-check.ts`**

扫 `release/` 里 `/^WarframeRelicDB(-v[\d.]+)?\.exe$/i`，按 `mtime` 取最新，`spawnSync(exe, ['--selftest'], { stdio: 'inherit', cwd: RELEASE_DIR })`，把退出码透传。

- [ ] **步骤 8：构建并跑自检**

运行：`node scripts/build-app.mjs` — 预期打印 `release/WarframeRelicDB-v1.2.5.exe` 与字节数。
运行：`node scripts/app-check.ts` — 预期末行 `RESULT OK`（此时检查项还是空的，只需不崩）。

- [ ] **步骤 9：提交**

```bash
git add main.go internal/selftest scripts/app-check.ts scripts/build-app.mjs .gitignore
git commit -m "feat(go): MyGo 窗口伺服内嵌前端，加入 --selftest 骨架"
```

---

### Task 3: dataset 包（加载与覆盖规则）

**文件：**
- 新建：`internal/dataset/dataset.go`、`internal/dataset/versions.go`
- 测试：`internal/dataset/dataset_test.go`、`internal/dataset/versions_test.go`

**接口：**
- 产出：`dataset.NewStore(embedded fs.FS, userDataDir string) (*Store, error)`、`(*Store) Dataset() *Dataset`、`(*Store) Status() Status`、`(*Store) Reload() error`、`(*Store) Revision() int`（每次 `Reload` 成功 +1，供同步后校验）、`(*Store) Versions() (*Versions, error)`。
- 产出类型：`Dataset{Meta, Stats, Facets, Relics []Relic, Items []PrimeItem}`、`Status{Source string, Path string, Relics, Items, Vaulted, Obtainable int, GeneratedAt string}`、`Versions{Meta, Items map[string]VersionEntry}`。
- `Source` 取值 `"embedded"` 或 `"user"`。
- **`embedded` 这个 `fs.FS` 的根是 `data/` 目录**（所以 `NewStore` 里读的是 `relics.json`、`versions.json`，不是 `data/relics.json`）。`main.go` 侧用 `fs.Sub(embedFS, "data")` 得到它，测试侧用 `os.DirFS("../../data")`。
- **`Status` 的四个计数映射到真实 `stats` 字段**（`stats` 不是平铺的 `relics/items`，别猜）：`Relics <- stats.totalRelics`（800）、`Items <- stats.totalItems`（176）、`Vaulted <- stats.vaultedRelics`（**759**）、`Obtainable <- stats.obtainableItems`（51）；`GeneratedAt <- stats.generatedAt`。

- [ ] **步骤 1：写失败的测试 `dataset_test.go`**

用真实数据（`os.DirFS("../../data")`），断言：

```go
func TestLoadRealData(t *testing.T)     // Stats.Relics==800, Stats.Items==176, len(Relics)==800, len(Items)==176
func TestVaultedCount(t *testing.T)     // 遍历 Relics 数 vaulted==true 的个数 == 759（在库的是 vaulted==false，41 个）；且 Stats.Vaulted==759
func TestCNCoverage(t *testing.T)       // 有 itemCN 的物品数 == 116；NameCN 以 "Vanguard " 开头的遗物数 == 4
func TestUserOverrideNewerWins(t *testing.T) // 用户目录数据 generatedAt 更新 → Source=="user"
func TestStaleUserOverrideIgnored(t *testing.T) // 用户目录数据更旧 → Source=="embedded"
func TestCorruptUserOverrideIgnored(t *testing.T) // 用户目录是坏 JSON → Source=="embedded"，不报错
```

后三条用 `t.TempDir()` 造用户目录，把真实 `relics.json` 反序列化后改时间戳再写回。

- [ ] **步骤 2：跑测试确认失败**

运行：`. .\scripts\go-env.ps1; go test ./internal/dataset -v` — 预期 `undefined: NewStore`。

- [ ] **步骤 3：实现类型与 `NewStore`**

字段**严格镜像** `shared/types.ts` 的接口（`Relic`、`RelicDrop`、`RelicDropBrief`、`RelicLocation`、`PrimeItem`、`ItemPart`、`FacetEntry`、`RelicMeta`、`RelicStats`、`RelicFacets`），逐字段加 json tag，tag 名与 TS 字段名逐字一致。类型定义直接抄 TS 文件，不猜。

时间戳比较要小心：`meta.generatedAt` 与 `stats.generatedAt` 都是完整 ISO（实测都是 `"2026-12-03T03:14:21.018Z"`），但 `meta.nameSource.generatedAt` 是**只有日期**的 `"2026-11-29"`，别抓错字段。实现 `dataset.stampOf(d *Dataset) time.Time`：优先 `stats.generatedAt`，为空再退 `meta.generatedAt`；用一组布局（`time.RFC3339`、`"2006-01-02T15:04:05.000Z"`、`"2006-01-02"`）逐个试解析，都失败返回零值。

覆盖规则（审查重点 4）：用户目录 `<userData>/data/relics.json` 存在 → 先试解析；解析失败、或时间戳为零、或早于内嵌版本 → 用内嵌并记日志；时间戳相等或更新 → 用用户文件。**任何情况下 `NewStore` 都不因为用户文件坏而返回错误。**

- [ ] **步骤 4：跑测试确认通过**

运行：`. .\scripts\go-env.ps1; go test ./internal/dataset -v` — 预期全部 PASS。

- [ ] **步骤 5：写 `versions_test.go` 并实现 `versions.go`**

同样镜像 `shared/types.ts` 的 `VersionsFile` / `ItemVersionEntry`。断言 `len(v.Items) == 162`（`meta.matched` 是 162、`meta.total` 是 176、`meta.unmatched` 14 条，**不要断言 176**），且 `v.Items["Ash Prime"].Version == "16.11"`。`Versions()` 只读内嵌 `versions.json`（用户目录不覆盖它，YAGNI）。

- [ ] **步骤 6：跑测试确认通过并提交**

```bash
git add internal/dataset
git commit -m "feat(go): dataset 包，内嵌数据加载与用户目录覆盖规则"
```

---

### Task 4: IPC 只读接口与前端打通

**文件：**
- 新建：`internal/app/api.go`、`src/core/bridge.ts`
- 修改：`main.go`、`src/features/relics/api.ts`、`src/core/http.ts`（删除）、`src/features/relics/RelicsFeature.vue`
- 测试：`internal/app/api_test.go`

**接口：**
- 产出：`app.NewAPI(ds *dataset.Store) *API`（**注意：本任务还没有 `owns`，`owns.Store` 在 Task 5 才出现，Task 6 再把签名扩成 `NewAPI(ds, ow)`**）；`API` 的绑定方法 `Dataset() (*dataset.Dataset, error)`、`Status() (dataset.Status, error)`、`Versions() (*dataset.Versions, error)`。
- 产出（前端）：`bridge.call<T>(method: string, ...args)`、`bridge.on<T>(event, fn)`、`bridge.hasBridge`、`bridge.isCallError(e)`。
- 约定：**IPC 方法名用 Go 侧原样名字**，如 `call("API.Dataset")`。不走 `mygo generate`，不引入 `mygo-runtime`。

- [ ] **步骤 1：写失败的测试 `internal/app/api_test.go`**

```go
func TestDatasetReturnsSameAsStore(t *testing.T) // API.Dataset() 与 ds.Dataset() 指针相同或数据等值
func TestStatusReportsEmbedded(t *testing.T)    // Status().Source == "embedded"，Relics==800
func TestVersionsNonEmpty(t *testing.T)         // len == 162（不是 176；versions.json 只覆盖 matched 的 162 件）
```

- [ ] **步骤 2：跑测试确认失败**

运行：`. .\scripts\go-env.ps1; go test ./internal/app -v` — 预期 `undefined: NewAPI`。

- [ ] **步骤 3：实现 `internal/app/api.go`**

只做转发，不加逻辑。`Dataset()` 直接返回缓存指针。

**绑定名已离线核实，不需要开发者工具**：`mygo` 的 `bind()`（`.tools/gopath/pkg/mod/github.com/egoist/mygo@v0.11.1/ipc.go:139-171`）取 `reflect` 类型名（`*API` → 去指针得 `API`）作为服务名，方法名 `m.Name` 原样拼接，所以确有 `API.Dataset` / `API.Status` / `API.Versions`。JS 侧调用形如 `window.mygo.call("API.Dataset")`，返回 Promise，失败以 `Error`（含 `.name`/`.message`）reject（同文件 100-110 行注释、`internal/e2e/e2e_test.go:98-101` 有 `mygo.call('Greeter.Divide', 1, 0)` 的 catch 用法）。名字只在 `bridge.ts` 一处落地，万一不符只改一行。

- [ ] **步骤 4：跑测试确认通过**

- [ ] **步骤 5：写 `src/core/bridge.ts`**

```ts
/**
 * 前端与 Go 之间的唯一通道。
 * 应用内：window.mygo.call / window.mygo.on（方法名就是 Go 侧方法名，如 "API.Dataset"）
 * 应用外（纯浏览器打开）：hasBridge=false，api.ts 直接报错，不再假装能跑。
 */
export const hasBridge: boolean
export function call<T>(method: string, ...args: unknown[]): Promise<T>
export function on<T>(event: string, fn: (value: T) => void): () => void
export function isCallError(err: unknown): boolean
```

`hasBridge` 判定：`typeof window !== 'undefined' && typeof (window as any).mygo?.call === 'function'`。`call` 在无桥时 reject 一个 `new Error('不在应用内运行：请用 go run . --dev-url=... 或直接运行 exe')`。`on` 在无桥时返回空函数。

- [ ] **步骤 6：重写 `src/features/relics/api.ts`**

**4 个导出函数的签名一字不改**：`fetchDataset()`、`fetchStatus()`、`syncData()`、`fetchVersions()`。内部一律 `return call<T>('API.Xxx')`，**不做浏览器降级**——`data/` 不在前端构建产物里，假装能 fetch 只会制造难查的 404。没有桥时就由 `call` 抛出带指引的错误，界面显示错误态。

`syncData()` 照写 `call('API.Sync')`——`API.Sync` 到 Task 8/Task 11 才存在，在此之前点「重新同步数据」会得到一个"方法不存在"的 reject，由现有错误态显示出来。这是可接受的中间态，不要为此临时删掉这个函数。

前端开发循环靠 `go run . --dev-url=http://localhost:5173`（Task 2 步骤 5），此时页面由 Vite 提供、桥梁照常存在。

- [ ] **步骤 7：删掉 `src/core/http.ts`**

先 `grep` 确认只剩 `api.ts` 引用它；若有遗漏，把调用点改成 `bridge.call`。

**`src/features/relics/RelicsFeature.vue` 只在类型检查真的报错时才改**（比如它引用了被删掉的导出）。没报错就别动它，也不要为了"看起来一致"去改。

- [ ] **步骤 7b：补上 `internal/selftest` 的测试缺口**

`internal/selftest/selftest_test.go` 现在只断言计数与 `RESULT FAIL` 行；`Check` 的三行输出（`PASS  name`、`PASS  name — detail`、`FAIL  name — detail`）与 `Report` 的 OK 分支都没有断言，且 `Check` 硬写 `os.Stdout`。用 `os.Pipe` 临时替换 `os.Stdout` 捕获输出后断言这四种形态（含 `detail` 为空与非空两种），不要给 `Checker` 加字段。

- [ ] **步骤 8：前端类型检查**

运行：`node node_modules/vue-tsc/bin/vue-tsc.js --noEmit -p tsconfig.app.json` — 预期 exit 0。

- [ ] **步骤 9：构建并自检**

`node scripts/build-app.mjs`，然后 `node scripts/app-check.ts`。此时把 `API.Dataset/Status/Versions` 三条检查加进 `internal/selftest`（数值 800/176、Source=="embedded"）。注意 `--selftest` 分支在 `mygo.Bind` 之前就 return 了，所以自检里直接构造 `app.NewAPI(ds)` 调方法，不要依赖 `mygo.Bind`。

- [ ] **步骤 10：提交并报告，不要请用户验收**

窗口与四视图的目视验收是**控制方**在 M1 检查点统一安排的（沙箱里跑不了 GUI，实现者也截不了图）。实现者做完就提交 + 写报告，把「需要人工验收的点」列在报告里。

- [ ] **步骤 11：提交**

```bash
git add internal/app internal/selftest main.go src/core/bridge.ts src/features/relics/api.ts src/core/http.ts
git commit -m "feat(go): 只读数据经 IPC 打通，前端去掉 HTTP 客户端"
```

（`src/features/relics/RelicsFeature.vue` 只在真需要改时才加进这条 `git add`。）

---

### Task 5: owns 存储（原子写与自愈）

**文件：**
- 新建：`internal/owns/store.go`
- 测试：`internal/owns/store_test.go`

**接口：**
- 产出：`owns.Open(dir string) (*Store, error)`；`(*Store) Snapshot() Snapshot`、`(*Store) Set(item, part string, count int) (bool, error)`、`(*Store) Clear() error`、`(*Store) Export(w io.Writer) error`、`(*Store) Import(r io.Reader, mode string) (ImportResult, error)`、`(*Store) Path() string`。
- 类型：`Snapshot{Engine string; Path string; Counts map[string]int}`、`ImportResult{Added, Overwritten, Skipped int}`、`Entry{Key string; Count int; At time.Time}`。
- 键格式：`item|part`（与前端 `partKey` 一致）。`count <= 0` 视为删除。`mode` 取值 `"merge"` / `"replace"`。
- **补充裁定（T5 派发前）**：
  - `Snapshot.Engine` 固定返回 `"file"`。存储已从浏览器数据库改成 Go 写的文件，设置页/T6 的文案要相应说「本地文件」而不是「IndexedDB」。
  - `Export` 必须写出与前端 `exportOwns()` 完全兼容的形状：`{"app":"warframe-relicdb","kind":"owns","version":1,"exportedAt":"<RFC3339>","entries":[{"key","count","at"}]}`，**`entries` 按 `key` 升序**（保证相同数据导出字节稳定，测试可直接比字符串）。
  - `Store` 内部用 `sync.RWMutex` 保护 `Counts`；`Snapshot()` 返回**副本**（不能被调用方改到内部状态）。
  - `Import` 的 `mode` 只接受 `"merge"` / `"replace"`，其他值返回错误（中文，含该值）。
  - `.bak` 只在**内容确实变化**时覆盖，否则每次 Set 都会把 `.bak` 刷成同一份陈旧主文件。

- [ ] **步骤 1：写失败的测试 `store_test.go`**

```go
func TestOpenMissingFileStartsEmpty(t *testing.T) // 空目录 → Open 成功、空库、不创建文件（审查重点 5）
func TestRoundTrip(t *testing.T)          // Set("Ash Prime","Blueprint",2) → 重新 Open → Counts 里是 2
func TestNoTempLeftBehind(t *testing.T)   // Set 之后目录里没有 *.tmp
func TestRecoversFromBackup(t *testing.T) // 两次 Set 生成 .bak；把主文件写坏 → Open 后数据来自 .bak
func TestCorruptWithoutBackup(t *testing.T) // 只有坏主文件 → Open 成功、空库、生成 owns.json.corrupt-* 文件
func TestDeleteWhenZero(t *testing.T)     // Set 到 0 → 键消失
func TestImportV1Array(t *testing.T)      // {"app":"warframe-relicdb","kind":"owns","version":1,"entries":[{key,count,at}]}
func TestImportV2Object(t *testing.T)     // entries 是对象
func TestImportMergeKeepsLarger(t *testing.T) // merge 模式：已有 2，导入 1 → 仍是 2；导入 3 → 变 3
func TestImportReplaceClearsFirst(t *testing.T)
func TestUnwritableDirReportsPath(t *testing.T) // 让 "<dir>/owns.json" 是个目录 → Open 或 Set 返回的错误里含该路径
```

- [ ] **步骤 2：跑测试确认失败**

运行：`. .\scripts\go-env.ps1; go test ./internal/owns -v` — 预期 `undefined: Open`。

- [ ] **步骤 3：实现原子写**

```go
func writeAtomic(path string, data []byte) error
```

步骤：`os.CreateTemp(dir, "owns-*.tmp")` → `Write` → `Sync` → `Close` → `os.Rename(tmp, path)`；任何一步失败都 `os.Remove(tmp)`。

- [ ] **步骤 4：实现 `Open` 与自愈**

`Open` 读主文件；解析失败 → 读 `<path>.bak`；再失败 → 把主文件 `os.Rename` 成 `owns.json.corrupt-<unix>`，以空库启动并 `log.Printf`。**绝不因为坏文件返回错误**（审查重点 1）。

- [ ] **步骤 5：实现 `Set`/`Clear`/`Export`/`Import`**

`Set` 改内存后调 `writeAtomic`；首次覆盖前若目标存在，先复制成 `.bak`（仅当内容确实变化）。`Import` 双格式识别：`entries` 是数组 → 逐项取 `key/count`；是对象 → 直接遍历（审查重点 5）。

- [ ] **步骤 6：跑测试确认通过**

- [ ] **步骤 7：提交**

```bash
git add internal/owns
git commit -m "feat(go): 已拥有存储，原子写与损坏自愈"
```

---

### Task 6: owns 的 IPC 与前端持久化改造

**文件：**
- 修改：`internal/app/api.go`、`internal/selftest/selftest.go`、`main.go`、`src/core/owns.ts`、`src/features/relics/components/OwnPanel.vue`、`src/features/relics/store.ts`、`src/features/relics/RelicsFeature.vue`（**仅当类型检查报错时**）
- 测试：`internal/app/api_owns_test.go`

**接口：**
- **构造签名要扩（R1 的第二步）**：`app.NewAPI(ds *dataset.Store, ow *owns.Store) *API`，`main.go` 里 `owns.Open(userDataDir)` 后一并传入。
- **`ow` 允许为 nil（审查重点 2 的落法）**：`owns.Open` 在「路径不可用」（`owns.json` 被目录占住、无读权限等）时**会返回 error**（内容损坏则永不报错，已在 Task 5 覆盖）。`main.go` 遇到该错误时：`log.Printf` 中文日志说明原因与路径、然后 **`ow = nil` 继续启动**，绝不让应用起不来。`NewAPI` 拿到 nil 时，owns 的五个方法一律返回 `errors.New("已拥有功能不可用：用户目录不可写，数据不会保存。路径见设置页。")`，前端把这条错误显示在「已拥有」面板上。这样用户得到的是**只读模式 + 明确原因**，不是闪退。
- 产出：`API.Owns() owns.Snapshot`、`API.SetOwn(item, part string, count int) error`、`API.ClearOwns() error`、`API.ExportOwns(ctx context.Context) (string, error)`、`API.ImportOwns(ctx context.Context, mode string) (owns.ImportResult, error)`。
- 产出：事件 `owns:changed`（`mygo.NewEvent[owns.Snapshot]("owns:changed")`），`SetOwn`/`ClearOwns`/`ImportOwns` 成功后 `Broadcast`。
- 前端 `src/core/owns.ts` 的导出名**全部保持**：`PART_NEED`、`partKey`、`ownCounts`、`ownEngine`、`initOwns`、`flush`、`ownCount`、`setOwn`、`bumpOwn`、`partFilled`、`itemOwned`、`itemComplete`、`ownedEntryCount`、`ownedItemCount`、`exportOwns`、`importOwns`、`clearOwns`、`OwnEntry`、`OwnProgress`、`OwnsBackup`、`ImportResult`。
- **允许改的两个签名（并同步改调用点）**：
  - `ownEngine` 的类型从 `'indexedDB' | 'localStorage' | 'memory'` 收窄为 **`'file' | 'unavailable'`**。**不保留任何内存兜底**：无桥（不在桌面版里跑）或 `owns.Open` 失败时一律是 `'unavailable'`，前端必须显示原因并禁用控件 —— 一个只在内存里记的「已拥有」会在重启后静默清空，正是本次要根治的问题。
  - `exportOwns(): Promise<void>`（Go 侧弹原生保存对话框并写文件，前端只负责提示成功/失败）、`importOwns(mode: 'merge' | 'replace'): Promise<ImportResult>`（不再接收原始 JSON 字符串，`<input type="file">` 整个删掉）、`clearOwns(): Promise<void>`。
  - 调用点只有 `OwnPanel.vue`；改完 `grep -rn "importOwns(\|exportOwns(" src` 确认没有第二个形态。

- [ ] **步骤 1：写失败的测试 `internal/app/api_owns_test.go`**

```go
func TestSetOwnThenOwns(t *testing.T)     // SetOwn 后 Owns().Counts["Ash Prime|Blueprint"]==2
func TestSetOwnRejectsNegative(t *testing.T) // count<0 → 归一为 0（删除），不报错
func TestOwnsEngineIsFile(t *testing.T)  // Snapshot().Engine == "file"
```

- [ ] **步骤 2：跑测试确认失败**

- [ ] **步骤 3：实现 API 的 owns 方法并广播事件**

方法都加 `sync.Mutex` 保护（绑定方法运行在主线程，但 selftest 从别的 goroutine 调）。

`ExportOwns`/`ImportOwns` 取 `ctx context.Context` 首参由 MyGo 注入（`examples/todo/store.go` 就是这么写的）。**写完后立刻验证一次注入是否生效**：在方法首行 `log.Printf("ctx=%v", ctx != nil)`，从页面点一次「导出备份」。若 ctx 为 nil 或未注入，改成 `API.ExportOwns() (string, error)` 走默认路径 `Documents`（用 `mygo.Dialog` 的 `DefaultPath`），不要在这上面赌。

- [ ] **步骤 4：跑测试确认通过**

- [ ] **步骤 5：重写 `src/core/owns.ts`**

对外 API 不变，内部改为：`initOwns()` → `call<Snapshot>('API.Owns')` 填 `ownCounts`，并 `on('owns:changed', ...)` 更新；`setOwn(item, part, count)` 先乐观更新本地 `Map`（`new Map()` 换引用保响应式），再 `call('API.SetOwn', item, part, count)`，失败则回滚并把错误写进 `ownsError`；`ownEngine` 固定 `'file'`，无桥或 `owns.Open` 失败时为 `'unavailable'`（没有内存兜底）。`flush()` 保留为空实现（兼容旧调用点）。删掉 IndexedDB/localStorage 全部代码。

- [ ] **步骤 6：改 `OwnPanel.vue`**

存储引擎文案改为「本地文件（Go 后端）」；显示 `API.Owns().Path` 作为路径；导出/导入改为 `exportOwns()`/`importOwns(mode)`（走原生对话框），去掉自建的 `<input type="file">`。

- [ ] **步骤 7：`internal/selftest` 增加重启持久化检查**

用临时目录建 store → `Set` → 关闭 → 重新 `Open` → 断言计数仍在；再断言 `.bak` 恢复路径可用。**这是审查重点 1 与 5 的测试。**

- [ ] **步骤 8：前端类型检查 + 构建 + 自检**

```bash
node node_modules/vue-tsc/bin/vue-tsc.js --noEmit -p tsconfig.app.json
node scripts/build-app.mjs
node scripts/app-check.ts
```

预期 exit 0 / `RESULT OK`。

- [ ] **步骤 9：提交并报告，不要请用户验收**

数据持久化的目视验收（标记几个部件 → 关掉 exe → 重开确认数量还在）是**控制方在 M2 检查点**统一安排的，沙箱里跑不了 GUI。实现者把「需要人工验收的确切步骤」写进报告，自己不要请用户点按钮。

- [ ] **步骤 10：提交**

```bash
git add internal/app internal/selftest src/core/owns.ts src/features/relics/components/OwnPanel.vue
git commit -m "feat(go): 已拥有数据落到用户目录文件，前端去掉浏览器存储"
```

---

### Task 7: Lua 表解析器

**文件：**
- 新建：`internal/pipeline/lua.go`
- 测试：`internal/pipeline/lua_test.go`

**接口：**
- 产出：`pipeline.ParseModule(src string) (map[string]any, error)` — 解析形如 `return { ["Name"] = { ... } }` 的模块，返回顶层表；值可能是 `string`、`float64`、`bool`、`[]any`、`map[string]any`。

- [ ] **步骤 1：写失败的测试 `lua_test.go`**

```go
func TestParseNestedTable(t *testing.T)     // 内联样例：字符串、数字、布尔、嵌套表、数组
func TestParseEscapedString(t *testing.T)   // "a\"b\\c" 与 \n
func TestParseRealModule(t *testing.T)      // 读 ../../data/raw/void-data.lua：len>=700，含 "Lith A1"，其 Tier=="Lith"
func TestParseRejectsHTML(t *testing.T)     // 传 "<!doctype html>..." → 返回错误（审查重点 3）
```

- [ ] **步骤 2：跑测试确认失败**

运行：`. .\scripts\go-env.ps1; go test ./internal/pipeline -v`

- [ ] **步骤 3：实现词法 + 递归下降解析**

只支持 Lua 表字面量所需子集：`{[expr] = value, name = value, value,}`、字符串（单双引号、`\` 转义）、数字、`true/false/nil`。不引第三方库。

- [ ] **步骤 4：跑测试确认通过**

- [ ] **步骤 5：提交**

```bash
git add internal/pipeline/lua.go internal/pipeline/lua_test.go
git commit -m "feat(go): Lua 表字面量解析器"
```

---

### Task 8: 遗物掉落管线与黄金测试

**文件：**
- 新建：`internal/pipeline/wiki.go`、`internal/pipeline/relics.go`
- 测试：`internal/pipeline/relics_test.go`

**接口：**
- 产出：`pipeline.Options{Offline bool; RawDir, FixturesDir, OutDir string}`。
- 产出：`pipeline.Result{Target string; Entries int; Bytes int; DurationMS int64}`。
- 产出（纯函数，不落盘）：`pipeline.BuildRelics(ctx context.Context, raw RawModules, locIndex map[string]any, names *NameIndex) (*dataset.Dataset, error)`。
  （R14：比原计划多一个 `names` 参数。没有它，中文名无处可取，实现会"编译通过但产出全英文数据"；多这个参数能强制 Task 11 的调用点显式传词库。`pipeline.LoadNames(path) (*NameIndex, error)` 由本任务提供。）
- 产出（落盘）：`pipeline.writeJSON(path string, v any) error` — 先写 `<path>.tmp` 再 `os.Rename`。
- 产出：`pipeline.FetchModule(ctx, name string) (string, error)` — `https://wiki.warframe.com/index.php?title=Module:<name>/data&action=raw`，UA `RelicDB/2.0 (+local tool)`，超时 30s，响应以 `<!doctype`/`<html` 开头视为失败。

**分工**：`BuildRelics` 只算不写（黄金测试直接用），`API.Sync`（Task 11）负责「算 → 校验 → 原子写 → `dataset.Store.Reload()`」。这样管线不关心路径，测试也不会碰到真实数据。

- [ ] **步骤 1：写黄金测试**

```go
func TestGoldenRelics(t *testing.T) {
	// 1. 读 ../../data/raw/*.lua，调 BuildRelics(ctx, raw, locIndex, names)
	// 2. 读 ../../data/relics.json
	// 3. 两边 unmarshal 成 map[string]any，删掉 meta.generatedAt / meta.generatedBy
	// 4. reflect.DeepEqual，不等则用递归 diff 打印第一处差异路径（不要只打印 "不相等"）
}
```

- [ ] **步骤 2：跑测试确认失败**

- [ ] **步骤 3：移植解析逻辑**

从 `scripts/sync-relics.ts`（988 行）与 `scripts/lib/lua-parse.ts` 逐段移植：`Module:Void/data` 的遗物表 → `Module:DropTables/data` 的掉落表 → `Module:Missions/data` 的地图/任务类型索引（产出 60 条出处）。字段映射必须与 TS 版一致；不确定时以 `data/relics.json` 现有取值为准。

- [ ] **步骤 4：让黄金测试通过**

反复对照差异修正，直到 0 差异。**这一步不许改数据文件。**

- [ ] **步骤 5：加「半途出错不写坏数据」的测试**

```go
func TestWriteIsAtomicOnFailure(t *testing.T) // 目录里预置好 relics.json；writeJSON 中途失败（如 path 指向目录）→ 原文件内容不变、无残留 .tmp
```

- [ ] **步骤 6：提交**

```bash
git add internal/pipeline/relics.go internal/pipeline/wiki.go internal/pipeline/relics_test.go
git commit -m "feat(go): 遗物掉落管线，黄金测试与现有数据零差异"
```

---

### Task 9: 版本索引管线与黄金测试

**文件：**
- 新建：`internal/pipeline/versions.go`
- 测试：`internal/pipeline/versions_test.go`

**接口：**
- 产出（纯函数）：`pipeline.BuildVersions(raw RawModules) (*dataset.Versions, error)`；六个模块名常量 `ModWarframes`、`ModPrimaries`、`ModSecondaries`、`ModMelee`、`ModArchwing`、`ModCompanions`。
- 与 Task 8 同样只算不写，落盘交给 `API.Sync`。

- [ ] **步骤 1：写黄金测试** `TestGoldenVersions`：`BuildVersions` 的输出与 `../../data/versions.json` 深度相等（忽略 `meta` 里时间字段）；断言 `len(items)==176`、`byVersion` 有 59 个键。
- [ ] **步骤 2：跑测试确认失败**
- [ ] **步骤 3：移植**（源：`scripts/build-versions.ts` 177 行）
- [ ] **步骤 4：让黄金测试通过**
- [ ] **步骤 5：提交** `git commit -m "feat(go): 版本索引管线与黄金测试"`

---

### Task 10: 中文名管线与黄金测试

**文件：**
- 新建：`internal/pipeline/names.go`
- 测试：`internal/pipeline/names_test.go`

**接口：**
- 产出（纯函数）：`pipeline.BuildNames(fixtures fs.FS, dictcyPath string) (*dataset.Names, error)` — 只读 `data/fixtures/{userdict,redirects}.json` 与 `archive/dictcy.json`，**不联网、不接受 URL**（灰机 Cloudflare 403，只能人工快照）。

- [ ] **步骤 1：写黄金测试** `TestGoldenNames`：与 `../../data/names.json` 深度相等；断言 `userDictEntries==116`、`itemsFromDictCY==976`。
- [ ] **步骤 2：跑测试确认失败**
- [ ] **步骤 3：移植**（源：`scripts/build-names.ts` 257 行，含中文名铁律与 `usableCN` 判定）
- [ ] **步骤 4：让黄金测试通过**
- [ ] **步骤 5：提交** `git commit -m "feat(go): 中文名管线与黄金测试"`

---

### Task 11: 设置页与同步

**文件：**
- 新建：`src/features/settings/SettingsFeature.vue`
- 修改：`src/core/features.ts`、`internal/app/api.go`、`internal/selftest/selftest.go`、`src/style.css`、`src/features/relics/components/ToolbarBar.vue`
- 测试：`internal/app/api_sync_test.go`

**接口：**
- 产出：`API.Sync(ctx context.Context, target string) (pipeline.Result, error)`，`target` 取值 `"relics"` / `"versions"`；成功后写 `<userData>/data/{relics,versions}.json` 并调 `dataset.Store.Reload()`。
- 产出：`API.ImportNames(ctx context.Context) (pipeline.Result, error)` — 原生打开对话框选 `names.json`，写入 `<userData>/data/names.json`；**不自动联网抓灰机**。
- 产出：`API.Info() AppInfo{Version, GoVersion, DataPath, OwnsPath, RelicCount, ItemCount, GeneratedAt, WebViewVersion}`。
- 产出：事件 `sync:progress`（`mygo.NewEvent[pipeline.Progress]("sync:progress")`，`Progress{Target string; Stage string; Done, Total int}`）。
- **必须同时对齐 `shared/types.ts`**：`DatasetStatusResponse` 现在还是旧 HTTP 形状（`{ok, exists, path, bytes, mtime, ageSec, stats}`），而 Go 的 `dataset.Status` 是 `{source, path, relics, items, vaulted, obtainable, generatedAt}`；`SyncResponse` 同理。Task 4 之后 `store.ts` 的 `status` ref 已在读 `API.Status`，只是暂时没有 UI 消费它，所以**不会报错但已经是错的**。本任务把这两个 interface 改成与 Go 结构一致，并把 `store.ts` 里的 `status` 类型跟着改。改完 `grep -rn "status.stats\|status!.stats\|\.exists\b" src` 必须无输出（说明没有残留的旧形状读取）。

- [ ] **步骤 1：写失败的测试 `api_sync_test.go`**

```go
func TestSyncOfflineWritesAndReloads(t *testing.T) // Offline 模式下 Sync("relics") 写到 temp 目录，Store.Revision 递增
func TestSyncUnknownTargetRejected(t *testing.T)   // target="nope" → error 含 "未知的同步目标"
```

- [ ] **步骤 2：跑测试确认失败**
- [ ] **步骤 3：实现 `API.Sync` / `ImportNames` / `Info`**

`Sync` 先算到内存，校验条目数大于 0 才写盘（审查重点 3）。

- [ ] **步骤 4：跑测试确认通过**

- [ ] **步骤 5：写设置页**

分区与交互（文案用中文）：
1. 数据状态：来源（内嵌/用户目录）、路径、遗物数、物品数、`generatedAt`
   **`dataset.Status.Path` 在内嵌来源时是空串**（Task 3 评审留下的唯一未决项，此处裁定）：Path 为空就显示「内嵌数据」+ 一行说明「更新数据后写入用户目录并优先生效」，不要显示空路径或 `%APPDATA%` 猜测值。
2. 更新数据：两个按钮 + 进度条（订阅 `sync:progress`）+ 结果行；失败显示原因
3. 中文名快照：说明「灰机 wiki 会拦截自动抓取，只能手动导入 UserDict 快照」+ 导入按钮
4. 已拥有数据：路径（可复制）、导出、导入、清空（`window.confirm` 二次确认）
5. 关于：版本、Go 版本、WebView2 版本

样式类前缀统一 `set-`（如 `set-card`、`set-row`、`set-btn`），追加到 `src/style.css` 末尾。

`API.Sync`/`API.ImportNames` 是否要 `ctx` 取决于 Task 6 步骤 3 的实测结论——**沿用那里的结论，不要两处不一致**。

- [ ] **步骤 6：注册功能**

`src/core/features.ts` 的 `FEATURES` 追加：

```ts
{
  id: 'settings',
  title: '设置',
  description: '数据同步、中文名快照、已拥有数据管理',
  routes: [{ name: 'settings', title: '设置', description: '数据与同步', path: '/settings', load: () => import('../features/settings/SettingsFeature.vue') }],
}
```

App 导航与路由都会自动生成（`src/App.vue` 的 `showFeatureNav` 在 `FEATURES.length > 1` 时出现）。

- [ ] **步骤 7：工具栏的「重新同步数据」改为跳设置页**

`src/features/relics/components/ToolbarBar.vue`：按钮改为 `<router-link to="/settings">同步数据</router-link>`，删掉旧的 `syncData()` 调用与 `syncOpen` 状态。同时把 `src/features/relics/api.ts` 里已经没人用的 `syncData()` 删掉（`grep` 确认无残留引用）。

- [ ] **步骤 8：selftest 增加同步检查**

离线 `Sync("relics")` 写入临时目录，断言条目数与内嵌一致、且不破坏原文件。

- [ ] **步骤 9：验证**

```bash
node node_modules/vue-tsc/bin/vue-tsc.js --noEmit -p tsconfig.app.json
node scripts/build-app.mjs && node scripts/app-check.ts
```

- [ ] **步骤 10：提交**

```bash
git add src/features/settings src/core/features.ts internal/app internal/selftest src/style.css src/features/relics/components/ToolbarBar.vue
git commit -m "feat: 设置页，数据同步与已拥有管理搬进应用内"
```

---

**控制方派发时补充的裁定（R21–R24，与上文冲突时以本节为准）：**

- **R21 中文名基线必须内嵌**：`BuildRelics` 的中文名全来自第 4 参，用户目录没有 `names.json` 时同步一次遗物就会把带中文的 `data/relics.json` 重建成全英文，并因「用户目录较新优先」立刻覆盖内嵌的好数据。因此 `main.go` 的 `//go:embed` 增加 `data/names.json`（43KB），并建立来源优先级 `<userData>/data/names.json` > 内嵌基线 > 无；都取不到时 `Sync("relics")` **报错拒绝写盘**。`AppInfo` 增加 `NamesSource string`（`"user"` / `"embedded"` / `"none"`）。
- **R22 Sync 骨架按现有 API**：直接用 `pipeline.LoadRaw` / `LoadVersionModules` / `BuildLocationIndex` / `BuildRelics` / `BuildVersions` / `LoadNames`、`dataset.Store.Reload()`（**无参数**）/ `Status()` / `Dataset()` / `Versions()`；`pipeline.Result`（`modules.go:150`）已存在，直接复用。R15 落地：把 `modules.go:171` 的 `writeJSON` 导出为 `WriteJSON` 供落盘用，`internal/app` 的 `writeFileAtomic` 留给用户导出的任意字节。写盘前守卫：遗物 ≥500 条、版本 ≥150 条，不达标报错且**不写盘**。`versions` 的 `itemNames` 必须按 `store.Dataset().Items` 的原始顺序取。
- **R23 `AppInfo` 字段**：`Version` / `GoVersion` / `DataPath` / `OwnsPath` / `RelicCount` / `ItemCount` / `GeneratedAt` / `NamesSource`；**删掉 `WebViewVersion`**（MyGo v0.11.1 没有查询 WebView2 版本的 API，已在模块根目录 grep 确认；不自己 P/Invoke）。
- **R24 进度事件**：`type Progress struct { Target, Stage string; Done, Total int }`（带 json tag），`var SyncProgress = mygo.NewEvent[Progress]("sync:progress")`。前端订阅名以实测为准，若与 `events.syncProgress` 不符，按实际写并记录。

### Task 12: 清理旧壳与文档

**文件：**
- 删除：`desktop/`、`server/`、`scripts/{sync-relics,build-names,build-versions,dev,desktop-check}.ts`、`scripts/lib/lua-parse.ts`、`scripts/lib/paths.ts` 里失效的导出
- 修改：`package.json`、`scripts/smoke-test.ts`、`scripts/locale-check.ts`、`README.md`、`references/*.md`、`CHANGELOG.md`
- 测试：`node scripts/smoke-test.ts`、`node scripts/locale-check.ts`、`node scripts/render-check.ts`

- [ ] **步骤 1：删 `server/` 并修 `smoke-test.ts`**

`smoke-test.ts` 有两组依赖 `server/index.ts`（服务端 8 项、`/api/versions`），整组删掉；数据一致性、中文名策略、facets 等组保留。跑 `node scripts/smoke-test.ts`，预期全绿，把新的项数记下来。

- [ ] **步骤 2：删 `desktop/`**

`git rm -r desktop`。确认 `package.json` 里 `desktop`、`desktop:check`、`start`、`dev:server`、`sync`、`names`、`versions` 这些 script 一并删除，换成 `app`、`app:check`。

- [ ] **步骤 3：删 TS 管线脚本**

前提：Task 8/9/10 的黄金测试全绿。`git rm scripts/sync-relics.ts scripts/build-names.ts scripts/build-versions.ts scripts/lib/lua-parse.ts`。

- [ ] **步骤 4：清理构建配置**

- `vite.config.ts`：删掉指向 4173 的 `/api` 代理与 `strictPort` 之外的服务器设置（保留 `server.port` 供 `--dev-url` 用）。
- `tsconfig.node.json`：`include` 里去掉 `server/**/*.ts`。
- `scripts/lib/paths.ts`：删掉指向已删脚本的路径常量，保留仍被 `smoke-test.ts`/`locale-check.ts` 用的（如 `PATHS.relics`/`PATHS.names`/`PATHS.versions`/`PATHS.fixtureDictCY`）。

- [ ] **步骤 5：`locale-check.ts` 补设置页断言**

新增检查组：设置页存在且引用了 `API.Sync`；`FEATURES` 里有 `settings`；`src/core/owns.ts` 不再出现 `indexedDB` 字样。跑到全绿。

- [ ] **步骤 6：跑全部校验**

```bash
node scripts/smoke-test.ts        # 记下新项数
node scripts/locale-check.ts      # 记下新项数
node scripts/render-check.ts      # 59/59
node node_modules/vue-tsc/bin/vue-tsc.js --noEmit -p tsconfig.app.json
. .\scripts\go-env.ps1; go vet ./...; go test ./...
```

- [ ] **步骤 7：更新文档**

- `references/05-桌面版.md` 整篇重写为「应用与构建」：MyGo 结构、IPC 契约、`owns.json` 位置与格式、`--selftest`、构建命令、踩坑（`go build` 需 `.tools` 环境、`dist/` 必须先构建、沙箱不能目视 GUI）。
- `references/04-架构与交互契约.md`：接口表换成 IPC 方法表；删服务端章节；补「前端不得直接用浏览器存储」。
- `references/06-验证与发版.md`：更新校验项数与发版命令（`node scripts/build-app.mjs`）。
- `README.md`：删桌面版/网页版段落，改为「安装与构建」；目录结构更新。
- `CHANGELOG.md`：新增 `## [2.0.0]`。
- `references/00-索引.md`：更新文档表。

- [ ] **步骤 8：提交**

```bash
git add -A
git commit -m "refactor!: 删除 C# 壳与 Node 后端，文档改为 v2 架构"
```

---

### Task 13: 发版 v2.0.0

**文件：**
- 修改：`version.json`、`CHANGELOG.md`
- 产出：`release/WarframeRelicDB-v2.0.0.exe`

- [ ] **步骤 1：`version.json` 改 `2.0.0`**
- [ ] **步骤 2：`CHANGELOG.md` 写 `## [2.0.0] - 2026-12-03`**，包含「移除：C# 壳 / Node 后端 / 网页版」「修复：已拥有数据重启丢失（根因是随机端口导致 origin 变化）」「新增：设置页与在线同步」「变更：安装包从 1.4MB 变为约 6MB」
- [ ] **步骤 3：构建并自检**

```bash
node scripts/build-app.mjs
node scripts/app-check.ts        # 预期 RESULT OK
```

**发版构建要加 MyGo 官方的生产标记**（`AGENTS.md` 里 "an app's release size" 那类构建就是这么打的）：`scripts/build-app.mjs` 的 `-ldflags` 从 `-s -w -X main.appVersion=<ver>` 扩成 `-s -w -X main.appVersion=<ver> -X github.com/egoist/mygo.production=1`，并在 `go build` 参数里保留/加上 `-tags mygo_noinspector`（生产包不带 inspector）。改完确认 `--version` 仍打印正确版本、`--selftest` 仍是 `RESULT OK`。

- [ ] **步骤 4：`node scripts/release.ts --check`**，通过后提交并打 tag `v2.0.0`
- [ ] **步骤 5：present 给用户验收**

交付 `release/WarframeRelicDB-v2.0.0.exe`，说明：只需这一个文件；需要 WebView2 Runtime（Win11 自带）；已拥有数据从零开始（旧数据无法迁移，见规格 §13）。

---

## 依赖与并行性

任务基本串行：Task 4 依赖 3，Task 6 依赖 5，Task 8/9/10 依赖 7，Task 11 依赖 8/9，Task 12 依赖 8/9/10/11。Task 2、3、5、7 之间无依赖，可以并行开工；Task 9 与 Task 10 无依赖关系，可并行。

对应规格的里程碑：**M0** = Task 1+2；**M1** = Task 3+4；**M2** = Task 5+6；**M3** = Task 7+8+9+10；**M4** = Task 11；**M5** = Task 12+13。每个里程碑结束时都该有一个**能跑的自检 exe**，M2 与 M4 结束时各需要用户人工验收一次。
