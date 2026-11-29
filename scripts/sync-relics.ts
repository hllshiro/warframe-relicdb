/**
 * Warframe 遗物数据库 —— 数据同步
 * ------------------------------------------------------------------
 * 数据源：wiki.warframe.com 的 Module:Void/data（Lua 模块，含全部遗物 +
 *        掉落 + 入库状态），出处来自 Module:DropTables/data 与
 *        Module:Missions/data；中文名来自 data/names.json（灰机 模块:Translate
 *        的 Data:UserDict.json 优先，DictCY 兜底）。
 *
 * 用法：
 *   node scripts/sync-relics.ts             # 联网同步，写出 data/relics.json
 *   node scripts/sync-relics.ts --offline   # 不联网，用 data/raw 缓存重新解析
 *
 * 也可以被 server 直接 import 后调用（避免 spawn 子进程）。
 *
 * 注意：本脚本必须用 node 运行。在部分 Windows 环境下 Invoke-WebRequest /
 *      curl 对 wiki.warframe.com 会 SSL 握手失败（SEC_E_NO_CREDENTIALS），
 *      node 的 fetch 则正常。
 */

import fs from 'node:fs/promises';
import path from 'node:path';

import { PART_CN, RARITY_CN, TIER_CN, TIER_ORDER } from '../shared/constants.ts';
import type {
  FacetEntry,
  ItemPart,
  NameSourceInfo,
  PrimeItem,
  Relic,
  RelicDataset,
  RelicDrop,
  RelicDropBrief,
  RelicLocation,
  RelicMeta,
  RelicStats,
  Rarity,
} from '../shared/types.ts';
import { PATHS } from './lib/paths.ts';
import { luaArr, luaEntries, parseLuaTable, type LuaTable, type LuaValue } from './lib/lua-parse.ts';

const API_URL =
  'https://wiki.warframe.com/api.php?action=parse&page=Module:Void/data' +
  '&prop=wikitext&format=json&formatversion=2';

/** 出处数据（地点 / 任务类型 / 轮次）来自这两个模块 */
const PAGE_DROPS = 'Module:DropTables/data';
const PAGE_MISSIONS = 'Module:Missions/data';

const moduleUrl = (page: string): string =>
  'https://wiki.warframe.com/api.php?action=parse&page=' +
  encodeURIComponent(page) +
  '&prop=wikitext&format=json&formatversion=2';

/* ---------------- 中文名（完全来自灰机 wiki，见 build-names.ts） ---------------- */

/** 归一化键：大小写、& 两侧空格、连续空格 —— DictCY 里写的是 "Silva& Aegis Prime" */
export const normKey = (s: unknown): string =>
  String(s ?? '')
    .toLowerCase()
    .replace(/\s*&\s*/g, '&')
    .replace(/\s+/g, ' ')
    .trim();

/** 运行时索引：归一化英文 -> 中文 */
interface NameIndex {
  items: Map<string, string>;
  planets: Map<string, string>;
  types: Map<string, string>;
  nodes: Map<string, string>;
  meta: {
    generatedAt?: string;
    counts?: Record<string, number>;
    sources?: { items?: { page?: string } };
  } | null;
  loaded: boolean;
}

const NM: NameIndex = {
  items: new Map(),
  planets: new Map(),
  types: new Map(),
  nodes: new Map(),
  meta: null,
  loaded: false,
};

interface NamesFileShape {
  meta?: NameIndex['meta'];
  items?: Record<string, string>;
  planets?: Record<string, string>;
  missionTypes?: Record<string, string>;
  nodes?: Record<string, string>;
}

/**
 * 载入 data/names.json。文件由 build-names.ts 从灰机 fixture（UserDict + DictCY +
 * redirects）生成。载入失败不阻塞同步，只是全部退回英文。
 */
async function loadNames(): Promise<NameIndex['meta']> {
  try {
    const raw = JSON.parse(await fs.readFile(PATHS.names, 'utf8')) as NamesFileShape;
    for (const [en, cn] of Object.entries(raw.items ?? {})) NM.items.set(normKey(en), cn);
    for (const [en, cn] of Object.entries(raw.planets ?? {})) NM.planets.set(normKey(en), cn);
    for (const [en, cn] of Object.entries(raw.missionTypes ?? {})) NM.types.set(normKey(en), cn);
    for (const [en, cn] of Object.entries(raw.nodes ?? {})) NM.nodes.set(normKey(en), cn);
    NM.meta = raw.meta ?? null;
    NM.loaded = true;
    return NM.meta;
  } catch (err) {
    console.warn(`  ! 读不到 data/names.json（${(err as Error).message}），中文名全部留空`);
    NM.loaded = false;
    return null;
  }
}

/** 物品中文名；没有就返回 null —— 绝不回退英文、绝不推导 */
function cnName(en: string): string | null {
  return NM.items.get(normKey(en)) ?? null;
}
/** 星球中文名；没有就 null */
function planetName(en: string): string | null {
  return NM.planets.get(normKey(en)) ?? null;
}
/** 任务类型中文名；没有就 null */
function missionTypeName(en: string): string | null {
  return NM.types.get(normKey(en)) ?? null;
}
/** 节点中文名；没有就 null */
function nodeName(en: string): string | null {
  return NM.nodes.get(normKey(en)) ?? null;
}

/* ---------------- 物品分类 ---------------- */

