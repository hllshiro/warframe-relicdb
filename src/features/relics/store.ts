/**
 * 遗物数据库 —— 状态与筛选逻辑
 * ------------------------------------------------------------------
 * 这里集中了全部「筛选 / 排序 / 派生数据」逻辑，视图组件只负责渲染。
 * 新增一个功能模块时，照这个模式写自己的 store 即可。
 */
import { computed, reactive, ref } from 'vue';
import type {
  DatasetStatusResponse,
  ItemPart,
  PrimeItem,
  Relic,
  RelicDataset,
  RelicLocation,
  VersionsFile,
} from '@shared/types.ts';
import {
  COLLAPSED_LIMIT,
  RARITY_CN,
  RARITY_LIST,
  STORAGE_KEYS,
  TIER_CN,
  TIER_ORDER,
  type EraFilter,
  type ObtainableFilter,
  type OwnsFilter,
  type StatusFilter,
  type ViewKey,
} from '@shared/constants.ts';
import { cmpNum, cmpRelic, cmpText } from '@/core/sort.ts';
import { dItem, dPlanet, dRelic, dType } from '@/core/format.ts';
import {
  flush as flushOwns,
  initOwns,
  itemOwned,
  ownCount,
  ownedEntryCount,
  ownedItemCount,
  ownEngine,
  partFilled,
  setOwn,
} from '@/core/owns.ts';import { fetchDataset, fetchStatus, triggerSync, fetchVersions } from './api.ts';
import { buildVersionGroups, type VersionGroup } from './versions.ts';

/* ---------------- 状态 ---------------- */

/** 筛选面板的状态 */
export interface FilterState {
  q: string;
  tiers: Set<string>;
  rarities: Set<string>;
  items: Set<string>;
  categories: Set<string>;
  parts: Set<string>;
  sources: Set<string>;
  planets: Set<string>;
  mtypes: Set<string>;
  status: StatusFilter;
  onlyBaro: boolean;
  obtainable: ObtainableFilter;
  era: EraFilter;
  /** 拥有情况：全部 / 仅已拥有 / 隐藏已拥有 */
  owns: OwnsFilter;
}

const emptyFilters = (): FilterState => ({
  q: '',
  tiers: new Set(),
  rarities: new Set(),
  items: new Set(),
  categories: new Set(),
  parts: new Set(),
  sources: new Set(),
  planets: new Set(),
  mtypes: new Set(),
  status: 'available',
  onlyBaro: false,
  obtainable: 'all',
  era: 'all',
  owns: 'all',
});

export const dataset = ref<RelicDataset | null>(null);
export const loading = ref(false);
export const loadError = ref<string | null>(null);
export const status = ref<DatasetStatusResponse | null>(null);
export const syncing = ref(false);
export const syncLogs = ref<string[]>([]);

export const view = ref<ViewKey>('relics');
export const filters = reactive<FilterState>(emptyFilters());

export const sort = reactive<{ key: string; dir: 1 | -1 }>({ key: 'name', dir: 1 });

/** 哪些筛选行处于「展开全部选项」状态（与行尾 `+N 个` 完全同一逻辑） */
export const expanded = ref<Set<string>>(
  (() => {
    try {
      const raw = localStorage.getItem(STORAGE_KEYS.expand);
      const arr = raw ? (JSON.parse(raw) as unknown) : [];
      return new Set(Array.isArray(arr) ? arr.filter((x): x is string => typeof x === 'string') : []);
    } catch {
      return new Set();
    }
  })(),
);

function saveExpanded(): void {
  try {
    localStorage.setItem(STORAGE_KEYS.expand, JSON.stringify([...expanded.value]));
  } catch {
    /* 忽略：隐私模式下不可写 */
  }
}

export function toggleExpanded(label: string, on?: boolean): void {
  const next = new Set(expanded.value);
  const want = on ?? !next.has(label);
  if (want) next.add(label);
  else next.delete(label);
  expanded.value = next;
  saveExpanded();
}

export function setAllExpanded(on: boolean): void {
  expanded.value = on ? new Set(filterRows.value.map((r) => r.label)) : new Set();
  saveExpanded();
}

/** 详情抽屉：一个可前进后退的栈 */
export interface DrawerEntry {
  kind: 'relic' | 'item';
  key: string;
}
export const drawerStack = ref<DrawerEntry[]>([]);
export const drawerOpen = computed(() => drawerStack.value.length > 0);

