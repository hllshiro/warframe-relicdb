/**
 * 生成 data/versions.json —— Prime 物品的「发布版本」索引
 * ------------------------------------------------------------------
 * 数据源：WARFRAME Wiki 的模块数据页，每个条目都带 `Introduced` 字段
 *   Module:Warframes/data          （战甲 + 部分守护）
 *   Module:Weapons/data/primary    （主武器）
 *   Module:Weapons/data/secondary  （副武器）
 *   Module:Weapons/data/melee      （近战）
 *   Module:Weapons/data/archwing   （Archwing 武器）
 *   Module:Companions/data         （守护 / 同伴）
 *
 * 只保留遗物数据库里出现的物品；抓取结果落成本地 JSON，运行时不联网。
 * 用法：node scripts/build-versions.ts
 */
import fs from 'node:fs/promises';

import { PATHS } from './lib/paths.ts';
import { luaEntries, luaStr, parseLuaReturn, type LuaTable, type LuaValue } from './lib/lua-parse.ts';

const API = 'https://wiki.warframe.com/api.php';
const UA = 'RelicDB/2.0 (+local tool; warframe relic database)';

interface ModuleSource {
  page: string;
  kind: string;
}

const MODULES: ModuleSource[] = [
  { page: 'Module:Warframes/data', kind: '战甲' },
  { page: 'Module:Weapons/data/primary', kind: '主武器' },
  { page: 'Module:Weapons/data/secondary', kind: '副武器' },
  { page: 'Module:Weapons/data/melee', kind: '近战' },
  { page: 'Module:Weapons/data/archwing', kind: 'Archwing' },
  { page: 'Module:Companions/data', kind: '守护/同伴' },
];

export interface VersionEntry {
  version: string;
  kind: string;
}

export interface VersionsFile {
  meta: {
    sources: string[];
    generatedAt: string;
    total: number;
    matched: number;
    unmatched: string[];
    byVersion: Array<{ version: string; count: number }>;
  };
  items: Record<string, VersionEntry>;
}

/** 与 sync 脚本一致的归一化键 */
function normKey(s: string): string {
  return s.toLowerCase().replace(/\s*&\s*/g, '&').replace(/\s+/g, ' ').trim();
}

async function fetchWikitext(page: string): Promise<string> {
  const url = `${API}?action=parse&page=${encodeURIComponent(page)}&prop=wikitext&format=json&formatversion=2`;
  const res = await fetch(url, { headers: { 'user-agent': UA } });
  if (!res.ok) throw new Error(`${page}: HTTP ${res.status}`);
  const json = (await res.json()) as { parse?: { wikitext?: string }; error?: { info?: string } };
  if (json.error) throw new Error(`${page}: ${json.error.info ?? 'API 报错'}`);
  const text = json.parse?.wikitext ?? '';
  if (!text) throw new Error(`${page}: 返回空 wikitext`);
  return text;
}

/**
 * 递归收集带 Introduced 的条目。模块结构是「分组 → 条目」，组名层级不固定，
 * 所以按「有 Introduced 就当条目，否则继续往下」的规则走，深度上限 4 层。
 */
function collect(tbl: LuaValue, kind: string, out: Map<string, VersionEntry>, depth = 0): void {
  if (Array.isArray(tbl) || tbl === null || typeof tbl !== 'object') return;
  for (const [key, value] of luaEntries(tbl)) {
    if (Array.isArray(value) || value === null || typeof value !== 'object') continue;
    const node = value as LuaTable;
    const introduced = luaStr(node.Introduced);
    if (introduced) {
      // 模块里条目通常是 ["Ash Prime"] = { ... } 这种显式键；Link 往往是基础名
      // （Prime 战甲的 Link 会指向非 Prime 页面），所以优先用键名。
      const keyName = typeof key === 'string' && key ? key : '';
      const name = keyName || luaStr(node.Link) || luaStr(node.Name);
      const prev = out.get(normKey(name));
      // 同名条目（比如武器与守护共用名字）保留先出现的
      if (!prev) out.set(normKey(name), { version: introduced, kind });
      continue;
    }
    if (depth < 4) collect(node, kind, out, depth + 1);
  }
}

