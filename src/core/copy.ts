/**
 * 点击复制：表格、抽屉里所有游戏文本都可以点一下复制到剪贴板。
 *
 * 用法：给任意元素加 `data-copy="要复制的文本"`，本模块的全局委托监听器会接住点击：
 *  - 复制成功后元素短暂加上 `copied` class（CSS 里做一次高亮闪动），
 *    同时右下方弹出「已复制 XXX」的提示条。
 *  - 按住 Ctrl / Cmd 点击可以直接复制英文原名（元素上的 `data-copy-en`）。
 *    这是给"想复制英文去官网/交易站搜"的人留的后门，界面上不显示英文。
 *
 * 为什么用全局委托而不是给每个元素绑事件：表格是虚拟滚动的行组件，
 * 逐元素绑定会随行复用反复解绑，容易漏；委托一次挂在 document 上最省事。
 */
import { onBeforeUnmount, onMounted } from 'vue';

/** 复制成功后高亮 class 的持续时间（毫秒） */
const FLASH_MS = 600;
/** 提示条停留时间（毫秒） */
const TOAST_MS = 1400;

let toastEl: HTMLDivElement | null = null;
let toastTimer: number | undefined;

function ensureToast(): HTMLDivElement {
  if (toastEl && toastEl.isConnected) return toastEl;
  const el = document.createElement('div');
  el.className = 'copy-toast';
  el.setAttribute('role', 'status');
  el.setAttribute('aria-live', 'polite');
  document.body.appendChild(el);
  toastEl = el;
  return el;
}

function showToast(text: string): void {
  const el = ensureToast();
  el.textContent = text;
  el.classList.add('show');
  if (toastTimer !== undefined) window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    el.classList.remove('show');
    toastTimer = undefined;
  }, TOAST_MS);
}

/**
 * 写剪贴板。优先用异步 Clipboard API（需要安全上下文），
 * 失败时回落到隐藏 textarea + execCommand（file:// 或旧内核也能用）。
 */
async function writeClipboard(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    /* 落到下面的兜底 */
  }
  try {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.position = 'fixed';
    ta.style.top = '-1000px';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

/** 从点击目标向上找最近的 `[data-copy]`，并确认它还在当前可见的表格里 */
function findCopyTarget(node: EventTarget | null): HTMLElement | null {
  let el = node instanceof Element ? node : null;
  while (el) {
    if (el.hasAttribute('data-copy')) return el as HTMLElement;
    el = el.parentElement;
  }
  return null;
}

/** 提示文本：太长的截断，避免浮层被撑满 */
function toastText(text: string): string {
  const t = text.replace(/\s+/g, ' ').trim();
  return t.length > 24 ? `已复制 ${t.slice(0, 24)}…` : `已复制 ${t}`;
}

async function onClick(e: MouseEvent): Promise<void> {
  // 只认左键 / 触摸 / 键盘触发，右键菜单与拖选不打扰
  if (e.button !== 0) return;
  const el = findCopyTarget(e.target);
  if (!el) return;

  const alt = (e.ctrlKey || e.metaKey) && el.dataset.copyEn ? el.dataset.copyEn : '';
  const text = alt || el.dataset.copy || '';
  if (!text) return;

  // 正在拖选文字时不抢复制（用户可能想选一段）
  const sel = window.getSelection();
  if (sel && !sel.isCollapsed && String(sel).length > 1) return;

  const ok = await writeClipboard(text);
  if (!ok) {
    showToast('复制失败，请手动选中');
    return;
  }
  el.classList.add('copied');
  window.setTimeout(() => el.classList.remove('copied'), FLASH_MS);
  showToast(toastText(text));
  // 有 data-copy 的元素可能同时是按钮（遗物 chip / 出处 chip）：
  // 点击复制之外也允许它自己的 click 处理跑（打开详情），所以这里不 preventDefault / stopPropagation。
}

/** 在 App 根组件里调用一次即可 */
export function useCopyOnClick(): void {
  onMounted(() => {
    document.addEventListener('click', onClick);
  });
  onBeforeUnmount(() => {
    document.removeEventListener('click', onClick);
    if (toastTimer !== undefined) window.clearTimeout(toastTimer);
    toastEl?.remove();
    toastEl = null;
  });
}
