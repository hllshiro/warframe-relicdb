/**
 * 冒烟测试：不依赖浏览器也不起服务，直接校验**数据契约**与前端纯计算模块。
 *
 *   node scripts/smoke-test.ts
 *
 * 覆盖：
 *  1. data/relics.json 结构与关键计数（800 遗物 / 41 在库 / 176 物品 / 51 可凑齐）
 *  2. 遗物 ↔ 物品的双向一致性（每个 drop 都能在 items 里找到，每个 part 的 sources 都指向真实遗物）
 *  3. 中文名策略（itemCN 要么是空，要么不含 ASCII 之外的臆造；fullCN 与 itemCN 前缀一致）
 *  4. facets 的计数与在库遗物一致
 *  5. data/versions.json 的结构与覆盖
 *  6. 按版本视图的分类排序（直接跑 src/features/relics/versions.ts）
 *
 * 旧的 Node 服务端（server/）已在 v2 重构里删除：接口由 Go 侧通过 MyGo IPC 提供，
 * 它的契约由 `go test ./...` 与 `--selftest` 覆盖，本脚本不再起端口、不再打 /api/*。
 */
import fs from 'node:fs/promises';
import type { RelicDataset } from '../shared/types.ts';
import { PATHS } from './lib/paths.ts';

let pass = 0;
let fail = 0;

function ok(name: string, detail = ''): void {
  pass += 1;
  console.log(`  ✓ ${name}${detail ? `  ${detail}` : ''}`);
}

function bad(name: string, detail: string): void {
  fail += 1;
  console.error(`  ✗ ${name}  ${detail}`);
}

function check(name: string, cond: boolean, detail = ''): void {
  if (cond) ok(name, detail);
  else bad(name, detail || '断言失败');
}

async function loadDataset(): Promise<RelicDataset> {
  const raw = await fs.readFile(PATHS.relics, 'utf8');
  return JSON.parse(raw) as RelicDataset;
}

