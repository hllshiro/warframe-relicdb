package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"warframe-relicdb/internal/app"
	"warframe-relicdb/internal/dataset"
	"warframe-relicdb/internal/owns"
	"warframe-relicdb/internal/selftest"
)

// appVersion 由 scripts/build-app.mjs 用 -ldflags "-X main.appVersion=..." 注入。
var appVersion = "0.0.0-dev"

// distFS 是 node scripts/build-local.ts 产出的前端。
// dist/ 被 .gitignore 忽略，所以任何 go build / go test ./... 之前都必须先构建前端，
// 否则 //go:embed all:dist 会因为目录不存在而编译失败。
//
//go:embed all:dist
var distFS embed.FS

// embedDataFS 是编译进程序的数据库（与 data/ 下的文件同一份）。
// 它是构建产物的一部分，所以运行时不需要 data/ 目录在旁边。
//
//go:embed data/relics.json data/versions.json data/names.json
var embedDataFS embed.FS

// changelogFS 把 CHANGELOG.user.md 编进程序：装好的 exe 边上没有这个文件，
// 「每个版本首次打开时显示更新日志」只能靠内嵌的那一份。
//
// 内嵌的是用户视角那份（CHANGELOG.user.md），不是开发用的 CHANGELOG.md：
// 弹窗里写「新增了某个接口」对用的人没有意义，规则见 CHANGELOG.user.md 抬头。
//
//go:embed CHANGELOG.user.md
var changelogFS embed.FS

var (
	showVersion = flag.Bool("version", false, "打印版本号后退出")
	runSelftest = flag.Bool("selftest", false, "跑自检，不开窗口")
	devURL      = flag.String("dev-url", "", "开发用：让窗口加载这个 URL（如 http://localhost:5173），并跳过硬编码前端")
)

func main() {
	flag.Parse()

	// 数据的根是 data/ 目录：dataset.NewStore 在里面找 relics.json / versions.json。
	dataFS, err := fs.Sub(embedDataFS, "data")
	if err != nil {
		log.Fatalf("内嵌数据缺失：%v", err)
	}

	// 更新日志也要编进来一起验：装好的 exe 边上没有 CHANGELOG.user.md，内嵌那份
	// 读不到就等于这个功能整体失效。读失败只记日志，自检里会判失败。
	changelogText := ""
	if raw, err := changelogFS.ReadFile("CHANGELOG.user.md"); err != nil {
		log.Printf("读内嵌 CHANGELOG.user.md 失败（%v）；这次启动没有更新日志", err)
	} else {
		changelogText = string(raw)
	}

	if *showVersion {
		fmt.Println(appVersion)
		return
	}
	if *runSelftest {
		// 自检不建窗口、不写用户目录，所以数据只从内嵌副本读。
		os.Exit(selftest.Run(selftest.Options{TempDir: selftestTempDir(), Data: dataFS, Changelog: changelogText}))
	}

	// 必须在 WhenReady 之前设置：MyGo 用它决定用户数据目录的名字。
	mygo.App.SetName("WarframeRelicDB")

	// 上次「一键更新」把自己改名成了 .old；那时旧进程还没退，删不掉。
	// 现在新进程起来了，趁启动删掉它（失败只记日志，不影响使用）。
	app.CleanupOldExe()

	// --dev-url 时页面由 Vite 提供（前端热更新），IPC 仍走真实 Go 后端；
	// 构建产物永远不带这个参数，所以正常启动用的是内嵌前端。
	if *devURL == "" {
		sub, err := fs.Sub(distFS, "dist")
		if err != nil {
			log.Fatalf("内嵌前端缺失：%v", err)
		}
		mygo.SetFrontend(sub)
	}

	// 数据层：用户目录里的同名文件比内嵌新时用它，否则用内嵌（详见 internal/dataset）。
	// 取不到用户目录时传空串，只用内嵌数据；这不该让启动失败。
	userDataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Printf("取用户数据目录失败，改用内嵌数据：%v", err)
		userDataDir = ""
	}
	ds, err := dataset.NewStore(dataFS, userDataDir)
	if err != nil {
		log.Fatalf("加载数据失败：%v", err)
	}
	// 「已拥有」记录也存在用户目录里（owns.json），由 Go 负责读写，前端只拿内存镜像。
	// 打不开时照常启动：数据还能看，只是「已拥有」在界面上显示为不可用。
	ow, err := owns.Open(userDataDir)
	if err != nil {
		log.Printf("已拥有记录不可用（%s 打不开：%v）；本次不保存已拥有数据", userDataDir, err)
		ow = nil
	}
	// 服务名由类型名生成：*app.API → "API"，于是前端调 API.Dataset / API.Status / API.Versions。
	mygo.Bind(app.NewAPI(ds, ow, app.WithVersion(appVersion), app.WithChangelog(changelogText)))

	mygo.App.WhenReady(func() {
		// 缺 WebView2 Runtime 时 NewWindow 会 panic；而产物是 -H=windowsgui，
		// 双击后既没有窗口也没有控制台，用户只会看到「点了没反应」。所以先探测，
		// 不可用就弹一个原生对话框（不依赖 webview）说明原因，然后正常退出。
		if !mygo.WebViewAvailable() {
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{
				Type:    mygo.MessageError,
				Title:   "缺少 WebView2 Runtime",
				Message: "Warframe 资料站需要 Microsoft Edge WebView2 Runtime 才能显示界面。",
				Detail:  "Windows 11 自带；Windows 10 及更早的系统请先从微软官网安装 WebView2 Runtime（常青版）再启动。",
				Buttons: []string{"退出"},
			})
			mygo.App.Quit()
			return
		}
		// 不要菜单栏：这一版的界面自带导航，顶上的默认菜单（文件/编辑/视图/窗口）
		// 只是多出一行占位。代价是没有菜单项提供的 F5 / Ctrl+R 刷新入口，界面里
		// 也没有「重新加载页面」——数据本身靠设置页的「更新数据」刷新。
		mygo.App.SetMenu(nil)
		url := "/"
		if *devURL != "" {
			url = *devURL
		}
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Warframe 资料站", Width: 1280, Height: 860,
			MinWidth: 960, MinHeight: 600,
			BackgroundColor: "light-dark(#f7f7f8, #131722)",
			URL:             url,
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// selftestTempDir 挑一个自检能写的临时根目录。
//
// 以前直接用 os.TempDir()（%TEMP%），但在受限的沙箱/企业环境里，子进程往
// %TEMP% 建目录会被拒；自检本身不该依赖这个。所以先试 exe 同级的 .selftest，
// 不行再退回系统临时目录 —— 两个都不行就别挑了，让检查项如实失败。
func selftestTempDir() string {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), ".selftest"))
	}
	candidates = append(candidates, os.TempDir())
	for _, dir := range candidates {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			continue
		}
		probe, err := os.MkdirTemp(dir, "probe-")
		if err != nil {
			continue
		}
		_ = os.RemoveAll(probe)
		return dir
	}
	return os.TempDir()
}
