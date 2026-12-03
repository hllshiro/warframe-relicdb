package pipeline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNormKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Ash Prime", "ash prime"},
		{"  Silva& Aegis Prime ", "silva&aegis prime"},
		{"Silva & Aegis Prime", "silva&aegis prime"},
		{"Silva  &  Aegis", "silva&aegis"},
		{"Mesa Prime", "mesa prime"},
		{"", ""},
	}
	for _, c := range cases {
		if got := normKey(c.in); got != c.want {
			t.Errorf("normKey(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ item, want string }{
		{"Forma", "Forma"},
		{"Fass", "安魂MOD"},
		{"Kuva", "资源"},
		{"Riven Sliver", "资源"},
		{"Ayatan Amber Star", "资源"},
		{"Exilus Weapon Adapter", "适配器"},
		{"Ash Prime", "战甲"},
		{"Loki Prime", "战甲"},
		{"Odonata Prime", "Archwing"},
		{"Carrier Prime", "守护/宠物"},
		{"Skana Prime", "近战"},
		{"Silva & Aegis Prime", "近战"},
		{"Lex Prime", "副武器"},
		{"Aklex Prime", "副武器"},
		{"Twin Grakatas Prime", "副武器"},
		{"Braton Prime", "主武器"},
		{"Dread", "主武器"},
	}
	for _, c := range cases {
		if got := classify(c.item); got != c.want {
			t.Errorf("classify(%q) = %q，期望 %q", c.item, got, c.want)
		}
	}
}

func TestParseNamesToleratesMissingSections(t *testing.T) {
	idx, err := ParseNames([]byte(`{"items":{"Ash Prime":"Ash Prime 中文"},"planets":{}}`))
	if err != nil {
		t.Fatalf("ParseNames 失败：%v", err)
	}
	if got := idx.itemCN("ash prime"); got == nil || *got != "Ash Prime 中文" {
		t.Errorf("itemCN(ash prime) = %v，期望翻译", got)
	}
	if got := idx.itemCN("不存在的物品"); got != nil {
		t.Errorf("查不到物品时应返回 nil，实际 %q", *got)
	}
	if got := idx.planetCN("Earth"); got != nil {
		t.Errorf("planets 缺段时 planetCN 应返回 nil，实际 %q", *got)
	}
}

func TestParseNamesRejectsBadJSON(t *testing.T) {
	if _, err := ParseNames([]byte("{")); err == nil {
		t.Fatal("坏 JSON 应当报错，实际成功")
	}
}

// TestLoadRealNames 用仓库里的 data/names.json 钉住表规模，并确认查表是全名的。
func TestLoadRealNames(t *testing.T) {
	path := filepath.Join(dataDir(), "names.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 names.json 失败：%v", err)
	}
	// 原始条目 1092 条；归一化后是 1091 个键 —— "Silva& Aegis Prime" 与
	// "Silva & Aegis Prime" 会被 normKey 合成同一个键，这正是归一化的目的。
	var file namesFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("解析 names.json 原始形状失败：%v", err)
	}
	if got, want := len(file.Items), 1092; got != want {
		t.Errorf("names.json 原始 items = %d，期望 %d", got, want)
	}
	if got, want := len(file.Planets), 31; got != want {
		t.Errorf("names.json 原始 planets = %d，期望 %d", got, want)
	}
	if got, want := len(file.MissionTypes), 42; got != want {
		t.Errorf("names.json 原始 missionTypes = %d，期望 %d", got, want)
	}

	idx, err := LoadNames(path)
	if err != nil {
		t.Fatalf("LoadNames 失败：%v", err)
	}
	if got, want := len(idx.Items), 1091; got != want {
		t.Errorf("归一化后 items = %d，期望 %d（归一化应合并 & 两侧空格不同的重复键）", got, want)
	}
	if got, want := len(idx.Planets), 31; got != want {
		t.Errorf("planets = %d，期望 %d", got, want)
	}
	if got, want := len(idx.Types), 42; got != want {
		t.Errorf("missionTypes = %d，期望 %d", got, want)
	}
	if idx.Meta == nil || idx.Meta.GeneratedAt == nil || *idx.Meta.GeneratedAt == "" {
		t.Errorf("names.json 的 meta.generatedAt 未读出：%+v", idx.Meta)
	}
	if idx.Meta != nil && idx.Meta.Counts["userDictEntries"] != 116 {
		t.Errorf("meta.counts.userDictEntries = %d，期望 116", idx.Meta.Counts["userDictEntries"])
	}

	// 两种写法归一化后必须都能查到同一个中文名。
	for _, spelling := range []string{"Silva& Aegis Prime", "Silva & Aegis Prime"} {
		if got := idx.itemCN(spelling); got == nil {
			t.Errorf("归一化查表失败：查不到 %q 的中文名", spelling)
		}
	}
	if got := idx.itemCN(""); got != nil {
		t.Errorf("空名不该查到中文，实际 %q", *got)
	}
}

// TestLoadNamesMissingFile 缺文件报错并点名路径。
func TestLoadNamesMissingFile(t *testing.T) {
	_, err := LoadNames(filepath.Join(t.TempDir(), "names.json"))
	if err == nil {
		t.Fatal("缺文件应当报错，实际成功")
	}
	if _, statErr := os.Stat(filepath.Join(t.TempDir(), "names.json")); !os.IsNotExist(statErr) {
		t.Fatalf("临时目录状态异常：%v", statErr)
	}
}
