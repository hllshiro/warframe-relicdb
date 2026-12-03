package pipeline

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"warframe-relicdb/internal/dataset"
)

/* ---------------- 遗物掉落管线：Module:Void/data → dataset.Dataset ---------------- */

// rawDrop 是遗物 Lua 里的一条掉落项。
type rawDrop struct {
	item   string
	part   string
	rarity string
}

// rawRelic 是遗物 Lua 里的一条遗物。
type rawRelic struct {
	name       string
	tier       string
	vaulted    *string
	introduced string
	isBaro     bool
	drops      []rawDrop
}

// relicAnchorRe 是 RelicData 里一级条目的锚点：`["Axi A21"] = {`。
var relicAnchorRe = regexp.MustCompile(`\["([^"\]]+)"\]\s*=\s*\{`)

// relicNamesInSource 从模块原文里按出现顺序取出遗物名。
//
// 为什么需要它：ParseModule 返回的是 map，键顺序丢了；而 items[].parts 的顺序
// 由「遗物在原文里的顺序」决定（同步脚本按源顺序聚合部件，只有 items 本身
// 按物品名排序）。所以遗物顺序必须从原文恢复，否则部件顺序会与现有数据不一致。
//
// 起点与 TS 一致：第一个 `RelicData = {` 之后。该位置可能是 `local RelicData = {}`
// 的空声明，但真正的数据表在其后，锚点扫描仍按原文顺序拿到全部条目。名字是否
// 有效以解析结果为准（只保留 RelicData 里真实存在的键），这样即使原文件里别处
// 也有 `["x"] = {`，也不会混进遗物列表。
func relicNamesInSource(src string, relicData map[string]any) []string {
	start := strings.Index(src, "RelicData = {")
	if start < 0 {
		return sortedRelicKeys(relicData)
	}
	matches := relicAnchorRe.FindAllStringSubmatch(src[start:], -1)
	names := make([]string, 0, len(relicData))
	seen := make(map[string]bool, len(relicData))
	for _, m := range matches {
		name := m[1]
		if _, ok := relicData[name]; !ok || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	// 锚点没覆盖全（例如模块格式变了）时，把剩下的键按字典序补上，保证结果
	// 确定且不丢遗物。
	if len(names) != len(relicData) {
		missing := make([]string, 0, len(relicData)-len(names))
		for name := range relicData {
			if !seen[name] {
				missing = append(missing, name)
			}
		}
		sort.Strings(missing)
		names = append(names, missing...)
	}
	return names
}

// sortedRelicKeys 是拿不到原文顺序时的退路：按字典序取键。
func sortedRelicKeys(relicData map[string]any) []string {
	keys := make([]string, 0, len(relicData))
	for key := range relicData {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// parseRelics 把 RelicData 表按源顺序组装成遗物列表。
//
// 取值以 ParseModule 的结果为准，顺序以原文为准（见 relicNamesInSource）。
// 字段缺省的处理与 TS 的 parseRelics 一致：Tier 缺省取名字第一段、Vaulted 缺省
// 视为未下架（available）、Introduced 缺省为空串、IsBaro 缺省 false。
func parseRelics(src string, relicData map[string]any) []rawRelic {
	names := relicNamesInSource(src, relicData)
	relics := make([]rawRelic, 0, len(names))
	for _, name := range names {
		table, ok := relicData[name].(map[string]any)
		if !ok {
			continue
		}
		tier := stringField(table, "Tier")
		if tier == "" {
			tier = firstWord(name)
		}
		relic := rawRelic{
			name:       name,
			tier:       tier,
			introduced: stringField(table, "Introduced"),
			isBaro:     flagField(table, "IsBaro"),
		}
		if vaulted, ok := table["Vaulted"].(string); ok && vaulted != "" {
			value := vaulted
			relic.vaulted = &value
		}
		if drops, ok := table["Drops"].([]any); ok {
			relic.drops = make([]rawDrop, 0, len(drops))
			for _, entry := range drops {
				drop, ok := entry.(map[string]any)
				if !ok {
					continue
				}
				item := stringField(drop, "Item")
				rarity := stringField(drop, "Rarity")
				// TS 的正则要求 Item 与 Rarity 都非空，空字段的条目本来就不会
				// 被它匹配到，这里保持一致。
				if item == "" || rarity == "" {
					continue
				}
				relic.drops = append(relic.drops, rawDrop{
					item:   item,
					part:   stringField(drop, "Part"),
					rarity: rarity,
				})
			}
		}
		relics = append(relics, relic)
	}
	return relics
}

// BuildRelics 是遗物数据管线的纯函数入口：模块原文 → 完整的 dataset.Dataset。
//
// 它不读文件、不写文件、不联网，因此测试里可以直接用真实 fixture 驱动。
// locIndex 由 BuildLocationIndex 产出；传 nil 等价于「没有出处数据」（对应 TS
// 里 drops/missions 缺失时的行为）。names 是中文名索引；传 nil 时所有中文名
// 留空（对应 TS 读不到 names.json 的行为）。
//
// 与原简报相比多了一个 names 参数：简报里的三参签名拿不到中文词库，而
// dataset.Dataset 的中文字段必须由词库填充，否则 Task 11 会产出一份全空
// 中文名的数据且无人察觉。
func BuildRelics(ctx context.Context, raw RawModules, locIndex map[string]any, names *NameIndex) (*dataset.Dataset, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	voidSrc, ok := raw[ModuleVoid]
	if !ok || strings.TrimSpace(voidSrc) == "" {
		return nil, fmt.Errorf("缺少 %s 模块原文", ModuleVoid)
	}
	module, err := ParseModule(voidSrc)
	if err != nil {
		return nil, fmt.Errorf("解析 %s 模块失败：%w", ModuleVoid, err)
	}
	relicData, ok := module["RelicData"].(map[string]any)
	if !ok || len(relicData) == 0 {
		return nil, fmt.Errorf("%s 模块缺少 RelicData 表或为空，模块格式可能变了", ModuleVoid)
	}
	// 物品表从掉落聚合，不读 PrimeData：Module:Void/data 的 PrimeData 由运行时
	// IIFE 构造，静态解析只能得到空表（见 lua_test.go 的 R13 断言）。
	relics := parseRelics(voidSrc, relicData)
	if len(relics) < 500 {
		return nil, fmt.Errorf("解析异常：只得到 %d 个遗物（预期 700+）", len(relics))
	}
	return buildPayload(relics, locIndex, names), nil
}

/* ---------------- 组装 Dataset ---------------- */

// buildPayload 把遗物列表与出处索引组装成 dataset.Dataset。
func buildPayload(relics []rawRelic, locIndex map[string]any, names *NameIndex) *dataset.Dataset {
	generatedAt := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	// 遗物行按「档位 → 编号字母 → 编号数字」排序。
	sortedRelics := make([]rawRelic, len(relics))
	copy(sortedRelics, relics)
	sort.SliceStable(sortedRelics, func(i, j int) bool {
		a, b := sortedRelics[i], sortedRelics[j]
		if ta, tb := tierIndex(a.tier), tierIndex(b.tier); ta != tb {
			return ta < tb
		}
		la, na := splitName(a.name)
		lb, nb := splitName(b.name)
		if la != lb {
			return la < lb
		}
		return na < nb
	})

	relicRows := make([]dataset.Relic, 0, len(sortedRelics))
	for _, r := range sortedRelics {
		common := make([]dataset.RelicDropBrief, 0, len(r.drops))
		uncommon := make([]dataset.RelicDropBrief, 0, len(r.drops))
		rare := make([]dataset.RelicDropBrief, 0, len(r.drops))
		drops := make([]dataset.RelicDrop, 0, len(r.drops))
		for _, d := range r.drops {
			itemCN := names.itemCN(d.item)
			full := d.item
			if d.part != "" {
				full = d.item + " " + d.part
			}
			partCNText := partCNOf(d.part)
			var fullCN *string
			if itemCN != nil {
				value := *itemCN
				if d.part != "" {
					value = *itemCN + " " + partCNText
				}
				fullCN = &value
			}
			brief := dataset.RelicDropBrief{Item: d.item, ItemCN: itemCN, Full: full, FullCN: fullCN}
			switch d.rarity {
			case "Common":
				common = append(common, brief)
			case "Uncommon":
				uncommon = append(uncommon, brief)
			case "Rare":
				rare = append(rare, brief)
			}
			drops = append(drops, dataset.RelicDrop{
				Item:     d.item,
				ItemCN:   itemCN,
				Part:     d.part,
				PartCN:   partCNText,
				Full:     full,
				FullCN:   fullCN,
				Rarity:   d.rarity,
				RarityCN: rarityCNOf(d.rarity),
			})
		}

		row := dataset.Relic{
			Name:       r.name,
			NameCN:     cnRelicName(r.name, r.tier),
			Tier:       r.tier,
			TierCN:     tierCNOf(r.tier),
			Code:       relicCode(r.name),
			Vaulted:    r.vaulted != nil,
			Introduced: r.introduced,
			IsBaro:     r.isBaro,
			Status:     "available",
			Drops:      drops,
			Common:     common,
			Uncommon:   uncommon,
			Rare:       rare,
			Locations:  locationsOf(r.name, locIndex, names),
		}
		if row.Vaulted {
			row.Status = "vaulted"
			row.VaultedIn = *r.vaulted
		}
		relicRows = append(relicRows, row)
	}

	items := buildItems(relics, names)

	// —— 统计
	byTier := make(map[string]dataset.TierStats, len(tierOrder))
	for _, tier := range tierOrder {
		stat := dataset.TierStats{CN: tierCN[tier]}
		for _, r := range relics {
			if r.tier != tier {
				continue
			}
			if r.vaulted != nil {
				stat.Vaulted++
			} else {
				stat.Available++
			}
		}
		byTier[tier] = stat
	}
	stats := dataset.RelicStats{
		GeneratedAt:     generatedAt,
		TotalRelics:     len(relics),
		ByTier:          byTier,
		TotalItems:      len(items),
		VaultedRelics:   0,
		AvailableRelics: 0,
	}
	for _, r := range relics {
		if r.vaulted != nil {
			stats.VaultedRelics++
		} else {
			stats.AvailableRelics++
		}
	}
	for _, item := range items {
		if item.Obtainable {
			stats.ObtainableItems++
		}
	}
	for _, row := range relicRows {
		if len(row.Locations) == 0 {
			continue
		}
		stats.RelicsWithLocations++
		if !row.Vaulted {
			stats.AvailableWithLocations++
		}
	}

	facets := buildFacets(relicRows, names)

	// —— 没有中文名的清单（灰机词库与 DictCY 都没有这些条目，界面只显示英文）
	allItemNames, missingCN := cnCoverageOf(relics, names)

	meta := dataset.RelicMeta{
		Source:         "https://wiki.warframe.com/wiki/Module:Void/data",
		SourcePage:     "Module:Void/data",
		LocationSource: "Module:DropTables/data + Module:Missions/data",
		NameSource: dataset.NameSourceInfo{
			Items:                  "灰机 wiki：模块:Translate → Data:UserDict.json（社区词库，优先）；缺失时用 Data:DictCY.tabx 的「国际服名称」列",
			PlanetsAndMissionTypes: "灰机 wiki api redirects（英文页名 → 中文页名）",
			Rule:                   "没有中文就留 null，界面只显示英文；不推导、不补全、不使用国服名称",
			DictStats:              namesMetaDictStats(names),
			GeneratedAt:            namesMetaGeneratedAt(names),
		},
		TierOrder:   append([]string(nil), tierOrder...),
		TierCN:      copyStringMap(tierCN),
		RarityCN:    copyStringMap(rarityCN),
		GeneratedAt: generatedAt,
		CNCoverage: dataset.CNCoverage{
			Total:      allItemNames,
			Translated: allItemNames - len(missingCN),
			Missing:    missingCN,
		},
	}

	return &dataset.Dataset{
		Meta:   meta,
		Stats:  stats,
		Facets: facets,
		Relics: relicRows,
		Items:  items,
	}
}

// buildItems 聚合「物品 → 部件 → 出处遗物」。
//
// 遍历用的是**未排序**的 relics（模块原文顺序），因为部件的出现顺序由它决定：
// TS 用 Map 的插入顺序聚合并原样输出，这里用切片显式保留同一顺序。
func buildItems(relics []rawRelic, names *NameIndex) []dataset.PrimeItem {
	type sourceRef struct {
		relic   string
		rarity  string
		vaulted bool
	}
	type partAcc struct {
		part    string
		partCN  string
		sources []sourceRef
	}
	type itemAcc struct {
		item     string
		category string
		parts    []*partAcc
		byPart   map[string]*partAcc
	}

	order := make([]*itemAcc, 0, len(relics))
	byItem := make(map[string]*itemAcc)
	for _, r := range relics {
		for _, d := range r.drops {
			acc, ok := byItem[d.item]
			if !ok {
				acc = &itemAcc{item: d.item, category: classify(d.item), byPart: make(map[string]*partAcc)}
				byItem[d.item] = acc
				order = append(order, acc)
			}
			part, ok := acc.byPart[d.part]
			if !ok {
				part = &partAcc{part: d.part, partCN: partCNOf(d.part)}
				acc.byPart[d.part] = part
				acc.parts = append(acc.parts, part)
			}
			part.sources = append(part.sources, sourceRef{
				relic:   r.name,
				rarity:  d.rarity,
				vaulted: r.vaulted != nil,
			})
		}
	}

	items := make([]dataset.PrimeItem, 0, len(order))
	for _, acc := range order {
		itemCN := names.itemCN(acc.item)
		parts := make([]dataset.ItemPart, 0, len(acc.parts))
		allAvailable := len(acc.parts) > 0
		partially := false
		for _, part := range acc.parts {
			sources := make([]string, 0, len(part.sources))
			availableFrom := make([]string, 0, len(part.sources))
			rarity := ""
			for _, source := range part.sources {
				sources = append(sources, source.relic)
				if source.vaulted {
					continue
				}
				availableFrom = append(availableFrom, source.relic)
				if rarity == "" {
					rarity = source.rarity
				}
			}
			if rarity == "" && len(part.sources) > 0 {
				rarity = part.sources[0].rarity
			}
			sortRelicNames(sources)
			sortRelicNames(availableFrom)
			if len(availableFrom) == 0 {
				allAvailable = false
			} else {
				partially = true
			}
			full := acc.item
			if part.part != "" {
				full = acc.item + " " + part.part
			}
			var fullCN *string
			if itemCN != nil {
				value := *itemCN
				if part.part != "" {
					value = *itemCN + " " + part.partCN
				}
				fullCN = &value
			}
			parts = append(parts, dataset.ItemPart{
				Part:          part.part,
				PartCN:        part.partCN,
				Full:          full,
				FullCN:        fullCN,
				ItemCN:        itemCN,
				Sources:       sources,
				AvailableFrom: availableFrom,
				Rarity:        rarity,
			})
		}
		status := "vaulted"
		if allAvailable {
			status = "available"
		} else if partially {
			status = "partial"
		}
		items = append(items, dataset.PrimeItem{
			Item:       acc.item,
			ItemCN:     itemCN,
			Category:   acc.category,
			Parts:      parts,
			PartCount:  len(parts),
			Obtainable: allAvailable,
			Partially:  partially,
			Status:     status,
		})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Item < items[j].Item })
	return items
}

// buildFacets 汇总筛选器用的星球/任务类型维度。
//
// 只统计非入库遗物：筛选器主要服务于「现在能刷到的」，入库遗物出处仅供参考。
func buildFacets(relicRows []dataset.Relic, names *NameIndex) dataset.RelicFacets {
	planetCount := make(map[string]int)
	typeCount := make(map[string]int)
	for _, row := range relicRows {
		if row.Vaulted {
			continue
		}
		planets := make(map[string]bool)
		types := make(map[string]bool)
		for _, loc := range row.Locations {
			planets[loc.Planet] = true
			types[loc.Type] = true
		}
		for planet := range planets {
			planetCount[planet]++
		}
		for nodeType := range types {
			typeCount[nodeType]++
		}
	}

	planets := make([]dataset.FacetEntry, 0, len(planetCount))
	for _, key := range sortFacetKeys(planetCount, planetOrder) {
		planets = append(planets, dataset.FacetEntry{Key: key, CN: names.planetCN(key), Count: planetCount[key]})
	}
	missionTypes := make([]dataset.FacetEntry, 0, len(typeCount))
	for _, key := range sortFacetKeys(typeCount, nil) {
		missionTypes = append(missionTypes, dataset.FacetEntry{Key: key, CN: names.missionTypeCN(key), Count: typeCount[key]})
	}
	return dataset.RelicFacets{Planets: planets, MissionTypes: missionTypes}
}

// planetOrder 是星球筛选器的固定顺序（与 TS 的 planetOrder 一致）。
var planetOrder = []string{
	"Mercury", "Venus", "Earth", "Mars", "Phobos", "Deimos", "Ceres", "Jupiter", "Europa",
	"Saturn", "Uranus", "Neptune", "Pluto", "Sedna", "Eris", "Lua", "Kuva Fortress", "Void",
	"Zariman", "Duviri", "Höllvania", "Dark Refractory", "Sanctuary Onslaught", "Invasion",
	"Earth Proxima", "Venus Proxima", "Saturn Proxima", "Uranus Proxima", "Neptune Proxima",
	"Pluto Proxima", "Veil Proxima",
}

// sortFacetKeys 按 order 指定的固定顺序排序（不在表里的记 999），同序时按字典序。
func sortFacetKeys(counts map[string]int, order []string) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		ia, ib := facetOrderOf(order, keys[i]), facetOrderOf(order, keys[j])
		if ia != ib {
			return ia < ib
		}
		return keys[i] < keys[j]
	})
	return keys
}

