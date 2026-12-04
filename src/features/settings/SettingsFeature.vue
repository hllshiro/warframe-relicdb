<script setup lang="ts">
/**
 * 设置页：数据状态、已拥有、关于。
 *
 * 数据不再由应用内同步：v2.4.0 起数据随版本一起发布（发版前在项目里跑
 * `node scripts/sync-data.mjs`，把新快照提交进仓库再打包），应用里只显示
 * 「现在用的是哪份数据」。这样每台机器都不会自己去抓 wiki，数据也永远与
 * 版本对得上。
 *
 * 页面信息都走 window.mygo.call（src/core/bridge.ts），没有 HTTP 兜底。
 */
import { computed, onMounted, ref } from 'vue';
import type { AppInfo, DatasetStatusResponse } from '@shared/types.ts';
import { call } from '@/core/bridge.ts';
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
import { ownedEntryCount, ownedItemCount } from '../relics/store.ts';
import {
  checkUpdate,
  runUpdate,
  updateBusy,
  updateDone,
  updateError,
  updateInfo,
} from '@/core/update.ts';

/** 「关于」区的「重新查看更新日志」：和启动时自动弹的是同一个弹窗。 */
function showChangelog(): void {
  void openChangelog();
}

/** 「检查更新」：只在用户点击时联网，启动时不发任何请求。 */
function onCheckUpdate(): void {
  void checkUpdate();
}

/** 「下载并重启」：Go 侧换掉 exe 后这个进程会退出，界面显示「正在重启」。 */
function onRunUpdate(): void {
  void runUpdate();
}

const info = ref<AppInfo | null>(null);
const dataStatus = ref<DatasetStatusResponse | null>(null);
const loading = ref(true);
const loadError = ref<string | null>(null);

const ownsBusy = ref(false);
const ownsMessage = ref('');
const replaceMode = ref(false);

const sourceText = computed(() =>
  dataStatus.value?.source === 'user' ? '用户目录（旧版同步留下的数据）' : '应用内嵌数据',
);
const dataPathText = computed(() => dataStatus.value?.path || '内嵌数据（不写用户目录）');
const namesSourceText = computed(() =>
  info.value?.namesSource === 'embedded' ? '应用内嵌基线' : '缺失（这个包有问题）',
);
const engineText = computed(() => {
  if (!ownsReady.value) return '读取中…';
  return ownEngine.value === 'file' ? '本地文件（Go 后端）' : '不可用（原因见上）';
});

onMounted(() => {
  void initOwns();
  void loadAll();
});

/** 读设置页需要的两份只读信息；已拥有由 owns.ts 自己维护。 */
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
</script>

<template>
  <div class="feature settings">
    <header class="set-head">
      <h1>设置</h1>
      <p class="set-sub">数据随版本发布；已拥有记录保存在这台机器上，不上传任何服务器。</p>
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
          <div class="drow">
            <span class="k">中文名基线</span>
            <span class="v">{{ namesSourceText }}</span>
          </div>
          <p class="set-note">
            数据是打包时烘进程序的，跟着版本走 —— 装新版本就是最新数据，不需要在这里点同步。
          </p>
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
            <button class="danger" :disabled="ownsBusy || ownEngine !== 'file'" @click="clearOwnsData">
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
          <div class="drow upd">
            <span class="k">更新</span>
            <span class="v upd-v">
              <button class="set-btn" :disabled="updateBusy" @click="onCheckUpdate">
                {{ updateBusy ? '正在检查…' : '检查更新' }}
              </button>
              <template v-if="updateInfo">
                <span v-if="updateInfo.available" class="upd-hint">
                  发现 v{{ updateInfo.latest }}（约 {{ Math.round(updateInfo.size / 1048576) }} MB）
                  <button class="set-link" :disabled="updateBusy" @click="onRunUpdate">下载并重启</button>
                </span>
                <span v-else class="upd-hint muted">已是最新版本 v{{ updateInfo.current }}</span>
              </template>
              <a v-if="updateInfo?.pageUrl" class="set-link upd-page" :href="updateInfo.pageUrl" target="_blank"
                rel="noreferrer">发布页</a>
            </span>
          </div>
          <p v-if="updateError" class="upd-msg err">{{ updateError }}</p>
          <p v-if="updateDone" class="upd-msg ok">{{ updateDone }}</p>
          <p v-if="updateInfo?.available && updateInfo.notes" class="set-note upd-notes">
            {{ updateInfo.notes }}
          </p>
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
