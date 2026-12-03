package pipeline

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"warframe-relicdb/internal/dataset"
)

/* ---------------- 真实数据黄金测试 ---------------- */

// 版本管线要解析 1.3MB 原文，多个测试共用一次构建结果。
var (
	versionsOnce      sync.Once
	versionsData      *dataset.Versions
	versionsItemNames []string
	versionsErr       error
)

// versionsRawDir 是六个版本模块快照所在目录。
func versionsRawDir() string { return filepath.Join(dataDir(), "raw", "versions") }

// fixtureVersions 用仓库里的真实快照构建版本索引，构建失败直接终止测试。
func fixtureVersions(t *testing.T) (*dataset.Versions, []string) {
	t.Helper()
	versionsOnce.Do(func() {
		raw, err := LoadVersionModules(versionsRawDir())
		if err != nil {
			versionsErr = err
			return
		}
		// 物品清单取自遗物库，顺序即 meta.unmatched 的顺序（R17）。
		for _, item := range loadGoldenDataset(t).Items {
			versionsItemNames = append(versionsItemNames, item.Item)
		}
		built, err := BuildVersions(raw, versionsItemNames)
		if err != nil {
			versionsErr = err
			return
		}
		versionsData = built
	})
	if versionsErr != nil {
		t.Fatalf("构建版本索引失败：%v", versionsErr)
	}
	return versionsData, versionsItemNames
}

// loadGoldenVersions 读取仓库里的 data/versions.json。
func loadGoldenVersions(t *testing.T) *dataset.Versions {
	t.Helper()
	path := filepath.Join(dataDir(), "versions.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取黄金数据 %s 失败：%v", path, err)
	}
	var golden dataset.Versions
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("解析黄金数据 %s 失败：%v", path, err)
	}
	return &golden
}

// TestGoldenVersions 是本任务的核心验收：管线结果与现有 data/versions.json 逐字段
// 一致（忽略 meta.generatedAt）。
func TestGoldenVersions(t *testing.T) {
	built, _ := fixtureVersions(t)
	golden := loadGoldenVersions(t)

	// 先确认时间戳真的存在，避免「两边都被删空」把缺时间戳的问题掩盖过去。
	if built.Meta.GeneratedAt == "" {
		t.Fatal("生成结果缺少 meta.generatedAt，不能拿它跟黄金数据比对")
	}
	if golden.Meta.GeneratedAt == "" {
		t.Fatal("黄金数据缺少 meta.generatedAt")
	}

	builtAny := normalizeJSON(t, built)
	goldenAny := normalizeJSON(t, golden)
	stripGeneratedAt(builtAny)
	stripGeneratedAt(goldenAny)

	if diff := firstDiff(builtAny, goldenAny, "$"); diff != "" {
		t.Fatalf("生成结果与 data/versions.json 不一致，第一处差异：%s", diff)
	}
}

/* ---------------- Go ↔ TS parity 数字 ---------------- */

