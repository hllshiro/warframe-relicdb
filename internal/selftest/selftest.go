// Package selftest 提供不依赖窗口的自检。
//
// 所有检查项都只碰纯逻辑与临时目录，所以 --selftest 可以在没有桌面环境的地方
// （CI、沙箱、远程会话）跑完并给出确定结论，不会开窗口、不监听端口。
//
// 数据与 IPC 的检查项用真实的内嵌数据跑：800 条遗物、176 件物品、162 条版本索引。
// 它们只构造 dataset.Store 与 app.NewAPI，不经过 mygo.Bind——绑定只在正常启动时
// 发生，--selftest 在那之前就 return 了。
//
// 「已拥有」的检查项走 Options.TempDir 下的临时目录：它既不写真实用户目录，也
// 不需要窗口，却能证明写下去的数据重启后还在、主文件损坏时能从 .bak 恢复。
//
// 「数据同步」的检查项在同一类临时目录里跑一遍离线同步：读 Options.RawDir（或从
// 工作目录探测 data/raw）的缓存，把产物写进临时用户目录，再确认 Store 切到了新
// 数据、内嵌基线一个字节都没被改动。它不联网，也不需要窗口。
package selftest

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"warframe-relicdb/internal/app"
	"warframe-relicdb/internal/dataset"
	"warframe-relicdb/internal/owns"
)

