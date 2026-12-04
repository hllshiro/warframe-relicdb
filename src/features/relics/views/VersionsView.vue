<script setup lang="ts">
/**
 * 按版本视图：每个发布版本一个 tab，tab 内是被该版本放出来的 Prime 物品，
 * 每件物品列出它的零件，每个零件标注出处遗物（在库/已入库）。
 */
import { computed, onMounted, ref, watch } from 'vue';
import { RARITY_CN, TIER_CN } from '@shared/constants.ts';
import { dItem, dRelic, partCopyCN, partCopyEN } from '@/core/format.ts';
import { ownCount, ownedEntryCount, partFilled } from '@/core/owns.ts';
import { rarityClass } from '@/components/cells.ts';
import OwnStep from '@/components/OwnStep.ts';
import { categoryLabel, groupProgress, itemProgress, type VersionItemView } from '../versions.ts';
import {
  bumpOwnCount,
  loadVersions,
  openItem,
  openRelic,
  versionGroups,
  versionsError,
} from '../store.ts';
import OwnPanel from '../components/OwnPanel.vue';

const activeVersion = ref<string>('');

/** 「已拥有」面板（版本视图原本没有工具栏，这里是唯一的入口） */
const ownOpen = ref(false);

const groups = computed(() => versionGroups.value);

const current = computed(
  () => groups.value.find((g) => g.version === activeVersion.value) ?? groups.value[0] ?? null,
);

watch(
  groups,
  (list) => {
    if (!list.length) return;
    if (!list.some((g) => g.version === activeVersion.value)) {
      activeVersion.value = list[0]!.version;
    }
  },
  { immediate: true },
);

function statusText(status: 'available' | 'partial' | 'vaulted'): string {
  return status === 'available' ? '在库可凑齐' : status === 'partial' ? '部分部件在库' : '全部入库';
}

function statusCls(status: 'available' | 'partial' | 'vaulted'): string {
  return status === 'available' ? 'ok' : status === 'partial' ? 'partial' : 'no';
}

function relicTitle(vaulted: boolean, tier: string): string {
  return `${vaulted ? '已入库' : '当前在库'} · ${TIER_CN[tier] ?? tier} 遗物\n\n单击复制 · Alt+单击查看详情`;
}

/** 该物品某部件是否已拥有（判定逻辑集中在 core/owns.ts 的 partFilled） */
const itemFilled = (item: string, part: string): boolean => partFilled(item, part);

/** 物品是否已凑齐（没用拥有记录时恒为 false） */
function isOwned(it: VersionItemView): boolean {
  return itemProgress(it, itemFilled).complete;
}

/** 已凑齐的部件数 / 总部件数，用于卡片上的进度 */
function progressOf(it: VersionItemView): { done: number; total: number } {
  return itemProgress(it, itemFilled);
}

/** 当前版本里已凑齐 / 总件数，显示在版本头 */
function versionProgress(): { owned: number; total: number } {
  const g = current.value;
  return g ? groupProgress(g, itemFilled) : { owned: 0, total: 0 };
}

/** 物品名：单击复制（全局监听器负责），Alt + 单击才打开抽屉 */
function onItemNameClick(e: MouseEvent, item: string): void {
  if (e.altKey) openItem(item);
}

/** 遗物 chip：单击复制，Alt + 单击才打开抽屉 */
function onRelicChipClick(e: MouseEvent, name: string): void {
  e.stopPropagation();
  if (e.altKey) openRelic(name);
}

onMounted(() => {
  void loadVersions();
});
</script>

