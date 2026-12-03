package pipeline

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

/* ---------------- 出处索引：掉落表 alias → 地点 → 遗物 ---------------- */

// LocationIndex 是「遗物名 → 出处列表」的索引。
//
// 形状对调用方是不透明的：值由 BuildLocationIndex 写入、只有 BuildRelics 消费。
// 用 map[string]any 是为了让 Task 11 能把索引在内存里传递而不暴露内部结构。
type LocationIndex map[string]any

// locNode 是一个任务节点（对应 TS 的 NodeInfo）。
type locNode struct {
	name       string
	planet     string
	nodeType   string
	minLevel   *int
	maxLevel   *int
	darkSector bool
	archwing   bool
	synthetic  bool
}

// withType 返回改了任务类型的副本（TS 里用对象展开，不能改原节点）。
func (n *locNode) withType(nodeType string) *locNode {
	copied := *n
	copied.nodeType = nodeType
	return &copied
}

// locEntry 是一条汇总出来的出处（对应 TS 的 LocEntry）。
type locEntry struct {
	planet     string
	node       string
	nodeType   string
	minLevel   *int
	maxLevel   *int
	darkSector bool
	archwing   bool
	synthetic  bool
	rotation   string
	chance     *float64
	radiant    bool
}

// locKey 是出处去重键；rotation 参与去重，所以同节点不同轮次是两条出处。
func (l *locEntry) locKey() string {
	return l.planet + "|" + l.node + "|" + l.nodeType + "|" + l.rotation
}

// locBucket 是一个遗物的出处集合：order 保留插入顺序，byKey 负责去重合并。
type locBucket struct {
	order []*locEntry
	byKey map[string]*locEntry
}

// landscapeTables 是开放地形在掉落表里的固定 alias。
//
// 希图斯/奥布山谷把遗物塞在赏金任务表里，Module:DropTables 用 "Landscape" 这个
// 占位 alias 表示「这个节点按星球去挂赏金表」。
var landscapeTables = map[string][]struct{ alias, name, nodeType string }{
	"Earth": {
		{alias: "Cetus Bounty", name: "Cetus Bounty", nodeType: "Cetus Bounty"},
		{alias: "Cetus Bounty (Steel Path)", name: "Cetus Bounty (Steel Path)", nodeType: "Cetus Bounty"},
		{alias: "Ghoul Bounty", name: "Ghoul Bounty", nodeType: "Ghoul Bounty"},
	},
	"Venus": {
		{alias: "Orb Vallis Bounty", name: "Orb Vallis Bounty", nodeType: "Orb Vallis Bounty"},
		{alias: "Orb Vallis Bounty (Steel Path)", name: "Orb Vallis Bounty (Steel Path)", nodeType: "Orb Vallis Bounty"},
	},
}

// 地点推断规则，顺序敏感：proxima 系列必须排在星球名之前。
var planetRules = []struct {
	re     *regexp.Regexp
	planet string
}{
	{regexp.MustCompile(`(?i)veil proxima`), "Veil Proxima"},
	{regexp.MustCompile(`(?i)saturn proxima`), "Saturn Proxima"},
	{regexp.MustCompile(`(?i)neptune proxima`), "Neptune Proxima"},
	{regexp.MustCompile(`(?i)pluto proxima`), "Pluto Proxima"},
	{regexp.MustCompile(`(?i)venus proxima`), "Venus Proxima"},
	{regexp.MustCompile(`(?i)earth proxima`), "Earth Proxima"},
	{regexp.MustCompile(`(?i)uranus proxima`), "Uranus Proxima"},
	{regexp.MustCompile(`(?i)plague star|ghoul|cetus|eidolon`), "Earth"},
	{regexp.MustCompile(`(?i)profit-taker|orb vallis|thermia`), "Venus"},
	{regexp.MustCompile(`(?i)isolation vault|necralisk|deimos`), "Deimos"},
	{regexp.MustCompile(`(?i)entrati`), "Deimos"},
	{regexp.MustCompile(`(?i)sanctuary onslaught|simulacrum`), "Sanctuary Onslaught"},
	{regexp.MustCompile(`(?i)zariman`), "Zariman"},
	{regexp.MustCompile(`(?i)höllvania|hollvania`), "Höllvania"},
	{regexp.MustCompile(`(?i)duviri|circuit`), "Duviri"},
	{regexp.MustCompile(`(?i)dark refractory`), "Dark Refractory"},
	{regexp.MustCompile(`(?i)kuva`), "Kuva Fortress"},
	{regexp.MustCompile(`(?i)void`), "Void"},
	{regexp.MustCompile(`(?i)lua`), "Lua"},
	{regexp.MustCompile(`(?i)invasion`), "Invasion"},
}

