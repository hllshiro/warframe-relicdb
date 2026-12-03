package dataset

import (
	"testing"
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

// TestVersionsIgnoresUserDir 固定一条契约：versions.json 只读内嵌副本，
// 用户目录里的 relics.json 再新也不影响它（本任务不做版本文件覆盖）。
func TestVersionsIgnoresUserDir(t *testing.T) {
	userDir := t.TempDir()
	writeUserRelics(t, userDir, "2099-01-01T00:00:00.000Z", "")

	s, err := NewStore(newRealFS(t), userDir)
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	if s.Status().Source != "user" {
		t.Fatalf("Source = %q，想要 user（前置条件不成立）", s.Status().Source)
	}
	v, err := s.Versions()
	if err != nil {
		t.Fatalf("Versions 失败：%v", err)
	}
	if got := len(v.Items); got != 162 {
		t.Errorf("len(Items) = %d，想要 162（应始终来自内嵌 versions.json）", got)
	}
}
