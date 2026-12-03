package owns

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newStore 在临时目录里打开一个空库。t.TempDir() 由测试框架负责清理。
func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open(%q) 返回错误：%v", dir, err)
	}
	return s, dir
}

// mustSet 调 Set 并在出错时直接结束测试，返回「内容是否真的变了」。
func mustSet(t *testing.T, s *Store, item, part string, count int) bool {
	t.Helper()
	changed, err := s.Set(item, part, count)
	if err != nil {
		t.Fatalf("Set(%q, %q, %d) 返回错误：%v", item, part, count, err)
	}
	return changed
}

// snapshotCounts 取快照里的计数副本。
func snapshotCounts(t *testing.T, s *Store) map[string]int {
	t.Helper()
	return s.Snapshot().Counts
}

// dirNames 列出目录里的全部名字，用于断言没有残留临时文件。
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取目录 %q 失败：%v", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// hasName 判断目录列表里有没有某个名字。
func hasName(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}

// TestOpenMissingFileStartsEmpty 空目录打开必须成功、空库、且不创建文件
// （审查重点 5：首次启动不能因为没文件就报错或落一个空文件）。
func TestOpenMissingFileStartsEmpty(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("空目录 Open 返回错误：%v", err)
	}

	snap := s.Snapshot()
	if snap.Engine != "file" {
		t.Errorf("Snapshot.Engine = %q，想要 file", snap.Engine)
	}
	wantPath := filepath.Join(dir, "owns.json")
	if snap.Path != wantPath {
		t.Errorf("Snapshot.Path = %q，想要 %q", snap.Path, wantPath)
	}
	if s.Path() != wantPath {
		t.Errorf("Path() = %q，想要 %q", s.Path(), wantPath)
	}
	if len(snap.Counts) != 0 {
		t.Errorf("空库 Counts = %v，想要空", snap.Counts)
	}

	if names := dirNames(t, dir); len(names) != 0 {
		t.Errorf("空目录 Open 不应创建任何文件，实际有 %v", names)
	}
}

// TestRoundTrip 写进去的数量重新打开后必须还在；值没变时 Set 不应重复落盘。
func TestRoundTrip(t *testing.T) {
	s, dir := newStore(t)
	if changed := mustSet(t, s, "Ash Prime", "Blueprint", 2); !changed {
		t.Error("首次 Set 应返回 true")
	}
	if got := snapshotCounts(t, s)["Ash Prime|Blueprint"]; got != 2 {
		t.Fatalf("Set 后内存计数 = %d，想要 2", got)
	}
	if changed := mustSet(t, s, "Ash Prime", "Blueprint", 2); changed {
		t.Error("数量没变时 Set 应返回 false（不重复写盘）")
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("重新 Open 失败：%v", err)
	}
	if got := snapshotCounts(t, s2)["Ash Prime|Blueprint"]; got != 2 {
		t.Errorf("重新 Open 后计数 = %d，想要 2", got)
	}
	if got := s2.Snapshot().Engine; got != "file" {
		t.Errorf("重新 Open 后 Engine = %q，想要 file", got)
	}
}

// TestNoTempLeftBehind 每次 Set 都走临时文件 + 改名，结束后不能留下 *.tmp。
func TestNoTempLeftBehind(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 1)
	mustSet(t, s, "Ash Prime", "Neuroptics", 2)
	mustSet(t, s, "Mesa Prime", "Chassis", 1)

	names := dirNames(t, dir)
	if !hasName(names, "owns.json") {
		t.Fatalf("Set 后应写出 owns.json，实际目录：%v", names)
	}
	for _, n := range names {
		if strings.HasSuffix(n, ".tmp") {
			t.Errorf("目录里残留临时文件 %q", n)
		}
	}
}

