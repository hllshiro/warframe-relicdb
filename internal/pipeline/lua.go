// Package pipeline 承载从 wiki Lua 数据模块到数据集的三条离线管线。
package pipeline

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ParseModule 解析 wiki 的 Lua 数据模块，返回模块顶层的数据表。
//
// 取值约定（对齐 scripts/lib/lua-parse.ts 里的 LuaValue）：
//   - 字符串 → string；
//   - 数字 → float64（对应 TS 的 number，不保留整数类型，下游 JSON 形状依赖这一点）；
//   - true/false → bool；nil 直接省略（等价于 TS 里被 JSON.stringify 丢掉的 undefined）；
//   - 纯数组表 → []any，元素按 Lua 下标放好，洞里是 nil；
//   - 纯命名表与空表 → map[string]any；
//   - 同时有数组项和命名键的混合表 → 返回错误：接口约定的值类型表达不了它，
//     宁可显式失败也不静默丢数据（仓库里的真实模块没有这种表）。
//
// 模块顶层表的确定顺序：
//  1. 顶层第一个可解析的 `return { ... }` 字面量（Module:Warframes/data 这类
//     版本模块就是这种形状，对应 TS 的 parseLuaReturn）；
//  2. 否则优先取「被顶层 return 语句引用的标识符」所赋的表字面量（`return DropData`
//     指向 `local DropData = {...}`；void-data.lua 的 `return { RelicData = RelicData,
//     PrimeData = PrimeData }` 也能认出 RelicData）。这类候选有多个时取最大的；
//  3. 没有这种引用时，退化为取顶层最大的非空表字面量（并列取最早出现的）。
//
// 只扫描 function/if/do/repeat 块之外的顶层语句：函数体里的表一律不参与选择
// （void-data.lua 末尾 IIFE 里的 `local primeData` 就是真实例子，见测试
// TestParseRealModule 与 TestParseSkipsFunctionBodies）。代码模块（如
// droptables-module.lua，顶层只有空表 `local p = {}`）会返回错误。
func ParseModule(src string) (map[string]any, error) {
	if strings.TrimSpace(src) == "" {
		return nil, fmt.Errorf("模块为空（第 1 行）")
	}
	if trimmed := strings.TrimLeft(src, " \t\r\n\ufeff"); strings.HasPrefix(trimmed, "<") {
		return nil, fmt.Errorf("这看起来是 HTML 页面，不是 Lua 模块（第 1 行，附近：%s）",
			snippet(src, len(src)-len(trimmed), 70))
	}

	scan := scanModuleTopLevel(src)

	// 1. 顶层 return 表字面量优先。
	var returnErr error
	if scan.returnAt >= 0 {
		p := &luaParser{src: src, i: scan.returnAt}
		v, err := p.table()
		if err == nil {
			if m, ok := v.(map[string]any); ok {
				return m, nil
			}
			return nil, fmt.Errorf("模块顶层表是数组而不是字符串键表（第 %d 行）",
				lineAt(src, scan.returnAt))
		}
		returnErr = err
	}

	// 2. 退化为「顶层数据表」：优先被顶层 return 引用的表，其次取最大的非空表。
	returned := make(map[string]bool, len(scan.returnedNames))
	for _, name := range scan.returnedNames {
		returned[name] = true
	}

	var best any
	bestSize := -1
	bestAt := 0
	var preferred any
	preferredSize := -1
	preferredAt := 0
	firstCandidateLine := 0
	var lastErr error
	for _, cand := range scan.candidates {
		if firstCandidateLine == 0 {
			firstCandidateLine = lineAt(src, cand.at)
		}
		p := &luaParser{src: src, i: cand.at}
		v, err := p.table()
		if err != nil {
			lastErr = err
			continue
		}
		size := tableSize(v)
		if size > bestSize {
			best, bestSize, bestAt = v, size, cand.at
		}
		if cand.name != "" && returned[cand.name] && size > preferredSize {
			preferred, preferredSize, preferredAt = v, size, cand.at
		}
	}
	if preferredSize > 0 {
		best, bestSize, bestAt = preferred, preferredSize, preferredAt
	}
	if bestSize > 0 {
		if m, ok := best.(map[string]any); ok {
			return m, nil
		}
		return nil, fmt.Errorf("模块顶层表是数组而不是字符串键表（第 %d 行）",
			lineAt(src, bestAt))
	}

	// 3. 什么也没找到：把最可能的原因说清楚。
	var b strings.Builder
	if firstCandidateLine > 0 {
		fmt.Fprintf(&b, "找不到模块数据表：顶层共 %d 个表字面量，没有可用的非空数据表（第一个在第 %d 行）",
			len(scan.candidates), firstCandidateLine)
	} else {
		b.WriteString("找不到模块数据表：顶层没有任何表字面量（第 1 行）")
	}
	if scan.hasFunction {
		b.WriteString("；模块里有顶层函数定义，疑似代码模块")
	}
	if lastErr != nil {
		fmt.Fprintf(&b, "；最后一次解析错误：%v", lastErr)
	}
	if returnErr != nil {
		fmt.Fprintf(&b, "；return 表解析失败：%v", returnErr)
	}
	return nil, fmt.Errorf("%s", b.String())
}

