package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mustParseModule 解析源码，失败直接终止当前测试。
func mustParseModule(t *testing.T, src string) map[string]any {
	t.Helper()
	m, err := ParseModule(src)
	if err != nil {
		t.Fatalf("ParseModule 失败：%v", err)
	}
	return m
}

// mustReadFixture 读取仓库里真实的 data/raw 模块原文。
func mustReadFixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "..", "data", "raw", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 fixture %s 失败：%v", path, err)
	}
	return string(raw)
}

func wantMap(t *testing.T, v any, path string) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%s 应为 map[string]any，实际是 %T（%v）", path, v, v)
	}
	return m
}

func wantArray(t *testing.T, v any, path string) []any {
	t.Helper()
	a, ok := v.([]any)
	if !ok {
		t.Fatalf("%s 应为 []any，实际是 %T（%v）", path, v, v)
	}
	return a
}

func wantString(t *testing.T, v any, path string) string {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("%s 应为 string，实际是 %T（%v）", path, v, v)
	}
	return s
}

func wantNumber(t *testing.T, v any, path string) float64 {
	t.Helper()
	n, ok := v.(float64)
	if !ok {
		t.Fatalf("%s 应为 float64，实际是 %T（%v）", path, v, v)
	}
	return n
}

func wantBool(t *testing.T, v any, path string) bool {
	t.Helper()
	b, ok := v.(bool)
	if !ok {
		t.Fatalf("%s 应为 bool，实际是 %T（%v）", path, v, v)
	}
	return b
}

// 内联样例：字符串、数字、布尔、嵌套表、数组、简单算术、重复键。
func TestParseNestedTable(t *testing.T) {
	src := `return {
	Name = "Ash Prime",
	["Ducats"] = 45,
	Vaulted = false,
	Calc = 5 * 80,
	Dup = 1,
	Dup = 2,
	Nested = {
		Tier = "Lith",
		Parts = { "Blueprint", "Neuroptics" },
		Chance = 1.5,
	},
	Holes = { "a", nil, "c" },
	Numbered = { [2] = "b" },
	Empty = {},
	Negative = -7,
	Semicolon = 2;
}`
	m := mustParseModule(t, src)

	if got := wantString(t, m["Name"], "Name"); got != "Ash Prime" {
		t.Fatalf("Name = %q，想要 Ash Prime", got)
	}
	if got := wantNumber(t, m["Ducats"], "Ducats"); got != 45 {
		t.Fatalf("Ducats = %v，想要 45", got)
	}
	if got := wantBool(t, m["Vaulted"], "Vaulted"); got {
		t.Fatalf("Vaulted 应为 false")
	}
	if got := wantNumber(t, m["Calc"], "Calc"); got != 400 {
		t.Fatalf("Calc = %v，想要 5*80=400", got)
	}
	if got := wantNumber(t, m["Dup"], "Dup"); got != 2 {
		t.Fatalf("Dup = %v，重复键应取后出现的 2", got)
	}
	if got := wantNumber(t, m["Negative"], "Negative"); got != -7 {
		t.Fatalf("Negative = %v，想要 -7", got)
	}
	if got := wantNumber(t, m["Semicolon"], "Semicolon"); got != 2 {
		t.Fatalf("Semicolon = %v，想要 2", got)
	}

	nested := wantMap(t, m["Nested"], "Nested")
	if got := wantString(t, nested["Tier"], "Nested.Tier"); got != "Lith" {
		t.Fatalf("Nested.Tier = %q，想要 Lith", got)
	}
	if got := wantNumber(t, nested["Chance"], "Nested.Chance"); got != 1.5 {
		t.Fatalf("Nested.Chance = %v，想要 1.5", got)
	}
	parts := wantArray(t, nested["Parts"], "Nested.Parts")
	if len(parts) != 2 || wantString(t, parts[0], "Parts[0]") != "Blueprint" ||
		wantString(t, parts[1], "Parts[1]") != "Neuroptics" {
		t.Fatalf("Nested.Parts = %v，想要 [Blueprint Neuroptics]", parts)
	}

	holes := wantArray(t, m["Holes"], "Holes")
	if len(holes) != 3 || wantString(t, holes[0], "Holes[0]") != "a" || holes[1] != nil ||
		wantString(t, holes[2], "Holes[2]") != "c" {
		t.Fatalf("Holes = %v，想要 [a nil c]", holes)
	}

	numbered := wantArray(t, m["Numbered"], "Numbered")
	if len(numbered) != 2 || numbered[0] != nil || wantString(t, numbered[1], "Numbered[1]") != "b" {
		t.Fatalf("Numbered = %v，想要 [nil b]（Lua 下标 2 落在 Go 下标 1）", numbered)
	}

	if empty := wantMap(t, m["Empty"], "Empty"); len(empty) != 0 {
		t.Fatalf("Empty 应为空表，实际 %v", empty)
	}
}

// 字符串转义与长字符串。
func TestParseEscapedString(t *testing.T) {
	src := `return {
	Quotes = "a\"b\\c",
	Lines = "第一行\n第二行",
	Single = 'it\'s',
	Long = [[raw\path]],
}`
	m := mustParseModule(t, src)

	if got := wantString(t, m["Quotes"], "Quotes"); got != `a"b\c` {
		t.Fatalf("Quotes = %q，想要 a\\\"b\\\\c 解转义后的内容", got)
	}
	if got := wantString(t, m["Lines"], "Lines"); got != "第一行\n第二行" {
		t.Fatalf("Lines = %q，想要换行被转义成真实换行", got)
	}
	if got := wantString(t, m["Single"], "Single"); got != "it's" {
		t.Fatalf("Single = %q，想要 it's", got)
	}
	if got := wantString(t, m["Long"], "Long"); got != `raw\path` {
		t.Fatalf("Long = %q，想要长字符串原样内容 raw\\path", got)
	}
}