/** 安魂遗物（Requiem Eterna）里的安魂符号与特殊奖励 */
const REQUIEM_MODS = new Set(['Fass', 'Jahu', 'Khra', 'Lohk', 'Netra', 'Ris', 'Vome', 'Xata']);

const EXTRA_KINDS: Record<string, string> = {
  Kuva: '资源',
  'Riven Sliver': '资源',
  'Ayatan Amber Star': '资源',
  'Exilus Weapon Adapter': '适配器',
};

/** 已知战甲（用于把 XXX Prime 归到「战甲」） */
const WARFRAMES = new Set([
  'Ash', 'Atlas', 'Banshee', 'Baruuk', 'Caliban', 'Chroma', 'Citrine', 'Ember',
  'Equinox', 'Excalibur', 'Frost', 'Gara', 'Garuda', 'Gauss', 'Grendel', 'Gyre',
  'Harrow', 'Hildryn', 'Hydroid', 'Inaros', 'Ivara', 'Khora', 'Kullervo',
  'Lavos', 'Limbo', 'Loki', 'Mag', 'Mesa', 'Mirage', 'Nekros', 'Nezha', 'Nidus',
  'Nova', 'Nyx', 'Oberon', 'Octavia', 'Protea', 'Revenant', 'Rhino', 'Saryn',
  'Sevagoth', 'Styanax', 'Titania', 'Trinity', 'Valkyr', 'Vauban', 'Volt',
  'Voruna', 'Wisp', 'Wukong', 'Xaku', 'Yareli', 'Zephyr', 'Dante', 'Jade',
  'Koumei', 'Qorvex', 'Temple', 'Uriel', 'Oraxia',
]);

/** Archwing 部件组 */
const ARCHWINGS = new Set(['Odonata', 'Elytron', 'Itzal', 'Amesha']);

/** 守护（Sentinel）与宠物 */
const COMPANIONS = new Set([
  'Carrier', 'Dethcube', 'Helios', 'Shade', 'Wyrm', 'Djinn', 'Diriga', 'Taxon',
  'Nautilus', 'Kavasa', 'Vulklok',
]);

/** 已知近战武器 */
const MELEE = new Set([
  'Ankyros', 'Bo', 'Corufell', 'Dakra', 'Fang', 'Galatine', 'Glaive', 'Gram',
  'Hikou', 'Kestrel', 'Kogake', 'Kronen', 'Masseter', 'Nami Skyla', 'Nikana',
  'Orthos', 'Reaper', 'Sarofang', 'Scindo', 'Spira', 'Tekko', 'Venato', 'Venka',
  'Dual Kamas', 'Dual Keres', 'Dual Zoren', 'Destreza', 'Fragor', 'Furax',
  'Guandao', 'Gunsen', 'Karyst', 'Ninkondi', 'Okina', 'Pangolin', 'Quassus',
  'Redeemer', 'Silva & Aegis', 'Tatsu', 'Tipedo', 'Volnus', 'Cobra & Crane',
  'Skana', 'War', 'Hate', 'Broken',
]);

/** 已知副武器（手枪类） */
const SECONDARY = new Set([
  'Afuris', 'Akbolto', 'Akbronco', 'Akjagara', 'Aklex', 'Akmagnus', 'Aksomati',
  'Akstiletto', 'Akvasto', 'Ballistica', 'Bronco', 'Euphona', 'Hystrix',
  'Knell', 'Lex', 'Magnus', 'Pandero', 'Pyrana', 'Sicarus', 'Vasto', 'Velox',
  'Zakti', 'Zylok', 'Viper', 'Furis', 'Lato', 'Detron', 'Twin Grakatas',
  'Marelok', 'Bolto', 'Afentis', 'Steflos',
]);

/** 物品分类推断 */
export function classify(item: string): string {
  if (item === 'Forma') return 'Forma';
  if (REQUIEM_MODS.has(item)) return '安魂MOD';
  if (EXTRA_KINDS[item]) return EXTRA_KINDS[item];

  const base = item.replace(/ Prime$/, '');
  if (WARFRAMES.has(base)) return '战甲';
  if (ARCHWINGS.has(base)) return 'Archwing';
  if (COMPANIONS.has(base)) return '守护/宠物';
  if (MELEE.has(base)) return '近战';
  if (SECONDARY.has(base)) return '副武器';

  // Ak/Dual/Twin 开头的复合武器默认副武器（除非已在上面命中近战）
  if (/^(Ak|Twin )/.test(base)) return '副武器';
  return '主武器';
}

/* ---------------- 抓取 ---------------- */

async function fetchWikitext(
  url: string,
  minLen: number,
  cachePath: string,
  label: string,
): Promise<string> {
  console.log(`→ 拉取 ${url}`);
  const res = await fetch(url, { headers: { 'User-Agent': 'RelicDB/2.0 (+local tool)' } });
  if (!res.ok) throw new Error(`HTTP ${res.status} ${res.statusText}`);
  const json = (await res.json()) as { parse?: { wikitext?: unknown } };
  const wikitext = json?.parse?.wikitext;
  if (typeof wikitext !== 'string' || wikitext.length < minLen) {
    throw new Error(`${label} 返回内容异常（wikitext 为空或过短）`);
  }
  await fs.writeFile(cachePath, wikitext, 'utf8');
  return wikitext;
}

