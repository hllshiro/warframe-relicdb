/**
 * 文本格式化：中英文名字、概率、日期。
 */
import { TIER_CN } from '@shared/constants.ts';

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

/**
 * 遗物名显示：把英文档位前缀换成中文（`Axi A21` → `后纪 A21`）。
 *
 * 四个档位单词（Lith / Meso / Neo / Axi / Requiem）不许出现在界面上，
 * 一律走这里转成中文。编号 `A21` 保留，它是社区通用代号。
 * 没有中文档位的（`Vanguard C1`）原样返回。
 * 输入可以是英文原始名，也可以已经是中文名（幂等）。
 */
/**
 * 部件复制出来的中文全名：物品中文名 + 一个空格 + 部件中文名。
 * 只复制部件名（「刀刃」）会丢掉它属于谁，粘出去没法看；物品名走 dItem，
 * 所以未译物品会退化成英文名，与界面上显示的一致。
 */
export function partCopyCN(item: string, itemCN: string | null, partCN: string): string {
  const label = dItem(item, itemCN);
  const part = stripBlueprintCN(partCN);
  return part ? `${label} ${part}` : label;
}

/** 复制时要去掉的中文后缀。 */
const BLUEPRINT_CN = /蓝图$/;

/**
 * 复制用的中文部件名：去掉尾部的「蓝图」。
 *
 * 复制的用途是粘到交易频道、搜索框或群里，「Lavos Prime 系统蓝图」里的「蓝图」
 * 是给看的，不是给用的——游戏里说「Lavos Prime 系统」就够。界面上仍显示完整名。
 * 只处理中文；英文原名（partCopyEN）刻意保持完整，两份对照才看得出区别。
 */
export function stripBlueprintCN(partCN: string): string {
  return (partCN ?? '').trim().replace(BLUEPRINT_CN, '').trim();
}

/** 部件复制出来的英文全名（没有 full 时用「物品名 + 空格 + 部件名」兜底）。 */
export function partCopyEN(item: string, part: string, full: string): string {
  const name = (part ?? '').trim();
  if (!name) return item;
  const whole = (full ?? '').trim();
  return whole || `${item} ${name}`;
}

export function dRelic(name: string): string {
  const head = name.split(' ')[0] ?? '';
  const cn = TIER_CN[head];
  return cn ? name.replace(head, cn) : name;
}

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
