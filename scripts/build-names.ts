/**
 * 中文名数据生成（data/names.json）
 * ------------------------------------------------------------------
 * 中文名全部来自灰机 wiki，绝不手写、不猜、不补。取源顺序：
 *
 *   1) 物品名（优先）← Data:UserDict.json（社区词库，349,909 字节）
 *                经 模块:Translate 的 {{Ch|<英文名>}} 逐名求值，返回中文即收录；
 *                返回英文原名 = 该词条没有中文，交给下一来源
 *   2) 物品名（次选）← Data:DictCY.tabx 的「国际服名称」列（ns3500 增强表格，1186 行）
 *                · 只用国际服列，国服列一律不要
 *                · 国际服名称 == 英文原名 时（战甲/登陆艇等都是这样）视为
 *                  「没有中文」，不收录
 *   3) 星球/任务类型 ← 灰机 api 的 redirects：英文页名会重定向到中文页，
 *                query.redirects[].from/to 就是权威映射
 *   4) 节点名   ← 灰机节点页基本都是英文标题，没有可靠中文源，一律不收录（保持英文）
 *
 * 为什么用 fixture 而不是脚本直接抓：
 *   本机 node 直连 warframe.huijiwiki.com 会被 Cloudflare 挡（HTTP 403
 *   「请稍候…」挑战页），只有带浏览器指纹的抓取通道能取回。所以
 *   data/fixtures/ 下保存原始抓取结果，脚本只做纯本地换算。
 *   要更新中文名：重新抓 fixture，再跑本脚本 + sync-relics。
 *
 * 用法：node scripts/build-names.ts
 */

import fs from 'node:fs/promises';
import path from 'node:path';
import { PATHS } from './lib/paths.ts';

const CJK = /[\u3400-\u9fff]/;

/** 归一化：大小写、& 两侧空格、连续空格。DictCY 里写的是 "Silva& Aegis Prime" */
export function normKey(s: unknown): string {
  return String(s ?? '')
    .toLowerCase()
    .replace(/\s*&\s*/g, '&')
    .replace(/\s+/g, ' ')
    .trim();
}

/** 中文名是否可用：非空、与英文不同、含中日韩汉字 */
export function usableCN(cn: unknown, en: unknown): boolean {
  const c = String(cn ?? '').replace(/&amp;/g, '&').trim();
  if (!c) return false;
  if (normKey(c) === normKey(en)) return false;
  return CJK.test(c);
}

/** DictCY fixture 的一行 */
interface DictRow {
  en: string;
  intl: string;
  cn: string;
  type?: string;
  type1?: string;
  type2?: string;
}

interface DictFixture {
  source?: string;
  fetchedAt?: string;
  rows?: DictRow[];
}

/** Data:UserDict.json 的查询结果（逐名 {{Ch}} 求值得到） */
interface UserDictFixture {
  source?: string;
  fetchedAt?: string;
  method?: string;
  note?: string;
  stats?: { total?: number; translated?: number; sameAsEnglish?: number };
  items?: Record<string, string>;
}

interface RedirectsFixture {
  source?: string;
  fetchedAt?: string;
  planets?: Record<string, string>;
  missionTypes?: Record<string, string>;
  notFound?: string[];
}

/** 生成出来的 names.json */
export interface NamesFile {
  meta: {
    generatedAt: string;
    policy: string[];
    sources: {
      /** 主来源：灰机社区词库（优先） */
      items: { page: string; url: string | undefined; fetchedAt: string | undefined; entries: number };
      /** 次来源：灰机官方对照表的国际服列 */
      dictcy: { page: string; url: string | undefined; fetchedAt: string | undefined; rows: number };
      planetsAndMissionTypes: { api: string | undefined; fetchedAt: string | undefined };
    };
    counts: {
      userDictEntries: number;
      dictRows: number;
      itemsWithCN: number;
      itemsFromUserDict: number;
      itemsFromDictCY: number;
      itemsSameAsEnglish: number;
      itemsSkipped: number;
      planets: number;
      missionTypes: number;
      nodes: number;
    };
  };
  items: Record<string, string>;
  /** 哪些物品的中文名来自社区词库（其余来自 DictCY），用于溯源与界面提示 */
  fromUserDict: string[];
  planets: Record<string, string>;
  missionTypes: Record<string, string>;
  nodes: Record<string, string>;
}

