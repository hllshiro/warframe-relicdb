package app

// 这个文件用内部测试包（package app）而不是 app_test：API 的取数函数是没导出的
// 字段，只有同包测试才能把它换成「从 data/raw 离线读」的实现。产品代码里它默认
// 走联网抓取，设置页的自检走 WithRawDir。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"warframe-relicdb/internal/dataset"
	"warframe-relicdb/internal/pipeline"
)

// repoData 是仓库里真实的 data/ 目录。go test 的工作目录是包目录。
func repoData(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "data"))
	if err != nil {
		t.Fatalf("解析 data 目录绝对路径失败：%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "relics.json")); err != nil {
		t.Fatalf("仓库里的 data/relics.json 不可读：%v", err)
	}
	return dir
}

// newOfflineSyncAPI 构造一个「完全离线」的 API：数据集来自仓库 data/，
// 用户目录是临时目录，取数函数直接读 data/raw 的缓存。
func newOfflineSyncAPI(t *testing.T) (*API, *dataset.Store, string) {
	t.Helper()
	dataDir := repoData(t)
	userDir := t.TempDir()
	ds, err := dataset.NewStore(os.DirFS(dataDir), userDir)
	if err != nil {
		t.Fatalf("构造 dataset.Store 失败：%v", err)
	}
	api := NewAPI(ds, nil)
	api.fetchRaw = func(ctx context.Context, target string) (pipeline.RawModules, error) {
		rawDir := filepath.Join(dataDir, "raw")
		if target == syncTargetVersions {
			// 版本模块快照单独放在 data/raw/versions/ 下。
			return pipeline.LoadVersionModules(filepath.Join(rawDir, "versions"))
		}
		return pipeline.LoadRaw(rawDir)
	}
	return api, ds, userDir
}

// copyNamesWithPrefix 把仓库 names.json 里每个物品的中文名加上前缀，写到用户目录，
// 用来证明「用户导入的快照优先于内嵌基线」。
func copyNamesWithPrefix(t *testing.T, userDir, prefix string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoData(t), "names.json"))
	if err != nil {
		t.Fatalf("读仓库 names.json 失败：%v", err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("解析仓库 names.json 失败：%v", err)
	}
	items, ok := file["items"].(map[string]any)
	if !ok {
		t.Fatal("仓库 names.json 缺少 items 对象")
	}
	for en, cn := range items {
		text, _ := cn.(string)
		items[en] = prefix + text
	}
	out, err := json.Marshal(file)
	if err != nil {
		t.Fatalf("编码测试用 names.json 失败：%v", err)
	}
	dir := filepath.Join(userDir, "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建用户数据目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "names.json"), out, 0o644); err != nil {
		t.Fatalf("写测试用 names.json 失败：%v", err)
	}
}

// TestSyncOfflineWritesAndReloads 钉住主流程：离线同步遗物 → 文件写到用户目录 →
// 条目数与内嵌一致（800）→ Store 重新加载并切到用户数据 → 中文名来自内嵌基线。
func TestSyncOfflineWritesAndReloads(t *testing.T) {
	api, ds, userDir := newOfflineSyncAPI(t)
	before := ds.Revision()

	res, err := api.Sync(context.Background(), "relics")
	if err != nil {
		t.Fatalf("Sync(relics) 失败：%v", err)
	}

	wantPath := filepath.Join(userDir, "data", "relics.json")
	if res.Target != wantPath {
		t.Fatalf("Target = %q，期望 %q", res.Target, wantPath)
	}
	if res.Entries != 800 {
		t.Fatalf("Entries = %d，期望 800", res.Entries)
	}
	if res.Bytes <= 0 {
		t.Fatalf("Bytes = %d，期望大于 0", res.Bytes)
	}

	if got := ds.Revision(); got != before+1 {
		t.Fatalf("Revision = %d，期望 %d（Reload 后 +1）", got, before+1)
	}
	st := ds.Status()
	if st.Source != "user" || st.Path != wantPath || st.Relics != 800 {
		t.Fatalf("Status = %+v，期望 source=user path=%s relics=800", st, wantPath)
	}

	// 写出的文件本身也要能解析，且中文名不是空的（否则就是 R21 说的静默退化）。
	raw, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("读同步产物失败：%v", err)
	}
	var out dataset.Dataset
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("解析同步产物失败：%v", err)
	}
	if len(out.Relics) != 800 {
		t.Fatalf("产物里的遗物数 = %d，期望 800", len(out.Relics))
	}
	hasCN := false
	for _, relic := range out.Relics {
		for _, drop := range relic.Drops {
			if drop.ItemCN != nil && *drop.ItemCN != "" {
				hasCN = true
				break
			}
		}
		if hasCN {
			break
		}
	}
	if !hasCN {
		t.Fatal("同步产物的掉落里一个中文名都没有：中文名基线没有被用上")
	}
	if got := api.Info().NamesSource; got != namesSourceEmbedded {
		t.Fatalf("NamesSource = %q，期望 %q", got, namesSourceEmbedded)
	}
}

