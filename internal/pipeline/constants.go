package pipeline

import "strings"

/* ---------------- 与 shared/constants.ts 对应的中文名与分类规则 ---------------- */

// tierOrder 是档位排序；未知档位（如 Vanguard）在排序里算 -1，排最前。
var tierOrder = []string{"Lith", "Meso", "Neo", "Axi", "Requiem"}

// tierCN 是档位中文名，顺序：古纪 → 前纪 → 中纪 → 后纪 → 安魂。
var tierCN = map[string]string{
	"Lith":    "古纪",
	"Meso":    "前纪",
	"Neo":     "中纪",
	"Axi":     "后纪",
	"Requiem": "安魂",
}

// rarityCN 是稀有度中文名。
var rarityCN = map[string]string{
	"Common":   "常见",
	"Uncommon": "罕见",
	"Rare":     "稀有",
}

// partCN 是部件英文 → 中文；未收录的原样显示（不留 null）。
var partCN = map[string]string{
	"Blueprint":            "蓝图",
	"Stock":                "枪托",
	"Barrel":               "枪管",
	"Receiver":             "枪机",
	"Blade":                "刀刃",
	"Handle":               "握柄",
	"Grip":                 "握把",
	"Lower Limb":           "下弓臂",
	"Upper Limb":           "上弓臂",
	"String":               "弓弦",
	"Chassis Blueprint":    "机体蓝图",
	"Neuroptics Blueprint": "头部神经光元蓝图",
	"Systems Blueprint":    "系统蓝图",
	"Head":                 "头部",
	"Carapace":             "甲壳",
	"Systems":              "系统",
	"Harness Blueprint":    "背带蓝图",
	"Wings Blueprint":      "机翼蓝图",
	"Link":                 "连接件",
	"Pouch":                "弹袋",
	"Stars":                "星镖",
	"Blades":               "刃爪",
	"Gauntlet":             "护手",
	"Hilt":                 "刀柄",
}

// partCNOf 取部件中文名：未收录的部件原样返回（TS 的 `PART_CN[x] ?? x`）。
func partCNOf(part string) string {
	if cn, ok := partCN[part]; ok {
		return cn
	}
	return part
}

// rarityCNOf 取稀有度中文名：未收录的原样返回。
func rarityCNOf(rarity string) string {
	if cn, ok := rarityCN[rarity]; ok {
		return cn
	}
	return rarity
}

// 安魂遗物（Requiem Eterna）里的安魂符号。
var requiemMods = newSet("Fass", "Jahu", "Khra", "Lohk", "Netra", "Ris", "Vome", "Xata")

// extraKinds 是特殊物品的分类覆盖。
var extraKinds = map[string]string{
	"Kuva":                  "资源",
	"Riven Sliver":          "资源",
	"Ayatan Amber Star":     "资源",
	"Exilus Weapon Adapter": "适配器",
}

// warframes 是已知战甲（用于把 XXX Prime 归到「战甲」）。
var warframes = newSet(
	"Ash", "Atlas", "Banshee", "Baruuk", "Caliban", "Chroma", "Citrine", "Ember",
	"Equinox", "Excalibur", "Frost", "Gara", "Garuda", "Gauss", "Grendel", "Gyre",
	"Harrow", "Hildryn", "Hydroid", "Inaros", "Ivara", "Khora", "Kullervo",
	"Lavos", "Limbo", "Loki", "Mag", "Mesa", "Mirage", "Nekros", "Nezha", "Nidus",
	"Nova", "Nyx", "Oberon", "Octavia", "Protea", "Revenant", "Rhino", "Saryn",
	"Sevagoth", "Styanax", "Titania", "Trinity", "Valkyr", "Vauban", "Volt",
	"Voruna", "Wisp", "Wukong", "Xaku", "Yareli", "Zephyr", "Dante", "Jade",
	"Koumei", "Qorvex", "Temple", "Uriel", "Oraxia",
)

// archwings 是 Archwing 部件组。
var archwings = newSet("Odonata", "Elytron", "Itzal", "Amesha")

// companions 是守护（Sentinel）与宠物。
var companions = newSet(
	"Carrier", "Dethcube", "Helios", "Shade", "Wyrm", "Djinn", "Diriga", "Taxon",
	"Nautilus", "Kavasa", "Vulklok",
)

// melee 是已知近战武器。
var melee = newSet(
	"Ankyros", "Bo", "Corufell", "Dakra", "Fang", "Galatine", "Glaive", "Gram",
	"Hikou", "Kestrel", "Kogake", "Kronen", "Masseter", "Nami Skyla", "Nikana",
	"Orthos", "Reaper", "Sarofang", "Scindo", "Spira", "Tekko", "Venato", "Venka",
	"Dual Kamas", "Dual Keres", "Dual Zoren", "Destreza", "Fragor", "Furax",
	"Guandao", "Gunsen", "Karyst", "Ninkondi", "Okina", "Pangolin", "Quassus",
	"Redeemer", "Silva & Aegis", "Tatsu", "Tipedo", "Volnus", "Cobra & Crane",
	"Skana", "War", "Hate", "Broken", "Vitrica",
)

// secondary 是已知副武器（手枪类）。
var secondary = newSet(
	"Afuris", "Akbolto", "Akbronco", "Akjagara", "Aklex", "Akmagnus", "Aksomati",
	"Akstiletto", "Akvasto", "Ballistica", "Bronco", "Euphona", "Hystrix",
	"Knell", "Lex", "Magnus", "Pandero", "Pyrana", "Sicarus", "Vasto", "Velox",
	"Zakti", "Zylok", "Viper", "Furis", "Lato", "Detron", "Twin Grakatas",
	"Marelok", "Bolto", "Afentis", "Steflos",
)

// classify 推断物品分类，逐条对应 v1 的 classify()（TS 实现已随 2.0.0 删除）。
func classify(item string) string {
	if item == "Forma" {
		return "Forma"
	}
	if _, ok := requiemMods[item]; ok {
		return "安魂MOD"
	}
	if kind, ok := extraKinds[item]; ok {
		return kind
	}

	base := strings.TrimSuffix(item, " Prime")
	switch {
	case warframes[base]:
		return "战甲"
	case archwings[base]:
		return "Archwing"
	case companions[base]:
		return "守护/宠物"
	case melee[base]:
		return "近战"
	case secondary[base]:
		return "副武器"
	}
	// Ak/Twin 开头的复合武器默认副武器（除非已在上面命中近战）。
	if strings.HasPrefix(base, "Ak") || strings.HasPrefix(base, "Twin ") {
		return "副武器"
	}
	return "主武器"
}

// newSet 把若干字符串变成集合。
func newSet(items ...string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, item := range items {
		set[item] = true
	}
	return set
}
