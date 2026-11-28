/**
 * 极简 Lua 表字面量解析器
 * ------------------------------------------------------------------
 * 只用来读 wiki 的 Module:Void/data、Module:DropTables/data 与
 * Module:Missions/data —— 它们就是纯粹的 `local X = { ... }` 字面量，
 * 没有函数、没有运算（少数地方有 `5 * 80` 这种简单算术）。
 *
 * 语法覆盖：{ ... }、[key] = v、name = v、裸数组项、字符串（含 \ 转义与
 * 长字符串 [[..]]）、数字、true/false/nil、末尾逗号 / 分号。
 *
 * 返回值约定：字符串键 → 普通属性；裸数组项 / 数字键 → 一个非枚举的
 * `__arr` 数组（下标 0 对应 Lua 的 1）。用 `luaArr(t)` 取它，
 * 用 `luaEntries(t)` 同时遍历数组与字符串键部分。
 * 遇到重复键取后出现的那个（与 Lua 一致）。
 */

/** Lua 值：字面量、表或数组（数组是 `__arr` 的裸形态） */
export type LuaValue = string | number | boolean | undefined | LuaTable | LuaValue[];

/** Lua 表：字符串键 + 非枚举的数组部分 `__arr` */
export type LuaTable = {
  [key: string]: LuaValue;
  __arr?: LuaValue[];
};

/** 取表的数组部分（没有则返回空数组） */
export function luaArr(t: LuaValue): LuaValue[] {
  if (Array.isArray(t)) return t;
  if (t === null || typeof t !== 'object') return [];
  return t.__arr ?? [];
}

/** 同时遍历数组部分与字符串键部分：返回 [[key, value], ...] */
export function luaEntries(t: LuaValue): Array<[string | number, LuaValue]> {
  if (Array.isArray(t)) return (t as LuaValue[]).map((v, i) => [i + 1, v]);
  const tbl = (t ?? {}) as LuaTable;
  const out: Array<[string | number, LuaValue]> = luaArr(tbl).map((v, i) => [i + 1, v]);
  for (const [k, v] of Object.entries(tbl)) {
    if (k === '__arr') continue;
    out.push([k, v as LuaValue]);
  }
  return out;
}

/** 取字符串属性（非字符串则返回空串） */
export function luaStr(v: LuaValue): string {
  return typeof v === 'string' ? v : '';
}

/** 取数字属性（非数字则返回 null） */
export function luaNum(v: LuaValue): number | null {
  return typeof v === 'number' && Number.isFinite(v) ? v : null;
}

const RUNTIME_ERRORS = new Set([
  'getfenv',
  'setfenv',
  'require',
  'dofile',
  'loadstring',
  'collectgarbage',
  'load',
]);

class LuaParser {
  private s: string;
  private i: number;

  constructor(src: string) {
    this.s = src;
    this.i = 0;
  }

  /** 把读取位置挪到指定下标（供 parseLuaTable 跳过 `local X = ` 前缀） */
  seek(pos: number): void {
    this.i = pos;
  }

  private err(msg: string): Error {
    const at = Math.max(0, this.i);
    const from = this.s.lastIndexOf('\n', at) + 1;
    const line = this.s.slice(0, at).split('\n').length;
    return new Error(
      `${msg}（第 ${line} 行，位置 ${at} 附近：${this.s
        .slice(from, from + 70)
        .replace(/\s+/g, ' ')}）`,
    );
  }

  private ws(): void {
    const s = this.s;
    for (;;) {
      const c = s[this.i];
      if (c === ' ' || c === '\t' || c === '\r' || c === '\n') {
        this.i++;
        continue;
      }
      // 注释
      if (c === '-' && s[this.i + 1] === '-') {
        if (s[this.i + 2] === '[') {
          const long = this.longBracket(this.i + 2);
          if (long) {
            this.i = long.end;
            continue;
          }
        }
        const nl = s.indexOf('\n', this.i);
        this.i = nl < 0 ? s.length : nl;
        continue;
      }
      break;
    }
  }

