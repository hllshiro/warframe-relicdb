// Package dataset 加载遗物数据库与版本索引，并决定用哪一份数据。
//
// 数据来源有两个：编译进程序的内嵌副本（embedded），以及用户数据目录里的
// 覆盖文件（user）。relics.json 与 versions.json 用同一套规则：「用户文件存在、
// 能解析、且时间戳不早于内嵌数据」才用用户文件；其余情况一律回退到内嵌数据。
// 用户文件损坏绝不让启动失败，只记一条中文日志。
//
// 类型逐字段镜像 shared/types.ts 的数据契约，json tag 与 TS 字段名一致；
// 前端契约变化时两边必须同步改。
package dataset

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// 文件名。NewStore 的 embedded 根是 data/ 目录，所以不带 data/ 前缀。
	relicsFile   = "relics.json"
	versionsFile = "versions.json"
	// 用户数据目录下的固定子目录：<userDataDir>/data/relics.json。
	userDataSubdir = "data"
)

// 用户数据的来源标记。
const (
	sourceEmbedded = "embedded"
	sourceUser     = "user"
)

/* ---------------- 与 shared/types.ts 对应的数据类型 ---------------- */

// RelicDrop 是遗物条目里的一条掉落。
type RelicDrop struct {
	Item     string  `json:"item"`
	ItemCN   *string `json:"itemCN"`
	Part     string  `json:"part"`
	PartCN   string  `json:"partCN"`
	Full     string  `json:"full"`
	FullCN   *string `json:"fullCN"`
	Rarity   string  `json:"rarity"`
	RarityCN string  `json:"rarityCN"`
}

// RelicDropBrief 是稀有度分组里的精简掉落项（遗物表的三列用）。
type RelicDropBrief struct {
	Item   string  `json:"item"`
	ItemCN *string `json:"itemCN"`
	Full   string  `json:"full"`
	FullCN *string `json:"fullCN"`
}

// RelicLocation 是遗物的一个出处。
type RelicLocation struct {
	Planet     string   `json:"planet"`
	PlanetCN   *string  `json:"planetCN"`
	Node       string   `json:"node"`
	NodeCN     *string  `json:"nodeCN"`
	Type       string   `json:"type"`
	TypeCN     *string  `json:"typeCN"`
	Rotation   string   `json:"rotation"`
	Chance     *float64 `json:"chance"`
	Radiant    bool     `json:"radiant"`
	MinLevel   *int     `json:"minLevel"`
	MaxLevel   *int     `json:"maxLevel"`
	DarkSector bool     `json:"darkSector"`
	Archwing   bool     `json:"archwing"`
	Synthetic  bool     `json:"synthetic"`
}

// Relic 是一个遗物。
type Relic struct {
	Name       string           `json:"name"`
	NameCN     string           `json:"nameCN"`
	Tier       string           `json:"tier"`
	TierCN     string           `json:"tierCN"`
	Code       string           `json:"code"`
	Vaulted    bool             `json:"vaulted"`
	VaultedIn  string           `json:"vaultedIn"`
	Introduced string           `json:"introduced"`
	IsBaro     bool             `json:"isBaro"`
	Status     string           `json:"status"`
	Drops      []RelicDrop      `json:"drops"`
	Common     []RelicDropBrief `json:"common"`
	Uncommon   []RelicDropBrief `json:"uncommon"`
	Rare       []RelicDropBrief `json:"rare"`
	Locations  []RelicLocation  `json:"locations"`
}

// ItemPart 是某个物品的某个部件（部件/物品表的一行）。
type ItemPart struct {
	Part          string   `json:"part"`
	PartCN        string   `json:"partCN"`
	Full          string   `json:"full"`
	FullCN        *string  `json:"fullCN"`
	ItemCN        *string  `json:"itemCN"`
	Sources       []string `json:"sources"`
	AvailableFrom []string `json:"availableFrom"`
	Rarity        string   `json:"rarity"`
}

// PrimeItem 是一件 Prime 物品。
type PrimeItem struct {
	Item       string     `json:"item"`
	ItemCN     *string    `json:"itemCN"`
	Category   string     `json:"category"`
	Parts      []ItemPart `json:"parts"`
	PartCount  int        `json:"partCount"`
	Obtainable bool       `json:"obtainable"`
	Partially  bool       `json:"partially"`
	Status     string     `json:"status"`
}

// FacetEntry 是筛选器用的一个维度值。
type FacetEntry struct {
	Key   string  `json:"key"`
	CN    *string `json:"cn"`
	Count int     `json:"count"`
}

// NameSourceInfo 是 TS 里 RelicMeta.nameSource 的嵌套结构。
type NameSourceInfo struct {
	Items                  string         `json:"items"`
	PlanetsAndMissionTypes string         `json:"planetsAndMissionTypes"`
	Rule                   string         `json:"rule"`
	DictStats              map[string]int `json:"dictStats"`
	GeneratedAt            *string        `json:"generatedAt"`
}

