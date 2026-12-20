package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"

	"warframe-relicdb/internal/dataset"
)

/* ---------------- 真实数据黄金测试 ---------------- */

// 黄金测试用同一份数据跑一遍管线，与仓库里已生成的 data/relics.json 比对。
// 解析 1.5MB 原文不便宜，所以整个包的测试共用一次构建结果。
var (
	fixtureOnce sync.Once
	fixtureData *dataset.Dataset
	fixtureErr  error
)

// dataDir 返回 data/ 目录的绝对定位（测试进程的工作目录是包目录）。
func dataDir() string { return filepath.Join("..", "..", "data") }

// fixtureDataset 构建真实数据集的 pipeline 结果，构建失败直接终止测试。
func fixtureDataset(t *testing.T) *dataset.Dataset {
	t.Helper()
	fixtureOnce.Do(func() {
		raw, err := LoadRaw(filepath.Join(dataDir(), "raw"))
		if err != nil {
			fixtureErr = err
			return
		}
		names, err := LoadNames(filepath.Join(dataDir(), "names.json"))
		if err != nil {
			fixtureErr = err
			return
		}
		index, err := BuildLocationIndex(raw)
		if err != nil {
			fixtureErr = fmt.Errorf("建立出处索引失败：%w", err)
			return
		}
		built, err := BuildRelics(context.Background(), raw, index, names)
		if err != nil {
			fixtureErr = fmt.Errorf("BuildRelics 失败：%w", err)
			return
		}
		fixtureData = built
	})
	if fixtureErr != nil {
		t.Fatalf("构建真实数据集失败：%v", fixtureErr)
	}
	return fixtureData
}

// loadGoldenDataset 读取仓库里的 data/relics.json。
func loadGoldenDataset(t *testing.T) *dataset.Dataset {
	t.Helper()
	path := filepath.Join(dataDir(), "relics.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取黄金数据 %s 失败：%v", path, err)
	}
	var golden dataset.Dataset
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("解析黄金数据 %s 失败：%v", path, err)
	}
	return &golden
}

// TestBuildRelicsMatchesGolden 是本任务的核心验收：管线结果与现有
// data/relics.json 逐字段一致。
//
// 比对前递归删掉 generatedAt（每次运行都会变），并打印第一处差异的路径 ——
// 只报「不相等」没法定位问题。
func TestBuildRelicsMatchesGolden(t *testing.T) {
	built := fixtureDataset(t)
	golden := loadGoldenDataset(t)

	// 先确认时间戳真的存在，避免「两边都被删空」把缺时间戳的问题掩盖过去。
	if built.Stats.GeneratedAt == "" || built.Meta.GeneratedAt == "" {
		t.Fatal("生成结果缺少 generatedAt，不能拿它跟黄金数据比对")
	}
	if golden.Stats.GeneratedAt == "" || golden.Meta.GeneratedAt == "" {
		t.Fatal("黄金数据缺少 generatedAt")
	}

	builtAny := normalizeJSON(t, built)
	goldenAny := normalizeJSON(t, golden)
	stripGeneratedAt(builtAny)
	stripGeneratedAt(goldenAny)

	if diff := firstDiff(builtAny, goldenAny, "$"); diff != "" {
		t.Fatalf("生成结果与 data/relics.json 不一致，第一处差异：%s", diff)
	}
}

// normalizeJSON 把结构体转成通用 JSON 值，让两边用同一种形状比较。
func normalizeJSON(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("序列化待比较数据失败：%v", err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("反序列化待比较数据失败：%v", err)
	}
	return out
}

// stripGeneratedAt 递归删除 generatedAt 键。
func stripGeneratedAt(v any) {
	switch value := v.(type) {
	case map[string]any:
		delete(value, "generatedAt")
		for _, child := range value {
			stripGeneratedAt(child)
		}
	case []any:
		for _, child := range value {
			stripGeneratedAt(child)
		}
	}
}

