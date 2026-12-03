// Package owns 保存「已拥有」记录：一个位置固定的 JSON 文件。
//
// 旧版把记录放在浏览器的 IndexedDB 里，而 C# 壳每次启动都用随机端口起 HTTP
// 服务，页面 origin 随之变化；IndexedDB 按 origin 隔离，于是每次启动都是空库。
// 现在记录由 Go 直接写 <用户数据目录>/owns.json，路径固定，从根上不再丢。
//
// 两条可靠性约定：
//   - 所有写入都走 writeAtomic（同目录临时文件 → Write → Sync → Close →
//     Rename）。中途崩溃或断电只会留下一个临时文件，主文件要么是旧版、
//     要么是新版，不会出现半截 JSON。
//   - 主文件解析失败时先退到 .bak；.bak 也不可用才以空库启动，并把坏文件
//     改名留档。Open 不会因为文件内容坏了返回错误，最坏情况是空库启动。
package owns

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// EngineFile 是存储引擎标记。数据已从浏览器数据库改为 Go 写的本地文件，
	// 界面据此显示「本地文件」而不是「IndexedDB」。
	EngineFile = "file"

	// 主文件名与备份后缀。备份是同目录下的 <主文件名>.bak。
	fileName     = "owns.json"
	backupSuffix = ".bak"

	// 导出文档的固定标记，必须与前端 exportOwns() 完全一致。
	docApp     = "warframe-relicdb"
	docKind    = "owns"
	docVersion = 1

	// 导入模式。
	modeMerge   = "merge"
	modeReplace = "replace"

	// 本次启动的恢复来源，随 Snapshot 交给界面做一次性提示。
	// RecoveredBackup：主文件缺失或损坏，数据来自 .bak。
	// RecoveredCorrupt：主文件损坏且 .bak 不可用，坏文件已改名留档、以空库启动。
	RecoveredBackup  = "backup"
	RecoveredCorrupt = "corrupt"
)

// Entry 是一条拥有记录。Key 形如 `Ash Prime|Blueprint`（与前端 partKey 一致）。
type Entry struct {
	Key   string    `json:"key"`
	Count int       `json:"count"`
	At    time.Time `json:"at"`
}

// Snapshot 是给界面看的存储快照。Engine 固定为 "file"。
// Counts 是副本，调用方随便改都碰不到 Store 内部状态。
//
// Recovered 说明本次启动的数据来源：空字符串表示主文件正常读取，
// "backup" 表示主文件缺失/损坏后从 .bak 恢复，"corrupt" 表示坏文件已改名留档、
// 本次以空库启动。界面据此显示一次性提示，避免恢复悄悄发生。
type Snapshot struct {
	Engine    string         `json:"engine"`
	Path      string         `json:"path"`
	Counts    map[string]int `json:"counts"`
	Recovered string         `json:"recovered"`
}

// ImportResult 是一次导入的统计。
//
// Canceled 只由对话框层（api.ImportOwns）填写：用户取消选择文件时为 true，
// 此时统计全为 0。Store.Import 自己不设置它——取消是 UI 事件，不是存储事件。
type ImportResult struct {
	Added       int  `json:"added"`
	Overwritten int  `json:"overwritten"`
	Skipped     int  `json:"skipped"`
	Canceled    bool `json:"canceled"`
}

// document 是 owns.json 与导出文件的共同形状。字段顺序固定，entries 按 key
// 升序，保证同一份数据导出的字节稳定。
type document struct {
	App        string  `json:"app"`
	Kind       string  `json:"kind"`
	Version    int     `json:"version"`
	ExportedAt string  `json:"exportedAt"`
	Entries    []Entry `json:"entries"`
}

// rawDocument 用于解析：entries 可能是数组（v1）也可能是对象（v2），所以先留成
// RawMessage，再按形状分派。
type rawDocument struct {
	App        string          `json:"app"`
	Kind       string          `json:"kind"`
	Version    int             `json:"version"`
	ExportedAt string          `json:"exportedAt"`
	Entries    json.RawMessage `json:"entries"`
}

// parsedDocument 是解析结果；entries 已过滤掉非法项，skipped 记过滤掉的条数。
type parsedDocument struct {
	entries    []Entry
	skipped    int
	exportedAt time.Time
}