// TestRecoversFromBackup 主文件被写坏时必须退到 .bak；恢复后的写入也不能
// 把好备份覆盖成坏内容（否则下次损坏就彻底空了）。
func TestRecoversFromBackup(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 2)
	mustSet(t, s, "Ash Prime", "Neuroptics", 1)

	path := s.Path()
	bakPath := path + ".bak"
	if _, err := os.Stat(bakPath); err != nil {
		t.Fatalf("两次 Set 后应生成备份 %s：%v", bakPath, err)
	}
	if err := os.WriteFile(path, []byte("{{{ 这不是 JSON"), 0o644); err != nil {
		t.Fatalf("写坏主文件失败：%v", err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("主文件损坏且有备份时 Open 不应报错：%v", err)
	}
	c := snapshotCounts(t, s2)
	if got := c["Ash Prime|Blueprint"]; got != 2 {
		t.Errorf("从 .bak 恢复后 Blueprint 计数 = %d，想要 2", got)
	}
	if _, ok := c["Ash Prime|Neuroptics"]; ok {
		t.Errorf(".bak 保存的是上一版内容，不应含 Neuroptics；实际 %v", c)
	}

	// 恢复后的第一次写入必须能正常落盘，且不能拿坏主文件去覆盖 .bak。
	mustSet(t, s2, "Mesa Prime", "Chassis", 1)
	if err := os.WriteFile(s2.Path(), []byte("又坏了"), 0o644); err != nil {
		t.Fatalf("再次写坏主文件失败：%v", err)
	}
	s3, err := Open(dir)
	if err != nil {
		t.Fatalf("第二次损坏后 Open 不应报错：%v", err)
	}
	if got := snapshotCounts(t, s3)["Ash Prime|Blueprint"]; got != 2 {
		t.Errorf("第二次恢复后 Blueprint 计数 = %d，想要 2（说明 .bak 被坏文件污染）", got)
	}
}

// TestBackupNotPollutedByCorruptMainFile 进程存活期间主文件被外部改坏后，一次
// Set 不能把坏字节写进 .bak——否则下一次损坏时恢复链就断了，用户数据会悄悄
// 退化成空库（回归：旧实现直接复制未校验的旧主文件）。
func TestBackupNotPollutedByCorruptMainFile(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 1) // 第一次写入：没有旧文件，不会产生 .bak
	mustSet(t, s, "Mesa Prime", "Chassis", 1)  // 第二次写入才把上一版主文件备份成 .bak

	path := s.Path()
	bakPath := path + ".bak"
	if _, err := os.Stat(bakPath); err != nil {
		t.Fatalf("两次 Set 后应生成备份 %s：%v", bakPath, err)
	}

	// 模拟外部把主文件改坏；此时进程仍存活，上次 Open 得到的 valid 还是 true。
	if err := os.WriteFile(path, []byte("外部工具写坏的字节"), 0o644); err != nil {
		t.Fatalf("写坏主文件失败：%v", err)
	}

	// 用户此时点一次 Set：主文件必须写成新的好数据，且 .bak 必须保住上一份好数据。
	if changed := mustSet(t, s, "Nezha Prime", "Blueprint", 1); !changed {
		t.Error("主文件被外部改坏后 Set 仍应成功并返回 true")
	}
	bakRaw, err := os.ReadFile(bakPath)
	if err != nil {
		t.Fatalf("读取备份失败：%v", err)
	}
	doc, err := parseDocument(bakRaw)
	if err != nil {
		t.Fatalf(".bak 被坏主文件污染成不可解析（%v）：%s", err, bakRaw)
	}
	if len(doc.entries) != 1 || doc.entries[0].Key != "Ash Prime|Blueprint" || doc.entries[0].Count != 1 {
		t.Errorf(".bak 应保留上一份好数据（只有 Ash Prime|Blueprint=1），实际：%+v", doc.entries)
	}

	// 主文件再坏一次：Open 必须能从 .bak 恢复到上一版，而不是空库。
	if err := os.WriteFile(path, []byte("又坏了"), 0o644); err != nil {
		t.Fatalf("再次写坏主文件失败：%v", err)
	}
	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("主文件再次损坏后 Open 不应报错：%v", err)
	}
	c := snapshotCounts(t, s2)
	if got := c["Ash Prime|Blueprint"]; got != 1 {
		t.Errorf("恢复后 Blueprint 计数 = %d，想要 1（.bak 被污染会退化成空库）", got)
	}
	if len(c) != 1 {
		t.Errorf("恢复的应是上一版（只有 Ash Prime|Blueprint=1），实际 %v", c)
	}
}

