/**
 * 三个视图的列定义。单元格内容全部用 cells.ts 里的片段拼装。
 */
import { h } from 'vue';
import type { Column } from '@/components/DataTable.ts';
import type { PrimeItem, Relic } from '@shared/types.ts';
import {
  badge,
  detailHint,
  dropChips,
  locList,
  muted,
  ownProgress,
  ownStepper,
  relicChip,
} from '@/components/cells.ts';
import { dItem, dRelic, partCopyCN, partCopyEN } from '@/core/format.ts';
import { itemOwned, ownCount, partFilled } from '@/core/owns.ts';
import { RARITY_CN } from '@shared/constants.ts';
import {
  bumpOwnCount,
  focusLocation,
  gotoItem,
  neededRelicsOf,
  openItem,
  openRelic,
  relicIndex,
  visibleLocations,
  type PartRow,
} from './store.ts';

/** 遗物表 */
export const relicColumns: Array<Column<Relic>> = [
  {
    key: 'name',
    label: '遗物',
    sortable: true,
    cell: (r) =>
      h('span', {}, [
        h('span', { class: 'relic', 'data-copy': r.nameCN || dRelic(r.name) }, r.nameCN || dRelic(r.name)),
        r.isBaro ? h('span', { class: 'ml4' }, badge("Baro", 'cn')) : null,
        detailHint(),
      ]),
  },
  {
    key: 'tier',
    label: '档位',
    sortable: true,
    cell: (r) =>
      h('span', {}, [h('span', { class: 'relic', 'data-copy': r.tierCN || r.tier }, r.tierCN || r.tier)]),
  },  {
    key: 'status',
    label: '状态',
    sortable: true,
    cell: (r) =>
      r.vaulted
        ? h('span', { class: 'muted' }, `已入库${r.vaultedIn ? ` ${r.vaultedIn}` : ''}`)
        : badge('在库', 'ok'),  },
  {
    key: 'introduced',
    label: '引入版本',
    sortable: true,
    cell: (r) => r.introduced || muted(),
  },
  {
    key: 'locations',
    label: '出处（地图 · 任务）',
    sortable: true,
    cell: (r) => locList(visibleLocations(r), focusLocation),
  },
  {
    key: 'rare',
    label: '稀有 (R)',
    sortable: true,
    cell: (r) => dropChips(r.rare, 'Rare', openItem),
  },
  {
    key: 'uncommon',
    label: '罕见 (U)',
    sortable: true,
    cell: (r) => dropChips(r.uncommon, 'Uncommon', openItem),
  },
  {
    key: 'common',
    label: '常见 (C)',
    sortable: true,
    cell: (r) => dropChips(r.common, 'Common', openItem),
  },
];

/** 部件 / 物品表 */
export const partColumns: Array<Column<PartRow>> = [
  {
    key: 'source',
    label: '出处遗物',
    sortable: true,
    cell: (p) => {
      const first = p.availableFrom[0] ?? p.sources[0];
      if (!first) return muted();
      const rest = (p.availableFrom.length || p.sources.length) - 1;
      return h('span', {}, [
        h('span', { class: 'relic', 'data-copy': dRelic(first) }, dRelic(first)),
        rest > 0 ? h('span', { class: 'locmore' }, `${rest} 个其他遗物`) : null,
      ]);
    },
  },
  {
    key: 'item',
    label: '物品',
    sortable: true,
    cell: (p) =>
      h(
        'span',
        { class: 'relic', 'data-copy': dItem(p.item, p.itemCN), 'data-copy-en': p.item },
        dItem(p.item, p.itemCN),
      ),
  },
  {
    key: 'part',
    label: '部件',
    sortable: true,
    cell: (p) =>
      h(
        'span',
        {
          'data-copy': partCopyCN(p.item, p.itemCN, p.partCN),
          'data-copy-en': partCopyEN(p.item, p.part, p.full),
        },
        p.partCN,
      ),
  },
  {
    key: 'category',
    label: '分类',
    sortable: true,
    cell: (p) => badge(p.category),
  },
  {
    key: 'rarity',
    label: '稀有度',
    sortable: true,
    cell: (p) => badge(RARITY_CN[p.rarity] ?? p.rarity, p.rarity === 'Rare' ? 'partial' : ''),
  },
  {
    key: 'own',
    label: '拥有',
    sortable: true,
    cell: (p) =>
      ownStepper({
        count: ownCount(p.item, p.part),
        filled: partFilled(p.item, p.part),
        label: partCopyCN(p.item, p.itemCN, p.partCN),
        onMinus: () => bumpOwnCount(p.item, p.part, -1),
        onPlus: () => bumpOwnCount(p.item, p.part, 1),
      }),
  },
  {
    key: 'availableFrom',
    label: '在库出处',
    sortable: true,
    cell: (p) => {
      if (!p.availableFrom.length) return h('span', { class: 'locs-none' }, '已入库，暂无在库出处');
      return h(
        'span',
        { class: 'srcs' },
        p.availableFrom.map((s) => relicChip(s, false, openRelic, dRelic(s))),
      );
    },
  },
  {
    key: 'sources',
    label: '全部出处',
    sortable: false,
    cell: (p) =>
      h(
        'span',
        { class: 'srcs' },
        p.sources.map((s) => relicChip(s, p.availableFrom.includes(s) === false, openRelic, dRelic(s))),
      ),
  },
];

