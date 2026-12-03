package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

/* ---------------- 模块原文：离线读缓存 / 在线抓取 ---------------- */

// 三个 wiki 模块的名字。RawModules 用它做键，FetchModule 用它拼页面名。
const (
	ModuleVoid       = "Void"
	ModuleDropTables = "DropTables"
	ModuleMissions   = "Missions"
)

// moduleFiles 是模块名 → data/raw 下的缓存文件名。
//
// 注意键名与文件名并不同名（Void → void-data.lua、DropTables → drops-data.lua），
// 这是历史命名，别按名字猜。
var moduleFiles = map[string]string{
	ModuleVoid:       "void-data.lua",
	ModuleDropTables: "drops-data.lua",
	ModuleMissions:   "missions-data.lua",
}

// RawModules 是若干 wiki 模块的原文：模块名（或页面标题）→ Lua 源码。
//
// 遗物管线的键是模块短名（Void/DropTables/Missions），版本管线（见
// LoadVersionModules）的键是页面标题（Module:Weapons/data/primary），因为后者的
// 页面名拼不出来。
type RawModules map[string]string

// LoadRaw 从 rawDir 读三个模块原文，并用 ParseModule 验证它们确实是可解析的
// 数据模块。
//
// 校验失败（尤其解析出空表）必须报错并点名文件路径：空表意味着模块格式变了
// （例如 wiki 把数据搬进了函数体），如果放过去，后面只会得到一份悄悄变空的
// 数据库。错误信息里带「模块格式可能变了」是给使用者看的定位线索。
func LoadRaw(rawDir string) (RawModules, error) {
	out := make(RawModules, len(moduleFiles))
	for _, name := range []string{ModuleVoid, ModuleDropTables, ModuleMissions} {
		file, ok := moduleFiles[name]
		if !ok {
			return nil, fmt.Errorf("未知的 wiki 模块 %q", name)
		}
		path := filepath.Join(rawDir, file)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取 %s 模块失败（%s）：%w", name, path, err)
		}
		src := string(data)
		parsed, err := ParseModule(src)
		if err != nil {
			return nil, fmt.Errorf("解析 %s 模块失败（%s）：%w", name, path, err)
		}
		if len(parsed) == 0 {
			return nil, fmt.Errorf("%s 模块解析为空表（%s），模块格式可能变了", name, path)
		}
		out[name] = src
	}
	return out, nil
}

// 在线抓取参数：wiki 的 raw 页面、UA、超时。
const (
	wikiModulePrefix = "Module:"
	wikiModuleSuffix = "/data"
	wikiRawEndpoint  = "https://wiki.warframe.com/index.php?title="
	wikiUserAgent    = "RelicDB/2.0 (+local tool)"
)

// moduleHTTPClient 单独给模块抓取用：超时 30s，避免整个同步流程被一个挂住的
// 连接拖死。
var moduleHTTPClient = &http.Client{Timeout: 30 * time.Second}

// FetchModule 抓取一个 wiki 模块的原文。
//
// name 既可以是模块短名（"Void" → Module:Void/data），也可以是完整页面名
// （"Module:Void/data"）。真正的抓取交给 FetchPage。
func FetchModule(ctx context.Context, name string) (string, error) {
	page := name
	if !strings.HasPrefix(page, wikiModulePrefix) {
		page = wikiModulePrefix + page + wikiModuleSuffix
	}
	return FetchPage(ctx, page)
}

// FetchPage 取任意 wiki 页面的 raw wikitext（页面标题要写全，如
// Module:Weapons/data/primary）。
//
// 加它是为了版本索引管线（R16）：`Module:<name>/data` 这套拼接规则表达不了带
// 子路径的武器模块页面，而版本管线要读 Module:Weapons/data/primary 这类页面。
// 返回 HTML 一律视为失败：wiki 在页面不存在或改接口时会返回 200 + HTML，若不拦
// 住，ParseModule 报出来的错会离真正原因很远。
func FetchPage(ctx context.Context, page string) (string, error) {
	if strings.TrimSpace(page) == "" {
		return "", fmt.Errorf("页面标题为空，无法抓取 wiki 页面")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		wikiRawEndpoint+url.QueryEscape(page)+"&action=raw", nil)
	if err != nil {
		return "", fmt.Errorf("构造 %s 的请求失败：%w", page, err)
	}
	req.Header.Set("User-Agent", wikiUserAgent)

	resp, err := moduleHTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("拉取 %s 失败：%w", page, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("拉取 %s 失败：HTTP %s", page, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取 %s 的响应失败：%w", page, err)
	}
	// BOM 排在文档最前面，TrimSpace 不会去掉它，先剥掉才能看见 <!doctype/<html。
	head := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(string(body), "\uFEFF")))
	if strings.HasPrefix(head, "<!doctype") || strings.HasPrefix(head, "<html") {
		return "", fmt.Errorf("拉取 %s 得到的是 HTML 页面（%d 字节），wiki 页面可能不存在或接口变了", page, len(body))
	}
	return string(body), nil
}

/* ---------------- 同步选项与结果（Task 11 接线用） ---------------- */

// Options 是一次数据同步的输入路径与开关。
type Options struct {
	// Offline 为真时完全不联网，只读 RawDir 下的缓存。
	Offline bool
	// RawDir 是 data/raw 缓存目录。
	RawDir string
	// FixturesDir 是中文名词库（names.json）所在目录。
	FixturesDir string
	// OutDir 是写出 relics.json 的目录。
	OutDir string
}

// Result 是一次数据同步的结果摘要。
type Result struct {
	// Target 是写出的数据文件路径。
	Target string `json:"target"`
	// Entries 是本次写出的遗物条目数。
	Entries int `json:"entries"`
	// Bytes 是写出的文件字节数。
	Bytes int `json:"bytes"`
	// DurationMS 是耗时（毫秒）。
	DurationMS int64 `json:"durationMs"`
}

/* ---------------- 原子写 JSON ---------------- */

// WriteJSON 原子地写出 JSON 文件：先写 <path>.tmp，Sync 后再 Rename 替换。
//
// 输出格式对齐 TS 的 JSON.stringify(v, null, 1)：缩进一个空格、不转义 HTML、
// 结尾不带换行。Go 的 map 键会按字典序输出，所以字节级未必与 TS 完全一致，
// 但 JSON 语义一致（黄金测试比的是解析后的值）。
//
// 任何一步失败都会删掉临时文件并返回中文错误，目标文件保持原样 —— 同步中途
// 挂掉不能留下半个 relics.json，否则界面会读到一个残缺数据库。
func WriteJSON(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("序列化 JSON 失败：%w", err)
	}
	data := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败：%w", dir, err)
	}

	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("创建临时文件 %s 失败：%w", tmp, err)
	}
	// cleanup 兜住后续所有失败路径：临时文件绝不能留在磁盘上。
	cleanup := func() {
		f.Close()
		os.Remove(tmp)
	}
	if _, err := f.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("写入临时文件 %s 失败：%w", tmp, err)
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("刷新临时文件 %s 失败：%w", tmp, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("关闭临时文件 %s 失败：%w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("替换 %s 失败：%w", path, err)
	}
	return nil
}
