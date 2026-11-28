<script setup lang="ts">
/** 物品总览视图 */
import DataTable from '@/components/DataTable.ts';
import type { PrimeItem } from '@shared/types.ts';
import { itemColumns } from '../columns.ts';
import { filteredItems, openItem, setSort, sort } from '../store.ts';
</script>

<template>
  <DataTable
    :columns="itemColumns"
    :rows="filteredItems"
    :sort-key="sort.key"
    :sort-dir="sort.dir"
    :row-key="(it: PrimeItem) => it.item"
    :row-class="(it: PrimeItem) => (it.status === 'vaulted' ? 'vaulted' : '')"
    @sort="setSort"
    @row-click="(it: PrimeItem) => openItem(it.item)"
  />
</template>
