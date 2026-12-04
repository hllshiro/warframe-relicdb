package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// partSuffix / newSuffix 是同目录下的中间文件：先写中间文件再改名，
// 这样断电或中途失败都不会留下半个 exe 顶着正式名字。
const (
	partSuffix = ".part"
	newSuffix  = ".new"
	oldSuffix  = ".old"
)

// Download 把 url 下到 dest，返回实际字节数。
//
// 校验两件事：
//   - 大小与 release 里声明的一致（wantSize > 0 时）
//   - 开头是 PE 的 "MZ"（防止下到一个 HTML 错误页）
//
// 失败时不留成品文件；成功时目录里只会多出 dest 本身。
func Download(ctx context.Context, client *http.Client, url, dest string, wantSize int64) (int64, error) {
	if url == "" {
		return 0, fmt.Errorf("这个版本没有可下载的 exe 资产")
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * 60 * 1e9}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return 0, fmt.Errorf("创建下载目录 %s 失败：%w", filepath.Dir(dest), err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, fmt.Errorf("构造下载请求失败：%w", err)
	}
	req.Header.Set("User-Agent", "WarframeRelicDB-updater")
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("下载失败（%v）。可以手动到发布页下载", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("下载失败（HTTP %d）", resp.StatusCode)
	}

	part := dest + partSuffix
	_ = os.Remove(part)
	f, err := os.Create(part)
	if err != nil {
		return 0, fmt.Errorf("创建临时文件失败：%w", err)
	}
	written, copyErr := io.Copy(f, resp.Body)
	syncErr := f.Sync()
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(part)
		return written, downloadInterrupt(copyErr, written, wantSize)
	}
	if syncErr != nil || closeErr != nil {
		_ = os.Remove(part)
		if syncErr != nil {
			return written, fmt.Errorf("把下载文件写进磁盘失败（已写入 %s）：%w", humanBytes(written), syncErr)
		}
		return written, fmt.Errorf("收尾下载文件失败（已写入 %s）：%w", humanBytes(written), closeErr)
	}
	if wantSize > 0 && written != wantSize {
		_ = os.Remove(part)
		return written, fmt.Errorf("下载不完整：只收到 %s / 共 %s，请重试或到发布页手动下载", humanBytes(written), humanBytes(wantSize))
	}
	if err := checkPE(part); err != nil {
		_ = os.Remove(part)
		return 0, err
	}
	if err := os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return 0, fmt.Errorf("落盘失败：%w", err)
	}
	return written, nil
}

// downloadInterrupt 把读取响应体时的中断翻译成看得懂的一句话。
//
// 以前这里直接把 io.Copy 的错误套上「写入下载文件失败」原样抛出，用户拿到的是
// "context deadline exceeded (Client.Timeout ... while reading body)"，
// 既不知道是自己的网络慢，也不知道已经下了多少。
func downloadInterrupt(err error, written, total int64) error {
	got := humanBytes(written)
	if total > 0 {
		got = got + " / 共 " + humanBytes(total)
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("下载被取消（已写入 %s）", got)
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout") {
		return fmt.Errorf("下载超时（已写入 %s）。网络太慢或连接被中断，重试一次，或到发布页手动下载", got)
	}
	return fmt.Errorf("下载中断（已写入 %s）：%v", got, err)
}

// humanBytes 把字节数写成 MB/KB，日志与报错里比裸数字好读。
func humanBytes(n int64) string {
	const mb = 1024 * 1024
	if n >= mb {
		return fmt.Sprintf("%.1f MB", float64(n)/mb)
	}
	if n <= 0 {
		return "0 KB"
	}
	return fmt.Sprintf("%.0f KB", float64(n)/1024)
}

// checkPE 读头两个字节确认是 Windows 可执行文件。
func checkPE(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("读下载文件失败：%w", err)
	}
	defer f.Close()
	head := make([]byte, 2)
	if _, err := io.ReadFull(f, head); err != nil {
		return fmt.Errorf("下载的文件不完整：%w", err)
	}
	if head[0] != 'M' || head[1] != 'Z' {
		return fmt.Errorf("下载到的不是 exe（开头不是 MZ），可能被代理或防火墙替换了内容")
	}
	return nil
}

// Swap 用 newFile 替换 target。
//
// Windows 上运行中的 exe 允许改名字但不允许被覆盖，所以顺序是：
//  1. 删掉上次遗留的 target.old
//  2. 把 newFile 复制成同目录的 target.new（newFile 可能在别的分区，rename 会失败）
//  3. target → target.old，然后 target.new → target
//  4. 第 3 步失败时把 target.old 改回来，别把用户的应用弄没
//
// 调用方随后要重启：先起新进程，再退出自己（见 internal/app 的 ApplyUpdate）。
func Swap(target, newFile string) error {
	old := target + oldSuffix
	staged := target + newSuffix

	if err := os.Remove(old); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("清理旧版本文件 %s 失败（可能还在运行）：%w", old, err)
	}
	if err := copyFile(newFile, staged); err != nil {
		return fmt.Errorf("准备新版本失败：%w", err)
	}
	if err := os.Rename(target, old); err != nil {
		_ = os.Remove(staged)
		return fmt.Errorf("重命名当前程序失败：%w", err)
	}
	if err := os.Rename(staged, target); err != nil {
		_ = os.Rename(old, target) // 回滚
		return fmt.Errorf("替换新版本失败：%w", err)
	}
	return nil
}

// CleanupOld 删掉 Swap 留下的 target.old。
// 在启动时调用：那时旧进程已经退出，文件不再被占用。
func CleanupOld(target string) error {
	old := target + oldSuffix
	if err := os.Remove(old); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// copyFile 复制文件并保留可执行权限（Windows 上权限位无意义，跨平台测试需要）。
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	_ = os.Remove(dst)
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}
