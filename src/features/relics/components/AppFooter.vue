<script setup lang="ts">
/** 底部状态栏 */
import { computed } from 'vue';
import { fmtDate } from '@/core/format.ts';
import { currentRows, meta, stats, versionGroups, view } from '../store.ts';

const viewName = computed(() =>
  view.value === 'parts'
    ? '部件/物品表'
    : view.value === 'items'
      ? '物品总览'
      : view.value === 'versions'
        ? '按版本'
        : '遗物表',
);

/** 按版本视图显示版本统计，其余视图显示当前筛选条数 */
const isVersions = computed(() => view.value === 'versions');
const versionItems = computed(() =>
  versionGroups.value.reduce((n, g) => n + g.items.length, 0),
);
</script>

<template>
  <footer>
    <template v-if="isVersions">
      <span>
        {{ viewName }}：<b>{{ versionGroups.length }}</b> 个版本 /
        <b>{{ versionItems }}</b> 件物品
      </span>
    </template>
    <span v-else>{{ viewName }}：当前显示 <b>{{ currentRows.length }}</b> 条</span>
    <span v-if="stats">
      遗物 <b>{{ stats.availableRelics }}</b> 个在库 / {{ stats.totalRelics }} 总数 ·
      Prime 物品 <b>{{ stats.obtainableItems }}</b> / {{ stats.totalItems }} 可全套凑齐
    </span>
    <span>数据源 wiki.warframe.com Module:Void/data</span>
    <span>中文名 灰机 UserDict / DictCY</span>
    <span v-if="meta">生成于 {{ fmtDate(meta.generatedAt) }}</span>
  </footer>
</template>
