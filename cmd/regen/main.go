// 这个文件是开发期脚本：把 wiki 的数据同步进仓库，并重新生成 data/*.json。
//
// 用法（仓库根，先 . scripts/go-env.ps1）：
//
//	go run ./cmd/regen                 # 用本地快照重生成三份 json（不联网）
//	go run ./cmd/regen -fetch          # 先联网抓最新快照，再重生成
//	go run ./cmd/regen -only names     # 只重生成中文名
//	go run ./cmd/regen -only relics
//	go run ./cmd/regen -only versions
//
// 为什么需要它：v2 把数据管线从 TypeScript 翻成了 Go，`data/*.json` 是从快照
// （data/raw、data/fixtures、archive/）算出来的产物。管线口径一改（比如中文名里
// 补空格），就必须能重算这份产物，否则数据与代码会各说各话。
//
// 为什么同步放在这里、而不是放进应用：应用里的「同步数据」按钮在 v2.4.0 被删掉了。
// 用户多了之后，每台机器点一次同步就是一次对 wiki 的抓取（三个模块约 1.5MB、
// 六个版本模块约 1.4MB），对 wiki 是纯负担；而且数据本来就要随版本一起发。
// 现在的口径是：发版前跑一次 `node scripts/sync-data.mjs`（= 本命令加 -fetch），
// 把新数据提交进仓库，再打包 exe。exe 里的数据永远是这份提交过的快照。
//
// 它是独立的 main 包，不参与应用构建，也不会被打进 exe。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"warframe-relicdb/internal/pipeline"
)

func main() {
	root := flag.String("root", ".", "仓库根目录（data/ 与 archive/ 所在处）")
	only := flag.String("only", "", "只做一项：names / relics / versions；留空表示全做")
	fetch := flag.Bool("fetch", false, "联网抓取最新 wiki 快照到 data/raw（默认只用本地快照）")
	flag.Parse()

	if err := run(*root, *only, *fetch); err != nil {
		log.Fatalf("regen: %v", err)
	}
}

func run(root, only string, fetch bool) error {
	switch only {
	case "", "names", "relics", "versions":
	default:
		return fmt.Errorf("-only 只接受 names / relics / versions（收到 %q）", only)
	}
	dataDir := filepath.Join(root, "data")
	rawDir := filepath.Join(dataDir, "raw")
	versionsDir := filepath.Join(rawDir, "versions")
	namesPath := filepath.Join(dataDir, "names.json")
	relicsPath := filepath.Join(dataDir, "relics.json")
	versionsPath := filepath.Join(dataDir, "versions.json")
	ctx := context.Background()

	if fetch && (only == "" || only == "names") {
		return fmt.Errorf("-fetch 只对 relics / versions 有意义：中文名快照来自 data/fixtures 与 archive/，不联网")
	}
	if fetch && (only == "" || only == "relics") {
		if err := fetchRelicSnapshots(ctx, rawDir); err != nil {
			return err
		}
	}
	if fetch && (only == "" || only == "versions") {
		if err := fetchVersionSnapshots(ctx, versionsDir); err != nil {
			return err
		}
	}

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
	var names *pipeline.NameIndex
	if only == "" || only == "relics" {
		var err error
		names, err = pipeline.LoadNames(namesPath)
		if err != nil {
			return fmt.Errorf("读取 %s 失败：%w", namesPath, err)
		}
		raw, err := pipeline.LoadRaw(rawDir)
		if err != nil {
			return fmt.Errorf("读取遗物快照失败：%w", err)
		}
		locIndex, err := pipeline.BuildLocationIndex(raw)
		if err != nil {
			return fmt.Errorf("重建出处索引失败：%w", err)
		}
		ds, err := pipeline.BuildRelics(ctx, raw, locIndex, names)
		if err != nil {
			return fmt.Errorf("重建遗物数据失败：%w", err)
		}
		if err := pipeline.WriteJSON(relicsPath, ds); err != nil {
			return fmt.Errorf("写入 %s 失败：%w", relicsPath, err)
		}
		fmt.Printf("✓ %s：遗物 %d 个，物品 %d 件\n", relicsPath, ds.Stats.TotalRelics, ds.Stats.TotalItems)
		if only == "relics" {
			return nil
		}
	}

	// 版本索引要用物品名的原始顺序（顺序决定 unmatched 的输出顺序）。
	if names == nil {
		var err error
		names, err = pipeline.LoadNames(namesPath)
		if err != nil {
			return fmt.Errorf("读取 %s 失败：%w", namesPath, err)
		}
	}
	raw, err := pipeline.LoadVersionModules(versionsDir)
	if err != nil {
		return fmt.Errorf("读取版本模块快照失败：%w", err)
	}
	itemNames, err := relicItemNames(relicsPath)
	if err != nil {
		return err
	}
	vs, err := pipeline.BuildVersions(raw, itemNames)
	if err != nil {
		return fmt.Errorf("重建版本索引失败：%w", err)
	}
	if err := pipeline.WriteJSON(versionsPath, vs); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", versionsPath, err)
	}
	fmt.Printf("✓ %s：物品 %d 件，匹配 %d，版本 %d 个\n",
		versionsPath, vs.Meta.Total, vs.Meta.Matched, len(vs.Meta.ByVersion))
	return nil
}

