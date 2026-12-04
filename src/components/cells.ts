/**
 * 单元格片段：档位 chip、稀有度、出处 chip、掉落 chip 等。
 * 用 h() 拼，方便被列定义直接调用。
 *
 * 关于交互：所有游戏文本都带 `data-copy`，由 core/copy.ts 的全局监听器负责复制。
 * 本身可点开的 chip（出处、掉落、遗物）仍然保留自己的 click：
 *  - 单击 = 复制文本（不会冒泡到行，所以不会打开详情）
 *  - Alt + 单击 = 执行它原本的动作（打开详情 / 聚焦出处）
 * 行点击（非 chip 区域）照旧打开详情。
 */
import { h, type VNode } from 'vue';
import type { RelicDropBrief, RelicLocation } from '@shared/types.ts';
import { RARITY_CN } from '@shared/constants.ts';
import {
  chanceClass,
  dFull,
  dPlanet,
  dType,
  fmtChance,
  fmtLevel,
  stripBlueprintCN,
} from '@/core/format.ts';

/** 是否按住了 Alt（Alt + 单击 = 走 chip 原本的动作） */
function withAlt(e: MouseEvent): boolean {
  return e.altKey;
}

/**
 * 稀有度 → 游戏内配色类名。
 * Common 铜 / Uncommon 银 / Rare 金，颜色由 style.css 的 --common/--uncommon/--rare 给出。
 */
export function rarityClass(rarity: string): 'c' | 'u' | 'r' {
  return rarity === 'Rare' ? 'r' : rarity === 'Uncommon' ? 'u' : 'c';
}

/** 稀有度 */
export function rarityBadge(rarity: string): VNode {
  return h('span', { class: `drop ${rarityClass(rarity)}` }, RARITY_CN[rarity] ?? rarity);
}

/** 通用 badge（ok / no / partial / cn / warn） */
export function badge(text: string, cls = ''): VNode {
  return h('span', { class: `badge ${cls}`.trim() }, text);
}

/** 「详情 ›」提示 */
export function detailHint(text = '详情 ›'): VNode {
  return h('span', { class: 'rowinfo noRowClick' }, text);
}

/** 灰色占位 */
export function muted(text = '—'): VNode {
  return h('span', { class: 'muted' }, text);
}

/** 一个出处 chip（地图 · 节点 · 任务类型 · 轮次 · 概率） */
export function locChip(loc: RelicLocation, onFocus: (loc: RelicLocation) => void): VNode {
  const children: VNode[] = [];
  const planet = dPlanet(loc.planet, loc.planetCN);
  children.push(h('span', { class: 'pl' }, planet));

  const showNode = Boolean(loc.node) && loc.node !== loc.planet && loc.node !== loc.type;
  if (showNode) children.push(h('span', { class: 'nd' }, loc.node));

  const type = loc.type ? dType(loc.type, loc.typeCN) : '';
  if (loc.type) {
    children.push(h('span', { class: 'tp' }, `${showNode ? ' · ' : ''}${type}`));
  }
  if (loc.rotation) children.push(h('span', { class: 'rot' }, `轮次 ${loc.rotation}`));
  if (loc.radiant) children.push(h('span', { class: 'rd' }, '光辉'));

  const chance = fmtChance(loc.chance);
  if (chance) children.push(h('span', { class: `pc ${chanceClass(loc.chance)}`.trim() }, chance));

  // 复制内容是「地图 · 节点 · 任务类型」这种可直接拿去检索的短串，不含轮次与概率
  const copyText = [planet, showNode ? loc.node : '', type].filter(Boolean).join(' · ');

  const title = [
    `节点：${loc.node || loc.planet}`,
    loc.type ? `任务类型：${loc.type}` : '',
    loc.minLevel != null || loc.maxLevel != null ? `等级：${fmtLevel(loc.minLevel, loc.maxLevel)}` : '',
    loc.darkSector ? '黑暗地带' : '',
    loc.archwing ? 'Archwing' : '',
    loc.synthetic ? '该出处没有固定星图节点，按掉落表名称归并' : '',
    chance ? `概率：${chance}` : '',
    '',
    '单击复制 · Alt+单击聚焦',
  ]
    .filter((line, i, arr) => line !== '' || i === arr.length - 2)
    .join('\n');

  return h(
    'span',
    {
      class: `loc clickable noRowClick${loc.synthetic ? ' syn' : ''}`,
      title,
      'data-copy': copyText,
      onClick: (e: MouseEvent) => {
        e.stopPropagation();
        if (withAlt(e)) onFocus(loc);
      },
    },
    children,
  );
}

/** 出处列表：最多 max 个，超出折叠为 `+N 更多` */
export function locList(
  locs: RelicLocation[],
  onFocus: (loc: RelicLocation) => void,
  max = 3,
): Array<VNode | string> {
  if (!locs.length) return [h('span', { class: 'locs-none' }, '—')];
  const shown: VNode[] = locs.slice(0, max).map((loc) => locChip(loc, onFocus));
  if (locs.length > max) {
    shown.push(h('span', { class: 'locmore noRowClick' }, `+${locs.length - max} 更多`));
  }
  return [h('span', { class: 'locwrap' }, shown)];
}