// Store 持有全部拥有记录，并负责落盘与损坏自愈。
//
// 所有对外方法都能并发调用；counts/at/stamp/valid 由 mu 保护。
type Store struct {
	path string

	mu     sync.RWMutex
	counts map[string]int
	at     map[string]time.Time
	// stamp 是当前数据的修改时间，导出时作为 exportedAt。它只在成功写盘时
	// 前进，所以「同样数据两次导出」字节相同。
	stamp time.Time
	// valid 表示磁盘上的主文件是不是本进程认可的文档。刚打开时主文件损坏、
	// 或从 .bak 恢复时都是 false：下一次写入会跳过备份，避免拿坏文件覆盖
	// 唯一一份好备份。
	valid bool
	// recovered 记录本次启动的恢复来源（见 Snapshot.Recovered）。
	recovered string
}

/* ---------------- 打开与自愈 ---------------- */

// Open 打开 dir 下的 owns.json。目录不存在会创建；主文件不存在则先尝试
// .bak，只有连备份也不可用时才得到空库。
//
// 只有「路径本身不可用」（比如 owns.json 被占成目录、没有读权限、建目录失败）
// 才返回错误。文件内容损坏一律自愈，绝不返回错误：
//  1. 主文件不存在（首次启动、被用户删掉或移走）→ 读 <主文件>.bak；
//     恢复成功后立刻把主文件回写一份，避免下次启动又看不到数据；
//  2. 主文件解析失败 → 读 <主文件>.bak；
//  3. .bak 能解析 → 用它的数据继续，并立刻回写主文件；
//  4. .bak 也解析失败或不存在 → 把主文件改名成 owns.json.corrupt-<时间戳>
//     留档，以空库启动。
func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("拥有记录目录为空")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建拥有记录目录 %s 失败：%w", dir, err)
	}

	s := &Store{
		path:   filepath.Join(dir, fileName),
		counts: make(map[string]int),
		at:     make(map[string]time.Time),
	}

	info, err := os.Stat(s.path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("读取拥有记录 %s 失败：%w", s.path, err)
		}
		// 主文件不在了：可能是首次启动，也可能是用户清理 AppData/换目录时
		// 删掉或移走了它，而 .bak 还在。不查备份会让磁盘上唯一一份好备份
		// 永远读不到（v2.0.0 的静默丢数据路径）。
		s.recoverMissingMain()
		return s, nil
	}
	if info.IsDir() {
		return nil, fmt.Errorf("读取拥有记录 %s 失败：该路径是目录", s.path)
	}

	raw, err := os.ReadFile(s.path)
	if err != nil {
		return nil, fmt.Errorf("读取拥有记录 %s 失败：%w", s.path, err)
	}
	doc, err := parseDocument(raw)
	if err == nil {
		s.apply(doc)
		if doc.skipped > 0 {
			log.Printf("owns: 主文件 %s 里有 %d 条非法记录已忽略", s.path, doc.skipped)
		}
		if doc.exportedAt.IsZero() {
			// 文件里没有可用时间戳时退回文件修改时间，保证导出稳定。
			s.stamp = info.ModTime().UTC().Truncate(time.Second)
		}
		s.valid = true
		return s, nil
	}

	log.Printf("owns: 主文件 %s 解析失败（%v），尝试备份 %s", s.path, err, s.path+backupSuffix)
	return s.recover(err), nil
}

// recoverMissingMain 处理「主文件不存在」：.bak 能解析就采用它并立即回写
// 主文件；备份也不可用时维持首次启动的空库行为（不创建空文件，留给第一次
// Set），保持 TestOpenMissingFileStartsEmpty 约定的目录干净。
func (s *Store) recoverMissingMain() {
	if !s.restoreFromBackup() {
		s.stamp = now()
		return
	}
	if err := s.persistRecovered(); err != nil {
		log.Printf("owns: 主文件 %s 缺失，已从备份恢复 %d 条记录，但回写主文件失败（本次读写仍正常）：%v",
			s.path, len(s.counts), err)
		return
	}
	log.Printf("owns: 主文件 %s 缺失，已从备份 %s 恢复 %d 条记录，并已回写主文件",
		s.path, s.path+backupSuffix, len(s.counts))
}