  /** 若 i 处是 [[...]] / [==[...]==] 长括号，返回取值与结束位置 */
  private longBracket(at: number): { value: string; end: number } | null {
    const s = this.s;
    if (s[at] !== '[') return null;
    let k = at + 1;
    let lvl = 0;
    while (s[k] === '=') {
      lvl++;
      k++;
    }
    if (s[k] !== '[') return null;
    const close = ']' + '='.repeat(lvl) + ']';
    const j = s.indexOf(close, k + 1);
    if (j < 0) return null;
    return { value: s.slice(k + 1, j), end: j + close.length };
  }

  private readString(): string {
    const q = this.s[this.i];
    let out = '';
    this.i++; // 跳过开引号
    const s = this.s;
    for (;;) {
      if (this.i >= s.length) throw this.err('字符串未闭合');
      const c = s[this.i++];
      if (c === q) break;
      if (c === '\\') {
        const e = s[this.i++];
        if (e === 'n') out += '\n';
        else if (e === 't') out += '\t';
        else if (e === 'r') out += '\r';
        else if (e === '\\') out += '\\';
        else if (e === '"') out += '"';
        else if (e === "'") out += "'";
        else if (e === '\n') out += '\n';
        else if (e >= '0' && e <= '9') {
          // \ddd 十进制转义
          let num = e;
          while (num.length < 3 && s[this.i] >= '0' && s[this.i] <= '9') num += s[this.i++];
          out += String.fromCharCode(parseInt(num, 10));
        } else out += e;
        continue;
      }
      out += c;
    }
    return out;
  }

  private readNumber(): number {
    const s = this.s;
    const start = this.i;
    if (s[this.i] === '-') this.i++;
    while (/[0-9]/.test(s[this.i] ?? '')) this.i++;
    if (s[this.i] === '.') {
      this.i++;
      while (/[0-9]/.test(s[this.i] ?? '')) this.i++;
    }
    if (/[eE]/.test(s[this.i] ?? '')) {
      this.i++;
      if (/[+-]/.test(s[this.i] ?? '')) this.i++;
      while (/[0-9]/.test(s[this.i] ?? '')) this.i++;
    }
    return Number(s.slice(start, this.i));
  }

  private readName(): string {
    const s = this.s;
    const start = this.i;
    while (/[A-Za-z0-9_]/.test(s[this.i] ?? '')) this.i++;
    return s.slice(start, this.i);
  }

  /** 值（含简单算术：+ - * / % ^ 与括号，数据里出现过 `5 * 80`） */
  value(): LuaValue {
    let v: LuaValue = this.primary();
    for (;;) {
      this.ws();
      const c = this.s[this.i];
      const isOp = c === '+' || c === '-' || c === '*' || c === '/' || c === '%' || c === '^';
      if (!isOp) break;
      this.i++;
      const rhs = this.primary();
      const a = typeof v === 'number' ? v : Number(v);
      const b = typeof rhs === 'number' ? rhs : Number(rhs);
      switch (c) {
        case '+':
          v = a + b;
          break;
        case '-':
          v = a - b;
          break;
        case '*':
          v = a * b;
          break;
        case '/':
          v = a / b;
          break;
        case '%':
          v = a % b;
          break;
        case '^':
          v = Math.pow(a, b);
          break;
      }
    }
    return v;
  }

  /** 原子值：字面量或括号表达式 */
  private primary(): LuaValue {
    this.ws();
    const s = this.s;
    const c = s[this.i];
    if (c === '(') {
      this.i++;
      const v = this.value();
      this.ws();
      if (s[this.i] !== ')') throw this.err('括号未闭合');
      this.i++;
      return v;
    }
    if (c === '{') return this.table();
    if (c === '"' || c === "'") return this.readString();
    if (c === '[') {
      const lb = this.longBracket(this.i);
      if (lb) {
        this.i = lb.end;
        return lb.value;
      }
      throw this.err('意外的 [');
    }
    if (c === '-' || /[0-9]/.test(c ?? '')) return this.readNumber();
    if (c === '.') {
      if (s.startsWith('...', this.i)) throw this.err('不支持 ...');
    }
    const name = this.readName();
    if (name === 'true') return true;
    if (name === 'false') return false;
    if (name === 'nil') return undefined;
    // 常见的标准库常量：math.huge / math.pi / 其他 math.* 一律当 0
    if (name === 'math') {
      this.ws();
      if (s[this.i] === '.') {
        this.i++;
        const member = this.readName();
        if (member === 'huge') return Infinity;
        if (member === 'pi') return Math.PI;
        return 0;
      }
    }
    if (!name) throw this.err(`无法解析的值：${JSON.stringify(s.slice(this.i, this.i + 20))}`);
    if (RUNTIME_ERRORS.has(name)) throw this.err(`遇到运行时调用 ${name}，说明这不是纯字面量`);
    throw this.err(`遇到标识符 ${name}（只支持字面量）`);
  }