export function openRelic(key: string): void {
  drawerStack.value = [...drawerStack.value, { kind: 'relic', key }];
}
export function openItem(key: string): void {
  drawerStack.value = [...drawerStack.value, { kind: 'item', key }];
}
export function drawerBack(): void {
  drawerStack.value = drawerStack.value.slice(0, -1);
}
export function closeDrawer(): void {
  drawerStack.value = [];
}

/* ---------------- 数据加载 ---------------- */

export async function loadDataset(): Promise<void> {
  if (loading.value) return;
  loading.value = true;
  loadError.value = null;
  try {
    dataset.value = await fetchDataset();
  } catch (err) {
    loadError.value = (err as Error).message;
  } finally {
    loading.value = false;
  }
}

export async function refreshStatus(): Promise<void> {
  try {
    status.value = await fetchStatus();
  } catch {
    /* 状态接口失败不影响主流程 */
  }
}

/* ---------------- 发布版本（按版本视图） ---------------- */

/** Prime 物品 → 发布版本的索引；未加载或未生成时为 null */
export const versions = ref<VersionsFile | null>(null);
export const versionsError = ref<string | null>(null);
let versionsLoading: Promise<void> | null = null;

export async function loadVersions(force = false): Promise<void> {
  if (versions.value && !force) return;
  versionsLoading ??= (async () => {
    try {
      versions.value = await fetchVersions();
      versionsError.value = null;
    } catch (err) {
      versionsError.value = (err as Error).message;
    } finally {
      versionsLoading = null;
    }
  })();
  await versionsLoading;
}

/** 按版本从新到旧分组的物品列表 */
export const versionGroups = computed<VersionGroup[]>(() =>
  dataset.value && versions.value ? buildVersionGroups(dataset.value, versions.value) : [],
);

export async function runSync(): Promise<boolean> {
  if (syncing.value) return false;
  syncing.value = true;
  syncLogs.value = [];
  try {
    const res = await triggerSync();
    syncLogs.value = res.logs ?? [];
    if (!res.ok) throw new Error(res.error ?? '同步失败（服务端未返回原因）');
    await loadDataset();
    await refreshStatus();
    return true;
  } catch (err) {
    syncLogs.value = [...syncLogs.value, `✗ ${(err as Error).message}`];
    return false;
  } finally {
    syncing.value = false;
  }
}

/* ---------------- 派生索引 ---------------- */

export const relics = computed<Relic[]>(() => dataset.value?.relics ?? []);
export const items = computed<PrimeItem[]>(() => dataset.value?.items ?? []);
export const meta = computed(() => dataset.value?.meta ?? null);
export const stats = computed(() => dataset.value?.stats ?? null);
export const facets = computed(() => dataset.value?.facets ?? { planets: [], missionTypes: [] });

export const itemIndex = computed(() => {
  const map = new Map<string, PrimeItem>();
  for (const it of items.value) map.set(it.item, it);
  return map;
});

export const relicIndex = computed(() => {
  const map = new Map<string, Relic>();
  for (const r of relics.value) map.set(r.name, r);
  return map;
});

/** 部件表的一行：部件 + 它所属的物品 */
export interface PartRow extends ItemPart {
  item: string;
  category: string;
  parent: PrimeItem;
}

export const partRows = computed<PartRow[]>(() => {
  const rows: PartRow[] = [];
  for (const it of items.value) {
    for (const p of it.parts) {
      rows.push({ ...p, item: it.item, category: it.category, parent: it });
    }
  }
  return rows;
});

/** 分类 → 该分类物品数 */
export const categories = computed(() => {
  const count = new Map<string, number>();
  for (const it of items.value) count.set(it.category, (count.get(it.category) ?? 0) + 1);
  return [...count.entries()]
    .map(([key, n]) => ({ key, count: n }))
    .sort((a, b) => cmpText(a.key, b.key));
});

/** 全部物品名（按显示名排序） */
export const itemOptions = computed(() =>
  [...items.value]
    .map((it) => ({ item: it.item, itemCN: it.itemCN }))
    .sort((a, b) => cmpText(dItem(a.item, a.itemCN), dItem(b.item, b.itemCN))),
);

/** 全部部件名 */
export const partOptions = computed(() => {
  const map = new Map<string, string>();
  for (const it of items.value) {
    for (const p of it.parts) if (p.part) map.set(p.part, p.partCN);
  }
  return [...map.entries()]
    .map(([part, partCN]) => ({ part, partCN }))
    .sort((a, b) => cmpText(a.partCN, b.partCN));
});

