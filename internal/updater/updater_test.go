package updater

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
	"time"
)

// gitHubRelease 构造一份最小可用的 GitHub release JSON。
func gitHubRelease(tag, assetName string, size int64) string {
	body := "本次更新：\n- 修了 A\n- 加了 B\n"
	return `{
  "tag_name": "` + tag + `",
  "name": "Warframe 资料库 ` + tag + `",
  "body": ` + quoteJSON(body) + `,
  "html_url": "https://github.com/hllshiro/warframe-relicdb/releases/tag/` + tag + `",
  "draft": false,
  "prerelease": false,
  "assets": [
    {"name": "notes.txt", "size": 3, "browser_download_url": "https://example.com/notes.txt"},
    {"name": "` + assetName + `", "size": ` + itoa(size) + `, "browser_download_url": "https://example.com/dl/` + assetName + `"}
  ]
}`
}

func quoteJSON(s string) string {
	// 测试里只需要转义换行与引号
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return `"` + s + `"`
}

func itoa(n int64) string {
	return fmt.Sprintf("%d", n)
}

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{
		BaseURL:   srv.URL,
		Owner:     "hllshiro",
		Repo:      "warframe-relicdb",
		HTTP:      srv.Client(),
		UserAgent: "test",
	}
}

func TestLatestReadsReleaseAndAsset(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/hllshiro/warframe-relicdb/releases/latest" {
			t.Errorf("请求路径不对：%s", r.URL.Path)
		}
		if got := r.Header.Get("User-Agent"); got != "test" {
			t.Errorf("User-Agent = %q，想要 test", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, gitHubRelease("v2.5.0", AssetName, 12345))
	})

	rel, err := client.Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest 报错：%v", err)
	}
	if rel.Version != "2.5.0" || rel.Tag != "v2.5.0" {
		t.Errorf("版本解析不对：version=%q tag=%q", rel.Version, rel.Tag)
	}
	if rel.AssetURL != "https://example.com/dl/"+AssetName || rel.AssetSize != 12345 {
		t.Errorf("资产挑错：url=%q size=%d", rel.AssetURL, rel.AssetSize)
	}
	if !strings.Contains(rel.Notes, "修了 A") {
		t.Errorf("发布说明没取到：%q", rel.Notes)
	}
	if !strings.Contains(rel.PageURL, "/releases/tag/v2.5.0") {
		t.Errorf("发布页地址不对：%q", rel.PageURL)
	}
}

func TestLatestFallsBackToAnyExe(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		body := `{"tag_name":"v3.0.0","html_url":"","assets":[{"name":"WarframeRelicDB-v3.0.0.exe","size":7,"browser_download_url":"https://example.com/x.exe"}]}`
		_, _ = io.WriteString(w, body)
	})
	rel, err := client.Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest 报错：%v", err)
	}
	if rel.AssetURL != "https://example.com/x.exe" {
		t.Errorf("资产名为变体时应退回第一个 exe，实际 %q", rel.AssetURL)
	}
	if rel.PageURL == "" {
		t.Error("html_url 为空时应退回仓库发布页")
	}
}

func TestLatestStatusErrors(t *testing.T) {
	cases := []struct {
		status int
		want   string
	}{
		{http.StatusNotFound, "还没有发布任何版本"},
		{http.StatusForbidden, "暂时限制了查询"},
		{http.StatusTooManyRequests, "暂时限制了查询"},
		{http.StatusInternalServerError, "查询更新失败"},
	}
	for _, tc := range cases {
		client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, `{"message":"boom"}`)
		})
		_, err := client.Latest(context.Background())
		if err == nil {
			t.Fatalf("HTTP %d 应该报错", tc.status)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("HTTP %d 的错误文案应有 %q，实际 %q", tc.status, tc.want, err.Error())
		}
	}
}