/* ---------------- 解析遗物 ---------------- */

/** 遗物 Lua 里的原始掉落项 */
interface RawDrop {
  item: string;
  part: string;
  rarity: string;
}

/** 遗物 Lua 里的原始遗物 */
interface RawRelic {
  name: string;
  tier: string;
  vaulted: string | null;
  introduced: string;
  isBaro: boolean;
  drops: RawDrop[];
}

/** 从 Module:Void/data 的文本里切出遗物列表（只做一级切分，不依赖完整 Lua 解析） */
export function parseRelics(luaText: string): RawRelic[] {
  const startIdx = luaText.indexOf('RelicData = {');
  if (startIdx < 0) throw new Error('找不到 RelicData 表');
  const body = luaText.slice(startIdx);

  // 一级条目锚点：  ["Axi A21"] = {
  const anchor = /\["([^"\]]+)"\]\s*=\s*\{/g;
  const marks: Array<{ name: string; at: number }> = [];
  let m: RegExpExecArray | null;
  while ((m = anchor.exec(body)) !== null) marks.push({ name: m[1]!, at: m.index });

  const relics: RawRelic[] = [];
  for (let i = 0; i < marks.length; i++) {
    const seg = body.slice(marks[i]!.at, i + 1 < marks.length ? marks[i + 1]!.at : body.length);
    const pick = (re: RegExp): string | null => {
      const g = seg.match(re);
      return g ? (g[1] ?? null) : null;
    };
    const tier = pick(/Tier\s*=\s*"([^"]+)"/) ?? marks[i]!.name.split(' ')[0]!;
    const vaulted = pick(/Vaulted\s*=\s*"([^"]+)"/);
    const introduced = pick(/Introduced\s*=\s*"([^"]+)"/) ?? '';
    const isBaro = /IsBaro\s*=\s*true/.test(seg);

    const drops: RawDrop[] = [];
    const dropRe =
      /Item\s*=\s*"([^"]+)"[\s\S]*?Part\s*=\s*"([^"]*)"[\s\S]*?Rarity\s*=\s*"([^"]+)"/g;
    let d: RegExpExecArray | null;
    while ((d = dropRe.exec(seg)) !== null) {
      drops.push({ item: d[1]!, part: d[2]!, rarity: d[3]! });
    }
    relics.push({ name: marks[i]!.name, tier, vaulted, introduced, isBaro, drops });
  }
  return relics;
}

/* ---------------- 出处索引（地图 / 节点 / 任务类型 / 轮次） ---------------- */

/** 开放地形的 DropTableAlias 固定值 */
const LANDSCAPE = 'Landscape';

/**
 * 开放地形（希图斯/奥布山谷）实际上把遗物塞在赏金任务表里，
 * 因此这里手动补上对应的额外任务表（与 wiki DropTables 模块一致）。
 */
const LANDSCAPE_TABLES: Record<string, Array<{ alias: string; name: string; type: string }>> = {
  Earth: [
    { alias: 'Cetus Bounty', name: 'Cetus Bounty', type: 'Cetus Bounty' },
    { alias: 'Cetus Bounty (Steel Path)', name: 'Cetus Bounty (Steel Path)', type: 'Cetus Bounty' },
    { alias: 'Ghoul Bounty', name: 'Ghoul Bounty', type: 'Ghoul Bounty' },
  ],
  Venus: [
    { alias: 'Orb Vallis Bounty', name: 'Orb Vallis Bounty', type: 'Orb Vallis Bounty' },
    {
      alias: 'Orb Vallis Bounty (Steel Path)',
      name: 'Orb Vallis Bounty (Steel Path)',
      type: 'Orb Vallis Bounty',
    },
  ],
};

/** 掉落表里的一条遗物 */
interface RawRelicItem {
  relic: string;
  chance: number | null;
  radiant: boolean;
}

/** 掉落表中形如 `{ "Meso Y2", "Relic", 2.65 }` 的条目 */
function relicItemsOf(list: LuaValue): RawRelicItem[] {
  const out: RawRelicItem[] = [];
  for (const entry of luaArr(list)) {
    const cells = luaArr(entry);
    const name = cells[0];
    if (typeof name !== 'string' || cells[1] !== 'Relic') continue;
    const radiant = /\(Radiant\)\s*$/.test(name);
    out.push({
      relic: name.replace(/\s*\(Radiant\)\s*$/, '').trim(),
      chance: typeof cells[2] === 'number' ? cells[2] : null,
      radiant,
    });
  }
  return out;
}

/** 一条掉落表里所有当前遗物（Relics 表里的也算） */
function relicItemsOfTable(table: LuaTable | undefined): RawRelicItem[] {
  if (!table) return [];
  const out: RawRelicItem[] = [];
  if (table.Rewards) {
    for (const [, list] of luaEntries(table.Rewards)) out.push(...relicItemsOf(list));
  }
  if (table.Relics) out.push(...relicItemsOf(table.Relics));
  return out;
}

/** 一个任务节点 */
interface NodeInfo {
  name: string;
  link: string;
  planet: string;
  type: string;
  minLevel: number | null;
  maxLevel: number | null;
  darkSector: boolean;
  archwing: boolean;
  synthetic?: boolean;
}

