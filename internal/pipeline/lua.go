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
// 取值约定（对齐 v1 `scripts/lib/lua-parse.ts` 的 LuaValue，该文件已随 2.0.0 删除）：
//   - 字符串 → string；
//   - 数字 → float64（对应 TS 的 number，不保留整数类型，下游 JSON 形状依赖这一点）；
//   - true/false → bool；nil 直接省略（等价于 TS 里被 JSON.stringify 丢掉的 undefined）；
//   - 纯数组表 → []any，元素按 Lua 下标放好，洞里是 nil；
//   - 纯命名表与空表 → map[string]any；
//   - 同时有数组项和命名键的混合表 → 返回错误：接口约定的值类型表达不了它，
//     宁可显式失败也不静默丢数据（仓库里的真实模块没有这种表）。
//
// 模块顶层表只认顶层 return 的两种形态（控制方裁定 R13）：
//  1. `return { ... }` 表字面量；表项的值若是裸标识符，会去同文件的顶层表
//     字面量赋值里查同名表（void-data.lua 的 `return { RelicData = RelicData,
//     PrimeData = PrimeData }` 就是这种形态，结果应是 2 个键）；
//  2. `return 标识符`；同样查顶层表字面量赋值（`return DropData` → 第 1 行的
//     `local DropData = {...}`）。
//
// 两者都不中就直接报错，不再「挑一个最大的顶层表」：那种猜测对今天的文件恰好
// 能跑对，却不可证伪，以后模块多出一个大表就会静默换错对象。只扫描
// function/if/do/repeat 块之外的顶层语句：函数体里的表一律不参与（void-data.lua
// 末尾 IIFE 里的 `local primeData`、droptables-module.lua 函数体里的大量表都是
// 真实例子，见测试 TestParseRealModule 与 TestParseSkipsFunctionBodies）。
func ParseModule(src string) (map[string]any, error) {
	if strings.TrimSpace(src) == "" {
		return nil, fmt.Errorf("模块为空（第 1 行）")
	}
	if trimmed := strings.TrimLeft(src, " \t\r\n\ufeff"); strings.HasPrefix(trimmed, "<") {
		return nil, fmt.Errorf("这看起来是 HTML 页面，不是 Lua 模块（第 1 行，附近：%s）",
			snippet(src, len(src)-len(trimmed), 70))
	}

	scan := scanModuleTopLevel(src)
	if !scan.hasReturn {
		return nil, fmt.Errorf("未找到可解析的 return 表：模块里没有顶层 return 语句（第 1 行）")
	}
	returnLine := lineAt(src, scan.returnStart)

	// 形态一：顶层 `return { ... }` 字面量。表项里的裸标识符去顶层表赋值里查。
	if scan.returnAt >= 0 {
		resolve := func(name string) (any, bool, error) {
			at, ok := scan.lastTableAssignment(name, scan.returnStart)
			if !ok {
				return nil, false, nil
			}
			p := &luaParser{src: src, i: at}
			v, err := p.table()
			if err != nil {
				return nil, true, fmt.Errorf("解析 %s 的顶层表赋值失败：%w", name, err)
			}
			return v, true, nil
		}
		p := &luaParser{src: src, i: scan.returnAt, resolve: resolve}
		v, err := p.table()
		if err != nil {
			return nil, fmt.Errorf("未找到可解析的 return 表（return 在第 %d 行）：%w", returnLine, err)
		}
		return topLevelMap(src, scan.returnAt, v)
	}

	// 形态二：顶层 `return 标识符`，查同名的顶层表字面量赋值。
	if scan.returnName != "" {
		at, ok := scan.lastTableAssignment(scan.returnName, scan.returnStart)
		if !ok {
			return nil, fmt.Errorf("未找到可解析的 return 表（return 在第 %d 行）：顶层没有名为 %s 的表字面量赋值",
				returnLine, scan.returnName)
		}
		p := &luaParser{src: src, i: at}
		v, err := p.table()
		if err != nil {
			return nil, fmt.Errorf("未找到可解析的 return 表（return 在第 %d 行）：%w", returnLine, err)
		}
		return topLevelMap(src, at, v)
	}

	return nil, fmt.Errorf("未找到可解析的 return 表（return 在第 %d 行）：return 后面只支持表字面量或顶层表赋值的标识符",
		returnLine)
}

// topLevelMap 把解析结果收成 map；数组表说明模块形状不对，给出带行号的错误。
func topLevelMap(src string, at int, v any) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("模块顶层表是数组而不是字符串键表（第 %d 行）", lineAt(src, at))
	}
	return m, nil
}

