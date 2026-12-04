package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"warframe-relicdb/internal/updater"
)

// UpdateInfo 是「检查更新」的结果，直接给设置页渲染。
//
// 没有可用更新时 Available=false、Latest 仍然是远端版本号（好让界面显示
// 「已是最新 v2.5.0」而不是一句含糊的「没有更新」）。
type UpdateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Notes     string `json:"notes"`
	PageURL   string `json:"pageUrl"`
	Size      int64  `json:"size"`
}

// UpdateResult 是「下载并重启」的结果。
//
// 成功时 Applied=true：exe 已经换好，新进程已经起来，这个进程马上退出。
type UpdateResult struct {
	Applied bool   `json:"applied"`
	Message string `json:"message"`
	PageURL string `json:"pageUrl"`
}

// WithUpdateClient 注入更新客户端（测试用 httptest 的地址）。
func WithUpdateClient(c *updater.Client) Option {
	return func(a *API) {
		if c != nil {
			a.updateClient = c
		}
	}
}

// WithExePath 覆盖「当前 exe 的路径」（测试用临时文件；正常由 os.Executable 决定）。
func WithExePath(path string) Option {
	return func(a *API) { a.exePath = path }
}

// WithRelaunch 覆盖「重启新版本」的动作（测试里只记录、不真的起进程）。
func WithRelaunch(fn func(exe string) error) Option {
	return func(a *API) {
		if fn != nil {
			a.relaunch = fn
		}
	}
}

// WithQuit 覆盖「替换完成后退出自己」的动作（生产是 mygo.App.Quit）。
func WithQuit(fn func()) Option {
	return func(a *API) {
		if fn != nil {
			a.quit = fn
		}
	}
}

// CheckUpdate 询问 GitHub 上有没有比当前更新的发布。
//
// 只在用户点「检查更新」时调用：启动时一次网络请求都不发（见 references/04）。
// 出错时返回中文可操作文案（连不上 → 提示去发布页手动下载）。
func (a *API) CheckUpdate(ctx context.Context) (UpdateInfo, error) {
	info := UpdateInfo{Current: a.version}
	rel, err := a.update().Latest(ctx)
	if err != nil {
		return info, err
	}
	info.Latest = rel.Version
	info.Notes = rel.Notes
	info.PageURL = rel.PageURL
	info.Size = rel.AssetSize
	info.Available = rel.Version != "" && updater.Compare(rel.Version, a.version) > 0
	return info, nil
}

// update 每次取一个客户端：字段由 Option 注入，测试里换成 httptest。
func (a *API) update() *updater.Client {
	if a.updateClient != nil {
		return a.updateClient
	}
	return updater.NewClient()
}

// ApplyUpdate 下载最新版、替换当前 exe，然后重启。
//
// Windows 不允许覆盖正在运行的 exe，所以 updater.Swap 用的是「改名 + 改名」：
// 当前 exe 让位成 .old，新文件补上原名。随后起新进程并退出自己；下次启动时
// 由 CleanupOld 删掉 .old。
func (a *API) ApplyUpdate(ctx context.Context) (UpdateResult, error) {
	rel, err := a.update().Latest(ctx)
	if err != nil {
		return UpdateResult{}, err
	}
	if rel.Version == "" || updater.Compare(rel.Version, a.version) <= 0 {
		return UpdateResult{Message: fmt.Sprintf("已经是最新版本 v%s", a.version), PageURL: rel.PageURL}, nil
	}
	if rel.AssetURL == "" {
		return UpdateResult{PageURL: rel.PageURL}, fmt.Errorf(
			"v%s 的发布里没有找到 %s，请到 %s 手动下载", rel.Version, updater.AssetName, rel.PageURL)
	}

	dir, err := a.updateDir()
	if err != nil {
		return UpdateResult{PageURL: rel.PageURL}, err
	}
	dest := filepath.Join(dir, updater.AssetName)
	if _, err := updater.Download(ctx, a.downloadHTTPClient(), rel.AssetURL, dest, rel.AssetSize); err != nil {
		return UpdateResult{PageURL: rel.PageURL}, err
	}

	target, err := a.currentExe()
	if err != nil {
		return UpdateResult{PageURL: rel.PageURL}, err
	}
	if err := updater.Swap(target, dest); err != nil {
		return UpdateResult{PageURL: rel.PageURL}, fmt.Errorf(
			"替换程序失败（%v）。可以把新版 exe 手动覆盖到 %s", err, filepath.Dir(target))
	}

	res := UpdateResult{
		Applied: true,
		Message: fmt.Sprintf("已更新到 v%s，正在重启…", rel.Version),
		PageURL: rel.PageURL,
	}
	relaunch := a.relaunch
	if relaunch == nil {
		relaunch = spawnDetached
	}
	if err := relaunch(target); err != nil {
		// 换好了但没起来：至少别让用户以为升级失败。
		return res, fmt.Errorf("新版本已就位，但自动重启失败（%v）。请手动打开 %s", err, target)
	}
	quit := a.quit
	if quit == nil {
		quit = func() { mygo.App.Quit() }
	}
	// 稍等一下再退：先把这次调用的结果送回前端，页面才来得及显示「正在重启」。
	go func() {
		time.Sleep(400 * time.Millisecond)
		quit()
	}()
	return res, nil
}

// updateDir 是下载临时目录：<userData>/update。
func (a *API) updateDir() (string, error) {
	base := ""
	if a.ds != nil {
		base = a.ds.UserDataDir()
	}
	if base == "" {
		return "", errors.New("取不到用户数据目录，无法下载更新。请到发布页手动下载新版")
	}
	dir := filepath.Join(base, "update")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建下载目录失败：%w", err)
	}
	return dir, nil
}

// downloadHTTPClient 是下载资产用的客户端：不设整体超时。
//
// 不能拿 updateHTTPClient 那个（10 秒整体超时）去下十几 MB 的 exe —— 那会
// 在读完响应体之前被 http.Client.Timeout 掐断，报的正是
// "context deadline exceeded (Client.Timeout ... while reading body)"。
func (a *API) downloadHTTPClient() *http.Client {
	if c := a.update(); c != nil {
		return c.Downloader()
	}
	return nil
}

// currentExe 返回当前运行的程序路径；测试里由 WithExePath 覆盖。
func (a *API) currentExe() (string, error) {
	if a.exePath != "" {
		return a.exePath, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("取不到当前程序路径：%w", err)
	}
	return filepath.EvalSymlinks(exe)
}

// spawnDetached 启动替换后的 exe。
//
// 不等它、不接管它的输出：这个进程马上就退出了。Stdout/Stderr 置 nil 让子进程
// 不继承（否则父进程退出时管道一断，新进程可能报错）。
func spawnDetached(exe string) error {
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return err
	}
	return nil
}

// CleanupOldExe 删掉上次更新留下的 .old（启动时调，此时旧进程已退出）。
//
// 失败只记日志：留一个 .old 不影响使用，下次启动还会再试。
func CleanupOldExe() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if err := updater.CleanupOld(exe); err != nil {
		log.Printf("清理旧版本文件失败（不影响使用）：%v", err)
	}
}