/** 版本号排序键：数字版本按数值降序，文字版本（"Specters of the Rail"）排最后 */
function versionRank(v: string): [number, number, number, string] {
  const m = /^(\d+)(?:\.(\d+))?(?:\.(\d+))?/.exec(v);
  if (!m) return [-1, -1, -1, v];
  return [Number(m[1]), Number(m[2] ?? 0), Number(m[3] ?? 0), v];
}

/**
 * 归一化版本号：去掉末尾的 `.0` 段，让 `44.0`/`44`、`25.3.0`/`25.3`、
 * `9.0`/`9` 这类同一版本的两种写法落到同一个 tab。
 */
export function normVersion(v: string): string {
  const raw = v.trim();
  if (!/^\d/.test(raw)) return raw;
  const segs = raw.split('.');
  while (segs.length > 1 && segs[segs.length - 1] === '0') segs.pop();
  return segs.join('.');
}

export function compareVersionDesc(a: string, b: string): number {
  const ra = versionRank(a);
  const rb = versionRank(b);
  if (ra[0] !== rb[0]) return rb[0] - ra[0];
  if (ra[1] !== rb[1]) return rb[1] - ra[1];
  if (ra[2] !== rb[2]) return rb[2] - ra[2];
  return ra[3] < rb[3] ? 1 : ra[3] > rb[3] ? -1 : 0;
}

export async function buildVersions(opts: { silent?: boolean } = {}): Promise<VersionsFile> {
  const log = (msg: string): void => {
    if (!opts.silent) console.log(msg);
  };

  const found = new Map<string, VersionEntry>();
  for (const mod of MODULES) {
    const text = await fetchWikitext(mod.page);
    const table = parseLuaReturn(text);
    const before = found.size;
    collect(table, mod.kind, found);
    log(`  ${mod.page.padEnd(32)} ${text.length} 字符 → +${found.size - before} 条`);
  }

  const dataset = JSON.parse(await fs.readFile(PATHS.relics, 'utf8')) as {
    items: Array<{ item: string }>;
  };
  const items: Record<string, VersionEntry> = {};
  const unmatched: string[] = [];
  for (const it of dataset.items) {
    const hit = found.get(normKey(it.item));
    if (hit) items[it.item] = { version: normVersion(hit.version), kind: hit.kind };
    else unmatched.push(it.item);
  }

  const counts = new Map<string, number>();
  for (const v of Object.values(items)) counts.set(v.version, (counts.get(v.version) ?? 0) + 1);
  const byVersion = [...counts.entries()]
    .sort((a, b) => compareVersionDesc(a[0], b[0]))
    .map(([version, count]) => ({ version, count }));

  const payload: VersionsFile = {
    meta: {
      sources: MODULES.map((m) => `${m.page} 的 Introduced 字段（WARFRAME Wiki）`),
      generatedAt: new Date().toISOString(),
      total: dataset.items.length,
      matched: Object.keys(items).length,
      unmatched,
      byVersion,
    },
    items,
  };

  await fs.writeFile(PATHS.versions, `${JSON.stringify(payload, null, 2)}\n`, 'utf8');
  log(
    `✓ 已写出 ${PATHS.versions}：${payload.meta.matched}/${payload.meta.total} 个物品有版本，` +
      `共 ${byVersion.length} 个版本`,
  );
  if (unmatched.length) log(`  无版本（非 Prime 发行物）：${unmatched.join('、')}`);
  return payload;
}

const isMain = process.argv[1] != null && /build-versions\.ts$/.test(process.argv[1]);
if (isMain) {
  await buildVersions();
}
