// Package selftest 提供不依赖窗口的自检。
//
// 所有检查项都只碰纯逻辑与临时目录，所以 --selftest 可以在没有桌面环境的地方
// （CI、沙箱、远程会话）跑完并给出确定结论，不会开窗口、不监听端口。
// 真实检查项由后续任务逐步补进来（Task 3 之后的数据层与 IPC）。
package selftest

import (
	"fmt"
	"io"
	"os"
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
}

// Run 跑完全部检查项并返回失败数（0 表示全过）。它不建窗口。
//
// 检查项在 Task 3 之后陆续补上；目前只有汇总行，用来先打通 --selftest 通道。
func Run(opts Options) int {
	// Task 3 之后填：数据层与 IPC 的检查项，会用到 opts.TempDir / opts.SkipGUI。
	c := &Checker{}
	c.Report(os.Stdout)
	return c.Fail
}
