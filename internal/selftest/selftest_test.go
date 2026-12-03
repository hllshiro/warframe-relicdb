package selftest

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// realData 是仓库里真实的 data/ 目录。
// go test 的工作目录是包目录，所以这是 wiki/data。
func realData(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "data"))
	if err != nil {
		t.Fatalf("解析 data 目录绝对路径失败：%v", err)
	}
	return dir
}

// captureStdout 临时把 os.Stdout 换成管道写端，跑完 fn 后返回捕获到的输出。
//
// Check 直接写 os.Stdout（没有注入的 writer 字段），所以测试只能这样抓它；
// 恢复放在 t.Cleanup 里，fn 里 t.Fatalf 也不会让 stdout 一直挂着。
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("创建管道失败：%v", err)
	}
	old := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })
	// fn 里 t.Fatalf 会直接 Goexit，下面的关闭代码不会执行；在 cleanup 里再关一次，
	// 否则读 goroutine 永远堵在 io.Copy 上（重复 Close 只返回 error，忽略即可）。
	t.Cleanup(func() {
		_ = w.Close()
		_ = r.Close()
	})

	read := make(chan string, 1)
	go func() {
		var sb strings.Builder
		_, _ = io.Copy(&sb, r)
		read <- sb.String()
	}()

	fn()

	os.Stdout = old
	if err := w.Close(); err != nil {
		t.Fatalf("关闭管道写端失败：%v", err)
	}
	out := <-read
	if err := r.Close(); err != nil {
		t.Fatalf("关闭管道读端失败：%v", err)
	}
	return out
}

func TestCheckerCountsFailures(t *testing.T) {
	c := &Checker{}
	captureStdout(t, func() {
		c.Check("ok", true, "")
		c.Check("bad", false, "boom")
	})
	if c.Pass != 1 || c.Fail != 1 {
		t.Fatalf("pass=%d fail=%d", c.Pass, c.Fail)
	}
	var sb strings.Builder
	c.Report(&sb)
	if !strings.Contains(sb.String(), "RESULT FAIL pass=1 fail=1 skip=0") {
		t.Fatalf("report = %q", sb.String())
	}
}

func TestCheckPassWithoutDetail(t *testing.T) {
	c := &Checker{}
	out := captureStdout(t, func() { c.Check("加载内嵌数据", true, "") })
	if want := "PASS  加载内嵌数据\n"; out != want {
		t.Fatalf("输出 = %q，期望 %q", out, want)
	}
	if c.Pass != 1 || c.Fail != 0 {
		t.Fatalf("pass=%d fail=%d", c.Pass, c.Fail)
	}
}

func TestCheckPassWithDetail(t *testing.T) {
	c := &Checker{}
	out := captureStdout(t, func() { c.Check("IPC API.Dataset", true, "relics=800 items=176") })
	if want := "PASS  IPC API.Dataset — relics=800 items=176\n"; out != want {
		t.Fatalf("输出 = %q，期望 %q", out, want)
	}
	if c.Pass != 1 || c.Fail != 0 {
		t.Fatalf("pass=%d fail=%d", c.Pass, c.Fail)
	}
}

func TestCheckFailWithDetail(t *testing.T) {
	c := &Checker{}
	out := captureStdout(t, func() { c.Check("解析", false, "缺少 relics") })
	if want := "FAIL  解析 — 缺少 relics\n"; out != want {
		t.Fatalf("输出 = %q，期望 %q", out, want)
	}
	if c.Pass != 0 || c.Fail != 1 {
		t.Fatalf("pass=%d fail=%d", c.Pass, c.Fail)
	}
}

func TestCheckFailWithoutDetail(t *testing.T) {
	c := &Checker{}
	out := captureStdout(t, func() { c.Check("解析", false, "") })
	if want := "FAIL  解析 — 未提供原因\n"; out != want {
		t.Fatalf("输出 = %q，期望 %q", out, want)
	}
	if c.Pass != 0 || c.Fail != 1 {
		t.Fatalf("pass=%d fail=%d", c.Pass, c.Fail)
	}
}