  private table(): LuaTable {
    // 已确认 this.s[this.i] === '{'
    this.i++;
    const obj: LuaTable = {};
    const arr: LuaValue[] = [];
    let arrIdx = 1;
    for (;;) {
      this.ws();
      const c = this.s[this.i];
      if (c === undefined) throw this.err('表未闭合');
      if (c === '}') {
        this.i++;
        break;
      }
      if (c === ',' || c === ';') {
        this.i++;
        continue;
      }

      // [expr] = value
      if (c === '[') {
        const lb = this.longBracket(this.i);
        if (lb) {
          // [==[...]==] 是长字符串键
          this.i = lb.end;
          this.ws();
          if (this.s[this.i] !== ']') throw this.err('长字符串键格式错误');
          this.i++;
          this.ws();
          this.expect('=');
          obj[lb.value] = this.value();
          continue;
        }
        this.i++;
        const key = this.value();
        this.ws();
        if (this.s[this.i] !== ']') throw this.err('键未闭合');
        this.i++;
        this.ws();
        this.expect('=');
        const val = this.value();
        if (typeof key === 'number' && Number.isInteger(key) && key >= 1 && val !== undefined) {
          arr[key - 1] = val;
        } else {
          obj[String(key)] = val;
        }
        continue;
      }

      // name = value（注意 name 也可能是裸值，如数组里的 false）
      const save = this.i;
      let field: { name: string; isField: boolean } | null = null;
      if (/^[A-Za-z_]/.test(this.s[this.i] ?? '')) {
        const n = this.readName();
        const after = this.i;
        this.ws();
        if (this.s[this.i] === '=' && this.s[this.i + 1] !== '=') {
          this.i++;
          field = { name: n, isField: true };
        } else {
          this.i = after; // 回退，按裸值处理
          field = { name: n, isField: false };
        }
      }

      if (field && field.isField) {
        obj[field.name] = this.value();
        continue;
      }

      // 裸值（数组项）
      this.i = save;
      const val = this.value();
      if (val !== undefined) arr[arrIdx - 1] = val;
      arrIdx++;
    }
    // 数组部分挂到 __arr（字符串键仍走普通属性）
    Object.defineProperty(obj, '__arr', { value: arr, enumerable: false, configurable: true });
    return obj;
  }

  private expect(ch: string): void {
    if (this.s[this.i] !== ch) throw this.err(`期望 ${ch}`);
    this.i++;
  }
}

/**
 * 在源码里找到 `local <varName> = {` 后，把紧随其后的表解析出来。
 * @param src 源码
 * @param varName 例如 'DropData' / 'MissionData' / 'RelicData'
 */
export function parseLuaTable(src: string, varName: string): LuaTable {
  const re = new RegExp(`local\\s+${varName}\\s*=\\s*`, 'g');
  const m = re.exec(src);
  if (!m) throw new Error(`找不到 local ${varName} = {`);
  const p = new LuaParser(src);
  p.seek(m.index + m[0].length);
  return p.value() as LuaTable;
}

/**
 * 解析模块页那种直接 `return { ... }` 的字面量（Module:Warframes/data 等）。
 * @param src 源码
 */
export function parseLuaReturn(src: string): LuaTable {
  const m = /^\s*return\s*/m.exec(src);
  if (!m) throw new Error('找不到 return {');
  const p = new LuaParser(src);
  p.seek(m.index + m[0].length);
  return p.value() as LuaTable;
}
