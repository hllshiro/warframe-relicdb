package app_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"warframe-relicdb/internal/app"
	"warframe-relicdb/internal/updater"
)

// updateClient 起一台假 GitHub：/repos/.../releases/latest 返回 release JSON，
// /dl 返回 payload 字节。资产地址在服务器起来之后才能填，所以用闭包捕获。
func updateClient(t *testing.T, tag string, payload []byte) *updater.Client {
	t.Helper()
	var base string

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/hllshiro/warframe-relicdb/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body := fmt.Sprintf(`{
  "tag_name": %q,
  "name": "Warframe 资料库 %s",
  "body": "### 新增%%s- 一条\n",
  "html_url": "https://github.com/hllshiro/warframe-relicdb/releases/tag/%s",
  "draft": false,
  "prerelease": false,
  "assets": [
    {"name": "WarframeRelicDB.exe", "size": %d, "browser_download_url": %q}
  ]
}`, tag, tag, tag, len(payload), base+"/dl")
		// %%s 只是为了在原始字符串里留一个换行，这里补上
		_, _ = io.WriteString(w, strings.Replace(body, "%%s", "\n", 1))
	})
	mux.HandleFunc("/dl", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	})

	srv := httptest.NewServer(mux)
	base = srv.URL
	t.Cleanup(srv.Close)

	return &updater.Client{
		BaseURL:   srv.URL,
		Owner:     "hllshiro",
		Repo:      "warframe-relicdb",
		HTTP:      srv.Client(),
		UserAgent: "test",
	}
}

func TestCheckUpdateReportsNewerRelease(t *testing.T) {
	api := app.NewAPI(newRealStore(t), nil,
		app.WithVersion("2.5.0"),
		app.WithUpdateClient(updateClient(t, "v9.9.9", []byte("MZfake"))),
	)

	info, err := api.CheckUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckUpdate 报错：%v", err)
	}
	if !info.Available || info.Latest != "9.9.9" || info.Current != "2.5.0" {
		t.Errorf("结果不对：%+v", info)
	}
	if info.PageURL == "" || !strings.Contains(info.Notes, "新增") || info.Size == 0 {
		t.Errorf("发布说明/发布页/体积没取到：%+v", info)
	}
}

func TestCheckUpdateWhenAlreadyLatest(t *testing.T) {
	api := app.NewAPI(newRealStore(t), nil,
		app.WithVersion("2.5.0"),
		app.WithUpdateClient(updateClient(t, "v2.5.0", []byte("MZfake"))),
	)

	info, err := api.CheckUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckUpdate 报错：%v", err)
	}
	if info.Available {
		t.Errorf("同版本不该报可用：%+v", info)
	}
	if info.Latest != "2.5.0" {
		t.Errorf("Latest 仍应是远端版本号，实际 %q", info.Latest)
	}
}

// 一键更新：下载 → 换掉自己 → 调起新进程 → 退出。
// 测试里把「退出」换成空函数，不真的杀进程。
func TestApplyUpdateSwapsExeAndRelaunches(t *testing.T) {
	payload := []byte("MZnew-build")
	ds, _ := newStoreWithUserDir(t)

	dir := t.TempDir()
	target := filepath.Join(dir, "WarframeRelicDB.exe")
	if err := os.WriteFile(target, []byte("old-build"), 0o755); err != nil {
		t.Fatal(err)
	}

	relaunched := ""
	api := app.NewAPI(ds, nil,
		app.WithVersion("2.5.0"),
		app.WithUpdateClient(updateClient(t, "v9.9.9", payload)),
		app.WithExePath(target),
		app.WithRelaunch(func(exe string) error {
			relaunched = exe
			return nil
		}),
		app.WithQuit(func() {}),
	)

	res, err := api.ApplyUpdate(context.Background())
	if err != nil {
		t.Fatalf("ApplyUpdate 报错：%v", err)
	}
	if !res.Applied {
		t.Fatalf("应报告已更新：%+v", res)
	}
	if relaunched != target {
		t.Errorf("应调起 %s，实际 %q", target, relaunched)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("读替换后的 exe 失败：%v", err)
	}
	if string(got) != string(payload) {
		t.Errorf("exe 没被换成新版本：%q", got)
	}
	// 旧的 exe 改名让位到 .old，下次启动由 CleanupOldExe 删掉
	prev, err := os.ReadFile(target + ".old")
	if err != nil {
		t.Fatalf("旧 exe 应改名为 .old：%v", err)
	}
	if string(prev) != "old-build" {
		t.Errorf(".old 里应是旧版本内容，实际 %q", prev)
	}

	entries, err := os.ReadDir(filepath.Join(ds.UserDataDir(), "update"))
	if err != nil {
		t.Fatalf("读下载目录失败：%v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Errorf("残留了临时文件 %s", e.Name())
		}
	}
}

// 没有更新时 ApplyUpdate 不下载、不重启，只回一句「已是最新」。
func TestApplyUpdateNoopWhenLatest(t *testing.T) {
	ds, _ := newStoreWithUserDir(t)
	api := app.NewAPI(ds, nil,
		app.WithVersion("2.5.0"),
		app.WithUpdateClient(updateClient(t, "v2.5.0", []byte("MZfake"))),
		app.WithRelaunch(func(string) error {
			t.Error("没有更新时不该重启")
			return nil
		}),
	)

	res, err := api.ApplyUpdate(context.Background())
	if err != nil {
		t.Fatalf("ApplyUpdate 报错：%v", err)
	}
	if res.Applied || !strings.Contains(res.Message, "最新") {
		t.Errorf("应报告已是最新：%+v", res)
	}
	if _, err := os.Stat(filepath.Join(ds.UserDataDir(), "update")); err == nil {
		t.Error("没有更新时不该创建下载目录")
	}
}