// TestSyncVersionsWritesAndReloads 覆盖版本索引分支：条目 162、meta 与遗物库一致。
func TestSyncVersionsWritesAndReloads(t *testing.T) {
	api, ds, userDir := newOfflineSyncAPI(t)
	before := ds.Revision()

	res, err := api.Sync(context.Background(), "versions")
	if err != nil {
		t.Fatalf("Sync(versions) 失败：%v", err)
	}
	if res.Entries != 162 {
		t.Fatalf("Entries = %d，期望 162", res.Entries)
	}
	if got := ds.Revision(); got != before+1 {
		t.Fatalf("Revision = %d，期望 %d", got, before+1)
	}

	raw, err := os.ReadFile(filepath.Join(userDir, "data", "versions.json"))
	if err != nil {
		t.Fatalf("读版本索引产物失败：%v", err)
	}
	var out dataset.Versions
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("解析版本索引产物失败：%v", err)
	}
	if out.Meta.Total != 176 || out.Meta.Matched != 162 || len(out.Items) != 162 {
		t.Fatalf("meta = {total:%d matched:%d items:%d}，期望 {176 162 162}",
			out.Meta.Total, out.Meta.Matched, len(out.Items))
	}
}

// TestSyncUnknownTargetRejected 未知目标必须直接拒绝，不能猜成遗物。
func TestSyncUnknownTargetRejected(t *testing.T) {
	api, ds, _ := newOfflineSyncAPI(t)
	before := ds.Revision()
	_, err := api.Sync(context.Background(), "nope")
	if err == nil {
		t.Fatal("Sync(nope) 应当报错，实际返回 nil")
	}
	if !strings.Contains(err.Error(), "未知的同步目标") {
		t.Fatalf("错误 = %q，期望含 %q", err, "未知的同步目标")
	}
	if got := ds.Revision(); got != before {
		t.Fatalf("失败后 Revision = %d，期望不变（%d）", got, before)
	}
}

// TestSyncRelicsRefusesWithoutNamesBaseline 是 R21 的核心：没有中文名基线时
// 宁可不写盘，也不能产出一份全英文的 relics.json 顶掉内嵌的好数据。
func TestSyncRelicsRefusesWithoutNamesBaseline(t *testing.T) {
	dataDir := repoData(t)
	relics, err := os.ReadFile(filepath.Join(dataDir, "relics.json"))
	if err != nil {
		t.Fatalf("读内嵌 relics.json 失败：%v", err)
	}
	versions, err := os.ReadFile(filepath.Join(dataDir, "versions.json"))
	if err != nil {
		t.Fatalf("读内嵌 versions.json 失败：%v", err)
	}
	// 故意只放 relics/versions，没有 names.json：模拟「内嵌漏了中文名基线」。
	embedded := fstest.MapFS{
		"relics.json":   {Data: relics},
		"versions.json": {Data: versions},
	}
	userDir := t.TempDir()
	ds, err := dataset.NewStore(embedded, userDir)
	if err != nil {
		t.Fatalf("构造不带 names 的 Store 失败：%v", err)
	}
	api := NewAPI(ds, nil)
	api.fetchRaw = func(context.Context, string) (pipeline.RawModules, error) {
		return pipeline.LoadRaw(filepath.Join(dataDir, "raw"))
	}

	_, err = api.Sync(context.Background(), "relics")
	if err == nil {
		t.Fatal("没有中文名基线时 Sync 应当报错，实际成功")
	}
	if !strings.Contains(err.Error(), "中文名基线") {
		t.Fatalf("错误 = %q，期望含 %q", err, "中文名基线")
	}
	if _, statErr := os.Stat(filepath.Join(userDir, "data", "relics.json")); !os.IsNotExist(statErr) {
		t.Fatalf("同步失败却写出了 relics.json（stat 错误 = %v）", statErr)
	}
}