/** 物品总览 */
export const itemColumns: Array<Column<PrimeItem>> = [
  {
    key: 'item',
    label: '物品',
    sortable: true,
    cell: (it) =>
      h('span', {}, [
        h(
          'span',
          { class: 'relic', 'data-copy': dItem(it.item, it.itemCN), 'data-copy-en': it.item },
          dItem(it.item, it.itemCN),
        ),
        detailHint(),
      ]),
  },
  {
    key: 'category',
    label: '分类',
    sortable: true,
    cell: (it) => badge(it.category),
  },
  {
    key: 'own',
    label: '拥有进度',
    sortable: true,
    cell: (it) => {
      const prog = itemOwned(it);
      return ownProgress(prog.done, prog.total);
    },
  },
  {
    key: 'partCount',
    label: '部件数',
    sortable: true,
    cell: (it) => h('span', { class: 'num' }, String(it.partCount)),
  },
  {
    key: 'status',
    label: '凑齐状态',
    sortable: true,
    cell: (it) =>
      it.obtainable
        ? badge('✓ 可全套凑齐', 'ok')
        : it.partially
          ? badge('部分部件可获取', 'partial')
          : badge('全部入库', 'no'),
  },
  {
    key: 'availableCount',
    label: '在库件',
    sortable: true,
    cell: (it) => {
      const n = it.parts.filter((p) => p.availableFrom.length > 0).length;
      return h('span', { class: 'num' }, `${n}/${it.partCount}`);
    },
  },
  {
    key: 'needed',
    label: '需要的在库遗物',
    sortable: true,
    cell: (it) => {
      const needed = neededRelicsOf(it);
      if (!needed.length) return muted('—');
      return h(
        'span',
        { class: 'srcs' },
        needed.map((s) => relicChip(s, false, openRelic, dRelic(s))),
      );
    },
  },
];

/** 导出 CSV 时用：把遗物的一行压平成字符串数组 */
export function relicCSVRow(r: Relic): unknown[] {
  return [
    r.nameCN || dRelic(r.name),
    r.name,
    r.tier,
    r.tierCN,
    r.vaulted ? '已入库' : '在库',
    r.vaultedIn,
    r.introduced,
    r.isBaro ? '是' : '否',
    r.locations.length,
    r.locations
      .map((l) => `${l.planet} / ${l.node} / ${l.type}${l.rotation ? ` [${l.rotation}]` : ''}${l.chance != null ? ` ${l.chance}%` : ''}`)
      .join(' | '),
    r.rare.map((d) => d.full).join(' | '),
    r.uncommon.map((d) => d.full).join(' | '),
    r.common.map((d) => d.full).join(' | '),
    r.drops.length,
  ];
}

export function partCSVRow(p: PartRow): unknown[] {
  const locs = p.availableFrom.flatMap((s) => relicIndex.value.get(s)?.locations ?? []);
  const locText = [...new Set(locs.map((l) => `${l.planet} / ${l.type}`))].join(' | ');
  return [
    dItem(p.item, p.itemCN),
    p.item,
    p.category,
    p.partCN,
    p.part,
    p.rarity,
    RARITY_CN[p.rarity] ?? p.rarity,
    ownCount(p.item, p.part),
    p.availableFrom.map(dRelic).join(' | '),
    p.sources.map(dRelic).join(' | '),
    locText,
    p.availableFrom.length > 0 ? '在库可获取' : '已入库',
  ];
}

export function itemCSVRow(it: PrimeItem): unknown[] {
  const prog = itemOwned(it);
  return [
    dItem(it.item, it.itemCN),
    it.item,
    it.category,
    it.partCount,
    `${prog.done}/${prog.total}`,
    it.obtainable ? '可全套凑齐' : it.partially ? '部分部件可获取' : '全部入库',
    it.parts.filter((p) => p.availableFrom.length > 0).length,
    neededRelicsOf(it).map(dRelic).join(' | '),
  ];
}

export { gotoItem };
