<script setup lang="ts">
/** 状态 / 纪元 / Baro 快捷开关 */
import { filters } from '../store.ts';
import type { EraFilter, StatusFilter } from '@shared/constants.ts';

const statuses: Array<[StatusFilter, string]> = [
  ['available', '仅显示在库'],
  ['all', '全部'],
  ['vaulted', '仅显示入库'],
];

const eras: Array<[EraFilter, string]> = [
  ['all', '全部纪元'],
  ['cur', '新版 (U43+)'],
  ['old', '旧版 (U30-)'],
];
</script>

<template>
  <div class="chipbar">
    <span
      v-for="[key, label] in statuses"
      :key="key"
      class="chip"
      :class="{ active: filters.status === key, vault: key === 'vaulted' }"
      @click="filters.status = key"
    >
      {{ label }}
    </span>
    <span class="sep"></span>
    <span
      v-for="[key, label] in eras"
      :key="key"
      class="chip"
      :class="{ active: filters.era === key }"
      @click="filters.era = key"
    >
      {{ label }}
    </span>
    <span class="sep"></span>
    <span
      class="chip"
      :class="{ active: filters.onlyBaro }"
      @click="filters.onlyBaro = !filters.onlyBaro"
    >
      仅 Baro 限定遗物
    </span>
  </div>
</template>
