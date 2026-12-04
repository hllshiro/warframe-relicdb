<script setup lang="ts">
/**
 * 设置页：数据状态、更新数据、中文名快照、已拥有、关于。
 *
 * 所有数据操作都走 window.mygo.call（src/core/bridge.ts），没有 HTTP 兜底：
 * 同步与导入由 Go 后端完成，这里只发命令、显示进度与结果。同步失败时后端不会
 * 写盘，所以页面上看到的旧数据仍然是完整可用的。
 */
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import type { AppInfo, DatasetStatusResponse, SyncProgress, SyncResult } from '@shared/types.ts';
import { call, on } from '@/core/bridge.ts';
import { openChangelog } from '@/core/changelog.ts';
import {
  clearOwns,
  dismissRecovered,
  exportOwns,
  importOwns,
  initOwns,
  ownEngine,
  ownsError,
  ownsExportPath,
  ownsPath,
  ownsReady,
  recoveredHint,
} from '@/core/owns.ts';
import {
  loadDataset,
  loadVersions,
  ownedEntryCount,
  ownedItemCount,
  refreshStatus,
} from '../relics/store.ts';

/** 「关于」区的「重新查看更新日志」：和启动时自动弹的是同一个弹窗。 */
function showChangelog(): void {
  void openChangelog();
}

const info = ref<AppInfo | null>(null);
const dataStatus = ref<DatasetStatusResponse | null>(null);
const loading = ref(true);
const loadError = ref<string | null>(null);

/** 当前正在同步的目标；null 表示空闲。 */
const syncing = ref<'relics' | 'versions' | null>(null);
const progress = ref<SyncProgress | null>(null);
const syncMessage = ref('');
const syncError = ref('');

const namesBusy = ref(false);
const namesMessage = ref('');
const namesError = ref('');

const ownsBusy = ref(false);
const ownsMessage = ref('');
const replaceMode = ref(false);

const sourceText = computed(() =>
  dataStatus.value?.source === 'user' ? '用户目录（已同步）' : '应用内嵌数据',
);
const dataPathText = computed(() => dataStatus.value?.path || '内嵌数据（尚未写入用户目录）');
const namesSourceText = computed(() => {
  switch (info.value?.namesSource) {
    case 'user':
      return '用户导入的快照';
    case 'embedded':
      return '应用内嵌基线';
    default:
      return '缺失（同步会被拒绝）';
  }
});
const engineText = computed(() => {
  if (!ownsReady.value) return '读取中…';
  return ownEngine.value === 'file' ? '本地文件（Go 后端）' : '不可用（原因见上）';
});

const pct = computed(() => {
  const p = progress.value;
  if (!p || p.total <= 0) return 0;
  return Math.min(100, Math.round((p.done / p.total) * 100));
});
const progressLine = computed(() => {
  const p = progress.value;
  const label = syncing.value === 'versions' ? '正在同步版本索引' : '正在同步遗物掉落';
  if (!p) return `${label}：准备中…`;
  const count = p.total > 0 ? ` ${p.done}/${p.total}` : '';
  return `${label}：${p.stage}${count}`;
});
const barStyle = computed(() => {
  const p = progress.value;
  return p && p.total > 0 ? { width: `${pct.value}%` } : undefined;
});

let offProgress: (() => void) | null = null;

onMounted(() => {
  offProgress = on<SyncProgress>('sync:progress', (p) => {
    if (syncing.value === p.target) progress.value = p;
  });
  void initOwns();
  void loadAll();
});

onBeforeUnmount(() => {
  offProgress?.();
  offProgress = null;
});

/** 读设置页需要的三份只读信息：关于、数据状态、已拥有由 owns.ts 自己维护。 */
async function loadAll(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    const [appInfo, st] = await Promise.all([
      call<AppInfo>('API.Info'),
      call<DatasetStatusResponse>('API.Status'),
    ]);
    info.value = appInfo;
    dataStatus.value = st;
  } catch (err) {
    loadError.value = (err as Error).message;
  } finally {
    loading.value = false;
  }
}

