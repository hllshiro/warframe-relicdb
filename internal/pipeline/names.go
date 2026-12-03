package pipeline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"warframe-relicdb/internal/dataset"
)

/* ---------------- 中文名索引（data/names.json） ---------------- */

// NameIndex 是中文名索引：归一化英文键 → 中文名。
//
// 语义对应 v1 `scripts/sync-relics.ts` 里的 NM（该文件已随 2.0.0 删除）。键在载入时就已归一化（见 normKey），
// 查不到就返回 nil —— 绝不回退英文、绝不推导，这是项目铁律里「没有中文就留
// null」的落地。
type NameIndex struct {
	Items   map[string]string
	Planets map[string]string
	Types   map[string]string
	Nodes   map[string]string
	Meta    *dataset.NamesMeta
}

// normKey 归一化查表键：大小写、& 两侧空格、连续空格。
//
// DictCY 里写的是 "Silva& Aegis Prime"，英文数据里是 "Silva & Aegis Prime"，
// 所以查表前必须先把这些差异抹平。注意这只用于查表：names.json 的 items 仍
// 存原始英文名（1092 个），归一化会把两个 Silva 写法并成一个键（1091 个）。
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
	var file dataset.Names
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("解析中文名词库失败：%w", err)
	}
	// dataset.Names.Meta 是值类型（R19：完整建模契约），但 T8 的
	// NameIndex.Meta 用 nil 表示「文件没有 meta」——relics.json 的
	// meta.nameSource.dictStats 靠这个区分 null 与 {}。所以再探一次键是否存在。
	var probe struct {
		Meta json.RawMessage `json:"meta"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("解析中文名词库失败：%w", err)
	}
	var meta *dataset.NamesMeta
	if len(probe.Meta) > 0 && !bytes.Equal(probe.Meta, []byte("null")) {
		meta = &file.Meta
	}
	return &NameIndex{
		Items:   normalizeMap(file.Items),
		Planets: normalizeMap(file.Planets),
		Types:   normalizeMap(file.MissionTypes),
		Nodes:   normalizeMap(file.Nodes),
		Meta:    meta,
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
//
// 返回值统一补过中英之间的空格（spacedCN），且该函数是幂等的：names.json
// 里已经是「迅发电浆炮 Prime」时再补一次也不会变成两个空格。
func (n *NameIndex) itemCN(en string) *string {
	if n == nil {
		return nil
	}
	cn := lookupCN(n.Items, en)
	if cn == nil {
		return nil
	}
	spaced := spacedCN(*cn)
	return &spaced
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

/* ---------------- 中文名产物（data/names.json 的构建） ---------------- */

// fixture 的路径都相对仓库根（R18：BuildNames 的 fsys 根是仓库根）。
const (
	namesDictCYPath    = "archive/dictcy.json"
	namesUserDictPath  = "data/fixtures/userdict.json"
	namesRedirectsPath = "data/fixtures/redirects.json"
)

// namesPolicy 是写进 meta.policy 的中文名策略，与 TS 逐字一致。
//
// 这不是注释而是产物的一部分：前端会展示它，黄金测试会逐字比对。
var namesPolicy = []string{
	"物品中文名优先取灰机社区词库 Data:UserDict.json（经 模块:Translate 逐名求值）",
	"词库没有中文时，次选 Data:DictCY.tabx 的「国际服名称」列；国服名称一律不用",
	"来源返回英文原名 → 视为无中文，界面只显示英文",
	"查不到中文 → 留空，界面只显示英文；不做任何后缀推导或补全",
	"节点名无可靠中文源，全部保持英文",
}

// namesDictRow 是 archive/dictcy.json 的一行。
//
// Cn 是国服名称，按铁律一律不用（不读、不输出）；字段仍写在类型里，是为了让
// 「快照里有这一列但我们故意不碰」这件事在代码上可见，而不是被 json 静默忽略。
type namesDictRow struct {
	En   string `json:"en"`
	Intl string `json:"intl"`
	Cn   string `json:"cn"`
}

// namesDictFixture 是 archive/dictcy.json 的磁盘形状。
type namesDictFixture struct {
	Source    string         `json:"source"`
	FetchedAt string         `json:"fetchedAt"`
	Rows      []namesDictRow `json:"rows"`
}

// namesRedirectsFixture 是 data/fixtures/redirects.json 的磁盘形状。
type namesRedirectsFixture struct {
	Source       string            `json:"source"`
	FetchedAt    string            `json:"fetchedAt"`
	Planets      map[string]string `json:"planets"`
	MissionTypes map[string]string `json:"missionTypes"`
	NotFound     []string          `json:"notFound"`
}

// namesUserPair 是词库里的一条「英文名 → 中文名」，保留文件里的出现顺序。
type namesUserPair struct {
	en string
	cn string
}

// namesUserDictFixture 是 data/fixtures/userdict.json 的磁盘形状。
//
// 用自定义反序列化而不是 map[string]string：产物里的 fromUserDict 必须按词库
// 的出现顺序排列，map 会丢顺序。
type namesUserDictFixture struct {
	Source    string
	FetchedAt string
	Items     []namesUserPair
}

// UnmarshalJSON 按文件顺序解析 items 对象。
func (u *namesUserDictFixture) UnmarshalJSON(data []byte) error {
	var env struct {
		Source    string          `json:"source"`
		FetchedAt string          `json:"fetchedAt"`
		Items     json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return err
	}
	u.Source = env.Source
	u.FetchedAt = env.FetchedAt
	u.Items = nil
	if len(env.Items) == 0 || bytes.Equal(env.Items, []byte("null")) {
		return nil
	}

	dec := json.NewDecoder(bytes.NewReader(env.Items))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("items 不是对象")
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		en, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("items 的键不是字符串")
		}
		var raw any
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		u.Items = append(u.Items, namesUserPair{en: en, cn: jsString(raw)})
	}
	_, err = dec.Token() // 收尾的 '}'
	return err
}

// jsString 模拟 JS 的 String(x ?? ”)。
//
// 词库的值按契约都是字符串；这里保留数字、布尔的原样字面量，null 视为空串，
// 其余（对象、数组）在本项目的数据里不会出现。
func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

// HasCJK 判断字符串里有没有汉字（`unicode.Han`）。
//
// 导出给 internal/app 复用：设置页导入中文名快照时的校验要跟这里同一套口径，
// 否则「pipeline 认为可用的名字」和「导入时接受的名字」会不一致。
//
// 注意口径差异：`unicode.Han` 比 `usableCN` 用的 TS 正则 `/[\u3400-\u9FFF]/` 略宽
// （还包括兼容汉字 U+F900–U+FAFF 与扩展 B 等平面）。这里有意取宽口径 —— 导入校验
// 只拦「一个汉字都没有」的脏数据，宽一点不会误收，窄了会误拒。`usableCN` 的收录
// 行为仍走 `hasCJKRange`，与 TS 逐字对齐，不受影响。
func HasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// hasCJKRange 是 v1 `usableCN` 用的 /[\u3400-\u9FFF]/，不与 HasCJK 扩宽口径混用：
// 中文名收录决定 data/names.json 与 data/relics.json 的字节，必须与 TS 保持一致。
func hasCJKRange(s string) bool {
	for _, r := range s {
		if r >= 0x3400 && r <= 0x9fff {
			return true
		}
	}
	return false
}

// spacedCN 在汉字与拉丁字母/数字之间补一个空格，已有的空格不重复补。
//
// 游戏里物品名是「迅发电浆炮 Prime」这种中英混排，而灰机词库给的是紧贴的
// 「迅发电浆炮Prime」。界面、复制出来的文本（data-copy）、CSV 导出都要带这个
// 空格，所以统一在数据生成时补好 —— 前端不必各自再做一遍，也就不会漏。
//
// 幂等：对已经是「迅发电浆炮 Prime」的输入再调用一次，结果不变。
func spacedCN(s string) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) < 2 {
		return string(runes)
	}
	out := make([]rune, 0, len(runes)+4)
	for i, r := range runes {
		if i > 0 {
			prev := out[len(out)-1]
			if needsSpaceBetween(prev, r) {
				out = append(out, ' ')
			}
		}
		out = append(out, r)
	}
	return string(out)
}

// needsSpaceBetween 判断相邻两字符之间要不要补空格。
//
// 只在「汉字 ↔ 拉丁字母/数字」的边界补；已有空格（或标点、符号）不补，
// 所以「MK1-斯特朗」「眼镜蛇&鹤 Prime」这类不会被改动。
func needsSpaceBetween(prev, cur rune) bool {
	if prev == ' ' || cur == ' ' {
		return false
	}
	prevHan, curHan := unicode.Is(unicode.Han, prev), unicode.Is(unicode.Han, cur)
	if prevHan == curHan {
		return false
	}
	other := prev
	if prevHan {
		other = cur
	}
	return isLatinOrDigit(other)
}

// isLatinOrDigit 判断是不是 ASCII 拉丁字母或数字。
func isLatinOrDigit(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// usableCN 判断一个中文名是否可用：清洗 &amp; 后非空、不等于英文名、含汉字。
//
// 与 TS 的 usableCN 逐句对应，是「没有中文就留空」铁律的第一道闸。
func usableCN(cn, en string) bool {
	c := strings.TrimSpace(strings.ReplaceAll(jsString(cn), "&amp;", "&"))
	if c == "" {
		return false
	}
	if normKey(c) == normKey(en) {
		return false
	}
	return hasCJKRange(c)
}

// loadNamesFixtures 读取三个快照。
//
// userdict 是可选输入：TS 的行为是文件缺失/读坏时只打一条警告，继续用 DictCY
// 生成（中文覆盖率会低一些）。DictCY 与 redirects 是必需输入，读不到就报错。
func loadNamesFixtures(fsys fs.FS) (*namesDictFixture, *namesRedirectsFixture, *namesUserDictFixture, error) {
	dict, err := loadNamesDictCY(fsys)
	if err != nil {
		return nil, nil, nil, err
	}
	redirects, err := loadNamesRedirects(fsys)
	if err != nil {
		return nil, nil, nil, err
	}
	userDict, err := loadNamesUserDict(fsys)
	if err != nil {
		log.Printf("pipeline: 没有可用的词库快照 %s（%v），只用 DictCY 生成，中文覆盖率会低一些", namesUserDictPath, err)
		userDict = nil
	}
	return dict, redirects, userDict, nil
}

// loadNamesDictCY 读取官方对照表快照。
func loadNamesDictCY(fsys fs.FS) (*namesDictFixture, error) {
	data, err := fs.ReadFile(fsys, namesDictCYPath)
	if err != nil {
		return nil, fmt.Errorf("读取 DictCY 快照 %s 失败：%w", namesDictCYPath, err)
	}
	var dict namesDictFixture
	if err := json.Unmarshal(data, &dict); err != nil {
		return nil, fmt.Errorf("解析 DictCY 快照 %s 失败：%w", namesDictCYPath, err)
	}
	return &dict, nil
}

// loadNamesRedirects 读取星球、任务类型的重定向快照。
func loadNamesRedirects(fsys fs.FS) (*namesRedirectsFixture, error) {
	data, err := fs.ReadFile(fsys, namesRedirectsPath)
	if err != nil {
		return nil, fmt.Errorf("读取重定向快照 %s 失败：%w", namesRedirectsPath, err)
	}
	var redirects namesRedirectsFixture
	if err := json.Unmarshal(data, &redirects); err != nil {
		return nil, fmt.Errorf("解析重定向快照 %s 失败：%w", namesRedirectsPath, err)
	}
	return &redirects, nil
}

// loadNamesUserDict 读取社区词库快照；文件缺失时返回 fs.ErrNotExist。
func loadNamesUserDict(fsys fs.FS) (*namesUserDictFixture, error) {
	data, err := fs.ReadFile(fsys, namesUserDictPath)
	if err != nil {
		return nil, err
	}
	var fixture namesUserDictFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		return nil, fmt.Errorf("解析词库快照 %s 失败：%w", namesUserDictPath, err)
	}
	return &fixture, nil
}

// BuildNames 构建 data/names.json（语义对应 v1 `build-names.ts` 的 buildNames，TS 版已删除）。
//
// fsys 的根是仓库根：它同时读 archive/dictcy.json 与 data/fixtures/ 下的两个
// 快照（R18）。不联网、不写盘；写盘由 Task 11 的离线流程负责。
func BuildNames(fsys fs.FS) (*dataset.Names, error) {
	dict, redirects, userDict, err := loadNamesFixtures(fsys)
	if err != nil {
		return nil, err
	}
	if len(dict.Rows) == 0 {
		// TS 这里会安静地产出一份空词库；Go 侧选择报错，避免把「快照没抓到」
		// 写成「中文名全没了」。
		return nil, fmt.Errorf("DictCY 快照 %s 没有 rows，格式可能变了", namesDictCYPath)
	}

	built, skipped := buildNamesPayload(dict, redirects, userDict)
	if len(built.Items) == 0 {
		return nil, fmt.Errorf("没有收录到任何中文名（DictCY %s 共 %d 行），fixture 格式可能变了", namesDictCYPath, len(dict.Rows))
	}
	if len(skipped) > 0 {
		log.Printf("pipeline: 中文名管线跳过 %d 个条目（DictCY 国际服列为「暂无」/空）：%s", len(skipped), strings.Join(skipped, "、"))
	}
	return built, nil
}

// buildNamesPayload 是纯函数核心，逐句对应 TS 的 buildNamesPayload。
//
// 返回的第二值是「被跳过的条目」（intl 为空/暂无/保留 的英文名），供测试和
// 日志说明 itemsSkipped 到底是哪几条。
func buildNamesPayload(dict *namesDictFixture, redirects *namesRedirectsFixture, userDict *namesUserDictFixture) (*dataset.Names, []string) {
	items := make(map[string]string)
	fromUserDict := make([]string, 0)
	var skipped []string
	cnCount := 0
	fromDictCY := 0
	sameAsEnglish := 0

	// 第一优先级：社区词库，按文件顺序遍历，先到先得。
	if userDict != nil {
		for _, pair := range userDict.Items {
			en := strings.TrimSpace(pair.en)
			if en == "" {
				continue
			}
			if !usableCN(pair.cn, en) {
				continue
			}
			if _, ok := items[en]; ok {
				continue
			}
			items[en] = spacedCN(strings.ReplaceAll(pair.cn, "&amp;", "&"))
			fromUserDict = append(fromUserDict, en)
			cnCount++
		}
	}

	// 第二优先级：DictCY 的「国际服名称」列。国服列 cn 一律不用。
	for _, row := range dict.Rows {
		en := strings.TrimSpace(row.En)
		intl := strings.TrimSpace(row.Intl)
		if en == "" {
			continue
		}
		if _, ok := items[en]; ok {
			continue // 词库已给出
		}
		if intl == "" || intl == "暂无" || intl == "保留" {
			skipped = append(skipped, en)
			continue
		}
		if normKey(intl) == normKey(en) {
			sameAsEnglish++
			continue
		}
		items[en] = spacedCN(intl)
		cnCount++
		fromDictCY++
	}

	planets := make(map[string]string)
	for en, cn := range redirects.Planets {
		if cn == "" || normKey(cn) == normKey(en) {
			continue
		}
		planets[en] = cn
	}
	missionTypes := make(map[string]string)
	for en, cn := range redirects.MissionTypes {
		if cn == "" || normKey(cn) == normKey(en) {
			continue
		}
		missionTypes[en] = cn
	}

	udEntries := 0
	if userDict != nil {
		udEntries = len(userDict.Items)
	}

	meta := dataset.NamesMeta{
		GeneratedAt: time.Now().UTC().Format("2006-01-02"),
		Policy:      append([]string(nil), namesPolicy...),
		Sources: dataset.NamesSources{
			Items: dataset.NameSourceItems{
				Page:      "模块:Translate → Data:UserDict.json（社区词库，优先）",
				FetchedAt: "",
				Entries:   udEntries,
			},
			DictCY: dataset.NameSourceDictCY{
				Page:      "Data:DictCY.tabx（官方对照表，次选）",
				URL:       dict.Source,
				FetchedAt: dict.FetchedAt,
				Rows:      len(dict.Rows),
			},
			PlanetsAndMissionTypes: dataset.NameSourceRedirects{
				API:       redirects.Source,
				FetchedAt: redirects.FetchedAt,
			},
		},
		Counts: dataset.NamesCounts{
			UserDictEntries:    udEntries,
			DictRows:           len(dict.Rows),
			ItemsWithCN:        cnCount,
			ItemsFromUserDict:  len(fromUserDict),
			ItemsFromDictCY:    fromDictCY,
			ItemsSameAsEnglish: sameAsEnglish,
			ItemsSkipped:       len(skipped),
			Planets:            len(planets),
			MissionTypes:       len(missionTypes),
			Nodes:              0,
		},
	}
	if userDict != nil {
		meta.Sources.Items.URL = userDict.Source
		meta.Sources.Items.FetchedAt = userDict.FetchedAt
	}

	return &dataset.Names{
		Meta:         meta,
		Items:        items,
		FromUserDict: fromUserDict,
		Planets:      planets,
		MissionTypes: missionTypes,
		Nodes:        make(map[string]string),
	}, skipped
}
