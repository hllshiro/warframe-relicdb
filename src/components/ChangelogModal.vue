<script setup lang="ts">
/**
 * 更新日志弹窗：每个版本第一次打开应用时自动弹出，也能从设置页手动打开。
 *
 * 内容来自编译进程序的 CHANGELOG.md（Go 侧 `API.Changelog` 原样返回），
 * 解析交给 `@/core/changelog.ts`；这里只负责画——所以文案里支持的那点
 * Markdown（粗体、代码、链接）必须走白名单渲染，绝不把原文当 HTML 塞进节点。
 */
import { computed, onBeforeUnmount, onMounted } from 'vue';
import {
  changelogEntries,
  changelogError,
  changelogOpen,
  changelogVersion,
  closeChangelog,
  parseInline,
} from '@/core/changelog.ts';

/** 当前运行的版本在列表里可能排第一，也可能因为降级而在中间 */
const currentIndex = computed(() =>
  changelogEntries.value.findIndex((e) => e.version === changelogVersion.value),
);

function onKey(e: KeyboardEvent): void {
  if (!changelogOpen.value || e.key !== 'Escape') return;
  // 捕获阶段先关弹窗：查找条打开时它自己会在捕获阶段 stopPropagation，
  // 所以这里抢不到它的 Esc，两者不会同时关。
  e.preventDefault();
  closeChangelog();
}

onMounted(() => window.addEventListener('keydown', onKey, true));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey, true));
</script>

<template>
  <div v-if="changelogOpen" class="clmask" @click.self="closeChangelog">
    <div class="clpanel" role="dialog" aria-modal="true" aria-label="更新日志">
      <div class="clhead">
        <h2>更新日志</h2>
        <span v-if="changelogVersion" class="clver">当前版本 v{{ changelogVersion }}</span>
        <button class="clclose noRowClick" title="关闭（Esc）" @click="closeChangelog">✕</button>
      </div>

      <div class="clbody">
        <p v-if="changelogError" class="clerr">{{ changelogError }}</p>
        <p v-else-if="!changelogEntries.length" class="clerr">正在读取更新日志…</p>
        <p v-else class="clhint">
          下面是全部历史版本，最新的在最前面。这一版只看一次，可以在设置页再次打开。
        </p>

        <section
          v-for="(entry, i) in changelogEntries"
          :key="entry.version"
          class="clentry"
          :class="{ cur: i === currentIndex }"
        >
          <h3>
            <span class="clvtag">v{{ entry.version }}</span>
            <span v-if="entry.date" class="cldate">{{ entry.date }}</span>
            <span v-if="i === currentIndex" class="clbadge">正在使用</span>
          </h3>
          <p v-if="entry.summary" class="clsummary">{{ entry.summary }}</p>
          <div v-for="sec in entry.sections" :key="sec.title" class="clsec">
            <h4>{{ sec.title }}</h4>
            <ul class="cllist">
              <li v-for="(item, k) in sec.items" :key="k">
                <span
                  v-for="(seg, j) in parseInline(item.text)"
                  :key="j"
                  :class="{
                    clcode: seg.kind === 'code',
                    clbold: seg.kind === 'bold',
                    cllink: seg.kind === 'link',
                  }"
                  :title="seg.href"
                  >{{ seg.text }}</span
                >
                <ul v-if="item.children.length" class="clsub">
                  <li v-for="(child, m) in item.children" :key="m">
                    <span
                      v-for="(seg, j2) in parseInline(child)"
                      :key="j2"
                      :class="{
                        clcode: seg.kind === 'code',
                        clbold: seg.kind === 'bold',
                        cllink: seg.kind === 'link',
                      }"
                      :title="seg.href"
                      >{{ seg.text }}</span
                    >
                  </li>
                </ul>
              </li>
            </ul>
          </div>
        </section>
      </div>

      <div class="clfoot">
        <button class="clok noRowClick" @click="closeChangelog">知道了</button>
      </div>
    </div>
  </div>
</template>