// CNCoverage 是 TS 里 RelicMeta.cnCoverage 的嵌套结构。
type CNCoverage struct {
	Total      int      `json:"total"`
	Translated int      `json:"translated"`
	Missing    []string `json:"missing"`
}

// RelicMeta 是 relics.json 的 meta 段。
type RelicMeta struct {
	Source         string            `json:"source"`
	SourcePage     string            `json:"sourcePage"`
	LocationSource string            `json:"locationSource"`
	NameSource     NameSourceInfo    `json:"nameSource"`
	TierOrder      []string          `json:"tierOrder"`
	TierCN         map[string]string `json:"tierCN"`
	RarityCN       map[string]string `json:"rarityCN"`
	GeneratedAt    string            `json:"generatedAt"`
	CNCoverage     CNCoverage        `json:"cnCoverage"`
}

// TierStats 是 TS 里 RelicStats.byTier 的每档统计。
type TierStats struct {
	CN        string `json:"cn"`
	Available int    `json:"available"`
	Vaulted   int    `json:"vaulted"`
}

// RelicStats 是 relics.json 的 stats 段。
type RelicStats struct {
	GeneratedAt            string               `json:"generatedAt"`
	TotalRelics            int                  `json:"totalRelics"`
	AvailableRelics        int                  `json:"availableRelics"`
	VaultedRelics          int                  `json:"vaultedRelics"`
	ByTier                 map[string]TierStats `json:"byTier"`
	TotalItems             int                  `json:"totalItems"`
	ObtainableItems        int                  `json:"obtainableItems"`
	RelicsWithLocations    int                  `json:"relicsWithLocations"`
	AvailableWithLocations int                  `json:"availableWithLocations"`
}

// RelicFacets 是 relics.json 的 facets 段。
type RelicFacets struct {
	Planets      []FacetEntry `json:"planets"`
	MissionTypes []FacetEntry `json:"missionTypes"`
}

// Dataset 是 relics.json 的整体结构（TS 里叫 RelicDataset）。
type Dataset struct {
	Meta   RelicMeta   `json:"meta"`
	Stats  RelicStats  `json:"stats"`
	Facets RelicFacets `json:"facets"`
	Relics []Relic     `json:"relics"`
	Items  []PrimeItem `json:"items"`
}

// Status 是给界面看的加载状态。四个计数直接从 stats 映射：
// Relics<-totalRelics、Items<-totalItems、Vaulted<-vaultedRelics、
// Obtainable<-obtainableItems；不要把 stats 结构原样透传给前端。
// Path 是当前生效文件的路径，用内嵌数据时为空串。
type Status struct {
	Source      string `json:"source"`
	Path        string `json:"path"`
	Relics      int    `json:"relics"`
	Items       int    `json:"items"`
	Vaulted     int    `json:"vaulted"`
	Obtainable  int    `json:"obtainable"`
	GeneratedAt string `json:"generatedAt"`
}

/* ---------------- Store ---------------- */

// Store 持有当前生效的数据集，并负责按覆盖规则切换数据来源。
//
// Dataset() 返回的指针在下次 Reload 之前只读，调用方不得修改其内容；
// Reload 会整体替换指针，所以并发读是安全的。
type Store struct {
	embedded    fs.FS
	userDataDir string

	mu       sync.RWMutex
	dataset  *Dataset
	status   Status
	versions *Versions
	revision int
}

// NewStore 加载数据并返回 Store。
//
// embedded 的根必须是 data/ 目录（包内读 relics.json、versions.json），
// main 侧用 fs.Sub(embedFS, "data") 得到它。userDataDir 为空串时跳过用户
// 覆盖，只用内嵌数据；用户文件坏掉不会让 NewStore 报错。
//
// 首次加载算一次成功加载，所以 Revision() 从 1 开始（每次 Reload 成功再 +1）。
func NewStore(embedded fs.FS, userDataDir string) (*Store, error) {
	if embedded == nil {
		return nil, errors.New("内嵌数据源为空")
	}
	s := &Store{embedded: embedded, userDataDir: userDataDir}
	if err := s.reload(); err != nil {
		return nil, err
	}
	return s, nil
}

// Dataset 返回当前生效的数据集。返回的指针由 Store 持有，不要修改。
func (s *Store) Dataset() *Dataset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.dataset
}

// Status 返回当前数据来源与计数。
func (s *Store) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

// Revision 返回成功加载的次数：NewStore 后为 1，每次 Reload 成功 +1。
// 同步流程可以拿它做「数据有没有换过」的校验。
func (s *Store) Revision() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revision
}

// UserDataDir 返回构造时传入的用户数据目录；空串表示只用内嵌数据。
//
// 同步流程要靠它决定写到哪里（<userDataDir>/data/relics.json），设置页也要
// 把它显示给用户。返回值在构造后不变，不需要加锁。
func (s *Store) UserDataDir() string {
	return s.userDataDir
}

