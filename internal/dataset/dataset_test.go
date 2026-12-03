package dataset

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// realData 是仓库里真实的 data/ 目录，测试一律拿它当内嵌数据源。
// go test 的工作目录是包目录，所以这是 wiki/data。
func realData(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "data"))
	if err != nil {
		t.Fatalf("解析 data 目录绝对路径失败：%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "relics.json")); err != nil {
		t.Fatalf("找不到真实数据 %s：%v", dir, err)
	}
	return dir
}

// newRealFS 以真实 data/ 为根构造内嵌数据源。
func newRealFS(t *testing.T) fs.FS {
	t.Helper()
	return os.DirFS(realData(t))
}

// newRealStore 用真实 data/ 建一个不带用户目录的 Store。
func newRealStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(newRealFS(t), "")
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	return s
}

// writeUserRelics 复制真实 relics.json 到 <userDir>/data/relics.json，
// 改写 stats.generatedAt / meta.generatedAt 两个时间戳（空串表示不改）。
func writeUserRelics(t *testing.T, userDir, statsStamp, metaStamp string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(realData(t), "relics.json"))
	if err != nil {
		t.Fatalf("读取真实 relics.json 失败：%v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("解析真实 relics.json 失败：%v", err)
	}
	if statsStamp != "" {
		doc["stats"].(map[string]any)["generatedAt"] = statsStamp
	}
	if metaStamp != "" {
		doc["meta"].(map[string]any)["generatedAt"] = metaStamp
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("序列化用户 relics.json 失败：%v", err)
	}
	dir := filepath.Join(userDir, "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建用户 data 目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "relics.json"), out, 0o644); err != nil {
		t.Fatalf("写入用户 relics.json 失败：%v", err)
	}
}

func TestLoadRealData(t *testing.T) {
	s := newRealStore(t)
	d := s.Dataset()
	if d == nil {
		t.Fatal("Dataset() 返回 nil")
	}
	st := s.Status()
	if st.Source != "embedded" {
		t.Errorf("Source = %q，想要 embedded", st.Source)
	}
	if st.Relics != 800 {
		t.Errorf("Status.Relics = %d，想要 800", st.Relics)
	}
	if st.Items != 176 {
		t.Errorf("Status.Items = %d，想要 176", st.Items)
	}
	if len(d.Relics) != 800 {
		t.Errorf("len(Relics) = %d，想要 800", len(d.Relics))
	}
	if len(d.Items) != 176 {
		t.Errorf("len(Items) = %d，想要 176", len(d.Items))
	}
	// Status 的四个计数是 stats 映射，不是结构体透传；顺带核对 GeneratedAt 来源。
	if got, want := st.GeneratedAt, d.Stats.GeneratedAt; got != want {
		t.Errorf("Status.GeneratedAt = %q，想要 stats.generatedAt %q", got, want)
	}
	if st.GeneratedAt == "" {
		t.Error("Status.GeneratedAt 为空")
	}
}

func TestVaultedCount(t *testing.T) {
	s := newRealStore(t)
	d := s.Dataset()
	vaulted := 0
	for _, r := range d.Relics {
		if r.Vaulted {
			vaulted++
		}
	}
	if vaulted != 759 {
		t.Errorf("vaulted==true 的遗物数 = %d，想要 759", vaulted)
	}
	if s.Status().Vaulted != 759 {
		t.Errorf("Status.Vaulted = %d，想要 759", s.Status().Vaulted)
	}
}

func TestCNCoverage(t *testing.T) {
	s := newRealStore(t)
	d := s.Dataset()
	withCN := 0
	for _, it := range d.Items {
		if it.ItemCN != nil {
			withCN++
		}
	}
	if withCN != 116 {
		t.Errorf("有 itemCN 的物品数 = %d，想要 116", withCN)
	}
	vanguard := 0
	for _, r := range d.Relics {
		if strings.HasPrefix(r.NameCN, "Vanguard ") {
			vanguard++
		}
	}
	if vanguard != 4 {
		t.Errorf("NameCN 以 \"Vanguard \" 开头的遗物数 = %d，想要 4", vanguard)
	}
}