// TestCorruptWithoutBackup 主文件坏且没有 .bak：以空库启动、不报错，
// 并把坏文件改名成 owns.json.corrupt-<时间戳> 留档（绝不悄悄覆盖成空库）。
func TestCorruptWithoutBackup(t *testing.T) {
	dir := t.TempDir()
	s0, err := Open(dir)
	if err != nil {
		t.Fatalf("空目录 Open 失败：%v", err)
	}
	path := s0.Path()
	if err := os.WriteFile(path, []byte("{{{ 坏文件"), 0o644); err != nil {
		t.Fatalf("写坏主文件失败：%v", err)
	}

	var logBuf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(prev)

	s, err := Open(dir)
	if err != nil {
		t.Fatalf("只有坏主文件时 Open 不应报错：%v", err)
	}
	if got := len(snapshotCounts(t, s)); got != 0 {
		t.Errorf("坏文件且无备份时 Counts 应为空，实际有 %d 条", got)
	}

	names := dirNames(t, dir)
	found := false
	for _, n := range names {
		if strings.HasPrefix(n, "owns.json.corrupt-") {
			found = true
		}
	}
	if !found {
		t.Errorf("应把坏文件改名成 owns.json.corrupt-<unix>，实际目录：%v", names)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("坏主文件改名后 %s 不应再存在（Stat err = %v）", path, err)
	}

	logged := logBuf.String()
	if !strings.Contains(logged, "owns") || !strings.Contains(logged, "空库") {
		t.Errorf("应以中文日志说明改用了空库，实际日志：%q", logged)
	}
}

// TestDeleteWhenZero count <= 0 等于删除；删不存在的键不算改动。
func TestDeleteWhenZero(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 2)
	mustSet(t, s, "Ash Prime", "Blueprint", 1)

	if changed := mustSet(t, s, "Ash Prime", "Blueprint", 0); !changed {
		t.Error("把已有记录置 0 应返回 true")
	}
	if _, ok := snapshotCounts(t, s)["Ash Prime|Blueprint"]; ok {
		t.Error("置 0 后键应消失")
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("重新 Open 失败：%v", err)
	}
	if _, ok := snapshotCounts(t, s2)["Ash Prime|Blueprint"]; ok {
		t.Error("重新 Open 后键仍然存在，说明删除没落盘")
	}
	if changed := mustSet(t, s2, "Ash Prime", "Blueprint", 0); changed {
		t.Error("删除不存在的键应返回 false")
	}
}

// TestImportV1Array 前端 v1 导出格式（entries 是数组）；非法条目计入 skipped。
func TestImportV1Array(t *testing.T) {
	s, dir := newStore(t)
	const in = `{
		"app": "warframe-relicdb",
		"kind": "owns",
		"version": 1,
		"exportedAt": "2026-12-03T05:00:00Z",
		"entries": [
			{"key": "Ash Prime|Blueprint", "count": 2, "at": "2026-12-03T04:00:00.000Z"},
			{"key": "缺少分隔符", "count": 9},
			{"key": "Ash Prime|Neuroptics", "count": 1}
		]
	}`
	res, err := s.Import(strings.NewReader(in), "merge")
	if err != nil {
		t.Fatalf("Import 返回错误：%v", err)
	}
	if res.Added != 2 || res.Overwritten != 0 || res.Skipped != 1 {
		t.Errorf("ImportResult = %+v，想要 Added=2 Overwritten=0 Skipped=1", res)
	}
	c := snapshotCounts(t, s)
	if c["Ash Prime|Blueprint"] != 2 || c["Ash Prime|Neuroptics"] != 1 {
		t.Errorf("导入后计数 = %v，想要 Blueprint=2、Neuroptics=1", c)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("重新 Open 失败：%v", err)
	}
	if got := len(snapshotCounts(t, s2)); got != 2 {
		t.Errorf("导入后重新 Open 有 %d 条记录，想要 2", got)
	}
}

