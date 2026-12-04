package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"warframe-relicdb/internal/app"
	"warframe-relicdb/internal/dataset"
)

// newStoreWithUserDir 用真实 data/ 建一个带用户目录的 Store（界面状态要落到那里）。
func newStoreWithUserDir(t *testing.T) (*dataset.Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := dataset.NewStore(os.DirFS(realData(t)), dir)
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	return s, dir
}

// TestChangelogReturnsInjectedText 断言 API.Changelog 只是把 main 传进来的原文透出去，
// 不做任何加工（解析在前端）。
func TestChangelogReturnsInjectedText(t *testing.T) {
	const md = "# Changelog\n\n## [9.9.9] - 2026-01-01\n\n### 新增\n\n- 一条\n"
	api := app.NewAPI(newRealStore(t), nil, app.WithChangelog(md))
	if got := api.Changelog(); got != md {
		t.Fatalf("Changelog() = %q，期望原样返回 %q", got, md)
	}
}

// TestUiStateFirstRunIsEmpty 断言没有 ui-state.json 时读出来是空状态且不报错。
func TestUiStateFirstRunIsEmpty(t *testing.T) {
	ds, _ := newStoreWithUserDir(t)
	st, err := app.NewAPI(ds, nil).UiState()
	if err != nil {
		t.Fatalf("UiState() 报错：%v", err)
	}
	if st.LastSeenVersion != "" {
		t.Fatalf("首次启动 LastSeenVersion 应为空，实际 %q", st.LastSeenVersion)
	}
}

// TestMarkVersionSeenRoundTrip 断言写入后能读回，且版本号取自 -ldflags 注入的 version。
func TestMarkVersionSeenRoundTrip(t *testing.T) {
	ds, dir := newStoreWithUserDir(t)
	api := app.NewAPI(ds, nil, app.WithVersion("2.3.0"))

	written, err := api.MarkVersionSeen()
	if err != nil {
		t.Fatalf("MarkVersionSeen() 报错：%v", err)
	}
	if written.LastSeenVersion != "2.3.0" {
		t.Fatalf("写回的版本是 %q，期望 2.3.0", written.LastSeenVersion)
	}

	path := filepath.Join(dir, "ui-state.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败：%v", path, err)
	}
	if !strings.Contains(string(data), `"lastSeenVersion": "2.3.0"`) {
		t.Fatalf("%s 内容不含预期字段：%s", path, data)
	}
	// 不能留下临时文件（WriteJSON 要先写 .tmp 再改名）。
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("写完后仍留着临时文件 %s.tmp", path)
	}

	st, err := api.UiState()
	if err != nil {
		t.Fatalf("UiState() 报错：%v", err)
	}
	if st.LastSeenVersion != "2.3.0" {
		t.Fatalf("读回的版本是 %q，期望 2.3.0", st.LastSeenVersion)
	}
}

// TestUiStateCorruptFileIsKeptAside 断言坏文件被改名留档、且按首次启动处理而不是让启动失败。
func TestUiStateCorruptFileIsKeptAside(t *testing.T) {
	ds, dir := newStoreWithUserDir(t)
	path := filepath.Join(dir, "ui-state.json")
	if err := os.WriteFile(path, []byte("{{{ 坏掉的字节"), 0o644); err != nil {
		t.Fatalf("准备坏文件失败：%v", err)
	}

	st, err := app.NewAPI(ds, nil).UiState()
	if err != nil {
		t.Fatalf("UiState() 不该因为坏文件报错：%v", err)
	}
	if st.LastSeenVersion != "" {
		t.Fatalf("坏文件应按首次启动处理，实际 %q", st.LastSeenVersion)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("坏文件应当被改名，原路径不应存在")
	}
	matches, err := filepath.Glob(path + ".corrupt-*")
	if err != nil {
		t.Fatalf("列留档文件失败：%v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("应当恰好留下一个 .corrupt-* 文件，实际 %d 个", len(matches))
	}
	if data, err := os.ReadFile(matches[0]); err != nil || string(data) != "{{{ 坏掉的字节" {
		t.Fatalf("留档内容不是原始坏字节：%q（err=%v）", data, err)
	}
}

// TestUiStateWithoutUserDir 断言用户目录不可写时不挡住启动：读返回空状态、写返回错误。
func TestUiStateWithoutUserDir(t *testing.T) {
	api := app.NewAPI(newRealStore(t), nil, app.WithVersion("2.3.0"))

	st, err := api.UiState()
	if err != nil {
		t.Fatalf("没有用户目录时 UiState 不该报错：%v", err)
	}
	if st.LastSeenVersion != "" {
		t.Fatalf("没有用户目录时应返回空状态，实际 %q", st.LastSeenVersion)
	}
	if _, err := api.MarkVersionSeen(); err == nil {
		t.Fatal("没有用户目录时 MarkVersionSeen 应当报错，让前端知道记不住")
	}
}