// recover 在主文件损坏后尝试恢复：先 .bak，再改名留档并以空库启动。
func (s *Store) recover(parseErr error) *Store {
	// 时间戳取纳秒精度：同一秒内连着损坏两次也不会互相覆盖留档。
	corruptPath := fmt.Sprintf("%s.corrupt-%s", s.path, time.Now().UTC().Format("20060102T150405.000000000"))

	if s.restoreFromBackup() {
		// 回写主文件之前先把坏文件改名留档：坏字节可能还能人工打捞。
		// v2.0.0 只在「没有可用 .bak」的分支留档，有备份时直接覆盖；这里把
		// 留档补到两条路径上，代价是恢复成功也会多出一个 .corrupt-* 文件。
		// 改名失败只记日志并继续回写（保住好数据更重要）。
		if err := os.Rename(s.path, corruptPath); err != nil {
			log.Printf("owns: 坏文件改名为 %s 失败（继续回写主文件）：%v", corruptPath, err)
		} else {
			log.Printf("owns: 坏文件已改名为 %s，用于留档（原错误：%v）", corruptPath, parseErr)
		}
		// 恢复成功也必须立刻落盘：只装进内存的话，用户不改任何东西就退出，
		// 下次启动主文件仍然缺失/损坏，这份备份又得重新冒险读一遍。
		if err := s.persistRecovered(); err != nil {
			log.Printf("owns: 已从备份 %s 恢复 %d 条记录，但回写主文件 %s 失败（本次读写仍正常）：%v",
				s.path+backupSuffix, len(s.counts), s.path, err)
			return s
		}
		log.Printf("owns: 主文件 %s 损坏，已从备份 %s 恢复 %d 条记录，并已回写主文件",
			s.path, s.path+backupSuffix, len(s.counts))
		return s
	}

	if err := os.Rename(s.path, corruptPath); err != nil {
		log.Printf("owns: 坏文件改名为 %s 失败：%v；本次以空库启动，下一次写入会覆盖它", corruptPath, err)
	} else {
		log.Printf("owns: 坏文件已改名为 %s，本次以空库启动（原错误：%v）", corruptPath, parseErr)
	}
	s.recovered = RecoveredCorrupt
	s.stamp = now()
	return s
}

// restoreFromBackup 尝试把 .bak 装进 Store。成功时返回 true 并标记
// Snapshot.Recovered="backup"；失败（不存在 / 读不了 / 解析不了）返回 false，
// 由调用方决定留档并以空库启动。
func (s *Store) restoreFromBackup() bool {
	bakPath := s.path + backupSuffix
	raw, err := os.ReadFile(bakPath)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("owns: 读取备份 %s 失败：%v", bakPath, err)
		}
		return false
	}
	doc, err := parseDocument(raw)
	if err != nil {
		log.Printf("owns: 备份 %s 也解析失败（%v）", bakPath, err)
		return false
	}
	// 空备份不是恢复来源：全空的 .bak 只会把主文件覆盖成空文档、还假报
	// 「从备份恢复」。
	//
	// 注意：这条守卫只挡空备份，挡不住「非空但已过期」的备份 —— 例如 Clear()
	// 删 .bak 失败时，那份文件里正是清空前的全量快照，本函数会照样采用它。
	// 那种情况只有等下一次成功写盘把 .bak 刷成空文档之后，才不会复活旧记录。
	if len(doc.entries) == 0 {
		log.Printf("owns: 备份 %s 里没有任何记录，忽略它", bakPath)
		return false
	}
	s.apply(doc)
	s.recovered = RecoveredBackup
	return true
}

// persistRecovered 把刚恢复的内存状态立即写成主文件，成功后视为磁盘有效。
//
// 只允许在 Open 阶段调用（尚未发布给其他 goroutine，不需要加锁）。
func (s *Store) persistRecovered() error {
	data, err := s.marshalLocked(s.stamp)
	if err != nil {
		return err
	}
	if err := writeAtomic(s.path, data); err != nil {
		return err
	}
	s.valid = true
	return nil
}

// apply 把解析结果装进 Store（只在 Open 阶段调用，还没有并发）。
func (s *Store) apply(doc *parsedDocument) {
	for _, e := range doc.entries {
		s.counts[e.Key] = e.Count
		at := e.At
		if at.IsZero() {
			at = now()
		}
		s.at[e.Key] = at
	}
	if doc.exportedAt.IsZero() {
		s.stamp = now()
	} else {
		s.stamp = doc.exportedAt
	}
}

/* ---------------- 读取 ---------------- */

// Snapshot 返回当前记录的副本。修改返回的 Counts 不会影响 Store。
func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	counts := make(map[string]int, len(s.counts))
	for key, count := range s.counts {
		counts[key] = count
	}
	return Snapshot{Engine: EngineFile, Path: s.path, Counts: counts, Recovered: s.recovered}
}

// Path 返回主文件路径（固定不变，无需加锁）。
func (s *Store) Path() string {
	return s.path
}