/** 同步一份数据；成功后让遗物视图重新读数据集与状态。 */
async function syncData(target: 'relics' | 'versions'): Promise<void> {
  if (syncing.value) return;
  syncing.value = target;
  progress.value = null;
  syncMessage.value = '';
  syncError.value = '';
  try {
    const res = await call<SyncResult>('API.Sync', target);
    const label = target === 'versions' ? '版本索引' : '遗物掉落';
    syncMessage.value = `${label}已更新：${res.entries} 条，${formatBytes(res.bytes)}，耗时 ${res.durationMs} ms`;
    await loadDataset();
    await refreshStatus();
    // loadVersions 默认走缓存（已有值就 return），同步成功后必须强制刷新，
    // 否则「按版本」视图会一直拿旧索引，看起来像同步没生效。
    if (target === 'versions') await loadVersions(true);
    await loadAll();
  } catch (err) {
    syncError.value = (err as Error).message;
  } finally {
    syncing.value = null;
    progress.value = null;
  }
}

/** 导入中文名快照：Go 弹原生对话框并校验，太少的快照会被拒绝。 */
async function importNames(): Promise<void> {
  namesBusy.value = true;
  namesMessage.value = '';
  namesError.value = '';
  try {
    const res = await call<SyncResult>('API.ImportNames');
    if (res.entries === 0 && res.bytes === 0) {
      namesMessage.value = '已取消导入，没有写文件。';
      return;
    }
    namesMessage.value = `已导入中文名快照：${res.entries} 条物品名。中文名会烘进遗物数据，下次同步遗物掉落时生效。`;
    await loadAll();
  } catch (err) {
    namesError.value = (err as Error).message;
  } finally {
    namesBusy.value = false;
  }
}

async function exportOwnsBackup(): Promise<void> {
  ownsBusy.value = true;
  ownsMessage.value = '';
  try {
    await exportOwns();
    if (ownsExportPath.value) {
      ownsMessage.value = `已导出到 ${ownsExportPath.value}`;
    } else if (!ownsError.value) {
      ownsMessage.value = '已取消导出，没有写文件。';
    }
  } finally {
    ownsBusy.value = false;
  }
}

async function importOwnsBackup(): Promise<void> {
  ownsBusy.value = true;
  ownsMessage.value = '';
  try {
    const res = await importOwns(replaceMode.value ? 'replace' : 'merge');
    if (!res.ok) {
      ownsMessage.value = `导入失败：${res.error ?? '未知原因'}`;
      return;
    }
    if (res.canceled) {
      ownsMessage.value = '已取消导入，没有记录被写入。';
      return;
    }
    if (res.added + res.overwritten + res.skipped === 0) {
      // 空备份在 Go 侧就被拒绝了（走上面的错误分支），正常不会出现 0/0/0；
      // 万一真的出现，如实说明「没写入」，不要谎报成取消。
      ownsMessage.value = '没有写入任何记录。';
      return;
    }
    ownsMessage.value = `导入完成：新增 ${res.added} 条，覆盖 ${res.overwritten} 条，跳过 ${res.skipped} 条。`;
  } finally {
    ownsBusy.value = false;
  }
}