// tableCandidate 是一个顶层表字面量：at 是 `{` 的字节下标，name 是它被赋给的
// 标识符（`local Foo = {` 或 `Foo = {`），识别不出来时为空。
type tableCandidate struct {
	at   int
	name string
}

// moduleScan 是从源码里扫出的顶层表字面量信息。
type moduleScan struct {
	// candidates 是顶层（不在 function/if/do/repeat 块里、也不在别的表里）的表字面量。
	candidates []tableCandidate
	// returnAt 是顶层 `return {` 里 `{` 的字节下标，-1 表示没有。
	returnAt int
	// returnedNames 是顶层 return 语句里出现的标识符（`return Foo` 或
	// `return { Foo = Foo, ... }`），用来在多个候选表里锁定真正的数据表。
	returnedNames []string
	// hasFunction 表示顶层出现过 function 定义，用来在报错时提示「疑似代码模块」。
	hasFunction bool
}

// scanModuleTopLevel 扫一遍源码，记录顶层表字面量、赋值目标与 return 引用。
//
// 只做粗粒度的深度计数：function/if/do/repeat 让深度 +1，end/until 让它 -1；
// 花括号同样计入深度（`{` +1、`}` -1），这样只有真正位于最外层的表字面量才会
// 成为候选，表内部的嵌套表不会。不数 for/while，因为它们一定跟着一个 do，数 do
// 就够；elseif/else/then 不开块。
// 字符串、长字符串、-- 行注释与 --[[...]] 长注释都跳过，避免把里面的关键字
// 当成代码。遇到未闭合的字符串/长括号时按读到文件尾处理，真正的语法错误交给
// 递归下降解析器报（它带行号）。
func scanModuleTopLevel(src string) moduleScan {
	sc := moduleScan{returnAt: -1}
	nameAt := map[int]string{}
	depth := 0
	for i := 0; i < len(src); {
		c := src[i]
		if c == '-' && i+1 < len(src) && src[i+1] == '-' {
			if i+2 < len(src) && src[i+2] == '[' {
				if _, end, ok := longBracketAt(src, i+2); ok {
					i = end
					continue
				}
			}
			nl := strings.IndexByte(src[i:], '\n')
			if nl < 0 {
				break
			}
			i += nl
			continue
		}
		if c == '"' || c == '\'' {
			i = skipQuoted(src, i)
			continue
		}
		if c == '[' {
			if _, end, ok := longBracketAt(src, i); ok {
				i = end
				continue
			}
			i++
			continue
		}
		if isIdentStart(c) {
			start := i
			for i < len(src) && isIdentPart(src[i]) {
				i++
			}
			name := src[start:i]
			switch name {
			case "function":
				if depth == 0 {
					sc.hasFunction = true
				}
				depth++
			case "if", "do", "repeat":
				depth++
			case "end", "until":
				if depth > 0 {
					depth--
				}
			case "return":
				if depth == 0 && sc.returnAt < 0 && sc.returnedNames == nil {
					j := skipSpaceAndComments(src, i)
					if j < len(src) && src[j] == '{' {
						sc.returnAt = j
					}
					sc.returnedNames = collectReturnNames(src, i)
				}
			default:
				// 顶层 `local Foo = {` / `Foo = {`：把赋值目标记到那个 `{` 上。
				if depth == 0 {
					j := skipSpaceAndComments(src, i)
					if j+1 < len(src) && src[j] == '=' && src[j+1] != '=' {
						k := skipSpaceAndComments(src, j+1)
						if k < len(src) && src[k] == '{' {
							nameAt[k] = name
						}
					}
				}
			}
			continue
		}
		if c == '{' {
			// 只有最外层（不在任何代码块、也不在别的表里）的 `{` 才是模块表候选；
			// 遇到它之后深度 +1，于是它内部的嵌套表不会再被当成顶层表。
			if depth == 0 {
				sc.candidates = append(sc.candidates, tableCandidate{at: i, name: nameAt[i]})
			}
			depth++
			i++
			continue
		}
		if c == '}' {
			if depth > 0 {
				depth--
			}
			i++
			continue
		}
		i++
	}
	return sc
}