async function testDataset(): Promise<RelicDataset> {
  console.log('\n[1] 数据集结构');
  const data = await loadDataset();
  check('顶层字段齐全', ['meta', 'stats', 'facets', 'relics', 'items'].every((k) => k in data));
  check('遗物 800 个', data.relics.length === 800, `实际 ${data.relics.length}`);
  check('在库 41 个', data.stats.availableRelics === 41, `实际 ${data.stats.availableRelics}`);
  check('Prime 物品 176 个', data.stats.totalItems === 176, `实际 ${data.stats.totalItems}`);
  check('可凑齐 51 个', data.stats.obtainableItems === 51, `实际 ${data.stats.obtainableItems}`);
  check('部件行 607 行', data.items.reduce((n, it) => n + it.parts.length, 0) === 607);

  console.log('\n[2] 遗物 ↔ 物品一致性');
  const itemNames = new Set(data.items.map((it) => it.item));
  const relicNames = new Set(data.relics.map((r) => r.name));
  const missingItems = new Set<string>();
  const missingRelics = new Set<string>();
  let dropCount = 0;
  for (const relic of data.relics) {
    for (const drop of relic.drops) {
      dropCount += 1;
      if (!itemNames.has(drop.item)) missingItems.add(drop.item);
    }
  }
  for (const item of data.items) {
    for (const part of item.parts) {
      for (const source of part.sources) if (!relicNames.has(source)) missingRelics.add(source);
      for (const source of part.availableFrom) {
        if (!relicNames.has(source)) missingRelics.add(source);
        const relic = data.relics.find((r) => r.name === source);
        if (relic?.vaulted) bad(`availableFrom 指向已入库遗物：${source}`, part.full);
      }
    }
  }
  check('所有 drop 的 item 都在 items 中', missingItems.size === 0, [...missingItems].slice(0, 5).join(', '));
  check('所有 part 的 sources 都是真实遗物', missingRelics.size === 0, [...missingRelics].slice(0, 5).join(', '));
  ok('掉落条目总数', `${dropCount} 条`);

  console.log('\n[3] 中文名策略');
  const withCN = data.items.filter((it) => it.itemCN);
  const namesFile = JSON.parse(await fs.readFile(PATHS.names, 'utf8')) as {
    items?: Record<string, string>;
    meta?: { counts?: { itemsFromUserDict?: number; itemsFromDictCY?: number } };
  };
  const norm = (s: string): string => s.toLowerCase().replace(/\s*&\s*/g, '&').replace(/\s+/g, ' ').trim();
  const expectedCN = data.items.filter((it) => namesFile.items?.[it.item] ?? namesFile.items?.[norm(it.item)]);
  check(
    '有中文名的物品数与 names.json 一致',
    withCN.length === expectedCN.length,
    `数据集 ${withCN.length} / 字典 ${expectedCN.length}`,
  );
  check('至少 100 个物品有中文名（词库 + 对照表合并后）', withCN.length >= 100, `实际 ${withCN.length}`);
  check('中文名主要来自社区词库', (namesFile.meta?.counts?.itemsFromUserDict ?? 0) >= 100, `${namesFile.meta?.counts?.itemsFromUserDict ?? 0} 条`);
  check('meta.cnCoverage 一致', data.meta.cnCoverage.translated === withCN.length);
  const badCN = data.items.filter((it) => it.itemCN && it.itemCN === it.item);
  check('中文名不与英文名相同', badCN.length === 0, badCN.slice(0, 3).map((i) => i.item).join(', '));
  const badFull: Array<[string, string | null, string]> = [];
  const nullMix: string[] = [];
  for (const it of data.items) {
    for (const p of it.parts) {
      if ((p.fullCN === null) !== (it.itemCN === null)) nullMix.push(p.full);
      if (it.itemCN && p.partCN && p.fullCN && p.fullCN !== `${it.itemCN} ${p.partCN}`) {
        badFull.push([p.full, p.fullCN, `${it.itemCN} ${p.partCN}`]);
      }
    }
  }
  check('fullCN === itemCN + " " + partCN（全部 607 行）', badFull.length === 0, badFull.slice(0, 3).map((b) => b[0]).join(', '));
  check('fullCN 与 itemCN 空值口径一致', nullMix.length === 0, nullMix.slice(0, 3).join(', '));

  console.log('\n[4] facets');
  check('地图 facets > 0', data.facets.planets.length > 0, `${data.facets.planets.length} 个`);
  check('任务类型 facets > 0', data.facets.missionTypes.length > 0, `${data.facets.missionTypes.length} 个`);
  const availableWith = (key: 'planet' | 'type', value: string): number =>
    data.relics.filter((r) => !r.vaulted && r.locations.some((l) => l[`${key}`] === value)).length;
  check(
    '地图 facets = 该地图在库遗物数',
    data.facets.planets.every((f) => f.count === availableWith('planet', f.key)),
    data.facets.planets
      .filter((f) => f.count !== availableWith('planet', f.key))
      .slice(0, 3)
      .map((f) => f.key)
      .join(', '),
  );
  check(
    '任务类型 facets = 该类型在库遗物数',
    data.facets.missionTypes.every((f) => f.count === availableWith('type', f.key)),
    data.facets.missionTypes
      .filter((f) => f.count !== availableWith('type', f.key))
      .slice(0, 3)
      .map((f) => f.key)
      .join(', '),
  );
  return data;
}

async function testVersions(): Promise<void> {
  console.log('\n[5] 发布版本索引');
  const raw = await fs.readFile(PATHS.versions, 'utf8').catch(() => null);
  if (!raw) {
    check('data/versions.json 存在（否则跑 pnpm versions）', false);
    return;
  }
  const vers = JSON.parse(raw) as {
    meta: { total: number; matched: number; byVersion: Array<{ version: string; count: number }> };
    items: Record<string, { version: string; kind: string }>;
  };
  const keys = Object.keys(vers.items);
  check('versions.json 可解析', keys.length > 0, `${keys.length} 条`);
  check('matched 与条目数一致', vers.meta.matched === keys.length, `${vers.meta.matched}/${keys.length}`);
  check('版本条目 >= 150', keys.length >= 150, String(keys.length));
  check('版本分布非空', vers.meta.byVersion.length > 0, `${vers.meta.byVersion.length} 个版本`);
  const bad = keys.filter((k) => typeof vers.items[k]?.version !== 'string' || !vers.items[k]?.version);
  check('每条都有 version 字段', bad.length === 0, bad.slice(0, 3).join(', '));
}

