package dataset

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"strings"
	"time"
)

// VersionCount 是 TS 里 VersionsFile.meta.byVersion 的每项。
type VersionCount struct {
	Version string `json:"version"`
	Count   int    `json:"count"`
}

// VersionsMeta 是 versions.json 的 meta 段。
type VersionsMeta struct {
	Sources     []string       `json:"sources"`
	GeneratedAt string         `json:"generatedAt"`
	Total       int            `json:"total"`
	Matched     int            `json:"matched"`
	Unmatched   []string       `json:"unmatched"`
	ByVersion   []VersionCount `json:"byVersion"`
}

// ItemVersionEntry 是一个 Prime 物品的发布版本。
type ItemVersionEntry struct {
	// 归一化后的版本号，如 `44`、`42.0.6`
	Version string `json:"version"`
	// 物品在 wiki 数据模块里的分类，如 `战甲`、`主武器`
	Kind string `json:"kind"`
}

// Versions 是 versions.json 的整体结构（TS 里叫 VersionsFile）。
type Versions struct {
	Meta  VersionsMeta                `json:"meta"`
	Items map[string]ItemVersionEntry `json:"items"`
}

// Versions 返回当前生效的版本索引。
//
// 覆盖规则与遗物数据完全一致：内嵌 versions.json 是基线，用户目录里的
// <userData>/data/versions.json 在能解析、时间戳不早于内嵌时覆盖它；否则用内嵌。
// 这样设置页「同步版本索引」写下的文件点完立刻生效，不需要重启。
func (s *Store) Versions() (*Versions, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.versions == nil {
		return nil, errors.New("版本索引尚未加载")
	}
	return s.versions, nil
}

// readVersions 从 fs.FS 读并解析 versions.json（内嵌数据源用）。
func readVersions(fsys fs.FS, name string) (*Versions, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("读取内嵌 %s 失败：%w", name, err)
	}
	var v Versions
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("解析内嵌 %s 失败：%w", name, err)
	}
	return &v, nil
}

// stampOfVersions 取版本索引的时间戳（meta.generatedAt）。
// 与 relics 的 stampOf 共用同一批布局；解析不了时返回零值，调用方把零值当作
// 「不可用于比较」。
func stampOfVersions(v *Versions) time.Time {
	if v == nil {
		return time.Time{}
	}
	raw := strings.TrimSpace(v.Meta.GeneratedAt)
	for _, layout := range stampLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

// loadUserVersions 尝试读用户版本索引，决定能不能用它。
//
// 规则与 loadUserDataset 一致：读不到、解析失败、时间戳为零或比内嵌旧，都返回
// use=false 并记中文日志。文件不存在是正常情况，不吵。
func loadUserVersions(userPath string, embedded *Versions) (*Versions, bool) {
	raw, err := os.ReadFile(userPath)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("dataset: 读取用户版本索引 %s 失败，改用内嵌数据：%v", userPath, err)
		}
		return nil, false
	}
	var userV Versions
	if err := json.Unmarshal(raw, &userV); err != nil {
		log.Printf("dataset: 解析用户版本索引 %s 失败，改用内嵌数据：%v", userPath, err)
		return nil, false
	}
	userStamp := stampOfVersions(&userV)
	if userStamp.IsZero() {
		log.Printf("dataset: 用户版本索引 %s 缺少可解析的时间戳，改用内嵌数据", userPath)
		return nil, false
	}
	if embeddedStamp := stampOfVersions(embedded); !embeddedStamp.IsZero() && userStamp.Before(embeddedStamp) {
		log.Printf("dataset: 用户版本索引 %s 比内嵌数据旧，改用内嵌数据", userPath)
		return nil, false
	}
	return &userV, true
}