func TestLatestNetworkErrorMentionsManualDownload(t *testing.T) {
	client := &Client{
		BaseURL: "http://127.0.0.1:1",
		HTTP:    &http.Client{Timeout: 500 * time.Millisecond},
	}
	_, err := client.Latest(context.Background())
	if err == nil {
		t.Fatal("连不上时应该报错")
	}
	if !strings.Contains(err.Error(), "手动") {
		t.Errorf("错误里要给出手动下载的出口，实际 %q", err.Error())
	}
}

func TestParseTag(t *testing.T) {
	cases := map[string]string{
		"v2.5.0":        "2.5.0",
		"2.5.0":         "2.5.0",
		"V2.5":          "2.5",
		"v2.5.0-rc1":    "2.5.0",
		"  v1.0.0  ":    "1.0.0",
		"release-2.5.1": "2.5.1",
		"":              "",
	}
	for in, want := range cases {
		if got := ParseTag(in); got != want {
			t.Errorf("ParseTag(%q) = %q，想要 %q", in, got, want)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2.5.0", "2.5.0", 0},
		{"2.5", "2.5.0", 0},
		{"2.4.0", "2.5.0", -1},
		{"2.5.1", "2.5.0", 1},
		{"2.10.0", "2.9.0", 1},
		{"1.0.0", "1.0.0-rc1", 1},
		{"1.0.0-rc1", "1.0.0-rc2", -1},
		{"", "0.0.1", -1},
		{"999999999999999999999", "2", 1}, // 超长数字段按字典序也不该崩
	}
	for _, tc := range cases {
		if got := Compare(tc.a, tc.b); got != tc.want {
			t.Errorf("Compare(%q,%q) = %d，想要 %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckUpdateAvailable(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, gitHubRelease("v9.9.9", AssetName, 42))
	})
	latest, err := client.Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest 报错：%v", err)
	}
	if Compare("2.5.0", latest.Version) >= 0 {
		t.Fatalf("2.5.0 应比 %s 旧", latest.Version)
	}
	if Compare(latest.Version, "2.5.0") <= 0 {
		t.Fatalf("%s 应比 2.5.0 新", latest.Version)
	}
}

// 下载与替换：用一个假的「exe」文件验证字节校验、临时文件清理与原子改名。
//
// 载荷以 MZ 开头：真实的 exe 一定是这样，Download 也靠它挡住代理返回的 HTML。
func TestDownloadAndSwap(t *testing.T) {
	payload := []byte("MZnew-exe-bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "WarframeRelicDB.exe")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "update", "WarframeRelicDB.exe")

	size, err := Download(context.Background(), srv.Client(), srv.URL, dest, int64(len(payload)))
	if err != nil {
		t.Fatalf("Download 报错：%v", err)
	}
	if size != int64(len(payload)) {
		t.Errorf("下载 %d 字节，想要 %d", size, len(payload))
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("读下载结果失败：%v", err)
	}
	if string(got) != string(payload) {
		t.Errorf("下载内容不对：%q", got)
	}
	// 残留的 .part 必须清掉
	if entries, _ := os.ReadDir(filepath.Join(dir, "update")); len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("update/ 里应只剩成品，实际 %v", names)
	}
}

func TestDownloadRejectsWrongSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "short")
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "x.exe")
	if _, err := Download(context.Background(), srv.Client(), srv.URL, dest, 999); err == nil {
		t.Fatal("大小对不上时应报错")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Error("大小对不上时不能留下成品文件")
	}
}

// 代理或防火墙可能把下载换成 HTML 页面，这时必须报错而不是把网页当 exe 装上去。
func TestDownloadRejectsNonExe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<html>blocked</html>")
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "x.exe")
	_, err := Download(context.Background(), srv.Client(), srv.URL, dest, 0)
	if err == nil {
		t.Fatal("下载到 HTML 时应报错")
	}
	if !strings.Contains(err.Error(), "MZ") {
		t.Errorf("错误里应说明不是 exe，实际 %q", err.Error())
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Error("不是 exe 时不能留下成品文件")
	}
}

