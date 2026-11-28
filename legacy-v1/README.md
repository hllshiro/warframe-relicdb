# Warframe 遗物数据库（局域网站点）

把 wiki.warframe.com 的 `Module:Void/data`（800 个遗物 / 176 个 Prime 物品）拉下来，
做成一个可多维筛选的网页表格，跑在本机并发布到局域网。

---

## 1. 怎么访问

| 用途 | 地址 |
|---|---|
| 本机 | http://127.0.0.1:8080/ |
| 局域网 | http://192.168.31.65:8080/ |

局域网内手机、平板、另一台电脑直接打开即可（同一路由器/交换机下）。

---

## 2. 目录里都有什么

```
E:\AGENT\warframe\wiki\
├── index.html / sync.mjs / …      ← 站点本体（本 README 描述的就是这一层）
├── names-src\                     ← 中文名原始素材（灰机抓下来的 fixture）
└── docs\                          ← 相关文档与调研留档
    ├── 灰机wiki检索笔记.md          ← 灰机 wiki 的抓取方法、坑、实战记录
    ├── 即时通赠礼\                  ← 即时通（KIM）六人喜好 / 送礼对照表 + 生成脚本
    ├── 调研脚本\                    ← 掉落率抓取与解析脚本（月球联结生存那次）
    └── 历史数据\                    ← 遗物数据的早期中间产物（已被 relics.json 取代，留档）
```

站点本体（本目录）里的文件：

| 文件 | 作用 |
|---|---|
| `sync.mjs` | **数据同步脚本**。拉取最新遗物数据 → 解析 → 写出 `relics.json` |
| `build-names.mjs` | **生成中文名字典**：读 `names-src/*.json` → 写出 `cn-names.json` |
| `cn-names.json` | 生成的中文字典（物品 + 星球 + 任务类型），`sync.mjs` 直接读它。**不要手改** |
| `names-src/dictcy.json` | 灰机 `Data:DictCY.tabx` 的原始 1186 行（英文名 / 国际服名 / 国服名 / 类型） |
| `names-src/redirects.json` | 灰机 api 的英文页名 → 中文页名映射（星球、任务类型） |
| `serve.mjs` | 零依赖静态服务器（可代替 Docker），带 `/api/sync` 手动同步接口 |
| `index.html` | 单文件前端，三个视图 + 筛选面板（每类一行、可折叠、标签多选）+ 详情抽屉 + CSV 导出 |
| `relics.json` | 生成的数据（约 3.1 MB），前端直接吃这个 |
| `void-data.lua` | 原始数据缓存（515 KB），离线时可以重新解析 |
| `docker-compose.yml` / `nginx.conf` | Docker 部署用（nginx:alpine） |
| `test-render.mjs` | jsdom 自动化测试：语法 + 渲染 + 筛选 + 抽屉 + 导出全链路（18 项） |
| `_test-filters.mjs` | jsdom 行为测试：筛选面板结构、标签多选、折叠、地图/任务类型交集、视图切换（40 项） |
| `dump-ui.mjs` | 把渲染结果导成纯文本快照，无浏览器时核对界面用 |
| `.run-detached.ps1` | 后台常驻启动脚本（见 3.5 节） |

---

## 3. 重新同步数据

### 方式 A：命令行（推荐）

```powershell
cd E:\AGENT\warframe\wiki
node sync.mjs            # 联网拉最新数据
node sync.mjs --offline  # 断网时用本地 void-data.lua 重新解析
```

成功输出示例：

```
✓ 解析完成：800 个遗物 / 176 个 Prime 物品
  在库 41 个，入库 759 个
    Lith     (古纪)  在库 8  入库 194
    ...
✓ 已写出 ...\relics.json（3160.8 KB）
```

网页刷新一下就生效（服务器对 json 设了 no-store）。

### 方式 B：网页上点按钮

「**重新同步数据**」按钮会 `POST /api/sync`，由 `serve.mjs` 触发一次 `node sync.mjs`，然后前端重新拉 json。
（如果换成纯静态 nginx 容器，这个按钮只会重载 json，不会真的去联网更新——那时请用方式 A。）

### 方式 C：自动

`serve.mjs` 默认每 **6 小时**自动同步一次；想关掉就加 `--no-refresh`。

```powershell
node serve.mjs 8080 --no-refresh
```

---

## 3.5 服务怎么启动 / 怎么停

### 启动（任选一条，在你自己的终端里跑，关掉终端才会停）

```powershell
cd E:\AGENT\warframe\wiki
node serve.mjs 8080
```

想让它在后台常驻、不占终端：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File E:\AGENT\warframe\wiki\.run-detached.ps1
```

这个脚本会先停掉旧的 8080 进程，再用隐藏窗口拉起 `serve.mjs`，日志写到
`serve.log` / `serve.err.log`。

### 停止

```powershell
Get-NetTCPConnection -LocalPort 8080 -State Listen |
  ForEach-Object { Stop-Process -Id $_.OwningProcess -Force }