// facetOrderOf 取某个键在固定顺序表里的下标；不在表里返回 999。
func facetOrderOf(order []string, key string) int {
	for i, value := range order {
		if value == key {
			return i
		}
	}
	return 999
}

// cnCoverageOf 返回去重后的物品名总数与缺中文的物品名清单（按字典序）。
func cnCoverageOf(relics []rawRelic, names *NameIndex) (int, []string) {
	seen := make(map[string]bool)
	missing := make([]string, 0)
	for _, r := range relics {
		for _, d := range r.drops {
			if seen[d.item] {
				continue
			}
			seen[d.item] = true
			if names.itemCN(d.item) == nil {
				missing = append(missing, d.item)
			}
		}
	}
	sort.Strings(missing)
	return len(seen), missing
}

// namesMetaDictStats 取 names.json 的 meta.counts；没有 meta 时返回 nil（JSON null）。
func namesMetaDictStats(names *NameIndex) map[string]int {
	if names == nil || names.Meta == nil {
		return nil
	}
	return names.Meta.Counts.Map()
}

// namesMetaGeneratedAt 取 names.json 的 meta.generatedAt；没有时返回 nil。
func namesMetaGeneratedAt(names *NameIndex) *string {
	if names == nil || names.Meta == nil {
		return nil
	}
	return &names.Meta.GeneratedAt
}

