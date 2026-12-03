package dataset

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestVersions(t *testing.T) {
	s := newRealStore(t)
	v, err := s.Versions()
	if err != nil {
		t.Fatalf("Versions 失败：%v", err)
	}
	if v == nil {
		t.Fatal("Versions 返回 nil")
	}
	// matched=162，不是 total=176：14 个物品在 wiki 数据模块里没有发布版本。
	if got := len(v.Items); got != 162 {
		t.Errorf("len(Items) = %d，想要 162", got)
	}
	if v.Meta.Matched != 162 {
		t.Errorf("Meta.Matched = %d，想要 162", v.Meta.Matched)
	}
	if v.Meta.Total != 176 {
		t.Errorf("Meta.Total = %d，想要 176", v.Meta.Total)
	}
	if got := len(v.Meta.Unmatched); got != 14 {
		t.Errorf("len(Meta.Unmatched) = %d，想要 14", got)
	}
	if v.Meta.GeneratedAt == "" {
		t.Error("Meta.GeneratedAt 为空")
	}
	if len(v.Meta.ByVersion) == 0 {
		t.Error("Meta.ByVersion 为空")
	}
	entry, ok := v.Items["Ash Prime"]
	if !ok {
		t.Fatal("Items 里没有 \"Ash Prime\"")
	}
	if entry.Version != "16.11" {
		t.Errorf("Ash Prime 的 Version = %q，想要 16.11", entry.Version)
	}
	if entry.Kind != "战甲" {
		t.Errorf("Ash Prime 的 Kind = %q，想要 战甲", entry.Kind)
	}
}

// writeUserVersions 复制真实 versions.json 到 <userDir>/data/versions.json，
// 改写 meta.generatedAt，并插入一条哨兵条目，用来区分用户文件与内嵌文件。
func writeUserVersions(t *testing.T, userDir, stamp string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(realData(t), "versions.json"))
	if err != nil {
		t.Fatalf("读取真实 versions.json 失败：%v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("解析真实 versions.json 失败：%v", err)
	}
	doc["meta"].(map[string]any)["generatedAt"] = stamp
	doc["items"].(map[string]any)["Sentinel Prime"] = map[string]any{
		"version": "99",
		"kind":    "战甲",
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("序列化用户 versions.json 失败：%v", err)
	}
	dir := filepath.Join(userDir, "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建用户 data 目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "versions.json"), out, 0o644); err != nil {
		t.Fatalf("写入用户 versions.json 失败：%v", err)
	}
}

// TestVersionsUsesUserDirWhenNewer 钉住 R39：用户版本索引比内嵌新时覆盖内嵌，
// 与遗物数据同一套规则（原名 TestVersionsIgnoresUserDir，Task 3 钉的是旧契约）。
func TestVersionsUsesUserDirWhenNewer(t *testing.T) {
	userDir := t.TempDir()
	writeUserVersions(t, userDir, "2099-01-01T00:00:00.000Z")

	s, err := NewStore(newRealFS(t), userDir)
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	v, err := s.Versions()
	if err != nil {
		t.Fatalf("Versions 失败：%v", err)
	}
	if got := len(v.Items); got != 163 {
		t.Errorf("len(Items) = %d，想要 163（用户文件多一条哨兵条目）", got)
	}
	if _, ok := v.Items["Sentinel Prime"]; !ok {
		t.Error("Items 里没有 Sentinel Prime：用户 versions.json 没有被采用")
	}
	if v.Meta.GeneratedAt != "2099-01-01T00:00:00.000Z" {
		t.Errorf("Meta.GeneratedAt = %q，想要用户文件的时间戳", v.Meta.GeneratedAt)
	}
}

// TestVersionsIgnoresOlderUserFile 是 R41 要求保留的另一半：用户文件更旧时被忽略。
func TestVersionsIgnoresOlderUserFile(t *testing.T) {
	userDir := t.TempDir()
	writeUserVersions(t, userDir, "2000-01-01T00:00:00.000Z")

	s, err := NewStore(newRealFS(t), userDir)
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	v, err := s.Versions()
	if err != nil {
		t.Fatalf("Versions 失败：%v", err)
	}
	if got := len(v.Items); got != 162 {
		t.Errorf("len(Items) = %d，想要 162（应回退内嵌 versions.json）", got)
	}
	if _, ok := v.Items["Sentinel Prime"]; ok {
		t.Error("Items 里出现了 Sentinel Prime：更旧的用户文件不应被采用")
	}
	if v.Meta.GeneratedAt == "2000-01-01T00:00:00.000Z" {
		t.Error("Meta.GeneratedAt 用了更旧用户文件的时间戳")
	}
}

