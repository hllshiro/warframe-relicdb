#!/usr/bin/env node
/**
 * Warframe 遗物数据库 —— 数据同步脚本
 * ------------------------------------------------------------------
 * 数据源：wiki.warframe.com 的 Module:Void/data（Lua 模块，含全部遗物 + 掉落 + 入库状态）
 *
 * 用法：
 *   node sync.mjs            # 同步数据，写出 relics.json
 *   node sync.mjs --offline  # 不联网，用同目录缓存的 void-data.lua 重新解析
 *
 * 注意：本脚本必须用 node 运行。在部分 Windows 环境下 Invoke-WebRequest / curl
 *      对 wiki.warframe.com 会 SSL 握手失败（SEC_E_NO_CREDENTIALS），node 的
 *      fetch 则正常。
 */

import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseLuaTable, luaArr, luaEntries } from './lua-parse.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const NAMES_JSON = path.join(__dirname, 'cn-names.json');
const CACHE_LUA = path.join(__dirname, 'void-data.lua');
const CACHE_DROPS = path.join(__dirname, 'drops-data.lua');
const CACHE_MISSIONS = path.join(__dirname, 'missions-data.lua');
const OUT_JSON = path.join(__dirname, 'relics.json');

const API_URL =
  'https://wiki.warframe.com/api.php?action=parse&page=Module:Void/data' +
  '&prop=wikitext&format=json&formatversion=2';

/** 出处数据（地点/任务类型/轮次）来自这两个模块 */
const PAGE_DROPS = 'Module:DropTables/data';
const PAGE_MISSIONS = 'Module:Missions/data';
const moduleUrl = (page) =>
  'https://wiki.warframe.com/api.php?action=parse&page=' + encodeURIComponent(page) +
  '&prop=wikitext&format=json&formatversion=2';

const TIER_ORDER = ['Lith', 'Meso', 'Neo', 'Axi', 'Requiem'];
const TIER_CN = { Lith: '古纪', Meso: '中纪', Neo: '前纪', Axi: '后纪', Requiem: '安魂' };
const RARITY_CN = { Common: '常见', Uncommon: '少见', Rare: '稀有' };

/** 中文部件名对照（用于界面显示，未收录的原样显示） */
const PART_CN = {
  'Blueprint': '蓝图',
  'Stock': '枪托',
  'Barrel': '枪管',
  'Receiver': '枪机',
  'Blade': '刀刃',
  'Handle': '握柄',
  'Grip': '握把',
  'Lower Limb': '下弓臂',
  'Upper Limb': '上弓臂',
  'String': '弓弦',
  'Chassis Blueprint': '机体蓝图',
  'Neuroptics Blueprint': '头部神经光元蓝图',
  'Systems Blueprint': '系统蓝图',
  'Head': '头部',
  'Carapace': '甲壳',
  'Systems': '系统',
  'Harness Blueprint': '背带蓝图',
  'Wings Blueprint': '机翼蓝图',
  'Link': '连接件',
  'Pouch': '弹袋',
  'Stars': '星镖',
  'Blades': '刃爪',
  'Gauntlet': '护手',
  'Hilt': '刀柄',
  'Upper Limb ': '上弓臂',
};

/* ---------------- 中文名（完全来自灰机 wiki，见 build-names.mjs） ---------------- */

/** 归一化键：大小写、& 两侧空格、连续空格 —— DictCY 里写的是 "Silva& Aegis Prime" */
const normKey = (s) =>
  String(s ?? '').toLowerCase().replace(/\s*&\s*/g, '&').replace(/\s+/g, ' ').trim();

/** 运行时索引：归一化英文 -> 中文 */
const NM = {
  items: new Map(),
  planets: new Map(),
  types: new Map(),
  nodes: new Map(),
  meta: null,
  loaded: false,
};

/**
 * 载入 cn-names.json。文件由 build-names.mjs 从灰机 DictCY + redirects 生成。
 * 载入失败不阻塞同步，只是全部退回英文。
 */