// Checker 累计检查结果。Check 逐项打印结论，Report 打印末行汇总。
type Checker struct {
	Pass, Fail int
	// SkipCount 记「本次环境跑不了」的项数。它不计入 Fail，但要在末行如实报出，
	// 免得看到 pass=6 以为所有项都验过了。
	SkipCount int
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

// Skip 记录一项「本次环境跑不了」的检查：打印 SKIP，既不计 Pass 也不计 Fail。
//
// 分发给用户的 exe 往往不在仓库里运行，没有 data/raw 离线缓存是环境缺失，不是
// 产品失败；把它记成 FAIL 会让用户以为程序坏了。也不打印 PASS——那等于假装验过。
func (c *Checker) Skip(name, detail string) {
	if detail == "" {
		detail = "本次环境不适用"
	}
	c.SkipCount++
	fmt.Fprintf(os.Stdout, "SKIP  %s — %s\n", name, detail)
}

// Report 输出末行汇总：全过时是 RESULT OK，有失败时是 RESULT FAIL。
//
// 末行都带 skip=N：跳过项既不是通过也不是失败，不写出来就等于假装验过。
func (c *Checker) Report(w io.Writer) {
	if c.Fail == 0 {
		fmt.Fprintf(w, "RESULT OK pass=%d fail=0 skip=%d\n", c.Pass, c.SkipCount)
		return
	}
	fmt.Fprintf(w, "RESULT FAIL pass=%d fail=%d skip=%d\n", c.Pass, c.Fail, c.SkipCount)
}

// Options 是自检的运行参数，由 main 按启动场景填好。
type Options struct {
	// TempDir 给需要落盘的检查项做临时文件用，调用方传 os.TempDir()。
	TempDir string
	// Data 是内嵌数据源，根目录必须是 data/（main 用 fs.Sub(embedFS, "data") 拿到）。
	// 为空时依赖数据的检查项直接判失败，而不是悄悄跳过。
	Data fs.FS
	// RawDir 是离线缓存目录（data/raw），给同步检查项用；为空时从工作目录探测
	// data/raw、../data/raw、../../data/raw。探测不到就跳过该项（打印 SKIP，
	// 不计失败）：发行版被复制到别处运行时环境就没有这份缓存。
	RawDir string
	// Changelog 是编进程序的 CHANGELOG.md 原文；为空说明内嵌漏了，对应检查项判失败。
	Changelog string
}

// 检查项名字固定成常量：报告与 app-check 都按名字对齐。
const (
	checkDataset  = "IPC API.Dataset"
	checkStatus   = "IPC API.Status"
	checkVersions = "IPC API.Versions"

	checkSync = "API.Sync 离线同步遗物到临时目录"

	checkOwnsSet     = "IPC API.SetOwn 写入后 API.Owns 可读"
	checkOwnsPersist = "已拥有重启后仍在"
	checkOwnsBackup  = "owns.json 损坏时从 .bak 恢复"

	checkChangelog = "更新日志已内嵌（每个版本首次打开时要弹）"
)

// Run 跑完全部检查项并返回失败数（0 表示全过）。它不建窗口。
func Run(opts Options) int {
	c := &Checker{}
	checkIPC(c, opts.Data)
	runSyncCheck(c, opts.TempDir, opts.Data, opts.RawDir)
	checkOwns(c, opts.TempDir)
	checkChangelogEmbed(c, opts.Changelog)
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
	api := app.NewAPI(ds, nil)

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

// runSyncCheck 验证「设置页点一下就能同步」链路是真的：读离线缓存 → 组数据 →
// 原子写盘 → Store.Reload → 状态切到用户数据。
//
// 它同时钉住 R21：同步产物必须带中文名；内嵌 relics.json 一个字节都不能被改。
// 只读 Options.RawDir 的缓存，不联网、不碰真实用户目录。
func runSyncCheck(c *Checker, tmpDir string, data fs.FS, rawDir string) {
	if data == nil {
		c.Check(checkSync, false, "没有传入内嵌数据源")
		return
	}
	if tmpDir == "" {
		c.Check(checkSync, false, "没有传入临时目录")
		return
	}
	resolved, err := resolveRawDir(rawDir)
	if err != nil {
		// 环境里没有离线缓存：跳过并说明，不计失败（见 Skip 的注释）。
		// 把 resolveRawDir 的诊断一起打出来，用户才知道该往哪儿放缓存。
		c.Skip(checkSync, "找不到 data/raw 离线缓存，跳过同步检查（不影响产品判定）："+err.Error())
		return
	}
	before, err := fs.ReadFile(data, "relics.json")
	if err != nil {
		c.Check(checkSync, false, "读内嵌 relics.json 失败："+err.Error())
		return
	}

	dir, err := os.MkdirTemp(tmpDir, "sync-selftest-")
	if err != nil {
		c.Check(checkSync, false, "建临时用户目录失败："+err.Error())
		return
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "清理临时目录 %s 失败：%v\n", dir, err)
		}
	}()

	ds, err := dataset.NewStore(data, dir)
	if err != nil {
		c.Check(checkSync, false, "加载内嵌数据失败："+err.Error())
		return
	}
	api := app.NewAPI(ds, nil, app.WithRawDir(resolved))
	beforeRev := ds.Revision()

	res, err := api.Sync(context.Background(), "relics")
	if err != nil {
		c.Check(checkSync, false, "同步失败："+err.Error())
		return
	}
	if res.Entries != 800 {
		c.Check(checkSync, false, fmt.Sprintf("同步产物 entries=%d，期望 800", res.Entries))
		return
	}
	if got := ds.Revision(); got != beforeRev+1 {
		c.Check(checkSync, false, fmt.Sprintf("同步后 Revision=%d，期望 %d", got, beforeRev+1))
		return
	}
	if st := ds.Status(); st.Source != "user" || st.Relics != 800 {
		c.Check(checkSync, false, fmt.Sprintf("同步后 Status=%+v，期望 source=user relics=800", st))
		return
	}
	if !hasChineseNames(ds.Dataset()) {
		c.Check(checkSync, false, "同步产物里没有任何中文名（R21：中文名基线没被用上）")
		return
	}

	// 内嵌数据是不应该被写的：同步只写用户目录。
	after, err := fs.ReadFile(data, "relics.json")
	if err != nil {
		c.Check(checkSync, false, "同步后读内嵌 relics.json 失败："+err.Error())
		return
	}
	if !bytes.Equal(before, after) {
		c.Check(checkSync, false, "同步改动了内嵌 relics.json（同步只应写用户目录）")
		return
	}

	c.Check(checkSync, true, fmt.Sprintf("entries=%d user=%s", res.Entries, res.Target))
}

// resolveRawDir 找离线缓存目录：显式路径优先，否则从工作目录往上探。
func resolveRawDir(explicit string) (string, error) {
	candidates := []string{explicit}
	if explicit == "" {
		candidates = []string{
			filepath.Join("data", "raw"),
			filepath.Join("..", "data", "raw"),
			filepath.Join("..", "..", "data", "raw"),
		}
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "void-data.lua")); err == nil && !info.IsDir() {
			return dir, nil
		}
	}
	return "", fmt.Errorf("找不到 data/raw 离线缓存（试过 %s）：同步检查需要它", strings.Join(candidates, "、"))
}

// hasChineseNames 判断数据集里是否真有中文名，防止同步悄悄产出全英文数据。
func hasChineseNames(d *dataset.Dataset) bool {
	if d == nil {
		return false
	}
	for _, relic := range d.Relics {
		for _, drop := range relic.Drops {
			if drop.ItemCN != nil && *drop.ItemCN != "" {
				return true
			}
		}
	}
	return false
}