// TestRunWithRealData 断言用真实内嵌数据跑时全部检查项都过、末行是 pass=7。
// 七项 = 三条 IPC（数据集 / 状态 / 版本）+ 三条「已拥有」落盘检查 + 一条
// 「离线同步遗物到临时目录」。
//
// RawDir 显式传 data/raw（本测试就在仓库里跑，离线缓存一定在），不靠
// resolveRawDir 从工作目录往上探测——探测失败会静默变成 SKIP，让这条测试
// 在缺缓存的环境里假绿。
func TestRunWithRealData(t *testing.T) {
	var code int
	out := captureStdout(t, func() {
		code = Run(Options{
			TempDir: t.TempDir(),
			Data:    os.DirFS(realData(t)),
			RawDir:  filepath.Join(realData(t), "raw"),
		})
	})
	if code != 0 {
		t.Fatalf("Run 返回 %d，期望 0；输出：\n%s", code, out)
	}
	for _, name := range []string{checkDataset, checkStatus, checkVersions, checkSync} {
		if !strings.Contains(out, "PASS  "+name) {
			t.Fatalf("输出里没有 %s 的 PASS 行；输出：\n%s", name, out)
		}
	}
	if !strings.Contains(out, "RESULT OK pass=7 fail=0 skip=0") {
		t.Fatalf("末行不是 RESULT OK pass=7 fail=0 skip=0；输出：\n%s", out)
	}
}

// TestRunWithoutDataFailsAll 断言没有内嵌数据源时数据检查都判失败，而不是悄悄跳过。
// 不依赖数据源的「已拥有」三项照旧通过；同步检查也拿不到内嵌数据，所以同样失败，
// 末行是 pass=3 fail=4。
//
// 这里也钉住了 R21：没有内嵌中文名基线时同步必须失败，绝不能写出一份全英文的
// relics.json。
func TestRunWithoutDataFailsAll(t *testing.T) {
	var code int
	out := captureStdout(t, func() { code = Run(Options{TempDir: t.TempDir()}) })
	if code != 4 {
		t.Fatalf("Run 返回 %d，期望 4；输出：\n%s", code, out)
	}
	// data 为 nil 时同步检查在探测离线缓存之前就判失败，所以 skip 仍是 0。
	if !strings.Contains(out, "RESULT FAIL pass=3 fail=4 skip=0") {
		t.Fatalf("末行不是 RESULT FAIL pass=3 fail=4 skip=0；输出：\n%s", out)
	}
	if !strings.Contains(out, "FAIL  "+checkSync) {
		t.Fatalf("输出里没有 %s 的 FAIL 行；输出：\n%s", checkSync, out)
	}
}

// TestRunWithoutRawDirSkipsSync 断言发行版被复制到没有 data/raw 的地方跑时，
// 同步检查只是 SKIP 并说明原因，不会被记成产品失败（评审 fix round 1 第 5 条）。
func TestRunWithoutRawDirSkipsSync(t *testing.T) {
	var code int
	out := captureStdout(t, func() {
		code = Run(Options{
			TempDir: t.TempDir(),
			Data:    os.DirFS(realData(t)),
			RawDir:  filepath.Join(t.TempDir(), "没有这个目录"),
		})
	})
	if code != 0 {
		t.Fatalf("Run 返回 %d，期望 0；输出：\n%s", code, out)
	}
	if !strings.Contains(out, "SKIP  "+checkSync) {
		t.Fatalf("输出里没有 %s 的 SKIP 行；输出：\n%s", checkSync, out)
	}
	if !strings.Contains(out, "找不到 data/raw 离线缓存") {
		t.Fatalf("SKIP 行没有说明原因；输出：\n%s", out)
	}
	if strings.Contains(out, "FAIL") {
		t.Fatalf("缺离线缓存不应记为失败；输出：\n%s", out)
	}
	if !strings.Contains(out, "RESULT OK pass=6 fail=0 skip=1") {
		t.Fatalf("末行不是 RESULT OK pass=6 fail=0 skip=1；输出：\n%s", out)
	}
}

func TestReportOK(t *testing.T) {
	c := &Checker{}
	captureStdout(t, func() { c.Check("ok", true, "") })
	var sb strings.Builder
	c.Report(&sb)
	if want := "RESULT OK pass=1 fail=0 skip=0\n"; sb.String() != want {
		t.Fatalf("report = %q，期望 %q", sb.String(), want)
	}
}
