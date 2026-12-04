<script setup lang="ts">
/**
 * 详情抽屉：遗物 ↔ 物品可以互相跳转。
 * 只显示当前这一个（不记浏览历史，跳过去就是跳过去）。
 */
import { computed } from 'vue';
import { dItem, dRelic } from '@/core/format.ts';
import { itemOwned, ownCount, partFilled } from '@/core/owns.ts';
import { RARITY_CN, TIER_CN } from '@shared/constants.ts';
import type { Rarity, RelicDrop, RelicLocation } from '@shared/types.ts';
import LocList from '@/components/LocList.ts';
import DropChips from '@/components/DropChips.ts';
import RelicChipList from '@/components/RelicChipList.ts';
import OwnStep from '@/components/OwnStep.ts';
import { rarityClass } from '@/components/cells.ts';
import {
  bumpOwnCount,
  closeDrawer,
  drawerEntry,
  focusLocation,
  itemIndex,
  neededRelicsOf,
  openItem,
  openRelic,
  relicIndex,
} from '../store.ts';

const entry = computed(() => drawerEntry.value);

const relic = computed(() =>
  entry.value?.kind === 'relic' ? (relicIndex.value.get(entry.value.key) ?? null) : null,
);

const item = computed(() =>
  entry.value?.kind === 'item' ? (itemIndex.value.get(entry.value.key) ?? null) : null,
);

const title = computed(() => {
  if (relic.value) return relic.value.nameCN || dRelic(relic.value.name);
  if (item.value) return dItem(item.value.item, item.value.itemCN);
  return '';
});

/** 出处按地图分组 */
const locsByPlanet = computed<Array<{ planet: string; planetCN: string | null; locs: RelicLocation[] }>>(() => {
  const r = relic.value;
  if (!r) return [];
  const map = new Map<string, { planet: string; planetCN: string | null; locs: RelicLocation[] }>();
  for (const loc of r.locations) {
    const hit = map.get(loc.planet);
    if (hit) hit.locs.push(loc);
    else map.set(loc.planet, { planet: loc.planet, planetCN: loc.planetCN, locs: [loc] });
  }
  return [...map.values()];
});

/**
 * 掉落的扁平列表（稀有 → 罕见 → 常见），每项一行、带自己的数量控件。
 * 分组 chip 挤在一行时放不下 `− 1 +`，改成一行一项反而更像「掉落表」。
 *
 * 注意用 `relic.drops`（`RelicDrop`，带 part/rarity），不要用 `relic.rare` 那三个
 * 列表——它们是 `RelicDropBrief`，没有部件名，算不出拥有记录的键。
 */
const dropOrder = ['Rare', 'Uncommon', 'Common'] as const;
const dropRows = computed(() => {
  const r = relic.value;
  if (!r) return [];
  const rows: Array<{ rarity: Rarity; label: string; drop: RelicDrop }> = [];
  for (const rarity of dropOrder) {
    for (const drop of r.drops) {
      if (drop.rarity !== rarity) continue;
      rows.push({ rarity, label: RARITY_CN[rarity] ?? rarity, drop });
    }
  }
  return rows;
});

/** 这颗遗物的掉落里已经凑齐了几项 */
const relicOwned = computed(() => {
  const rows = dropRows.value;
  if (!rows.length) return { done: 0, total: 0 };
  let done = 0;
  for (const row of rows) if (partFilled(row.drop.item, row.drop.part)) done += 1;
  return { done, total: rows.length };
});

const statusText = computed(() => {
  const r = relic.value;
  if (!r) return '';
  return r.vaulted ? `已入库${r.vaultedIn ? `（${r.vaultedIn}）` : ''}` : '在库';
});

const itemStatusText = computed(() => {
  const it = item.value;
  if (!it) return '';
  return it.obtainable ? '✓ 可全套凑齐' : it.partially ? '部分部件可获取' : '全部入库';
});

const needed = computed(() => (item.value ? neededRelicsOf(item.value) : []));

/** 物品的凑齐进度（从部件数量现算） */
const ownedProgress = computed(() => (item.value ? itemOwned(item.value) : null));

const ownedText = computed(() => {
  const p = ownedProgress.value;
  if (!p) return '';
  return p.complete ? `✓ 已凑齐（${p.total}/${p.total}）` : `已凑齐 ${p.done}/${p.total} 个部件`;
});

/** 英文遗物名 → 中文显示名（优先用数据里的 nameCN） */
function relicLabel(name: string): string {
  return relicIndex.value.get(name)?.nameCN ?? dRelic(name);
}

