package dataset

/* ---------------- 中文名产物（data/names.json） ---------------- */

// data/names.json 是 scripts/build-names.ts 的产出，结构比遗物、版本两个文件
// 更简单：一份「英文 → 中文」查表，加元信息。类型逐字段镜像 TS 的
// NameSourceInfo / NameCounts 输出，json tag 与字段名一致。这里没有 omitempty：
// TS 每次都写全字段，Go 侧写盘时也要写全，零差异由黄金测试钉住。

// NameSourceItems 是 meta.sources.items，描述社区词库 Data:UserDict.json。
type NameSourceItems struct {
	Page      string `json:"page"`
	URL       string `json:"url"`
	FetchedAt string `json:"fetchedAt"`
	Entries   int    `json:"entries"`
}

// NameSourceDictCY 是 meta.sources.dictcy，描述官方对照表 Data:DictCY.tabx。
type NameSourceDictCY struct {
	Page      string `json:"page"`
	URL       string `json:"url"`
	FetchedAt string `json:"fetchedAt"`
	Rows      int    `json:"rows"`
}

// NameSourceRedirects 是 meta.sources.planetsAndMissionTypes，描述星球、任务
// 类型中文名的来源（MediaWiki API 的 redirects 查询）。
type NameSourceRedirects struct {
	API       string `json:"api"`
	FetchedAt string `json:"fetchedAt"`
}

// NamesSources 是 names.json 的三类来源。
type NamesSources struct {
	Items                  NameSourceItems     `json:"items"`
	DictCY                 NameSourceDictCY    `json:"dictcy"`
	PlanetsAndMissionTypes NameSourceRedirects `json:"planetsAndMissionTypes"`
}

// NamesCounts 是 names.json 的 meta.counts。
//
// 字段顺序就是 TS 的写出顺序（userDictEntries first）；relics.json 的
// meta.nameSource.dictStats 也直接复用这十个计数（见 Map）。
type NamesCounts struct {
	UserDictEntries    int `json:"userDictEntries"`
	DictRows           int `json:"dictRows"`
	ItemsWithCN        int `json:"itemsWithCN"`
	ItemsFromUserDict  int `json:"itemsFromUserDict"`
	ItemsFromDictCY    int `json:"itemsFromDictCY"`
	ItemsSameAsEnglish int `json:"itemsSameAsEnglish"`
	ItemsSkipped       int `json:"itemsSkipped"`
	Planets            int `json:"planets"`
	MissionTypes       int `json:"missionTypes"`
	Nodes              int `json:"nodes"`
}

// Map 返回与 TS 的 { ...counts } 结构一致的十键 map。
//
// 遗物管线的 meta.nameSource.dictStats 存的就是 map[string]int；用 map 而不是
// struct 是为了让 JSON 键集合与 TS 完全一致（relics.json 已有数据就是 map）。
func (c NamesCounts) Map() map[string]int {
	return map[string]int{
		"userDictEntries":    c.UserDictEntries,
		"dictRows":           c.DictRows,
		"itemsWithCN":        c.ItemsWithCN,
		"itemsFromUserDict":  c.ItemsFromUserDict,
		"itemsFromDictCY":    c.ItemsFromDictCY,
		"itemsSameAsEnglish": c.ItemsSameAsEnglish,
		"itemsSkipped":       c.ItemsSkipped,
		"planets":            c.Planets,
		"missionTypes":       c.MissionTypes,
		"nodes":              c.Nodes,
	}
}

// NamesMeta 是 names.json 的 meta 段。
type NamesMeta struct {
	GeneratedAt string       `json:"generatedAt"`
	Policy      []string     `json:"policy"`
	Sources     NamesSources `json:"sources"`
	Counts      NamesCounts  `json:"counts"`
}

// Names 是 data/names.json 的完整形状。
//
// 注意：Items 的键是**原始英文名**（1092 个），不是归一化键；归一化只在管线
// 内存索引里做（见 pipeline 的 normKey）。两者都保留 "Silva& Aegis Prime" 与
// "Silva & Aegis Prime"，所以 items 比归一化后的索引多一条。
type Names struct {
	Meta         NamesMeta         `json:"meta"`
	Items        map[string]string `json:"items"`
	FromUserDict []string          `json:"fromUserDict"`
	Planets      map[string]string `json:"planets"`
	MissionTypes map[string]string `json:"missionTypes"`
	Nodes        map[string]string `json:"nodes"`
}