/** 汇总出的一条出处（内部结构，还没中文化） */
interface LocEntry {
  planet: string;
  node: string;
  nodeCN: string;
  type: string;
  minLevel: number | null;
  maxLevel: number | null;
  darkSector: boolean;
  archwing: boolean;
  synthetic: boolean;
  rotation: string;
  chance: number | null;
  radiant: boolean;
}

function locKey(loc: LocEntry): string {
  return `${loc.planet}|${loc.node}|${loc.type}|${loc.rotation ?? ''}`;
}

interface LocationIndexResult {
  nodes: NodeInfo[];
  tableIndex: Map<string, NodeInfo[]>;
  tableMeta: Map<string, { key: string; name: string; type: string }>;
  locIndex: Map<string, Map<string, LocEntry>>;
}

/**
 * 建立「掉落表 alias → 地点」索引，并汇总「遗物 → 出处」。
 * 逻辑对应 wiki 的 Module:DropTables：
 *   - 遍历 MissionDetails，跳过没有掉落表的节点；
 *   - 优先用 DropTableAlias，没有则用 CacheDropTableAlias；
 *   - 开放地形另外挂上赏金表；
 *   - 没挂在任何节点上的掉落表退化为「地图: 类型」形式的地点，避免遗物找不到出处。
 */
export function buildLocationIndex(dropsText: string, missionsText: string): LocationIndexResult {
  const dropData = parseLuaTable(dropsText, 'DropData');
  const missionData = parseLuaTable(missionsText, 'MissionData');
  const details = luaArr(missionData.MissionDetails);

  // —— 1. 节点 → 掉落表
  const tableIndex = new Map<string, NodeInfo[]>();
  const addTable = (alias: string | undefined | null, info: NodeInfo): void => {
    if (!alias) return;
    const bucket = tableIndex.get(alias);
    if (bucket) bucket.push(info);
    else tableIndex.set(alias, [info]);
  };

  const nodes: NodeInfo[] = [];
  for (const raw of details) {
    const m = raw as LuaTable | undefined;
    if (!m || !m.Name) continue;
    const node: NodeInfo = {
      name: String(m.Name),
      link: m.Link ? String(m.Link) : String(m.Name),
      planet: m.Planet ? String(m.Planet) : '',
      type: m.Type ? String(m.Type) : '',
      minLevel: typeof m.MinLevel === 'number' ? m.MinLevel : null,
      maxLevel: typeof m.MaxLevel === 'number' ? m.MaxLevel : null,
      darkSector: Boolean(m.IsDarkSector),
      archwing: Boolean(m.IsArchwing),
    };
    nodes.push(node);
    const primary = typeof m.DropTableAlias === 'string' ? m.DropTableAlias : undefined;
    const fallback = typeof m.CacheDropTableAlias === 'string' ? m.CacheDropTableAlias : undefined;
    if (primary === LANDSCAPE) {
      for (const extra of LANDSCAPE_TABLES[node.planet] ?? []) {
        addTable(extra.alias, { ...node, type: extra.type });
      }
      if (fallback) addTable(fallback, node);
    } else if (primary || fallback) {
      addTable(primary ?? fallback, node);
    }
    if (typeof m.ExtraDropTableAlias === 'string') addTable(m.ExtraDropTableAlias, { ...node });
  }

  // —— 1.5 没挂在任何节点上的掉落表（赏金、赤毒虹吸、面纱比邻星兴趣点等）
  const usedAliases = new Set(tableIndex.keys());
  const inferPlanet = (hint: unknown): string => {
    const h = String(hint ?? '');
    const rules: Array<[RegExp, string]> = [
      [/veil proxima/i, 'Veil Proxima'],
      [/saturn proxima/i, 'Saturn Proxima'],
      [/neptune proxima/i, 'Neptune Proxima'],
      [/pluto proxima/i, 'Pluto Proxima'],
      [/venus proxima/i, 'Venus Proxima'],
      [/earth proxima/i, 'Earth Proxima'],
      [/uranus proxima/i, 'Uranus Proxima'],
      [/plague star|ghoul|cetus|eidolon/i, 'Earth'],
      [/profit-taker|orb vallis|thermia/i, 'Venus'],
      [/isolation vault|necralisk|deimos/i, 'Deimos'],
      [/entrati/i, 'Deimos'],
      [/sanctuary onslaught|simulacrum/i, 'Sanctuary Onslaught'],
      [/zariman/i, 'Zariman'],
      [/höllvania|hollvania/i, 'Höllvania'],
      [/duviri|circuit/i, 'Duviri'],
      [/dark refractory/i, 'Dark Refractory'],
      [/kuva/i, 'Kuva Fortress'],
      [/void/i, 'Void'],
      [/lua/i, 'Lua'],
      [/invasion/i, 'Invasion'],
    ];
    for (const [re, planet] of rules) if (re.test(h)) return planet;
    return '';
  };

  const missionsTables = (dropData.Missions ?? {}) as LuaTable;
  for (const [key, value] of Object.entries(missionsTables)) {
    const table = value as LuaTable | undefined;
    if (!table || table._IgnoreEntry) continue;
    const alias = typeof table.Alias === 'string' ? table.Alias : key;
    if (usedAliases.has(alias) || usedAliases.has(key)) continue;
    if (!table.Rewards && !table.Relics && !table.RelicChance) continue;
    const label = typeof table.Name === 'string' ? table.Name : alias;
    addTable(alias, {
      name: label,
      link: label,
      planet: inferPlanet(label) || inferPlanet(alias) || inferPlanet(key) || 'Kuva Fortress',
      type: typeof table.Type === 'string' ? table.Type : label,
      minLevel: null,
      maxLevel: null,
      darkSector: false,
      archwing: false,
      synthetic: true,
    });
    usedAliases.add(alias);
  }

  // —— 2. 掉落表 → 遗物
  const tableMeta = new Map<string, { key: string; name: string; type: string }>();
  for (const [key, value] of Object.entries(missionsTables)) {
    const table = value as LuaTable | undefined;
    if (!table || table._IgnoreEntry) continue;
    const items = relicItemsOfTable(table);
    if (!items.length) continue;
    const alias = typeof table.Alias === 'string' ? table.Alias : key;
    const meta = {
      key,
      name: typeof table.Name === 'string' ? table.Name : alias,
      type: typeof table.Type === 'string' ? table.Type : '',
    };
    tableMeta.set(alias, meta);
    // 键名可能与 Alias 不一致（如 ConjunctionSurvival1Extra），两处都要挂
    if (key !== alias && !tableMeta.has(key)) tableMeta.set(key, meta);
  }

  // —— 3. 汇总遗物 → 出处
  const locIndex = new Map<string, Map<string, LocEntry>>();
  const addLoc = (relic: string, loc: LocEntry): void => {
    let bucket = locIndex.get(relic);
    if (!bucket) {
      bucket = new Map();
      locIndex.set(relic, bucket);
    }
    const key = locKey(loc);
    const prev = bucket.get(key);
    if (!prev) {
      bucket.set(key, loc);
    } else if (loc.chance != null && (prev.chance == null || loc.chance > prev.chance)) {
      // 同一节点可能有多个轮次/不同概率，取更高的那个
      prev.chance = loc.chance;
      prev.rotation = loc.rotation;
      prev.radiant = prev.radiant || loc.radiant;
    } else {
      prev.radiant = prev.radiant || loc.radiant;
    }
  };

  const mkLoc = (node: NodeInfo, item: RawRelicItem, rotation: string): LocEntry => ({
    planet: node.planet,
    node: node.name,
    nodeCN: '',
    type: node.type,
    minLevel: node.minLevel ?? null,
    maxLevel: node.maxLevel ?? null,
    darkSector: node.darkSector,
    archwing: node.archwing,
    synthetic: Boolean(node.synthetic),
    rotation,
    chance: item.chance,
    radiant: item.radiant,
  });

  for (const [alias, metas] of tableMeta) {
    const table = missionsTables[metas.key] as LuaTable | undefined;
    if (!table) continue;
    const nodesForTable = tableIndex.get(alias) ?? [];
    for (const [rotation, list] of luaEntries(table.Rewards ?? {})) {
      const arr = luaArr(list);
      for (const item of relicItemsOf(list)) {
        for (const node of nodesForTable) {
          addLoc(item.relic, mkLoc(node, item, arr.length > 1 ? String(rotation) : ''));
        }
      }
    }
    // 赏金类掉落表用 Relics（非轮次表）：没有轮次概念
    for (const item of relicItemsOf(table.Relics ?? {})) {
      for (const node of nodesForTable) {
        addLoc(item.relic, mkLoc(node, item, ''));
      }
    }
  }

  return { nodes, tableIndex, tableMeta, locIndex };
}

