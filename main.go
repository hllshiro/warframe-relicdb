package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"

	"github.com/egoist/mygo"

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

var (
	showVersion = flag.Bool("version", false, "打印版本号后退出")
	runSelftest = flag.Bool("selftest", false, "跑自检，不开窗口")
	devURL      = flag.String("dev-url", "", "开发用：让窗口加载这个 URL（如 http://localhost:5173），并跳过硬编码前端")
)

func main() {
	flag.Parse()
	if *showVersion {
		fmt.Println(appVersion)
		return
	}
	if *runSelftest {
		os.Exit(selftest.Run(selftest.Options{TempDir: os.TempDir()}))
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
	// Task 4 填：mygo.Bind(app.NewAPI(...))

	mygo.App.WhenReady(func() {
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
