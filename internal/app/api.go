// Package app 把数据层通过 MyGo 的 IPC 暴露给前端。
//
// 它只做转发：不缓存、不改写、不加业务逻辑，用哪份数据由 dataset.Store 决定。
// 绑定的名字由 MyGo 生成（*API 去掉指针得服务名 API，方法名原样），所以前端
// 调用的是 API.Dataset / API.Status / API.Versions / API.Info / API.Sync /
// API.ImportNames，以及 API.Owns / API.SetOwn / API.ClearOwns /
// API.ExportOwns / API.ImportOwns；这些名字以前端写法出现在
// src/features/relics/api.ts、src/core/owns.ts 与
// src/features/settings/SettingsFeature.vue 里，统一经 src/core/bridge.ts 转发
// （bridge.ts 自己只有通用代理，不出现任何具体方法名）。
package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"warframe-relicdb/internal/dataset"
	"warframe-relicdb/internal/owns"
	"warframe-relicdb/internal/pipeline"
)

// EngineUnavailable 是「拥有记录读不到、写不了」时 Snapshot.Engine 的取值。
//
// 它和 owns.EngineFile 一起构成前端能看到的确定状态：能读写就是 file，不能
// 读写就是 unavailable。空数据**不表示**不可用——那会把只读模式渲染成「一条
// 都没有」，等于又一次静默丢数据。
const EngineUnavailable = "unavailable"

// errOwnsUnavailable 是存储不可用时所有 owns 方法统一返回的中文错误。
const errOwnsUnavailable = "已拥有功能不可用：用户目录不可写，数据不会保存。路径见设置页。"

/* ---------------- 数据同步（设置页） ---------------- */

// 同步目标与写盘下限。下限存在的意义与 relics.go 的 500 守卫一致：数据畸少
// 说明取数或解析出了问题，写下去会拿残缺数据覆盖好数据。
const (
	syncTargetRelics   = "relics"
	syncTargetVersions = "versions"

	minRelicEntries = 500
	minVersionItems = 150
	minNameEntries  = 500
	// minCJKNameEntries 是「这份快照真的有中文名」的下限：条目数达标但值全英文，
	// 说明用户选错了文件（例如选成了英文对照表），照样会冲掉现有中文名。
	minCJKNameEntries   = 50
	namesFile           = "names.json"
	namesSourceUser     = "user"
	namesSourceEmbedded = "embedded"
	namesSourceNone     = "none"
)

// Progress 是同步过程中的一条进度。Total 为 0 表示总量未知（读缓存、组装数据
// 这类一步完成的阶段），前端按「进行中」显示而不是画一个满格进度条。
type Progress struct {
	// Target 是同步目标："relics" / "versions"。
	Target string `json:"target"`
	// Stage 是阶段的中文描述，直接显示给用户。
	Stage string `json:"stage"`
	// Done / Total 是当前阶段的进度。
	Done  int `json:"done"`
	Total int `json:"total"`
}

// SyncProgress 把同步进度推给所有页面。与 OwnsChanged 一样在包级声明，前端
// 用 on('sync:progress') 订阅。
var SyncProgress = mygo.NewEvent[Progress]("sync:progress")

// AppInfo 是设置页「关于」与数据状态区显示的只读信息。
//
// WebView2 版本没有字段：MyGo v0.11.1 不暴露查询接口（裁定 R23），设置页如实
// 写「随系统（无法查询）」。
type AppInfo struct {
	Version   string `json:"version"`
	GoVersion string `json:"goVersion"`
	// DataPath 是用户数据目录（基目录；同步产物写在它下面的 data/ 子目录）。
	// 空串表示只能用内嵌数据（用户目录不可写）。
	DataPath string `json:"dataPath"`
	// OwnsPath 是 owns.json 的路径；空串表示已拥有功能不可用。
	OwnsPath    string `json:"ownsPath"`
	RelicCount  int    `json:"relicCount"`
	ItemCount   int    `json:"itemCount"`
	GeneratedAt string `json:"generatedAt"`
	// NamesSource 是下次同步会用的中文名基线来源：user / embedded / none。
	NamesSource string `json:"namesSource"`
}