/** 全部出处遗物名（部件表筛选用） */
export const sourceOptions = computed(() => {
  const set = new Set<string>();
  for (const it of items.value) for (const p of it.parts) for (const s of p.sources) set.add(s);
  return [...set].sort(cmpRelic);
});

/** Baro 限定遗物名集合 */
export const baroRelics = computed(
  () => new Set(relics.value.filter((r) => r.isBaro).map((r) => r.name)),
);

/* ---------------- 筛选判定 ---------------- */

const TIER_OF = (relicName: string): string => relicName.split(' ')[0] ?? '';

/** 某个遗物在给定「地图 / 任务类型」筛选下是否还有出处 */
function passesLocationSet(
  locs: RelicLocation[],
  planetSet: Set<string>,
  typeSet: Set<string>,
): boolean {
  if (!planetSet.size && !typeSet.size) return true;
  return locs.some(
    (l) => (!planetSet.size || planetSet.has(l.planet)) && (!typeSet.size || typeSet.has(l.type)),
  );
}

/** 遗物当前可见的出处（表格里只展示筛选命中的那些） */
export function visibleLocations(r: Relic): RelicLocation[] {
  if (!filters.planets.size && !filters.mtypes.size) return r.locations;
  return r.locations.filter(
    (l) =>
      (!filters.planets.size || filters.planets.has(l.planet)) &&
      (!filters.mtypes.size || filters.mtypes.has(l.type)),
  );
}

/** 纪元：引入版本主号 */
function eraOf(introduced: string): 'cur' | 'old' | 'mid' {
  const major = Number.parseInt(introduced.split('.')[0] ?? '', 10);
  if (!Number.isFinite(major)) return 'mid';
  if (major >= 43) return 'cur';
  if (major < 30) return 'old';
  return 'mid';
}

function matchesEra(introduced: string): boolean {
  if (filters.era === 'all') return true;
  return eraOf(introduced) === filters.era;
}

function matchesOnlyBaro(isBaro: boolean): boolean {
  return !filters.onlyBaro || isBaro;
}

/** 出处相关的匹配（地图 / 任务类型 / 轮次 / 概率都进搜索） */
function locHay(locs: RelicLocation[]): string {
  return locs
    .map((l) =>
      [
        l.planet,
        l.planetCN ?? '',
        l.node,
        l.nodeCN ?? '',
        l.type,
        l.typeCN ?? '',
      ].join(' '),
    )
    .join(' ');
}

function matchesQuery(hay: string): boolean {
  const q = filters.q.trim().toLowerCase();
  if (!q) return true;
  return hay.toLowerCase().includes(q);
}

/** 单个遗物是否通过筛选 */
export function relicPasses(r: Relic): boolean {
  if (filters.status === 'available' && r.vaulted) return false;
  if (filters.status === 'vaulted' && !r.vaulted) return false;
  if (filters.tiers.size && !filters.tiers.has(r.tier)) return false;
  if (!matchesOnlyBaro(r.isBaro)) return false;
  if (!matchesEra(r.introduced)) return false;
  if (!passesLocationSet(r.locations, filters.planets, filters.mtypes)) return false;

  if (filters.categories.size) {
    const hit = r.drops.some((d) => {
      const cat = itemIndex.value.get(d.item)?.category;
      return cat != null && filters.categories.has(cat);
    });
    if (!hit) return false;
  }
  if (filters.items.size && !r.drops.some((d) => filters.items.has(d.item))) return false;
  if (filters.rarities.size && !r.drops.some((d) => filters.rarities.has(d.rarity))) return false;
  if (filters.parts.size && !r.drops.some((d) => filters.parts.has(d.part))) return false;

  // 拥有情况：整个遗物掉落的物品全都凑齐了才算「已拥有」
  if (filters.owns !== 'all') {
    const allOwned =
      r.drops.length > 0 &&
      r.drops.every((d) => {
        const it = itemIndex.value.get(d.item);
        return it != null && itemAllFilled(it);
      });
    if (filters.owns === 'owned' && !allOwned) return false;
    if (filters.owns === 'hide' && allOwned) return false;
  }

  if (filters.q.trim()) {
    const hay = [
      r.name,
      r.tierCN,
      r.tier,
      r.introduced,
      ...r.drops.map((d) => d.full),
      ...r.drops.map((d) => d.fullCN ?? ''),
      ...r.drops.map((d) => d.partCN),
      ...r.drops.map((d) => d.item),
      ...r.drops.map((d) => d.itemCN ?? ''),
      locHay(r.locations),
    ].join(' ');
    if (!matchesQuery(hay)) return false;
  }
  return true;
}