/**
 * 中英对照表：全站界面只显示中文，想核对英文原名时看这里。
 *
 * 数据来源就是页面已有的字段，不需要额外请求：
 *  - 物品 / 部件：`itemCN` ↔ `item`、`partCN` ↔ `part`
 *  - 地图 / 任务类型：`planetCN` ↔ `planet`、`typeCN` ↔ `type`
 *  - 遗物名：官方没有中文译名（names.json 里没有 "Lith A1" 这类条目），
 *    所以这一行的中文列会空着，按"未译"标出来，而不是硬编一个译名。
 *  - 分类（战甲 / 主武器…）本来就是中文维度，没有英文原文，不放进对照表。
 */
interface TransRow {
  kind: string;
  cn: string;
  en: string;
  /** 中文名是否缺失（缺失时高亮为"未译"，绝不推导译文） */
  missing: boolean;
}

const transRows = computed<TransRow[]>(() => {
  const rows: TransRow[] = [];
  // 去重：同一地图、同一任务类型只列一行
  const seen = new Set<string>();
  /**
   * @param translated 是否属于「数据驱动、查不到就必须标未译」的词条
   *
   * 档位（古纪/前纪/中纪/后纪/安魂）是界面固定词表（`TIER_CN`），
   * 原文本身就是英文（Lith/Meso/Neo/Axi/Requiem），所以它们在对照表里
   * 始终算有中文，不该被标成「未译」。
   */
  const push = (
    kind: string,
    en: string,
    cn: string | null | undefined,
    translated = true,
  ): void => {
    const key = `${kind}\u0000${en}`;
    if (seen.has(key)) return;
    seen.add(key);
    const zh = (cn ?? '').trim();
    rows.push({ kind, cn: zh, en, missing: translated && !zh });
  };

  const r = relic.value;
  if (r) {
    push('档位', r.tier, r.tierCN || TIER_CN[r.tier], false);
    for (const loc of r.locations) {
      push('地图', loc.planet, loc.planetCN);
      if (loc.type) push('任务类型', loc.type, loc.typeCN);
    }
  }

  const it = item.value;
  if (it) {
    push('物品', it.item, it.itemCN);
    for (const p of it.parts) push('部件', p.part, p.partCN);
  }

  return rows;
});

/** 真正有中文（且和英文不同）的行数，用于标题提示 */
const transStats = computed(() => {
  const all = transRows.value;
  return { total: all.length, done: all.filter((x) => !x.missing).length };
});
</script>

