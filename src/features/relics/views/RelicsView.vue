<script setup lang="ts">
/** 遗物表视图 */
import DataTable from '@/components/DataTable.ts';
import type { Relic } from '@shared/types.ts';
import { relicColumns } from '../columns.ts';
import { filteredRelics, openRelic, setSort, sort } from '../store.ts';
</script>

<template>
  <DataTable
    :columns="relicColumns"
    :rows="filteredRelics"
    :sort-key="sort.key"
    :sort-dir="sort.dir"
    :row-key="(r: Relic) => r.name"
    :row-class="(r: Relic) => (r.vaulted ? 'vaulted' : '')"
    @sort="setSort"
    @row-click="(r: Relic) => openRelic(r.name)"
  />
</template>