// firstDiff 返回两棵通用 JSON 值的第一处差异路径；完全一致返回空串。
func firstDiff(got, want any, path string) string {
	switch gotValue := got.(type) {
	case map[string]any:
		wantValue, ok := want.(map[string]any)
		if !ok {
			return fmt.Sprintf("%s：类型不同（生成 %T，基准 %T）", path, got, want)
		}
		keys := make([]string, 0, len(gotValue)+len(wantValue))
		for key := range gotValue {
			keys = append(keys, key)
		}
		for key := range wantValue {
			if _, exists := gotValue[key]; !exists {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			gotChild, hasGot := gotValue[key]
			wantChild, hasWant := wantValue[key]
			if !hasGot {
				return path + "." + key + "：生成结果缺少该键"
			}
			if !hasWant {
				return path + "." + key + "：生成结果多出该键"
			}
			if diff := firstDiff(gotChild, wantChild, path+"."+key); diff != "" {
				return diff
			}
		}
		return ""
	case []any:
		wantValue, ok := want.([]any)
		if !ok {
			return fmt.Sprintf("%s：类型不同（生成 %T，基准 %T）", path, got, want)
		}
		if len(gotValue) != len(wantValue) {
			return fmt.Sprintf("%s：长度不同（生成 %d，基准 %d）", path, len(gotValue), len(wantValue))
		}
		for i := range gotValue {
			if diff := firstDiff(gotValue[i], wantValue[i], fmt.Sprintf("%s[%d]", path, i)); diff != "" {
				return diff
			}
		}
		return ""
	default:
		if !reflect.DeepEqual(got, want) {
			return fmt.Sprintf("%s：生成 %#v，基准 %#v", path, got, want)
		}
		return ""
	}
}

/* ---------------- 简报要求的 fixture 结构断言 ---------------- */

// TestFixtureCounts 钉住三个真实模块的顶层形状。
//
// 这些数字变了说明 wiki 改了模块格式，管线必须先被人看一眼，而不是悄悄少掉
// 一批遗物或出处。
func TestFixtureCounts(t *testing.T) {
	raw, err := LoadRaw(filepath.Join(dataDir(), "raw"))
	if err != nil {
		t.Fatalf("LoadRaw 失败：%v", err)
	}

	voidModule := mustParseModule(t, raw[ModuleVoid])
	relics := wantMap(t, voidModule["RelicData"], "RelicData")
	if len(relics) != 840 {
		t.Errorf("RelicData 顶层键 = %d，期望 840", len(relics))
	}

	drops := mustParseModule(t, raw[ModuleDropTables])
	dropsKeys := make([]string, 0, len(drops))
	for key := range drops {
		dropsKeys = append(dropsKeys, key)
	}
	sort.Strings(dropsKeys)
	if got, want := dropsKeys, []string{"Containers", "Enemies", "Missions", "Rewards"}; !reflect.DeepEqual(got, want) {
		t.Errorf("DropData 顶层键 = %v，期望 %v", got, want)
	}
	if got := len(wantMap(t, drops["Containers"], "DropData.Containers")); got != 52 {
		t.Errorf("DropData.Containers = %d，期望 52", got)
	}
	if got := len(wantMap(t, drops["Missions"], "DropData.Missions")); got != 388 {
		t.Errorf("DropData.Missions = %d，期望 388", got)
	}

	missions := mustParseModule(t, raw[ModuleMissions])
	if got := len(missions); got != 8 {
		t.Errorf("MissionData 顶层键 = %d，期望 8", got)
	}
	if got := len(wantArray(t, missions["MissionDetails"], "MissionData.MissionDetails")); got != 379 {
		t.Errorf("MissionData.MissionDetails = %d，期望 379", got)
	}
	if got := len(wantMap(t, missions["MissionTypes"], "MissionData.MissionTypes")); got != 67 {
		t.Errorf("MissionData.MissionTypes = %d，期望 67", got)
	}
}

/* ---------------- Go ↔ TS parity 数字 ---------------- */

// TestBuildRelicsParityNumbers 同时钉住两侧的计数：左边是 Go 管线的值、右边是
// data/relics.json 的值，并且都对齐绝对期望值，防止两边一起漂移。
func TestBuildRelicsParityNumbers(t *testing.T) {
	built := fixtureDataset(t)
	golden := loadGoldenDataset(t)

	integers := []struct {
		name      string
		got, want int
		expect    int
	}{
		{"totalRelics", built.Stats.TotalRelics, golden.Stats.TotalRelics, 840},
		{"availableRelics", built.Stats.AvailableRelics, golden.Stats.AvailableRelics, 63},
		{"vaultedRelics", built.Stats.VaultedRelics, golden.Stats.VaultedRelics, 777},
		{"totalItems", built.Stats.TotalItems, golden.Stats.TotalItems, 180},
		{"obtainableItems", built.Stats.ObtainableItems, golden.Stats.ObtainableItems, 75},
		{"relicsWithLocations", built.Stats.RelicsWithLocations, golden.Stats.RelicsWithLocations, 82},
		{"availableWithLocations", built.Stats.AvailableWithLocations, golden.Stats.AvailableWithLocations, 58},
		{"facets.planets", len(built.Facets.Planets), len(golden.Facets.Planets), 31},
		{"facets.missionTypes", len(built.Facets.MissionTypes), len(golden.Facets.MissionTypes), 52},
		{"cnCoverage.total", built.Meta.CNCoverage.Total, golden.Meta.CNCoverage.Total, 180},
		{"cnCoverage.translated", built.Meta.CNCoverage.Translated, golden.Meta.CNCoverage.Translated, 116},
		{"cnCoverage.missing", len(built.Meta.CNCoverage.Missing), len(golden.Meta.CNCoverage.Missing), 64},
		{"itemCN 非空物品数", countItemCN(built), countItemCN(golden), 116},
		{"nameCN 保持英文的遗物数", countNameCNSameAsName(built), countNameCNSameAsName(golden), 4},
	}
	for _, item := range integers {
		if item.got != item.expect {
			t.Errorf("%s：Go = %d，期望 %d", item.name, item.got, item.expect)
		}
		if item.want != item.expect {
			t.Errorf("%s：data/relics.json = %d，期望 %d", item.name, item.want, item.expect)
		}
		if item.got != item.want {
			t.Errorf("%s：Go = %d 与 JSON = %d 不一致", item.name, item.got, item.want)
		}
	}

	wantByTier := map[string]dataset.TierStats{
		"Lith":    {CN: "古纪", Available: 14, Vaulted: 199},
		"Meso":    {CN: "前纪", Available: 15, Vaulted: 191},
		"Neo":     {CN: "中纪", Available: 14, Vaulted: 190},
		"Axi":     {CN: "后纪", Available: 19, Vaulted: 189},
		"Requiem": {CN: "安魂", Available: 1, Vaulted: 4},
	}
	for tier, want := range wantByTier {
		got, ok := built.Stats.ByTier[tier]
		if !ok {
			t.Errorf("byTier 缺少档位 %s", tier)
			continue
		}
		if got != want {
			t.Errorf("byTier.%s：Go = %+v，期望 %+v", tier, got, want)
		}
		wantStat, ok := golden.Stats.ByTier[tier]
		if !ok {
			t.Errorf("data/relics.json 的 byTier 缺少档位 %s", tier)
			continue
		}
		if got != wantStat {
			t.Errorf("byTier.%s：Go = %+v 与 JSON = %+v 不一致", tier, got, wantStat)
		}
	}
}

// countItemCN 统计有中文名的物品数。
func countItemCN(ds *dataset.Dataset) int {
	count := 0
	for _, item := range ds.Items {
		if item.ItemCN != nil {
			count++
		}
	}
	return count
}

// countNameCNSameAsName 统计 nameCN 与英文名相同的遗物数（没有中文档位前缀的
// Vanguard 遗物就是这种情况）。
func countNameCNSameAsName(ds *dataset.Dataset) int {
	count := 0
	for _, relic := range ds.Relics {
		if relic.NameCN == relic.Name {
			count++
		}
	}
	return count
}

/* ---------------- 输出不应被时间戳影响内部一致性 ---------------- */

// TestBuildRelicsItemsAreSorted 检查管线产出的确定性排序：遗物、物品、出处。
func TestBuildRelicsItemsAreSorted(t *testing.T) {
	built := fixtureDataset(t)

	for i := 1; i < len(built.Items); i++ {
		if built.Items[i-1].Item > built.Items[i].Item {
			t.Fatalf("items 未按物品名排序：%q 在 %q 之前", built.Items[i-1].Item, built.Items[i].Item)
		}
	}
	for i := 1; i < len(built.Relics); i++ {
		prev, cur := built.Relics[i-1], built.Relics[i]
		if lessByRelicName(cur.Name, prev.Name) {
			t.Fatalf("relics 未按遗物名顺序排序：%q 在 %q 之前", cur.Name, prev.Name)
		}
	}
}
