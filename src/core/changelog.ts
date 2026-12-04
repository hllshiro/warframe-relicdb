/**
 * 更新日志：Go 侧把编译进程序的 CHANGELOG.md 原文交过来，这里负责解析与开关状态。
 *
 * 为什么要自己做解析：项目零运行时依赖（`@mygo-plugins/*` 之外不引 npm 包），
 * 而 CHANGELOG 只有三种结构——`## 版本`、`### 小节`、`- 条目`（含缩进续行与子条目），
 * 一百行解析器就够了，比塞一个 Markdown 库划算。
 *
 * 只支持本文件真实用到的语法：`**粗体**`、`` `代码` ``、`[文字](链接)`。
 * 链接不跳转（没有 openExternal 的桥），只显示文字、把地址放进 title。
 */
import { ref } from 'vue';
import { call } from './bridge.ts';
import type { AppInfo, UiState } from '@shared/types.ts';

export interface ChangelogItem {
  /** 条目正文，续行已经用空格拼回来 */
  text: string;
  /** 缩进更深的子条目 */
  children: string[];
}

export interface ChangelogSection {
  title: string;
  items: ChangelogItem[];
}

export interface ChangelogEntry {
  version: string;
  /** 发布日期，可能为空 */
  date: string;
  /** 版本标题与第一个 `###` 之间的那一句话 */
  summary: string;
  sections: ChangelogSection[];
}

export type InlineKind = 'text' | 'code' | 'bold' | 'link';

export interface InlineSegment {
  kind: InlineKind;
  text: string;
  /** 仅 kind === 'link' 时有值 */
  href?: string;
}

const INLINE_RE = /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\(([^)]+)\)/g;

/**
 * 把一行 Markdown 拆成片段（纯函数，locale-check 会直接测它）。
 *
 * 反引号优先于粗体：`**a `b` c**` 里代码段先成段，粗体只包住剩下的文字。
 * 认不出来的写法原样当文本，不吞字符。
 */