// TestImportV2Object entries 是对象（旧版本形状）：值可以是数量，也可以是
// 带 count/at 的对象；其他形状跳过而不是让整个导入失败。
func TestImportV2Object(t *testing.T) {
	s, _ := newStore(t)
	const in = `{
		"app": "warframe-relicdb",
		"kind": "owns",
		"version": 2,
		"entries": {
			"Ash Prime|Blueprint": 3,
			"Mesa Prime|Chassis": {"count": 2, "at": "2026-12-03T04:00:00Z"},
			"Ash Prime|坏值": "nope"
		}
	}`
	res, err := s.Import(strings.NewReader(in), "merge")
	if err != nil {
		t.Fatalf("Import 返回错误：%v", err)
	}
	if res.Added != 2 || res.Overwritten != 0 || res.Skipped != 1 {
		t.Errorf("ImportResult = %+v，想要 Added=2 Overwritten=0 Skipped=1", res)
	}
	c := snapshotCounts(t, s)
	if c["Ash Prime|Blueprint"] != 3 {
		t.Errorf("Blueprint 计数 = %d，想要 3", c["Ash Prime|Blueprint"])
	}
	if c["Mesa Prime|Chassis"] != 2 {
		t.Errorf("Chassis 计数 = %d，想要 2", c["Mesa Prime|Chassis"])
	}
}

// TestImportMergeKeepsLarger merge 模式只补更大的值，小的跳过。
func TestImportMergeKeepsLarger(t *testing.T) {
	s, _ := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 2)

	const smaller = `{"entries":[
		{"key":"Ash Prime|Blueprint","count":1},
		{"key":"Mesa Prime|Chassis","count":5}
	]}`
	res, err := s.Import(strings.NewReader(smaller), "merge")
	if err != nil {
		t.Fatalf("Import 返回错误：%v", err)
	}
	if res.Added != 1 || res.Overwritten != 0 || res.Skipped != 1 {
		t.Errorf("导入较小值时 ImportResult = %+v，想要 Added=1 Overwritten=0 Skipped=1", res)
	}
	c := snapshotCounts(t, s)
	if c["Ash Prime|Blueprint"] != 2 {
		t.Errorf("merge 不应降低已有值，Blueprint = %d，想要 2", c["Ash Prime|Blueprint"])
	}

	const larger = `{"entries":[{"key":"Ash Prime|Blueprint","count":3}]}`
	res, err = s.Import(strings.NewReader(larger), "merge")
	if err != nil {
		t.Fatalf("Import 返回错误：%v", err)
	}
	if res.Added != 0 || res.Overwritten != 1 || res.Skipped != 0 {
		t.Errorf("导入较大值时 ImportResult = %+v，想要 Added=0 Overwritten=1 Skipped=0", res)
	}
	if got := snapshotCounts(t, s)["Ash Prime|Blueprint"]; got != 3 {
		t.Errorf("merge 应取较大值，Blueprint = %d，想要 3", got)
	}
}

// TestImportReplaceClearsFirst replace 模式先清空再写入。
func TestImportReplaceClearsFirst(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 2)
	mustSet(t, s, "Mesa Prime", "Chassis", 1)

	const in = `{"entries":[{"key":"Ash Prime|Blueprint","count":1}]}`
	res, err := s.Import(strings.NewReader(in), "replace")
	if err != nil {
		t.Fatalf("Import 返回错误：%v", err)
	}
	// 清空后 A 是新增，不是覆盖；Mesa 被清掉。
	if res.Added != 1 || res.Overwritten != 0 || res.Skipped != 0 {
		t.Errorf("ImportResult = %+v，想要 Added=1 Overwritten=0 Skipped=0", res)
	}
	c := snapshotCounts(t, s)
	if c["Ash Prime|Blueprint"] != 1 {
		t.Errorf("replace 后 Blueprint = %d，想要 1", c["Ash Prime|Blueprint"])
	}
	if _, ok := c["Mesa Prime|Chassis"]; ok {
		t.Errorf("replace 应先清空，Mesa 不应还在；实际 %v", c)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("重新 Open 失败：%v", err)
	}
	if got := len(snapshotCounts(t, s2)); got != 1 {
		t.Errorf("replace 后重新 Open 有 %d 条记录，想要 1", got)
	}
}

