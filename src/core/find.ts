/**
 * 页内全文查找（Ctrl+F / Cmd+F）。
 *
 * 为什么不用浏览器自带查找：桌面版是 MyGo + 系统 WebView，没有浏览器 UI，
 * Ctrl+F 本来什么都不会发生；网页版里自带查找又只认当前渲染文本、样式也不统一。
 * 所以自己实现一个「找页面上的字、全部高亮、能上下跳」的查找条，任何路由都能用
 * （含按版本视图、设置页）。
 *
 * 实现取的是 CSS Custom Highlight API（Chromium 105+，WebView2 早已支持）：
 * 它按 Range 给文本上色，**完全不改 DOM**，因此不会和 Vue 的 patch 打架
 * （自己包 <mark> 会在 Vue 重渲染时把文本节点挂在错误的父节点下面）。
 * 引擎不支持时降级为「只计数、不高亮」，功能不至于整块失效。
 */
import { onBeforeUnmount, onMounted, ref } from 'vue';

/** 查找条是否打开 */
export const findOpen = ref(false);
/** 当前查找词 */
export const findQuery = ref('');
/** 命中总数 */
export const findTotal = ref(0);
/** 当前命中序号（1 起；0 表示没有命中） */
export const findIndex = ref(0);

const HIGHLIGHT_ALL = 'relicdb-find-all';
const HIGHLIGHT_CURRENT = 'relicdb-find-current';
/** 查找条自己不打进结果里 */
const SKIP_ATTR = 'data-find-skip';
/** 这些元素里的文本不参与查找（表单值另有语义，画布没有文本） */
const SKIP_TAGS = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEXTAREA', 'INPUT', 'SELECT', 'OPTION', 'CANVAS']);

let ranges: Range[] = [];
let observer: MutationObserver | null = null;
let rebuildTimer: number | null = null;

interface HighlightRegistryLike {
  set(name: string, value: object): void;
  delete(name: string): void;
}
type HighlightCtor = new (...ranges: Range[]) => object;

function registry(): HighlightRegistryLike | null {
  const css = (globalThis as { CSS?: { highlights?: HighlightRegistryLike } }).CSS;
  return css?.highlights ?? null;
}

function highlightCtor(): HighlightCtor | null {
  return (globalThis as { Highlight?: HighlightCtor }).Highlight ?? null;
}

/** 把命中区间交给浏览器上色；不支持时什么都不做。 */
function paint(): void {
  const reg = registry();
  const Ctor = highlightCtor();
  if (!reg || !Ctor) return;
  if (ranges.length === 0) {
    reg.delete(HIGHLIGHT_ALL);
    reg.delete(HIGHLIGHT_CURRENT);
    return;
  }
  reg.set(HIGHLIGHT_ALL, new Ctor(...ranges));
  const current = ranges[findIndex.value - 1];
  if (current) reg.set(HIGHLIGHT_CURRENT, new Ctor(current));
  else reg.delete(HIGHLIGHT_CURRENT);
}

/**
 * 纯函数：在一段文本里找出所有命中位置（不区分大小写、不重叠、从左到右）。
 *
 * 单独抽出来是为了能脱离 DOM 直接测：查找的「找得到/找不全/死循环」问题
 * 基本都在这里，与高亮无关。
 */
export function matchOffsets(text: string, needle: string): Array<{ at: number; len: number }> {
  const out: Array<{ at: number; len: number }> = [];
  const query = needle.toLowerCase();
  if (!query) return out;
  const hay = text.toLowerCase();
  let from = 0;
  for (;;) {
    const at = hay.indexOf(query, from);
    if (at < 0) break;
    out.push({ at, len: query.length });
    from = at + query.length;
  }
  return out;
}