/* ---------------- 组装输出 ---------------- */

/**
 * 遗物中文名：把英文档位前缀换成中文（`Axi A21` → `后纪 A21`）。
 * 四个档位单词（Lith/Meso/Neo/Axi/Requiem）一律不出现在界面与可复制文本里；
 * 编号（A21）保留，它是社区通用代号。`Vanguard C1` 这类没有中文档位的原样返回。
 */
export function cnRelicName(name: string, tier: string): string {
  const cn = TIER_CN[tier];
  if (!cn) return name;
  const head = name.split(' ')[0];
  return head === tier ? name.replace(head, cn) : name;
}

/** 遗物名拆成 [字母, 数字]，用于自然排序（V1/V2/V10 不能按字符串排） */
export function splitName(name: string): [string, number] {
  const parts = name.split(' ');
  const letter = parts[1] ?? '';
  const num = Number(parts[2] ?? 0);
  return [letter, Number.isFinite(num) ? num : 0];
}

/** 遗物名比较：先档位，再字母，再数字 */
export function byRelicName(a: string, b: string): number {
  const ta = TIER_ORDER.indexOf(a.split(' ')[0] as never);
  const tb = TIER_ORDER.indexOf(b.split(' ')[0] as never);
  if (ta !== tb) return ta - tb;
  const [la, na] = splitName(a);
  const [lb, nb] = splitName(b);
  if (la !== lb) return la.localeCompare(lb);
  return na - nb;
}