```

### 换端口 / 换机器

`node serve.mjs <端口>`，监听的是 `0.0.0.0`，局域网内直接用 `http://<本机IP>:<端口>/`。
本机现在的 IP 是 `192.168.31.65`（可用 `ipconfig` 复核）。

### 局域网打不开时先查这两点

1. **代理**：本机 `HTTP_PROXY=http://127.0.0.1:7897`（Clash 之类）。`curl` 会吃这个变量，
   `127.0.0.1` 与局域网 IP 都在 `NO_PROXY` 里所以正常；但**别的设备**如果也挂了代理
   指向这台机器，需要把 `192.168.31.65` 加进它们的 `NO_PROXY`（或代理软件的「直连/绕过局域网」）。
2. **防火墙**：第一次监听时 Windows 可能弹「是否允许 node 访问网络」，要勾选**专用网络**。
   没弹过就手动放行：

   ```powershell
   New-NetFirewallRule -DisplayName "Warframe Relic Site 8080" -Direction Inbound `
     -Protocol TCP -LocalPort 8080 -Action Allow -Profile Private
   ```


> 注意：`sync.mjs` 必须用 node 跑。这台机器上 `Invoke-WebRequest` / `curl.exe` 访问
> wiki.warframe.com 会 SSL 握手失败（`SEC_E_NO_CREDENTIALS`），node 的 fetch 正常。

---

## 4. 页面怎么用

### 三个视图（顶部 Tab）

| Tab | 行数 | 一行是什么 |
|---|---|---|
| **遗物表** | 800（默认筛出在库 41） | 一个遗物 + 它的稀有/少见/常见掉落 |
| **部件/物品表** | 607 | 一个「部件」+ 它在哪些遗物里、现在还刷不刷得到 |
| **物品总览** | 176 | 一个 Prime 物品 + 能不能用当前在库遗物凑齐 |

### 筛选面板（每类一行 · 标签多选 · 可展开全部）

搜索框下面是一整块筛选面板，**每个类别占一行**，类别的全部可选值直接铺成标签，不再藏在下拉框里：

- **点标签** = 勾选 / 取消；同一行内可多选（档位、稀有度、分类、物品、部件、地图、任务类型都是并集）
- 每行默认只铺**前 18 个**选项，多出来的折成行尾一个 `+N 个`
- **`+N 个` 和行首类别名（▶）是同一条逻辑**：点任意一个都会把这一行的选项**全部摊开**，铺满后行尾变成 `只看 18 个`，再点它（或再点一次行首）收回
- 选项本来就不超过 18 个的行（档位、稀有度、分类），行首不当作按钮，鼠标移上去也不会有高亮
- 已选项即使不在前 18 个里，也会因为被选中而**始终留在面板里**，不会凭空消失
- 每个标签右上角的小数字是该值的**在库遗物命中数**；类别名旁的蓝色数字是该类已选几项
- 行尾的 `清空 XX` 只清这一类；工具条上的「展开筛选 / 折叠筛选」对所有类别一次性摊开 / 收回；展开状态记在 localStorage（`relicdb.expand`）
- 「地图」和「任务类型」是**同一处出处的交集**：同时选「地球」+「生存」时，要求某个出处既在地球又是生存任务；只选一个维度时就是单纯的并集

### 所有可用维度

| 维度 | 位置 | 说明 |
|---|---|---|
| 全文搜索 | 工具条 | 搜遗物名、物品名、部件中英文、**地图 / 节点 / 任务类型**；按 `/` 快速聚焦 |
| 档位 | 筛选面板 | Lith/Meso/Neo/Axi/Requiem，后跟的是在库数量 |
| 稀有度 | 筛选面板 | 常见 / 少见 / 稀有 |
| 分类 | 筛选面板 | 战甲 / 主武器 / 副武器 / 近战 / 守护宠物 / Archwing / 安魂MOD / 资源 / 适配器 / Forma |
| 物品 | 筛选面板 | 指定某些 Prime 物品 |
| 部件 | 筛选面板 | 蓝图 / 机体蓝图 / 头部神经光元蓝图 / 枪管 / 枪托 / 刀刃 / 弓弦 … |
| **地图** | 筛选面板 | 星球 / 比邻星 / 特殊场景（虚空、赤毒要塞、扎里曼、霍瓦尼亚、暗黑收容所…） |
| **任务类型** | 筛选面板 | 防御 / 生存 / 拦截 / 挖掘 / 破坏 / 间谍 / 圣域狩猎场 / 瘟疫之星 / 赤毒虹吸… |
| 出处遗物 | 筛选面板（部件表） | 只看某个遗物里出的部件 |
| 在库状态 | 快捷条 | 仅显示在库（默认）/ 全部 / 仅显示入库 |
| 纪元 | 快捷条 | 全部 / 新版 U43+ / 旧版 U30- |
| Baro 限定 | 快捷条 | 只看 Baro Ki'Teer 兑换的遗物 |
| 可获取性 | 筛选面板（物品总览） | 仅在库可全套凑齐 / 部分可获取 / 全部入库 |
| 排序 | 点任意表头 | 再点一次反向 |

### 显示语言

页面工具条上方有「显示」切换：**中文 / 原文 / 中文（英文）**，选择会记在 localStorage。

| 模式 | 掉落物显示 |
|---|---|
| 中文（默认） | `布莱顿Prime 枪管`，右下角小字标注英文；灰机没中文的（如 `Cedo Prime`）直接显示英文 |
| 原文 | `Braton Prime Barrel` |
| 中文（英文） | `布莱顿Prime 枪管（Braton Prime Barrel）` |

汉化名**全部来自灰机 wiki，没有一个字是手写的**：

| 内容 | 来源 | 规则 |
|---|---|---|
| 物品名 | 灰机 `Data:DictCY.tabx` 的「**国际服名称**」列 | 只用国际服列。国际服名 == 英文原名（战甲、登录艇就是如此）→ 视为没有中文，页面只显示英文。国服列（圣装灰烬之刃之类）**一律不采用** |
| 星球 / 任务类型 | 灰机 api `titles=<英文>&redirects=1`，英文页名会重定向到中文页 | 取 `from → to` 即权威映射；灰机没有对应页面就留空 |
| 节点名 | 无可靠中文源 | 一律英文（如 `Yuvarium`、`Akkos`） |

**不推导、不补全、不猜**：查不到就留 null，界面退回英文，绝不用「基础名 + Prime」这类后缀规则硬凑。

要更新中文名（灰机加了新条目之后）：

```powershell
# 1) 重新抓这两个 fixture（注意：node 直连灰机会被 Cloudflare 挡，要用浏览器指纹抓取）
#    names-src/dictcy.json      ← Data:DictCY.tabx
#    names-src/redirects.json   ← api.php?action=query&titles=...&redirects=1
# 2) 重建字典 + 重新解析
node build-names.mjs
node sync.mjs --offline
```

跑完 `sync.mjs` 会打印覆盖率，例如：

```
中文名：88/176 个物品有官方中文名，其余 88 个灰机无中文 → 界面只显示英文
  无中文：Afentis Prime, Aksomati Prime, Alternox Prime, ...
