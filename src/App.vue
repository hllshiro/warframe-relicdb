<script setup lang="ts">
/**
 * 应用外壳。目前只有一个功能模块，功能多了以后这里会自动出现功能切换导航
 * （FEATURES 里追加即可，见 src/core/features.ts）。
 *
 * 全局的「点击复制」监听在这里挂一次，所有带 data-copy 的游戏文本都能工作。
 * 页内查找（Ctrl+F）也在这里挂一次，所有路由（含设置页）都能用。
 * 更新日志弹窗同样挂在这里：每个版本第一次打开时自动弹一次（maybeShowChangelog），
 * 之后可以在设置页手动打开。
 */
import { computed, onMounted } from 'vue';
import { useRoute } from 'vue-router';
import ChangelogModal from './components/ChangelogModal.vue';
import FindBar from './components/FindBar.vue';
import { maybeShowChangelog } from './core/changelog.ts';
import { useCopyOnClick } from './core/copy.ts';
import { FEATURES } from './core/features.ts';
import { useCtrlFFind } from './core/find.ts';

const route = useRoute();
const showFeatureNav = computed(() => FEATURES.length > 1);

useCopyOnClick();
useCtrlFFind();
onMounted(() => {
  void maybeShowChangelog();
});
</script>

<template>
  <nav v-if="showFeatureNav" class="featnav">
    <router-link
      v-for="f in FEATURES"
      :key="f.id"
      :to="f.routes[0]!.path.replace(/\/:view\?$/, '')"
      :class="{ active: route.meta.feature === f.id }"
      :title="f.description"
    >
      {{ f.title }}
    </router-link>
  </nav>
  <router-view />
  <FindBar />
  <ChangelogModal />
</template>