/** 纯函数：把 fixture 换算成 names.json 的内容（便于测试） */
export function buildNamesPayload(
  dict: DictFixture,
  redirects: RedirectsFixture,
  userDict?: UserDictFixture,
): NamesFile {
  const items: Record<string, string> = {};
  const fromUserDict: string[] = [];
  let sameAsEnglish = 0;
  let cnCount = 0;
  let fromDictCY = 0;
  const skipped: string[] = [];

  // ① 社区词库（优先）
  const udItems = userDict?.items ?? {};
  for (const [rawEn, rawCn] of Object.entries(udItems)) {
    const en = String(rawEn ?? '').trim();
    if (!en) continue;
    if (!usableCN(rawCn, en)) continue;
    if (items[en]) continue;
    items[en] = String(rawCn).replace(/&amp;/g, '&').trim();
    fromUserDict.push(en);
    cnCount++;
  }

  // ② DictCY 国际服列（补齐词库没有的）
  for (const row of dict.rows ?? []) {
    const en = String(row.en ?? '').trim();
    const intl = String(row.intl ?? '').trim();
    if (!en) continue;
    if (items[en]) continue; // 词库已给出
    if (!intl || intl === '暂无' || intl === '保留') {
      skipped.push(en);
      continue;
    }
    if (normKey(intl) === normKey(en)) {
      sameAsEnglish++; // 国际服不翻译（战甲、登陆艇…）→ 不收录
      continue;
    }
    items[en] = intl;
    cnCount++;
    fromDictCY++;
  }

  const planets: Record<string, string> = {};
  for (const [en, cn] of Object.entries(redirects.planets ?? {})) {
    if (!cn || normKey(cn) === normKey(en)) continue;
    planets[en] = cn;
  }

  const missionTypes: Record<string, string> = {};
  for (const [en, cn] of Object.entries(redirects.missionTypes ?? {})) {
    if (!cn || normKey(cn) === normKey(en)) continue;
    missionTypes[en] = cn;
  }

  const udEntries = Object.keys(udItems).length;

  return {
    meta: {
      generatedAt: new Date().toISOString().slice(0, 10),
      policy: [
        '物品中文名优先取灰机社区词库 Data:UserDict.json（经 模块:Translate 逐名求值）',
        '词库没有中文时，次选 Data:DictCY.tabx 的「国际服名称」列；国服名称一律不用',
        '来源返回英文原名 → 视为无中文，界面只显示英文',
        '查不到中文 → 留空，界面只显示英文；不做任何后缀推导或补全',
        '节点名无可靠中文源，全部保持英文',
      ],
      sources: {
        items: {
          page: '模块:Translate → Data:UserDict.json（社区词库，优先）',
          url: userDict?.source,
          fetchedAt: userDict?.fetchedAt,
          entries: udEntries,
        },
        dictcy: {
          page: 'Data:DictCY.tabx（官方对照表，次选）',
          url: dict.source,
          fetchedAt: dict.fetchedAt,
          rows: (dict.rows ?? []).length,
        },
        planetsAndMissionTypes: { api: redirects.source, fetchedAt: redirects.fetchedAt },
      },
      counts: {
        userDictEntries: udEntries,
        dictRows: (dict.rows ?? []).length,
        itemsWithCN: cnCount,
        itemsFromUserDict: fromUserDict.length,
        itemsFromDictCY: fromDictCY,
        itemsSameAsEnglish: sameAsEnglish,
        itemsSkipped: skipped.length,
        planets: Object.keys(planets).length,
        missionTypes: Object.keys(missionTypes).length,
        nodes: 0,
      },
    },
    items,
    fromUserDict,
    planets,
    missionTypes,
    nodes: {},
  };
}

/** 主流程：读 fixture → 写 data/names.json */
export async function buildNames(): Promise<NamesFile> {
  const dict = JSON.parse(await fs.readFile(PATHS.fixtureDictCY, 'utf8')) as DictFixture;
  const redirects = JSON.parse(await fs.readFile(PATHS.fixtureRedirects, 'utf8')) as RedirectsFixture;

  let userDict: UserDictFixture | undefined;
  try {
    userDict = JSON.parse(await fs.readFile(PATHS.fixtureUserDict, 'utf8')) as UserDictFixture;
  } catch {
    console.warn('⚠ 没有 data/fixtures/userdict.json，只用 DictCY 生成（覆盖率会更低）');
  }

  const payload = buildNamesPayload(dict, redirects, userDict);

  await fs.mkdir(path.dirname(PATHS.names), { recursive: true });
  await fs.writeFile(PATHS.names, JSON.stringify(payload, null, 1), 'utf8');

  const kb = ((await fs.stat(PATHS.names)).size / 1024).toFixed(1);
  const c = payload.meta.counts;
  console.log(`✓ 已写出 ${PATHS.names}（${kb} KB）`);
  console.log(`  合计有中文物品 ${c.itemsWithCN} 个`);
  console.log(`    来自社区词库 UserDict ${c.itemsFromUserDict} 个（查询 ${c.userDictEntries} 条）`);
  console.log(`    来自对照表 DictCY ${c.itemsFromDictCY} 个（${c.dictRows} 行）`);
  console.log(`    国际服名==英文（不算中文） ${c.itemsSameAsEnglish} 个 / 空值·暂无 ${c.itemsSkipped} 个`);
  console.log(`  星球 ${c.planets} 个 / 任务类型 ${c.missionTypes} 种`);
  return payload;
}

/** 直接运行时的入口 */
const isDirectRun =
  process.argv[1] !== undefined && path.resolve(process.argv[1]) === PATHS.selfBuildNames;

if (isDirectRun) {
  buildNames().catch((err: unknown) => {
    console.error('生成失败：', err);
    process.exit(1);
  });
}