/** 部件行是否通过筛选 */
export function partPasses(p: PartRow): boolean {
  if (filters.status === 'available' && p.availableFrom.length === 0) return false;
  if (filters.status === 'vaulted' && p.availableFrom.length > 0) return false;

  if (filters.planets.size || filters.mtypes.size) {
    const locs = p.sources.flatMap((s) => relicIndex.value.get(s)?.locations ?? []);
    if (!passesLocationSet(locs, filters.planets, filters.mtypes)) return false;
  }
  if (filters.tiers.size && !p.sources.some((s) => filters.tiers.has(TIER_OF(s)))) return false;
  if (filters.rarities.size && !filters.rarities.has(p.rarity)) return false;
  if (filters.onlyBaro && !p.sources.some((s) => baroRelics.value.has(s))) return false;
  if (!matchesEraFromSources(p.sources)) return false;
  if (filters.categories.size && !filters.categories.has(p.category)) return false;
  if (filters.items.size && !filters.items.has(p.item)) return false;
  if (filters.parts.size && !filters.parts.has(p.part)) return false;
  if (filters.sources.size && !p.sources.some((s) => filters.sources.has(s))) return false;

  // 拥有情况：按部件自己的数量判定
  if (filters.owns !== 'all') {
    const filled = partFilled(p.item, p.part);
    if (filters.owns === 'owned' && !filled) return false;
    if (filters.owns === 'hide' && filled) return false;
  }

  if (filters.obtainable !== 'all') {
    const parent = p.parent;
    if (filters.obtainable === 'yes' && !parent.obtainable) return false;
    if (filters.obtainable === 'partial' && !(parent.partially && !parent.obtainable)) return false;
    if (filters.obtainable === 'no' && parent.obtainable) return false;
  }

  if (filters.q.trim()) {
    const locs = p.sources.flatMap((s) => relicIndex.value.get(s)?.locations ?? []);
    const hay = [
      p.full,
      p.fullCN ?? '',
      p.partCN,
      p.part,
      p.item,
      p.itemCN ?? '',
      p.category,
      ...p.sources,
      locHay(locs),
    ].join(' ');
    if (!matchesQuery(hay)) return false;
  }
  return true;
}

/** 物品总览是否通过筛选 */
export function itemPasses(it: PrimeItem): boolean {
  if (filters.status === 'available' && !it.partially) return false;
  if (filters.status === 'vaulted' && it.partially) return false;

  const allSources = [...new Set(it.parts.flatMap((p) => p.sources))];
  if (filters.planets.size || filters.mtypes.size) {
    const locs = allSources.flatMap((s) => relicIndex.value.get(s)?.locations ?? []);
    if (!passesLocationSet(locs, filters.planets, filters.mtypes)) return false;
  }
  if (filters.categories.size && !filters.categories.has(it.category)) return false;
  if (filters.items.size && !filters.items.has(it.item)) return false;
  if (filters.tiers.size && !allSources.some((s) => filters.tiers.has(TIER_OF(s)))) return false;
  if (filters.rarities.size && !it.parts.some((p) => filters.rarities.has(p.rarity))) return false;
  if (filters.parts.size && !it.parts.some((p) => filters.parts.has(p.part))) return false;
  if (filters.sources.size && !allSources.some((s) => filters.sources.has(s))) return false;
  if (filters.onlyBaro && !allSources.some((s) => baroRelics.value.has(s))) return false;
  if (!matchesEraFromSources(allSources)) return false;

  // 拥有情况：按物品是否凑齐判定
  if (filters.owns !== 'all') {
    const filled = itemAllFilled(it);
    if (filters.owns === 'owned' && !filled) return false;
    if (filters.owns === 'hide' && filled) return false;
  }

  if (filters.obtainable !== 'all') {
    if (filters.obtainable === 'yes' && !it.obtainable) return false;
    if (filters.obtainable === 'partial' && !(it.partially && !it.obtainable)) return false;
    if (filters.obtainable === 'no' && it.partially) return false;
  }

  if (filters.q.trim()) {
    const locs = allSources.flatMap((s) => relicIndex.value.get(s)?.locations ?? []);
    const hay = [
      it.item,
      it.itemCN ?? '',
      it.category,
      ...it.parts.map((p) => p.partCN),
      ...it.parts.map((p) => p.part),
      ...it.parts.map((p) => p.fullCN ?? ''),
      ...allSources,
      locHay(locs),
    ].join(' ');
    if (!matchesQuery(hay)) return false;
  }
  return true;
}