/* ---------------- 写入 ---------------- */

// Set 设置一个部件的拥有数量，count <= 0 表示删除该记录。
//
// 返回值表示内容是否真的变了：没变时不写盘、不刷新 .bak，返回 false。
// 写盘失败时内存回滚到调用前的状态，保证内存与磁盘一致。
func (s *Store) Set(item, part string, count int) (bool, error) {
	key := item + "|" + part

	s.mu.Lock()
	defer s.mu.Unlock()

	old, had := s.counts[key]
	oldAt, hadAt := s.at[key]

	if count <= 0 {
		if !had {
			return false, nil
		}
		delete(s.counts, key)
		delete(s.at, key)
		if err := s.saveLocked(); err != nil {
			s.restoreLocked(key, old, oldAt, had, hadAt)
			return false, err
		}
		return true, nil
	}

	if had && old == count {
		return false, nil
	}
	s.counts[key] = count
	s.at[key] = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		s.restoreLocked(key, old, oldAt, had, hadAt)
		return false, err
	}
	return true, nil
}

// restoreLocked 把单个键恢复到 Set 之前的状态（写盘失败时用）。
func (s *Store) restoreLocked(key string, old int, oldAt time.Time, had, hadAt bool) {
	if had {
		s.counts[key] = old
	} else {
		delete(s.counts, key)
	}
	if hadAt {
		s.at[key] = oldAt
	} else {
		delete(s.at, key)
	}
}

// Clear 清空全部记录。已经是空库时什么都不做。
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.counts) == 0 {
		return nil
	}

	oldCounts, oldAt := s.counts, s.at
	s.counts = make(map[string]int)
	s.at = make(map[string]time.Time)
	if err := s.saveLocked(); err != nil {
		s.counts, s.at = oldCounts, oldAt
		return err
	}
	// 清空是用户主动的「这些记录我不要了」：saveLocked 刚写下的 .bak 恰好是
	// 清空前的全量，若留着，用户下次手工删掉主文件就会把这些记录复活。
	// 删不掉只记日志（restoreFromBackup 也只采用非空备份，不会复活）。
	bakPath := s.path + backupSuffix
	if err := os.Remove(bakPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("owns: 清空后删除备份 %s 失败：%v", bakPath, err)
	}
	return nil
}

// saveLocked 把内存状态原子写进主文件。调用方必须持有写锁。
//
// 覆盖前先把当前主文件复制成 .bak（仅当主文件确实有效）。只有内容确实变化时
// 才会走到这里，所以 .bak 不会每次都被刷成同一份陈旧文件。
//
// 备份前会 parseDocument 校验磁盘上的旧主文件：进程存活期间主文件可能被外部
// 改坏，而 valid 只反映上次 Open 时的状态；若不校验就直接复制，坏字节会覆盖
// 唯一一份好 .bak，下一次主文件损坏时就再也恢复不回来。校验失败只记日志、
// 跳过这次备份，绝不影响主文件写入（写主文件才是保住用户数据的关键）。
func (s *Store) saveLocked() error {
	stamp := now()
	data, err := s.marshalLocked(stamp)
	if err != nil {
		return fmt.Errorf("生成拥有记录失败：%w", err)
	}

	if s.valid {
		bakPath := s.path + backupSuffix
		if prev, err := os.ReadFile(s.path); err == nil {
			if _, parseErr := parseDocument(prev); parseErr != nil {
				log.Printf("owns: 主文件 %s 在运行期间已损坏（%v），跳过本次备份以保住 %s", s.path, parseErr, bakPath)
			} else if err := writeAtomic(bakPath, prev); err != nil {
				// 备份失败不阻断主文件写入：旧版数据总比不保存强。
				log.Printf("owns: 备份 %s 失败（继续写主文件）：%v", bakPath, err)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("owns: 读取主文件 %s 以生成备份失败（继续写主文件）：%v", s.path, err)
		}
	}

	if err := writeAtomic(s.path, data); err != nil {
		return err
	}
	s.stamp = stamp
	s.valid = true
	return nil
}

// marshalLocked 生成导出文档字节：entries 按 key 升序，exportedAt 用给定时间。
func (s *Store) marshalLocked(stamp time.Time) ([]byte, error) {
	keys := make([]string, 0, len(s.counts))
	for key := range s.counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	entries := make([]Entry, 0, len(keys))
	for _, key := range keys {
		entries = append(entries, Entry{Key: key, Count: s.counts[key], At: s.at[key]})
	}

	doc := document{
		App:        docApp,
		Kind:       docKind,
		Version:    docVersion,
		ExportedAt: stamp.UTC().Format(time.RFC3339),
		Entries:    entries,
	}
	return json.Marshal(doc)
}

// writeAtomic 先写同目录临时文件，Sync 后再改名替换目标。
//
// 任何一步失败都会删掉临时文件；成功时临时文件已被 rename 掉，不会残留。
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "owns-*.tmp")
	if err != nil {
		return fmt.Errorf("写入 %s 失败：创建临时文件失败：%w", path, err)
	}
	tmp := f.Name()

	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("刷盘 %s 失败：%w", path, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("关闭临时文件（目标 %s）失败：%w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("替换 %s 失败：%w", path, err)
	}
	return nil
}