// Option 配置 API 的可选依赖，供 main 与自检使用。
type Option func(*API)

// WithVersion 设置「关于」区显示的版本号（main 里由 -ldflags 注入的值）。
func WithVersion(version string) Option {
	return func(a *API) { a.version = version }
}

// WithRawDir 让同步改读离线缓存目录而不联网。自检与无网络场景用它；
// 正常启动不传，走 wiki 在线抓取。
func WithRawDir(dir string) Option {
	return func(a *API) { a.rawDir = dir }
}

// OwnsChanged 在拥有记录变化后广播给所有页面，载荷是变化后的完整快照。
//
// 前端收到后整体替换内存镜像，所以多窗口/多次写入不会出现各记各的。
var OwnsChanged = mygo.NewEvent[owns.Snapshot]("owns:changed")

// API 是绑定给前端的服务。状态由 NewAPI 注入，之后只读。
type API struct {
	ds *dataset.Store
	// ow 允许为 nil：用户目录不可写时应用不退出，而是降级成只读（见 NewAPI）。
	ow *owns.Store
	// mu 串行化 owns 的调用：绑定方法本来就跑在主线程，但自检与测试会从别的
	// goroutine 调，而且「写盘 → 广播」必须保持同一顺序。
	mu sync.Mutex

	// fetchRaw 取 raw 模块原文；nil 时走 defaultFetchRaw（联网，或读 rawDir）。
	// 同包测试把它换成读 data/raw 的实现，产品代码用 WithRawDir 配置离线目录。
	fetchRaw func(ctx context.Context, target string) (pipeline.RawModules, error)
	// rawDir 非空时同步读离线缓存而不联网（自检用）。
	rawDir string
	// version 是「关于」区显示的版本号，main 里由 -ldflags 注入。
	version string
	// changelog 是编译进程序的 CHANGELOG.md 原文，见 WithChangelog。
	changelog string
	// syncMu 串行化同步与中文名导入：两条流程都会写 data/ 下的文件、还会各自
	// 让 Store 重新加载，交错执行会互相覆盖或读到半成品。
	syncMu sync.Mutex
}

// NewAPI 构造绑定用的服务。
//
// 数据在 dataset.NewStore 里已经加载完（失败会直接返回错误、不进入这里），
// 所以数据方法不需要再处理「数据没加载」的情况。
//
// ow 可以为 nil（main 里 owns.Open 失败时会传 nil）：那不代表「没有记录」，而
// 是代表「这次启动不能保存」。此时 Owns 返回 Engine=unavailable，其余方法
// 返回 errOwnsUnavailable，前端据此显示原因并禁用写入，而不是静默丢数据。
func NewAPI(ds *dataset.Store, ow *owns.Store, opts ...Option) *API {
	a := &API{ds: ds, ow: ow, version: "0.0.0-dev"}
	for _, opt := range opts {
		if opt != nil {
			opt(a)
		}
	}
	return a
}

// Dataset 返回当前生效的完整数据集（relics.json 整体，约 3 MB）。
//
// 直接返回 Store 缓存的指针：前端拿到的是同一份快照，重新加载时整体替换。
func (a *API) Dataset() (*dataset.Dataset, error) {
	return a.ds.Dataset(), nil
}

// Status 返回当前数据来源与四个计数，给界面显示「现在用的是哪份数据」。
func (a *API) Status() (dataset.Status, error) {
	return a.ds.Status(), nil
}

// Versions 返回 Prime 物品的发布版本索引：优先用户目录里更新的 versions.json，
// 与遗物数据同一套覆盖规则（见 dataset.Store）。
func (a *API) Versions() (*dataset.Versions, error) {
	return a.ds.Versions()
}

