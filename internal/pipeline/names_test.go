package pipeline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"warframe-relicdb/internal/dataset"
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
		{"Vitrica Prime", "近战"},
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
	// 没有 meta 时必须保持 nil：relics.json 的 meta.nameSource.dictStats 靠它
	// 区分「没有词库」与「词库为空」。
	if idx.Meta != nil {
		t.Errorf("没有 meta 时 NameIndex.Meta = %+v，期望 nil", idx.Meta)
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
	var file dataset.Names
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
	if idx.Meta == nil || idx.Meta.GeneratedAt == "" {
		t.Errorf("names.json 的 meta.generatedAt 未读出：%+v", idx.Meta)
	}
	if idx.Meta != nil && idx.Meta.Counts.UserDictEntries != 116 {
		t.Errorf("meta.counts.userDictEntries = %d，期望 116", idx.Meta.Counts.UserDictEntries)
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
}

// namesRepoRoot 是仓库根。测试进程的工作目录是 internal/pipeline，fsys 的根
// 按 R18 是仓库根，所以这里回退两级。
func namesRepoRoot() string {
	return filepath.Join("..", "..")
}

var (
	namesOnce     sync.Once
	namesBuilt    *dataset.Names
	namesBuildErr error
)

// fixtureNames 用真实 fixture 跑一次 BuildNames，多个测试共享结果。
func fixtureNames(t *testing.T) *dataset.Names {
	t.Helper()
	namesOnce.Do(func() {
		namesBuilt, namesBuildErr = BuildNames(os.DirFS(namesRepoRoot()))
	})
	if namesBuildErr != nil {
		t.Fatalf("BuildNames 失败：%v", namesBuildErr)
	}
	return namesBuilt
}

// loadGoldenNames 读仓库里已有的 data/names.json（TS 的产出）。
func loadGoldenNames(t *testing.T) *dataset.Names {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataDir(), "names.json"))
	if err != nil {
		t.Fatalf("读取基准中文名词库失败：%v", err)
	}
	var golden dataset.Names
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("解析基准中文名词库失败：%v", err)
	}
	return &golden
}

// TestGoldenNames 是任务 10 的核心验收：Go 产物除 meta.generatedAt 外必须与
// data/names.json 深度相等。
func TestGoldenNames(t *testing.T) {
	built := fixtureNames(t)
	golden := loadGoldenNames(t)

	if built.Meta.GeneratedAt == "" {
		t.Fatal("BuildNames 的 meta.generatedAt 为空")
	}
	if golden.Meta.GeneratedAt == "" {
		t.Fatal("基准 meta.generatedAt 为空")
	}
	// R19：Go 侧保持 TS 的形状（toISOString().slice(0,10)），只比形状不比时间。
	if _, err := time.Parse("2006-01-02", built.Meta.GeneratedAt); err != nil {
		t.Fatalf("meta.generatedAt = %q 不是 TS 的 YYYY-MM-DD 形状：%v", built.Meta.GeneratedAt, err)
	}

	got := normalizeJSON(t, built)
	want := normalizeJSON(t, golden)
	// 只豁免 generatedAt；sources.*.fetchedAt 来自 fixture，必须一致。
	stripGeneratedAt(got)
	stripGeneratedAt(want)

	if diff := firstDiff(got, want, ""); diff != "" {
		t.Fatalf("Go 产物与 data/names.json 不一致（已忽略 generatedAt）：%s", diff)
	}
}

