package pipeline

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

/* ---------------- 中文名索引（data/names.json） ---------------- */

// NameIndex 是中文名索引：归一化英文键 → 中文名。
//
// 对应 scripts/sync-relics.ts 里的 NM。键在载入时就已归一化（见 normKey），
// 查不到就返回 nil —— 绝不回退英文、绝不推导，这是项目铁律里「没有中文就留
// null」的落地。
type NameIndex struct {
	Items   map[string]string
	Planets map[string]string
	Types   map[string]string
	Nodes   map[string]string
	Meta    *NamesMeta
}

// NamesMeta 是 data/names.json 的 meta 段里本管线用得到的部分。
type NamesMeta struct {
	GeneratedAt *string        `json:"generatedAt"`
	Counts      map[string]int `json:"counts"`
}

// namesFile 是 data/names.json 的磁盘形状。
type namesFile struct {
	Meta         *NamesMeta        `json:"meta"`
	Items        map[string]string `json:"items"`
	Planets      map[string]string `json:"planets"`
	MissionTypes map[string]string `json:"missionTypes"`
	Nodes        map[string]string `json:"nodes"`
}

// normKey 归一化查表键：大小写、& 两侧空格、连续空格。
//
// DictCY 里写的是 "Silva& Aegis Prime"，英文数据里是 "Silva & Aegis Prime"，
// 所以查表前必须先把这些差异抹平。
func normKey(s string) string {
	s = strings.ToLower(s)
	s = ampSpaceRe.ReplaceAllString(s, "&")
	s = spaceRunRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

var (
	ampSpaceRe = regexp.MustCompile(`\s*&\s*`)
	spaceRunRe = regexp.MustCompile(`\s+`)
)

// ParseNames 解析 data/names.json 的内容。
func ParseNames(data []byte) (*NameIndex, error) {
	var file namesFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("解析中文名词库失败：%w", err)
	}
	return &NameIndex{
		Items:   normalizeMap(file.Items),
		Planets: normalizeMap(file.Planets),
		Types:   normalizeMap(file.MissionTypes),
		Nodes:   normalizeMap(file.Nodes),
		Meta:    file.Meta,
	}, nil
}

// LoadNames 读取并解析 data/names.json。
//
// 中文名缺失不该阻塞同步（TS 的行为是「读不到就全部退回英文」），但本函数是
// 显式调用的加载入口，调用方要自己决定是否容忍错误；Task 11 的离线流程里
// names.json 是必需输入，所以这里如实返回错误。
func LoadNames(path string) (*NameIndex, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取中文名词库 %s 失败：%w", path, err)
	}
	idx, err := ParseNames(data)
	if err != nil {
		return nil, fmt.Errorf("%s：%w", path, err)
	}
	return idx, nil
}

// normalizeMap 把「英文 → 中文」转成「归一化英文 → 中文」。
func normalizeMap(raw map[string]string) map[string]string {
	out := make(map[string]string, len(raw))
	for en, cn := range raw {
		out[normKey(en)] = cn
	}
	return out
}

// itemCN 取物品中文名；没有就返回 nil。
func (n *NameIndex) itemCN(en string) *string {
	if n == nil {
		return nil
	}
	return lookupCN(n.Items, en)
}

// planetCN 取星球中文名；没有就返回 nil。
func (n *NameIndex) planetCN(en string) *string {
	if n == nil {
		return nil
	}
	return lookupCN(n.Planets, en)
}

// missionTypeCN 取任务类型中文名；没有就返回 nil。
func (n *NameIndex) missionTypeCN(en string) *string {
	if n == nil {
		return nil
	}
	return lookupCN(n.Types, en)
}

// nodeCN 取节点中文名；没有就返回 nil。
func (n *NameIndex) nodeCN(en string) *string {
	if n == nil {
		return nil
	}
	return lookupCN(n.Nodes, en)
}

// lookupCN 在指定表里查中文名；查不到返回 nil（绝不回退英文）。
func lookupCN(table map[string]string, en string) *string {
	cn, ok := table[normKey(en)]
	if !ok {
		return nil
	}
	return &cn
}