async function loadNames() {
  try {
    const raw = JSON.parse(await fs.readFile(NAMES_JSON, 'utf8'));
    for (const [en, cn] of Object.entries(raw.items ?? {})) NM.items.set(normKey(en), cn);
    for (const [en, cn] of Object.entries(raw.planets ?? {})) NM.planets.set(normKey(en), cn);
    for (const [en, cn] of Object.entries(raw.missionTypes ?? {})) NM.types.set(normKey(en), cn);
    for (const [en, cn] of Object.entries(raw.nodes ?? {})) NM.nodes.set(normKey(en), cn);
    NM.meta = raw.meta ?? null;
    NM.loaded = true;
    return NM.meta;
  } catch (err) {
    console.warn(`  ! 读不到 cn-names.json（${err.message}），中文名全部留空`);
    NM.loaded = false;
    return null;
  }
}

/** 物品中文名；没有就返回 null —— 绝不回退英文、绝不推导 */
function cnName(en) {
  return NM.items.get(normKey(en)) ?? null;
}
/** 星球中文名；没有就 null */
function planetName(en) {
  return NM.planets.get(normKey(en)) ?? null;
}
/** 任务类型中文名；没有就 null */
function missionTypeName(en) {
  return NM.types.get(normKey(en)) ?? null;
}
/** 节点中文名；没有就 null */
function nodeName(en) {
  return NM.nodes.get(normKey(en)) ?? null;
}

/** 安魂遗物（Requiem Eterna）里的安魂符号与特殊奖励 */
const REQUIEM_MODS = new Set(['Fass', 'Jahu', 'Khra', 'Lohk', 'Netra', 'Ris', 'Vome', 'Xata']);
const EXTRA_KINDS = {
  'Kuva': '资源',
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
  'Koumei', 'Qorvex', 'Temple', 'Uriel', 'Oraxia', 'Nova',
]);
/** Archwing 部件组 */
const ARCHWINGS = new Set(['Odonata', 'Elytron', 'Itzal', 'Amesha']);
/** 守护（Sentinel）与宠物 */
const COMPANIONS = new Set([
  'Carrier', 'Dethcube', 'Helios', 'Shade', 'Wyrm', 'Djinn', 'Diriga', 'Taxon',
  'Deathcube', 'Nautilus', 'Kavasa', 'Vulklok', 'Djinn',
]);
/** 已知近战武器 */
const MELEE = new Set([
  'Ankyros', 'Bo', 'Corufell', 'Dakra', 'Fang', 'Galatine', 'Glaive', 'Gram',
  'Hikou', 'Kestrel', 'Kogake', 'Kronen', 'Masseter', 'Nami Skyla', 'Nikana',
  'Orthos', 'Reaper', 'Sarofang', 'Scindo', 'Spira', 'Tekko', 'Venato', 'Venka',
  'Dual Kamas', 'Dual Keres', 'Dual Zoren', 'Destreza', 'Fragor', 'Furax',
  'Guandao', 'Gunsen', 'Karyst', 'Ninkondi', 'Okina', 'Pangolin', 'Quassus',
  'Redeemer', 'Silva & Aegis', 'Tatsu', 'Tipedo', 'Volnus', 'Cobra & Crane',
  'Kogake', 'Kronen', 'Skana', 'Prisma', 'War', 'Hate', 'Broken',
]);
/** 已知副武器（手枪类） */
const SECONDARY = new Set([
  'Afuris', 'Akbolto', 'Akbronco', 'Akjagara', 'Aklex', 'Akmagnus', 'Aksomati',
  'Akstiletto', 'Akvasto', 'Ballistica', 'Bronco', 'Euphona', 'Hystrix',
  'Knell', 'Lex', 'Magnus', 'Pandero', 'Pyrana', 'Sicarus', 'Vasto', 'Velox',
  'Zakti', 'Zylok', 'Viper', 'Furis', 'Lato', 'Detron', 'Twin Grakatas',
  'Marelok', 'Bolto',
]);