// Info 返回设置页「数据状态」与「关于」要显示的只读信息。
func (a *API) Info() AppInfo {
	info := AppInfo{Version: a.version, GoVersion: runtime.Version()}
	if a.ds != nil {
		st := a.ds.Status()
		info.RelicCount = st.Relics
		info.ItemCount = st.Items
		info.GeneratedAt = st.GeneratedAt
		info.DataPath = a.ds.UserDataDir()
		info.NamesSource = a.namesSource()
	} else {
		info.NamesSource = namesSourceNone
	}
	if a.ow != nil {
		info.OwnsPath = a.ow.Path()
	}
	return info
}

// Sync 把一份数据重新同步到用户目录并立即生效。
//
// target 只能是 relics 或 versions。流程是「取 raw → 组数据 → 校验条目数 →
// 原子写盘 → Store.Reload」，过程中通过 sync:progress 发进度。任何一步失败都
// 直接返回错误且不碰已有文件：写盘排在最后，所以旧数据要么完整保留，要么被
// 完整的新数据替换。
func (a *API) Sync(ctx context.Context, target string) (pipeline.Result, error) {
	start := time.Now()
	if target != syncTargetRelics && target != syncTargetVersions {
		return pipeline.Result{}, fmt.Errorf("未知的同步目标：%s", target)
	}
	if a.ds == nil {
		return pipeline.Result{}, errors.New("数据层不可用，无法同步")
	}
	userDir := a.ds.UserDataDir()
	if userDir == "" {
		return pipeline.Result{}, errors.New("用户目录不可用：同步数据没有地方可写，请检查系统权限后重试")
	}

	// 两个同步不能并行：它们会写同一批文件，还会各自 Reload。
	a.syncMu.Lock()
	defer a.syncMu.Unlock()

	// R21：中文名基线必须在联网/读缓存之前校验——用户快照损坏或选错文件时，
	// 应该立刻报错，而不是先下载几 MB 模块再失败。
	var names *pipeline.NameIndex
	if target == syncTargetRelics {
		emitProgress(target, "检查中文名基线", 0, 0)
		idx, _, err := a.namesIndex()
		if err != nil {
			return pipeline.Result{}, err
		}
		names = idx
	}

	fetch := a.fetchRaw
	if fetch == nil {
		fetch = a.defaultFetchRaw
	}
	raw, err := fetch(ctx, target)
	if err != nil {
		return pipeline.Result{}, err
	}

	var payload any
	entries := 0
	switch target {
	case syncTargetRelics:
		emitProgress(target, "整理遗物出处", 0, 0)
		locIndex, err := pipeline.BuildLocationIndex(raw)
		if err != nil {
			return pipeline.Result{}, err
		}
		emitProgress(target, "生成遗物数据", 0, 0)
		ds, err := pipeline.BuildRelics(ctx, raw, locIndex, names)
		if err != nil {
			return pipeline.Result{}, err
		}
		entries = len(ds.Relics)
		payload = ds
	case syncTargetVersions:
		emitProgress(target, "收集版本号", 0, 0)
		// itemNames 的顺序决定 unmatched 的输出顺序，所以按数据集里的原始顺序取，
		// 不排序也不去重之外的加工。
		items := a.ds.Dataset().Items
		itemNames := make([]string, 0, len(items))
		for _, item := range items {
			itemNames = append(itemNames, item.Item)
		}
		vs, err := pipeline.BuildVersions(raw, itemNames)
		if err != nil {
			return pipeline.Result{}, err
		}
		entries = len(vs.Items)
		payload = vs
	}
	if err := checkSyncEntryCount(target, entries); err != nil {
		return pipeline.Result{}, err
	}

	path := filepath.Join(userDir, "data", target+".json")
	emitProgress(target, "写入文件", 0, 1)
	if err := pipeline.WriteJSON(path, payload); err != nil {
		return pipeline.Result{}, fmt.Errorf("同步失败，原文件未改动：%w", err)
	}
	emitProgress(target, "写入文件", 1, 1)

	emitProgress(target, "重新加载数据", 0, 1)
	reloadErr := a.ds.Reload()
	emitProgress(target, "重新加载数据", 1, 1)

	res := pipeline.Result{
		Target:     path,
		Entries:    entries,
		Bytes:      fileSize(path),
		DurationMS: time.Since(start).Milliseconds(),
	}
	if reloadErr != nil {
		// 文件已经写好了，删掉反而会丢数据；如实告诉用户「已写入但没生效」。
		return res, fmt.Errorf("数据已写入 %s，但重新加载失败：%w", path, reloadErr)
	}
	return res, nil
}

