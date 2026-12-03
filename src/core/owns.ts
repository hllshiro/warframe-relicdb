/**
 * 「已拥有」记录：数据在 Go 后端，前端只留内存镜像
 * ------------------------------------------------------------------
 * 为什么不在服务器上存：`data/relics.json` 是同步脚本的产物，写进去会被
 * 下一次同步覆盖。也不该再存在浏览器里——WebView 的存储在换 profile、清缓存、
 * 换机器时都会没，这正是这次要根治的病。
 *
 * 真正的落点是用户目录下的 `owns.json`，由 Go 侧 `internal/owns` 负责原子写入
 * 与 .bak 备份。本文件只做三件事：
 *  1. 用 `API.Owns` 读一次全量，之后靠 `owns:changed` 事件跟着 Go 走；
 *  2. 写入时先改内存镜像（点 `+` 要立刻有反应），再 `API.SetOwn` 落盘，失败回滚；
 *  3. 导出 / 导入交给 Go 开原生对话框，前端只报结果。
 *
 * 两条引擎规则：
 *  - `file`：一切正常，记录存在用户目录里；
 *  - `unavailable`：页面没跑在桌面版里，或用户目录不可写。这时界面必须说明原因
 *    并停止写入，绝不能把它显示成「一条都没记」。
 *
 * 记录粒度是「部件」，键与部件表行键一致：`${item}|${part}`。
 * 物品整体是否凑齐不落库，每次从它的部件汇总算出来（见 `itemOwned`），
 * 这样部件需求数量变了也不会出现陈旧的「已凑齐」。
 */
import { computed, ref } from 'vue';
import type { OwnsRecovered, PrimeItem } from '@shared/types.ts';
import { call, on } from './bridge.ts';

/** 一条拥有记录（Go 侧 owns.Entry 的形状，导出文档里用的就是它） */
export interface OwnEntry {
  /** `${item}|${part}` */
  key: string;
  /** 拥有数量（正整数） */
  count: number;
  /** 最后一次改动时间（Go 写出的 RFC3339 字符串） */
  at: string;
}

/**
 * 存储引擎：
 *  - `file`：记录的真正落点是用户目录里的 owns.json；
 *  - `unavailable`：没有 Go 后端可调，或用户目录不可写。
 *
 * 故意不提供「只存内存」这种引擎：只在内存里记的记录重开就没了，
 * 那正是这套改动要消灭的东西，给它留个名字等于允许它回来。
 */
export type OwnsEngine = 'file' | 'unavailable';

/** 部件需求数量（Prime 部件一次掉落给 1 个，需求也是 1；Forma 蓝图等另算） */
export const PART_NEED = 1;

/** 引擎不可用时给用户看的固定原因（与 Go 侧 errOwnsUnavailable 一字不差） */
const UNAVAILABLE_REASON = '已拥有功能不可用：用户目录不可写，数据不会保存。路径见设置页。';

/** 部件键：必须和 `PartsView.vue` 的 rowKey、`PartRow` 的唯一键一致 */
export function partKey(item: string, part: string): string {
  return `${item}|${part}`;
}

/* ---------------- 内存镜像 ---------------- */

/** 全部记录，键 → 数量。视图直接读它（响应式）。 */
export const ownCounts = ref<Map<string, number>>(new Map());

/** 当前引擎；`ownsReady` 为真之后它才有结论 */
export const ownEngine = ref<OwnsEngine>('unavailable');

/** 是否已经问过 Go 存储状态：之前不要下「不可用」的结论 */
export const ownsReady = ref(false);

/** owns.json 的绝对路径（不可用时为空串），面板里如实显示 */
export const ownsPath = ref('');

/** 最近一次调 Go 失败的原因；空串表示一切正常 */
export const ownsError = ref('');

/** 最近一次导出的文件路径；空串表示没导出（用户取消了保存对话框） */
export const ownsExportPath = ref('');