// inferPlanet 从名字/alias 推断星球，推断不出返回空串。
func inferPlanet(hint string) string {
	for _, rule := range planetRules {
		if rule.re.MatchString(hint) {
			return rule.planet
		}
	}
	return ""
}

// 掉落表里的一条遗物（对应 TS 的 RawRelicItem）。
type tableRelicItem struct {
	relic   string
	chance  *float64
	radiant bool
}

var radiantSuffixRe = regexp.MustCompile(`\s*\(Radiant\)\s*$`)

// relicItemsOf 从形如 { "Meso Y2", "Relic", 2.65 } 的列表里抽出遗物条目。
func relicItemsOf(list any) []tableRelicItem {
	arr, _ := list.([]any)
	out := make([]tableRelicItem, 0, len(arr))
	for _, entry := range arr {
		cells, _ := entry.([]any)
		if len(cells) < 2 {
			continue
		}
		name, ok := cells[0].(string)
		if !ok {
			continue
		}
		kind, ok := cells[1].(string)
		if !ok || kind != "Relic" {
			continue
		}
		var chance *float64
		if f, ok := cells[2].(float64); ok {
			value := f
			chance = &value
		}
		out = append(out, tableRelicItem{
			relic:   strings.TrimSpace(radiantSuffixRe.ReplaceAllString(name, "")),
			chance:  chance,
			radiant: radiantSuffixRe.MatchString(name),
		})
	}
	return out
}

// relicItemsOfTable 取一条掉落表里的全部遗物：Rewards 各轮次 + Relics 表。
func relicItemsOfTable(table map[string]any) []tableRelicItem {
	if table == nil {
		return nil
	}
	var out []tableRelicItem
	if rewards, ok := table["Rewards"].(map[string]any); ok {
		for _, rotation := range sortedKeys(rewards) {
			out = append(out, relicItemsOf(rewards[rotation])...)
		}
	}
	if relics, ok := table["Relics"]; ok {
		out = append(out, relicItemsOf(relics)...)
	}
	return out
}

// tableMeta 是掉落表的展示元数据（对应 TS 的 tableMeta 值）。
type tableMeta struct {
	key      string
	name     string
	nodeType string
}

