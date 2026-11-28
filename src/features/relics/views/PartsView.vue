<script setup lang="ts">
/** 部件 / 物品表视图 */
import DataTable from '@/components/DataTable.ts';
import { partColumns } from '../columns.ts';
import { filteredParts, openItem, setSort, sort, type PartRow } from '../store.ts';
</script>

<template>
  <DataTable
    :columns="partColumns"
    :rows="filteredParts"
    :sort-key="sort.key"
    :sort-dir="sort.dir"
    :row-key="(p: PartRow) => `${p.item}|${p.part}`"
    :row-class="(p: PartRow) => (p.availableFrom.length ? '' : 'vaulted')"
    @sort="setSort"
    @row-click="(p: PartRow) => openItem(p.item)"
  />
</template>
