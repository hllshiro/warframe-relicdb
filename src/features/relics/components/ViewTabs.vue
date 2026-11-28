<script setup lang="ts">
/** 遗物数据库内的视图标签页（URL 驱动） */
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { ViewKey } from '@shared/constants.ts';
import { items, partRows, relics, stats, versionGroups, versions } from '../store.ts';

const route = useRoute();
const router = useRouter();

const current = computed<ViewKey>(() => {
  const v = route.params.view;
  return v === 'parts' || v === 'items' || v === 'versions' ? v : 'relics';
});

/** 有发布版本记录的物品数量（未加载版本索引时为 0） */
const versionedItems = computed(() => Object.keys(versions.value?.items ?? {}).length);

const tabs = computed(() => [
  { key: 'relics' as ViewKey, name: '遗物表', count: stats.value?.totalRelics ?? relics.value.length },
  { key: 'parts' as ViewKey, name: '部件/物品表', count: partRows.value.length },
  { key: 'items' as ViewKey, name: '物品总览', count: items.value.length },
  { key: 'versions' as ViewKey, name: '按版本', count: versionedItems.value || versionGroups.value.length },
]);

function go(key: ViewKey): void {
  void router.push(key === 'relics' ? '/relics' : `/relics/${key}`);
}
</script>

<template>
  <div class="tabs">
    <div
      v-for="tab in tabs"
      :key="tab.key"
      class="tab"
      :class="{ active: current === tab.key }"
      @click="go(tab.key)"
    >
      {{ tab.name }}<span class="cnt">{{ tab.count }}</span>
    </div>
  </div>
</template>
