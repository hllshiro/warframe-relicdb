// 这个文件是开发期脚本：重新生成 data/names.json 与 data/relics.json。
//
// 用法（仓库根，先 . scripts/go-env.ps1）：
//
//	go run ./cmd/regen            # 两个都重生成
//	go run ./cmd/regen -only names
//	go run ./cmd/regen -only relics
//
// 为什么需要它：v2 把数据管线从 TypeScript 翻成了 Go，`data/*.json` 是从
// 快照（data/raw、data/fixtures、archive/）算出来的产物。管线口径一改（比如
// 中文名里补空格），就必须能重算这份产物，否则数据与代码会各说各话，
// 黄金测试也会一直红。
//
// 它是独立的 main 包，不参与应用构建，也不会被打进 exe。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"warframe-relicdb/internal/pipeline"
)

func main() {
	root := flag.String("root", ".", "仓库根目录（data/ 与 archive/ 所在处）")
	only := flag.String("only", "", "只重生成一项：names 或 relics；留空表示两个都做")
	flag.Parse()

	if err := run(*root, *only); err != nil {
		log.Fatalf("regen: %v", err)
	}
}

func run(root, only string) error {
	if only != "" && only != "names" && only != "relics" {
		return fmt.Errorf("-only 只接受 names 或 relics（收到 %q）", only)
	}
	dataDir := filepath.Join(root, "data")
	namesPath := filepath.Join(dataDir, "names.json")
	relicsPath := filepath.Join(dataDir, "relics.json")

	if only == "" || only == "names" {
		// BuildNames 的 fsys 根是仓库根（要读 data/fixtures 与 archive/）。
		names, err := pipeline.BuildNames(os.DirFS(root))
		if err != nil {
			return fmt.Errorf("重建中文名失败：%w", err)
		}
		if err := pipeline.WriteJSON(namesPath, names); err != nil {
			return fmt.Errorf("写入 %s 失败：%w", namesPath, err)
		}
		fmt.Printf("✓ %s：物品 %d 条，有中文 %d 条\n", namesPath, len(names.Items), len(names.FromUserDict))

		if only == "names" {
			return nil
		}
	}

	// 遗物数据要用刚写出来的 names.json 查中文名，所以始终从磁盘重读。
	names, err := pipeline.LoadNames(namesPath)
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", namesPath, err)
	}
	raw, err := pipeline.LoadRaw(filepath.Join(dataDir, "raw"))
	if err != nil {
		return fmt.Errorf("读取离线快照失败：%w", err)
	}
	locIndex, err := pipeline.BuildLocationIndex(raw)
	if err != nil {
		return fmt.Errorf("重建出处索引失败：%w", err)
	}
	ds, err := pipeline.BuildRelics(context.Background(), raw, locIndex, names)
	if err != nil {
		return fmt.Errorf("重建遗物数据失败：%w", err)
	}
	if err := pipeline.WriteJSON(relicsPath, ds); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", relicsPath, err)
	}
	fmt.Printf("✓ %s：遗物 %d 个，物品 %d 件\n", relicsPath, ds.Stats.TotalRelics, ds.Stats.TotalItems)
	return nil
}
