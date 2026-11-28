<script setup lang="ts">
/** 筛选面板的一行：行首类别名 + 标签列表 + 行尾 `+N 个` */
import { computed } from 'vue';
import { COLLAPSED_LIMIT } from '@shared/constants.ts';
import type { FilterRowDef } from '../store.ts';

const props = defineProps<{
  row: FilterRowDef;
  expanded: boolean;
}>();

const emit = defineEmits<{
  (e: 'pick', value: string): void;
  (e: 'toggle', on?: boolean): void;
  (e: 'clear'): void;
}>();

const limit = COLLAPSED_LIMIT;

const expandable = computed(() => props.row.options.length > limit);

/** 当前是否展开全部选项 */
const open = computed(() => (expandable.value ? props.expanded : false));

const shown = computed(() =>
  open.value ? props.row.options : props.row.options.slice(0, limit),
);

const restCount = computed(() =>
  props.row.options.length > limit && !open.value ? props.row.options.length - limit : 0,
);

const selectedCount = computed(() =>
  props.row.mode === 'single'
    ? props.row.single === 'all'
      ? 0
      : 1
    : props.row.selected.size,
);

const headTitle = computed(() => {
  if (!expandable.value) {
    return `${props.row.label}：共 ${props.row.options.length} 项，已全部显示`;
  }
  return open.value ? `收起：只显示前 ${limit} 个` : `展开全部 ${props.row.options.length} 个选项`;
});


function isOn(value: string): boolean {
  return props.row.mode === 'single' ? props.row.single === value : props.row.selected.has(value);
}

function pick(value: string): void {
  emit('pick', value);
}
</script>

<template>
  <div class="frow" :class="{ open }">
    <div
      class="fhead"
      :class="{ static: !expandable }"
      :role="expandable ? 'button' : undefined"
      :tabindex="expandable ? 0 : -1"
      :title="headTitle"
      @click="expandable && emit('toggle')"
      @keydown.enter.prevent="expandable && emit('toggle')"
      @keydown.space.prevent="expandable && emit('toggle')"
    >
      <span class="caret">▶</span>
      <span class="fname">{{ row.label }}</span>
      <span class="fcount">{{ selectedCount || '' }}</span>
    </div>

    <div class="fbody">
      <span
        v-for="opt in shown"
        :key="opt.value"
        class="ftag"
        :class="[opt.cls, { on: isOn(opt.value) }]"
        :title="opt.sub ? `${opt.label} · ${opt.sub}` : opt.label"
        @click="pick(opt.value)"
      >
        {{ opt.label }}<span v-if="opt.sub" class="n">{{ opt.sub }}</span>
      </span>

      <span v-if="restCount > 0" class="ftag more" @click="emit('toggle', true)">
        +{{ restCount }} 个
      </span>
      <span v-else-if="open && expandable" class="ftag more" @click="emit('toggle', false)">
        只看 {{ limit }} 个
      </span>

      <span v-if="selectedCount > 0" class="fmore" @click="emit('clear')">清空 {{ row.label }}</span>
    </div>
  </div>
</template>

