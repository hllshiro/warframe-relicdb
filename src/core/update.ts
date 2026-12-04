/**
 * 「检查更新」与「一键更新」。
 *
 * 网络请求全在 Go 侧（internal/updater）：前端只调两个 IPC，
 * `API.CheckUpdate` 查 GitHub Release，`API.ApplyUpdate` 下载并替换 exe 后重启。
 *
 * 启动时一次网络请求都不发 —— 只有用户在这里点了才会连 api.github.com。
 * 这条隐私约定写在 references/04-架构与交互契约.md。
 */
import { ref } from 'vue';
import { call } from './bridge.ts';
import type { UpdateInfo, UpdateResult } from '@shared/types.ts';

/** 正在请求（查或下载并替换），按钮据此禁用。 */
export const updateBusy = ref(false);
/** 最近一次「检查更新」的结果；null 表示还没查过。 */
export const updateInfo = ref<UpdateInfo | null>(null);
/** 出错时的中文说明（连不上、限流、下载被替换等）。 */
export const updateError = ref('');
/** 成功提示（例如「已更新到 v2.5.0，正在重启…」）。 */
export const updateDone = ref('');

function describe(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  return String(err);
}

/** 查一次 GitHub 上的最新发布。 */
export async function checkUpdate(): Promise<void> {
  updateBusy.value = true;
  updateError.value = '';
  updateDone.value = '';
  try {
    updateInfo.value = await call<UpdateInfo>('API.CheckUpdate');
  } catch (err) {
    updateError.value = describe(err);
    updateInfo.value = null;
  } finally {
    updateBusy.value = false;
  }
}

/**
 * 下载最新版、替换自身并重启。
 *
 * 成功时这个进程会在几百毫秒后退出、换成新版本 —— 所以界面只需要把
 * 「正在重启」显示出来，不要指望还能继续点别的。
 */
export async function runUpdate(): Promise<void> {
  updateBusy.value = true;
  updateError.value = '';
  updateDone.value = '';
  try {
    const res = await call<UpdateResult>('API.ApplyUpdate');
    if (res.applied) updateDone.value = res.message;
    else updateDone.value = res.message || '已经是最新版本';
  } catch (err) {
    updateError.value = describe(err);
  } finally {
    updateBusy.value = false;
  }
}