/** 遍历页面文本，按当前查找词算出所有命中区间。 */
function collect(): Range[] {
  const needle = findQuery.value.trim();
  const out: Range[] = [];
  if (!needle || typeof document === 'undefined' || !document.body) return out;

  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT, {
    acceptNode(node: Node): number {
      const el = node.parentElement;
      if (!el) return NodeFilter.FILTER_REJECT;
      if (SKIP_TAGS.has(el.tagName)) return NodeFilter.FILTER_REJECT;
      if (el.closest(`[${SKIP_ATTR}]`)) return NodeFilter.FILTER_REJECT;
      const text = node.nodeValue;
      if (!text || !text.trim()) return NodeFilter.FILTER_REJECT;
      // 折叠起来 / 隐藏起来的文字不参与：跳过去了也看不见，只会让计数虚高
      if (el.getClientRects().length === 0) return NodeFilter.FILTER_REJECT;
      return NodeFilter.FILTER_ACCEPT;
    },
  });

  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    for (const hit of matchOffsets(node.nodeValue ?? '', needle)) {
      const range = document.createRange();
      range.setStart(node, hit.at);
      range.setEnd(node, hit.at + hit.len);
      out.push(range);
    }
  }
  return out;
}

/** 当前命中所在的元素，用来滚到视野中间。 */
function currentElement(): Element | null {
  const range = ranges[findIndex.value - 1];
  if (!range) return null;
  const node = range.startContainer;
  if (node.nodeType === Node.TEXT_NODE) return node.parentElement;
  return node instanceof Element ? node : null;
}

function scrollToCurrent(): void {
  currentElement()?.scrollIntoView({ block: 'center', behavior: 'smooth' });
}

/** 重新计算结果（查找词变了、或页面内容变了）。 */
export function rebuild(): void {
  ranges = collect();
  findTotal.value = ranges.length;
  if (ranges.length === 0) {
    findIndex.value = 0;
  } else if (findIndex.value < 1 || findIndex.value > ranges.length) {
    findIndex.value = 1;
  }
  paint();
}

/** 跳上/下一条；到头绕回。 */
export function next(delta: number): void {
  if (ranges.length === 0) return;
  const size = ranges.length;
  findIndex.value = ((findIndex.value - 1 + delta) % size + size) % size + 1;
  paint();
  scrollToCurrent();
}

/** 打开查找条并聚焦输入框（页面内容变化后也会由 FindBar 触发重建）。 */
export function openFind(): void {
  findOpen.value = true;
  observeContent();
  if (findQuery.value.trim()) {
    findIndex.value = 1;
    rebuild();
  }
}

/** 关闭查找条并清掉高亮。 */
export function closeFind(): void {
  findOpen.value = false;
  ranges = [];
  findTotal.value = 0;
  findIndex.value = 0;
  paint();
  stopObserve();
}

function scheduleRebuild(): void {
  if (rebuildTimer !== null) window.clearTimeout(rebuildTimer);
  rebuildTimer = window.setTimeout(() => {
    rebuildTimer = null;
    if (findOpen.value) rebuild();
  }, 120);
}

function observeContent(): void {
  if (observer || typeof MutationObserver === 'undefined' || !document.body) return;
  observer = new MutationObserver(() => scheduleRebuild());
  observer.observe(document.body, { childList: true, subtree: true, characterData: true });
}

function stopObserve(): void {
  observer?.disconnect();
  observer = null;
  if (rebuildTimer !== null) {
    window.clearTimeout(rebuildTimer);
    rebuildTimer = null;
  }
}

function onKeydown(e: KeyboardEvent): void {
  const mod = e.ctrlKey || e.metaKey;
  if (mod && (e.key === 'f' || e.key === 'F')) {
    e.preventDefault();
    openFind();
    return;
  }
  if (e.key === 'F3') {
    if (!findOpen.value) return;
    e.preventDefault();
    next(e.shiftKey ? -1 : 1);
    return;
  }
  if (e.key === 'Escape' && findOpen.value) {
    // 捕获阶段先吃掉：不然 Esc 会连带把详情抽屉一起关掉
    e.preventDefault();
    e.stopPropagation();
    closeFind();
  }
}

/**
 * 在应用外壳里装一次。capture 阶段监听，确保 Esc 优先关查找条而不是关抽屉。
 */
export function useCtrlFFind(): void {
  onMounted(() => {
    window.addEventListener('keydown', onKeydown, true);
  });
  onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKeydown, true);
    closeFind();
  });
}