// collectReturnNames 从 `return` 关键字之后开始，收集这条 return 语句里出现的
// 标识符。`return { Foo = Foo }` 会收集到表内的键和值；`return DropData` 只收集
// 到行尾之前的标识符。这些名字用来判断哪个顶层表才是模块的数据表。
func collectReturnNames(src string, from int) []string {
	j := skipSpaceAndComments(src, from)
	if j < len(src) && src[j] == '{' {
		var names []string
		depth := 0
		for i := j; i < len(src); {
			c := src[i]
			if c == '-' && i+1 < len(src) && src[i+1] == '-' {
				if i+2 < len(src) && src[i+2] == '[' {
					if _, end, ok := longBracketAt(src, i+2); ok {
						i = end
						continue
					}
				}
				nl := strings.IndexByte(src[i:], '\n')
				if nl < 0 {
					return names
				}
				i += nl
				continue
			}
			if c == '"' || c == '\'' {
				i = skipQuoted(src, i)
				continue
			}
			if c == '[' {
				if _, end, ok := longBracketAt(src, i); ok {
					i = end
					continue
				}
				i++
				continue
			}
			if isIdentStart(c) {
				start := i
				for i < len(src) && isIdentPart(src[i]) {
					i++
				}
				names = append(names, src[start:i])
				continue
			}
			if c == '{' {
				depth++
			}
			if c == '}' {
				depth--
				if depth == 0 {
					return names
				}
			}
			i++
		}
		return names
	}

	end := strings.IndexByte(src[from:], '\n')
	if end < 0 {
		end = len(src)
	} else {
		end += from
	}
	var names []string
	for i := from; i < end; i++ {
		if isIdentStart(src[i]) {
			start := i
			for i < end && isIdentPart(src[i]) {
				i++
			}
			names = append(names, src[start:i])
			continue
		}
		if src[i] == '"' || src[i] == '\'' {
			i = skipQuoted(src, i) - 1
		}
	}
	return names
}

// tableSize 用来比较候选表的大小：命名键数或数组长度。
func tableSize(v any) int {
	switch t := v.(type) {
	case map[string]any:
		return len(t)
	case []any:
		return len(t)
	}
	return 0
}

// luaParser 是一个只认表字面量所需子集的递归下降解析器。
type luaParser struct {
	src string
	i   int
}

// runtimeCalls 是 TS 版 RUNTIME_ERRORS 的移植：出现这些调用说明不是纯字面量。
var runtimeCalls = map[string]bool{
	"getfenv":        true,
	"setfenv":        true,
	"require":        true,
	"dofile":         true,
	"loadstring":     true,
	"collectgarbage": true,
	"load":           true,
}

// err 构造带行号、位置和上下文的中文错误。上下文取该行开头 70 个字符，
// 连续空白折叠成一个空格。
func (p *luaParser) err(format string, args ...any) error {
	at := p.i
	if at < 0 {
		at = 0
	}
	if at > len(p.src) {
		at = len(p.src)
	}
	from := strings.LastIndexByte(p.src[:at], '\n') + 1
	return fmt.Errorf("%s（第 %d 行，位置 %d 附近：%s）",
		fmt.Sprintf(format, args...), lineAt(p.src, at), at, snippet(p.src, from, 70))
}

