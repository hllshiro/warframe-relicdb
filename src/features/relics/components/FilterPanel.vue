<script setup lang="ts">
/** 整个筛选面板：按行渲染 FilterRow，行首与 `+N 个` 共用同一套展开逻辑 */
import FilterRow from './FilterRow.vue';
import {
  clearRow,
  expanded,
  filterRows,
  toggleExpanded,
  toggleFilter,
} from '../store.ts';

function onPick(label: string, value: string, row: (typeof filterRows.value)[number]): void {
  void label;
  toggleFilter(row, value);
}

function onToggle(label: string, on?: boolean): void {
  toggleExpanded(label, on);
}
</script>

<template>
  <div class="filters">
    <FilterRow
      v-for="row in filterRows"
      :key="row.label"
      :row="row"
      :expanded="expanded.has(row.label)"
      @pick="(v) => onPick(row.label, v, row)"
      @toggle="(on) => onToggle(row.label, on)"
      @clear="clearRow(row.label)"
    />
  </div>
</template>