/** 物品分类推断 */
function classify(item) {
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

async function fetchWikitext(url, minLen, cachePath, label) {
  process.stdout.write(`→ 拉取 ${url}\n`);
  const res = await fetch(url, {
    headers: { 'User-Agent': 'RelicDB/1.0 (+local tool)' },
  });
  if (!res.ok) throw new Error(`HTTP ${res.status} ${res.statusText}`);
  const json = await res.json();
  const wikitext = json?.parse?.wikitext;
  if (typeof wikitext !== 'string' || wikitext.length < minLen) {
    throw new Error(`${label} 返回内容异常（wikitext 为空或过短）`);
  }
  await fs.writeFile(cachePath, wikitext, 'utf8');
  return wikitext;
}

async function fetchLua() {
  const wikitext = await fetchWikitext(API_URL, 1000, CACHE_LUA, 'void-data');
  console.log(`  ✓ 已缓存 void-data.lua（${wikitext.length} 字符）`);
  return wikitext;
}

async function fetchDrops() {
  const wikitext = await fetchWikitext(moduleUrl(PAGE_DROPS), 10000, CACHE_DROPS, 'drops-data');
  console.log(`  ✓ 已缓存 drops-data.lua（${wikitext.length} 字符）`);
  return wikitext;
}

async function fetchMissions() {
  const wikitext = await fetchWikitext(moduleUrl(PAGE_MISSIONS), 10000, CACHE_MISSIONS, 'missions-data');
  console.log(`  ✓ 已缓存 missions-data.lua（${wikitext.length} 字符）`);
  return wikitext;
}

/* ---------------- 解析 ---------------- */

/**
 * 把 Lua 表文本切成 { name, body } 条目。
 * 只对 RelicData 一级做切分，不依赖任何 Lua 解析器。
 */
function parseRelics(luaText) {
  const startIdx = luaText.indexOf('RelicData = {');
  if (startIdx < 0) throw new Error('找不到 RelicData 表');
  const body = luaText.slice(startIdx);

  // 一级条目锚点：  ["Axi A21"] = {
  const anchor = /\["([^"\]]+)"\]\s*=\s*\{/g;
  const marks = [];
  let m;
  while ((m = anchor.exec(body)) !== null) marks.push({ name: m[1], at: m.index });

  const relics = [];
  for (let i = 0; i < marks.length; i++) {
    const seg = body.slice(marks[i].at, i + 1 < marks.length ? marks[i + 1].at : body.length);
    const pick = (re) => {
      const g = seg.match(re);
      return g ? g[1] : null;
    };
    const tier = pick(/Tier\s*=\s*"([^"]+)"/) ?? marks[i].name.split(' ')[0];
    const vaulted = pick(/Vaulted\s*=\s*"([^"]+)"/);
    const introduced = pick(/Introduced\s*=\s*"([^"]+)"/) ?? '';
    const isBaro = /IsBaro\s*=\s*true/.test(seg);

    const drops = [];
    const dropRe =
      /Item\s*=\s*"([^"]+)"[\s\S]*?Part\s*=\s*"([^"]*)"[\s\S]*?Rarity\s*=\s*"([^"]+)"/g;
    let d;
    while ((d = dropRe.exec(seg)) !== null) {
      drops.push({ item: d[1], part: d[2], rarity: d[3] });
    }
    // 有些掉落条目带 ItemCount
    relics.push({ name: marks[i].name, tier, vaulted, introduced, isBaro, drops });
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
const LANDSCAPE_TABLES = {
  Earth: [
    { alias: 'Cetus Bounty', name: 'Cetus Bounty', type: 'Cetus Bounty' },
    { alias: 'Cetus Bounty (Steel Path)', name: 'Cetus Bounty (Steel Path)', type: 'Cetus Bounty' },
    { alias: 'Ghoul Bounty', name: 'Ghoul Bounty', type: 'Ghoul Bounty' },
  ],
  Venus: [
    { alias: 'Orb Vallis Bounty', name: 'Orb Vallis Bounty', type: 'Orb Vallis Bounty' },
    { alias: 'Orb Vallis Bounty (Steel Path)', name: 'Orb Vallis Bounty (Steel Path)', type: 'Orb Vallis Bounty' },
  ],
};