// ws 跳过空白与注释。
func (p *luaParser) ws() {
	for p.i < len(p.src) {
		switch p.src[p.i] {
		case ' ', '\t', '\r', '\n':
			p.i++
			continue
		}
		if p.src[p.i] == '-' && p.i+1 < len(p.src) && p.src[p.i+1] == '-' {
			if p.i+2 < len(p.src) && p.src[p.i+2] == '[' {
				if _, end, ok := longBracketAt(p.src, p.i+2); ok {
					p.i = end
					continue
				}
			}
			nl := strings.IndexByte(p.src[p.i:], '\n')
			if nl < 0 {
				p.i = len(p.src)
			} else {
				p.i += nl
			}
			continue
		}
		return
	}
}

// value 解析一个值，并处理简单的二元算术（+ - * / % ^）。
// drops-data.lua 里真实出现过 `5 * 80`，所以不能省。
func (p *luaParser) value() (any, error) {
	v, err := p.primary()
	if err != nil {
		return nil, err
	}
	for {
		p.ws()
		if p.i >= len(p.src) {
			return v, nil
		}
		op := p.src[p.i]
		if op != '+' && op != '-' && op != '*' && op != '/' && op != '%' && op != '^' {
			return v, nil
		}
		p.i++
		rhs, err := p.primary()
		if err != nil {
			return nil, err
		}
		a, ok := v.(float64)
		if !ok {
			return nil, p.err("算术运算 %c 的左边不是数字", op)
		}
		b, ok := rhs.(float64)
		if !ok {
			return nil, p.err("算术运算 %c 的右边不是数字", op)
		}
		switch op {
		case '+':
			v = a + b
		case '-':
			v = a - b
		case '*':
			v = a * b
		case '/':
			v = a / b
		case '%':
			v = math.Mod(a, b)
		case '^':
			v = math.Pow(a, b)
		}
	}
}

// primary 解析原子值：括号表达式、表、字符串、长字符串、数字、布尔、nil、math 常量。
func (p *luaParser) primary() (any, error) {
	p.ws()
	if p.i >= len(p.src) {
		return nil, p.err("无法解析的值：模块意外结束")
	}
	c := p.src[p.i]
	switch {
	case c == '(':
		p.i++
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		p.ws()
		if p.i >= len(p.src) || p.src[p.i] != ')' {
			return nil, p.err("括号未闭合")
		}
		p.i++
		return v, nil
	case c == '{':
		return p.table()
	case c == '"' || c == '\'':
		return p.readString()
	case c == '[':
		if v, end, ok := longBracketAt(p.src, p.i); ok {
			p.i = end
			return v, nil
		}
		return nil, p.err("意外的 [")
	case c == '-' || (c >= '0' && c <= '9'):
		return p.readNumber()
	case c == '.':
		if strings.HasPrefix(p.src[p.i:], "...") {
			return nil, p.err("不支持 ...")
		}
	}

	name := p.readName()
	switch name {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "nil":
		return nil, nil
	}
	if name == "math" {
		p.ws()
		if p.i < len(p.src) && p.src[p.i] == '.' {
			p.i++
			switch member := p.readName(); member {
			case "huge":
				return math.Inf(1), nil
			case "pi":
				return math.Pi, nil
			default:
				return float64(0), nil
			}
		}
	}
	if name == "" {
		return nil, p.err("无法解析的值：%s", snippet(p.src, p.i, 20))
	}
	if runtimeCalls[name] {
		return nil, p.err("遇到运行时调用 %s，说明这不是纯字面量", name)
	}
	return nil, p.err("遇到标识符 %s（只支持字面量）", name)
}