func TestUserOverrideNewerWins(t *testing.T) {
	userDir := t.TempDir()
	writeUserRelics(t, userDir, "2099-01-01T00:00:00.000Z", "")

	s, err := NewStore(os.DirFS(realData(t)), userDir)
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	st := s.Status()
	if st.Source != "user" {
		t.Errorf("Source = %q，想要 user", st.Source)
	}
	wantPath := filepath.Join(userDir, "data", "relics.json")
	if st.Path != wantPath {
		t.Errorf("Path = %q，想要 %q", st.Path, wantPath)
	}
	if st.GeneratedAt != "2099-01-01T00:00:00.000Z" {
		t.Errorf("GeneratedAt = %q，想要用户文件的时间戳", st.GeneratedAt)
	}
}

func TestStaleUserOverrideIgnored(t *testing.T) {
	userDir := t.TempDir()
	// 两个时间戳都改成 2000 年，任何比较方式下都应判定为更旧。
	writeUserRelics(t, userDir, "2000-01-01T00:00:00.000Z", "2000-01-01")

	s, err := NewStore(os.DirFS(realData(t)), userDir)
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	if got := s.Status().Source; got != "embedded" {
		t.Errorf("Source = %q，想要 embedded", got)
	}
}

func TestCorruptUserOverrideIgnored(t *testing.T) {
	userDir := t.TempDir()
	dir := filepath.Join(userDir, "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建用户 data 目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "relics.json"), []byte("{{{ 这不是 JSON"), 0o644); err != nil {
		t.Fatalf("写入坏 JSON 失败：%v", err)
	}

	s, err := NewStore(os.DirFS(realData(t)), userDir)
	if err != nil {
		t.Fatalf("用户文件损坏时 NewStore 不应报错，实际：%v", err)
	}
	if got := s.Status().Source; got != "embedded" {
		t.Errorf("Source = %q，想要 embedded", got)
	}
	if len(s.Dataset().Relics) != 800 {
		t.Errorf("回退到内嵌数据后 len(Relics) = %d，想要 800", len(s.Dataset().Relics))
	}
}

// TestRevision 记录 Revision 语义：NewStore 首次加载算一次成功，从 1 开始；
// 每次 Reload 成功再 +1。
func TestRevision(t *testing.T) {
	s := newRealStore(t)
	if got := s.Revision(); got != 1 {
		t.Fatalf("NewStore 后 Revision() = %d，想要 1", got)
	}
	if err := s.Reload(); err != nil {
		t.Fatalf("Reload 失败：%v", err)
	}
	if got := s.Revision(); got != 2 {
		t.Errorf("Reload 后 Revision() = %d，想要 2", got)
	}
}

// TestStampOfFallback 验证时间戳取值顺序与三种布局：优先 stats、退回 meta，
// 都解析不了时是零值（零值在覆盖规则里等同于「不可用」）。
func TestStampOfFallback(t *testing.T) {
	cases := []struct {
		name      string
		stats     string
		meta      string
		want      string // RFC3339 格式化后的期望值；空串表示零值
		checkTime bool
	}{
		{name: "完整 ISO 毫秒", stats: "2026-12-03T03:14:21.018Z", want: "2026-12-03T03:14:21.018Z", checkTime: true},
		{name: "stats 为空退回 meta 日期", stats: "", meta: "2026-11-29", want: "2026-11-29T00:00:00Z", checkTime: true},
		{name: "全部为空", stats: "", meta: "", checkTime: false},
		{name: "格式不可识别", stats: "昨天", meta: "前天", checkTime: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := &Dataset{}
			d.Stats.GeneratedAt = c.stats
			d.Meta.GeneratedAt = c.meta
			got := stampOf(d)
			if !c.checkTime {
				if !got.IsZero() {
					t.Errorf("stampOf = %v，想要零值", got)
				}
				return
			}
			if got.IsZero() {
				t.Fatalf("stampOf 返回零值，想要 %s", c.want)
			}
			if s := got.UTC().Format(time.RFC3339Nano); s != c.want {
				t.Errorf("stampOf = %s，想要 %s", s, c.want)
			}
		})
	}
	if !stampOf(nil).IsZero() {
		t.Error("stampOf(nil) 应为零值")
	}
}