/* ---------------- 名称与排序小工具 ---------------- */

// firstWord 取名字的第一段。
func firstWord(name string) string {
	if i := strings.IndexByte(name, ' '); i >= 0 {
		return name[:i]
	}
	return name
}

// splitName 把遗物名拆成 [编号字母, 编号数字]。
//
// 遗物编号是 "A11" 这种整体字符串，没有数字部分时算 0；这与 TS 的 splitName
// 一致，所以 "A11" 排在 "A8" 之前（字符串比较），和社区习惯一致。
func splitName(name string) (string, int) {
	parts := strings.Split(name, " ")
	letter := ""
	if len(parts) > 1 {
		letter = parts[1]
	}
	num := 0
	if len(parts) > 2 {
		if value, err := strconv.Atoi(parts[2]); err == nil {
			num = value
		}
	}
	return letter, num
}

// tierIndex 取档位顺序下标；未知档位（如 Vanguard）返回 -1，排最前。
func tierIndex(tier string) int {
	for i, value := range tierOrder {
		if value == tier {
			return i
		}
	}
	return -1
}

// lessByRelicName 是遗物名比较：先档位，再编号字母，再编号数字。
func lessByRelicName(a, b string) bool {
	if ta, tb := tierIndex(firstWord(a)), tierIndex(firstWord(b)); ta != tb {
		return ta < tb
	}
	la, na := splitName(a)
	lb, nb := splitName(b)
	if la != lb {
		return la < lb
	}
	return na < nb
}