// table 解析 `{ ... }`。数组键/裸值进数组部分，其余键进 map；
// 只有一边非空时返回 []any 或 map[string]any，两边都有则报「混合表」。
func (p *luaParser) table() (any, error) {
	p.i++ // 跳过 '{'
	var arr []any
	arrLen := 0
	named := map[string]any{}
	arrIdx := 0 // 下一个裸数组项的下标（0 基）
	for {
		p.ws()
		if p.i >= len(p.src) {
			return nil, p.err("表未闭合")
		}
		c := p.src[p.i]
		if c == '}' {
			p.i++
			break
		}
		if c == ',' || c == ';' {
			p.i++
			continue
		}
		if c == '[' {
			// 长字符串键：[ [[abc]] ] = value
			if key, end, ok := longBracketAt(p.src, p.i); ok {
				p.i = end
				p.ws()
				if p.i >= len(p.src) || p.src[p.i] != ']' {
					return nil, p.err("长字符串键格式错误")
				}
				p.i++
				p.ws()
				if err := p.expect('='); err != nil {
					return nil, err
				}
				v, err := p.value()
				if err != nil {
					return nil, err
				}
				if v != nil {
					named[key] = v
				}
				continue
			}
			p.i++
			key, err := p.value()
			if err != nil {
				return nil, err
			}
			p.ws()
			if p.i >= len(p.src) || p.src[p.i] != ']' {
				return nil, p.err("键未闭合")
			}
			p.i++
			p.ws()
			if err := p.expect('='); err != nil {
				return nil, err
			}
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			if n, ok := key.(float64); ok && n >= 1 && n == math.Trunc(n) && n <= 1e9 {
				if v == nil {
					// 值为 nil 的数字键按命名键处理（TS 版也是 fallback 到 obj[String(key)]）。
					continue
				}
				idx := int(n)
				for len(arr) < idx {
					arr = append(arr, nil)
				}
				arr[idx-1] = v
				if idx > arrLen {
					arrLen = idx
				}
				continue
			}
			ks, ok := tableKeyString(key)
			if !ok {
				return nil, p.err("不支持的表键类型（只支持字符串和数字键）")
			}
			if v != nil {
				named[ks] = v
			}
			continue
		}

		// name = value；名字也可能是裸值（数组里的 true/false/nil 等）。
		save := p.i
		fieldName := ""
		isField := false
		if isIdentStart(p.src[p.i]) {
			fieldName = p.readName()
			after := p.i
			p.ws()
			if p.i < len(p.src) && p.src[p.i] == '=' &&
				(p.i+1 >= len(p.src) || p.src[p.i+1] != '=') {
				p.i++
				isField = true
			} else {
				p.i = after
			}
		}
		if isField {
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			if v != nil {
				named[fieldName] = v
			}
			continue
		}

		p.i = save
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		if v != nil {
			for len(arr) <= arrIdx {
				arr = append(arr, nil)
			}
			arr[arrIdx] = v
			arrLen = arrIdx + 1
		}
		arrIdx++
	}

	switch {
	case arrLen == 0 && len(named) == 0:
		return map[string]any{}, nil
	case len(named) == 0:
		return arr, nil
	case arrLen == 0:
		return named, nil
	default:
		return nil, p.err("表同时有数组项和命名键（混合表），暂不支持")
	}
}

// tableKeyString 返回非数字键的字符串形式。数字键由调用方先处理。
func tableKeyString(key any) (string, bool) {
	switch k := key.(type) {
	case string:
		return k, true
	case float64:
		return strconv.FormatFloat(k, 'f', -1, 64), true
	}
	return "", false
}

// expect 要求下一个字符是 ch。
func (p *luaParser) expect(ch byte) error {
	if p.i >= len(p.src) || p.src[p.i] != ch {
		return p.err("期望 %c", ch)
	}
	p.i++
	return nil
}

// readString 读单/双引号字符串，转义规则与 TS 版 readString 一致。
func (p *luaParser) readString() (string, error) {
	q := p.src[p.i]
	p.i++
	var b strings.Builder
	for {
		if p.i >= len(p.src) {
			return "", p.err("字符串未闭合")
		}
		c := p.src[p.i]
		p.i++
		if c == q {
			return b.String(), nil
		}
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		if p.i >= len(p.src) {
			return "", p.err("字符串未闭合")
		}
		e := p.src[p.i]
		p.i++
		switch e {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '\\':
			b.WriteByte('\\')
		case '"':
			b.WriteByte('"')
		case '\'':
			b.WriteByte('\'')
		case '\n':
			b.WriteByte('\n')
		default:
			if e >= '0' && e <= '9' {
				// \ddd 十进制转义，最多三位。
				num := []byte{e}
				for len(num) < 3 && p.i < len(p.src) && p.src[p.i] >= '0' && p.src[p.i] <= '9' {
					num = append(num, p.src[p.i])
					p.i++
				}
				n, err := strconv.Atoi(string(num))
				if err != nil {
					return "", p.err("非法转义 \\%s", string(num))
				}
				b.WriteRune(rune(n))
			} else {
				b.WriteByte(e)
			}
		}
	}
}