// checkOwns 验证「已拥有」真的落到文件、重启后还在、主文件损坏时能从 .bak 恢复。
//
// 三条检查共享同一份临时存储：第一条失败时后两条也记失败并写明同一原因，不让
// 人误以为它们没跑。临时目录在函数结束时删掉，真实用户目录一个字节都不碰。
func checkOwns(c *Checker, tmpDir string) {
	all := []string{checkOwnsSet, checkOwnsPersist, checkOwnsBackup}
	failAll := func(reason string) {
		for _, name := range all {
			c.Check(name, false, reason)
		}
	}

	if tmpDir == "" {
		failAll("没有传入临时目录")
		return
	}
	dir, err := os.MkdirTemp(tmpDir, "owns-selftest-")
	if err != nil {
		failAll("建临时目录失败：" + err.Error())
		return
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "清理临时目录 %s 失败：%v\n", dir, err)
		}
	}()

	// 这一组只需要 owns：数据集参数传 nil 是明确的用法，owns 的方法不读数据集。
	st, err := owns.Open(dir)
	if err != nil {
		failAll("打开临时存储失败：" + err.Error())
		return
	}
	api := app.NewAPI(nil, st)

	// 写两次，让 .bak 留下上一次的值（第一次写入时还没有可备份的主文件）。
	if err := api.SetOwn("Ash Prime", "Blueprint", 1); err != nil {
		failAll("API.SetOwn 写入失败：" + err.Error())
		return
	}
	if err := api.SetOwn("Ash Prime", "Blueprint", 2); err != nil {
		failAll("API.SetOwn 第二次写入失败：" + err.Error())
		return
	}

	snap := api.Owns()
	got := snap.Counts["Ash Prime|Blueprint"]
	c.Check(checkOwnsSet, snap.Engine == owns.EngineFile && got == 2,
		fmt.Sprintf("engine=%s count=%d", snap.Engine, got))

	// 重新 Open 同一个目录就是「重启」：Store 没有 Close，每次修改都已同步落盘。
	if again, err := owns.Open(dir); err != nil {
		c.Check(checkOwnsPersist, false, "重新打开存储失败："+err.Error())
	} else {
		n := again.Snapshot().Counts["Ash Prime|Blueprint"]
		c.Check(checkOwnsPersist, n == 2, fmt.Sprintf("count=%d", n))
	}

	// 把主文件写坏，再打开：应当从 .bak（值是 1）恢复，而不是报错或当空库。
	if err := os.WriteFile(st.Path(), []byte("{ 坏掉的字节"), 0o644); err != nil {
		c.Check(checkOwnsBackup, false, "写坏主文件失败："+err.Error())
		return
	}
	recovered, err := owns.Open(dir)
	if err != nil {
		c.Check(checkOwnsBackup, false, "损坏后重新打开失败："+err.Error())
		return
	}
	n := recovered.Snapshot().Counts["Ash Prime|Blueprint"]
	c.Check(checkOwnsBackup, n == 1, fmt.Sprintf("从 .bak 恢复 count=%d", n))
}

// checkChangelogEmbed 确认 CHANGELOG.md 真的被编进了程序、且能被前端解析出至少一个
// 版本号。
//
// 这条不是冗余：装好的 exe 边上没有 CHANGELOG.md，内嵌那份读不到就等于「每个版本
// 首次打开弹更新日志」这个功能整体失效，而且它只在 main.go 的 go:embed 与调用链
// 上出错时才失效——那正是重构后最容易漏的一环。
func checkChangelogEmbed(c *Checker, md string) {
	if strings.TrimSpace(md) == "" {
		c.Check(checkChangelog, false, "内嵌 CHANGELOG.md 缺失或为空（main.go 的 go:embed 与 selftest.Options.Changelog 是否都没传？）")
		return
	}
	// 按行判断，不靠 "\n## " 这种前导换行：文件可能第一行就是版本段。
	hasSection := false
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "### ") {
			hasSection = true
			break
		}
	}
	if !hasSection {
		c.Check(checkChangelog, false, "内嵌 CHANGELOG.md 里没有 `### 小节`（弹窗会渲染成空列表）")
		return
	}
	// 只认第一段 `## ` 后面的版本号形状，与前端 parseChangelog 的口径一致。
	version := ""
	sections := 0
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "### ") {
			sections++
		}
		if version != "" || !strings.HasPrefix(line, "## ") {
			continue
		}
		head := strings.TrimSpace(strings.TrimPrefix(line, "## "))
		head = strings.TrimPrefix(head, "[")
		if i := strings.IndexAny(head, "] "); i > 0 {
			head = head[:i]
		}
		if head == "Unreleased" {
			continue
		}
		version = head
	}
	if version == "" {
		c.Check(checkChangelog, false, "内嵌 CHANGELOG.md 里找不到可显示的版本号（只有 Unreleased？）")
		return
	}
	c.Check(checkChangelog, true, fmt.Sprintf("最新版本 v%s，共 %d 个小节", version, sections))
}