// ImportNames 弹原生打开对话框导入一份中文名快照，写到 <userData>/data/names.json。
//
// 只做本地快照导入，不联网；导入前校验条目数，太少的快照会拒绝，避免把现有
// 中文名冲成一片空白。用户取消时返回零值结果且不报错。
func (a *API) ImportNames(ctx context.Context) (pipeline.Result, error) {
	start := time.Now()
	if a.ds == nil {
		return pipeline.Result{}, errors.New("数据层不可用，无法导入中文名快照")
	}
	userDir := a.ds.UserDataDir()
	if userDir == "" {
		return pipeline.Result{}, errors.New("用户目录不可用：中文名快照没有地方可写，请检查系统权限后重试")
	}

	// 对话框可能开很久，不能拿着 syncMu：用户点选期间不该阻塞同步。
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  callerWindow(ctx),
		Title:   "导入中文名快照",
		Filters: []mygo.FileFilter{{Name: "中文名快照", Extensions: []string{"json"}}},
	})
	if err != nil {
		return pipeline.Result{}, fmt.Errorf("打开文件对话框失败：%w", err)
	}
	if len(paths) == 0 {
		return pipeline.Result{}, nil // 用户取消，不是错误
	}

	data, err := os.ReadFile(paths[0])
	if err != nil {
		return pipeline.Result{}, fmt.Errorf("读取中文名快照 %s 失败：%w", paths[0], err)
	}
	idx, err := validateNamesSnapshot(paths[0], data, true)
	if err != nil {
		return pipeline.Result{}, err
	}

	path := filepath.Join(userDir, "data", namesFile)
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	// 原样保留用户快照的键与键序（RawMessage 只让 Encoder 重排空白），
	// 这样下次用户再导出/对比时不会莫名其妙地少字段。
	if err := pipeline.WriteJSON(path, json.RawMessage(data)); err != nil {
		return pipeline.Result{}, fmt.Errorf("导入中文名快照失败，原文件未改动：%w", err)
	}
	return pipeline.Result{
		Target:     path,
		Entries:    len(idx.Items),
		Bytes:      len(data),
		DurationMS: time.Since(start).Milliseconds(),
	}, nil
}

// defaultFetchRaw 是产品默认的取数实现：rawDir 非空读离线缓存，否则联网抓取。
// rawDir 指 data/raw 根目录；版本模块快照在它的 versions/ 子目录里。
func (a *API) defaultFetchRaw(ctx context.Context, target string) (pipeline.RawModules, error) {
	if a.rawDir != "" {
		emitProgress(target, "读取离线缓存", 0, 1)
		dir := a.rawDir
		if target == syncTargetVersions {
			if sub := filepath.Join(dir, "versions"); dirExists(sub) {
				dir = sub
			}
		}
		var (
			raw pipeline.RawModules
			err error
		)
		if target == syncTargetVersions {
			raw, err = pipeline.LoadVersionModules(dir)
		} else {
			raw, err = pipeline.LoadRaw(dir)
		}
		if err != nil {
			return nil, err
		}
		emitProgress(target, "读取离线缓存", 1, 1)
		return raw, nil
	}

	type fetchJob struct {
		key  string
		page string
	}
	var jobs []fetchJob
	if target == syncTargetVersions {
		jobs = []fetchJob{
			{pipeline.ModWarframes, pipeline.ModWarframes},
			{pipeline.ModPrimaries, pipeline.ModPrimaries},
			{pipeline.ModSecondaries, pipeline.ModSecondaries},
			{pipeline.ModMelee, pipeline.ModMelee},
			{pipeline.ModArchwing, pipeline.ModArchwing},
			{pipeline.ModCompanions, pipeline.ModCompanions},
		}
	} else {
		jobs = []fetchJob{
			{pipeline.ModuleVoid, pipeline.ModuleVoid},
			{pipeline.ModuleDropTables, pipeline.ModuleDropTables},
			{pipeline.ModuleMissions, pipeline.ModuleMissions},
		}
	}

	raw := make(pipeline.RawModules, len(jobs))
	for i, job := range jobs {
		emitProgress(target, "下载模块", i, len(jobs))
		src, err := pipeline.FetchModule(ctx, job.page)
		if err != nil {
			return nil, err
		}
		raw[job.key] = src
	}
	emitProgress(target, "下载模块", len(jobs), len(jobs))
	return raw, nil
}

