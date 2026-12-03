package app_test

import (
	"strings"
	"testing"

	"warframe-relicdb/internal/app"
	"warframe-relicdb/internal/owns"
)

// newOwnsStore 在临时目录里开一个拥有记录存储；目录随测试结束删掉。
func newOwnsStore(t *testing.T) *owns.Store {
	t.Helper()
	st, err := owns.Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开拥有记录存储失败：%v", err)
	}
	return st
}

// TestSetOwnThenOwns：SetOwn 写进去的部件，Owns 能原样读回来。
func TestSetOwnThenOwns(t *testing.T) {
	api := app.NewAPI(nil, newOwnsStore(t))

	if err := api.SetOwn("Ash Prime", "Blueprint", 2); err != nil {
		t.Fatalf("SetOwn 失败：%v", err)
	}
	got := api.Owns().Counts["Ash Prime|Blueprint"]
	if got != 2 {
		t.Fatalf(`Owns().Counts["Ash Prime|Blueprint"] = %d，想要 2`, got)
	}
}

// TestSetOwnRejectsNegative：负数量归一为 0，也就是删除这条记录，且不报错。
func TestSetOwnRejectsNegative(t *testing.T) {
	api := app.NewAPI(nil, newOwnsStore(t))

	if err := api.SetOwn("Ash Prime", "Blueprint", 3); err != nil {
		t.Fatalf("SetOwn 失败：%v", err)
	}
	if err := api.SetOwn("Ash Prime", "Blueprint", -1); err != nil {
		t.Fatalf("SetOwn(-1) 应当归一为删除且不报错，实际报错：%v", err)
	}
	if got := api.Owns().Counts["Ash Prime|Blueprint"]; got != 0 {
		t.Fatalf("SetOwn(-1) 后 Counts 里 should 已经删掉该键，实际 = %d", got)
	}
}

// TestOwnsEngineIsFile：存储已换成 Go 写的用户目录文件。
func TestOwnsEngineIsFile(t *testing.T) {
	api := app.NewAPI(nil, newOwnsStore(t))

	if got := api.Owns().Engine; got != "file" {
		t.Fatalf("Owns().Engine = %q，想要 \"file\"", got)
	}
}

// TestOwnsUnavailableWhenStoreIsNil：用户目录不可写时不能拿空数据冒充「一条都没有」，
// 必须明确报告 unavailable，写入方法返回中文错误（R10 第 1 条）。
func TestOwnsUnavailableWhenStoreIsNil(t *testing.T) {
	api := app.NewAPI(nil, nil)

	snap := api.Owns()
	if snap.Engine != app.EngineUnavailable {
		t.Fatalf("Owns().Engine = %q，想要 %q", snap.Engine, app.EngineUnavailable)
	}
	if snap.Counts != nil {
		t.Fatalf("不可用时 Counts 应当是 nil（区别于空库），实际 %v", snap.Counts)
	}

	err := api.SetOwn("Ash Prime", "Blueprint", 1)
	if err == nil {
		t.Fatal("存储不可用时 SetOwn 应当报错，实际没报错")
	}
	if !strings.Contains(err.Error(), "已拥有功能不可用") {
		t.Fatalf("SetOwn 的错误缺少中文原因：%v", err)
	}
}