// fetchRelicSnapshots 抓遗物三个模块，原样写进 data/raw。
func fetchRelicSnapshots(ctx context.Context, rawDir string) error {
	for _, snap := range pipeline.RelicSnapshots() {
		fmt.Printf("· 下载 %s（Module:%s/data）…\n", snap.Module, snap.Module)
		src, err := pipeline.FetchModule(ctx, snap.Module)
		if err != nil {
			return err
		}
		// 写前先解析：wiki 有时返回「格式没变但内容为空」的页面，
		// 那种快照写进仓库会让下一次重生成得到一份悄悄变空的数据库。
		if _, err := pipeline.ParseModule(src); err != nil {
			return fmt.Errorf("%s 模块解析失败，未写入：%w", snap.Module, err)
		}
		path := filepath.Join(rawDir, snap.File)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			return fmt.Errorf("写入 %s 失败：%w", path, err)
		}
		fmt.Printf("  ✓ %s（%d 字节）\n", path, len(src))
	}
	return nil
}

// fetchVersionSnapshots 抓六个版本模块，写进 data/raw/versions。
func fetchVersionSnapshots(ctx context.Context, versionsDir string) error {
	if err := os.MkdirAll(versionsDir, 0o755); err != nil {
		return fmt.Errorf("创建 %s 失败：%w", versionsDir, err)
	}
	for _, snap := range pipeline.VersionSnapshots() {
		fmt.Printf("· 下载 %s …\n", snap.Page)
		src, err := pipeline.FetchPage(ctx, snap.Page)
		if err != nil {
			return err
		}
		if _, err := pipeline.ParseModule(src); err != nil {
			return fmt.Errorf("%s 解析失败，未写入：%w", snap.Page, err)
		}
		path := filepath.Join(versionsDir, snap.File)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			return fmt.Errorf("写入 %s 失败：%w", path, err)
		}
		fmt.Printf("  ✓ %s（%d 字节）\n", path, len(src))
	}
	return nil
}

// relicItemNames 读出 relics.json 里物品的原始顺序（不排序、不去重之外的加工）。
//
// 只解 items[].item 一个字段：这里要的是「顺序」而不是整份数据，用完整类型反而
// 让脚本对 relics.json 的其它字段产生依赖。
func relicItemNames(relicsPath string) ([]string, error) {
	data, err := os.ReadFile(relicsPath)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败：%w", relicsPath, err)
	}
	var file struct {
		Items []struct {
			Item string `json:"item"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("解析 %s 失败：%w", relicsPath, err)
	}
	if len(file.Items) == 0 {
		return nil, fmt.Errorf("%s 里没有任何物品，无法生成版本索引", relicsPath)
	}
	out := make([]string, 0, len(file.Items))
	for _, item := range file.Items {
		out = append(out, item.Item)
	}
	return out, nil
}
