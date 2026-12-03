package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"warframe-relicdb/internal/app"
	"warframe-relicdb/internal/dataset"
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

// newRealStore 用真实 data/ 建一个不带用户目录的 Store。
func newRealStore(t *testing.T) *dataset.Store {
	t.Helper()
	s, err := dataset.NewStore(os.DirFS(realData(t)), "")
	if err != nil {
		t.Fatalf("NewStore 失败：%v", err)
	}
	return s
}

// TestDatasetReturnsSameAsStore 断言 API.Dataset 只转发 Store 缓存的指针：
// 不拷贝、不重新加载，所以两次调用拿到的是同一个地址。
func TestDatasetReturnsSameAsStore(t *testing.T) {
	ds := newRealStore(t)
	api := app.NewAPI(ds, nil)

	got, err := api.Dataset()
	if err != nil {
		t.Fatalf("API.Dataset() 返回错误：%v", err)
	}
	if got == nil {
		t.Fatal("API.Dataset() 返回 nil")
	}
	if got != ds.Dataset() {
		t.Fatal("API.Dataset() 与 Store.Dataset() 不是同一个指针，说明做了拷贝或重新加载")
	}
}

// TestStatusReportsEmbedded 断言 API.Status 透出内嵌数据的来源与计数。
// 测试没有用户目录，所以来源必须是 embedded、path 为空串。
func TestStatusReportsEmbedded(t *testing.T) {
	api := app.NewAPI(newRealStore(t), nil)

	st, err := api.Status()
	if err != nil {
		t.Fatalf("API.Status() 返回错误：%v", err)
	}
	if st.Source != "embedded" {
		t.Fatalf("status.source = %q，期望 embedded", st.Source)
	}
	if st.Path != "" {
		t.Fatalf("status.path = %q，没有用户目录时应为空串", st.Path)
	}
	if st.Relics != 800 {
		t.Fatalf("status.relics = %d，期望 800", st.Relics)
	}
	if st.Items != 176 {
		t.Fatalf("status.items = %d，期望 176", st.Items)
	}
}

// TestVersionsNonEmpty 断言 API.Versions 透出真实的版本索引。
// 条数是 162 不是 176：versions.json 只覆盖 matched 的 162 件物品。
func TestVersionsNonEmpty(t *testing.T) {
	api := app.NewAPI(newRealStore(t), nil)

	v, err := api.Versions()
	if err != nil {
		t.Fatalf("API.Versions() 返回错误：%v", err)
	}
	if v == nil {
		t.Fatal("API.Versions() 返回 nil")
	}
	if len(v.Items) != 162 {
		t.Fatalf("versions.items = %d 条，期望 162", len(v.Items))
	}
	if v.Meta.Matched != 162 {
		t.Fatalf("versions.meta.matched = %d，期望 162", v.Meta.Matched)
	}
}