```

完整名单见 `relics.json` 的 `meta.cnCoverage.missing`。

所有筛选条件会以「小胶囊」堆在搜索框下面（工具条上方），点 ✕ 单独取消该条件；「重置筛选」一键清空全部。

### 详情抽屉

- **点任意一行** → 右侧滑出详情
  - 遗物：档位 / 状态 / 引入版本 / 按稀有度分组的掉落清单
  - 物品：分类 / 部件数 / 凑齐状态 / **每个部件的全部出处（在库的正常显示，入库的划掉）**
- 点抽屉里的物品名 → 跳到该物品详情（左上角「‹ 返回」回到上一级）
- `Esc` 关闭

### 导出

「导出 CSV」把**当前筛选后的结果**导出成 CSV（带 BOM，Excel 直接双击不乱码）。

### 其他细节

- 表格第一列**吸顶**，横向滚动时遗物名不会跑掉。
- 遗物名旁边的彩色小标签是档位（古纪/中纪/前纪/后纪/安魂）。
- 灰色斜体的行 = 已入库的遗物。

---

## 5. Docker 部署（可选）

```powershell
cd E:\AGENT\warframe\wiki
docker compose up -d          # 用到 8080 端口
```

`nginx:alpine` 把本目录挂成只读站点。如果 8080 已被 `serve.mjs` 占用，把
`docker-compose.yml` 里的 `"8080:80"` 改成 `"8088:80"`。

> **迁移提示**：项目原在 `E:\AGENT\Default\relic-site`，已整体搬到本目录。
> 老的 `relic-web` 容器如果还在（处于 Exited 状态），别用 `docker start relic-web` —— 它记着的还是旧挂载路径，
> 起来会是空站点。请**在本目录**用 `docker compose up -d` 重建一次；停服务用 `docker compose stop`
> 或 `docker stop relic-web`。

---

## 6. 数据口径（重要）

- 数据源：<https://wiki.warframe.com/wiki/Module:Void/data>
- **`Vaulted` 字段缺失 = 在库**；有值 = 已入库，值是入库版本号。
- 目前：800 个遗物，**在库 41 个**（Lith 8 / Meso 9 / Neo 9 / Axi 14 / Requiem 1）。
- 其中 Axi A2 / A5 / M5 / S8 / V8 和 Neo O1 是 Baro 限定（`IsBaro = true`）。
- 灰机 wiki 的 Void_Relic 页面口径不同（只列 Axi 10 个），**以这里为准**。
- 「可全套凑齐」= 该物品的每一个部件，都能在某座**当前在库**的遗物里刷到。