// TestBuildVersionsParityNumbers 钉住两侧的计数，并逐个核对 byVersion 的头尾：
// 排序错了这几行会立刻暴露。
func TestBuildVersionsParityNumbers(t *testing.T) {
	built, itemNames := fixtureVersions(t)
	golden := loadGoldenVersions(t)

	if got, want := len(itemNames), 176; got != want {
		t.Errorf("itemNames = %d，期望 %d", got, want)
	}
	cases := []struct {
		name      string
		got, want int
		expect    int
	}{
		{"meta.total", built.Meta.Total, golden.Meta.Total, 176},
		{"meta.matched", built.Meta.Matched, golden.Meta.Matched, 162},
		{"len(unmatched)", len(built.Meta.Unmatched), len(golden.Meta.Unmatched), 14},
		{"len(items)", len(built.Items), len(golden.Items), 162},
		{"len(byVersion)", len(built.Meta.ByVersion), len(golden.Meta.ByVersion), 59},
		{"len(sources)", len(built.Meta.Sources), len(golden.Meta.Sources), 6},
	}
	for _, item := range cases {
		if item.got != item.expect {
			t.Errorf("%s：Go = %d，期望 %d", item.name, item.got, item.expect)
		}
		if item.want != item.expect {
			t.Errorf("%s：data/versions.json = %d，期望 %d", item.name, item.want, item.expect)
		}
		if item.got != item.want {
			t.Errorf("%s：Go = %d 与 JSON = %d 不一致", item.name, item.got, item.want)
		}
	}

	// unmatched 是 14 个没有 Introduced 的输家，顺序由遗物库物品清单决定。
	if !reflect.DeepEqual(built.Meta.Unmatched, golden.Meta.Unmatched) {
		t.Errorf("unmatched 不一致：\nGo = %v\nJSON = %v", built.Meta.Unmatched, golden.Meta.Unmatched)
	}
	if len(built.Meta.Unmatched) > 0 && built.Meta.Unmatched[0] != "Ayatan Amber Star" {
		t.Errorf("unmatched 首项 = %q，期望 %q", built.Meta.Unmatched[0], "Ayatan Amber Star")
	}

	// byVersion 前 5 项与后 3 项（数字来自 v1 `scripts/build-versions.ts` 的实际输出，该脚本已删除）。
	wantFirst := []dataset.VersionCount{
		{Version: "44", Count: 3},
		{Version: "43", Count: 3},
		{Version: "42.0.6", Count: 3},
		{Version: "41", Count: 3},
		{Version: "39.1", Count: 3},
	}
	wantLast := []dataset.VersionCount{
		{Version: "7.10", Count: 1},
		{Version: "The Silver Grove 3", Count: 1},
		{Version: "Hotfix: The Silver Grove 3", Count: 2},
	}
	if len(built.Meta.ByVersion) >= len(wantFirst) {
		gotFirst := built.Meta.ByVersion[:len(wantFirst)]
		if !reflect.DeepEqual(gotFirst, wantFirst) {
			t.Errorf("byVersion 前 %d 项 = %v，期望 %v", len(wantFirst), gotFirst, wantFirst)
		}
	}
	if len(built.Meta.ByVersion) >= len(wantLast) {
		gotLast := built.Meta.ByVersion[len(built.Meta.ByVersion)-len(wantLast):]
		if !reflect.DeepEqual(gotLast, wantLast) {
			t.Errorf("byVersion 后 %d 项 = %v，期望 %v", len(wantLast), gotLast, wantLast)
		}
	}
	if !reflect.DeepEqual(built.Meta.ByVersion, golden.Meta.ByVersion) {
		for i := 0; i < len(built.Meta.ByVersion) && i < len(golden.Meta.ByVersion); i++ {
			if built.Meta.ByVersion[i] != golden.Meta.ByVersion[i] {
				t.Fatalf("byVersion[%d]：Go = %+v，JSON = %+v", i, built.Meta.ByVersion[i], golden.Meta.ByVersion[i])
			}
		}
		t.Fatal("byVersion 长度或内容不一致")
	}
}

// TestBuildVersionsByVersionIsDescending 直接按 compareVersionDesc 校验降序，
// 不依赖具体数字。
func TestBuildVersionsByVersionIsDescending(t *testing.T) {
	built, _ := fixtureVersions(t)
	for i := 1; i < len(built.Meta.ByVersion); i++ {
		prev, cur := built.Meta.ByVersion[i-1].Version, built.Meta.ByVersion[i].Version
		if compareVersionDesc(prev, cur) >= 0 {
			t.Fatalf("byVersion 未降序：%q 之后是 %q", prev, cur)
		}
	}
}

// TestCollectVersionEntryCounts 用真实快照钉住 collect 的产出：六个模块各自新增
// 的条目数与最终总数（数字来自 TS 版管线的实际输出），防止递归下探悄悄变浅。
func TestCollectVersionEntryCounts(t *testing.T) {
	raw, err := LoadVersionModules(versionsRawDir())
	if err != nil {
		t.Fatalf("LoadVersionModules 失败：%v", err)
	}
	found := make(map[string]versionEntry, 1024)
	wantIncrements := map[string]int{
		ModWarframes:   133,
		ModPrimaries:   200,
		ModSecondaries: 156,
		ModMelee:       250,
		ModArchwing:    50,
		ModCompanions:  41,
	}
	for _, mod := range versionModules {
		table, err := ParseModule(raw[mod.page])
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", mod.page, err)
		}
		before := len(found)
		collectVersionEntries(table, mod.kind, found, 0)
		if got, want := len(found)-before, wantIncrements[mod.page]; got != want {
			t.Errorf("%s 新增条目 = %d，期望 %d", mod.page, got, want)
		}
	}
	if got, want := len(found), 830; got != want {
		t.Errorf("collect 总条目 = %d，期望 %d", got, want)
	}
}