async function testVersionOrder(): Promise<void> {
  console.log('\n[6] 按版本视图的分类排序');
  interface VersionGroupShape {
    version: string;
    items: Array<{ item: string; category: string }>;
  }
  const versRaw = await fs.readFile(PATHS.versions, 'utf8').catch(() => null);
  if (!versRaw) {
    check('data/versions.json 存在（否则跑 pnpm versions）', false);
    return;
  }
  const data = await loadDataset();
  const vers = JSON.parse(versRaw) as {
    items: Record<string, { version: string; kind: string }>;
  };
  // 只读导入前端纯计算模块（不含 .vue，node 可以直接跑）。
  // ⚠ 这里必须是**动态路径 + new Function**：不能写成静态 import 或 `import('../src/…')`，
  //   否则 tsc（tsconfig.node.json）与 vite build 都会顺着依赖把 src/ 拖进来
  //   （前者解析不到 `@shared` 别名会报错，后者是把前端代码打进 smoke 的依赖图）。
  const srcModule = ['..', 'src', 'features', 'relics', 'versions.ts'].join('/');
  const loadVersionsModule = new Function(
    'p',
    'return import(p)',
  ) as (p: string) => Promise<unknown>;
  const versionsMod = (await loadVersionsModule(srcModule)) as {
    buildVersionGroups: (d: unknown, v: unknown) => VersionGroupShape[];
    CATEGORY_ORDER: readonly string[];
    categoryLabel: (c: string) => string;
  };
  const groups = versionsMod.buildVersionGroups(data, vers);
  const { CATEGORY_ORDER, categoryLabel } = versionsMod;
  check('版本分组非空', groups.length > 0, `${groups.length} 个版本`);
  check('版本按新到旧排列', groups.every((g, i) => i === 0 || g.version !== groups[i - 1]!.version));
  check(
    '物品数总和 = 有版本的物品数',
    groups.reduce((n, g) => n + g.items.length, 0) === Object.keys(vers.items).length,
    String(Object.keys(vers.items).length),
  );

  const rank = (c: string): number => {
    const i = (CATEGORY_ORDER as readonly string[]).indexOf(c);
    return i === -1 ? CATEGORY_ORDER.length : i;
  };
  const wrongOrder: string[] = [];
  const wrongGrouping: string[] = [];
  for (const g of groups) {
    const cats = g.items.map((it) => it.category);
    for (let i = 1; i < cats.length; i += 1) {
      if (rank(cats[i]!) < rank(cats[i - 1]!)) {
        wrongOrder.push(`${g.version}: ${cats[i - 1]} → ${cats[i]}`);
        break;
      }
    }
    const seen = new Set<string>();
    let prev = '';
    for (const it of g.items) {
      if (it.category !== prev) {
        if (seen.has(it.category)) wrongGrouping.push(`${g.version}: ${it.category}`);
        seen.add(it.category);
        prev = it.category;
      }
    }
  }
  check(
    '每个版本内按 战甲→主手→副手→近战→其他 排列',
    wrongOrder.length === 0,
    wrongOrder.slice(0, 3).join(' | ') || `首版 ${groups[0]?.version}: ${groups[0]?.items.map((i) => categoryLabel(i.category)).join('/')}`,
  );
  check('同一版本的分类不被打散', wrongGrouping.length === 0, wrongGrouping.slice(0, 3).join(', '));
}

async function main(): Promise<void> {
  console.log('▸ Warframe 资料站 冒烟测试');
  await testDataset();
  await testVersions();
  await testVersionOrder();

  console.log(`\n结果：${pass} 通过 / ${fail} 失败`);
  process.exit(fail === 0 ? 0 : 1);
}

void main();