// readNumber 读可选负号、整数、小数与指数部分。
func (p *luaParser) readNumber() (float64, error) {
	start := p.i
	if p.i < len(p.src) && p.src[p.i] == '-' {
		p.i++
	}
	for p.i < len(p.src) && p.src[p.i] >= '0' && p.src[p.i] <= '9' {
		p.i++
	}
	if p.i < len(p.src) && p.src[p.i] == '.' {
		p.i++
		for p.i < len(p.src) && p.src[p.i] >= '0' && p.src[p.i] <= '9' {
			p.i++
		}
	}
	if p.i < len(p.src) && (p.src[p.i] == 'e' || p.src[p.i] == 'E') {
		p.i++
		if p.i < len(p.src) && (p.src[p.i] == '+' || p.src[p.i] == '-') {
			p.i++
		}
		for p.i < len(p.src) && p.src[p.i] >= '0' && p.src[p.i] <= '9' {
			p.i++
		}
	}
	text := p.src[start:p.i]
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, p.err("数字格式错误：%q", text)
	}
	return n, nil
}

// readName 读 [A-Za-z0-9_]*（与 TS 版一致，不做首字符校验）。
func (p *luaParser) readName() string {
	start := p.i
	for p.i < len(p.src) && isIdentPart(p.src[p.i]) {
		p.i++
	}
	return p.src[start:p.i]
}

// longBracketAt 识别 [[...]] / [==[...]==] 长括号，返回内容与结束位置。
func longBracketAt(src string, at int) (value string, end int, ok bool) {
	if at >= len(src) || src[at] != '[' {
		return "", 0, false
	}
	k := at + 1
	level := 0
	for k < len(src) && src[k] == '=' {
		level++
		k++
	}
	if k >= len(src) || src[k] != '[' {
		return "", 0, false
	}
	close := "]" + strings.Repeat("=", level) + "]"
	j := strings.Index(src[k+1:], close)
	if j < 0 {
		return "", 0, false
	}
	j += k + 1
	return src[k+1 : j], j + len(close), true
}

// skipQuoted 从引号位置跳到闭合引号之后；未闭合则返回文件尾。
func skipQuoted(src string, at int) int {
	q := src[at]
	i := at + 1
	for i < len(src) {
		if src[i] == '\\' {
			i += 2
			continue
		}
		if src[i] == q {
			return i + 1
		}
		i++
	}
	return len(src)
}

// skipSpaceAndComments 跳过空白与注释，用来判断 return 后面是不是表字面量。
func skipSpaceAndComments(src string, i int) int {
	for i < len(src) {
		switch src[i] {
		case ' ', '\t', '\r', '\n':
			i++
			continue
		}
		if src[i] == '-' && i+1 < len(src) && src[i+1] == '-' {
			if i+2 < len(src) && src[i+2] == '[' {
				if _, end, ok := longBracketAt(src, i+2); ok {
					i = end
					continue
				}
			}
			nl := strings.IndexByte(src[i:], '\n')
			if nl < 0 {
				return len(src)
			}
			i += nl
			continue
		}
		return i
	}
	return i
}

// lineAt 返回字节下标 at 所在的行号（1 基）。
func lineAt(src string, at int) int {
	if at < 0 {
		at = 0
	}
	if at > len(src) {
		at = len(src)
	}
	return 1 + strings.Count(src[:at], "\n")
}

// snippet 截取 src[from:from+n]，把连续空白折叠成一个空格。
func snippet(src string, from, n int) string {
	if from < 0 {
		from = 0
	}
	if from > len(src) {
		from = len(src)
	}
	end := from + n
	if end > len(src) {
		end = len(src)
	}
	var b strings.Builder
	space := false
	for _, r := range src[from:end] {
		switch r {
		case ' ', '\t', '\r', '\n':
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}