/**
 * 一件物品的全部部件是否都凑齐了。
 * 拥有记录只存部件，物品级判定每次现算，避免出现陈旧的「已凑齐」。
 */
export function itemAllFilled(it: PrimeItem): boolean {
  return it.parts.length > 0 && it.parts.every((p) => partFilled(it.item, p.part));
}

/** 一组出处遗物里是否有一个符合纪元筛选 */
function matchesEraFromSources(sources: string[]): boolean {
  if (filters.era === 'all') return true;
  return sources.some((s) => {
    const relic = relicIndex.value.get(s);
    return relic != null && eraOf(relic.introduced) === filters.era;
  });
}

/* ---------------- 排序 + 过滤后的行 ---------------- */

type AnyRow = Relic | PartRow | PrimeItem;

const COMPARATORS: Record<ViewKey, Record<string, (a: any, b: any) => number>> = {
  relics: {
    name: (a: Relic, b: Relic) => cmpRelic(a.name, b.name),
    tier: (a: Relic, b: Relic) => cmpRelic(a.name, b.name),
    status: (a: Relic, b: Relic) => Number(a.vaulted) - Number(b.vaulted) || cmpRelic(a.name, b.name),
    introduced: (a: Relic, b: Relic) =>
      cmpNum(Number.parseFloat(a.introduced) || 0, Number.parseFloat(b.introduced) || 0) ||
      cmpRelic(a.name, b.name),
    locations: (a: Relic, b: Relic) =>
      cmpNum(a.locations.length, b.locations.length) || cmpRelic(a.name, b.name),
    rare: (a: Relic, b: Relic) => cmpNum(a.rare.length, b.rare.length) || cmpRelic(a.name, b.name),
    uncommon: (a: Relic, b: Relic) =>
      cmpNum(a.uncommon.length, b.uncommon.length) || cmpRelic(a.name, b.name),
    common: (a: Relic, b: Relic) =>
      cmpNum(a.common.length, b.common.length) || cmpRelic(a.name, b.name),
  },
  parts: {
    source: (a: PartRow, b: PartRow) =>
      cmpRelic(a.availableFrom[0] ?? a.sources[0] ?? '', b.availableFrom[0] ?? b.sources[0] ?? ''),
    item: (a: PartRow, b: PartRow) => cmpText(dItem(a.item, a.itemCN), dItem(b.item, b.itemCN)),
    part: (a: PartRow, b: PartRow) => cmpText(a.partCN, b.partCN) || cmpText(a.item, b.item),
    category: (a: PartRow, b: PartRow) => cmpText(a.category, b.category),
    rarity: (a: PartRow, b: PartRow) =>
      cmpText(RARITY_CN[a.rarity] ?? a.rarity, RARITY_CN[b.rarity] ?? b.rarity),
    availableFrom: (a: PartRow, b: PartRow) => cmpNum(a.availableFrom.length, b.availableFrom.length),
    own: (a: PartRow, b: PartRow) =>
      cmpNum(ownCount(a.item, a.part), ownCount(b.item, b.part)) ||
      cmpRelic(a.availableFrom[0] ?? a.sources[0] ?? '', b.availableFrom[0] ?? b.sources[0] ?? ''),
  },
  versions: {},
  items: {
    item: (a: PrimeItem, b: PrimeItem) => cmpText(dItem(a.item, a.itemCN), dItem(b.item, b.itemCN)),
    category: (a: PrimeItem, b: PrimeItem) => cmpText(a.category, b.category),
    partCount: (a: PrimeItem, b: PrimeItem) => cmpNum(a.partCount, b.partCount),
    status: (a: PrimeItem, b: PrimeItem) => cmpText(a.status, b.status),
    own: (a: PrimeItem, b: PrimeItem) => {
      const pa = itemOwned(a);
      const pb = itemOwned(b);
      return (
        cmpNum(pa.done, pb.done) ||
        cmpNum(pa.total, pb.total) ||
        cmpText(dItem(a.item, a.itemCN), dItem(b.item, b.itemCN))
      );
    },
    availableCount: (a: PrimeItem, b: PrimeItem) =>
      cmpNum(
        a.parts.filter((p) => p.availableFrom.length > 0).length,
        b.parts.filter((p) => p.availableFrom.length > 0).length,
      ),
    needed: (a: PrimeItem, b: PrimeItem) =>
      cmpNum(neededRelicsOf(a).length, neededRelicsOf(b).length),
  },
};

