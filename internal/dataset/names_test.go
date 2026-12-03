package dataset

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestNamesRealFile 用仓库里的 data/names.json 钉住 Names 的磁盘契约。
//
// 这些数字是 TS 产物（scripts/build-names.ts）的实测值，Go 侧不许改口径；
// 中文名管线的黄金测试（internal/pipeline/names_test.go 的 TestGoldenNames）
// 才是逐字段比对，这里只保证 dataset.Names 不会静默丢字段。
func TestNamesRealFile(t *testing.T) {
	path := filepath.Join("..", "..", "data", "names.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 names.json 失败：%v", err)
	}
	var n Names
	if err := json.Unmarshal(raw, &n); err != nil {
		t.Fatalf("解析 names.json 失败：%v", err)
	}

	if got, want := len(n.Items), 1092; got != want {
		t.Errorf("items = %d，期望 %d", got, want)
	}
	if got, want := len(n.FromUserDict), 116; got != want {
		t.Errorf("fromUserDict = %d，期望 %d", got, want)
	}
	if got, want := len(n.Planets), 31; got != want {
		t.Errorf("planets = %d，期望 %d", got, want)
	}
	if got, want := len(n.MissionTypes), 42; got != want {
		t.Errorf("missionTypes = %d，期望 %d", got, want)
	}
	if got, want := len(n.Nodes), 0; got != want {
		t.Errorf("nodes = %d，期望 %d（节点名保持英文）", got, want)
	}
	if got, want := len(n.Meta.Policy), 5; got != want {
		t.Errorf("meta.policy = %d 条，期望 %d", got, want)
	}
	if n.Meta.GeneratedAt == "" {
		t.Error("meta.generatedAt 为空")
	}
	if got, want := n.Meta.Sources.Items.FetchedAt, "2026-11-28"; got != want {
		t.Errorf("sources.items.fetchedAt = %q，期望 %q", got, want)
	}
	if got, want := n.Meta.Sources.DictCY.FetchedAt, "2026-11-22"; got != want {
		t.Errorf("sources.dictcy.fetchedAt = %q，期望 %q", got, want)
	}
	if got, want := n.Meta.Sources.PlanetsAndMissionTypes.FetchedAt, "2026-11-22"; got != want {
		t.Errorf("sources.planetsAndMissionTypes.fetchedAt = %q，期望 %q", got, want)
	}
	if got, want := n.Meta.Sources.Items.Entries, 116; got != want {
		t.Errorf("sources.items.entries = %d，期望 %d", got, want)
	}
	if got, want := n.Meta.Sources.DictCY.Rows, 1186; got != want {
		t.Errorf("sources.dictcy.rows = %d，期望 %d", got, want)
	}

	// items 的键是原始英文名：两个 Silva 写法都要在。
	for _, key := range []string{"Silva& Aegis Prime", "Silva & Aegis Prime"} {
		if _, ok := n.Items[key]; !ok {
			t.Errorf("items 缺少 %q", key)
		}
	}
}

// TestNamesCountsMap 钉住 relics.json 的 meta.nameSource.dictStats 复用结构。
func TestNamesCountsMap(t *testing.T) {
	c := NamesCounts{
		UserDictEntries:    1,
		DictRows:           2,
		ItemsWithCN:        3,
		ItemsFromUserDict:  4,
		ItemsFromDictCY:    5,
		ItemsSameAsEnglish: 6,
		ItemsSkipped:       7,
		Planets:            8,
		MissionTypes:       9,
		Nodes:              10,
	}
	got := c.Map()
	want := map[string]int{
		"userDictEntries":    1,
		"dictRows":           2,
		"itemsWithCN":        3,
		"itemsFromUserDict":  4,
		"itemsFromDictCY":    5,
		"itemsSameAsEnglish": 6,
		"itemsSkipped":       7,
		"planets":            8,
		"missionTypes":       9,
		"nodes":              10,
	}
	if len(got) != len(want) {
		t.Fatalf("Map() = %d 键，期望 %d 键：%v", len(got), len(want), got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("Map()[%q] = %d，期望 %d", k, got[k], v)
		}
	}
}