// namesIndex 取本次遗物同步要用的中文名词库，并返回它的来源。
//
// 优先级（R21）：用户导入的 <userData>/data/names.json > 内嵌基线 > 报错。
// 用户快照存在但坏了、条目太少时直接报错，不悄悄回退到内嵌：用户刚导入了
// 一份东西，程序却改用别的基线，比报错更让人困惑。
func (a *API) namesIndex() (*pipeline.NameIndex, string, error) {
	if a.ds == nil {
		return nil, namesSourceNone, errors.New("数据层不可用：取不到中文名基线")
	}
	if userDir := a.ds.UserDataDir(); userDir != "" {
		path := filepath.Join(userDir, "data", namesFile)
		switch _, err := os.Stat(path); {
		case err == nil:
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil, namesSourceUser, fmt.Errorf("读取用户中文名快照 %s 失败：%w", path, readErr)
			}
			idx, valErr := validateNamesSnapshot(path, data, true)
			if valErr != nil {
				return nil, namesSourceUser, valErr
			}
			return idx, namesSourceUser, nil
		case !errors.Is(err, fs.ErrNotExist):
			return nil, namesSourceUser, fmt.Errorf("检查用户中文名快照 %s 失败：%w", path, err)
		}
	}

	data, err := a.ds.ReadEmbedded(namesFile)
	if err != nil {
		return nil, namesSourceNone, fmt.Errorf("缺少中文名基线，已取消同步以免冲掉中文名：%w", err)
	}
	idx, err := validateNamesSnapshot("内嵌 "+namesFile, data, false)
	if err != nil {
		return nil, namesSourceEmbedded, err
	}
	return idx, namesSourceEmbedded, nil
}

// namesSource 只判断「下次同步会用哪种中文名基线」，不解析文件，供设置页显示。
//
// 用 Stat 而不是解析：Info 每次打开设置页都会调它，解析 1.2MB 快照不值当；
// 文件损坏时这里也照报「用户快照」——那正是下次同步的输入，同步会解析并
// 明确报错，用户从报错里得到的信息比这里猜的更准。
func (a *API) namesSource() string {
	if a.ds == nil {
		return namesSourceNone
	}
	if userDir := a.ds.UserDataDir(); userDir != "" {
		if _, err := os.Stat(filepath.Join(userDir, "data", namesFile)); err == nil {
			return namesSourceUser
		}
	}
	if _, err := a.ds.ReadEmbedded(namesFile); err == nil {
		return namesSourceEmbedded
	}
	return namesSourceNone
}

// validateNamesSnapshot 解析并校验一份中文名快照。导入与同步共用同一套规则：
// 必须是能解析的 JSON、必须真有物品名、条目数不能少到像份残片；用户提供的快照
// （requireCN 为 true）还必须真有中文名——条目数达标但值全是英文，说明选错了
// 文件，写下去同样会把现有中文名冲掉。内嵌基线是产品自带、已被黄金测试钉住，
// 因此豁免中文名检查。
func validateNamesSnapshot(path string, data []byte, requireCN bool) (*pipeline.NameIndex, error) {
	idx, err := pipeline.ParseNames(data)
	if err != nil {
		return nil, fmt.Errorf("%s 不是可用的中文名快照：%w", path, err)
	}
	if len(idx.Items) < minNameEntries {
		return nil, fmt.Errorf("中文名快照 %s 只有 %d 条物品名（至少 %d 条），已取消导入以免冲掉现有中文名",
			path, len(idx.Items), minNameEntries)
	}
	if requireCN {
		cjk := 0
		for _, name := range idx.Items {
			if pipeline.HasCJK(name) {
				cjk++
			}
		}
		if cjk < minCJKNameEntries {
			return nil, fmt.Errorf("中文名快照 %s 里只有 %d 条中文名（至少 %d 条）：这份快照里没有中文名，可能选错了文件",
				path, cjk, minCJKNameEntries)
		}
	}
	return idx, nil
}