function applySort<T extends AnyRow>(rows: T[], key: string, dir: 1 | -1): T[] {
  const cmp = COMPARATORS[view.value][key];
  if (!cmp) return rows;
  return [...rows].sort((a, b) => cmp(a, b) * dir);
}

export function setSort(key: string): void {
  if (sort.key === key) {
    sort.dir = sort.dir === 1 ? -1 : 1;
  } else {
    sort.key = key;
    sort.dir = 1;
  }
  try {
    localStorage.setItem(STORAGE_KEYS.sort, JSON.stringify({ view: view.value, ...sort }));
  } catch {
    /* 忽略 */
  }
}

export const filteredRelics = computed(() =>
  applySort(relics.value.filter(relicPasses), sort.key, sort.dir),
);

export const filteredParts = computed(() =>
  applySort(partRows.value.filter(partPasses), sort.key, sort.dir),
);

export const filteredItems = computed(() =>
  applySort(items.value.filter(itemPasses), sort.key, sort.dir),
);

/** 凑齐这件物品需要的在库遗物（去重、按遗物排序） */
export function neededRelicsOf(it: PrimeItem): string[] {
  const set = new Set<string>();
  for (const p of it.parts) for (const s of p.availableFrom) set.add(s);
  return [...set].sort(cmpRelic);
}

/** 当前视图的行数与可导出行 */
export const currentRows = computed<AnyRow[]>(() => {
  if (view.value === 'parts') return filteredParts.value;
  if (view.value === 'items') return filteredItems.value;
  return filteredRelics.value;
});

/* ---------------- 筛选面板的行定义 ---------------- */

export interface FilterOption {
  value: string;
  label: string;
  sub?: string;
  cls?: string;
}

export interface FilterRowDef {
  /** 行标题，同时作为展开状态的键 */
  label: string;
  /** 单选还是多选 */
  mode: 'multi' | 'single';
  options: FilterOption[];
  /** 多选：已选集合；单选：已选值（在 `single` 里） */
  selected: Set<string>;
  single: string;
  /** 行内的补充说明 */
  hint?: string;
}

/** 可获取性选项 */
const OBTAINABLE_OPTIONS: Array<{ value: ObtainableFilter; label: string }> = [
  { value: 'all', label: '全部' },
  { value: 'yes', label: '仅在库可全套凑齐' },
  { value: 'partial', label: '部分部件可获取' },
  { value: 'no', label: '全部入库' },
];

/** 拥有情况选项（「已拥有」= 已凑齐） */
const OWNS_OPTIONS: Array<{ value: OwnsFilter; label: string }> = [
  { value: 'all', label: '全部' },
  { value: 'owned', label: '仅已拥有' },
  { value: 'hide', label: '隐藏已拥有' },
];

