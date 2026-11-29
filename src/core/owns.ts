/**
 * 「已拥有」记录：本机持久化 + 汇总
 * ------------------------------------------------------------------
 * 为什么不在服务器上存：`data/relics.json` 是同步脚本的产物，写进去会被
 * 下一次同步覆盖，所以拥有记录只能存在浏览器里。
 *
 * 存在哪个引擎：
 *  1. 优先 IndexedDB（`relicdb` 库 / `owns` 仓库），桌面版 WebView2 的
 *     userDataFolder 固定，重开还在。
 *  2. IndexedDB 不可用（隐私模式、被策略禁用、或非浏览器环境）时退回
 *     localStorage，**不报错**，界面上只在「已拥有」面板里显示当前引擎。
 *  3. 两个都不可用就只在内存里活到刷新为止。
 *
 * 记录粒度是「部件」，键与部件表行键一致：`${item}|${part}`。
 * 物品整体是否凑齐不落库，每次从它的部件汇总算出来（见 `itemOwned`），
 * 这样部件需求数量变了也不会出现陈旧的「已凑齐」。
 */
import { ref } from 'vue';
import type { PrimeItem } from '@shared/types.ts';

/** 一条拥有记录 */
export interface OwnEntry {
  /** `${item}|${part}` */
  key: string;
  /** 拥有数量（正整数） */
  count: number;
  /** 最后一次改动时间（ISO 字符串） */
  at: string;
}

/** 当前存储引擎 */
export type OwnsEngine = 'indexedDB' | 'localStorage' | 'memory';

/** localStorage 的键名（IndexedDB 不可用时的降级路径） */
const LS_KEY = 'relicdb.owns';
const DB_NAME = 'relicdb';
const DB_VERSION = 1;
const STORE_NAME = 'owns';

/** 部件需求数量（Prime 部件一次掉落给 1 个，需求也是 1；Forma 蓝图等另算） */
export const PART_NEED = 1;

/** 部件是否已凑齐（数量达到需求） */
export function partFilledOf(item: string, part: string): boolean {
  return ownCount(item, part) >= PART_NEED;
}

/** 部件键：必须和 `PartsView.vue` 的 rowKey、`PartRow` 的唯一键一致 */
export function partKey(item: string, part: string): string {
  return `${item}|${part}`;
}
/* ---------------- 内存镜像 ---------------- */

/** 全部记录，键 → 数量。视图直接读它（响应式）。 */
export const ownCounts = ref<Map<string, number>>(new Map());

/** 当前引擎（初始化后才有值） */
export const ownEngine = ref<OwnsEngine>('memory');

/** 是否已经尝试过读取（避免重复初始化） */
let ready = false;

/* ---------------- IndexedDB ---------------- */

function hasIndexedDB(): boolean {
  try {
    return typeof indexedDB !== 'undefined' && indexedDB !== null;
  } catch {
    return false;
  }
}

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        db.createObjectStore(STORE_NAME, { keyPath: 'key' });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('IndexedDB 打开失败'));
    req.onblocked = () => reject(new Error('IndexedDB 被其他窗口占用'));
  });
}

function idbAll(db: IDBDatabase): Promise<OwnEntry[]> {
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readonly');
    const req = tx.objectStore(STORE_NAME).getAll();
    req.onsuccess = () => resolve((req.result ?? []) as OwnEntry[]);
    req.onerror = () => reject(req.error ?? new Error('IndexedDB 读取失败'));
  });
}

function idbPut(db: IDBDatabase, entries: OwnEntry[]): Promise<void> {
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readwrite');
    const store = tx.objectStore(STORE_NAME);
    for (const e of entries) store.put(e);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('IndexedDB 写入失败'));
    tx.onabort = () => reject(tx.error ?? new Error('IndexedDB 写入中断'));
  });
}

function idbDelete(db: IDBDatabase, keys: string[]): Promise<void> {
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readwrite');
    const store = tx.objectStore(STORE_NAME);
    for (const k of keys) store.delete(k);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('IndexedDB 删除失败'));
  });
}

function idbClear(db: IDBDatabase): Promise<void> {
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readwrite');
    tx.objectStore(STORE_NAME).clear();
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('IndexedDB 清空失败'));
  });
}

/* ---------------- localStorage 降级 ---------------- */

