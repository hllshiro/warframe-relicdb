// Package updater 负责「检查 GitHub Release 上有没有新版本」。
//
// 为什么不用第三方库：需求只有「读一个 latest release 的 JSON + 比版本号」，
// 标准库足够；多一个依赖就多一份升级负担。
//
// 网络只在用户点「检查更新」时发生，启动时不请求（见 references/04 的隐私约定）。
package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Owner / Repo 指向发布页面：https://github.com/Owner/Repo/releases
const (
	Owner = "hllshiro"
	Repo  = "warframe-relicdb"
)

// AssetName 是发布资产的文件名。产物名刻意不带版本号（v2.5.0 起），
// 这样「找资产」不需要拼版本，自动更新也不必解析文件名。
const AssetName = "WarframeRelicDB.exe"

// DefaultBaseURL 是 GitHub API 的根；测试里换成 httptest 的地址。
const DefaultBaseURL = "https://api.github.com"

// Release 是从 latest release 里挑出来的、更新需要的字段。
type Release struct {
	Version    string // 去掉 v 前缀的版本号，如 2.5.0
	Tag        string // 原始 tag，如 v2.5.0
	Name       string // 发布标题，可能为空
	Notes      string // 发布说明（Markdown 原文）
	PageURL    string // 发布页地址
	AssetURL   string // exe 的下载地址
	AssetSize  int64  // exe 的字节数，下载后用来校验完整性
	Draft      bool
	Prerelease bool
}

// Client 只做两件事：取 latest release、比版本号。
type Client struct {
	BaseURL   string
	Owner     string
	Repo      string
	HTTP      *http.Client
	UserAgent string
}

// NewClient 返回走默认配置的客户端（10 秒超时，够慢网络用）。
// apiTimeout 是查询发布信息的整体超时。只调一次小接口，短点没关系。
const apiTimeout = 10 * time.Second

func NewClient() *Client {
	return &Client{
		BaseURL:   DefaultBaseURL,
		Owner:     Owner,
		Repo:      Repo,
		HTTP:      &http.Client{Timeout: apiTimeout, Transport: newTransport()},
		UserAgent: "WarframeRelicDB-updater",
	}
}

// Downloader 返回下载资产用的 HTTP 客户端：不设整体超时。
//
// http.Client.Timeout 覆盖从建连到读完响应体的全过程。用它限制十几 MB 的
// 下载，等于要求网速常年跑满：走代理或家宽时中途必被掐断，现象就是
// "context deadline exceeded (Client.Timeout ... while reading body)" ——
// 用户看到的「写入下载文件失败」正是这一条。
//
// 这里只保留分段超时：连不上、TLS 握手不动、迟迟不返回响应头仍然会失败，
// 但「下载慢」不再是失败的理由。
func (c *Client) Downloader() *http.Client {
	return &http.Client{Transport: newTransport()}
}

// newTransport 复制默认 Transport（保留环境变量代理），只收紧分段超时。
func newTransport() *http.Transport {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return &http.Transport{
			TLSHandshakeTimeout:   20 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
		}
	}
	t := base.Clone()
	t.TLSHandshakeTimeout = 20 * time.Second
	t.ResponseHeaderTimeout = 60 * time.Second
	t.ExpectContinueTimeout = 5 * time.Second
	return t
}