// TestUnwritableDirReportsPath owns.json 位置被目录占住时，Open 或 Set 必须
// 报错，且错误里带上这个路径（用户要能知道是哪个文件出问题）。
func TestUnwritableDirReportsPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "owns.json")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("把 owns.json 占成目录失败：%v", err)
	}

	s, err := Open(dir)
	if err == nil {
		_, err = s.Set("Ash Prime", "Blueprint", 1)
		if err == nil {
			t.Fatal("owns.json 是目录时，Open 或 Set 必须有一个报错")
		}
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("错误信息应包含路径 %q，实际：%v", path, err)
	}
}

// TestExportShapeAndStableOrder 导出形状必须与前端 exportOwns() 兼容：
// 顶层字段固定、entries 按 key 升序、同样数据两次导出字节相同。
func TestExportShapeAndStableOrder(t *testing.T) {
	s, _ := newStore(t)
	mustSet(t, s, "Zephyr Prime", "Blueprint", 1)
	mustSet(t, s, "Ash Prime", "Neuroptics", 2)

	var first, second bytes.Buffer
	if err := s.Export(&first); err != nil {
		t.Fatalf("Export 返回错误：%v", err)
	}
	if err := s.Export(&second); err != nil {
		t.Fatalf("第二次 Export 返回错误：%v", err)
	}
	if first.String() != second.String() {
		t.Errorf("同样数据两次导出应字节相同：\n第一次 %s\n第二次 %s", first.String(), second.String())
	}

	var doc struct {
		App        string `json:"app"`
		Kind       string `json:"kind"`
		Version    int    `json:"version"`
		ExportedAt string `json:"exportedAt"`
		Entries    []struct {
			Key   string `json:"key"`
			Count int    `json:"count"`
			At    string `json:"at"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(first.Bytes(), &doc); err != nil {
		t.Fatalf("导出的 JSON 解析失败：%v", err)
	}
	if doc.App != "warframe-relicdb" || doc.Kind != "owns" || doc.Version != 1 {
		t.Errorf("导出顶层字段 = %q/%q/%d，想要 warframe-relicdb/owns/1", doc.App, doc.Kind, doc.Version)
	}
	if _, err := time.Parse(time.RFC3339, doc.ExportedAt); err != nil {
		t.Errorf("exportedAt = %q 不是 RFC3339：%v", doc.ExportedAt, err)
	}
	if len(doc.Entries) != 2 {
		t.Fatalf("导出 entries 有 %d 条，想要 2", len(doc.Entries))
	}
	if doc.Entries[0].Key != "Ash Prime|Neuroptics" || doc.Entries[1].Key != "Zephyr Prime|Blueprint" {
		t.Errorf("entries 未按 key 升序：%v", []string{doc.Entries[0].Key, doc.Entries[1].Key})
	}
	if doc.Entries[0].Count != 2 || doc.Entries[1].Count != 1 {
		t.Errorf("导出计数 = %d/%d，想要 2/1", doc.Entries[0].Count, doc.Entries[1].Count)
	}
	for _, want := range []string{`"app":"warframe-relicdb"`, `"kind":"owns"`, `"version":1`, `"entries":[`} {
		if !strings.Contains(first.String(), want) {
			t.Errorf("导出 JSON 缺少 %s：%s", want, first.String())
		}
	}
}

// TestImportInvalidMode mode 只接受 merge/replace；其他值返回含该值的中文错误，
// 且不能改动任何数据。
func TestImportInvalidMode(t *testing.T) {
	s, _ := newStore(t)
	const in = `{"entries":[{"key":"Ash Prime|Blueprint","count":1}]}`

	res, err := s.Import(strings.NewReader(in), "覆盖")
	if err == nil {
		t.Fatal("非法 mode 应返回错误")
	}
	if !strings.Contains(err.Error(), "覆盖") {
		t.Errorf("错误信息应包含非法值 \"覆盖\"，实际：%v", err)
	}
	if res != (ImportResult{}) {
		t.Errorf("非法 mode 时 ImportResult = %+v，想要零值", res)
	}
	if got := len(snapshotCounts(t, s)); got != 0 {
		t.Errorf("非法 mode 不应改动数据，实际有 %d 条", got)
	}
}

// TestOpenMissingMainFileRecoversFromBackup 主文件被删掉但 .bak 还在时，Open
// 必须采用备份并立刻把主文件回写；只恢复内存不落盘的话，用户下次启动看到
// 的就是空库，磁盘上那份好备份再也不会被自动读到（v2.0.0 的第一条静默丢
// 数据路径）。
func TestOpenMissingMainFileRecoversFromBackup(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 1)
	mustSet(t, s, "Mesa Prime", "Chassis", 1)
	// .bak 是「上一次写入之前」的主文件快照：再改一次计数（不增删记录），
	// 让 .bak 里正好是两条记录 Ash=1 / Mesa=1。
	mustSet(t, s, "Ash Prime", "Blueprint", 2)

	path := s.Path()
	if err := os.Remove(path); err != nil {
		t.Fatalf("删除主文件失败：%v", err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("主文件缺失且有备份时 Open 不应报错：%v", err)
	}
	c := snapshotCounts(t, s2)
	if len(c) != 2 {
		t.Fatalf("从备份恢复后有 %d 条记录，想要 2：%v", len(c), c)
	}
	if c["Ash Prime|Blueprint"] != 1 || c["Mesa Prime|Chassis"] != 1 {
		t.Errorf("恢复的计数 = %v，想要 Ash=1 / Mesa=1", c)
	}
	if got := s2.Snapshot().Recovered; got != RecoveredBackup {
		t.Errorf("Snapshot.Recovered = %q，想要 %q", got, RecoveredBackup)
	}

	// 恢复后主文件必须已经落盘；再 Open 一次仍是这两条（旧实现整段丢失）。
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("恢复后主文件应已回写，读取失败：%v", err)
	}
	if _, err := parseDocument(raw); err != nil {
		t.Fatalf("恢复后回写的主文件不可解析（%v）：%s", err, raw)
	}
	s3, err := Open(dir)
	if err != nil {
		t.Fatalf("回写后重新 Open 失败：%v", err)
	}
	if got := len(snapshotCounts(t, s3)); got != 2 {
		t.Errorf("回写后重新 Open 有 %d 条记录，想要 2", got)
	}
	if got := s3.Snapshot().Recovered; got != "" {
		t.Errorf("正常读取时 Recovered = %q，想要空", got)
	}
}

// TestRecoverFromBackupWritesMainFile 主文件损坏、.bak 可用时，恢复成功后必须
// 立即持久化主文件，而不是等用户下一次录入（窗口期里退出会再次丢数据）。
func TestRecoverFromBackupWritesMainFile(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 1)
	mustSet(t, s, "Mesa Prime", "Chassis", 1)

	path := s.Path()
	if err := os.WriteFile(path, []byte("{{{ 坏掉的字节"), 0o644); err != nil {
		t.Fatalf("写坏主文件失败：%v", err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("主文件损坏且有备份时 Open 不应报错：%v", err)
	}
	if got := s2.Snapshot().Recovered; got != RecoveredBackup {
		t.Errorf("Snapshot.Recovered = %q，想要 %q", got, RecoveredBackup)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("恢复后主文件应已回写，读取失败：%v", err)
	}
	doc, err := parseDocument(raw)
	if err != nil {
		t.Fatalf("恢复后回写的主文件不可解析（%v）：%s", err, raw)
	}
	// .bak 保存的是上一版：只有第一次写入的 Ash=1。
	if len(doc.entries) != 1 || doc.entries[0].Key != "Ash Prime|Blueprint" || doc.entries[0].Count != 1 {
		t.Errorf("回写的主文件 entries = %+v，想要只有 Ash Prime|Blueprint=1", doc.entries)
	}

	// 坏主文件必须留档（数据打捞能力不能因新补丁倒退），内容就是原始坏字节。
	archived, err := filepath.Glob(path + ".corrupt-*")
	if err != nil {
		t.Fatalf("枚举留档文件失败：%v", err)
	}
	if len(archived) != 1 {
		t.Fatalf("恢复后应恰好有一个 .corrupt-* 留档，实际 %v", archived)
	}
	if raw, err := os.ReadFile(archived[0]); err != nil || string(raw) != "{{{ 坏掉的字节" {
		t.Errorf("留档文件内容 = %q（错误 %v），想要原始坏字节", raw, err)
	}

	// 不依赖再次恢复：直接重开必须读到回写后的内容。
	s3, err := Open(dir)
	if err != nil {
		t.Fatalf("回写后重新 Open 失败：%v", err)
	}
	if got := s3.Snapshot().Recovered; got != "" {
		t.Errorf("正常读取时 Recovered = %q，想要空", got)
	}
	if got := len(snapshotCounts(t, s3)); got != 1 {
		t.Errorf("回写后重新 Open 有 %d 条记录，想要 1", got)
	}
}

// TestEmptyBackupNotAdopted .bak 是「空文档」（合法 JSON、但没有任何条目）时不能
// 当作恢复来源：采用它会把主文件覆盖成空文档，还假报「从备份恢复」。这种情况要
// 落到「无可用备份」分支——以空库启动、把坏主文件留档、Recovered=corrupt。
func TestEmptyBackupNotAdopted(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 1)

	path := s.Path()
	if err := os.WriteFile(path+backupSuffix, []byte(`{"entries":[]}`), 0o644); err != nil {
		t.Fatalf("写空备份失败：%v", err)
	}
	if err := os.WriteFile(path, []byte("{{{ 坏掉的字节"), 0o644); err != nil {
		t.Fatalf("写坏主文件失败：%v", err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("空备份 + 损坏主文件时 Open 不应报错：%v", err)
	}
	if got := s2.Snapshot().Recovered; got != RecoveredCorrupt {
		t.Errorf("Snapshot.Recovered = %q，想要 %q（不能是 %q）", got, RecoveredCorrupt, RecoveredBackup)
	}
	if got := len(snapshotCounts(t, s2)); got != 0 {
		t.Errorf("采用空备份后应有 0 条记录，实际 %d", got)
	}

	// 坏主文件仍然要留档，且内容就是原始坏字节。
	archived, err := filepath.Glob(path + ".corrupt-*")
	if err != nil {
		t.Fatalf("枚举留档文件失败：%v", err)
	}
	if len(archived) != 1 {
		t.Fatalf("应恰好有一个 .corrupt-* 留档，实际 %v", archived)
	}
	if raw, err := os.ReadFile(archived[0]); err != nil || string(raw) != "{{{ 坏掉的字节" {
		t.Errorf("留档文件内容 = %q（错误 %v），想要原始坏字节", raw, err)
	}

	// 空备份必须原样留在磁盘上，不能被当成恢复来源消费掉。
	if raw, err := os.ReadFile(path + backupSuffix); err != nil {
		t.Errorf("空备份应仍在磁盘上，读取失败：%v", err)
	} else if len(raw) == 0 {
		t.Errorf("空备份被清空了，想要保持原字节")
	}
}

// TestImportRejectsEmptyReplace replace 导入一份 entries 为空的合法文档时，必须
// 报错且主文件字节不变——旧实现会静默清空全部记录并返回 0/0/0，界面显示
// 「已取消导入」（v2.0.0 的第二条静默丢数据路径）。
func TestImportRejectsEmptyReplace(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 2)
	mustSet(t, s, "Mesa Prime", "Chassis", 1)

	path := s.Path()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取导入前的主文件失败：%v", err)
	}

	res, err := s.Import(strings.NewReader(`{"entries":[]}`), "replace")
	if err == nil {
		t.Fatalf("replace 导入空 entries 必须返回错误，实际 res = %+v", res)
	}
	for _, want := range []string{"没有任何记录", "拒绝替换"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误信息应包含 %q，实际：%v", want, err)
		}
	}
	if res != (ImportResult{}) {
		t.Errorf("拒绝导入时 ImportResult = %+v，想要零值", res)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取导入后的主文件失败：%v", err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("被拒绝的导入不能改动主文件：\n前 %s\n后 %s", before, after)
	}
	if got := len(snapshotCounts(t, s)); got != 2 {
		t.Errorf("被拒绝的导入不能清空内存记录，实际有 %d 条", got)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("重新 Open 失败：%v", err)
	}
	if got := len(snapshotCounts(t, s2)); got != 2 {
		t.Errorf("重新 Open 后应仍是 2 条，实际 %d 条", got)
	}
}

// TestImportRejectsEmptyMerge merge 导入空文档同样必须报错且不写盘：不能报
// 「成功导入 0 条」让用户以为做了一次有效合并。两种历史形状的空文档都要拒。
func TestImportRejectsEmptyMerge(t *testing.T) {
	for _, in := range []string{`{"entries":[]}`, `{"entries":{}}`} {
		s, dir := newStore(t)
		mustSet(t, s, "Ash Prime", "Blueprint", 2)
		mustSet(t, s, "Mesa Prime", "Chassis", 1)

		path := s.Path()
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s：读取导入前的主文件失败：%v", in, err)
		}

		res, err := s.Import(strings.NewReader(in), "merge")
		if err == nil {
			t.Fatalf("%s：merge 导入空 entries 必须返回错误，实际 res = %+v", in, res)
		}
		if !strings.Contains(err.Error(), "没有任何记录") {
			t.Errorf("%s：错误信息应说明没有记录，实际：%v", in, err)
		}
		if !strings.Contains(err.Error(), "合并") {
			t.Errorf("%s：merge 的错误信息应说明没有可合并内容，实际：%v", in, err)
		}
		if res != (ImportResult{}) {
			t.Errorf("%s：拒绝导入时 ImportResult = %+v，想要零值", in, res)
		}

		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s：读取导入后的主文件失败：%v", in, err)
		}
		if !bytes.Equal(before, after) {
			t.Errorf("%s：被拒绝的 merge 不能改动主文件：\n前 %s\n后 %s", in, before, after)
		}
		if got := len(snapshotCounts(t, s)); got != 2 {
			t.Errorf("%s：被拒绝的 merge 不能改动内存记录，实际有 %d 条", in, got)
		}

		s2, err := Open(dir)
		if err != nil {
			t.Fatalf("%s：重新 Open 失败：%v", in, err)
		}
		if got := len(snapshotCounts(t, s2)); got != 2 {
			t.Errorf("%s：重新 Open 后应仍是 2 条，实际 %d 条", in, got)
		}
	}
}

// TestClearThenMainDeletedStartsEmpty 用户主动清空后，清空前的旧快照不能继续
// 藏在 .bak 里：否则手工删掉主文件（清理 AppData、换目录）会把已清空的记录复活。
func TestClearThenMainDeletedStartsEmpty(t *testing.T) {
	s, dir := newStore(t)
	mustSet(t, s, "Ash Prime", "Blueprint", 1)
	mustSet(t, s, "Mesa Prime", "Chassis", 2)

	if err := s.Clear(); err != nil {
		t.Fatalf("Clear 失败：%v", err)
	}
	if _, err := os.Stat(s.Path() + backupSuffix); !os.IsNotExist(err) {
		t.Fatalf("Clear 之后 .bak 应不存在（Stat 错误 %v），否则删主文件会复活清空前的记录", err)
	}
	if err := os.Remove(s.Path()); err != nil {
		t.Fatalf("手工删除主文件失败：%v", err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("清空后主文件缺失时 Open 不应报错：%v", err)
	}
	if got := snapshotCounts(t, s2); len(got) != 0 {
		t.Fatalf("清空后再启动得到 %d 条记录 %v，想要 0", len(got), got)
	}
	if got := s2.Snapshot().Recovered; got != "" {
		t.Errorf("清空后再启动 Recovered = %q，想要空", got)
	}

	// 也不该因此凭空生出一份主文件把「首次启动」变成假恢复。
	s3, err := Open(dir)
	if err != nil {
		t.Fatalf("再次 Open 失败：%v", err)
	}
	if got := len(snapshotCounts(t, s3)); got != 0 {
		t.Errorf("再次 Open 仍有 %d 条记录，想要 0", got)
	}
}
