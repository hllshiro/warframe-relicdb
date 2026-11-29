<script setup lang="ts">
/**
 * 「已拥有」管理面板：显示当前存储引擎与条目数，提供导出 / 导入 / 清空。
 *
 * 存储引擎说明：优先 IndexedDB；不可用时退回 localStorage；都不可用就只在内存里
 * （刷新即丢）。面板里如实显示当前用的是哪一个，不假装成功。
 */
import { computed, ref } from 'vue';
import { downloadJSON } from '@/core/csv.ts';
import { clearOwns, exportOwns, importOwns, ownEngine } from '@/core/owns.ts';
import { ownedEntryCount, ownedItemCount } from '../store.ts';

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ (e: 'close'): void; (e: 'changed'): void }>();

const fileInput = ref<HTMLInputElement | null>(null);
const busy = ref(false);
const message = ref('');
const replaceMode = ref(false);

const engineText = computed(() => {
  if (ownEngine.value === 'indexedDB') return 'IndexedDB（浏览器数据库）';
  if (ownEngine.value === 'localStorage') return '本地存储（IndexedDB 不可用，已自动降级）';
  return '仅内存（刷新后丢失）';
});

const engineOk = computed(() => ownEngine.value === 'indexedDB');

function doExport(): void {
  const data = exportOwns();
  const day = new Date().toISOString().slice(0, 10);
  downloadJSON(`warframe-owns-${day}.json`, data);
  message.value = `已导出 ${data.entries.length} 条记录。`;
}

function pickFile(): void {
  fileInput.value?.click();
}

async function onFile(ev: Event): Promise<void> {
  const input = ev.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  busy.value = true;
  try {
    const text = await file.text();
    const res = await importOwns(text, replaceMode.value ? 'replace' : 'merge');
    if (!res.ok) {
      message.value = `导入失败：${res.error ?? '未知原因'}`;
      return;
    }
    message.value = `导入完成：新增 ${res.added} 条，覆盖 ${res.overwritten} 条，跳过 ${res.skipped} 条。`;
    emit('changed');
  } finally {
    busy.value = false;
  }
}

async function doClear(): Promise<void> {
  if (!window.confirm(`确定清空全部 ${ownedEntryCount()} 条拥有记录？此操作不可撤销。`)) return;
  busy.value = true;
  try {
    await clearOwns();
    message.value = '已清空。';
    emit('changed');
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div v-if="props.open" class="ownmask" @click.self="emit('close')">
    <div class="ownpanel">
      <div class="ownpanel-h">
        <b>已拥有</b>
        <button title="关闭" @click="emit('close')">✕</button>
      </div>

      <div class="ownpanel-b">
        <div class="drow">
          <span class="k">存储引擎</span>
          <span class="v" :class="{ warn: !engineOk }">{{ engineText }}</span>
        </div>
        <div class="drow">
          <span class="k">已记录</span>
          <span class="v">{{ ownedEntryCount() }} 个部件 · {{ ownedItemCount() }} 件物品</span>
        </div>
        <div class="drow">
          <span class="k">判定规则</span>
          <span class="v">部件数量达到需求即「已拥有」；差一个的仍显示，方便继续刷</span>
        </div>

        <div class="ownpanel-actions">
          <button :disabled="busy" @click="doExport">导出备份（JSON）</button>
          <button :disabled="busy" @click="pickFile">导入备份</button>
          <label class="owncheck">
            <input v-model="replaceMode" type="checkbox" />
            导入时清空旧记录
          </label>
          <button class="danger" :disabled="busy" @click="doClear">清空</button>
        </div>

        <p v-if="message" class="ownmsg">{{ message }}</p>
        <p class="ownnote">
          拥有记录只存在这台机器上：数据文件由同步脚本生成，写进去会被覆盖，所以不进
          <code>data/relics.json</code>。换机器时用「导出备份」带走、再用「导入备份」恢复。
        </p>
      </div>

      <input
        ref="fileInput"
        type="file"
        accept="application/json,.json"
        style="display: none"
        @change="onFile"
      />
    </div>
  </div>
</template>