/** 掉落 chip（单击复制部件名，Alt + 单击跳到物品详情） */
export function dropChip(
  d: RelicDropBrief,
  rarity: 'Common' | 'Uncommon' | 'Rare',
  onItem: (item: string) => void,
): VNode {
  const text = dFull(d);
  // 复制用的文本去掉尾部的「蓝图」（界面仍然显示完整名）。
  const copyText = stripBlueprintCN(text);
  return h(
    'span',
    {
      class: `drop ${rarityClass(rarity)} clickable noRowClick`,
      title: `${d.full}\n\n单击复制 · Alt+单击查看物品详情`,
      'data-copy': copyText,
      'data-copy-en': d.full,
      onClick: (e: MouseEvent) => {
        e.stopPropagation();
        if (withAlt(e)) onItem(d.item);
      },
    },
    text,
  );
}

/** 一组掉落 chip；空时显示 — */
export function dropChips(
  list: RelicDropBrief[],
  rarity: 'Common' | 'Uncommon' | 'Rare',
  onItem: (item: string) => void,
): Array<VNode | string> {
  if (!list.length) return [muted()];
  return list.map((d) => dropChip(d, rarity, onItem));
}

/**
 * 可点击遗物 chip（部件表 / 物品总览用），入库的加删除线。单击复制，Alt + 单击打开。
 *
 * `display` 是要显示的文本（通常是中文遗物名）；不传则显示 `name` 本身。
 * 复制出去的一定是 `display`，`name` 只用来回调打开详情。
 */
export function relicChip(
  name: string,
  vaulted: boolean,
  onOpen: (name: string) => void,
  display?: string,
): VNode {
  const text = display ?? name;
  const state = vaulted ? '已入库' : '当前在库';
  return h(
    'span',
    {
      class: `chip relicchip noRowClick${vaulted ? ' vault' : ''}`,
      title: `${text}（${state}）\n\n单击复制 · Alt+单击查看详情`,
      'data-copy': text,
      onClick: (e: MouseEvent) => {
        e.stopPropagation();
        if (withAlt(e)) onOpen(name);
      },
    },
    text,
  );
}

/* ---------------- 已拥有：数量控件 ---------------- */

/**
 * 部件拥有数量控件：`− 2 +`。
 *
 * 交互约定：
 *  - 三个可点元素都带 `noRowClick`（单击不会打开行详情）也**不带** `data-copy`
 *    （否则会被 copy.ts 的全局监听器抢走）。
 *  - 数量为 0 时只显示一个浅灰的 `+`，点一次变 1。
 *  - 回到 0 就删掉这条记录。
 *
 * 不用 `<button>`：全局那条 `button { padding: 6px 10px; font-size: 13px }`
 * 曾把「数量为 0 时只剩一个 +」撑成大方块，按钮还得逐条压样式才勉强正常。
 * 改用 `span[role=button]` 后**根本命中不了 button 选择器**，尺寸只由下面两条
 * 规则里的行内尺寸决定，不会再被别处的排版规则放大。
 *
 * @param filled 是否已凑齐（凑齐时加 `on` 类，样式上高亮）
 */
export function ownStepper(opts: {
  count: number;
  filled: boolean;
  onMinus: () => void;
  onPlus: () => void;
  /** 无障碍标签用的部件名 */
  label?: string;
}): VNode {
  const { count, filled, onMinus, onPlus, label } = opts;
  const nudge = (delta: number) => (e: MouseEvent) => {
    e.stopPropagation();
    if (delta > 0) onPlus();
    else onMinus();
  };
  const step = (cls: string, text: string, title: string, delta: number): VNode =>
    h(
      'span',
      {
        class: `ownbtn ${cls}`,
        role: 'button',
        tabindex: '0',
        'data-own': delta > 0 ? '+' : '-',
        title,
        onClick: nudge(delta),
        onKeydown: (e: KeyboardEvent) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            e.stopPropagation();
            nudge(delta)(e as unknown as MouseEvent);
          }
        },
      },
      text,
    );

  const who = label ?? '该部件';
  if (count <= 0) {
    return h('span', { class: 'ownstep empty noRowClick' }, [
      step('plus', '+', `${who}：标记为已拥有（+1）`, 1),
    ]);
  }
  return h('span', { class: `ownstep noRowClick${filled ? ' on' : ''}` }, [
    step('minus', '−', count === 1 ? `${who}：清空这条记录` : `${who}：-1`, -1),
    h('span', { class: 'ownnum', 'data-own': String(count) }, String(count)),
    step('plus', '+', `${who}：+1`, 1),
  ]);
}

/** 物品凑齐进度：`2/4`，全凑齐时显示 `✓ 已凑齐` */
export function ownProgress(done: number, total: number): VNode {
  const complete = total > 0 && done === total;
  const title = complete
    ? `已凑齐全部 ${total} 个部件`
    : `${total} 个部件里已凑齐 ${done} 个`;
  return h(
    'span',
    {
      class: `ownprog noRowClick${complete ? ' done' : done > 0 ? ' part' : ''}`,
      title,
    },
    complete ? `✓ 已凑齐` : `${done}/${total}`,
  );
}