// 真实模块：void-data.lua 顶层最大的表是 RelicData（不是末尾 IIFE 里的 primeData）。
func TestParseRealModule(t *testing.T) {
	m := mustParseModule(t, mustReadFixture(t, "void-data.lua"))
	if len(m) < 700 {
		t.Fatalf("RelicData 顶层键只有 %d 个，期望 >= 700", len(m))
	}

	lith := wantMap(t, m["Lith A1"], "Lith A1")
	if got := wantString(t, lith["Tier"], "Lith A1.Tier"); got != "Lith" {
		t.Fatalf("Lith A1.Tier = %q，想要 Lith", got)
	}
	drops := wantArray(t, lith["Drops"], "Lith A1.Drops")
	if len(drops) == 0 {
		t.Fatal("Lith A1.Drops 不应为空")
	}
	first := wantMap(t, drops[0], "Lith A1.Drops[0]")
	if got := wantString(t, first["Item"], "Lith A1.Drops[0].Item"); got == "" {
		t.Fatal("Lith A1.Drops[0].Item 不应为空字符串")
	}
	if got := wantString(t, first["Rarity"], "Lith A1.Drops[0].Rarity"); got == "" {
		t.Fatal("Lith A1.Drops[0].Rarity 不应为空字符串")
	}

	// 固化「函数体里的表不参与选择」：void-data.lua 末尾的 IIFE 会构造
	// primeData，模块里所有 function 体内部的表都必须被跳过。RelicData 的键
	// 全部是遗物名（Tier + 编号），一旦混进别的表，下面这个检查会失败。
	for key := range m {
		if !strings.Contains(key, " ") {
			t.Fatalf("顶层键 %q 不像遗物名，疑似把函数体里的表当成了模块数据", key)
		}
	}
}

// 代码模块（真实 fixture）：顶层只有空表，函数体里倒有很多表，必须拒绝而不是
// 悄悄返回其中某一个。这是「函数体里的表要确定性跳过」的真实例子。
func TestParseSkipsFunctionBodies(t *testing.T) {
	src := mustReadFixture(t, "droptables-module.lua")
	m, err := ParseModule(src)
	if err == nil {
		t.Fatalf("droptables-module.lua 是代码模块，应返回错误，实际得到 %d 个键", len(m))
	}
	if !strings.Contains(err.Error(), "第 ") {
		t.Fatalf("错误信息应带行号：%v", err)
	}
	for _, leaked := range []string{"mData", "Relics", "itemTypeModuleMap"} {
		if m != nil {
			if _, ok := m[leaked]; ok {
				t.Fatalf("函数体内的表键 %q 泄漏到了模块顶层", leaked)
			}
		}
	}
}

// 合成样例：函数体里的表不能参与「最大顶层表」的挑选。
func TestParseSkipsFunctionBodyTables(t *testing.T) {
	src := `local data = { K = "v" }
local function helper()
	local inner = { A = 1, B = 2, C = 3 }
	return inner
end
return data
`
	m := mustParseModule(t, src)
	if len(m) != 1 || wantString(t, m["K"], "K") != "v" {
		t.Fatalf("应取顶层 data 表，实际 %v", m)
	}
}

// 有顶层 return 表字面量时优先用它，即使前面还有更大的表。
func TestParsePrefersReturnLiteral(t *testing.T) {
	src := `local Big = { A = 1, B = 2, C = 3 }
return { Small = true }
`
	m := mustParseModule(t, src)
	if len(m) != 1 {
		t.Fatalf("应取 return 表（1 个键），实际 %d 个：%v", len(m), m)
	}
	if !wantBool(t, m["Small"], "Small") {
		t.Fatalf("Small 应为 true")
	}
}

// HTML 页面必须报错，而不是解析出一张空表。
func TestParseRejectsHTML(t *testing.T) {
	cases := []string{
		"<!doctype html>\n<html><body>404</body></html>",
		"  \n<html>\n<body>Not Found</body>\n</html>\n",
	}
	for _, src := range cases {
		m, err := ParseModule(src)
		if err == nil {
			t.Fatalf("HTML 输入应报错，实际解析出 %v", m)
		}
		if !strings.Contains(err.Error(), "HTML") || !strings.Contains(err.Error(), "第 1 行") {
			t.Fatalf("错误信息应说明这是 HTML 并带行号：%v", err)
		}
	}
}

// 语法错误的行号要能指出出错位置。
func TestParseErrorLine(t *testing.T) {
	_, err := ParseModule("return {\n\tA = 1,\n\tB = ,\n}\n")
	if err == nil {
		t.Fatal("缺值语法应报错")
	}
	if !strings.Contains(err.Error(), "第 3 行") {
		t.Fatalf("错误信息应指向第 3 行：%v", err)
	}
}

// 混合表（同时有数组项与命名键）无法用约定的值类型表达，必须显式报错。
func TestParseRejectsMixedTable(t *testing.T) {
	_, err := ParseModule(`return { "a", b = 1 }`)
	if err == nil {
		t.Fatal("混合表应报错")
	}
	if !strings.Contains(err.Error(), "混合表") {
		t.Fatalf("错误信息应提到混合表：%v", err)
	}
}

// 空模块与没有任何数据表的模块都要给出中文错误。
func TestParseRejectsEmpty(t *testing.T) {
	if _, err := ParseModule("  \n\t "); err == nil {
		t.Fatal("空模块应报错")
	}
	if _, err := ParseModule("local p = {}\nreturn p\n"); err == nil {
		t.Fatal("没有非空数据表的模块应报错")
	}
}