function lsRead(): OwnEntry[] {
  try {
    const raw = localStorage.getItem(LS_KEY);
    if (!raw) return [];
    const arr = JSON.parse(raw) as unknown;
    return Array.isArray(arr) ? (arr as OwnEntry[]).filter(isEntry) : [];
  } catch {
    return [];
  }
}

function lsWrite(entries: OwnEntry[]): void {
  try {
    localStorage.setItem(LS_KEY, JSON.stringify(entries));
  } catch {
    /* 忽略：隐私模式下不可写 */
  }
}

function isEntry(x: unknown): x is OwnEntry {
  if (x == null || typeof x !== 'object') return false;
  const e = x as Partial<OwnEntry>;
  return typeof e.key === 'string' && typeof e.count === 'number' && e.count > 0;
}

/* ---------------- 统一读写 ---------------- */

let db: IDBDatabase | null = null;

/** 写入缓冲：连续点 `+` 时合并成一次事务 */
const pending = new Map<string, OwnEntry>();
const pendingDeletes = new Set<string>();
let flushTimer: ReturnType<typeof setTimeout> | null = null;

function scheduleFlush(): void {
  if (flushTimer != null) return;
  flushTimer = setTimeout(() => {
    flushTimer = null;
    void flush();
  }, 200);
}

/** 立刻把缓冲写下去（导入 / 清空前必须调用） */
export async function flush(): Promise<void> {
  if (flushTimer != null) {
    clearTimeout(flushTimer);
    flushTimer = null;
  }
  const puts = [...pending.values()];
  const dels = [...pendingDeletes];
  pending.clear();
  pendingDeletes.clear();
  if (!puts.length && !dels.length) return;

  if (ownEngine.value === 'indexedDB' && db) {
    try {
      if (puts.length) await idbPut(db, puts);
      if (dels.length) await idbDelete(db, dels);
      return;
    } catch {
      /* 落盘失败就退回 localStorage，至少别丢 */
      ownEngine.value = 'localStorage';
    }
  }
  if (ownEngine.value === 'localStorage') {
    const map = new Map(lsRead().map((e) => [e.key, e]));
    for (const e of puts) map.set(e.key, e);
    for (const k of dels) map.delete(k);
    lsWrite([...map.values()]);
  }
}

/** 初始化：读一次全部记录进内存。可以重复调用，只有第一次真正干活。 */
export async function initOwns(): Promise<void> {
  if (ready) return;
  ready = true;

  if (hasIndexedDB()) {
    try {
      db = await openDB();
      const all = await idbAll(db);
      ownCounts.value = new Map(all.filter(isEntry).map((e) => [e.key, e.count]));
      ownEngine.value = 'indexedDB';
      migrateFromLocalStorage();
      return;
    } catch {
      db = null;
    }
  }

  const ls = lsRead();
  ownCounts.value = new Map(ls.map((e) => [e.key, e.count]));
  if (typeof localStorage !== 'undefined') ownEngine.value = 'localStorage';
  else ownEngine.value = 'memory';
}

/**
 * IndexedDB 可用时，把以前降级写在 localStorage 里的记录并进来。
 * 只在 IndexedDB 里没有这个键时合并，不覆盖已经记过的数量。
 */
function migrateFromLocalStorage(): void {
  const ls = lsRead();
  if (!ls.length) return;
  for (const e of ls) {
    if (!ownCounts.value.has(e.key)) {
      ownCounts.value.set(e.key, e.count);
      pending.set(e.key, e);
    }
  }
  if (pending.size) scheduleFlush();
  lsWrite([]);
}

/* ---------------- 读写 API ---------------- */

/** 取一个部件的拥有数量（0 表示没记过） */
export function ownCount(item: string, part: string): number {
  return ownCounts.value.get(partKey(item, part)) ?? 0;
}

/** 直接设数量；<= 0 就是删掉这条记录 */
export function setOwn(item: string, part: string, count: number): void {
  const key = partKey(item, part);
  const n = Math.max(0, Math.floor(count));
  if (n === 0) {
    if (!ownCounts.value.has(key)) return;
    const next = new Map(ownCounts.value);
    next.delete(key);
    ownCounts.value = next;
    pending.delete(key);
    pendingDeletes.add(key);
  } else {
    if (ownCounts.value.get(key) === n) return;
    const next = new Map(ownCounts.value);
    next.set(key, n);
    ownCounts.value = next;
    const entry: OwnEntry = { key, count: n, at: new Date().toISOString() };
    pending.set(key, entry);
    pendingDeletes.delete(key);
  }
  scheduleFlush();
}

