package dataset

import (
	"encoding/json"
	"fmt"
	"io/fs"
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

// Versions 只读内嵌的 versions.json，用户目录不覆盖它（暂无需求）。
func (s *Store) Versions() (*Versions, error) {
	raw, err := fs.ReadFile(s.embedded, versionsFile)
	if err != nil {
		return nil, fmt.Errorf("读取内嵌 %s 失败：%w", versionsFile, err)
	}
	var v Versions
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("解析内嵌 %s 失败：%w", versionsFile, err)
	}
	return &v, nil
}
