/**
 * 文本格式化：中英文名字、概率、日期。
 */

/** 中文名里是否还混着拉丁字母（例如没翻译的 Prime 词缀） */
export function cnHasLatin(cn: string | null | undefined): boolean {
  return typeof cn === 'string' && /[A-Za-z]/.test(cn);
}

/**
 * 名字显示：优先中文，没有中文就用英文。
 *
 * 全站只显示中文（`raw` / `both` 两种模式已移除）。中文名铁律不变：
 * 只用灰机 UserDict / DictCY 里确实存在的中文名，查不到才回落到英文原名，
 * 绝不推导、拼接或用国服译名。需要看英文原名时用详情抽屉的中英对照表。
 */
export function dName(en: string, cn: string | null | undefined): string {
  if (!cn || cn.trim() === '') return en;
  return cn;
}

/** 物品名 */
export const dItem = (item: string, itemCN: string | null): string => dName(item, itemCN);

/** 完整部件名（`Braton Prime 枪管` / `布莱顿Prime 枪管`） */
export const dFull = (d: { full: string; fullCN: string | null }): string =>
  dName(d.full, d.fullCN);

/** 星球名 */
export const dPlanet = (planet: string, planetCN: string | null): string =>
  dName(planet, planetCN);

/** 任务类型 */
export const dType = (type: string, typeCN: string | null): string => dName(type, typeCN);

/** 概率显示：`7.69%`、`0.67%`，没有概率时返回空串 */
export function fmtChance(chance: number | null): string {
  if (chance == null || !Number.isFinite(chance)) return '';
  return `${chance.toFixed(2).replace(/\.?0+$/, '')}%`;
}

/** 概率档位：<5% 低、>=10% 高（用于配色） */
export function chanceClass(chance: number | null): '' | 'lo' | 'hi' {
  if (chance == null || !Number.isFinite(chance)) return '';
  if (chance < 5) return 'lo';
  if (chance >= 10) return 'hi';
  return '';
}

/** 日期：`2026-11-22 15:04` */
export function fmtDate(iso: string | null | undefined): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const p = (n: number): string => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** 只到日的日期：`2026-11-22` */
export function fmtDay(iso?: string | null): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const p = (n: number): string => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** 等级显示：`25–30` */
export function fmtLevel(min: number | null, max: number | null): string {
  if (min == null && max == null) return '';
  if (min == null) return String(max);
  if (max == null) return String(min);
  return `${min}–${max}`;
}