// TestSyncRelicsPrefersUserNames 钉住 R21 的优先级：用户快照 > 内嵌基线。
func TestSyncRelicsPrefersUserNames(t *testing.T) {
	api, ds, userDir := newOfflineSyncAPI(t)
	copyNamesWithPrefix(t, userDir, "测试·")
	if got := api.Info().NamesSource; got != namesSourceUser {
		t.Fatalf("NamesSource = %q，期望 %q", got, namesSourceUser)
	}
	if _, err := api.Sync(context.Background(), "relics"); err != nil {
		t.Fatalf("Sync(relics) 失败：%v", err)
	}
	raw, err := os.ReadFile(filepath.Join(userDir, "data", "relics.json"))
	if err != nil {
		t.Fatalf("读同步产物失败：%v", err)
	}
	var out dataset.Dataset
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("解析同步产物失败：%v", err)
	}
	for _, relic := range out.Relics {
		for _, drop := range relic.Drops {
			if drop.ItemCN != nil && strings.HasPrefix(*drop.ItemCN, "测试·") {
				// 成功用上用户快照；顺带确认 Store 也切到了用户数据。
				if st := ds.Status(); st.Source != "user" {
					t.Fatalf("Status.Source = %q，期望 user", st.Source)
				}
				return
			}
		}
	}
	t.Fatal("同步产物里没有带用户快照前缀的中文名：用户 names.json 没有被优先使用")
}

// TestSyncRefusesThinNamesSnapshot 防止「导入了一份只有几条的快照」把整体中文名
// 冲成空：条目数不足视为不可用基线，拒绝写盘且保留已有文件。
func TestSyncRefusesThinNamesSnapshot(t *testing.T) {
	api, ds, userDir := newOfflineSyncAPI(t)
	dataDir := filepath.Join(userDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("创建用户数据目录失败：%v", err)
	}
	thin := []byte(`{"items":{"Ash Prime":"阿什"}}`)
	if err := os.WriteFile(filepath.Join(dataDir, "names.json"), thin, 0o644); err != nil {
		t.Fatalf("写瘦快照失败：%v", err)
	}
	sentinel := []byte(`{"sentinel":true}`)
	relicPath := filepath.Join(dataDir, "relics.json")
	if err := os.WriteFile(relicPath, sentinel, 0o644); err != nil {
		t.Fatalf("写哨兵文件失败：%v", err)
	}

	_, err := api.Sync(context.Background(), "relics")
	if err == nil {
		t.Fatal("快照条目过少时 Sync 应当报错，实际成功")
	}
	if !strings.Contains(err.Error(), "中文名") {
		t.Fatalf("错误 = %q，期望提到中文名", err)
	}
	got, readErr := os.ReadFile(relicPath)
	if readErr != nil {
		t.Fatalf("读回哨兵文件失败：%v", readErr)
	}
	if string(got) != string(sentinel) {
		t.Fatalf("同步失败却改写了已有文件：%q", got)
	}
	if st := ds.Status(); st.Source != "embedded" {
		t.Fatalf("Status.Source = %q，期望仍为 embedded", st.Source)
	}
}

// TestCheckSyncEntryCount 单测写盘前的条目数下限（R22 步骤 4）。
func TestCheckSyncEntryCount(t *testing.T) {
	cases := []struct {
		target  string
		entries int
		wantErr bool
	}{
		{"relics", 800, false},
		{"relics", 500, false},
		{"relics", 499, true},
		{"versions", 162, false},
		{"versions", 150, false},
		{"versions", 149, true},
	}
	for _, c := range cases {
		err := checkSyncEntryCount(c.target, c.entries)
		if (err != nil) != c.wantErr {
			t.Fatalf("checkSyncEntryCount(%q, %d) = %v，wantErr=%v", c.target, c.entries, err, c.wantErr)
		}
		if err != nil && !strings.Contains(err.Error(), "已取消写盘") {
			t.Fatalf("错误 = %q，期望说明已取消写盘", err)
		}
	}
}

// englishOnlyNames 生成一份「条目数达标、但值全是英文」的中文名快照，
// 用来钉住「选错文件」这条：光看条目数挡不住全英文的壳子。
func englishOnlyNames(n int) []byte {
	items := make(map[string]string, n)
	for i := 0; i < n; i++ {
		key := fmt.Sprintf("Item %04d", i)
		items[key] = key
	}
	doc := map[string]any{"items": items}
	out, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return out
}