export function parseInline(text: string): InlineSegment[] {
  const out: InlineSegment[] = [];
  let last = 0;
  INLINE_RE.lastIndex = 0;
  let m: RegExpExecArray | null;
  while ((m = INLINE_RE.exec(text)) !== null) {
    if (m.index > last) out.push({ kind: 'text', text: text.slice(last, m.index) });
    if (m[1] !== undefined) out.push({ kind: 'code', text: m[1] });
    else if (m[2] !== undefined) out.push({ kind: 'bold', text: m[2] });
    else if (m[3] !== undefined) out.push({ kind: 'link', text: m[3], href: m[4] });
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push({ kind: 'text', text: text.slice(last) });
  return out.length ? out : [{ kind: 'text', text }];
}

/**
 * 解析 CHANGELOG.md。
 *
 * 规则（对着仓库里真实的那份写的）：
 * - `## [x.y.z] - 2024-01-01` 起一个新版本；`## [Unreleased]` 跳过（它不是已发布版本）
 * - `### 小节` 起一个小节；版本标题与第一个小节之间的段落算这个版本的摘要
 * - `- 条目` 起一条；`  - 子条目` 挂到上一条；`  两个空格开头的普通文字` 是上一条的续行
 * - 空行、`---` 分隔线忽略
 */
/**
 * 拼折行的两段文字。
 *
 * CHANGELOG 里长句会折行，中文句子中间断开时补空格反而难看（「…拥有数量， 和部件」
 * 这种）。所以两侧都是非 ASCII（中文、全角标点）就直接拼，其余情况补一个空格。
 */
function joinFolded(a: string, b: string): string {
  if (!a) return b;
  if (!b) return a;
  const wideLast = /[^\x00-\x7f]/.test(a[a.length - 1]!);
  const wideFirst = /[^\x00-\x7f]/.test(b[0]!);
  return wideLast && wideFirst ? a + b : `${a} ${b}`;
}
export function parseChangelog(md: string): ChangelogEntry[] {
  const entries: ChangelogEntry[] = [];
  let entry: ChangelogEntry | null = null;
  let section: ChangelogSection | null = null;
  let item: ChangelogItem | null = null;
  /** 当前正在续写的那一段：child 为 -1 表示条目正文，>=0 表示第几个子条目 */
  let tail: { child: number } | null = null;

  /** 续写：把一段折行接到条目正文或最后一个子条目后面 */
  const appendTo = (child: number, add: string): void => {
    if (!item) return;
    if (child < 0) {
      item.text = joinFolded(item.text, add);
    } else if (child < item.children.length) {
      item.children[child] = joinFolded(item.children[child]!, add);
    }
  };

  for (const raw of md.split(/\r?\n/)) {
    const line = raw.replace(/\s+$/, '');

    if (line.startsWith('## ')) {
      const head = line.slice(3).trim();
      const m = /^\[?([^\]]+?)\]?\s*(?:-\s*(.+))?$/.exec(head);
      const version = (m?.[1] ?? head).trim();
      const date = (m?.[2] ?? '').trim();
      section = null;
      item = null;
      tail = null;
      if (version === 'Unreleased') {
        entry = null;
        continue;
      }
      entry = { version, date, summary: '', sections: [] };
      entries.push(entry);
      continue;
    }

    if (line.startsWith('### ')) {
      if (!entry) continue;
      section = { title: line.slice(4).trim(), items: [] };
      entry.sections.push(section);
      item = null;
      tail = null;
      continue;
    }

    if (/^\s+-\s/.test(line)) {
      if (!item) continue;
      item.children.push(line.replace(/^\s+-\s+/, '').trim());
      tail = { child: item.children.length - 1 };
      continue;
    }

    if (line.startsWith('- ')) {
      if (!section) continue;
      item = { text: line.slice(2).trim(), children: [] };
      section.items.push(item);
      tail = { child: -1 };
      continue;
    }

    if (!line || line === '---') continue;

    // 缩进的普通文字：接着上一段写（CHANGELOG 里长句就是这么折行的）
    if (/^\s+\S/.test(line)) {
      if (tail) appendTo(tail.child, line.trim());
      continue;
    }

    // 顶格的普通文字：版本标题与第一个小节之间的摘要
    if (entry && !section) {
      const add = line.trim();
      entry.summary = entry.summary ? `${entry.summary} ${add}` : add;
      tail = null;
    }
  }
  return entries;
}

/** 弹窗开关 */
export const changelogOpen = ref(false);
export const changelogEntries = ref<ChangelogEntry[]>([]);
/** 当前运行的版本号，用来把对应版本标成「当前」 */
export const changelogVersion = ref('');
export const changelogError = ref<string | null>(null);

let loading = false;

/** 打开更新日志（设置页的「查看更新日志」也走这里）。 */
export async function openChangelog(): Promise<void> {
  changelogError.value = null;
  changelogOpen.value = true;
  if (changelogEntries.value.length || loading) return;
  loading = true;
  try {
    const md = await call<string>('API.Changelog');
    const parsed = parseChangelog(md);
    changelogEntries.value = parsed;
    if (!parsed.length) {
      changelogError.value = '更新日志是空的（构建时没把 CHANGELOG.md 编进程序？）';
    }
  } catch (err) {
    changelogError.value = `读取更新日志失败：${(err as Error).message}`;
  } finally {
    loading = false;
  }
}

export function closeChangelog(): void {
  changelogOpen.value = false;
}

/**
 * 启动时调用：这一版还没看过更新日志就弹一次，然后记下来。
 *
 * 任何一步失败都只是「这次不弹」——不能因为日志文件读不到就挡住应用启动。
 */
export async function maybeShowChangelog(): Promise<void> {
  try {
    const info = await call<AppInfo>('API.Info');
    changelogVersion.value = info.version;
    const state = await call<UiState>('API.UiState');
    if (state.lastSeenVersion === info.version) return;
    await openChangelog();
    // 记不住（用户目录不可写）就下次启动再弹，不打扰用户。
    await call<UiState>('API.MarkVersionSeen').catch(() => undefined);
  } catch {
    // 没有桥（浏览器里直接打开）或接口不存在：静默跳过。
  }
}