/** 组装 relics.json 的全部内容 */
export function buildPayload(
  relics: RawRelic[],
  locIndex: Map<string, Map<string, LocEntry>> = new Map(),
): RelicDataset {
  /** 某个遗物的出处列表（已中文化 + 排序） */
  const locationsOf = (name: string): RelicLocation[] => {
    const bucket = locIndex.get(name);
    if (!bucket) return [];
    return [...bucket.values()]
      .map<RelicLocation>((loc) => ({
        planet: loc.planet,
        planetCN: planetName(loc.planet),
        node: loc.node,
        nodeCN: nodeName(loc.node),
        type: loc.type,
        typeCN: missionTypeName(loc.type),
        rotation: loc.rotation,
        chance: loc.chance,
        radiant: Boolean(loc.radiant),
        minLevel: loc.minLevel,
        maxLevel: loc.maxLevel,
        darkSector: Boolean(loc.darkSector),
        archwing: Boolean(loc.archwing),
        synthetic: Boolean(loc.synthetic),
      }))
      .sort((a, b) => {
        if (a.planet !== b.planet) return a.planet.localeCompare(b.planet);
        if (a.type !== b.type) return a.type.localeCompare(b.type);
        if (a.node !== b.node) return a.node.localeCompare(b.node);
        return String(a.rotation).localeCompare(String(b.rotation));
      });
  };

  const sorted = [...relics].sort((a, b) => {
    const ta = TIER_ORDER.indexOf(a.tier as never);
    const tb = TIER_ORDER.indexOf(b.tier as never);
    if (ta !== tb) return ta - tb;
    const [la, na] = splitName(a.name);
    const [lb, nb] = splitName(b.name);
    if (la !== lb) return la.localeCompare(lb);
    return na - nb;
  });

  const relicRows: Relic[] = sorted.map((r) => {
    const byRarity: Record<string, RelicDropBrief[]> = { Common: [], Uncommon: [], Rare: [] };
    for (const d of r.drops) {
      const itemCN = cnName(d.item);
      const full = d.part ? `${d.item} ${d.part}` : d.item;
      (byRarity[d.rarity] ??= []).push({
        item: d.item,
        itemCN,
        full,
        fullCN: itemCN ? (d.part ? `${itemCN} ${PART_CN[d.part] ?? d.part}` : itemCN) : null,
      });
    }
    return {
      name: r.name,
      nameCN: cnRelicName(r.name, r.tier),
      tier: r.tier,
      tierCN: TIER_CN[r.tier] ?? r.tier,
      code: r.name.split(' ').slice(1).join(' '),
      vaulted: Boolean(r.vaulted),
      vaultedIn: r.vaulted ?? '',
      introduced: r.introduced,
      isBaro: r.isBaro,
      status: r.vaulted ? 'vaulted' : 'available',
      drops: r.drops.map<RelicDrop>((d) => {
        const itemCN = cnName(d.item);
        const full = d.part ? `${d.item} ${d.part}` : d.item;
        return {
          item: d.item,
          itemCN,
          part: d.part,
          partCN: PART_CN[d.part] ?? d.part,
          full,
          fullCN: itemCN ? (d.part ? `${itemCN} ${PART_CN[d.part] ?? d.part}` : itemCN) : null,
          rarity: d.rarity as Rarity,
          rarityCN: RARITY_CN[d.rarity] ?? d.rarity,
        };
      }),
      common: byRarity.Common!,
      uncommon: byRarity.Uncommon!,
      rare: byRarity.Rare!,
      locations: locationsOf(r.name),
    };
  });

  // —— 物品（部件 → 出处遗物）视图
  interface PartAcc {
    part: string;
    partCN: string;
    sources: Array<{ relic: string; tier: string; rarity: string; vaulted: boolean }>;
  }
  interface ItemAcc {
    item: string;
    category: string;
    parts: Map<string, PartAcc>;
  }

  const itemMap = new Map<string, ItemAcc>();
  for (const r of relics) {
    for (const d of r.drops) {
      let entry = itemMap.get(d.item);
      if (!entry) {
        entry = { item: d.item, category: classify(d.item), parts: new Map() };
        itemMap.set(d.item, entry);
      }
      const key = d.part || '';
      let part = entry.parts.get(key);
      if (!part) {
        part = { part: key, partCN: PART_CN[key] ?? key, sources: [] };
        entry.parts.set(key, part);
      }
      part.sources.push({
        relic: r.name,
        tier: r.tier,
        rarity: d.rarity,
        vaulted: Boolean(r.vaulted),
      });
    }
  }

  const items: PrimeItem[] = [...itemMap.values()]
    .map<PrimeItem>((it) => {
      const parts = [...it.parts.values()].map<ItemPart>((p) => {
        const live = p.sources.filter((s) => !s.vaulted).map((s) => s.relic);
        const itemCN = cnName(it.item);
        const full = p.part ? `${it.item} ${p.part}` : it.item;
        return {
          part: p.part,
          partCN: p.partCN,
          full,
          fullCN: itemCN ? (p.part ? `${itemCN} ${p.partCN}` : itemCN) : null,
          itemCN,
          sources: p.sources.map((s) => s.relic).sort(byRelicName),
          availableFrom: live.sort(byRelicName),
          rarity: p.sources.find((s) => !s.vaulted)?.rarity ?? p.sources[0]?.rarity ?? '',
        };
      });
      const obtainable = parts.length > 0 && parts.every((p) => p.availableFrom.length > 0);
      const partially = parts.some((p) => p.availableFrom.length > 0);
      return {
        item: it.item,
        itemCN: cnName(it.item),
        category: it.category,
        parts,
        partCount: parts.length,
        obtainable,
        partially,
        status: obtainable ? 'available' : partially ? 'partial' : 'vaulted',
      };
    })
    .sort((a, b) => a.item.localeCompare(b.item));

  // —— 统计
  const stats: RelicStats = {
    generatedAt: new Date().toISOString(),
    totalRelics: relics.length,
    availableRelics: relics.filter((r) => !r.vaulted).length,
    vaultedRelics: relics.filter((r) => r.vaulted).length,
    byTier: TIER_ORDER.reduce<Record<string, { cn: string; available: number; vaulted: number }>>(
      (acc, t) => {
        acc[t] = {
          cn: TIER_CN[t]!,
          available: relics.filter((r) => r.tier === t && !r.vaulted).length,
          vaulted: relics.filter((r) => r.tier === t && r.vaulted).length,
        };
        return acc;
      },
      {},
    ),
    totalItems: items.length,
    obtainableItems: items.filter((i) => i.obtainable).length,
    relicsWithLocations: relicRows.filter((r) => r.locations.length > 0).length,
    availableWithLocations: relicRows.filter((r) => !r.vaulted && r.locations.length > 0).length,
  };

  // —— 出处维度（地图 / 任务类型）汇总，供前端筛选器使用
  const planetCount = new Map<string, number>();
  const typeCount = new Map<string, number>();
  for (const r of relicRows) {
    if (r.vaulted) continue; // 筛选器主要服务于「现在能刷到的」，入库遗物出处仅供参考
    for (const p of new Set(r.locations.map((l) => l.planet))) {
      planetCount.set(p, (planetCount.get(p) ?? 0) + 1);
    }
    for (const t of new Set(r.locations.map((l) => l.type))) {
      typeCount.set(t, (typeCount.get(t) ?? 0) + 1);
    }
  }

  const planetOrder = [
    'Mercury', 'Venus', 'Earth', 'Mars', 'Phobos', 'Deimos', 'Ceres', 'Jupiter', 'Europa',
    'Saturn', 'Uranus', 'Neptune', 'Pluto', 'Sedna', 'Eris', 'Lua', 'Kuva Fortress', 'Void',
    'Zariman', 'Duviri', 'Höllvania', 'Dark Refractory', 'Sanctuary Onslaught', 'Invasion',
    'Earth Proxima', 'Venus Proxima', 'Saturn Proxima', 'Uranus Proxima', 'Neptune Proxima',
    'Pluto Proxima', 'Veil Proxima',
  ];

  const sortFacet = (order: string[]) => (a: string, b: string): number => {
    const ia = order.indexOf(a);
    const ib = order.indexOf(b);
    if (ia !== ib) return (ia < 0 ? 999 : ia) - (ib < 0 ? 999 : ib);
    return a.localeCompare(b);
  };

  const facets = {
    planets: [...planetCount.keys()].sort(sortFacet(planetOrder)).map<FacetEntry>((p) => ({
      key: p,
      cn: planetName(p),
      count: planetCount.get(p)!,
    })),
    missionTypes: [...typeCount.keys()].sort(sortFacet([])).map<FacetEntry>((t) => ({
      key: t,
      cn: missionTypeName(t),
      count: typeCount.get(t)!,
    })),
  };

  // —— 没有中文名的清单（灰机词库与 DictCY 都没有这些条目，界面只显示英文）
  const allItemNames = [...new Set(relics.flatMap((r) => r.drops.map((d) => d.item)))];
  const missingCN = allItemNames.filter((it) => !cnName(it)).sort((a, b) => a.localeCompare(b));

  const nameSource: NameSourceInfo = {
    items:
      '灰机 wiki：模块:Translate → Data:UserDict.json（社区词库，优先）；缺失时用 Data:DictCY.tabx 的「国际服名称」列',
    planetsAndMissionTypes: '灰机 wiki api redirects（英文页名 → 中文页名）',
    rule: '没有中文就留 null，界面只显示英文；不推导、不补全、不使用国服名称',
    dictStats: NM.meta?.counts ?? null,
    generatedAt: NM.meta?.generatedAt ?? null,
  };

  const meta: RelicMeta = {
    source: 'https://wiki.warframe.com/wiki/Module:Void/data',
    sourcePage: 'Module:Void/data',
    locationSource: `Module:DropTables/data + ${PAGE_MISSIONS}`,
    nameSource,
    tierOrder: [...TIER_ORDER],
    tierCN: TIER_CN,
    rarityCN: RARITY_CN,
    generatedAt: stats.generatedAt,
    cnCoverage: {
      total: allItemNames.length,
      translated: allItemNames.length - missingCN.length,
      missing: missingCN,
    },
  };

  return { meta, stats, facets, relics: relicRows, items };
}

