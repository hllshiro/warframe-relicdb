// Package selftest 提供不依赖窗口的自检。
//
// 所有检查项都只碰纯逻辑与临时目录，所以 --selftest 可以在没有桌面环境的地方
// （CI、沙箱、远程会话）跑完并给出确定结论，不会开窗口、不监听端口。
//
// 数据与 IPC 的检查项用真实的内嵌数据跑：800 条遗物、176 件物品、162 条版本索引。
// 它们只构造 dataset.Store 与 app.NewAPI，不经过 mygo.Bind——绑定只在正常启动时
// 发生，--selftest 在那之前就 return 了。
package selftest

import (
	"fmt"
	"io"
	"io/fs"
	"os"

	"warframe-relicdb/internal/app"
	"warframe-relicdb/internal/dataset"
)

// Checker 累计检查结果。Check 逐项打印结论，Report 打印末行汇总。
type Checker struct {
	Pass, Fail int
}

// Check 记录一项检查：通过时打印 PASS，失败时计入 Fail 并打印 FAIL。
//
// detail 是给人看的一句话说明；通过时为空就只打印名字，失败时为空则补一句
// 「未提供原因」，避免输出里出现悬空的破折号。
func (c *Checker) Check(name string, ok bool, detail string) {
	if ok {
		c.Pass++
		if detail == "" {
			fmt.Fprintf(os.Stdout, "PASS  %s\n", name)
			return
		}
		fmt.Fprintf(os.Stdout, "PASS  %s — %s\n", name, detail)
		return
	}
	c.Fail++
	if detail == "" {
		detail = "未提供原因"
	}
	fmt.Fprintf(os.Stdout, "FAIL  %s — %s\n", name, detail)
}

// Report 输出末行汇总：全过时是 RESULT OK，有失败时是 RESULT FAIL。
func (c *Checker) Report(w io.Writer) {
	if c.Fail == 0 {
		fmt.Fprintf(w, "RESULT OK pass=%d fail=0\n", c.Pass)
		return
	}
	fmt.Fprintf(w, "RESULT FAIL pass=%d fail=%d\n", c.Pass, c.Fail)
}

// Options 是自检的运行参数，由 main 按启动场景填好。
type Options struct {
	// TempDir 给需要落盘的检查项做临时文件用，调用方传 os.TempDir()。
	TempDir string
	// SkipGUI 为真时跳过需要真实窗口的检查项（无桌面环境里没有窗口可建）。
	SkipGUI bool
	// Data 是内嵌数据源，根目录必须是 data/（main 用 fs.Sub(embedFS, "data") 拿到）。
	// 为空时依赖数据的检查项直接判失败，而不是悄悄跳过。
	Data fs.FS
}

// 检查项名字固定成常量：报告与 app-check 都按名字对齐。
const (
	checkDataset  = "IPC API.Dataset"
	checkStatus   = "IPC API.Status"
	checkVersions = "IPC API.Versions"
)

// Run 跑完全部检查项并返回失败数（0 表示全过）。它不建窗口。
func Run(opts Options) int {
	c := &Checker{}
	checkIPC(c, opts.Data)
	c.Report(os.Stdout)
	return c.Fail
}

// checkIPC 用真实内嵌数据走一遍绑定给前端的那三个方法。
//
// 三条检查共享「构造 Store」这个前置步骤：前置失败时三条都记失败并写明同一
// 原因，避免只报一条让人以为另外两条没跑。
func checkIPC(c *Checker, data fs.FS) {
	all := []string{checkDataset, checkStatus, checkVersions}
	failAll := func(reason string) {
		for _, name := range all {
			c.Check(name, false, reason)
		}
	}

	if data == nil {
		failAll("没有传入内嵌数据源")
		return
	}
	ds, err := dataset.NewStore(data, "")
	if err != nil {
		failAll("加载内嵌数据失败：" + err.Error())
		return
	}
	api := app.NewAPI(ds)

	// API.Dataset：完整数据集，800 条遗物 + 176 件物品。
	if d, err := api.Dataset(); err != nil {
		c.Check(checkDataset, false, err.Error())
	} else if d == nil {
		c.Check(checkDataset, false, "返回 nil")
	} else {
		c.Check(checkDataset, len(d.Relics) == 800 && len(d.Items) == 176,
			fmt.Sprintf("relics=%d items=%d", len(d.Relics), len(d.Items)))
	}

	// API.Status：没有用户目录，所以来源必须是 embedded，计数来自 stats。
	if st, err := api.Status(); err != nil {
		c.Check(checkStatus, false, err.Error())
	} else {
		c.Check(checkStatus, st.Source == "embedded" && st.Relics == 800,
			fmt.Sprintf("source=%s relics=%d", st.Source, st.Relics))
	}

	// API.Versions：162 条版本索引（不是 176：只覆盖 matched 的物品）。
	if v, err := api.Versions(); err != nil {
		c.Check(checkVersions, false, err.Error())
	} else if v == nil {
		c.Check(checkVersions, false, "返回 nil")
	} else {
		c.Check(checkVersions, len(v.Items) == 162,
			fmt.Sprintf("items=%d", len(v.Items)))
	}
}