// TestBuildNamesParityNumbers 逐项钉住报告里的 Go ↔ TS parity 表。
func TestBuildNamesParityNumbers(t *testing.T) {
	built := fixtureNames(t)
	golden := loadGoldenNames(t)

	counts := []struct {
		name         string
		got, want, n int
	}{
		{"counts.userDictEntries", built.Meta.Counts.UserDictEntries, golden.Meta.Counts.UserDictEntries, 116},
		{"counts.dictRows", built.Meta.Counts.DictRows, golden.Meta.Counts.DictRows, 1186},
		{"counts.itemsWithCN", built.Meta.Counts.ItemsWithCN, golden.Meta.Counts.ItemsWithCN, 1092},
		{"counts.itemsFromUserDict", built.Meta.Counts.ItemsFromUserDict, golden.Meta.Counts.ItemsFromUserDict, 116},
		{"counts.itemsFromDictCY", built.Meta.Counts.ItemsFromDictCY, golden.Meta.Counts.ItemsFromDictCY, 976},
		{"counts.itemsSameAsEnglish", built.Meta.Counts.ItemsSameAsEnglish, golden.Meta.Counts.ItemsSameAsEnglish, 117},
		{"counts.itemsSkipped", built.Meta.Counts.ItemsSkipped, golden.Meta.Counts.ItemsSkipped, 2},
		{"counts.planets", built.Meta.Counts.Planets, golden.Meta.Counts.Planets, 31},
		{"counts.missionTypes", built.Meta.Counts.MissionTypes, golden.Meta.Counts.MissionTypes, 42},
		{"counts.nodes", built.Meta.Counts.Nodes, golden.Meta.Counts.Nodes, 0},
	}
	for _, c := range counts {
		if c.got != c.want || c.got != c.n {
			t.Errorf("%s = %d，基准 %d，简报 %d", c.name, c.got, c.want, c.n)
		}
	}

	sizes := []struct {
		name         string
		got, want, n int
	}{
		{"len(items)", len(built.Items), len(golden.Items), 1092},
		{"len(fromUserDict)", len(built.FromUserDict), len(golden.FromUserDict), 116},
		{"len(planets)", len(built.Planets), len(golden.Planets), 31},
		{"len(missionTypes)", len(built.MissionTypes), len(golden.MissionTypes), 42},
		{"len(nodes)", len(built.Nodes), len(golden.Nodes), 0},
		{"len(meta.policy)", len(built.Meta.Policy), len(golden.Meta.Policy), 5},
	}
	for _, s := range sizes {
		if s.got != s.want || s.got != s.n {
			t.Errorf("%s = %d，基准 %d，简报 %d", s.name, s.got, s.want, s.n)
		}
	}

	texts := []struct {
		name      string
		got, want string
	}{
		{"sources.items.page", built.Meta.Sources.Items.Page, golden.Meta.Sources.Items.Page},
		{"sources.items.url", built.Meta.Sources.Items.URL, golden.Meta.Sources.Items.URL},
		{"sources.items.fetchedAt", built.Meta.Sources.Items.FetchedAt, "2026-11-28"},
		{"sources.dictcy.page", built.Meta.Sources.DictCY.Page, golden.Meta.Sources.DictCY.Page},
		{"sources.dictcy.url", built.Meta.Sources.DictCY.URL, golden.Meta.Sources.DictCY.URL},
		{"sources.dictcy.fetchedAt", built.Meta.Sources.DictCY.FetchedAt, "2026-11-22"},
		{"sources.planetsAndMissionTypes.api", built.Meta.Sources.PlanetsAndMissionTypes.API, golden.Meta.Sources.PlanetsAndMissionTypes.API},
		{"sources.planetsAndMissionTypes.fetchedAt", built.Meta.Sources.PlanetsAndMissionTypes.FetchedAt, "2026-11-22"},
	}
	for _, s := range texts {
		if s.got != s.want {
			t.Errorf("%s = %q，基准 %q", s.name, s.got, s.want)
		}
	}
	if built.Meta.Sources.Items.Entries != golden.Meta.Sources.Items.Entries || built.Meta.Sources.Items.Entries != 116 {
		t.Errorf("sources.items.entries = %d，基准 %d，简报 116", built.Meta.Sources.Items.Entries, golden.Meta.Sources.Items.Entries)
	}
	if built.Meta.Sources.DictCY.Rows != golden.Meta.Sources.DictCY.Rows || built.Meta.Sources.DictCY.Rows != 1186 {
		t.Errorf("sources.dictcy.rows = %d，基准 %d，简报 1186", built.Meta.Sources.DictCY.Rows, golden.Meta.Sources.DictCY.Rows)
	}

	// 存储键必须用原始英文名（未被 normKey 折叠）：两个 Silva 写法都在。
	for _, key := range []string{"Silva& Aegis Prime", "Silva & Aegis Prime"} {
		if _, ok := built.Items[key]; !ok {
			t.Errorf("items 缺少原始英文键 %q（被 normKey 折叠了？）", key)
		}
	}
	if a, b := built.Items["Silva& Aegis Prime"], built.Items["Silva & Aegis Prime"]; a != b {
		t.Errorf("两个 Silva 键的中文名不同：%q vs %q", a, b)
	}

	// usableCN 的铁律：任何收录项的中文名都不能只是英文名的变体。
	for en, cn := range built.Items {
		if normKey(cn) == normKey(en) {
			t.Errorf("items[%q] = %q：中文名归一化后等于英文名，不该收录", en, cn)
		}
	}

	// fromUserDict 必须逐项来自 items。
	for _, en := range built.FromUserDict {
		if _, ok := built.Items[en]; !ok {
			t.Errorf("fromUserDict 里的 %q 不在 items 里", en)
		}
	}
}