// ReadEmbedded 读取内嵌数据目录下的一份文件（根是 data/），例如 names.json。
//
// 中文名基线要跟着程序走，不能依赖用户目录里有没有导入过快照；API.Sync 用
// 这个入口拿内嵌的 data/names.json。用户目录里的 names.json 由调用方自己先查。
func (s *Store) ReadEmbedded(name string) ([]byte, error) {
	data, err := fs.ReadFile(s.embedded, name)
	if err != nil {
		return nil, fmt.Errorf("读取内嵌数据 %s 失败：%w", name, err)
	}
	return data, nil
}

// Reload 重新走一遍加载与覆盖规则，同时重载遗物数据与版本索引。
//
// 内嵌 relics.json 读不出来时返回错误且不改变现有数据；内嵌 versions.json 读
// 失败时遗物数据照常生效、上一份版本索引保留（不因一次坏读把可用数据丢掉），
// 但同时返回错误让调用方如实告诉用户「重新加载失败」。
func (s *Store) Reload() error {
	return s.reload()
}

func (s *Store) reload() error {
	embedded, err := readDataset(s.embedded, relicsFile)
	if err != nil {
		return err
	}
	// 先读完内嵌版本索引：它读失败不能连累遗物数据生效。
	embeddedVersions, versionsErr := readVersions(s.embedded, versionsFile)

	ds := embedded
	source := sourceEmbedded
	path := ""
	if s.userDataDir != "" {
		userPath := filepath.Join(s.userDataDir, userDataSubdir, relicsFile)
		userDS, useUser := s.loadUserDataset(userPath, embedded)
		if useUser {
			ds, source, path = userDS, sourceUser, userPath
		}
	}

	var versions *Versions
	if versionsErr == nil {
		versions = embeddedVersions
		if s.userDataDir != "" {
			userPath := filepath.Join(s.userDataDir, userDataSubdir, versionsFile)
			if userVersions, useUser := loadUserVersions(userPath, embeddedVersions); useUser {
				versions = userVersions
			}
		}
	}

	status := statusOf(ds, source, path)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.dataset = ds
	s.status = status
	if versions != nil {
		s.versions = versions
	}
	s.revision++
	if versionsErr != nil {
		return fmt.Errorf("重新加载版本索引失败（遗物数据已生效）：%w", versionsErr)
	}
	return nil
}

// loadUserDataset 尝试读用户覆盖文件，决定能不能用它。
// 读不到、解析失败、时间戳为零或比内嵌旧，都返回 use=false 并记中文日志。
func (s *Store) loadUserDataset(userPath string, embedded *Dataset) (*Dataset, bool) {
	raw, err := os.ReadFile(userPath)
	if err != nil {
		// 文件不存在是正常情况（还没同步过），不吵。
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("dataset: 读取用户数据 %s 失败，改用内嵌数据：%v", userPath, err)
		}
		return nil, false
	}
	var userDS Dataset
	if err := json.Unmarshal(raw, &userDS); err != nil {
		log.Printf("dataset: 解析用户数据 %s 失败，改用内嵌数据：%v", userPath, err)
		return nil, false
	}
	userStamp := stampOf(&userDS)
	if userStamp.IsZero() {
		log.Printf("dataset: 用户数据 %s 缺少可解析的时间戳，改用内嵌数据", userPath)
		return nil, false
	}
	if userStamp.Before(stampOf(embedded)) {
		log.Printf("dataset: 用户数据 %s 比内嵌数据旧，改用内嵌数据", userPath)
		return nil, false
	}
	return &userDS, true
}

// statusOf 把 Dataset 的 stats 映射成 Status 的四个计数。
func statusOf(ds *Dataset, source, path string) Status {
	return Status{
		Source:      source,
		Path:        path,
		Relics:      ds.Stats.TotalRelics,
		Items:       ds.Stats.TotalItems,
		Vaulted:     ds.Stats.VaultedRelics,
		Obtainable:  ds.Stats.ObtainableItems,
		GeneratedAt: ds.Stats.GeneratedAt,
	}
}

// readDataset 从 fs.FS 读并解析 relics.json。
func readDataset(fsys fs.FS, name string) (*Dataset, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("读取内嵌 %s 失败：%w", name, err)
	}
	var d Dataset
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("解析内嵌 %s 失败：%w", name, err)
	}
	return &d, nil
}

// stampLayouts 是生成器写过的三种时间戳格式：完整 ISO（带毫秒）、
// 带固定毫秒的 UTC 写法、只有日期。
var stampLayouts = []string{
	time.RFC3339,
	"2006-01-02T15:04:05.000Z",
	"2006-01-02",
}

// stampOf 取数据集的时间戳：优先 stats.generatedAt，为空退回 meta.generatedAt。
// 三种布局都解析不了时返回零值，调用方把零值当作「不可用于比较」。
func stampOf(d *Dataset) time.Time {
	if d == nil {
		return time.Time{}
	}
	raw := d.Stats.GeneratedAt
	if raw == "" {
		raw = d.Meta.GeneratedAt
	}
	raw = strings.TrimSpace(raw)
	for _, layout := range stampLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}
