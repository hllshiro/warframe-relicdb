package pipeline

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWriteJSONAtomicOnFailure 钉住原子写：失败时既有文件不变、没有 .tmp 残留。
func TestWriteJSONAtomicOnFailure(t *testing.T) {
	dir := t.TempDir()

	// 目录里预置一份旧的 relics.json —— 任何失败的写入都不许动它。
	existing := filepath.Join(dir, "relics.json")
	original := []byte(`{"keep":true}`)
	if err := os.WriteFile(existing, original, 0o644); err != nil {
		t.Fatalf("预置 relics.json 失败：%v", err)
	}

	// 失败方式一：目标是已存在的目录，Rename 一定失败，此时 .tmp 已经写完。
	target := filepath.Join(dir, "blocked")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatalf("创建目录失败：%v", err)
	}
	if err := writeJSON(target, map[string]any{"broken": true}); err == nil {
		t.Fatal("writeJSON 写入已存在的目录应当失败，实际成功")
	}
	if _, err := os.Stat(target + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("失败的写入残留了临时文件 %s.tmp", target)
	}
	got, err := os.ReadFile(existing)
	if err != nil {
		t.Fatalf("读取预置 relics.json 失败：%v", err)
	}
	if string(got) != string(original) {
		t.Fatalf("失败的写入改动了既有文件：%q", got)
	}

	// 失败方式二：值无法序列化（channel），连 .tmp 都不应创建。
	if err := writeJSON(existing, make(chan int)); err == nil {
		t.Fatal("writeJSON 序列化 channel 应当失败，实际成功")
	}
	got, err = os.ReadFile(existing)
	if err != nil {
		t.Fatalf("读取预置 relics.json 失败：%v", err)
	}
	if string(got) != string(original) {
		t.Fatalf("序列化失败的写入改动了既有文件：%q", got)
	}
	if _, err := os.Stat(existing + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("序列化失败残留了临时文件 %s.tmp", existing)
	}

	// 成功路径：正常写入、覆盖旧内容，且不留 .tmp。
	if err := writeJSON(existing, map[string]any{"ok": true, "count": 3}); err != nil {
		t.Fatalf("正常写入失败：%v", err)
	}
	got, err = os.ReadFile(existing)
	if err != nil {
		t.Fatalf("读取写入结果失败：%v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(got, &decoded); err != nil {
		t.Fatalf("写入结果不是合法 JSON：%v", err)
	}
	if decoded["ok"] != true || decoded["count"] != float64(3) {
		t.Fatalf("写入结果内容不对：%v", decoded)
	}
	if strings.HasSuffix(string(got), "\n") {
		t.Fatalf("写入结果不应带结尾换行：%q", got)
	}
	if _, err := os.Stat(existing + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("成功的写入残留了临时文件 %s.tmp", existing)
	}
}

// TestLoadRawRejectsEmptyModule 要求空表被当成格式变化报错，且错误里点名文件路径。
func TestLoadRawRejectsEmptyModule(t *testing.T) {
	dir := t.TempDir()
	writeModuleFile(t, dir, "void-data.lua", "return {}\n")
	writeModuleFile(t, dir, "drops-data.lua", "local DropData = {\n  Containers = {\n    A = {}\n  }\n}\nreturn DropData\n")
	writeModuleFile(t, dir, "missions-data.lua", "local MissionData = {\n  MissionDetails = {\n  }\n}\nreturn MissionData\n")

	_, err := LoadRaw(dir)
	if err == nil {
		t.Fatal("空表模块应当报错，实际成功")
	}
	wantPath := filepath.Join(dir, "void-data.lua")
	if !strings.Contains(err.Error(), wantPath) {
		t.Errorf("错误信息未点名文件路径 %q：%v", wantPath, err)
	}
	if !strings.Contains(err.Error(), "模块格式可能变了") {
		t.Errorf("错误信息缺少「模块格式可能变了」：%v", err)
	}
}