// TestVersionsFallsBackOnCorruptUserFile 与遗物数据一致：坏文件回退内嵌、不报错。
func TestVersionsFallsBackOnCorruptUserFile(t *testing.T) {
	userDir := t.TempDir()
	dir := filepath.Join(userDir, "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建用户 data 目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "versions.json"), []byte("{{{ 这不是 JSON"), 0o644); err != nil {
		t.Fatalf("写入坏 JSON 失败：%v", err)
	}

	s, err := NewStore(newRealFS(t), userDir)
	if err != nil {
		t.Fatalf("用户文件损坏时 NewStore 不应报错，实际：%v", err)
	}
	v, err := s.Versions()
	if err != nil {
		t.Fatalf("Versions 失败：%v", err)
	}
	if got := len(v.Items); got != 162 {
		t.Errorf("len(Items) = %d，想要 162（回退内嵌）", got)
	}
}

// TestVersionsReloadPicksUpUserFile 证明同步写盘后 Reload 能立刻用上用户版本索引。
func TestVersionsReloadPicksUpUserFile(t *testing.T) {
	userDir := t.TempDir()
	s, err := NewStore(newRealFS(t), userDir)
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	if v, err := s.Versions(); err != nil || len(v.Items) != 162 {
		t.Fatalf("初次加载版本索引异常：items=%d err=%v", len(v.Items), err)
	}

	writeUserVersions(t, userDir, "2099-01-01T00:00:00.000Z")
	if err := s.Reload(); err != nil {
		t.Fatalf("Reload 失败：%v", err)
	}
	v, err := s.Versions()
	if err != nil {
		t.Fatalf("Reload 后 Versions 失败：%v", err)
	}
	if got := len(v.Items); got != 163 {
		t.Errorf("Reload 后 len(Items) = %d，想要 163（用上新写的用户文件）", got)
	}
}

// TestReloadKeepsRelicsWhenVersionsMissing 钉住「不要把另一份也丢掉」：内嵌
// versions.json 读失败时，遗物数据照常生效，上一份版本索引保留，Reload 返回错误。
func TestReloadKeepsRelicsWhenVersionsMissing(t *testing.T) {
	relics, err := os.ReadFile(filepath.Join(realData(t), "relics.json"))
	if err != nil {
		t.Fatalf("读取真实 relics.json 失败：%v", err)
	}
	versions, err := os.ReadFile(filepath.Join(realData(t), "versions.json"))
	if err != nil {
		t.Fatalf("读取真实 versions.json 失败：%v", err)
	}
	fsys := fstest.MapFS{
		"relics.json":   {Data: relics},
		"versions.json": {Data: versions},
	}
	s, err := NewStore(fsys, "")
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	beforeRev := s.Revision()

	delete(fsys, "versions.json")
	err = s.Reload()
	if err == nil {
		t.Fatal("内嵌 versions.json 缺失时 Reload 应报错，实际返回 nil")
	}
	if !strings.Contains(err.Error(), "版本索引") {
		t.Errorf("错误 = %q，期望提到版本索引", err)
	}
	if got := s.Revision(); got != beforeRev+1 {
		t.Errorf("Revision = %d，期望 %d（遗物数据仍应重新加载）", got, beforeRev+1)
	}
	if d := s.Dataset(); d == nil || len(d.Relics) != 800 {
		t.Fatalf("遗物数据没有生效：Dataset=%v", d)
	}
	v, verr := s.Versions()
	if verr != nil {
		t.Fatalf("版本索引应保留上一份，实际报错：%v", verr)
	}
	if got := len(v.Items); got != 162 {
		t.Errorf("保留的版本索引 len(Items) = %d，想要 162", got)
	}
}