// checkSyncEntryCount 在写盘前卡条目数下限（R22）：数据畸少说明取数或解析出了
// 问题，写下去会拿残缺产物覆盖好数据。
func checkSyncEntryCount(target string, entries int) error {
	switch target {
	case syncTargetRelics:
		if entries < minRelicEntries {
			return fmt.Errorf("遗物只有 %d 条（至少 %d 条），已取消写盘", entries, minRelicEntries)
		}
	case syncTargetVersions:
		if entries < minVersionItems {
			return fmt.Errorf("版本索引只有 %d 条（至少 %d 条），已取消写盘", entries, minVersionItems)
		}
	}
	return nil
}

// emitProgress 发一条同步进度。事件丢了不该让同步失败，只记日志（与 owns 广播
// 同一取舍）。
func emitProgress(target, stage string, done, total int) {
	if err := SyncProgress.Broadcast(Progress{Target: target, Stage: stage, Done: done, Total: total}); err != nil {
		log.Printf("同步进度：广播 %s 失败：%v", SyncProgress.Name(), err)
	}
}

// fileSize 返回已写文件的字节数；stat 失败时返回 0，不影响同步结果。
func fileSize(path string) int {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return int(info.Size())
}

// dirExists 判断路径是不是一个存在的目录。
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

/* ---------------- 已拥有（owns） ---------------- */

// Owns 返回拥有记录的完整快照：引擎、文件路径、全部部件数量。
func (a *API) Owns() owns.Snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ow == nil {
		// Counts 留 nil，和「空库」的空 map 区分开：前端看 Engine 决定怎么显示。
		return owns.Snapshot{Engine: EngineUnavailable}
	}
	return a.ow.Snapshot()
}

// SetOwn 设置一个部件的拥有数量；count <= 0 表示删除该记录。
//
// 写盘成功后广播 owns:changed，让其他窗口与本地镜像一致；写盘失败时
// owns.Store 已经把内存回滚，这里只需把错误交给前端显示。
func (a *API) SetOwn(item, part string, count int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ow == nil {
		return errors.New(errOwnsUnavailable)
	}
	if _, err := a.ow.Set(item, part, count); err != nil {
		return err
	}
	a.broadcast()
	return nil
}

// ClearOwns 清空全部拥有记录并广播。
func (a *API) ClearOwns() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ow == nil {
		return errors.New(errOwnsUnavailable)
	}
	if err := a.ow.Clear(); err != nil {
		return err
	}
	a.broadcast()
	return nil
}

// ExportOwns 弹原生保存对话框，把拥有记录写成 JSON 备份，返回写好的路径。
//
// 用户取消时返回空字符串且不报错。ctx 由 MyGo 注入（首参是 context.Context 的
// 绑定方法会拿到调用上下文），只用来把对话框挂到调用它的窗口上：拿不到就传
// nil 父窗口，对话框照常弹在默认位置，所以不依赖注入一定成功。
func (a *API) ExportOwns(ctx context.Context) (string, error) {
	ow := a.store()
	if ow == nil {
		return "", errors.New(errOwnsUnavailable)
	}

	// 对话框可能开很久，不能拿着 a.mu：主线程在等用户点时，页面还能发别的
	// 调用进来（例如 Owns），那些调用也要拿这把锁，就会死锁。
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      callerWindow(ctx),
		Title:       "导出已拥有记录",
		DefaultPath: exportFileName(),
		Filters:     []mygo.FileFilter{{Name: "JSON 备份", Extensions: []string{"json"}}},
	})
	if err != nil {
		return "", fmt.Errorf("打开保存对话框失败：%w", err)
	}
	if path == "" {
		return "", nil // 用户取消，不是错误
	}

	var buf bytes.Buffer
	a.mu.Lock()
	err = ow.Export(&buf)
	a.mu.Unlock()
	if err != nil {
		return "", err
	}
	// 与 owns 写 owns.json 同样的原子性：临时文件 → Sync → Rename。
	if err := writeFileAtomic(path, buf.Bytes()); err != nil {
		return "", err
	}
	return path, nil
}