// TestBuildNamesSkippedEntries 钉住 itemsSkipped=2 到底是哪两条、为什么。
func TestBuildNamesSkippedEntries(t *testing.T) {
	dict, redirects, userDict, err := loadNamesFixtures(os.DirFS(namesRepoRoot()))
	if err != nil {
		t.Fatalf("加载 fixture 失败：%v", err)
	}
	built, skipped := buildNamesPayload(dict, redirects, userDict)

	want := []string{"Primed Charged Chamber", "Dark Excalibur Prime"}
	if !reflect.DeepEqual(skipped, want) {
		t.Fatalf("被跳过的条目 = %v，期望 %v", skipped, want)
	}
	for _, en := range skipped {
		if _, ok := built.Items[en]; ok {
			t.Errorf("被跳过的 %q 不应出现在 items 里", en)
		}
	}
	for _, row := range dict.Rows {
		if strings.TrimSpace(row.Intl) == "暂无" && !containsString(skipped, strings.TrimSpace(row.En)) {
			t.Errorf("DictCY 里 intl=暂无 的 %q 没有计入 itemsSkipped", row.En)
		}
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// TestBuildNamesWithoutUserDict 覆盖「userdict 缺失时只用 DictCY」的回退路径。
func TestBuildNamesWithoutUserDict(t *testing.T) {
	fsys := fstest.MapFS{
		namesDictCYPath: {Data: []byte(`{
			"source": "https://example.test/dictcy",
			"fetchedAt": "2026-01-02",
			"rows": [{"en": "Ash Prime", "intl": "灰烬之灵Prime", "cn": "国服名"}]
		}`)},
		namesRedirectsPath: {Data: []byte(`{
			"source": "https://example.test/api",
			"fetchedAt": "2026-01-03",
			"planets": {"Earth": "地球"},
			"missionTypes": {"Survival": "生存"}
		}`)},
	}

	built, err := BuildNames(fsys)
	if err != nil {
		t.Fatalf("没有 userdict 时 BuildNames 仍应成功：%v", err)
	}
	// 灰机词库给的是紧贴的「灰烬之灵Prime」，生成时必须补成「灰烬之灵 Prime」；
	// 界面文案、data-copy 复制出来的文本、CSV 都直接用它。
	if got := built.Items["Ash Prime"]; got != "灰烬之灵 Prime" {
		t.Errorf("items[Ash Prime] = %q", got)
	}
	if len(built.FromUserDict) != 0 {
		t.Errorf("fromUserDict = %v，应为空", built.FromUserDict)
	}
	c := built.Meta.Counts
	if c.UserDictEntries != 0 || c.DictRows != 1 || c.ItemsWithCN != 1 || c.ItemsFromUserDict != 0 ||
		c.ItemsFromDictCY != 1 || c.ItemsSameAsEnglish != 0 || c.ItemsSkipped != 0 ||
		c.Planets != 1 || c.MissionTypes != 1 || c.Nodes != 0 {
		t.Errorf("counts = %+v", c)
	}
	if built.Meta.Sources.Items.FetchedAt != "" || built.Meta.Sources.Items.Entries != 0 {
		t.Errorf("没有 userdict 时 sources.items 应为空：%+v", built.Meta.Sources.Items)
	}
	if built.Meta.Sources.DictCY.FetchedAt != "2026-01-02" || built.Meta.Sources.DictCY.Rows != 1 {
		t.Errorf("sources.dictcy = %+v", built.Meta.Sources.DictCY)
	}
	if built.Planets["Earth"] != "地球" || built.MissionTypes["Survival"] != "生存" {
		t.Errorf("planets/missionTypes = %v / %v", built.Planets, built.MissionTypes)
	}
}

// TestBuildNamesRejectsMissingSnapshot 确认必需快照缺失或为空时直接报错，
// 而不是产出一份空词库。
func TestBuildNamesRejectsMissingSnapshot(t *testing.T) {
	redirects := `{"source": "https://example.test/api", "fetchedAt": "2026-01-03"}`
	dictcy := `{"source": "https://example.test/dictcy", "fetchedAt": "2026-01-02",
		"rows": [{"en": "Ash Prime", "intl": "灰烬之灵Prime"}]}`

	cases := []struct {
		name  string
		fsys  fstest.MapFS
		wants string
	}{
		{
			name:  "缺 DictCY",
			fsys:  fstest.MapFS{namesRedirectsPath: {Data: []byte(redirects)}},
			wants: "archive/dictcy.json",
		},
		{
			name:  "缺 redirects",
			fsys:  fstest.MapFS{namesDictCYPath: {Data: []byte(dictcy)}},
			wants: "data/fixtures/redirects.json",
		},
		{
			name: "DictCY rows 为空",
			fsys: fstest.MapFS{
				namesDictCYPath:    {Data: []byte(`{"source": "x", "fetchedAt": "y", "rows": []}`)},
				namesRedirectsPath: {Data: []byte(redirects)},
			},
			wants: "rows",
		},
		{
			name: "一行中文都没收进来",
			fsys: fstest.MapFS{
				namesDictCYPath:    {Data: []byte(`{"source": "x", "fetchedAt": "y", "rows": [{"en": "Ash Prime", "intl": "Ash Prime"}]}`)},
				namesRedirectsPath: {Data: []byte(redirects)},
			},
			wants: "没有收录到任何中文名",
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			_, err := BuildNames(c.fsys)
			if err == nil {
				t.Fatalf("期望报错并点名 %q，实际成功", c.wants)
			}
			if !strings.Contains(err.Error(), c.wants) {
				t.Fatalf("错误 = %q，应包含 %q", err.Error(), c.wants)
			}
		})
	}
}

// TestBuildNamesPreservesUserDictOrder 覆盖 fromUserDict 的插入顺序与 &amp; 清洗。
func TestBuildNamesPreservesUserDictOrder(t *testing.T) {
	userDict := &namesUserDictFixture{
		Source:    "https://example.test/userdict",
		FetchedAt: "2026-01-01",
		Items: []namesUserPair{
			{en: "Zeta Prime", cn: "泽塔Prime"},
			{en: "Alpha Prime", cn: "阿尔法&amp;之灵"},
			{en: "Ash Prime", cn: "Ash Prime"},
			{en: "Zeta Prime", cn: "泽塔Prime（重复）"},
		},
	}
	built, skipped := buildNamesPayload(&namesDictFixture{}, &namesRedirectsFixture{}, userDict)
	if len(skipped) != 0 {
		t.Errorf("skipped = %v", skipped)
	}
	want := []string{"Zeta Prime", "Alpha Prime"}
	if !reflect.DeepEqual(built.FromUserDict, want) {
		t.Fatalf("fromUserDict = %v，期望 %v", built.FromUserDict, want)
	}
	if got := built.Items["Alpha Prime"]; got != "阿尔法&之灵" {
		t.Errorf("items[Alpha Prime] = %q，&amp; 应清洗为 &", got)
	}
	if _, ok := built.Items["Ash Prime"]; ok {
		t.Error("中文名等于英文名的条目不应收录")
	}
}

// TestSpacedCN 钉住「中英之间必须有且只有一个空格」的口径。
//
// 背景：游戏里物品名是「迅发电浆炮 Prime」，灰机词库给的是紧贴的
// 「迅发电浆炮Prime」。界面、复制文本、CSV 一旦各写各的处理就会不一致，
// 所以统一在数据生成时补好，这里把这个函数的行为钉死。
func TestSpacedCN(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"迅发电浆炮Prime", "迅发电浆炮 Prime"},
		{"迅发电浆炮 Prime", "迅发电浆炮 Prime"},   // 幂等
		{"迅发电浆炮  Prime", "迅发电浆炮  Prime"}, // 已有的空格不重复补、也不合并
		{"眼镜蛇&鹤Prime", "眼镜蛇&鹤 Prime"},    // 符号不是拉丁字母，符号两侧不动
		{"MK1-斯特朗", "MK1-斯特朗"},           // 拉丁→连字符→汉字，不补
		{"MK1 斯特朗", "MK1 斯特朗"},           // 已经用空格隔开
		{"赤毒", "赤毒"},                     // 纯中文不动
		{"Forma", "Forma"},               // 纯英文不动
		{"Prime 蓝图", "Prime 蓝图"},
		{"123号", "123 号"},            // 数字与汉字之间也补
		{"  烈火 Prime  ", "烈火 Prime"}, // 首尾空白先裁掉
		{"", ""},
		{"单", "单"},
	}
	for _, c := range cases {
		if got := spacedCN(c.in); got != c.want {
			t.Errorf("spacedCN(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

// TestUsableCN 覆盖 usableCN 的边界。
func TestUsableCN(t *testing.T) {
	cases := []struct {
		cn, en string
		want   bool
	}{
		{"灰烬", "Ash Prime", true},
		{"Ash Prime", "Ash Prime", false},
		{"  ash prime ", "Ash Prime", false},
		{"", "Ash Prime", false},
		{"暂无", "Ash Prime", true}, // 「暂无/保留」是 DictCY 分支的过滤，不是 usableCN 的
		{"保留", "Ash Prime", true},
		{"灰烬&amp;之灵", "Ash Prime", true},
		{"\u3400", "Ash Prime", true},
		{"\u9fff", "Ash Prime", true},
		{"\u3000", "Ash Prime", false},
		// 兼容汉字（U+F900）不在 TS 正则 /[\u3400-\u9FFF]/ 里，usableCN 必须继续拒绝，
		// 否则会改变 data/names.json 的字节。宽口径只给导出的 HasCJK（导入校验）用。
		{"\uf900", "Ash Prime", false},
	}
	for _, c := range cases {
		if got := usableCN(c.cn, c.en); got != c.want {
			t.Errorf("usableCN(%q, %q) = %v，期望 %v", c.cn, c.en, got, c.want)
		}
	}
}

// TestHasCJK 钉住导出给 internal/app 的宽口径（unicode.Han）。
func TestHasCJK(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"后纪 A21", true},
		{"\u3400", true},     // 扩展 A 起点
		{"\u9fff", true},     // 基本区终点
		{"\uf900", true},     // 兼容汉字：比 usableCN 宽的部分
		{"\U00020000", true}, // 扩展 B 起点
		{"Forma", false},
		{"", false},
		{"\u3000", false}, // 全角空格
		{"。", false},      // 中文标点不是汉字
	}
	for _, c := range cases {
		if got := HasCJK(c.in); got != c.want {
			t.Errorf("HasCJK(%q) = %v，期望 %v", c.in, got, c.want)
		}
	}
}