export const filterRows = computed<FilterRowDef[]>(() => {
  const rows: FilterRowDef[] = [];
  const s = stats.value;

  rows.push({
    label: '档位',
    mode: 'multi',
    selected: filters.tiers,
    single: '',
    options: TIER_ORDER.map((t) => ({
      value: t,
      label: TIER_CN[t] ?? t,
      sub: s ? String(s.byTier[t]?.available ?? 0) : undefined,
      cls: `g-tier-${t}`,
    })),
  });

  rows.push({
    label: '稀有度',
    mode: 'multi',
    selected: filters.rarities,
    single: '',
    options: RARITY_LIST.map((r) => ({ value: r, label: RARITY_CN[r] ?? r })),
  });

  rows.push({
    label: '分类',
    mode: 'multi',
    selected: filters.categories,
    single: '',
    options: categories.value.map((c) => ({
      value: c.key,
      label: c.key,
      sub: String(c.count),
    })),
  });

  rows.push({
    label: '物品',
    mode: 'multi',
    selected: filters.items,
    single: '',
    options: itemOptions.value.map((it) => ({
      value: it.item,
      label: dItem(it.item, it.itemCN),
      sub: it.item.endsWith(' Prime') ? 'P' : '',
    })),
  });

  rows.push({
    label: '部件',
    mode: 'multi',
    selected: filters.parts,
    single: '',
    options: partOptions.value.map((p) => ({ value: p.part, label: p.partCN })),
  });

  if (view.value === 'parts') {
    rows.push({
      label: '出处遗物',
      mode: 'multi',
      selected: filters.sources,
      single: '',
      options: sourceOptions.value.map((s2) => ({ value: s2, label: dRelic(s2) })),
    });
  }

  rows.push({
    label: '地图',
    mode: 'multi',
    selected: filters.planets,
    single: '',
    options: facets.value.planets.map((p) => ({
      value: p.key,
      label: dPlanet(p.key, p.cn),
      sub: String(p.count),
    })),
  });

  rows.push({
    label: '任务类型',
    mode: 'multi',
    selected: filters.mtypes,
    single: '',
    options: facets.value.missionTypes.map((t) => ({
      value: t.key,
      label: dType(t.key, t.cn),
      sub: String(t.count),
    })),
  });

  if (view.value !== 'relics') {
    rows.push({
      label: '可获取性',
      mode: 'single',
      selected: new Set(),
      single: filters.obtainable,
      options: OBTAINABLE_OPTIONS.map((o) => ({ value: o.value, label: o.label })),
    });
  }

  // 拥有情况对遗物表也有意义：遗物掉落的物品全都凑齐了，这颗就不用再刷了
  rows.push({
    label: '拥有情况',
    mode: 'single',
    selected: new Set(),
    single: filters.owns,
    options: OWNS_OPTIONS.map((o) => ({ value: o.value, label: o.label })),
    hint: ownedEntryCount() ? `${ownedEntryCount()} 个部件 · ${ownedItemCount()} 件物品` : undefined,
  });

  return rows;
});

/** 一个筛选行是否需要折叠（选项数超过阈值） */
export const isExpandable = (row: FilterRowDef): boolean =>
  row.options.length > COLLAPSED_LIMIT;

/* ---------------- 交互动作 ---------------- */

export function toggleFilter(row: FilterRowDef, value: string): void {
  if (row.mode === 'single') {
    if (row.label === '拥有情况') {
      filters.owns = value as OwnsFilter;
      return;
    }
    filters.obtainable = value as ObtainableFilter;
    return;
  }
  const target = multiSetOf(row.label);
  if (!target) return;
  if (target.has(value)) target.delete(value);
  else target.add(value);
}

/** 按行标题取到对应的 Set */
function multiSetOf(label: string): Set<string> | null {
  switch (label) {
    case '档位':
      return filters.tiers;
    case '稀有度':
      return filters.rarities;
    case '分类':
      return filters.categories;
    case '物品':
      return filters.items;
    case '部件':
      return filters.parts;
    case '出处遗物':
      return filters.sources;
    case '地图':
      return filters.planets;
    case '任务类型':
      return filters.mtypes;
    default:
      return null;
  }
}

/** 清空某一行 */
export function clearRow(label: string): void {
  const set = multiSetOf(label);
  if (set) set.clear();
  else if (label === '可获取性') filters.obtainable = 'all';
  else if (label === '拥有情况') filters.owns = 'all';
}

export function resetFilters(): void {
  Object.assign(filters, emptyFilters());
  expanded.value = new Set();
  saveExpanded();
  sort.key = view.value === 'relics' ? 'name' : view.value === 'parts' ? 'source' : 'item';
  sort.dir = 1;
}

/** 点出处 chip：把地图和任务类型钉到这一条上 */
export function focusLocation(loc: RelicLocation): void {
  filters.planets = new Set([loc.planet]);
  filters.mtypes = new Set([loc.type]);
  toggleExpanded('地图', false);
  toggleExpanded('任务类型', false);
}

/** 从任何地方跳到某个物品的详情（并让筛选贴合这个物品） */
export function gotoItem(item: string): void {
  filters.items = new Set([item]);
  const it = itemIndex.value.get(item);
  filters.status = it && !it.obtainable ? 'all' : 'available';
  openItem(item);
}