// BuildLocationIndex 解析掉落表与节点表，建立「遗物 → 出处」索引。
//
// 逻辑对应 wiki 的 Module:DropTables：
//   - 遍历 MissionDetails，跳过没有掉落表的节点；
//   - 优先用 DropTableAlias，没有则用 CacheDropTableAlias；
//   - 开放地形另外挂上赏金表；
//   - 没挂在任何节点上的掉落表退化为「地图: 类型」形式的地点，避免遗物找不到
//     出处。
//
// 遍历 Missions 表时按**排序后的键**走。TS 用的是对象插入顺序，但本数据集里
// 可能与顺序相关的只有重复 alias（ConjunctionSurvival1/2、Isleweaver 各两张），
// 它们既没挂在任何节点上、也不含遗物，所以排序遍历与 TS 结果一致且更确定
// （Go map 迭代顺序是随机的，不排序会让同一份输入产出不同结果）。
func BuildLocationIndex(raw RawModules) (LocationIndex, error) {
	dropsSrc, ok := raw[ModuleDropTables]
	if !ok || strings.TrimSpace(dropsSrc) == "" {
		return nil, fmt.Errorf("缺少 %s 模块原文，无法建立出处索引", ModuleDropTables)
	}
	missionsSrc, ok := raw[ModuleMissions]
	if !ok || strings.TrimSpace(missionsSrc) == "" {
		return nil, fmt.Errorf("缺少 %s 模块原文，无法建立出处索引", ModuleMissions)
	}
	dropData, err := ParseModule(dropsSrc)
	if err != nil {
		return nil, fmt.Errorf("解析 %s 模块失败：%w", ModuleDropTables, err)
	}
	missionData, err := ParseModule(missionsSrc)
	if err != nil {
		return nil, fmt.Errorf("解析 %s 模块失败：%w", ModuleMissions, err)
	}
	missionsTables, _ := dropData["Missions"].(map[string]any)
	if len(missionsTables) == 0 {
		return nil, fmt.Errorf("%s 模块缺少 Missions 表或为空，模块格式可能变了", ModuleDropTables)
	}
	details, _ := missionData["MissionDetails"].([]any)
	if len(details) == 0 {
		return nil, fmt.Errorf("%s 模块缺少 MissionDetails 或为空，模块格式可能变了", ModuleMissions)
	}

	// —— 1. 节点 → 掉落表
	tableIndex := make(map[string][]*locNode)
	addTable := func(alias string, info *locNode) {
		if alias == "" {
			return
		}
		tableIndex[alias] = append(tableIndex[alias], info)
	}

	for _, entry := range details {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		name := stringField(m, "Name")
		if name == "" {
			continue
		}
		node := &locNode{
			name:       name,
			planet:     stringField(m, "Planet"),
			nodeType:   stringField(m, "Type"),
			minLevel:   intField(m, "MinLevel"),
			maxLevel:   intField(m, "MaxLevel"),
			darkSector: flagField(m, "IsDarkSector"),
			archwing:   flagField(m, "IsArchwing"),
		}
		primary, hasPrimary := m["DropTableAlias"].(string)
		fallback, hasFallback := m["CacheDropTableAlias"].(string)
		if hasPrimary && primary == "Landscape" {
			for _, extra := range landscapeTables[node.planet] {
				addTable(extra.alias, node.withType(extra.nodeType))
			}
			if hasFallback && fallback != "" {
				addTable(fallback, node)
			}
		} else if (hasPrimary && primary != "") || (hasFallback && fallback != "") {
			alias := primary
			if alias == "" {
				alias = fallback
			}
			addTable(alias, node)
		}
		if extra, ok := m["ExtraDropTableAlias"].(string); ok {
			copied := *node
			addTable(extra, &copied)
		}
	}

	// —— 1.5 没挂在任何节点上的掉落表（赏金、赤毒虹吸、面纱比邻星兴趣点等）
	usedAliases := make(map[string]bool, len(tableIndex))
	for alias := range tableIndex {
		usedAliases[alias] = true
	}
	for _, key := range sortedKeys(missionsTables) {
		table, ok := missionsTables[key].(map[string]any)
		if !ok || table == nil {
			continue
		}
		if flagField(table, "_IgnoreEntry") {
			continue
		}
		alias := key
		if s, ok := table["Alias"].(string); ok {
			alias = s
		}
		if usedAliases[alias] || usedAliases[key] {
			continue
		}
		_, hasRewards := table["Rewards"]
		_, hasRelics := table["Relics"]
		_, hasRelicChance := table["RelicChance"]
		if !hasRewards && !hasRelics && !hasRelicChance {
			continue
		}
		label := alias
		if s, ok := table["Name"].(string); ok {
			label = s
		}
		planet := inferPlanet(label)
		if planet == "" {
			planet = inferPlanet(alias)
		}
		if planet == "" {
			planet = inferPlanet(key)
		}
		if planet == "" {
			planet = "Kuva Fortress"
		}
		nodeType := label
		if s, ok := table["Type"].(string); ok {
			nodeType = s
		}
		addTable(alias, &locNode{
			name:      label,
			planet:    planet,
			nodeType:  nodeType,
			synthetic: true,
		})
		usedAliases[alias] = true
	}

	// —— 2. 掉落表 → 遗物
	metaByAlias := make(map[string]*tableMeta)
	for _, key := range sortedKeys(missionsTables) {
		table, ok := missionsTables[key].(map[string]any)
		if !ok || table == nil {
			continue
		}
		if flagField(table, "_IgnoreEntry") {
			continue
		}
		if len(relicItemsOfTable(table)) == 0 {
			continue
		}
		alias := key
		if s, ok := table["Alias"].(string); ok {
			alias = s
		}
		meta := &tableMeta{key: key, name: alias}
		if s, ok := table["Name"].(string); ok {
			meta.name = s
		}
		if s, ok := table["Type"].(string); ok {
			meta.nodeType = s
		}
		metaByAlias[alias] = meta
		// 键名可能与 Alias 不一致（如 ConjunctionSurvival1Extra），两处都要挂。
		if key != alias {
			if _, exists := metaByAlias[key]; !exists {
				metaByAlias[key] = meta
			}
		}
	}

	// —— 3. 汇总遗物 → 出处
	index := make(LocationIndex)
	addLoc := func(relic string, loc *locEntry) {
		bucket, ok := index[relic].(*locBucket)
		if !ok {
			bucket = &locBucket{byKey: make(map[string]*locEntry)}
			index[relic] = bucket
		}
		key := loc.locKey()
		prev, ok := bucket.byKey[key]
		if !ok {
			bucket.byKey[key] = loc
			bucket.order = append(bucket.order, loc)
			return
		}
		// 同一节点可能有多个轮次/不同概率，取更高的那个。
		if loc.chance != nil && (prev.chance == nil || *loc.chance > *prev.chance) {
			prev.chance = loc.chance
			prev.rotation = loc.rotation
			prev.radiant = prev.radiant || loc.radiant
			return
		}
		prev.radiant = prev.radiant || loc.radiant
	}

	mkLoc := func(node *locNode, item tableRelicItem, rotation string) *locEntry {
		return &locEntry{
			planet:     node.planet,
			node:       node.name,
			nodeType:   node.nodeType,
			minLevel:   node.minLevel,
			maxLevel:   node.maxLevel,
			darkSector: node.darkSector,
			archwing:   node.archwing,
			synthetic:  node.synthetic,
			rotation:   rotation,
			chance:     item.chance,
			radiant:    item.radiant,
		}
	}

	for _, alias := range sortedKeysOfMeta(metaByAlias) {
		meta := metaByAlias[alias]
		table, ok := missionsTables[meta.key].(map[string]any)
		if !ok {
			continue
		}
		nodes := tableIndex[alias]
		if rewards, ok := table["Rewards"].(map[string]any); ok {
			for _, rotation := range sortedKeys(rewards) {
				list := rewards[rotation]
				arr, _ := list.([]any)
				// 只有多个轮次时轮次才有区分意义，单轮次表记空串。
				rotationLabel := ""
				if len(arr) > 1 {
					rotationLabel = rotation
				}
				for _, item := range relicItemsOf(list) {
					for _, node := range nodes {
						addLoc(item.relic, mkLoc(node, item, rotationLabel))
					}
				}
			}
		}
		// 赏金类掉落表用 Relics（非轮次表）：没有轮次概念。
		if relics, ok := table["Relics"]; ok {
			for _, item := range relicItemsOf(relics) {
				for _, node := range nodes {
					addLoc(item.relic, mkLoc(node, item, ""))
				}
			}
		}
	}

	return index, nil
}

// sortedKeys 返回 map 的有序键，保证遍历结果确定。
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// sortedKeysOfMeta 返回 tableMeta map 的有序键。
func sortedKeysOfMeta(m map[string]*tableMeta) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// stringField 取字符串字段，缺失或非字符串时返回空串。
func stringField(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// intField 取整数字段；Lua 数字都是 float64，缺失或非数字返回 nil。
func intField(m map[string]any, key string) *int {
	f, ok := m[key].(float64)
	if !ok {
		return nil
	}
	value := int(f)
	return &value
}

// flagField 取布尔标记：Lua 里只写 true 的字段不存在，bool 之外的值按 truthy
// 处理（对应 TS 的 Boolean(x)）。
func flagField(m map[string]any, key string) bool {
	switch value := m[key].(type) {
	case bool:
		return value
	case float64:
		return value != 0
	case string:
		return value != ""
	}
	return false
}
