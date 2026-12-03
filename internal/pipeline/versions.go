package pipeline

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"warframe-relicdb/internal/dataset"
)

/* ---------------- 版本索引（data/versions.json） ---------------- */

// 六个版本模块的页面标题，同时也是 RawModules 的键（R17 裁定：键就是页面标题）。
//
// 为什么不用 FetchModule 那套短名：`Module:<name>/data` 的拼法表达不了
// `Module:Weapons/data/primary`（拼出来是 `Module:Weapons/data/primary/data`，
// 实测 404），所以版本管线从头到尾拿完整页面标题当身份，不再做名字拼接。
const (
	ModWarframes   = "Module:Warframes/data"
	ModPrimaries   = "Module:Weapons/data/primary"
	ModSecondaries = "Module:Weapons/data/secondary"
	ModMelee       = "Module:Weapons/data/melee"
	ModArchwing    = "Module:Weapons/data/archwing"
	ModCompanions  = "Module:Companions/data"
)

// versionModule 是一个版本数据源：页面标题、缓存文件名、以及该模块条目在
// versions.json 里记的 kind。
type versionModule struct {
	page string
	file string
	kind string
}

// versionModules 的顺序即管线处理顺序，也是 meta.sources 的顺序 —— 与
// scripts/build-versions.ts 的 MODULES 数组逐项对齐，不要重排。
var versionModules = []versionModule{
	{page: ModWarframes, file: "Warframes.lua", kind: "战甲"},
	{page: ModPrimaries, file: "Weapons-data-primary.lua", kind: "主武器"},
	{page: ModSecondaries, file: "Weapons-data-secondary.lua", kind: "副武器"},
	{page: ModMelee, file: "Weapons-data-melee.lua", kind: "近战"},
	{page: ModArchwing, file: "Weapons-data-archwing.lua", kind: "Archwing"},
	{page: ModCompanions, file: "Companions.lua", kind: "守护/同伴"},
}

// versionEntry 是 collect 阶段的一个原始命中：版本号还没归一化，kind 是模块分类。
type versionEntry struct {
	version string
	kind    string
}

// LoadVersionModules 读六个版本模块快照，键是页面标题（见 ModWarframes 等常量）。
//
// 空快照的处理与 LoadRaw 一致：读不到、解析失败、或解析出空表都要报中文错误并
// 点名文件路径 —— 空表意味着模块格式变了（例如数据被搬进函数体），放过去只会
// 得到一份悄悄变空的版本索引。
func LoadVersionModules(rawDir string) (RawModules, error) {
	out := make(RawModules, len(versionModules))
	for _, mod := range versionModules {
		path := filepath.Join(rawDir, mod.file)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取 %s 版本模块失败（%s）：%w", mod.page, path, err)
		}
		src := string(data)
		parsed, err := ParseModule(src)
		if err != nil {
			return nil, fmt.Errorf("解析 %s 版本模块失败（%s）：%w", mod.page, path, err)
		}
		if len(parsed) == 0 {
			return nil, fmt.Errorf("%s 版本模块解析为空表（%s），模块格式可能变了", mod.page, path)
		}
		out[mod.page] = src
	}
	return out, nil
}

// BuildVersions 是版本索引管线的纯函数入口：六个版本模块原文 + 遗物库的物品名 →
// data/versions.json 的完整内容。它不读文件、不写文件、不联网，落盘交给 API.Sync。
//
// itemNames 是遗物库的全部物品名（data/relics.json 的 items[].item，共 176 个），
// 顺序决定 meta.unmatched 的顺序（R17）。
func BuildVersions(raw RawModules, itemNames []string) (*dataset.Versions, error) {
	if len(itemNames) == 0 {
		return nil, fmt.Errorf("物品名为空：版本索引要靠遗物库的物品清单（176 个）算 matched/unmatched，拿不到清单不能继续")
	}

	found := make(map[string]versionEntry, 1024)
	for _, mod := range versionModules {
		src, ok := raw[mod.page]
		if !ok || strings.TrimSpace(src) == "" {
			return nil, fmt.Errorf("缺少 %s 版本模块原文", mod.page)
		}
		table, err := ParseModule(src)
		if err != nil {
			return nil, fmt.Errorf("解析 %s 版本模块失败：%w", mod.page, err)
		}
		if len(table) == 0 {
			return nil, fmt.Errorf("%s 版本模块解析为空表，模块格式可能变了", mod.page)
		}
		collectVersionEntries(table, mod.kind, found, 0)
	}

	// 只保留遗物库里出现的物品；同名条目按 normKey 对齐（Silva & Aegis 之类）。
	items := make(map[string]dataset.ItemVersionEntry, len(itemNames))
	unmatched := make([]string, 0)
	for _, name := range itemNames {
		hit, ok := found[normKey(name)]
		if !ok {
			unmatched = append(unmatched, name)
			continue
		}
		items[name] = dataset.ItemVersionEntry{Version: normVersion(hit.version), Kind: hit.kind}
	}

	// byVersion 按 compareVersionDesc 降序，不是按 count、也不是字典序。
	counts := make(map[string]int, len(items))
	for _, entry := range items {
		counts[entry.Version]++
	}
	versions := make([]string, 0, len(counts))
	for version := range counts {
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool {
		return compareVersionDesc(versions[i], versions[j]) < 0
	})
	byVersion := make([]dataset.VersionCount, 0, len(versions))
	for _, version := range versions {
		byVersion = append(byVersion, dataset.VersionCount{Version: version, Count: counts[version]})
	}

	sources := make([]string, 0, len(versionModules))
	for _, mod := range versionModules {
		sources = append(sources, mod.page+" 的 Introduced 字段（WARFRAME Wiki）")
	}

	return &dataset.Versions{
		Meta: dataset.VersionsMeta{
			Sources: sources,
			// 与 TS 的 new Date().toISOString() 同格式：毫秒精度的 UTC。
			GeneratedAt: time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
			Total:       len(itemNames),
			Matched:     len(items),
			Unmatched:   unmatched,
			ByVersion:   byVersion,
		},
		Items: items,
	}, nil
}