// moduleScan 是从源码里扫出的顶层 return 与表字面量赋值信息。
type moduleScan struct {
	// hasReturn 表示出现过顶层 return 语句。
	hasReturn bool
	// returnStart 是顶层 return 关键字的字节下标。
	returnStart int
	// returnAt 是顶层 `return {` 里 `{` 的字节下标，-1 表示 return 后面不是表字面量。
	returnAt int
	// returnName 是顶层 `return 标识符` 里的标识符，空串表示不是这种形态。
	returnName string
	// assignments 记录顶层表字面量赋值：标识符 → 按出现顺序排列的 `{` 字节下标。
	// `local Foo = {}` 与 `Foo = {...}` 都算；同名多次赋值时以后面的为准
	// （void-data.lua 的 RelicData 就是先 `local RelicData = {}`、再在 83 行填表）。
	assignments map[string][]int
}

// lastTableAssignment 返回 before 之前最后一次把 name 赋成表字面量的 `{` 下标。
func (sc moduleScan) lastTableAssignment(name string, before int) (int, bool) {
	at := -1
	for _, cand := range sc.assignments[name] {
		if cand < before {
			at = cand
		}
	}
	return at, at >= 0
}

// scanModuleTopLevel 扫一遍源码，记录顶层的 return 语句与表字面量赋值。
//
// 只做粗粒度的深度计数：function/if/do/repeat 让深度 +1，end/until 让它 -1；
// 花括号同样计入深度（`{` +1、`}` -1），这样嵌套在表里的 `{` 不会被误认为顶层
// 赋值。不数 for/while，因为它们一定跟着一个 do，数 do 就够；elseif/else/then
// 不开块。字符串、长字符串、-- 行注释与 --[[...]] 长注释都跳过，避免把里面的
// 关键字当成代码。
func scanModuleTopLevel(src string) moduleScan {
	sc := moduleScan{returnAt: -1, assignments: map[string][]int{}}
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
				depth++
			case "if", "do", "repeat":
				depth++
			case "end", "until":
				if depth > 0 {
					depth--
				}
			case "return":
				if depth == 0 && !sc.hasReturn {
					sc.hasReturn = true
					sc.returnStart = start
					j := skipSpaceAndComments(src, i)
					if j < len(src) && src[j] == '{' {
						sc.returnAt = j
					} else if j < len(src) && isIdentStart(src[j]) {
						k := j
						for k < len(src) && isIdentPart(src[k]) {
							k++
						}
						sc.returnName = src[j:k]
					}
				}
			default:
				// 顶层 `local Foo = {` / `Foo = {`：记录赋值目标与 `{` 的位置。
				if depth == 0 {
					j := skipSpaceAndComments(src, i)
					if j+1 < len(src) && src[j] == '=' && src[j+1] != '=' {
						k := skipSpaceAndComments(src, j+1)
						if k < len(src) && src[k] == '{' {
							sc.assignments[name] = append(sc.assignments[name], k)
						}
					}
				}
			}
			continue
		}
		if c == '{' {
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

// luaParser 是一个只认表字面量所需子集的递归下降解析器。
type luaParser struct {
	src string
	i   int
	// depth 是当前表嵌套深度：直接写在 return 表里的值 depth == 1。
	depth int
	// resolve 只在解析顶层 return 表字面量时设置：把裸标识符解析成同名的
	// 顶层表字面量赋值；nil 表示不解析裸标识符。
	resolve func(name string) (any, bool, error)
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
		// 有意偏离 TS（不是待修 bug）：v1 的 lua-parse.ts 用 Number() 隐式强转，
		// 字符串 "3" 也能参与算术；Go 要求两边都是 float64，否则报错。wiki 模块里
		// 的算术只用于数字常量，报错能更早暴露解析偏差，代价是遇到怪写法会失败。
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
	// 顶层 return 表的直接表项允许裸标识符，解析成同名的顶层表赋值。
	if p.resolve != nil && p.depth == 1 {
		if v, ok, err := p.resolve(name); err != nil {
			return nil, err
		} else if ok {
			return v, nil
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
	p.depth++
	defer func() { p.depth-- }()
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
				// 有意偏离 TS（不是待修 bug）：v1 的 lua-parse.ts 在同样的位置用
				// String(key) 兜底，布尔/表键会被隐式转成 "true"/"[object Object]"；
				// Go 直接报错。wiki 模块里不存在这种键，报错能更早暴露解析偏差。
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