/**
 * 掉落表中形如 `{ "Meso Y2", "Relic", 2.65 }` 的遗物条目；
 * 名字可能带 `(Radiant)` 后缀（即必得光辉版的特殊来源），这里去掉后缀单独标记。
 * @returns {{relic:string, chance:number, radiant:boolean}[]}
 */
function relicItemsOf(list) {
  const out = [];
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
function relicItemsOfTable(table) {
  if (!table) return [];
  const out = [];
  if (table.Rewards) {
    for (const [, list] of luaEntries(table.Rewards)) out.push(...relicItemsOf(list));
  }
  if (table.Relics) out.push(...relicItemsOf(table.Relics));
  return out;
}

/**
 * 建立「掉落表 alias → 地点」索引，并汇总「遗物 → 出处」。
 * 逻辑对应 wiki 的 Module:DropTables：
 *   - 遍历 MissionDetails，跳过没有掉落表的节点；
 *   - 优先用 DropTableAlias，没有则用 CacheDropTableAlias；
 *   - 开放地形另外挂上赏金表。
 * @param {string} dropsText  Module:DropTables/data 的 wikitext
 * @param {string} missionsText Module:Missions/data 的 wikitext
 */
function buildLocationIndex(dropsText, missionsText) {
  const dropData = parseLuaTable(dropsText, 'DropData');
  const missionData = parseLuaTable(missionsText, 'MissionData');
  const details = luaArr(missionData.MissionDetails);

  // —— 1. 节点 → 掉落表
  const tableIndex = new Map(); // alias -> 节点信息数组
  const addTable = (alias, info) => {
    if (!alias) return;
    if (!tableIndex.has(alias)) tableIndex.set(alias, []);
    tableIndex.get(alias).push(info);
  };

  const nodes = [];
  for (const m of details) {
    if (!m || !m.Name) continue;
    const node = {
      name: m.Name,
      link: m.Link || m.Name,
      planet: m.Planet || '',
      type: m.Type || '',
      tileset: m.Tileset || '',
      enemy: m.Enemy || '',
      minLevel: typeof m.MinLevel === 'number' ? m.MinLevel : null,
      maxLevel: typeof m.MaxLevel === 'number' ? m.MaxLevel : null,
      darkSector: Boolean(m.IsDarkSector),
      archwing: Boolean(m.IsArchwing),
      hidden: Boolean(m.IsHidden),
      nodeCN: '',
    };
    nodes.push(node);
    const primary = m.DropTableAlias;
    const fallback = m.CacheDropTableAlias;
    if (primary === LANDSCAPE) {
      for (const extra of LANDSCAPE_TABLES[node.planet] ?? []) {
        addTable(extra.alias, { ...node, type: extra.type, via: extra.name });
      }
      if (fallback) addTable(fallback, node);
    } else if (primary || fallback) {
      addTable(primary || fallback, node);
    }
    if (m.ExtraDropTableAlias) addTable(m.ExtraDropTableAlias, { ...node, via: m.ExtraDropTableAlias });
  }

  // —— 1.5 没挂在任何节点上的掉落表（赏金、赤毒虹吸、面纱比邻星兴趣点等），
  //        退化为「地图: 类型」形式的地点，避免这些遗物找不到出处。
  const usedAliases = new Set(tableIndex.keys());
  const inferPlanet = (hint) => {
    const h = String(hint ?? '');
    for (const [re, planet] of [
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
    ]) {
      if (re.test(h)) return planet;
    }
    return '';
  };
  for (const [key, table] of Object.entries(dropData.Missions ?? {})) {
    if (!table || table._IgnoreEntry) continue;
    const alias = table.Alias || key;
    if (usedAliases.has(alias) || usedAliases.has(key)) continue;
    if (!table.Rewards && !table.Relics && !table.RelicChance) continue;
    const label = table.Name || alias;
    addTable(alias, {
      name: label,
      link: label,
      planet: inferPlanet(label) || inferPlanet(alias) || inferPlanet(key) || 'Kuva Fortress',
      type: table.Type || label,
      via: label,
      synthetic: true,
    });
    usedAliases.add(alias);
  }

  // —— 2. 掉落表 → 遗物
  const missionsTables = dropData.Missions ?? {};
  const tableMeta = new Map();
  for (const [key, table] of Object.entries(missionsTables)) {
    if (!table || table._IgnoreEntry) continue;
    const items = relicItemsOfTable(table);
    if (!items.length) continue;
    const alias = table.Alias || key;
    tableMeta.set(alias, { key, name: table.Name || alias, type: table.Type || '' });
    // 键名可能与 Alias 不一致（如 ConjunctionSurvival1Extra），两处都要挂
    if (key !== alias && !tableMeta.has(key)) tableMeta.set(key, tableMeta.get(alias));
  }

  // —— 3. 汇总遗物 → 出处
  const locIndex = new Map(); // relic name -> Map(key -> loc)
  const addLoc = (relic, loc) => {
    if (!locIndex.has(relic)) locIndex.set(relic, new Map());
    const bucket = locIndex.get(relic);
    const key = locKey(loc);
    const prev = bucket.get(key);
    if (!prev) {
      bucket.set(key, loc);
    } else {
      // 同一节点可能有多个轮次/不同概率，取更高的那个
      if (loc.chance != null && (prev.chance == null || loc.chance > prev.chance)) {
        prev.chance = loc.chance;
        prev.rotation = loc.rotation;
      }
      prev.radiant = prev.radiant || loc.radiant;
    }
  };

  for (const [alias, metas] of tableMeta) {
    const table = missionsTables[metas.key];
    if (!table) continue;
    const nodesForTable = tableIndex.get(alias) ?? [];
    for (const [rotation, list] of luaEntries(table.Rewards ?? {})) {
      for (const item of relicItemsOf(list)) {
        for (const node of nodesForTable) {
          addLoc(item.relic, {
            planet: node.planet,
            node: node.name,
            nodeCN: '',
            type: node.type,
            minLevel: node.minLevel ?? null,
            maxLevel: node.maxLevel ?? null,
            darkSector: node.darkSector,
            archwing: node.archwing,
            synthetic: Boolean(node.synthetic),
            rotation: list.length > 1 ? String(rotation) : '',
            chance: item.chance,
            radiant: item.radiant,
          });
        }
      }
    }
    // 赏金类掉落表用 Relics（非轮次表）：没有轮次概念
    for (const item of relicItemsOf(table.Relics ?? {})) {
      for (const node of nodesForTable) {
        addLoc(item.relic, {
          planet: node.planet,
          node: node.name,
          nodeCN: '',
          type: node.type,
          minLevel: node.minLevel ?? null,
          maxLevel: node.maxLevel ?? null,
          darkSector: node.darkSector,
          archwing: node.archwing,
          synthetic: Boolean(node.synthetic),
          rotation: '',
          chance: item.chance,
          radiant: item.radiant,
        });
      }
    }
  }

  return { nodes, tableIndex, tableMeta, locIndex };
}

function locKey(loc) {
  return `${loc.planet}|${loc.node}|${loc.type}|${loc.rotation ?? ''}`;
}


function buildPayload(relics, locIndex = new Map()) {
  const availSet = new Set(relics.filter((r) => !r.vaulted).map((r) => r.name));

  /** 某个遗物的出处列表（已中文化 + 排序） */
  const locationsOf = (name) => {
    const bucket = locIndex.get(name);
    if (!bucket) return [];
    return [...bucket.values()]
      .map((loc) => ({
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

  // —— 遗物列表（按档位 + 编号排序）
  const sorted = [...relics].sort((a, b) => {
    const ta = TIER_ORDER.indexOf(a.tier);
    const tb = TIER_ORDER.indexOf(b.tier);
    if (ta !== tb) return ta - tb;
    const [la, na] = splitName(a.name);
    const [lb, nb] = splitName(b.name);
    if (la !== lb) return la.localeCompare(lb);
    return na - nb;
  });

  const relicRows = sorted.map((r) => {
    const byRarity = { Common: [], Uncommon: [], Rare: [] };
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
      tier: r.tier,
      tierCN: TIER_CN[r.tier] ?? r.tier,
      code: r.name.split(' ').slice(1).join(' '),
      vaulted: Boolean(r.vaulted),
      vaultedIn: r.vaulted ?? '',
      introduced: r.introduced,
      isBaro: r.isBaro,
      status: r.vaulted ? 'vaulted' : 'available',
      drops: r.drops.map((d) => {
        const itemCN = cnName(d.item);
        const full = d.part ? `${d.item} ${d.part}` : d.item;
        return {
          item: d.item,
          itemCN,
          part: d.part,
          partCN: PART_CN[d.part] ?? d.part,
          full,
          fullCN: itemCN ? (d.part ? `${itemCN} ${PART_CN[d.part] ?? d.part}` : itemCN) : null,
          rarity: d.rarity,
          rarityCN: RARITY_CN[d.rarity] ?? d.rarity,
        };
      }),
      common: byRarity.Common,
      uncommon: byRarity.Uncommon,
      rare: byRarity.Rare,
      locations: locationsOf(r.name),
    };
  });

  // —— 物品（部件 → 出处遗物）视图
  const itemMap = new Map();
  for (const r of relics) {
    for (const d of r.drops) {
      if (!itemMap.has(d.item)) {
        itemMap.set(d.item, {
          item: d.item,
          category: classify(d.item),
          parts: new Map(),
        });
      }
      const entry = itemMap.get(d.item);
      const key = d.part || '';
      if (!entry.parts.has(key)) {
        entry.parts.set(key, {
          part: key,
          partCN: PART_CN[key] ?? key,
          sources: [],
        });
      }
      entry.parts.get(key).sources.push({
        relic: r.name,
        tier: r.tier,
        rarity: d.rarity,
        vaulted: Boolean(r.vaulted),
      });
    }
  }

  const items = [...itemMap.values()]
    .map((it) => {
      const parts = [...it.parts.values()].map((p) => {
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
  const stats = {
    generatedAt: new Date().toISOString(),
    totalRelics: relics.length,
    availableRelics: relics.filter((r) => !r.vaulted).length,
    vaultedRelics: relics.filter((r) => r.vaulted).length,
    byTier: TIER_ORDER.reduce((acc, t) => {
      acc[t] = {
        cn: TIER_CN[t],
        available: relics.filter((r) => r.tier === t && !r.vaulted).length,
        vaulted: relics.filter((r) => r.tier === t && r.vaulted).length,
      };
      return acc;
    }, {}),
    totalItems: items.length,
    obtainableItems: items.filter((i) => i.obtainable).length,
    relicsWithLocations: relicRows.filter((r) => r.locations.length > 0).length,
    availableWithLocations: relicRows.filter((r) => !r.vaulted && r.locations.length > 0).length,
  };

  // —— 出处维度（地图 / 任务类型）汇总，供前端筛选器使用
  const planetCount = new Map();
  const typeCount = new Map();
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
  const sortFacet = (order) => (a, b) => {
    const ia = order.indexOf(a);
    const ib = order.indexOf(b);
    if (ia !== ib) return (ia < 0 ? 999 : ia) - (ib < 0 ? 999 : ib);
    return a.localeCompare(b);
  };
  const facets = {
    planets: [...planetCount.keys()].sort(sortFacet(planetOrder)).map((p) => ({
      key: p,
      cn: planetName(p),
      count: planetCount.get(p),
    })),
    missionTypes: [...typeCount.keys()].sort(sortFacet([])).map((t) => ({
      key: t,
      cn: missionTypeName(t),
      count: typeCount.get(t),
    })),
  };

  // —— 没有官方中文名的清单（灰机 DictCY 没有这些条目，界面只显示英文）
  const missingCN = [...new Set(relics.flatMap((r) => r.drops.map((d) => d.item)))]
    .filter((it) => !cnName(it))
    .sort((a, b) => a.localeCompare(b));

  return {
    meta: {
      source: 'https://wiki.warframe.com/wiki/Module:Void/data',
      sourcePage: 'Module:Void/data',
      locationSource: `Module:DropTables/data + ${PAGE_MISSIONS}`,
      nameSource: {
        items: 'Data:DictCY.tabx 的「国际服名称」列（灰机 wiki）',
        planetsAndMissionTypes: '灰机 wiki api redirects（英文页名 → 中文页名）',
        rule: '没有中文就留 null，界面只显示英文；不推导、不补全、不使用国服名称',
        dictStats: NM.meta?.counts ?? null,
        generatedAt: NM.meta?.generatedAt ?? null,
      },
      tierOrder: TIER_ORDER,
      tierCN: TIER_CN,
      rarityCN: RARITY_CN,
      generatedAt: stats.generatedAt,
      cnCoverage: {
        total: new Set(relics.flatMap((r) => r.drops.map((d) => d.item))).size,
        translated: new Set(relics.flatMap((r) => r.drops.map((d) => d.item))).size - missingCN.length,
        missing: missingCN,
      },
    },
    stats,
    facets,
    relics: relicRows,
    items,
  };
}

function splitName(name) {
  const parts = name.split(' ');
  const letter = parts[1] ?? '';
  const num = Number(parts[2] ?? 0);
  return [letter, Number.isFinite(num) ? num : 0];
}

function byRelicName(a, b) {
  const ta = TIER_ORDER.indexOf(a.split(' ')[0]);
  const tb = TIER_ORDER.indexOf(b.split(' ')[0]);
  if (ta !== tb) return ta - tb;
  const [la, na] = splitName(a);
  const [lb, nb] = splitName(b);
  if (la !== lb) return la.localeCompare(lb);
  return na - nb;
}

/* ---------------- 主流程 ---------------- */

/**
 * 执行一次同步。既可以在命令行跑（`node sync.mjs`），
 * 也可以被 serve.mjs 直接 import 后调用（避免 spawn 子进程）。
 * @returns {Promise<{ok:boolean, logs:string[], relics?:number, items?:number}>}
 */
export async function syncOnce(opts = {}) {
  const offline = opts.offline ?? process.argv.includes('--offline');
  const logs = [];
  const say = (s) => { logs.push(s); if (!opts.silent) console.log(s); };
  const warn = (s) => { logs.push(s); if (!opts.silent) console.warn(s); };

  const readCache = async (file, label) => {
    try {
      return await fs.readFile(file, 'utf8');
    } catch {
      warn(`  ! 缺少本地缓存 ${path.basename(file)}（${label}），本次跳过出处数据`);
      return null;
    }
  };

  let luaText, dropsText, missionsText;
  if (offline) {
    say('→ 离线模式：读取本地缓存');
    luaText = await fs.readFile(CACHE_LUA, 'utf8');
    dropsText = await readCache(CACHE_DROPS, '掉落表');
    missionsText = await readCache(CACHE_MISSIONS, '节点表');
  } else {
    const buf = [];
    const orig = process.stdout.write.bind(process.stdout);
    process.stdout.write = (chunk) => { buf.push(String(chunk)); return true; };
    try {
      luaText = await fetchLua();
      dropsText = await fetchDrops();
      missionsText = await fetchMissions();
    } catch (err) {
      warn(`  ✗ 在线拉取失败：${err.message}`);
      warn('    回退到本地缓存');
    } finally {
      process.stdout.write = orig;
    }
    for (const l of buf) say(l.replace(/\n$/, ''));
    if (!luaText) luaText = await fs.readFile(CACHE_LUA, 'utf8');
    if (!dropsText) dropsText = await readCache(CACHE_DROPS, '掉落表');
    if (!missionsText) missionsText = await readCache(CACHE_MISSIONS, '节点表');
  }

  const relics = parseRelics(luaText);
  if (relics.length < 500) {
    throw new Error(`解析异常：只得到 ${relics.length} 个遗物（预期 700+）`);
  }

  const nameMeta = await loadNames();
  if (nameMeta) {
    say(`→ 中文名：物品 ${NM.items.size} 条 / 星球 ${NM.planets.size} / 任务类型 ${NM.types.size}` +
        `（来源 ${nameMeta.sources?.items?.page ?? 'DictCY'}，生成于 ${nameMeta.generatedAt}）`);
  }

  let locIndex = new Map();
  if (dropsText && missionsText) {
    try {
      const idx = buildLocationIndex(dropsText, missionsText);
      locIndex = idx.locIndex;
      say(`→ 出处索引：${idx.nodes.length} 个任务节点 / ${idx.tableIndex.size} 张掉落表`);
    } catch (err) {
      warn(`  ✗ 出处数据解析失败：${err.message}`);
    }
  } else {
    warn('  ! 没有出处数据，本次只更新遗物与物品');
  }

  const payload = buildPayload(relics, locIndex);
  await fs.writeFile(OUT_JSON, JSON.stringify(payload, null, 1), 'utf8');
  const kb = ((await fs.stat(OUT_JSON)).size / 1024).toFixed(1);

  say('');
  say(`✓ 解析完成：${relics.length} 个遗物 / ${payload.items.length} 个 Prime 物品`);
  say(`  在库 ${payload.stats.availableRelics} 个，入库 ${payload.stats.vaultedRelics} 个`);
  for (const t of TIER_ORDER) {
    const s = payload.stats.byTier[t];
    say(`    ${t.padEnd(8)} (${s.cn})  在库 ${s.available}  入库 ${s.vaulted}`);
  }
  say(`✓ 已写出 ${OUT_JSON}（${kb} KB）`);
  say(`  出处覆盖：${payload.stats.relicsWithLocations}/${relics.length} 个遗物有出处` +
      `（在库 ${payload.stats.availableWithLocations}/${payload.stats.availableRelics}）`);
  say(`  地图 ${payload.facets.planets.length} 个 / 任务类型 ${payload.facets.missionTypes.length} 种`);
  const cov = payload.meta.cnCoverage;
  say(`  中文名：${cov.translated}/${cov.total} 个物品有官方中文名` +
      (cov.missing.length ? `，其余 ${cov.missing.length} 个灰机无中文 → 界面只显示英文` : ''));
  if (cov.missing.length) {
    say(`    无中文：${cov.missing.slice(0, 12).join(', ')}` +
        (cov.missing.length > 12 ? ` …（共 ${cov.missing.length} 个，见 relics.json meta.cnCoverage.missing）` : ''));
  }

  return { ok: true, logs, relics: relics.length, items: payload.items.length };
}

/** 直接运行 `node sync.mjs` 时的入口 */
const isDirectRun = process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1]);
if (isDirectRun) {
  syncOnce().catch((err) => {
    console.error('同步失败：', err);
    process.exit(1);
  });
}