/**
 * 本次启动的恢复来源，用于一次性黄色提示：
 *  - `backup`：主文件缺失/损坏，数据来自 `.bak`，可能缺少最近的录入；
 *  - `corrupt`：主文件损坏且没有可用备份，坏文件已改名留档，当前是空库；
 *  - 空串：主文件正常读取，不提示。
 */
export const ownsRecovered = ref<OwnsRecovered>('');

/** 用户关闭提示后不再重复弹（同一次启动内只提示一次） */
let recoveredDismissed = false;

/** 关掉本次启动的恢复提示 */
export function dismissRecovered(): void {
  recoveredDismissed = true;
  ownsRecovered.value = '';
}

/** 恢复来源对应的一句中文提示；空串表示不用提示（设置页与已拥有面板共用） */
export const recoveredHint = computed(() => {
  switch (ownsRecovered.value) {
    case 'backup':
      return '本次启动从上次备份恢复，可能缺少最近的录入。';
    case 'corrupt':
      return '本次启动发现 owns.json 损坏且没有可用备份：坏文件已改名留档，当前从空库开始。';
    default:
      return '';
  }
});

/** Go 侧 owns.Snapshot 的载荷 */
interface Snapshot {
  engine: string;
  path: string;
  counts: Record<string, number> | null;
  /** 本次启动的恢复来源；旧版本后端没有这个字段时按正常处理 */
  recovered?: OwnsRecovered;
}

/** Go 侧 owns.ImportResult 的载荷 */
interface GoImportResult {
  added: number;
  overwritten: number;
  skipped: number;
  /** 用户取消了文件对话框（此时三个计数都是 0） */
  canceled?: boolean;
}

/** 是否已经初始化过（重复调用 initOwns 只有第一次真正干活） */
let ready = false;

/** 取消 `owns:changed` 订阅 */
let unwatch: (() => void) | null = null;

/** 改内存镜像：换一个新 Map，保证 ref 的响应式一定会触发 */
function applyLocal(key: string, count: number): void {
  const next = new Map(ownCounts.value);
  if (count > 0) next.set(key, count);
  else next.delete(key);
  ownCounts.value = next;
}

/** 记下失败原因，同时留在控制台，方便开发时追 */
function reportError(err: unknown): void {
  const text = err instanceof Error ? err.message : String(err);
  ownsError.value = text || '已拥有功能调用失败（原因未知）';
  console.error('owns:', err);
}

/** 把 Go 的快照装进内存镜像：文件引擎时它就是唯一真相 */
function applySnapshot(snap: Snapshot): void {
  const next = new Map<string, number>();
  for (const [key, count] of Object.entries(snap.counts ?? {})) {
    if (typeof count === 'number' && count > 0) next.set(key, count);
  }
  ownCounts.value = next;
  ownsPath.value = snap.path ?? '';
  if (!recoveredDismissed) {
    ownsRecovered.value = snap.recovered === 'backup' || snap.recovered === 'corrupt' ? snap.recovered : '';
  }
  if (snap.engine === 'file') {
    ownEngine.value = 'file';
    ownsError.value = '';
  } else {
    ownEngine.value = 'unavailable';
    if (!ownsError.value) ownsError.value = UNAVAILABLE_REASON;
  }
  ownsReady.value = true;
}

/** 向 Go 要一次全量（初始化与写失败后的重新对齐都用它） */
async function fetchSnapshot(): Promise<void> {
  applySnapshot(await call<Snapshot>('API.Owns'));
}

/**
 * 初始化：从 Go 后端读一次全量，并订阅后续变更。
 *
 * 没有桥（页面在普通浏览器里跑）时 `call` 会抛错，这里接住并写成
 * `unavailable` + 原因，而不是让页面白屏。
 */
export async function initOwns(): Promise<void> {
  if (ready) return;
  ready = true;
  try {
    await fetchSnapshot();
  } catch (err) {
    ownEngine.value = 'unavailable';
    ownsReady.value = true;
    reportError(err);
    return;
  }
  if (!unwatch) unwatch = on<Snapshot>('owns:changed', applySnapshot);
}