func TestSwapAndCleanup(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "WarframeRelicDB.exe")
	newFile := filepath.Join(dir, "update", "WarframeRelicDB.exe")
	if err := os.MkdirAll(filepath.Dir(newFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newFile, []byte("fresh"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 模拟「已有一个上次留下的 .old」
	stale := target + ".old"
	if err := os.WriteFile(stale, []byte("older"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := Swap(target, newFile); err != nil {
		t.Fatalf("Swap 报错：%v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("读主文件失败：%v", err)
	}
	if string(got) != "fresh" {
		t.Errorf("主文件没被换成新版：%q", got)
	}
	// 换下来的旧 exe 会以 .old 留在原处：Windows 上正在运行的 exe 只能改名不能覆盖，
	// 而改名的目标不能已存在，所以 Swap 先清掉遗留的 .old、再把当前 exe 顶上去。
	prev, err := os.ReadFile(stale)
	if err != nil {
		t.Fatalf("旧版本应被改名成 .old 而不是删掉：%v", err)
	}
	if string(prev) != "old" {
		t.Errorf(".old 里应是上一版内容，实际 %q", prev)
	}
	// 下次启动时清掉它。
	if err := CleanupOld(target); err != nil {
		t.Fatalf("CleanupOld 报错：%v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("CleanupOld 应删掉 .old")
	}
	// 没有 .old 时再清一次也不能报错。
	if err := CleanupOld(target); err != nil {
		t.Errorf("没有 .old 时 CleanupOld 不该报错：%v", err)
	}
}

// TestDownloaderIgnoresSlowPeer 钉住超时设置的区别：整体超时会在读完响应体前
// 掐断下载，而 Downloader() 只设分段超时，「慢」不再算失败。
func TestDownloaderIgnoresSlowPeer(t *testing.T) {
	payload := make([]byte, 256*1024)
	for i := range payload {
		payload[i] = byte('a' + i%26)
	}
	payload[0], payload[1] = 'M', 'Z'
	// 慢对端：分四批发，每批之间歇 80ms，总共约 320ms。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		flusher, _ := w.(http.Flusher)
		quarter := len(payload) / 4
		for i := 0; i < 4; i++ {
			_, _ = w.Write(payload[i*quarter : (i+1)*quarter])
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(80 * time.Millisecond)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	// 旧代码用的就是 10 秒整体超时的客户端；这里缩到 40ms 复现同一个失败。
	fast := &http.Client{Timeout: 40 * time.Millisecond}
	badDest := filepath.Join(dir, "bad.exe")
	if _, err := Download(context.Background(), fast, srv.URL, badDest, int64(len(payload))); err == nil {
		t.Fatal("40 毫秒整体超时的客户端应该下载失败")
	} else if !strings.Contains(err.Error(), "超时") {
		t.Fatalf("超时应被翻译成中文提示，得到：%v", err)
	}
	if _, err := os.Stat(badDest); !os.IsNotExist(err) {
		t.Fatal("下载失败后不应留下正式文件")
	}

	// 换成 Downloader()（不设整体超时）就该成功。
	dest := filepath.Join(dir, "app.exe")
	got, err := Download(context.Background(), NewClient().Downloader(), srv.URL, dest, int64(len(payload)))
	if err != nil {
		t.Fatalf("慢速对端在 Downloader() 下应能下完，得到：%v", err)
	}
	if got != int64(len(payload)) {
		t.Fatalf("写入字节数 = %d，期望 %d", got, len(payload))
	}
}

// TestDownloadInterruptReportsProgress 断在对端半途关闭时，错误里要带上已写入的字节数。
func TestDownloadInterruptReportsProgress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			return
		}
		// 声明 200 字节，只发 100 字节就断开。
		_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 200\r\n\r\n")
		_, _ = buf.WriteString(strings.Repeat("x", 100))
		_ = buf.Flush()
		_ = conn.Close()
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "app.exe")
	_, err := Download(context.Background(), NewClient().Downloader(), srv.URL, dest, 200)
	if err == nil {
		t.Fatal("半途断开应报错")
	}
	if !strings.Contains(err.Error(), "已写入") {
		t.Fatalf("错误里应带上已写入的字节数，得到：%v", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatal("半途失败不应留下正式文件")
	}
}