/* ---------------- 导入 / 导出 ---------------- */

// Export 把当前记录写成与前端 exportOwns() 兼容的 JSON。
//
// 输出不缩进、entries 按 key 升序、exportedAt 取当前数据的时间戳（而不是
// 调用时刻），因此同一份数据连续导出两次字节完全相同。
func (s *Store) Export(w io.Writer) error {
	s.mu.RLock()
	data, err := s.marshalLocked(s.stamp)
	s.mu.RUnlock()
	if err != nil {
		return fmt.Errorf("生成导出数据失败：%w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("写出导出数据失败：%w", err)
	}
	return nil
}

// Import 从备份文件导入记录。mode 只接受 "merge"（只补更大的值）与
// "replace"（先清空再写入），其他值返回中文错误。
//
// 同时兼容两种历史格式：entries 是数组（v1 导出）或对象（v2）。非法条目
// 计入 Skipped 而不是让整个导入失败。导入成功后才落盘；写盘失败时内存
// 回滚到导入前的状态。
func (s *Store) Import(r io.Reader, mode string) (ImportResult, error) {
	if mode != modeMerge && mode != modeReplace {
		return ImportResult{}, fmt.Errorf(
			"导入模式 %q 无效，只支持 merge（只补更大的值）或 replace（先清空再写入）", mode)
	}

	raw, err := io.ReadAll(r)
	if err != nil {
		return ImportResult{}, fmt.Errorf("读取导入文件失败：%w", err)
	}
	var doc rawDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ImportResult{}, fmt.Errorf("不是合法的 JSON 文件：%w", err)
	}
	if len(bytes.TrimSpace(doc.Entries)) == 0 {
		return ImportResult{}, errors.New("备份文件里没有 entries（应为数组或对象）")
	}
	entries, invalid, err := parseEntries(doc.Entries)
	if err != nil {
		return ImportResult{}, fmt.Errorf("解析 entries 失败：%w", err)
	}
	// 空文档判定必须看解析后的条目数：{"entries":[]} 是合法 JSON，但没有任何
	// 记录。replace 空文档会把全部记录清空，而界面把 0/0/0 显示成「已取消导入」，
	// 于是用户看到「没导入」、磁盘却已经空了（v2.0.0 的第二条丢数据路径）。
	// merge 空文档同样没有可合并内容，一并拒绝，避免「成功导入 0 条」的误导。
	if len(entries) == 0 {
		if mode == modeReplace {
			return ImportResult{}, errors.New("这份备份里没有任何记录，已拒绝替换")
		}
		return ImportResult{}, errors.New("这份备份里没有任何记录，没有需要合并的内容")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	nextCounts := make(map[string]int, len(s.counts)+len(entries))
	nextAt := make(map[string]time.Time, len(s.at)+len(entries))
	if mode == modeMerge {
		for key, count := range s.counts {
			nextCounts[key] = count
		}
		for key, at := range s.at {
			nextAt[key] = at
		}
	}

	result := ImportResult{Skipped: invalid}
	for _, e := range entries {
		old, had := nextCounts[e.Key]
		if mode == modeMerge && had && old >= e.Count {
			result.Skipped++
			continue
		}
		if had {
			result.Overwritten++
		} else {
			result.Added++
		}
		nextCounts[e.Key] = e.Count
		at := e.At
		if at.IsZero() {
			at = time.Now().UTC()
		}
		nextAt[e.Key] = at
	}

	if !sameState(s.counts, s.at, nextCounts, nextAt) {
		oldCounts, oldAt := s.counts, s.at
		s.counts, s.at = nextCounts, nextAt
		if err := s.saveLocked(); err != nil {
			s.counts, s.at = oldCounts, oldAt
			return result, err
		}
	}
	return result, nil
}

/* ---------------- 解析 ---------------- */

// parseDocument 解析一份 owns.json / 备份文件。
//
// 只有「整体不是 JSON 对象」或「没有 entries」才算损坏；entries 里个别非法
// 条目会被跳过并计入 skipped，不影响其余数据。
func parseDocument(raw []byte) (*parsedDocument, error) {
	var doc rawDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(doc.Entries)) == 0 {
		return nil, errors.New("缺少 entries 字段")
	}
	entries, skipped, err := parseEntries(doc.Entries)
	if err != nil {
		return nil, err
	}
	out := &parsedDocument{entries: entries, skipped: skipped}
	if at := parseAt(doc.ExportedAt); !at.IsZero() {
		out.exportedAt = at
	}
	return out, nil
}

