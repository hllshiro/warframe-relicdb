<script setup lang="ts">
/**
 * 遗物数据库模块的外壳：页头（标题/标签/语言/工具条/筛选/快捷开关）
 * + 表格区 + 状态栏 + 详情抽屉。
 */
import { computed, onBeforeUnmount, onMounted, watch } from 'vue';
import { useRoute } from 'vue-router';
import { fmtDate } from '@/core/format.ts';
import ViewTabs from './components/ViewTabs.vue';
import ToolbarBar from './components/ToolbarBar.vue';
import FilterPanel from './components/FilterPanel.vue';
import ChipBar from './components/ChipBar.vue';
import ActivePills from './components/ActivePills.vue';
import AppFooter from './components/AppFooter.vue';
import DetailDrawer from './components/DetailDrawer.vue';
import RelicsView from './views/RelicsView.vue';
import PartsView from './views/PartsView.vue';
import ItemsView from './views/ItemsView.vue';
import VersionsView from './views/VersionsView.vue';
import {
  closeDrawer,
  drawerOpen,
  initOwnsStore,
  loadDataset,
  loadError,
  loadVersions,
  loading,
  meta,
  refreshStatus,
  setView,
  stats,
  view,
} from './store.ts';

const route = useRoute();

const viewComponent = computed(() =>
  view.value === 'parts'
    ? PartsView
    : view.value === 'items'
      ? ItemsView
      : view.value === 'versions'
        ? VersionsView
        : RelicsView,
);

/** 按版本视图只保留页头与版本 tab，筛选/工具条与遗物表无关 */
const showRelicControls = computed(() => view.value !== 'versions');

const metaLine = computed(() => {
  const s = stats.value;
  const m = meta.value;
  const parts: string[] = ['数据源 wiki.warframe.com Module:Void/data'];
  if (s) parts.push(`在库 ${s.availableRelics} 个遗物`);
  if (m) parts.push(`更新于 ${fmtDate(m.generatedAt)}`);
  if (m) parts.push(`中文名 ${m.cnCoverage.translated}/${m.cnCoverage.total} 来自灰机 UserDict / DictCY`);
  return parts.join(' · ');
});

watch(
  () => route.params.view,
  (v) => {
    setView(
      v === 'parts' ? 'parts' : v === 'items' ? 'items' : v === 'versions' ? 'versions' : 'relics',
    );
  },
  { immediate: true },
);

function onKey(e: KeyboardEvent): void {
  const el = e.target as HTMLElement | null;
  const typing = Boolean(el && /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName));
  if (e.key === '/' && !typing) {
    e.preventDefault();
    (document.getElementById('search') as HTMLInputElement | null)?.focus();
    return;
  }
  if (e.key === 'Escape') {
    if (drawerOpen.value) closeDrawer();
    else if (typing && el) el.blur();
  }
}

/**
 * 启动：数据和拥有记录各读各的，互不阻塞。
 * 拥有记录读得慢也不影响表格先出来（顶多是进度列短暂显示 0）。
 */
onMounted(() => {
  window.addEventListener('keydown', onKey);
  void initOwnsStore();
  void loadDataset().then(() => {
    void refreshStatus();
    void loadVersions();
  });
});

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKey);
});
</script>

<template>
  <div class="feature">
    <header>
      <div class="topline">
        <h1>Warframe <span>资料站</span></h1>
        <div class="meta">{{ metaLine }}</div>
      </div>

      <ViewTabs />
      <template v-if="showRelicControls">
        <ToolbarBar />
        <FilterPanel />
        <ChipBar />
        <ActivePills />
      </template>
    </header>

    <main>
      <div v-if="loading && !stats" class="empty-block">
        <b>正在加载数据…</b>首次加载约 3 MB（gzip 后小很多），稍等片刻
      </div>
      <div v-else-if="loadError" class="empty-block">
        <b>加载失败</b>{{ loadError }}
        <div style="margin-top: 10px">
          <button @click="loadDataset">重试</button>
        </div>
      </div>
      <component :is="viewComponent" v-else />
    </main>

    <AppFooter />
    <DetailDrawer />
  </div>
</template>