/* ---------------- 条目收集 ---------------- */

// collectVersionEntries 递归收集带 Introduced 的条目，逐段对齐
// scripts/build-versions.ts 的 collect()：有 Introduced 就当条目（名字优先用显式
// 键名，因为 Prime 战甲的 Link 往往指向非 Prime 页面），否则继续往下，深度上限 4
// 层下探（也就是第 5 层上的条目还能被看到）。
//
// 严格照抄 TS 的两个细节：collect 只遍历 map，数组和标量既不是候选条目、也不再
// 下探；同名条目（归一化后）保留先出现的。与 TS 唯一的实现差异是遍历顺序：TS 用
// 对象插入顺序，Go 的 ParseModule 只给出 map，这里固定按键字典序遍历。仓库里的六
// 个快照实测没有任何两个名字归一化后相同（见 TestCollectVersionEntryCounts），
// 所以顺序不影响结果；固定顺序只是为了万一同名冲突真的出现时行为可复现。
func collectVersionEntries(tbl any, kind string, out map[string]versionEntry, depth int) {
	table, ok := tbl.(map[string]any)
	if !ok {
		return
	}
	keys := make([]string, 0, len(table))
	for key := range table {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fields, isFields := table[key].(map[string]any)
		if !isFields {
			continue
		}
		if introduced, ok := fields["Introduced"].(string); ok && introduced != "" {
			name := key
			if name == "" {
				name = versionStringField(fields, "Link")
			}
			if name == "" {
				name = versionStringField(fields, "Name")
			}
			norm := normKey(name)
			// 同名条目（比如武器与守护共用名字）保留先出现的。
			if _, exists := out[norm]; !exists {
				out[norm] = versionEntry{version: introduced, kind: kind}
			}
			continue
		}
		if depth < 4 {
			collectVersionEntries(fields, kind, out, depth+1)
		}
	}
}

// versionStringField 取表里的字符串字段，非字符串当空串（等价于 TS 的 luaStr）。
func versionStringField(fields map[string]any, name string) string {
	value, _ := fields[name].(string)
	return value
}

/* ---------------- 版本号归一化与排序 ---------------- */

// normVersion 归一化版本号：去掉末尾的 `.0` 段，让 `44.0`/`44`、`25.3.0`/`25.3`、
// `9.0`/`9` 这类同一版本的两种写法落到同一个 tab。
func normVersion(v string) string {
	raw := strings.TrimSpace(v)
	if raw == "" || raw[0] < '0' || raw[0] > '9' {
		return raw
	}
	segs := strings.Split(raw, ".")
	for len(segs) > 1 && segs[len(segs)-1] == "0" {
		segs = segs[:len(segs)-1]
	}
	return strings.Join(segs, ".")
}

// versionRankKey 是版本号的排序键：前三位是数字版本（取不到的数字段算 0，整串没有
// 数字前缀时三位都是 -1），最后一位保留原串做同数字版本的次级比较。
type versionRankKey struct {
	major int
	minor int
	patch int
	raw   string
}

// versionRankRe 与 TS 的 /^(\d+)(?:\.(\d+))?(?:\.(\d+))?/ 等价：只认开头连续的数字段，
// 最多三段，后面的尾巴忽略。
var versionRankRe = regexp.MustCompile(`^(\d+)(?:\.(\d+))?(?:\.(\d+))?`)

// versionRank 把版本号拆成排序键（移植自 build-versions.ts 的同名函数）。
func versionRank(v string) versionRankKey {
	m := versionRankRe.FindStringSubmatch(v)
	if m == nil {
		return versionRankKey{-1, -1, -1, v}
	}
	return versionRankKey{rankNumber(m[1]), rankNumber(m[2]), rankNumber(m[3]), v}
}

// rankNumber 把数字串转成整数；空串算 0（TS 里是 `m[2] ?? 0`）。
func rankNumber(s string) int {
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

// compareVersionDesc 是 byVersion 的降序比较器：数字版本大的在前，文字版本（如
// `Specters of the Rail`）整组排在所有数字版本之后；数字部分相同再比原始串降序。
// 返回值与 TS 一致：负数表示 a 排在 b 前。
func compareVersionDesc(a, b string) int {
	ra := versionRank(a)
	rb := versionRank(b)
	if ra.major != rb.major {
		return rb.major - ra.major
	}
	if ra.minor != rb.minor {
		return rb.minor - ra.minor
	}
	if ra.patch != rb.patch {
		return rb.patch - ra.patch
	}
	switch {
	case ra.raw < rb.raw:
		return 1
	case ra.raw > rb.raw:
		return -1
	default:
		return 0
	}
}
