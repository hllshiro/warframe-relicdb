/**
 * 遗物排序：先档位（古纪→前纪→中纪→后纪→安魂），再字母，最后按数字。
 * 数字必须按数值比较，否则 后纪 V1 / V2 / V10 会排错。
 */
import { TIER_ORDER } from '@shared/constants.ts';

/** `后纪 V14` → `['V', 14]`；也认英文名 `Axi V14` */
export function splitName(name: string): [string, number] {
  const parts = name.split(' ');
  const letter = parts[1] ?? '';
  const num = Number(parts[2] ?? 0);
  return [letter, Number.isFinite(num) ? num : 0];
}

/** 排序键：`[档位序号, 字母, 数字]` */
export function relicSortKey(name: string): [number, string, number] {
  const tier = name.split(' ')[0] ?? '';
  const idx = TIER_ORDER.indexOf(tier as never);
  const [letter, num] = splitName(name);
  return [idx < 0 ? 99 : idx, letter, num];
}

/** 遗物名比较器 */
export function cmpRelic(a: string, b: string): number {
  const [ta, la, na] = relicSortKey(a);
  const [tb, lb, nb] = relicSortKey(b);
  if (ta !== tb) return ta - tb;
  if (la !== lb) return la.localeCompare(lb);
  return na - nb;
}

/** 通用文本比较（空值排最后） */
export function cmpText(a: string | null | undefined, b: string | null | undefined): number {
  const sa = a ?? '';
  const sb = b ?? '';
  if (!sa && !sb) return 0;
  if (!sa) return 1;
  if (!sb) return -1;
  return sa.localeCompare(sb, 'zh-Hans-CN');
}

/** 数值比较（空值排最后） */
export function cmpNum(a: number | null | undefined, b: number | null | undefined): number {
  if (a == null && b == null) return 0;
  if (a == null) return 1;
  if (b == null) return -1;
  return a - b;
}