/* ---------------- 单位测试：四个核心函数 ---------------- */

// TestNormVersion 覆盖末尾 .0 的归并规则。
func TestNormVersion(t *testing.T) {
	cases := []struct{ in, want string }{
		{"44.0", "44"},
		{"44", "44"},
		{"25.3.0", "25.3"},
		{"9.0", "9"},
		{"42.0.6", "42.0.6"},
		{"44.0.0", "44"},
		{" 44.0 ", "44"},
		{"0", "0"},
		// 只弹掉完全等于 "0" 的段，不碰 "00"（与 TS 一致）。
		{"44.00", "44.00"},
		// 文字版本原样保留，不做任何数字化。
		{"Specters of the Rail", "Specters of the Rail"},
		{"The Silver Grove 3", "The Silver Grove 3"},
	}
	for _, c := range cases {
		if got := normVersion(c.in); got != c.want {
			t.Errorf("normVersion(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

// TestCompareVersionDesc 钉住排序语义：数字降序、文字版本垫底、同数字比原串。
func TestCompareVersionDesc(t *testing.T) {
	ordered := []string{
		"44", "43", "42.0.6", "42", "41", "39.1", "38.6", "9", "7.10",
		"The Silver Grove 3", "Hotfix: The Silver Grove 3",
	}
	for i := 0; i < len(ordered); i++ {
		for j := i + 1; j < len(ordered); j++ {
			a, b := ordered[i], ordered[j]
			if got := compareVersionDesc(a, b); got >= 0 {
				t.Errorf("compareVersionDesc(%q, %q) = %d，期望负数（前者应当在前）", a, b, got)
			}
			if got := compareVersionDesc(b, a); got <= 0 {
				t.Errorf("compareVersionDesc(%q, %q) = %d，期望正数", b, a, got)
			}
		}
	}
	if got := compareVersionDesc("44", "44"); got != 0 {
		t.Errorf("compareVersionDesc(44, 44) = %d，期望 0", got)
	}
	// 文字版本的开头如果没有数字，整组 rank 都是 -1，排在所有数字版本之后。
	if got := compareVersionDesc("44", "Specters of the Rail"); got >= 0 {
		t.Errorf("数字版本应当排在文字版本之前，实际 %d", got)
	}
}

// TestVersionRank 核对四元组排序键。
func TestVersionRank(t *testing.T) {
	if got, want := versionRank("42.0.6"), (versionRankKey{42, 0, 6, "42.0.6"}); got != want {
		t.Errorf("versionRank(42.0.6) = %+v，期望 %+v", got, want)
	}
	if got, want := versionRank("44"), (versionRankKey{44, 0, 0, "44"}); got != want {
		t.Errorf("versionRank(44) = %+v，期望 %+v", got, want)
	}
	// 非数字开头：整组 -1，原串保留。
	if got, want := versionRank("Hotfix: The Silver Grove 3"), (versionRankKey{-1, -1, -1, "Hotfix: The Silver Grove 3"}); got != want {
		t.Errorf("versionRank(文字版本) = %+v，期望 %+v", got, want)
	}
	// 数字前缀之后的尾巴被忽略（只看前三段数字）。
	if got, want := versionRank("15.7.2 (hotfix)"), (versionRankKey{15, 7, 2, "15.7.2 (hotfix)"}); got != want {
		t.Errorf("versionRank(带尾巴) = %+v，期望 %+v", got, want)
	}
}

// TestCollectVersionEntriesPrefersExplicitKey：条目名字优先取显式键名，Link 是
// 基础名（Prime 战甲的 Link 会指向非 Prime 页面），不能用。
func TestCollectVersionEntriesPrefersExplicitKey(t *testing.T) {
	table := map[string]any{
		"Group": map[string]any{
			"Ash Prime": map[string]any{
				"Introduced": "15",
				"Link":       "Ash",
				"Name":       "名字字段",
			},
		},
	}
	out := map[string]versionEntry{}
	collectVersionEntries(table, "战甲", out, 0)
	if got, ok := out["ash prime"]; !ok || got != (versionEntry{"15", "战甲"}) {
		t.Fatalf("ash prime 命中 = %+v（存在 %v），期望 {15 战甲}", got, ok)
	}
	if _, bad := out["ash"]; bad {
		t.Error("不应回退到 Link 的基名")
	}
	if _, bad := out["名字字段"]; bad {
		t.Error("显式键名存在时不应使用 Name 字段")
	}
	if len(out) != 1 {
		t.Errorf("命中条目 = %d，期望 1", len(out))
	}
}

// TestCollectVersionEntriesFallsBackToLink：条目挂空键名时依次退到 Link、Name，
// 与 TS 的 `keyName || luaStr(Link) || luaStr(Name)` 一致。
func TestCollectVersionEntriesFallsBackToLink(t *testing.T) {
	out := map[string]versionEntry{}
	collectVersionEntries(map[string]any{
		"": map[string]any{"Introduced": "9.0", "Link": "Foo Bar"},
	}, "近战", out, 0)
	if got, ok := out["foo bar"]; !ok || got.version != "9.0" {
		t.Errorf("空键名未按 Link 收集：%+v（存在 %v）", got, ok)
	}

	out = map[string]versionEntry{}
	collectVersionEntries(map[string]any{
		"": map[string]any{"Introduced": "9.1", "Name": "Baz"},
	}, "近战", out, 0)
	if got, ok := out["baz"]; !ok || got.version != "9.1" {
		t.Errorf("空键名未按 Name 收集：%+v（存在 %v）", got, ok)
	}

	out = map[string]versionEntry{}
	collectVersionEntries(map[string]any{
		"": map[string]any{"Introduced": "9.2"},
	}, "近战", out, 0)
	if got, ok := out[""]; !ok || got.version != "9.2" {
		t.Errorf("完全无名条目应落到空键：%+v（存在 %v）", got, ok)
	}
}

// TestCollectVersionEntriesTraversesArrays：TS 的 Lua 解析器只产出 LuaTable 对象
// （数组部分挂在不可枚举的 __arr 上，luaEntries 把它当数字键枚举），所以
// v1 `build-versions.ts` 的 Array.isArray 判断不可达（TS 版已删除），collect 会收集并下探纯数组表；
// 数组元素没有字符串键名，名字走 Link → Name 回退。这里逐条钉住。
func TestCollectVersionEntriesTraversesArrays(t *testing.T) {
	// 数组元素带 Introduced + Name（无 Link）：收集，键来自 Name。
	out := map[string]versionEntry{}
	collectVersionEntries([]any{
		map[string]any{"Introduced": "9.0", "Name": "From Name"},
	}, "近战", out, 0)
	if got, ok := out["from name"]; !ok || got.version != "9.0" {
		t.Errorf("数组元素未按 Name 收集：%+v（存在 %v）", got, ok)
	}

	// 数组元素带 Introduced + Link + Name：键优先取 Link（keyName 为空，顺序
	// 是 keyName || Link || Name）。
	out = map[string]versionEntry{}
	collectVersionEntries([]any{
		map[string]any{"Introduced": "9.1", "Link": "From Link", "Name": "From Name"},
	}, "近战", out, 0)
	if got, ok := out["from link"]; !ok || got.version != "9.1" {
		t.Errorf("数组元素未优先按 Link 收集：%+v（存在 %v）", got, ok)
	}
	if _, bad := out["from name"]; bad {
		t.Error("Link 存在时不应使用 Name")
	}

	// 不带 Introduced 的数组元素要被递归：内部带 Introduced 的子孙能被收到。
	// 子孙挂在字符串键下时，键名照常优先（这里是 "Nested"）。
	out = map[string]versionEntry{}
	collectVersionEntries([]any{
		map[string]any{
			"Nested": map[string]any{"Introduced": "9.2", "Link": "Deep Item"},
		},
	}, "近战", out, 0)
	if got, ok := out["nested"]; !ok || got.version != "9.2" {
		t.Errorf("数组元素内部条目未被递归收集：%+v（存在 %v）", got, ok)
	}

	// 数组套数组同样要下探：内层数组元素没有键名，键走 Link。
	out = map[string]versionEntry{}
	collectVersionEntries([]any{
		[]any{
			map[string]any{"Introduced": "9.2.5", "Link": "Inner Item"},
		},
	}, "近战", out, 0)
	if got, ok := out["inner item"]; !ok || got.version != "9.2.5" {
		t.Errorf("嵌套数组未被递归收集：%+v（存在 %v）", got, ok)
	}

	// 空名边界：只有 Introduced、既无 Link 也无 Name 时，TS 会以 normKey("") 写入
	// 一条空名条目，Go 照做，不额外丢弃。
	out = map[string]versionEntry{}
	collectVersionEntries([]any{
		map[string]any{"Introduced": "9.3"},
	}, "近战", out, 0)
	if got, ok := out[""]; !ok || got.version != "9.3" {
		t.Errorf("无名字的数组条目应落到空键：%+v（存在 %v）", got, ok)
	}

	// 深度语义与 map 路径一致：第 5 层的条目能收，第 6 层不能。
	out = map[string]versionEntry{}
	collectVersionEntries(nestingArray(5), "战甲", out, 0)
	if len(out) != 1 {
		t.Errorf("数组第 5 层的条目应被收集，实际收集 %d 条", len(out))
	}
	out = map[string]versionEntry{}
	collectVersionEntries(nestingArray(6), "战甲", out, 0)
	if len(out) != 0 {
		t.Errorf("数组第 6 层的条目不应被收集，实际收集 %d 条：%v", len(out), out)
	}
}

// nestingArray 构造 levels 层数组包装、最里层一个带 Introduced 的条目；条目位于
// 第 levels 层（最外层数组算第 0 层）。
func nestingArray(levels int) any {
	var node any = map[string]any{"Introduced": "1.0"}
	for i := 0; i < levels; i++ {
		node = []any{node}
	}
	return node
}

// nesting 构造 depth 层包装、最里层一个带 Introduced 的条目；条目位于第
// depth 层（最外层包装算第 1 层，返回的表本身是第 0 层）。
func nesting(levels int) map[string]any {
	leaf := map[string]any{"Introduced": "1.0"}
	node := leaf
	for i := 0; i < levels; i++ {
		node = map[string]any{"Group": node}
	}
	return node
}

// TestCollectVersionEntriesDepthCap 钉住递归深度上限：collect(node, depth) 先看
// 子表里有没有 Introduced（子表在第 depth+1 层），再决定 depth < 4 才继续下探。
// 因此第 1..5 层的条目都能收，第 6 层收不到（TS 的 `depth < 4`）。
func TestCollectVersionEntriesDepthCap(t *testing.T) {
	// 5 层包装：条目在第 5 层，是 depth=4 的子表，能收集。
	out := map[string]versionEntry{}
	collectVersionEntries(nesting(5), "战甲", out, 0)
	if len(out) != 1 {
		t.Errorf("第 5 层的条目应被收集，实际收集 %d 条", len(out))
	}
	// 6 层包装：条目在第 6 层，需要 depth=5 才能看到，超出上限。
	out = map[string]versionEntry{}
	collectVersionEntries(nesting(6), "战甲", out, 0)
	if len(out) != 0 {
		t.Errorf("第 6 层的条目不应被收集，实际收集 %d 条：%v", len(out), out)
	}
}

// TestCollectVersionEntriesSkipsScalars：标量值（字符串/数字/布尔）不是条目，
// 不能被当成候选。
func TestCollectVersionEntriesSkipsScalars(t *testing.T) {
	table := map[string]any{
		"Name":       "NotAnEntry",
		"Count":      float64(3),
		"Flag":       true,
		"Introduced": "1.0", // 顶层自己带 Introduced 也不算条目（collect 只看子表）
	}
	out := map[string]versionEntry{}
	collectVersionEntries(table, "战甲", out, 0)
	if len(out) != 0 {
		t.Errorf("标量不应被收集，实际 %v", out)
	}
}

/* ---------------- 输入校验 ---------------- */

// TestBuildVersionsRejectsEmptyItemNames：物品清单为空说明调用方没接上遗物库，
// 必须报错而不是产出一份总数为 0 的索引（R17 的动机）。
func TestBuildVersionsRejectsEmptyItemNames(t *testing.T) {
	raw, err := LoadVersionModules(versionsRawDir())
	if err != nil {
		t.Fatalf("LoadVersionModules 失败：%v", err)
	}
	if _, err := BuildVersions(raw, nil); err == nil {
		t.Fatal("物品清单为空时应当报错，实际成功")
	}
}

// TestBuildVersionsRejectsMissingModule：缺某个模块时报错并点出页面标题。
func TestBuildVersionsRejectsMissingModule(t *testing.T) {
	raw, err := LoadVersionModules(versionsRawDir())
	if err != nil {
		t.Fatalf("LoadVersionModules 失败：%v", err)
	}
	delete(raw, ModArchwing)
	_, err = BuildVersions(raw, []string{"Ash Prime"})
	if err == nil {
		t.Fatal("缺少模块时应当报错，实际成功")
	}
	if !strings.Contains(err.Error(), ModArchwing) {
		t.Errorf("错误信息未点名模块 %q：%v", ModArchwing, err)
	}
}

// TestLoadVersionModulesRejectsMissingFile：缺快照时报错并点名文件路径。
func TestLoadVersionModulesRejectsMissingFile(t *testing.T) {
	dir := t.TempDir()
	_, err := LoadVersionModules(dir)
	if err == nil {
		t.Fatal("缺快照应当报错，实际成功")
	}
	wantPath := filepath.Join(dir, "Warframes.lua")
	if !strings.Contains(err.Error(), wantPath) {
		t.Errorf("错误信息未点名文件路径 %q：%v", wantPath, err)
	}
}

// TestLoadVersionModulesRejectsEmptySnapshot：解析出空表必须报错，否则会得到一份
// 悄悄变空的版本索引。
func TestLoadVersionModulesRejectsEmptySnapshot(t *testing.T) {
	dir := t.TempDir()
	writeModuleFile(t, dir, "Warframes.lua", "return {}\n")
	_, err := LoadVersionModules(dir)
	if err == nil {
		t.Fatal("空快照应当报错，实际成功")
	}
	if !strings.Contains(err.Error(), "模块格式可能变了") {
		t.Errorf("错误信息缺少「模块格式可能变了」：%v", err)
	}
	if !strings.Contains(err.Error(), filepath.Join(dir, "Warframes.lua")) {
		t.Errorf("错误信息未点名文件路径：%v", err)
	}
}

/* ---------------- FetchPage ---------------- */

// TestFetchPageUsesFullPageTitle：FetchPage 必须原样使用完整页面标题（带子路径
// 的武器模块拼不出 Module:<name>/data）。
func TestFetchPageUsesFullPageTitle(t *testing.T) {
	var gotURL, gotUA string
	withFakeWiki(t, func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		gotUA = r.Header.Get("User-Agent")
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("return { Warframes = {} }\n")),
		}, nil
	})

	body, err := FetchPage(context.Background(), ModPrimaries)
	if err != nil {
		t.Fatalf("FetchPage 失败：%v", err)
	}
	if !strings.Contains(body, "Warframes") {
		t.Errorf("FetchPage 返回内容不对：%q", body)
	}
	wantURL := "https://wiki.warframe.com/index.php?title=Module%3AWeapons%2Fdata%2Fprimary&action=raw"
	if gotURL != wantURL {
		t.Errorf("请求 URL = %q，期望 %q", gotURL, wantURL)
	}
	if gotUA != wikiUserAgent {
		t.Errorf("User-Agent = %q，期望 %q", gotUA, wikiUserAgent)
	}
}

// TestFetchPageRejectsEmptyTitle：空标题提前报错，不发请求。
func TestFetchPageRejectsEmptyTitle(t *testing.T) {
	withFakeWiki(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("空标题不应发起请求")
		return nil, nil
	})
	if _, err := FetchPage(context.Background(), "  "); err == nil {
		t.Fatal("空标题应当报错，实际成功")
	}
}

// TestFetchModuleStillDelegates 确认重构后 FetchModule 仍然拼 Module:<name>/data。
func TestFetchModuleStillDelegates(t *testing.T) {
	var gotURL string
	withFakeWiki(t, func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("return { RelicData = {} }\n")),
		}, nil
	})
	if _, err := FetchModule(context.Background(), "Void"); err != nil {
		t.Fatalf("FetchModule 失败：%v", err)
	}
	wantURL := "https://wiki.warframe.com/index.php?title=Module%3AVoid%2Fdata&action=raw"
	if gotURL != wantURL {
		t.Errorf("请求 URL = %q，期望 %q", gotURL, wantURL)
	}
}