// parseEntries 按 entries 的形状分派：数组（v1）或对象（v2）。
func parseEntries(raw json.RawMessage) ([]Entry, int, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, 0, errors.New("entries 为空")
	}

	switch trimmed[0] {
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, 0, err
		}
		entries := make([]Entry, 0, len(items))
		skipped := 0
		for _, item := range items {
			entry, ok := parseArrayItem(item)
			if !ok {
				skipped++
				continue
			}
			entries = append(entries, entry)
		}
		return entries, skipped, nil

	case '{':
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return nil, 0, err
		}
		// 排序后再遍历，保证同一文件的处理顺序稳定（map 遍历是随机的）。
		keys := make([]string, 0, len(obj))
		for key := range obj {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		entries := make([]Entry, 0, len(keys))
		skipped := 0
		for _, key := range keys {
			entry, ok := parseObjectEntry(key, obj[key])
			if !ok {
				skipped++
				continue
			}
			entries = append(entries, entry)
		}
		return entries, skipped, nil

	default:
		return nil, 0, errors.New("entries 既不是数组也不是对象")
	}
}

// parseArrayItem 解析 v1 数组的一项：{key, count, at}。
func parseArrayItem(raw json.RawMessage) (Entry, bool) {
	var item struct {
		Key   string          `json:"key"`
		Count int             `json:"count"`
		At    json.RawMessage `json:"at"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		return Entry{}, false
	}
	if !validKey(item.Key) || item.Count <= 0 {
		return Entry{}, false
	}
	return Entry{Key: item.Key, Count: item.Count, At: parseAtRaw(item.At)}, true
}

// parseObjectEntry 解析 v2 对象的一项：值可以是数量，也可以是 {count, at}。
func parseObjectEntry(key string, raw json.RawMessage) (Entry, bool) {
	if !validKey(key) {
		return Entry{}, false
	}

	var count int
	if err := json.Unmarshal(raw, &count); err == nil {
		if count <= 0 {
			return Entry{}, false
		}
		return Entry{Key: key, Count: count}, true
	}

	var obj struct {
		Count int             `json:"count"`
		At    json.RawMessage `json:"at"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return Entry{}, false
	}
	if obj.Count <= 0 {
		return Entry{}, false
	}
	return Entry{Key: key, Count: obj.Count, At: parseAtRaw(obj.At)}, true
}

// validKey 与前端一致：键必须形如 `item|part`。
func validKey(key string) bool {
	return key != "" && strings.ContainsRune(key, '|')
}

// parseAtRaw 解析 JSON 里的 at 字段；不是字符串或格式不认识时返回零值。
func parseAtRaw(raw json.RawMessage) time.Time {
	if len(bytes.TrimSpace(raw)) == 0 {
		return time.Time{}
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return time.Time{}
	}
	return parseAt(s)
}

// parseAt 解析前端写出的 ISO 时间串；解析不了返回零值，由调用方兜底成当前时间。
func parseAt(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	return time.Time{}
}

// sameState 判断两组记录是否完全一致（含时间戳），用于「没变化就不写盘」。
func sameState(aCounts map[string]int, aAt map[string]time.Time, bCounts map[string]int, bAt map[string]time.Time) bool {
	if len(aCounts) != len(bCounts) {
		return false
	}
	for key, count := range aCounts {
		other, ok := bCounts[key]
		if !ok || other != count {
			return false
		}
		if !aAt[key].Equal(bAt[key]) {
			return false
		}
	}
	return true
}

// now 返回导出/记录用的时间戳：UTC、精确到秒，保证 RFC3339 输出稳定。
func now() time.Time {
	return time.Now().UTC().Truncate(time.Second)
}