// TestLoadRawRejectsMissingFile 缺文件时报错并点名路径。
func TestLoadRawRejectsMissingFile(t *testing.T) {
	dir := t.TempDir()
	_, err := LoadRaw(dir)
	if err == nil {
		t.Fatal("缺文件应当报错，实际成功")
	}
	if !strings.Contains(err.Error(), "void-data.lua") {
		t.Errorf("错误信息未点名缺失文件 void-data.lua：%v", err)
	}
}

// TestLoadRawRejectsBrokenSyntax 语法错误要带上是哪个文件。
func TestLoadRawRejectsBrokenSyntax(t *testing.T) {
	dir := t.TempDir()
	writeModuleFile(t, dir, "void-data.lua", "local RelicData = {\nreturn\n")
	writeModuleFile(t, dir, "drops-data.lua", "return { Missions = {} }\n")
	writeModuleFile(t, dir, "missions-data.lua", "return { MissionDetails = {} }\n")

	_, err := LoadRaw(dir)
	if err == nil {
		t.Fatal("语法错误应当报错，实际成功")
	}
	if !strings.Contains(err.Error(), "void-data.lua") {
		t.Errorf("错误信息未点名出错文件 void-data.lua：%v", err)
	}
}

// roundTripFunc 让测试用假 Transport 接管 FetchModule 的 HTTP 请求，
// 不必真的访问 wiki，也就能稳定验证 URL/UA/HTML 拦截。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// withFakeWiki 把 moduleHTTPClient 换成假 Transport，测试结束自动还原。
func withFakeWiki(t *testing.T, fn func(*http.Request) (*http.Response, error)) {
	t.Helper()
	original := moduleHTTPClient.Transport
	moduleHTTPClient.Transport = roundTripFunc(fn)
	t.Cleanup(func() { moduleHTTPClient.Transport = original })
}

// TestFetchModuleHTMLIsRejected 拦住 wiki 的 200 + HTML 响应。
func TestFetchModuleHTMLIsRejected(t *testing.T) {
	var gotURL, gotUA string
	withFakeWiki(t, func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		gotUA = r.Header.Get("User-Agent")
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("<!DOCTYPE html><html><body>页面不存在</body></html>")),
		}, nil
	})

	if _, err := FetchModule(context.Background(), "Void"); err == nil {
		t.Fatal("返回 HTML 时 FetchModule 应当报错，实际成功")
	} else if !strings.Contains(err.Error(), "HTML") {
		t.Errorf("错误信息应说明拿到的是 HTML：%v", err)
	}
	wantURL := "https://wiki.warframe.com/index.php?title=Module%3AVoid%2Fdata&action=raw"
	if gotURL != wantURL {
		t.Errorf("请求 URL = %q，期望 %q", gotURL, wantURL)
	}
	if gotUA != wikiUserAgent {
		t.Errorf("User-Agent = %q，期望 %q", gotUA, wikiUserAgent)
	}
}

// TestFetchModuleAcceptsFullPageName 传完整页面名时不应重复加前缀。
func TestFetchModuleAcceptsFullPageName(t *testing.T) {
	var gotURL string
	withFakeWiki(t, func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("local DropData = {}\nreturn DropData\n")),
		}, nil
	})

	if _, err := FetchModule(context.Background(), "Module:Void/data"); err != nil {
		t.Fatalf("FetchModule 失败：%v", err)
	}
	wantURL := "https://wiki.warframe.com/index.php?title=Module%3AVoid%2Fdata&action=raw"
	if gotURL != wantURL {
		t.Errorf("请求 URL = %q，期望 %q", gotURL, wantURL)
	}
}

// TestFetchModuleRejectsNon200 非 200 直接报错，不把错误页当模块原文。
func TestFetchModuleRejectsNon200(t *testing.T) {
	withFakeWiki(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Status:     "404 Not Found",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("not found")),
		}, nil
	})

	if _, err := FetchModule(context.Background(), "Void"); err == nil {
		t.Fatal("HTTP 404 时应当报错，实际成功")
	}
}

func writeModuleFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("写入 %s 失败：%v", name, err)
	}
}