// ImportOwns 弹原生打开对话框选一个 JSON 备份，按 mode（merge 或 replace）导入，
// 返回导入统计；用户取消时返回 Canceled=true 的空结果且不报错，让界面能把
// 「取消」和「导入了一份空备份」（Store 会报错）区分开。
//
// 导入成功写盘后广播 owns:changed。
func (a *API) ImportOwns(ctx context.Context, mode string) (owns.ImportResult, error) {
	ow := a.store()
	if ow == nil {
		return owns.ImportResult{}, errors.New(errOwnsUnavailable)
	}
	// 先校验模式再弹对话框：参数错了不该让用户白选一次文件。
	if mode != "merge" && mode != "replace" {
		return owns.ImportResult{}, fmt.Errorf("导入方式只能是 merge 或 replace，收到 %q", mode)
	}

	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  callerWindow(ctx),
		Title:   "导入已拥有备份",
		Filters: []mygo.FileFilter{{Name: "JSON 备份", Extensions: []string{"json"}}},
	})
	if err != nil {
		return owns.ImportResult{}, fmt.Errorf("打开文件对话框失败：%w", err)
	}
	if len(paths) == 0 {
		return owns.ImportResult{Canceled: true}, nil // 用户取消，不是错误
	}

	f, err := os.Open(paths[0])
	if err != nil {
		return owns.ImportResult{}, fmt.Errorf("打开备份文件失败：%w", err)
	}
	defer f.Close()

	a.mu.Lock()
	defer a.mu.Unlock()
	res, err := ow.Import(f, mode)
	if err != nil {
		return owns.ImportResult{}, err
	}
	a.broadcast()
	return res, nil
}

// store 取当前的拥有记录存储（不可用时为 nil）。加锁只为和其它 owns 方法
// 用同一把锁，返回值在构造后不会再变。
func (a *API) store() *owns.Store {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ow
}

// broadcast 把当前快照推给所有页面。调用方必须持有 a.mu，保证广播顺序与写盘
// 顺序一致。广播失败只记日志：事件丢了不应该让已经成功的写入变成错误。
func (a *API) broadcast() {
	if err := OwnsChanged.Broadcast(a.ow.Snapshot()); err != nil {
		log.Printf("已拥有：广播 %s 失败：%v", OwnsChanged.Name(), err)
	}
}

// callerWindow 把调用上下文里的窗口作为对话框的父窗口；没有调用窗口时返回
// nil，对话框照常弹出。
func callerWindow(ctx context.Context) *mygo.Window {
	if ctx == nil {
		return nil
	}
	return mygo.CallerWindow(ctx)
}

// exportFileName 是保存对话框里的默认文件名，和旧前端下载备份的名字一致。
func exportFileName() string {
	return fmt.Sprintf("warframe-owns-%s.json", time.Now().Format("2006-01-02"))
}

// writeFileAtomic 把导出的备份写到用户选的路径：同目录临时文件 → Sync →
// Rename。任何一步失败都删掉临时文件，目标文件要么是旧内容、要么是完整的新内容。
func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "owns-export-*.tmp")
	if err != nil {
		return fmt.Errorf("写入 %s 失败：创建临时文件失败：%w", path, err)
	}
	tmp := f.Name()

	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("刷盘 %s 失败：%w", path, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("关闭临时文件（目标 %s）失败：%w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("替换 %s 失败：%w", path, err)
	}
	return nil
}