// apiRelease 只声明用得到的字段；GitHub 返回的其它字段忽略。
type apiRelease struct {
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	Body       string `json:"body"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// Latest 取最新一个正式发布（GitHub 的 /releases/latest 天然跳过 draft 与 prerelease）。
func (c *Client) Latest(ctx context.Context) (*Release, error) {
	if c == nil {
		return nil, fmt.Errorf("更新器未初始化")
	}
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	owner := c.Owner
	if owner == "" {
		owner = Owner
	}
	repo := c.Repo
	if repo == "" {
		repo = Repo
	}
	url := fmt.Sprintf("%s/repos/%s/%s/releases/latest", strings.TrimRight(base, "/"), owner, repo)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("构造更新请求失败：%w", err)
	}
	ua := c.UserAgent
	if ua == "" {
		ua = "WarframeRelicDB-updater"
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/vnd.github+json")

	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连不上 %s（%v）。如果这台机器访问不了 GitHub，可以手动到 %s 下载新版",
			url, err, c.PageURL())
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("仓库 %s/%s 还没有发布任何版本（%s）", owner, repo, c.PageURL())
	case resp.StatusCode == http.StatusForbidden, resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("GitHub 暂时限制了查询（HTTP %d，未登录每小时 60 次）。稍后再试，或直接到 %s 看",
			resp.StatusCode, c.PageURL())
	case resp.StatusCode != http.StatusOK:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("查询更新失败（HTTP %d）：%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var raw apiRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("更新信息解析失败：%w", err)
	}

	rel := &Release{
		Tag:        raw.TagName,
		Version:    ParseTag(raw.TagName),
		Name:       raw.Name,
		Notes:      raw.Body,
		PageURL:    raw.HTMLURL,
		Draft:      raw.Draft,
		Prerelease: raw.Prerelease,
	}
	if rel.PageURL == "" {
		rel.PageURL = c.PageURL()
	}

	// 先找约定名字的资产，再退回「第一个 .exe」——发布时资产名可能被人改过。
	for _, asset := range raw.Assets {
		if strings.EqualFold(asset.Name, AssetName) {
			rel.AssetURL, rel.AssetSize = asset.BrowserDownloadURL, asset.Size
			break
		}
	}
	if rel.AssetURL == "" {
		for _, asset := range raw.Assets {
			if strings.HasSuffix(strings.ToLower(asset.Name), ".exe") {
				rel.AssetURL, rel.AssetSize = asset.BrowserDownloadURL, asset.Size
				break
			}
		}
	}
	return rel, nil
}

// PageURL 是仓库的发布页（给人看、也用在错误提示里）。
func (c *Client) PageURL() string {
	owner, repo := Owner, Repo
	if c != nil {
		if c.Owner != "" {
			owner = c.Owner
		}
		if c.Repo != "" {
			repo = c.Repo
		}
	}
	return fmt.Sprintf("https://github.com/%s/%s/releases", owner, repo)
}

// ParseTag 把 tag 洗成纯版本号："v2.5.0" → "2.5.0"，"2.5" → "2.5"，
// 非数字后缀（"-rc1"）丢掉。
func ParseTag(tag string) string {
	s := strings.TrimSpace(tag)
	// 版本号不一定在开头：GitHub 上有人写 "v2.5.0"，也有人写 "release-2.5.1"。
	start := -1
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	end := start
	for end < len(s) {
		c := s[end]
		if (c >= '0' && c <= '9') || c == '.' {
			end++
			continue
		}
		break
	}
	return strings.Trim(s[start:end], ".")
}

// parseVersion 把版本号拆成「数字段 + 预发布后缀」。
//
//	"2.5.0"      → core=["2","5","0"], pre=""
//	"2.5.0-rc1"  → core=["2","5","0"], pre="rc1"
//	"2.5"        → core=["2","5"],     pre=""
func parseVersion(v string) (core []string, pre string) {
	s := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(v), "vV"))
	if s == "" {
		return nil, ""
	}
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		return strings.Split(s[:i], "."), s[i+1:]
	}
	return strings.Split(s, "."), ""
}

// Compare 比较两个版本号：a<b 返回 -1，相等 0，a>b 返回 1。
//
// 规则与 semver 一致到一个够用的程度：
//   - 段数不同时短的补 0（"2.5" == "2.5.0"）
//   - 数字段按数值比（"2.10.0" > "2.9.0"）
//   - 数字段 > 非数字段
//   - 主版本相同时，正式版 > 预发布版（"1.0.0" > "1.0.0-rc1"）
func Compare(a, b string) int {
	ac, ap := parseVersion(a)
	bc, bp := parseVersion(b)

	n := len(ac)
	if len(bc) > n {
		n = len(bc)
	}
	for i := 0; i < n; i++ {
		x, y := "0", "0"
		if i < len(ac) {
			x = ac[i]
		}
		if i < len(bc) {
			y = bc[i]
		}
		if c := comparePart(x, y); c != 0 {
			return c
		}
	}
	switch {
	case ap == bp:
		return 0
	case ap == "":
		return 1 // 正式版比同号预发布版新
	case bp == "":
		return -1
	}
	return comparePart(ap, bp)
}

// comparePart 比两个段：都是数字按数值，否则按字典序；数字段一律大于非数字段。
//
// 数字段不用 strconv.Atoi：超长数字（"999999999999999999999"）会溢出成错误，
// 那时如果把「解析失败」当成非数字段处理，就会得出「比 2 小」的荒谬结论。
// 这里按「去前导零 → 先比长度、再比字典序」比较，任意长度都正确。
func comparePart(x, y string) int {
	if x == y {
		return 0
	}
	xn, xNumeric := numericPart(x)
	yn, yNumeric := numericPart(y)
	switch {
	case xNumeric && yNumeric:
		return compareNumeric(xn, yn)
	case xNumeric:
		return 1
	case yNumeric:
		return -1
	}
	if x < y {
		return -1
	}
	return 1
}

// numericPart 判断一段是否全是数字，返回去掉前导零后的规范形式。
func numericPart(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return "", false
		}
	}
	trimmed := strings.TrimLeft(s, "0")
	if trimmed == "" {
		return "0", true
	}
	return trimmed, true
}

// compareNumeric 比较两个「去前导零的纯数字串」。
func compareNumeric(x, y string) int {
	if len(x) != len(y) {
		if len(x) < len(y) {
			return -1
		}
		return 1
	}
	if x < y {
		return -1
	}
	return 1
}