async function clearOwnsData(): Promise<void> {
  if (!window.confirm(`确定清空全部 ${ownedEntryCount()} 条拥有记录？此操作不可撤销。`)) return;
  ownsBusy.value = true;
  ownsMessage.value = '';
  try {
    await clearOwns();
    if (!ownsError.value) ownsMessage.value = '已清空。';
  } finally {
    ownsBusy.value = false;
  }
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(2)} MB`;
}
</script>

<template>
  <div class="feature settings">
    <header class="set-head">
      <h1>设置</h1>
      <p class="set-sub">数据同步、中文名快照与已拥有记录都保存在这台机器上，不上传任何服务器。</p>
    </header>

    <main class="set-body">
      <p v-if="loading" class="empty-block">加载中…</p>
      <p v-else-if="loadError" class="empty-block">设置信息加载失败：{{ loadError }}</p>

      <template v-else>
        <section class="set-card">
          <h2>数据状态</h2>
          <div class="drow">
            <span class="k">当前数据来源</span>
            <span class="v">{{ sourceText }}</span>
          </div>
          <div class="drow">
            <span class="k">数据文件</span>
            <span class="v">{{ dataPathText }}</span>
          </div>
          <div class="drow">
            <span class="k">遗物 / 物品</span>
            <span class="v">{{ info?.relicCount ?? 0 }} 件遗物 · {{ info?.itemCount ?? 0 }} 件物品</span>
          </div>
          <div class="drow">
            <span class="k">生成时间</span>
            <span class="v">{{ info?.generatedAt || '未知' }}</span>
          </div>
          <p v-if="!dataStatus?.path" class="set-note">
            现在用的是应用内嵌数据；更新数据后会写入用户目录并优先生效。
          </p>
        </section>

        <section class="set-card">
          <h2>更新数据</h2>
          <p class="set-note">
            从 Warframe 中文 wiki 重新抓取模块并生成数据，写入用户目录后立即生效。
            同步失败不会改动已有数据：写盘前会先校验条目数。
          </p>
          <div class="set-actions">
            <button class="primary" :disabled="syncing !== null" @click="syncData('relics')">
              同步遗物掉落
            </button>
            <button :disabled="syncing !== null" @click="syncData('versions')">同步版本索引</button>
          </div>
          <div v-if="syncing" class="set-progress">
            <div class="set-progress-bar">
              <div
                class="set-progress-fill"
                :class="{ indet: !progress || progress.total <= 0 }"
                :style="barStyle"
              ></div>
            </div>
            <span class="set-progress-text">{{ progressLine }}</span>
          </div>
          <p v-if="syncError" class="set-msg err">⚠ {{ syncError }}</p>
          <p v-if="syncMessage" class="set-msg ok">{{ syncMessage }}</p>
        </section>

        <section class="set-card">
          <h2>中文名快照</h2>
          <div class="drow">
            <span class="k">当前基线</span>
            <span class="v">{{ namesSourceText }}</span>
          </div>
          <p class="set-note">
            灰机 wiki 会拦截自动抓取，只能手动导入 UserDict 快照。导入一份 names.json 快照后，后续同步会优先使用它；条目太少或没有中文名的快照会被拒绝，避免把中文名冲成空白。中文名是烘进遗物数据的，所以导入后要再点一次「同步遗物掉落」才在界面上生效。
          </p>
          <div class="set-actions">
            <button :disabled="namesBusy" @click="importNames">导入中文名快照…</button>
          </div>
          <p v-if="namesError" class="set-msg err">⚠ {{ namesError }}</p>
          <p v-if="namesMessage" class="set-msg ok">{{ namesMessage }}</p>
        </section>

        <section class="set-card">
          <h2>已拥有</h2>
          <p v-if="recoveredHint" class="set-msg warn">
            ⚠ {{ recoveredHint }}
            <button class="msg-dismiss" @click="dismissRecovered">知道了</button>
          </p>
          <p v-if="ownsError" class="set-msg err">⚠ {{ ownsError }}</p>
          <div class="drow">
            <span class="k">存储引擎</span>
            <span class="v">{{ engineText }}</span>
          </div>
          <div v-if="ownEngine === 'file' && ownsPath" class="drow">
            <span class="k">数据文件</span>
            <span class="v" :data-copy="ownsPath">{{ ownsPath }}</span>
          </div>
          <div class="drow">
            <span class="k">已记录</span>
            <span class="v">{{ ownedEntryCount() }} 个部件 · {{ ownedItemCount() }} 件物品</span>
          </div>
          <div class="set-actions">
            <button :disabled="ownsBusy || ownEngine !== 'file'" @click="exportOwnsBackup">
              导出备份（JSON）
            </button>
            <button :disabled="ownsBusy || ownEngine !== 'file'" @click="importOwnsBackup">
              导入备份
            </button>
            <label class="owncheck">
              <input v-model="replaceMode" type="checkbox" :disabled="ownEngine !== 'file'" />
              导入时清空旧记录
            </label>
            <button
              class="danger"
              :disabled="ownsBusy || ownEngine !== 'file'"
              @click="clearOwnsData"
            >
              清空
            </button>
          </div>
          <p v-if="ownsMessage" class="set-msg ok">{{ ownsMessage }}</p>
          <p class="set-note">
            拥有记录只存在这台机器的用户目录里。换机器时用「导出备份」带走、再用「导入备份」恢复。
          </p>
        </section>

        <section class="set-card">
          <h2>关于</h2>
          <div class="drow">
            <span class="k">版本</span>
            <span class="v">{{ info?.version || '未知' }}</span>
          </div>
          <div class="drow">
            <span class="k">Go</span>
            <span class="v">{{ info?.goVersion || '未知' }}</span>
          </div>
          <div class="drow">
            <span class="k">WebView2</span>
            <span class="v">随系统（无法查询）</span>
          </div>
          <div class="drow">
            <span class="k">用户数据目录</span>
            <span class="v">{{ info?.dataPath || '不可用' }}</span>
          </div>
          <p class="set-note">
            每个版本第一次打开时会自动弹出更新日志。<button class="set-link" @click="showChangelog">
              重新查看更新日志
            </button>
          </p>
        </section>

        <p class="set-note set-foot">数据来自 Warframe 中文 wiki，仅用于本地查询。</p>
      </template>
    </main>
  </div>
</template>