<template>
  <div class="verview">
    <div v-if="versionsError" class="empty-block">
      <b>版本数据不可用</b>
      <div style="margin-top: 6px">{{ versionsError }}</div>
      <div style="margin-top: 10px">
        在项目目录运行 <code>pnpm versions</code> 生成 <code>data/versions.json</code> 后刷新即可。
      </div>
    </div>

    <div v-else-if="!groups.length" class="empty-block">
      <b>正在加载版本数据…</b>
    </div>

    <template v-else>
      <div class="vertabs">
        <button
          v-for="g in groups"
          :key="g.version"
          class="vtab"
          :class="{ active: current?.version === g.version, has: g.availableItems > 0 }"
          @click="activeVersion = g.version"
        >
          <span class="vno">{{ g.version }}</span>
          <span class="vcnt">{{ g.items.length }}</span>
        </button>
      </div>

      <div class="verbody">
        <div class="verhead">
          <b>版本 {{ current?.version }}</b>
          <span class="muted">
            {{ current?.items.length }} 件物品 · 在库可凑齐 {{ current?.availableItems }} ·
            共 {{ current?.partCount }} 个零件
          </span>
          <span v-if="versionProgress().owned" class="verown-prog" :title="`本版本 ${versionProgress().owned}/${versionProgress().total} 件已凑齐`">
            已凑齐 {{ versionProgress().owned }}/{{ versionProgress().total }}
          </span>
          <button class="ownbtn-open" :class="{ on: ownedEntryCount() > 0 }" title="导入 / 导出已拥有记录、清空" @click="ownOpen = true">
            已拥有<span v-if="ownedEntryCount()" class="ownbadge">{{ ownedEntryCount() }}</span>
          </button>
        </div>

        <div class="vgrid">
          <article v-for="it in current?.items" :key="it.item" class="vcard" :class="{ owned: isOwned(it) }">
            <div class="vcard-h">
              <span
                class="vname"
                :data-copy="dItem(it.item, it.itemCN)"
                :data-copy-en="it.item"
                title="单击复制 · Alt+单击查看物品详情"
                @click="onItemNameClick($event, it.item)"
              >
                {{ dItem(it.item, it.itemCN) }}
              </span>
              <span v-if="isOwned(it)" class="badge ok" title="全部部件都已凑齐">✓ 已拥有</span>
              <span
                v-else-if="progressOf(it).done"
                class="badge partial"
                :title="`${progressOf(it).total} 个部件里已凑齐 ${progressOf(it).done} 个`"
              >
                {{ progressOf(it).done }}/{{ progressOf(it).total }}
              </span>
              <span class="badge">{{ categoryLabel(it.category) }}</span>
              <span class="badge" :class="statusCls(it.status)">
                {{ statusText(it.status) }}
              </span>
            </div>

            <table class="vparts">
              <tbody>
                <tr v-for="p in it.parts" :key="p.part">
                  <td class="vp-own">
                    <OwnStep
                      :count="ownCount(it.item, p.part)"
                      :filled="partFilled(it.item, p.part)"
                      :label="partCopyCN(it.item, it.itemCN, p.partCN)"
                      @minus="bumpOwnCount(it.item, p.part, -1)"
                      @plus="bumpOwnCount(it.item, p.part, 1)"
                    />
                  </td>
                  <td
          class="vp-name"
          :data-copy="partCopyCN(it.item, it.itemCN, p.partCN)"
          :data-copy-en="partCopyEN(it.item, p.part, p.full)"
          title="单击复制"
        >
                    {{ p.partCN }}
                  </td>
                  <td class="vp-rar">
                    <span class="drop" :class="rarityClass(p.rarity)">
                      {{ RARITY_CN[p.rarity] ?? p.rarity }}
                    </span>
                  </td>
                  <td class="vp-src">
                    <button
                      v-for="r in p.relics"
                      :key="r.name"
                      class="chip relicchip"
                      :class="{ vault: r.vaulted }"
                      :title="relicTitle(r.vaulted, r.tier)"
                      :data-copy="r.nameCN || dRelic(r.name)"
                      @click="onRelicChipClick($event, r.name)"
                    >
                      {{ r.nameCN || dRelic(r.name) }}
                    </button>
                    <span v-if="!p.relics.length" class="muted">无出处数据</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </article>
        </div>

        <div class="vernote">
          版本号来自 WARFRAME Wiki 各数据模块的 <code>Introduced</code> 字段；遗物名可 Alt+单击查看详情。
          部件前的 <code>− 1 +</code> 用来记拥有数量，全部部件都记上后这一格会变绿。
        </div>
      </div>

      <OwnPanel :open="ownOpen" @close="ownOpen = false" @changed="ownOpen = false" />
    </template>
  </div>
</template>
