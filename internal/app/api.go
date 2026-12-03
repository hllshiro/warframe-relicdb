// Package app 把数据层通过 MyGo 的 IPC 暴露给前端。
//
// 它只做转发：不缓存、不改写、不加业务逻辑，用哪份数据由 dataset.Store 决定。
// 绑定的名字由 MyGo 生成（*API 去掉指针得服务名 API，方法名原样），所以前端
// 调用的是 API.Dataset / API.Status / API.Versions，以及 API.Owns /
// API.SetOwn / API.ClearOwns / API.ExportOwns / API.ImportOwns；这些名字只
// 出现在前端的 src/core/bridge.ts、src/features/relics/api.ts 与
// src/core/owns.ts 三处。
package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"warframe-relicdb/internal/dataset"
	"warframe-relicdb/internal/owns"
)

// EngineUnavailable 是「拥有记录读不到、写不了」时 Snapshot.Engine 的取值。
//
// 它和 owns.EngineFile 一起构成前端能看到的确定状态：能读写就是 file，不能
// 读写就是 unavailable。空数据**不表示**不可用——那会把只读模式渲染成「一条
// 都没有」，等于又一次静默丢数据。
const EngineUnavailable = "unavailable"

// errOwnsUnavailable 是存储不可用时所有 owns 方法统一返回的中文错误。
const errOwnsUnavailable = "已拥有功能不可用：用户目录不可写，数据不会保存。路径见设置页。"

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
}

// NewAPI 构造绑定用的服务。
//
// 数据在 dataset.NewStore 里已经加载完（失败会直接返回错误、不进入这里），
// 所以数据方法不需要再处理「数据没加载」的情况。
//
// ow 可以为 nil（main 里 owns.Open 失败时会传 nil）：那不代表「没有记录」，而
// 是代表「这次启动不能保存」。此时 Owns 返回 Engine=unavailable，其余方法
// 返回 errOwnsUnavailable，前端据此显示原因并禁用写入，而不是静默丢数据。
func NewAPI(ds *dataset.Store, ow *owns.Store) *API {
	return &API{ds: ds, ow: ow}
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

// Versions 返回 Prime 物品的发布版本索引（内嵌 versions.json，用户目录不覆盖）。
func (a *API) Versions() (*dataset.Versions, error) {
	return a.ds.Versions()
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
// 返回导入统计；用户取消时返回全 0 的结果且不报错。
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
		return owns.ImportResult{}, nil // 用户取消，不是错误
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