/** 加一 / 减一（减到 0 就删记录） */
export function bumpOwn(item: string, part: string, delta: number): void {
  setOwn(item, part, ownCount(item, part) + delta);
}

/** 一个部件是否已凑齐 */
export function partFilled(item: string, part: string): boolean {
  return ownCount(item, part) >= PART_NEED;
}

/** 一件物品的凑齐进度 */
export interface OwnProgress {
  /** 已凑齐的部件数 */
  done: number;
  /** 部件总数 */
  total: number;
  /** 全部部件都凑齐了 */
  complete: boolean;
}

/** 物品级凑齐进度（不落库，每次现算） */
export function itemOwned(it: PrimeItem): OwnProgress {
  const total = it.parts.length;
  let done = 0;
  for (const p of it.parts) if (ownCount(it.item, p.part) >= PART_NEED) done += 1;
  return { done, total, complete: total > 0 && done === total };
}

/** 物品是否已凑齐 */
export function itemComplete(it: PrimeItem): boolean {
  return itemOwned(it).complete;
}

/** 已记录的部件总数（用于面板统计） */
export function ownedEntryCount(): number {
  let n = 0;
  for (const c of ownCounts.value.values()) if (c > 0) n += 1;
  return n;
}

/** 已记录的不同物品数 */
export function ownedItemCount(): number {
  const items = new Set<string>();
  for (const c of ownCounts.value.keys()) items.add(c.slice(0, c.indexOf('|')));
  return items.size;
}

/* ---------------- 导入 / 导出 ---------------- */

/** 导出文件的结构 */
export interface OwnsBackup {
  app: 'warframe-relicdb';
  kind: 'owns';
  version: 1;
  exportedAt: string;
  entries: OwnEntry[];
}

export function exportOwns(): OwnsBackup {
  const at = new Date().toISOString();
  const entries: OwnEntry[] = [...ownCounts.value.entries()]
    .filter(([, c]) => c > 0)
    .map(([key, count]) => ({ key, count, at }));
  return { app: 'warframe-relicdb', kind: 'owns', version: 1, exportedAt: at, entries };
}

/** 导入结果 */
export interface ImportResult {
  ok: boolean;
  added: number;
  overwritten: number;
  skipped: number;
  error?: string;
}

/**
 * 导入备份。
 * @param mode `merge` 只补缺（默认）；`replace` 先清空再写入
 */
export async function importOwns(raw: string, mode: 'merge' | 'replace' = 'merge'): Promise<ImportResult> {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return { ok: false, added: 0, overwritten: 0, skipped: 0, error: '不是合法的 JSON 文件' };
  }
  const data = parsed as Partial<OwnsBackup>;
  const list = Array.isArray(data?.entries) ? data.entries : Array.isArray(parsed) ? parsed : null;
  if (!list) {
    return { ok: false, added: 0, overwritten: 0, skipped: 0, error: '文件里没有 entries 数组' };
  }

  await flush();
  if (mode === 'replace') await clearOwns();

  const next = new Map(ownCounts.value);
  const writes: OwnEntry[] = [];
  let added = 0;
  let overwritten = 0;
  let skipped = 0;
  const now = new Date().toISOString();

  for (const item of list as unknown[]) {
    if (!isEntry(item) || !item.key.includes('|')) {
      skipped += 1;
      continue;
    }
    const old = next.get(item.key);
    if (mode === 'merge' && old != null && old >= item.count) {
      skipped += 1;
      continue;
    }
    if (old == null) added += 1;
    else overwritten += 1;
    next.set(item.key, item.count);
    writes.push({ key: item.key, count: item.count, at: item.at || now });
  }

  ownCounts.value = next;
  for (const e of writes) pending.set(e.key, e);
  await flush();
  return { ok: true, added, overwritten, skipped };
}

/** 清空全部记录 */
export async function clearOwns(): Promise<void> {
  if (flushTimer != null) {
    clearTimeout(flushTimer);
    flushTimer = null;
  }
  pending.clear();
  pendingDeletes.clear();
  ownCounts.value = new Map();
  if (ownEngine.value === 'indexedDB' && db) {
    try {
      await idbClear(db);
      return;
    } catch {
      ownEngine.value = 'localStorage';
    }
  }
  if (ownEngine.value === 'localStorage') lsWrite([]);
}