// TestImportNamesValidation 不弹对话框，直接测导入前的快照校验：
// 缺 items / 条目太少 / 不是 JSON / 值全英文都要拒绝，且错误信息点名原因；
// 内嵌基线豁免中文名检查。
func TestImportNamesValidation(t *testing.T) {
	real, err := os.ReadFile(filepath.Join(repoData(t), "names.json"))
	if err != nil {
		t.Fatalf("读仓库 names.json 失败：%v", err)
	}
	if _, err := validateNamesSnapshot("names.json", real, true); err != nil {
		t.Fatalf("真实快照（用户导入路径）被拒绝：%v", err)
	}
	if _, err := validateNamesSnapshot("内嵌 names.json", real, false); err != nil {
		t.Fatalf("真实快照（内嵌基线路径）被拒绝：%v", err)
	}
	english := englishOnlyNames(600)
	if _, err := validateNamesSnapshot("内嵌 names.json", english, false); err != nil {
		t.Fatalf("内嵌基线应豁免中文名检查，实际被拒绝：%v", err)
	}
	if _, err := validateNamesSnapshot("names.json", english, true); err == nil {
		t.Fatal("全英文快照：用户导入路径应当拒绝，实际通过")
	} else if !strings.Contains(err.Error(), "没有中文名") || !strings.Contains(err.Error(), "可能选错了文件") {
		t.Fatalf("全英文快照的错误 = %q，期望说明没有中文名、可能选错了文件", err)
	}
	for _, c := range []struct {
		name string
		data string
		want string
	}{
		{"不是 JSON", "{ 坏掉的字节", "中文名快照"},
		{"条目太少", `{"items":{"Ash Prime":"阿什"}}`, "至少"},
		{"没有 items", `{"meta":{}}`, "至少"},
	} {
		if _, err := validateNamesSnapshot("names.json", []byte(c.data), true); err == nil {
			t.Fatalf("%s：应当拒绝，实际通过", c.name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s：错误 = %q，期望含 %q", c.name, err, c.want)
		}
	}
}

// TestSyncValidatesNamesBeforeFetch 钉住调用顺序：用户快照坏了要在联网前就报错，
// 不能先下载几 MB 模块才说「快照无效」（评审 fix round 1 第 4 条）。
func TestSyncValidatesNamesBeforeFetch(t *testing.T) {
	api, _, userDir := newOfflineSyncAPI(t)
	dir := filepath.Join(userDir, "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建用户数据目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "names.json"), []byte("{{{ 这不是 JSON"), 0o644); err != nil {
		t.Fatalf("写入坏的中文名快照失败：%v", err)
	}
	called := false
	api.fetchRaw = func(context.Context, string) (pipeline.RawModules, error) {
		called = true
		return nil, errors.New("不应在中文名校验失败后取数")
	}

	_, err := api.Sync(context.Background(), "relics")
	if err == nil {
		t.Fatal("用户中文名快照损坏时 Sync 应报错，实际成功")
	}
	if !strings.Contains(err.Error(), "中文名快照") {
		t.Fatalf("错误 = %q，期望点名中文名快照", err)
	}
	if called {
		t.Fatal("中文名快照无效时不应先取数（应先校验再联网）")
	}
}

// TestSyncVersionsImmediatelyVisible 钉住 R39：同步写出的 versions.json 必须
// 立刻被 API.Versions 用上，而不是写完之后永远读内嵌。
func TestSyncVersionsImmediatelyVisible(t *testing.T) {
	api, _, userDir := newOfflineSyncAPI(t)
	before, err := api.Versions()
	if err != nil {
		t.Fatalf("同步前 Versions 失败：%v", err)
	}
	beforeStamp := before.Meta.GeneratedAt

	res, err := api.Sync(context.Background(), "versions")
	if err != nil {
		t.Fatalf("Sync(versions) 失败：%v", err)
	}
	after, err := api.Versions()
	if err != nil {
		t.Fatalf("同步后 Versions 失败：%v", err)
	}
	if after.Meta.GeneratedAt == beforeStamp {
		t.Fatalf("同步后版本索引没生效：GeneratedAt 仍是内嵌的 %q", beforeStamp)
	}
	if len(after.Items) != res.Entries {
		t.Fatalf("同步后 Items = %d 条，期望等于同步结果 %d 条", len(after.Items), res.Entries)
	}

	// 内存里的结果要与刚落盘的用户文件一致，不能只是「变了」。
	raw, err := os.ReadFile(filepath.Join(userDir, "data", "versions.json"))
	if err != nil {
		t.Fatalf("读用户 versions.json 失败：%v", err)
	}
	var onDisk dataset.Versions
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("解析用户 versions.json 失败：%v", err)
	}
	if onDisk.Meta.GeneratedAt != after.Meta.GeneratedAt {
		t.Fatalf("内存 GeneratedAt = %q，落盘 = %q，两者应一致", after.Meta.GeneratedAt, onDisk.Meta.GeneratedAt)
	}
}