<template>
  <aside v-if="entry" class="drawer">
    <div class="drawer-head">
      <span
        :data-copy="title"
        :data-copy-en="item?.item ?? relic?.name ?? ''"
        :title="item || relic ? '单击复制 · Ctrl+单击复制英文原名' : '单击复制'"
      >
        {{ title }}
      </span>
      <button @click="closeDrawer">✕</button>
    </div>

    <div class="drawer-body">
      <!-- ================= 遗物详情 ================= -->
      <template v-if="relic">
        <div class="dsec">
          <h3>基本信息</h3>
          <div class="drow">
            <span class="k">档位</span><span class="v" :data-copy="relic.tierCN" :data-copy-en="relic.tier">{{ relic.tierCN || TIER_CN[relic.tier] || relic.tier }}</span>
          </div>
          <div class="drow"><span class="k">状态</span><span class="v">{{ statusText }}</span></div>
          <div class="drow">
            <span class="k">引入版本</span><span class="v">{{ relic.introduced || '未知' }}</span>
          </div>
          <div class="drow">
            <span class="k">来源</span>
            <span class="v">{{ relic.isBaro ? "Baro Ki'Teer 限定" : '常规虚空遗物' }}</span>
          </div>
          <div class="drow">
            <span class="k">出处</span><span class="v">{{ relic.locations.length }} 处</span>
          </div>
        </div>

        <div v-if="relic.drops.length" class="dsec">
          <h3>
            掉落（{{ relic.drops.length }} 项）
            <span class="muted transtat">{{ relicOwned.done }}/{{ relicOwned.total }} 已凑齐</span>
          </h3>
          <div
            v-for="row in dropRows"
            :key="`${row.drop.item}|${row.drop.part}`"
            class="drow"
          >
            <span class="k">
              <span class="rtag" :class="rarityClass(row.rarity)">{{ row.label }}</span>
            </span>
            <span class="v">
              <span class="owncell">
                <OwnStep
                  :count="ownCount(row.drop.item, row.drop.part)"
                  :filled="partFilled(row.drop.item, row.drop.part)"
                  :label="row.drop.fullCN || row.drop.full"
                  @minus="bumpOwnCount(row.drop.item, row.drop.part, -1)"
                  @plus="bumpOwnCount(row.drop.item, row.drop.part, 1)"
                />
              </span>
              <DropChips :drops="[row.drop]" :rarity="row.rarity" :on-item="openItem" />
            </span>
          </div>
        </div>

        <div v-if="relic.locations.length" class="dsec">
          <h3>出处（{{ relic.locations.length }} 处）</h3>
          <div v-for="group in locsByPlanet" :key="group.planet" class="drow">
            <span
              class="k"
              :data-copy="group.planetCN ?? group.planet"
              :data-copy-en="group.planet"
              :title="group.planetCN ? '单击复制中文 · Ctrl+单击复制英文' : '单击复制'"
            >{{ group.planetCN ?? group.planet }}</span>
            <span class="v">
              <LocList :locs="group.locs" :max="99" :focus="focusLocation" />
            </span>
          </div>
        </div>
      </template>
      <!-- ================= 物品详情 ================= -->
      <template v-else-if="item">
        <div class="dsec">
          <h3>基本信息</h3>
          <div class="drow"><span class="k">分类</span><span class="v">{{ item.category }}</span></div>
          <div class="drow"><span class="k">部件数</span><span class="v">{{ item.partCount }}</span></div>
          <div class="drow">
            <span class="k">凑齐状态</span><span class="v">{{ itemStatusText }}</span>
          </div>
          <div class="drow">
            <span class="k">需要的在库遗物</span>
            <span class="v">
              <RelicChipList
                :names="needed"
                :label="relicLabel"
                :on-open="openRelic"
                empty-text="暂无可获取部件"
              />
            </span>
          </div>
        </div>

        <div class="dsec">
          <h3>
            部件出处（{{ item.parts.length }} 件）
            <span class="muted transtat">{{ ownedText }}</span>
          </h3>
          <div v-for="(p, idx) in item.parts" :key="`${p.part}-${idx}`" class="drow">
            <span class="k" :data-copy="p.partCN" :data-copy-en="p.part" title="单击复制中文 · Ctrl+单击复制英文">{{ p.partCN }}</span>
            <span class="v">
              <span class="owncell">
                <OwnStep
                  :count="ownCount(item.item, p.part)"
                  :filled="partFilled(item.item, p.part)"
                  :label="`${dItem(item.item, item.itemCN)} ${p.partCN}`"
                  @minus="bumpOwnCount(item.item, p.part, -1)"
                  @plus="bumpOwnCount(item.item, p.part, 1)"
                />
              </span>
              <RelicChipList
                :names="p.sources"
                :is-vaulted="(s) => !p.availableFrom.includes(s)"
                :label="relicLabel"
                :on-open="openRelic"
              />
            </span>
          </div>
        </div>
      </template>

      <!-- ================= 中英对照（两个分支共用） ================= -->
      <div v-if="transRows.length" class="dsec">
        <h3>
          中英对照
          <span class="muted transtat">{{ transStats.done }}/{{ transStats.total }} 条有中文名</span>
        </h3>
        <table class="trtable">
          <thead>
            <tr>
              <th>类型</th>
              <th>中文</th>
              <th>英文原名</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in transRows" :key="`${row.kind}-${row.en}`">
              <td class="trkind">{{ row.kind }}</td>
              <td
                v-if="!row.missing"
                class="trcn"
                :data-copy="row.cn"
                :data-copy-en="row.en"
                title="单击复制中文 · Ctrl+单击复制英文"
              >
                {{ row.cn }}
              </td>
              <td v-else class="trnone" title="灰机词库与该物品的对照表里都没有中文名，按规则留空而不是自己编">未译</td>
              <td class="tren" :data-copy="row.en" title="单击复制英文原名">{{ row.en }}</td>
            </tr>
          </tbody>
        </table>
        <p class="trnote">
          物品、部件、地图、任务类型的中文名只取灰机 UserDict / DictCY 里确实存在的条目，查不到就标「未译」，不推导、不拼接、不用国服译名。档位（古纪 / 前纪 / 中纪 / 后纪 / 安魂）是界面固定词表，直接给出。
        </p>
      </div>
    </div>
  </aside>
</template>
