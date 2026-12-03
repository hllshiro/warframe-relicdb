package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"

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

	if *showVersion {
		fmt.Println(appVersion)
		return
	}
	if *runSelftest {
		// 自检不建窗口、不写用户目录，所以数据只从内嵌副本读。
		os.Exit(selftest.Run(selftest.Options{TempDir: os.TempDir(), Data: dataFS}))
	}

	// 必须在 WhenReady 之前设置：MyGo 用它决定用户数据目录的名字。
	mygo.App.SetName("WarframeRelicDB")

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
	mygo.Bind(app.NewAPI(ds, ow, app.WithVersion(appVersion)))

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
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "文件", Submenu: []*mygo.MenuItem{{Role: mygo.RoleClose}}},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleViewMenu}, // 自带重新加载与缩放，生产环境唯一的刷新入口
			{Role: mygo.RoleWindowMenu},
		}))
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
