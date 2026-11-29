/** 全站共享的常量（前端与服务端都用得到） */

import type { Rarity, Tier } from './types.ts';

/** 档位排序（同时用于遗物编号排序） */
export const TIER_ORDER: Tier[] = ['Lith', 'Meso', 'Neo', 'Axi', 'Requiem'];

/** 档位中文名（顺序：古纪 → 前纪 → 中纪 → 后纪，与 TIER_ORDER 一致） */
export const TIER_CN: Record<string, string> = {
  Lith: '古纪',
  Meso: '前纪',
  Neo: '中纪',
  Axi: '后纪',
  Requiem: '安魂',
};

/** 稀有度中文名（从低到高：常见 → 罕见 → 稀有） */
export const RARITY_CN: Record<string, string> = {
  Common: '常见',
  Uncommon: '罕见',
  Rare: '稀有',
};

/** 稀有度排序权重 */
export const RARITY_ORDER: Record<string, number> = {
  Common: 0,
  Uncommon: 1,
  Rare: 2,
};

export const RARITY_LIST: Rarity[] = ['Common', 'Uncommon', 'Rare'];

/** 部件英文 → 中文（界面显示用；未收录的原样显示） */
export const PART_CN: Record<string, string> = {
  Blueprint: '蓝图',
  Stock: '枪托',
  Barrel: '枪管',
  Receiver: '枪机',
  Blade: '刀刃',
  Handle: '握柄',
  Grip: '握把',
  'Lower Limb': '下弓臂',
  'Upper Limb': '上弓臂',
  String: '弓弦',
  'Chassis Blueprint': '机体蓝图',
  'Neuroptics Blueprint': '头部神经光元蓝图',
  'Systems Blueprint': '系统蓝图',
  Head: '头部',
  Carapace: '甲壳',
  Systems: '系统',
  'Harness Blueprint': '背带蓝图',
  'Wings Blueprint': '机翼蓝图',
  Link: '连接件',
  Pouch: '弹袋',
  Stars: '星镖',
  Blades: '刃爪',
  Gauntlet: '护手',
  Hilt: '刀柄',
};

/** 显示语言模式（已固定为中文；保留类型是为了兼容旧引用） */
export type LangMode = 'cn';

/** 筛选面板每行折叠时显示多少个标签（与行首类别名共用同一阈值） */
export const COLLAPSED_LIMIT = 18;

/** 遗物表 / 部件表 / 物品总览 三个视图 */
export type ViewKey = 'relics' | 'parts' | 'items' | 'versions';

/** 在库状态筛选 */
export type StatusFilter = 'available' | 'vaulted' | 'all';

/** 纪元筛选：cur = U43+，old = U30- */
export type EraFilter = 'all' | 'cur' | 'old';

/** 可获取性筛选 */
export type ObtainableFilter = 'all' | 'yes' | 'partial' | 'no';

/**
 * 拥有情况筛选。
 * 「已拥有」判定为**已凑齐**（该部件数量达到需求），不是「有过一个」——
 * 差一个部件还要继续刷，不该被藏起来。
 */
export type OwnsFilter = 'all' | 'owned' | 'hide';

/** localStorage 键名 */
export const STORAGE_KEYS = {
  expand: 'relicdb.expand',
  sort: 'relicdb.sort',
} as const;
