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

// 真实模块：void-data.lua 的 return 是 `{ RelicData = RelicData, PrimeData = PrimeData }`，
// 两个值都是裸标识符，必须解析成同名的顶层表赋值，结果恰好 2 个键（R13）。
//
// PrimeData 的顶层表字面量只有第 53 行的空表：真正的 Prime 物品表由第 30723 行的
// IIFE 在运行时构造，静态解析不可得。这里钉住它存在且为空，同时用 RelicData 的
// 全部键都是遗物名来证明 IIFE 里的表没有被当成顶层表混进来。
func TestParseRealModule(t *testing.T) {
	m := mustParseModule(t, mustReadFixture(t, "void-data.lua"))
	if len(m) != 2 {
		t.Fatalf("void-data.lua 应解析出 RelicData/PrimeData 2 个键，实际 %d 个", len(m))
	}

	relics := wantMap(t, m["RelicData"], "RelicData")
	if len(relics) != 800 {
		t.Fatalf("RelicData 顶层键 = %d，期望 800（与 TS parseRelics 一致）", len(relics))
	}
	prime := wantMap(t, m["PrimeData"], "PrimeData")
	if len(prime) != 0 {
		t.Fatalf("PrimeData 的静态表字面量应为空表，实际 %d 个键", len(prime))
	}

	lith := wantMap(t, relics["Lith A1"], "RelicData.Lith A1")
	if got := wantString(t, lith["Tier"], "RelicData.Lith A1.Tier"); got != "Lith" {
		t.Fatalf("Lith A1.Tier = %q，想要 Lith", got)
	}
	drops := wantArray(t, lith["Drops"], "RelicData.Lith A1.Drops")
	if len(drops) == 0 {
		t.Fatal("Lith A1.Drops 不应为空")
	}
	first := wantMap(t, drops[0], "RelicData.Lith A1.Drops[0]")
	if got := wantString(t, first["Item"], "Drops[0].Item"); got == "" {
		t.Fatal("Drops[0].Item 不应为空字符串")
	}
	if got := wantString(t, first["Rarity"], "Drops[0].Rarity"); got == "" {
		t.Fatal("Drops[0].Rarity 不应为空字符串")
	}

	// RelicData 的键全部是遗物名（Tier + 编号），一旦混进别的表（比如末尾 IIFE 里
	// 的 primeData 或函数体里的表），下面这个检查会失败。
	for key := range relics {
		if !strings.Contains(key, " ") {
			t.Fatalf("RelicData 键 %q 不像遗物名，疑似把函数体里的表当成了模块数据", key)
		}
	}
}

// 顶层 return 表里的裸标识符项：解析成同名的顶层表赋值（R13 形态一）。
func TestParseResolvesReturnLiteralIdentifiers(t *testing.T) {
	src := `local Relics = { LithA1 = { Tier = "Lith" } }
local Prime = { AshPrime = { Parts = {} } }
return { RelicData = Relics, PrimeData = Prime, Literal = "ok" }
`
	m := mustParseModule(t, src)
	if len(m) != 3 {
		t.Fatalf("应解析出 3 个键，实际 %d 个：%v", len(m), m)
	}
	relics := wantMap(t, m["RelicData"], "RelicData")
	lith := wantMap(t, relics["LithA1"], "RelicData.LithA1")
	if got := wantString(t, lith["Tier"], "RelicData.LithA1.Tier"); got != "Lith" {
		t.Fatalf("RelicData.LithA1.Tier = %q，想要 Lith", got)
	}
	prime := wantMap(t, m["PrimeData"], "PrimeData")
	if _, ok := prime["AshPrime"]; !ok {
		t.Fatalf("PrimeData 应解析出 AshPrime，实际 %v", prime)
	}
	if got := wantString(t, m["Literal"], "Literal"); got != "ok" {
		t.Fatalf("Literal = %q，想要 ok", got)
	}
}

// 顶层 `return 标识符`：查同名顶层表（R13 形态二）。
func TestParseResolvesReturnIdentifierName(t *testing.T) {
	src := `local DropData = { Containers = { Carrypod = { Link = "Zariman Ten Zero" } } }
return DropData
`
	m := mustParseModule(t, src)
	containers := wantMap(t, m["Containers"], "Containers")
	carrypod := wantMap(t, containers["Carrypod"], "Containers.Carrypod")
	if got := wantString(t, carrypod["Link"], "Containers.Carrypod.Link"); got != "Zariman Ten Zero" {
		t.Fatalf("Carrypod.Link = %q，想要 Zariman Ten Zero", got)
	}
}

// 同名表多次字面量赋值时，以 return 之前最后一次为准（RelicData 就是先空表后填表）。
func TestParseResolvesLastTableAssignment(t *testing.T) {
	src := `local Relics = { Old = true }
Relics = { LithA1 = { Tier = "Lith" } }
return Relics
`
	m := mustParseModule(t, src)
	if _, ok := m["Old"]; ok {
		t.Fatal("应取最后一次表赋值，不应保留首次赋值的 Old")
	}
	lith := wantMap(t, m["LithA1"], "LithA1")
	if got := wantString(t, lith["Tier"], "LithA1.Tier"); got != "Lith" {
		t.Fatalf("LithA1.Tier = %q，想要 Lith", got)
	}
}

// 两步都不中时必须报错（中文 + 行号），不许挑「最大的表」。
func TestParseRejectsNoReturnTable(t *testing.T) {
	cases := []struct{ name, src, wantLine string }{
		{"没有 return", "local X = { A = 1 }\n", "第 1 行"},
		{"return 未知标识符", "local X = { A = 1 }\nreturn Unknown\n", "第 2 行"},
		{"return 非表值", "local X = { A = 1 }\nreturn 42\n", "第 2 行"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseModule(tc.src)
			if err == nil {
				t.Fatalf("应报错，实际解析出 %v", m)
			}
			if !strings.Contains(err.Error(), "未找到可解析的 return 表") {
				t.Fatalf("错误信息应说明未找到可解析的 return 表：%v", err)
			}
			if !strings.Contains(err.Error(), tc.wantLine) {
				t.Fatalf("错误信息应带行号 %s：%v", tc.wantLine, err)
			}
		})
	}
}

// 代码模块（真实 fixture）：顶层只有 `local p = {}`，`return p` 按 R13 解析成
// 空表；函数体里倒有很多表（mData/Relics/itemTypeModuleMap 等），任何一个都不许
// 泄漏到顶层。这是「函数体里的表要确定性跳过」的真实例子。
func TestParseSkipsFunctionBodies(t *testing.T) {
	m := mustParseModule(t, mustReadFixture(t, "droptables-module.lua"))
	if len(m) != 0 {
		t.Fatalf("droptables-module.lua 顶层应只有空表 p，实际得到 %d 个键：%v", len(m), m)
	}
}

// 合成样例：函数体里的表不能参与解析（return 指向顶层 data）。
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

// 空模块与没有顶层 return 的模块都要给出中文错误。
func TestParseRejectsEmpty(t *testing.T) {
	if _, err := ParseModule("  \n\t "); err == nil {
		t.Fatal("空模块应报错")
	}
	// 有顶层表字面量但没有顶层 return：无法确定数据表，必须报错（R13）。
	if _, err := ParseModule("local X = { A = 1 }\n"); err == nil {
		t.Fatal("没有顶层 return 的模块应报错")
	}
}
