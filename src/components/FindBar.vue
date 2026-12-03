<script setup lang="ts">
/**
 * 页内查找条（Ctrl+F）。
 *
 * 只管界面：打开/关闭、输入词、显示「当前/总数」、上下跳。
 * 查找与高亮的逻辑都在 src/core/find.ts，那边不改 DOM，
 * 所以这里也不需要操心 Vue 重渲染后高亮丢失。
 */
import { nextTick, ref, watch } from 'vue';
import { closeFind, findIndex, findOpen, findQuery, findTotal, next, rebuild } from '@/core/find.ts';

const input = ref<HTMLInputElement | null>(null);

watch(findOpen, async (open) => {
  if (!open) return;
  await nextTick();
  input.value?.focus();
  input.value?.select();
});

watch(findQuery, () => rebuild());

const counter = (): string => {
  if (!findQuery.value.trim()) return '';
  return findTotal.value === 0 ? '无结果' : `${findIndex.value}/${findTotal.value}`;
};
</script>

<template>
  <!-- data-find-skip：查找条自己的文字不参与查找 -->
  <div v-if="findOpen" class="findbar" data-find-skip>
    <input
      ref="input"
      v-model="findQuery"
      class="findinput"
      type="text"
      spellcheck="false"
      placeholder="在页面中查找"
      aria-label="在页面中查找"
      @keydown.enter.prevent="next($event.shiftKey ? -1 : 1)"
      @keydown.esc.prevent="closeFind()"
    />
    <span class="findcount">{{ counter() }}</span>
    <button class="findbtn" type="button" title="上一个（Shift+Enter）" :disabled="findTotal === 0" @click="next(-1)">
      ↑
    </button>
    <button class="findbtn" type="button" title="下一个（Enter）" :disabled="findTotal === 0" @click="next(1)">↓</button>
    <button class="findbtn close" type="button" title="关闭（Esc）" @click="closeFind()">✕</button>
  </div>
</template>