export function setView(next: ViewKey): void {
  if (view.value === next) return;
  view.value = next;
  sort.key = next === 'relics' ? 'name' : next === 'parts' ? 'source' : 'item';
  sort.dir = 1;
  if (next === 'versions') void loadVersions();
}

/* ---------------- 已拥有（部件级数量记录） ---------------- */

/** 当前存储引擎（file / unavailable，见 `@/core/owns.ts`） */
export { ownEngine };

/** 已记录的部件条目数 */
export { ownedEntryCount, ownedItemCount };

/** 读一个部件的拥有数量 */export function getOwn(item: string, part: string): number {
  return ownCount(item, part);
}

/** 设一个部件的拥有数量（<=0 即删除记录） */
export function setOwnCount(item: string, part: string, count: number): void {
  setOwn(item, part, count);
}

/** 加一 / 减一 */
export function bumpOwnCount(item: string, part: string, delta: number): void {
  setOwn(item, part, ownCount(item, part) + delta);
}

/**
 * 启动时读一次拥有记录，并把「隐藏已拥有」这类筛选行的状态准备好。
 * 数据加载与 owns 初始化互不依赖，可以并行。
 */
export async function initOwnsStore(): Promise<void> {
  await initOwns();
  await flushOwns();
}

/* ---------------- 当前筛选的状态面板 ---------------- */
export interface ActivePill {
  id: string;
  label: string;
  clear: () => void;
}

export const activePills = computed<ActivePill[]>(() => {
  const pills: ActivePill[] = [];
  if (filters.q.trim()) {
    const q = filters.q;
    pills.push({ id: 'q', label: `搜索：${q}`, clear: () => (filters.q = '') });
  }
  for (const [label, set] of [
    ['档位', filters.tiers],
    ['稀有度', filters.rarities],
    ['分类', filters.categories],
    ['部件', filters.parts],
    ['出处遗物', filters.sources],
  ] as Array<[string, Set<string>]>) {
    for (const v of set) {
      const text =
        label === '稀有度'
          ? (RARITY_CN[v] ?? v)
          : label === '档位'
            ? (TIER_CN[v] ?? v)
            : label === '部件'
              ? (partOptions.value.find((p) => p.part === v)?.partCN ?? v)
              : label === '出处遗物'
                ? dRelic(v)
                : v;
      pills.push({ id: `${label}:${v}`, label: `${label}：${text}`, clear: () => set.delete(v) });
    }
  }
  for (const v of filters.items) {
    pills.push({
      id: `物品:${v}`,
      label: `物品：${dItem(v, itemIndex.value.get(v)?.itemCN ?? null)}`,
      clear: () => filters.items.delete(v),
    });
  }
  for (const v of filters.planets) {
    const cn = facets.value.planets.find((p) => p.key === v)?.cn ?? null;
    pills.push({
      id: `地图:${v}`,
      label: `地图：${dPlanet(v, cn)}`,
      clear: () => filters.planets.delete(v),
    });
  }
  for (const v of filters.mtypes) {
    const cn = facets.value.missionTypes.find((t) => t.key === v)?.cn ?? null;
    pills.push({
      id: `任务类型:${v}`,
      label: `任务：${dType(v, cn)}`,
      clear: () => filters.mtypes.delete(v),
    });
  }
  if (filters.onlyBaro) {
    pills.push({
      id: 'baro',
      label: '仅 Baro 限定',
      clear: () => (filters.onlyBaro = false),
    });
  }
  if (filters.obtainable !== 'all') {
    const label = OBTAINABLE_OPTIONS.find((o) => o.value === filters.obtainable)?.label ?? '';
    pills.push({ id: 'obtainable', label: `可获取性：${label}`, clear: () => (filters.obtainable = 'all') });
  }
  if (filters.owns !== 'all') {
    const label = OWNS_OPTIONS.find((o) => o.value === filters.owns)?.label ?? '';
    pills.push({ id: 'owns', label: `拥有情况：${label}`, clear: () => (filters.owns = 'all') });
  }
  if (filters.status !== 'available') {
    pills.push({
      id: 'status',
      label: filters.status === 'all' ? '状态：全部' : '状态：仅入库',
      clear: () => (filters.status = 'available'),
    });
  }
  if (filters.era !== 'all') {
    pills.push({
      id: 'era',
      label: filters.era === 'cur' ? '纪元：新版 (U43+)' : '纪元：旧版 (U30-)',
      clear: () => (filters.era = 'all'),
    });
  }
  return pills;
});