/* ---------------- 主流程 ---------------- */

export interface SyncOptions {
  offline?: boolean;
  silent?: boolean;
}

export interface SyncResult {
  ok: boolean;
  logs: string[];
  relics: number;
  items: number;
}

/**
 * 执行一次同步。既可以在命令行跑，也可以被 server 直接 import 后调用
 * （避免 spawn 子进程 —— 某些受限环境下 spawn 会被拒绝）。
 */
export async function syncOnce(opts: SyncOptions = {}): Promise<SyncResult> {
  const offline = opts.offline ?? process.argv.includes('--offline');
  const logs: string[] = [];
  const say = (s: string): void => {
    logs.push(s);
    if (!opts.silent) console.log(s);
  };
  const warn = (s: string): void => {
    logs.push(s);
    if (!opts.silent) console.warn(s);
  };

  const readCache = async (file: string, label: string): Promise<string | null> => {
    try {
      return await fs.readFile(file, 'utf8');
    } catch {
      warn(`  ! 缺少本地缓存 ${path.basename(file)}（${label}），本次跳过出处数据`);
      return null;
    }
  };

  let luaText: string;
  let dropsText: string | null;
  let missionsText: string | null;

  if (offline) {
    say('→ 离线模式：读取本地缓存');
    luaText = await fs.readFile(PATHS.rawVoid, 'utf8');
    dropsText = await readCache(PATHS.rawDrops, '掉落表');
    missionsText = await readCache(PATHS.rawMissions, '节点表');
  } else {
    let fetchedVoid: string | null = null;
    let fetchedDrops: string | null = null;
    let fetchedMissions: string | null = null;
    try {
      fetchedVoid = await fetchWikitext(API_URL, 1000, PATHS.rawVoid, 'void-data');
      say(`  ✓ 已缓存 void-data.lua（${fetchedVoid.length} 字符）`);
      fetchedDrops = await fetchWikitext(moduleUrl(PAGE_DROPS), 10000, PATHS.rawDrops, 'drops-data');
      say(`  ✓ 已缓存 drops-data.lua（${fetchedDrops.length} 字符）`);
      fetchedMissions = await fetchWikitext(
        moduleUrl(PAGE_MISSIONS),
        10000,
        PATHS.rawMissions,
        'missions-data',
      );
      say(`  ✓ 已缓存 missions-data.lua（${fetchedMissions.length} 字符）`);
    } catch (err) {
      warn(`  ✗ 在线拉取失败：${(err as Error).message}`);
      warn('    回退到本地缓存');
    }
    luaText = fetchedVoid ?? (await fs.readFile(PATHS.rawVoid, 'utf8'));
    dropsText = fetchedDrops ?? (await readCache(PATHS.rawDrops, '掉落表'));
    missionsText = fetchedMissions ?? (await readCache(PATHS.rawMissions, '节点表'));
  }

  const relics = parseRelics(luaText);
  if (relics.length < 500) {
    throw new Error(`解析异常：只得到 ${relics.length} 个遗物（预期 700+）`);
  }

  const nameMeta = await loadNames();
  if (nameMeta) {
    say(
      `→ 中文名：物品 ${NM.items.size} 条 / 星球 ${NM.planets.size} / 任务类型 ${NM.types.size}` +
        `（来源 ${nameMeta.sources?.items?.page ?? '灰机 wiki'}，生成于 ${nameMeta.generatedAt ?? '未知'}）`,
    );
  }

  let locIndex: Map<string, Map<string, LocEntry>> = new Map();
  if (dropsText && missionsText) {
    try {
      const idx = buildLocationIndex(dropsText, missionsText);
      locIndex = idx.locIndex;
      say(`→ 出处索引：${idx.nodes.length} 个任务节点 / ${idx.tableIndex.size} 张掉落表`);
    } catch (err) {
      warn(`  ✗ 出处数据解析失败：${(err as Error).message}`);
    }
  } else {
    warn('  ! 没有出处数据，本次只更新遗物与物品');
  }

  const payload = buildPayload(relics, locIndex);
  await fs.mkdir(path.dirname(PATHS.relics), { recursive: true });
  await fs.writeFile(PATHS.relics, JSON.stringify(payload, null, 1), 'utf8');
  const kb = ((await fs.stat(PATHS.relics)).size / 1024).toFixed(1);

  say('');
  say(`✓ 解析完成：${relics.length} 个遗物 / ${payload.items.length} 个 Prime 物品`);
  say(`  在库 ${payload.stats.availableRelics} 个，入库 ${payload.stats.vaultedRelics} 个`);
  for (const t of TIER_ORDER) {
    const s = payload.stats.byTier[t];
    if (!s) continue;
    say(`    ${t.padEnd(8)} (${s.cn})  在库 ${s.available}  入库 ${s.vaulted}`);
  }
  say(`✓ 已写出 ${PATHS.relics}（${kb} KB）`);
  say(
    `  出处覆盖：${payload.stats.relicsWithLocations}/${relics.length} 个遗物有出处` +
      `（在库 ${payload.stats.availableWithLocations}/${payload.stats.availableRelics}）`,
  );
  say(`  地图 ${payload.facets.planets.length} 个 / 任务类型 ${payload.facets.missionTypes.length} 种`);

  const cov = payload.meta.cnCoverage;
  say(
    `  中文名：${cov.translated}/${cov.total} 个物品有官方中文名` +
      (cov.missing.length ? `，其余 ${cov.missing.length} 个灰机无中文 → 界面只显示英文` : ''),
  );
  if (cov.missing.length) {
    say(
      `    无中文：${cov.missing.slice(0, 12).join(', ')}` +
        (cov.missing.length > 12
          ? ` …（共 ${cov.missing.length} 个，见 relics.json meta.cnCoverage.missing）`
          : ''),
    );
  }

  return { ok: true, logs, relics: relics.length, items: payload.items.length };
}

/** 直接运行 `node scripts/sync-relics.ts` 时的入口 */
const isDirectRun =
  process.argv[1] !== undefined && path.resolve(process.argv[1]) === PATHS.selfSync;

if (isDirectRun) {
  syncOnce().catch((err: unknown) => {
    console.error('同步失败：', err);
    process.exit(1);
  });
}
