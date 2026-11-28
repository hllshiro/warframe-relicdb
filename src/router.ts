/**
 * 路由：由 FEATURES 注册表自动生成，新增功能只需在 core/features.ts 追加。
 */
import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router';
import { DEFAULT_FEATURE, FEATURES } from './core/features.ts';

const routes: RouteRecordRaw[] = [
  { path: '/', redirect: DEFAULT_FEATURE.routes[0]!.path.replace(/\/:view\?$/, '') },
];

for (const feature of FEATURES) {
  for (const route of feature.routes) {
    routes.push({
      path: route.path,
      name: route.name,
      component: route.load,
      meta: { feature: feature.id, title: route.title },
    });
  }
}

routes.push({ path: '/:pathMatch(.*)*', redirect: '/' });

export const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior: () => ({ top: 0 }),
});

router.afterEach((to) => {
  const title = (to.meta.title as string | undefined) ?? 'Warframe 资料站';
  document.title = `${title} · Warframe 资料站`;
});
