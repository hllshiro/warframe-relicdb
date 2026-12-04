package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"warframe-relicdb/internal/pipeline"
)

// uiStateFileName 是「界面状态」文件，和 owns.json 并列放在用户数据目录。
//
// 只记「上次启动时已经看过更新日志的是哪个版本」这种小事，但必须落盘：
// 放 localStorage 会因为 origin 变化（开发态 devUrl 与构建后 mygo:// 不同）
// 各记各的，导致同一台机器上的两套界面都反复弹更新日志。
const uiStateFileName = "ui-state.json"

// UiState 是跨启动保存的界面状态。目前只有一项：上次已经看过更新日志的版本。
type UiState struct {
	// LastSeenVersion 是上次启动时弹过更新日志的版本号；空串表示还没记过。
	LastSeenVersion string `json:"lastSeenVersion"`
}

// WithChangelog 把编译进程序的 CHANGELOG.md 原文交给 API。
//
// main 里用 //go:embed 读出来传进来，而不是让本包自己去读文件：安装后的 exe
// 边上没有 CHANGELOG.md，只有内嵌的那一份才是真的。
func WithChangelog(md string) Option {
	return func(a *API) { a.changelog = md }
}

// Changelog 返回 CHANGELOG.md 原文（Markdown）。解析交给前端，Go 不假装懂 Markdown。
func (a *API) Changelog() string {
	return a.changelog
}

// UiState 读界面状态。
//
// 文件不存在按「第一次启动」处理（返回零值、不报错）；读失败或内容坏了也只记
// 日志并按首次启动处理——这只是弹窗的记账，不能因为它挡着应用启动。
func (a *API) UiState() (UiState, error) {
	path, err := a.uiStatePath()
	if err != nil {
		// 用户目录不可写：照样返回空状态，让更新日志弹出来，只是这次记不住。
		return UiState{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("app: 读界面状态 %s 失败（%v），按首次启动处理", path, err)
		}
		return UiState{}, nil
	}
	var st UiState
	if err := json.Unmarshal(data, &st); err != nil {
		// 坏文件改名留档而不是直接覆盖：和 owns.json 一套做法，出问题还能回看。
		bad := path + ".corrupt-" + time.Now().Format("20060102T150405.000000000")
		if rerr := os.Rename(path, bad); rerr != nil {
			log.Printf("app: 界面状态 %s 解析失败（%v），且改名留档失败（%v）", path, err, rerr)
		} else {
			log.Printf("app: 界面状态 %s 解析失败（%v），已改名为 %s，按首次启动处理", path, err, bad)
		}
		return UiState{}, nil
	}
	return st, nil
}

// MarkVersionSeen 把当前版本记成「更新日志已看过」，返回写进去的状态。
//
// 只在弹完更新日志之后调用：写失败时前端忽略错误，代价只是下次启动再弹一次。
func (a *API) MarkVersionSeen() (UiState, error) {
	path, err := a.uiStatePath()
	if err != nil {
		return UiState{}, err
	}
	version := strings.TrimSpace(a.version)
	if version == "" {
		version = "0.0.0-dev"
	}
	st := UiState{LastSeenVersion: version}
	if err := pipeline.WriteJSON(path, st); err != nil {
		return UiState{}, fmt.Errorf("写界面状态 %s 失败：%w", path, err)
	}
	return st, nil
}

// uiStatePath 返回界面状态文件路径。用户目录不可写时报错，调用方按「记不住」处理。
func (a *API) uiStatePath() (string, error) {
	if a.ds == nil {
		return "", errors.New("数据集未初始化，无法定位用户数据目录")
	}
	dir := a.ds.UserDataDir()
	if dir == "" {
		return "", errors.New("用户数据目录不可写，界面状态无法保存")
	}
	return filepath.Join(dir, uiStateFileName), nil
}