/**
 * 旧接口：以前用它把写缓冲刷进浏览器数据库。现在每次改动都直达 Go，没有缓冲。
 * 保留空实现是因为 `initOwnsStore()` 的刷新流程还在 await 它（在
 * `features/relics/store.ts` 里），不是初始化流程。
 */
export function flush(): Promise<void> {
  return Promise.resolve();
}

/* ---------------- 读写 API ---------------- */

/** 取一个部件的拥有数量（0 表示没记过） */
export function ownCount(item: string, part: string): number {
  return ownCounts.value.get(partKey(item, part)) ?? 0;
}

/**
 * 设一个部件的拥有数量；<= 0 就是删掉这条记录。
 *
 * 先改内存镜像再调 Go：连点 `+` 时界面必须跟手。Go 落盘失败就回滚到调用前的
 * 数量并把原因写进 `ownsError`；成功时 Go 会广播 `owns:changed`，镜像以它为准。
 */
export function setOwn(item: string, part: string, count: number): void {
  if (ownEngine.value === 'unavailable' && ownsReady.value) return;

  const key = partKey(item, part);
  const prev = ownCounts.value.get(key) ?? 0;
  const next = Math.max(0, Math.floor(count));
  if (next === prev) return;

  applyLocal(key, next);
  void call('API.SetOwn', item, part, next).then(
    () => {
      ownsError.value = '';
    },
    (err: unknown) => {
      applyLocal(key, prev);
      reportError(err);
      // 这一次没写进去，但别的写入可能已经落盘：再向 Go 要一次真值。
      void fetchSnapshot().catch(() => {});
    },
  );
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

/* ---------------- 导入 / 导出 / 清空 ---------------- */

/** 导出文档的结构（Go 侧 owns.document 的形状；前端不再自己拼字节） */
export interface OwnsBackup {
  app: 'warframe-relicdb';
  kind: 'owns';
  version: 1;
  exportedAt: string;
  entries: OwnEntry[];
}

/**
 * 导出备份：Go 弹原生保存对话框并原子写文件，前端只负责提示。
 * 用户取消时 `ownsExportPath` 保持空串，界面上别说「已导出」。
 */
export async function exportOwns(): Promise<void> {
  ownsExportPath.value = '';
  try {
    ownsExportPath.value = (await call<string>('API.ExportOwns')) ?? '';
    ownsError.value = '';
  } catch (err) {
    reportError(err);
  }
}

/** 导入结果 */
export interface ImportResult {
  ok: boolean;
  /** 用户在文件对话框里取消了（Go 侧空路径），不是错误也没写盘 */
  canceled: boolean;
  added: number;
  overwritten: number;
  skipped: number;
  error?: string;
}

/**
 * 导入备份：Go 弹原生打开对话框、解析文件并写入，前端只报结果。
 *
 * 空备份由 Go 侧直接报错（replace/merge 都不写盘），所以 `ok` 且计数全 0
 * 只可能是用户取消了对话框——靠 `canceled` 区分，界面不能把它说成「导入成功」。
 * @param mode `merge` 只补缺（默认）；`replace` 先清空再写入
 */
export async function importOwns(mode: 'merge' | 'replace' = 'merge'): Promise<ImportResult> {
  try {
    const res = await call<GoImportResult>('API.ImportOwns', mode);
    ownsError.value = '';
    return {
      ok: true,
      canceled: res.canceled === true,
      added: res.added ?? 0,
      overwritten: res.overwritten ?? 0,
      skipped: res.skipped ?? 0,
    };
  } catch (err) {
    reportError(err);
    return { ok: false, canceled: false, added: 0, overwritten: 0, skipped: 0, error: ownsError.value };
  }
}

/** 清空全部记录（Go 里是先写空文档，再广播，界面以广播为准） */
export async function clearOwns(): Promise<void> {
  const backup = ownCounts.value;
  ownCounts.value = new Map();
  try {
    await call('API.ClearOwns');
    ownsError.value = '';
  } catch (err) {
    ownCounts.value = backup;
    reportError(err);
  }
}
