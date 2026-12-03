/**
 * 按发布版本组织 Prime 物品 —— 纯计算，不依赖 Vue。
 * 版本数据来自 data/versions.json（internal/pipeline/versions.go 的 BuildVersions 生成）。
 */
import type { PrimeItem, RelicDataset, VersionsFile } from '@shared/types.ts';

/** 一条出处遗物（只带展示需要的字段） */
export interface VersionRelicRef {
  name: string;
  /** 中文遗物名，如 "后纪 A21" */
  nameCN: string;
  tier: string;
  vaulted: boolean;
}

/** 一个零件：名称 + 稀有度 + 它来自哪些遗物 */
export interface VersionPartView {
  part: string;
  partCN: string;
  full: string;
  fullCN: string | null;
  rarity: string;
  relics: VersionRelicRef[];
  availableCount: number;
}

/** 一件物品：元信息 + 全部零件 */
export interface VersionItemView {
  item: string;
  itemCN: string | null;
  category: string;
  kind: string;
  status: PrimeItem['status'];
  obtainable: boolean;
  partCount: number;
  availableParts: number;
  parts: VersionPartView[];
}

/** 一个版本 tab */
export interface VersionGroup {
  version: string;
  items: VersionItemView[];
  availableItems: number;
  partCount: number;
}

/** 物品分类的展示顺序：战甲 → 主手 → 副手 → 近战 → 其他 */
export const CATEGORY_ORDER = ['战甲', '主武器', '副武器', '近战'] as const;

/** 分类中文 → 界面短名（主手 / 副手 更短，且顺序按单手武器排） */
export const CATEGORY_LABEL: Record<string, string> = {
  主武器: '主手',
  副武器: '副手',
};

export function categoryLabel(category: string): string {
  return CATEGORY_LABEL[category] ?? category;
}

/** 分类权重：不在 CATEGORY_ORDER 里的一律排到最后（守护、Archwing 等） */
function categoryRank(category: string): number {
  const i = (CATEGORY_ORDER as readonly string[]).indexOf(category);
  return i === -1 ? CATEGORY_ORDER.length : i;
}

/** 按分类展示顺序比较（同分类返回 0） */
export function compareCategory(a: string, b: string): number {
  return categoryRank(a) - categoryRank(b);
}

/**
 * 一件物品的收集进度：已凑齐的部件数 / 总部件数。
 *
 * 纯函数，不读拥有记录——由调用方传入 `isFilled(部件名)`。
 * 这样 `versions.ts` 保持不依赖 Vue 与 localStorage，能被脚本直接测试。
 */
export function itemProgress<T extends { parts: Array<{ part: string }> }>(
  it: T,
  isFilled: (item: string, part: string) => boolean,
  itemKey?: string,
): { done: number; total: number; complete: boolean } {
  const key = itemKey ?? (it as { item?: string }).item ?? '';
  const total = it.parts.length;
  const done = it.parts.filter((p) => isFilled(key, p.part)).length;
  return { done, total, complete: total > 0 && done === total };
}

/** 一个版本里已凑齐的件数 / 总件数，显示在版本头上 */
export function groupProgress<T extends { parts: Array<{ part: string }> }>(
  group: { items: T[] },
  isFilled: (item: string, part: string) => boolean,
): { owned: number; total: number } {
  return {
    owned: group.items.filter((it) => itemProgress(it, isFilled).complete).length,
    total: group.items.length,
  };
}

/** 数字版本按数值比较；文字版本（`The Silver Grove 3`）永远排在数字版本之后 */
export function compareVersionDesc(a: string, b: string): number {
  const pa = /^(\d+)(?:\.(\d+))?(?:\.(\d+))?/.exec(a);
  const pb = /^(\d+)(?:\.(\d+))?(?:\.(\d+))?/.exec(b);
  if (pa && !pb) return -1;
  if (!pa && pb) return 1;
  if (!pa || !pb) return a < b ? 1 : a > b ? -1 : 0;
  const na = [Number(pa[1]), Number(pa[2] ?? 0), Number(pa[3] ?? 0)];
  const nb = [Number(pb[1]), Number(pb[2] ?? 0), Number(pb[3] ?? 0)];
  for (let i = 0; i < 3; i += 1) {
    if (na[i] !== nb[i]) return nb[i]! - na[i]!;
  }
  return 0;
}

/** 把数据集 + 版本索引拼成「版本 → 物品 → 零件 → 出处遗物」 */
export function buildVersionGroups(
  dataset: RelicDataset,
  versions: VersionsFile,
): VersionGroup[] {
  const relicByName = new Map(dataset.relics.map((r) => [r.name, r]));
  const groups = new Map<string, VersionItemView[]>();

  for (const it of dataset.items) {
    const entry = versions.items[it.item];
    if (!entry) continue;

    const parts: VersionPartView[] = it.parts.map((p) => {
      const relics: VersionRelicRef[] = [];
      for (const name of p.sources) {
        const relic = relicByName.get(name);
        if (!relic) continue;
        relics.push({ name, nameCN: relic.nameCN || name, tier: relic.tier, vaulted: relic.vaulted });
      }
      return {
        part: p.part,
        partCN: p.partCN,
        full: p.full,
        fullCN: p.fullCN,
        rarity: p.rarity,
        relics,
        availableCount: relics.filter((r) => !r.vaulted).length,
      };
    });

    const view: VersionItemView = {
      item: it.item,
      itemCN: it.itemCN,
      category: it.category,
      kind: entry.kind,
      status: it.status,
      obtainable: it.obtainable,
      partCount: parts.length,
      availableParts: parts.filter((p) => p.availableCount > 0).length,
      parts,
    };

    const list = groups.get(entry.version);
    if (list) list.push(view);
    else groups.set(entry.version, [view]);
  }

  return [...groups.entries()]
    .map(([version, items]) => ({
      version,
      items: items.sort(
        (a, b) => compareCategory(a.category, b.category) || a.item.localeCompare(b.item),
      ),
      availableItems: items.filter((i) => i.status === 'available').length,
      partCount: items.reduce((n, i) => n + i.partCount, 0),
    }))
    .sort((a, b) => compareVersionDesc(a.version, b.version));
}
