<script setup lang="ts">
/** 工具条：搜索、批量展开/折叠、重置、重新同步、已拥有、导出 CSV */
import { computed, ref } from 'vue';
import { downloadCSV } from '@/core/csv.ts';
import { fmtDay } from '@/core/format.ts';
import { ownsError } from '@/core/owns.ts';
import OwnPanel from './OwnPanel.vue';
import { currentRows, filters, filteredItems, filteredParts, filteredRelics, ownedEntryCount, resetFilters, runSync, setAllExpanded, syncing, view } from '../store.ts';
import { itemCSVRow, partCSVRow, relicCSVRow } from '../columns.ts';

const RELIC_HEADER = [
  '遗物', '中文遗物', '档位', '中文档位', '状态', '入库版本', '引入版本', 'Baro限定', '出处数量', '出处',
  '稀有(R)', '罕见(U)', '常见(C)', '掉落总数',
];
const PART_HEADER = [
  '物品', '物品英文', '分类', '部件', '部件英文', '稀有度', '稀有度中文', '拥有数量', '在库出处', '全部出处',
  '在库出处的地图 / 任务', '可获取',
];
const ITEM_HEADER = ['物品', '物品英文', '分类', '部件数', '拥有进度', '凑齐状态', '可获取件数', '需要在库遗物'];

const count = computed(() => currentRows.value.length);

const ownOpen = ref(false);

function exportCSV(): void {
  const day = fmtDay(new Date().toISOString());
  if (view.value === 'parts') {
    downloadCSV(`warframe-parts-${day}.csv`, PART_HEADER, filteredParts.value.map(partCSVRow));
  } else if (view.value === 'items') {
    downloadCSV(`warframe-items-${day}.csv`, ITEM_HEADER, filteredItems.value.map(itemCSVRow));
  } else {
    downloadCSV(`warframe-relics-${day}.csv`, RELIC_HEADER, filteredRelics.value.map(relicCSVRow));
  }
}

async function onSync(): Promise<void> {
  const ok = await runSync();
  if (!ok) window.alert('同步失败，详情见控制台或服务端日志。');
}
</script>

<template>
  <div class="toolbar">
    <input
      v-model="filters.q"
      id="search"
      type="search"
      placeholder="搜索遗物 / 物品 / 部件 / 地图 / 任务…  ( / )"
      autocomplete="off"
    />
    <span class="sep"></span>
    <button @click="setAllExpanded(true)">展开筛选</button>
    <button @click="setAllExpanded(false)">折叠筛选</button>
    <button @click="resetFilters">重置筛选</button>
    <span class="sep"></span>
    <button v-if="view === 'relics'" :disabled="syncing" @click="onSync">
      {{ syncing ? '同步中…' : '重新同步数据' }}
    </button>
    <button
      class="ownbtn-open"
      :class="{ on: filters.owns !== 'all', err: !!ownsError }"
      :style="ownsError ? { borderColor: 'rgba(227,93,106,.4)', color: 'var(--danger)' } : undefined"
      :title="ownsError ? `已拥有数据不可用：${ownsError}` : '管理已拥有的部件记录'"
      @click="ownOpen = true"
    >
      已拥有<span v-if="ownedEntryCount()" class="ownbadge">{{ ownedEntryCount() }}</span
      ><span v-if="ownsError" class="ownbadge" style="color: var(--danger); margin-left: 4px">!</span>
    </button>
    <button @click="exportCSV">导出 CSV</button>
    <span class="count-badge">{{ count }} 条</span>

    <OwnPanel :open="ownOpen" @close="ownOpen = false" @changed="ownOpen = false" />
  </div>
</template>