// sortRelicNames 按遗物名顺序原地排序。
func sortRelicNames(names []string) {
	sort.SliceStable(names, func(i, j int) bool { return lessByRelicName(names[i], names[j]) })
}

// cnRelicName 把英文档位前缀换成中文：`Axi A21` → `后纪 A21`。
//
// 没有中文档位的遗物（如 Vanguard C1）原样返回。
func cnRelicName(name, tier string) string {
	cn, ok := tierCN[tier]
	if !ok {
		return name
	}
	head := firstWord(name)
	if head == tier {
		return strings.Replace(name, head, cn, 1)
	}
	return name
}

// tierCNOf 取档位中文名；未知档位原样返回（对应 TS 的 `TIER_CN[tier] ?? tier`）。
func tierCNOf(tier string) string {
	if cn, ok := tierCN[tier]; ok {
		return cn
	}
	return tier
}

// relicCode 取遗物编号：去掉档位前缀后的剩余部分。
func relicCode(name string) string {
	parts := strings.Split(name, " ")
	if len(parts) <= 1 {
		return ""
	}
	return strings.Join(parts[1:], " ")
}

// locationsOf 取某个遗物的出处列表（中文化 + 排序）。
func locationsOf(name string, locIndex map[string]any, names *NameIndex) []dataset.RelicLocation {
	out := make([]dataset.RelicLocation, 0)
	bucket, _ := locIndex[name].(*locBucket)
	if bucket == nil {
		return out
	}
	for _, loc := range bucket.order {
		out = append(out, dataset.RelicLocation{
			Planet:     loc.planet,
			PlanetCN:   names.planetCN(loc.planet),
			Node:       loc.node,
			NodeCN:     names.nodeCN(loc.node),
			Type:       loc.nodeType,
			TypeCN:     names.missionTypeCN(loc.nodeType),
			Rotation:   loc.rotation,
			Chance:     loc.chance,
			Radiant:    loc.radiant,
			MinLevel:   loc.minLevel,
			MaxLevel:   loc.maxLevel,
			DarkSector: loc.darkSector,
			Archwing:   loc.archwing,
			Synthetic:  loc.synthetic,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Planet != b.Planet {
			return a.Planet < b.Planet
		}
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.Node != b.Node {
			return a.Node < b.Node
		}
		return a.Rotation < b.Rotation
	})
	return out
}

// copyStringMap 复制一份字符串映射，避免调用方与包级常量互相影响。
func copyStringMap(src map[string]string) map[string]string {
	dst := make(map[string]string, len(src))
	for key, value := range src {
		dst[key] = value
	}
	return dst
}
