<script setup lang="ts">
/**
 * 「已拥有」管理面板：显示存储引擎、数据文件位置与条目数，提供导出 / 导入 / 清空。
 *
 * 数据由 Go 后端写进用户目录的 owns.json，前端只是镜像；所以这里不再有
 * `<input type="file">`，导入导出都走 Go 的原生对话框。引擎不可用时面板
 * 明确说明原因并禁用全部写操作，不假装成功。
 */
import { computed, ref } from 'vue';
import {
  clearOwns,
  dismissRecovered,
  exportOwns,
  importOwns,
  ownEngine,
  ownsError,
  ownsExportPath,
  ownsPath,
  ownsReady,
  recoveredHint,
} from '@/core/owns.ts';
import { ownedEntryCount, ownedItemCount } from '../store.ts';

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ (e: 'close'): void; (e: 'changed'): void }>();

const busy = ref(false);
const message = ref('');
const replaceMode = ref(false);

/** 只有 `file` 引擎能写：不可用时按钮全部禁用 */
const engineOk = computed(() => ownEngine.value === 'file');

const engineText = computed(() => {
  if (!ownsReady.value) return '读取中…';
  if (ownEngine.value === 'file') return '本地文件（Go 后端）';
  return '不可用（原因见上）';
});

async function doExport(): Promise<void> {
  busy.value = true;
  try {
    await exportOwns();
    if (ownsExportPath.value) {
      message.value = `已导出到 ${ownsExportPath.value}`;
    } else if (!ownsError.value) {
      message.value = '已取消导出，没有写文件。';
    }
  } finally {
    busy.value = false;
  }
}

async function doImport(): Promise<void> {
  busy.value = true;
  try {
    const res = await importOwns(replaceMode.value ? 'replace' : 'merge');
    if (!res.ok) {
      message.value = `导入失败：${res.error ?? '未知原因'}`;
      return;
    }
    if (res.canceled) {
      message.value = '已取消导入，没有记录被写入。';
      return;
    }
    if (res.added + res.overwritten + res.skipped === 0) {
      // 空备份由 Go 侧拒绝（走上面的错误分支）；0/0/0 只说明没写入，不是取消。
      message.value = '没有写入任何记录。';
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
    if (!ownsError.value) message.value = '已清空。';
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
        <p v-if="recoveredHint" class="ownmsg warn">
          ⚠ {{ recoveredHint }}
          <button class="msg-dismiss" @click="dismissRecovered">知道了</button>
        </p>
        <p v-if="ownsError" class="ownmsg" style="color: var(--danger)">⚠ {{ ownsError }}</p>

        <div class="drow">
          <span class="k">存储引擎</span>
          <span class="v" :class="{ warn: !engineOk }">{{ engineText }}</span>
        </div>
        <div v-if="engineOk && ownsPath" class="drow">
          <span class="k">数据文件</span>
          <span class="v">{{ ownsPath }}</span>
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
          <button :disabled="busy || !engineOk" @click="doExport">导出备份（JSON）</button>
          <button :disabled="busy || !engineOk" @click="doImport">导入备份</button>
          <label class="owncheck">
            <input v-model="replaceMode" type="checkbox" :disabled="!engineOk" />
            导入时清空旧记录
          </label>
          <button class="danger" :disabled="busy || !engineOk" @click="doClear">清空</button>
        </div>

        <p v-if="message" class="ownmsg">{{ message }}</p>
        <p class="ownnote">
          拥有记录只存在这台机器的用户目录里（上面的「数据文件」）。数据文件由同步脚本生成，
          写进去会被覆盖，所以不进 <code>data/relics.json</code>。换机器时用「导出备份」
          带走、再用「导入备份」恢复。
        </p>
      </div>
    </div>
  </div>
</template>
