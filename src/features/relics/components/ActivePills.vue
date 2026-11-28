<script setup lang="ts">
/** 当前生效筛选的 pill 列表，可逐个点掉 */
import { activePills } from '../store.ts';
</script>

<template>
  <div v-if="activePills.length" class="activefilters">
    <span v-for="pill in activePills" :key="pill.id" class="pill" @click="pill.clear()">
      <b>{{ pill.label }}</b><span class="x">✕</span>
    </span>
  </div>
</template>
