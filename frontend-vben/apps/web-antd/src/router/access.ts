import type {
  ComponentRecordType,
  GenerateMenuAndRoutesOptions,
} from '@vben/types';
import type { RouteRecordRaw } from 'vue-router';

import { generateAccessible } from '@vben/access';
import { preferences } from '@vben/preferences';

import { message } from 'ant-design-vue';

import { getAllMenusApi, getPlatformFeaturesApi } from '#/api';
import { BasicLayout, IFrameView } from '#/layouts';
import { $t } from '#/locales';
import { setAiEnabled, setDshEnabled } from '#/platform-features';

const forbiddenComponent = () => import('#/views/_core/fallback/forbidden.vue');

function filterOptionalRoutes(
  routes: RouteRecordRaw[],
  dshEnabled: boolean,
  aiEnabled: boolean,
): RouteRecordRaw[] {
  return routes.flatMap<RouteRecordRaw>((route) => {
    // The AI console combines the DSH agent with the configured AI provider.
    // Hide it when either integration is incomplete so the menu and a direct
    // URL cannot lead to a page that can never submit a request.
    if (route.name === 'LakehouseAIConsole' && !(dshEnabled && aiEnabled)) return [];
    if (route.name === 'LakehouseAIDiagnosis' && !aiEnabled) return [];
    if (!route.children) return [route];
    const children = filterOptionalRoutes(route.children, dshEnabled, aiEnabled);
    if (children.length === 0 && route.name === 'LakehouseWorkspace') return [];
    return [{ ...route, children } as RouteRecordRaw];
  });
}

async function generateAccess(options: GenerateMenuAndRoutesOptions) {
  const pageMap: ComponentRecordType = import.meta.glob('../views/**/*.vue');

  const layoutMap: ComponentRecordType = {
    BasicLayout,
    IFrameView,
  };

  // DSH is optional. Fail closed when the API is unavailable so a partially
  // installed integration never leaves a broken menu entry or direct route.
  let enabled = false;
  let genericAiEnabled = false;
  try {
    const features = await getPlatformFeaturesApi();
    enabled = features.dsh?.enabled === true;
    genericAiEnabled = features.ai?.enabled === true;
  } catch {
    // Fail closed for both deployed and local builds. A build-time opt-in is
    // not enough to prove that the backend has a usable agent and token.
    enabled = false;
  }
  setDshEnabled(enabled);
  setAiEnabled(genericAiEnabled);

  return await generateAccessible(preferences.app.accessMode, {
    ...options,
    routes: filterOptionalRoutes(options.routes, enabled, genericAiEnabled),
    fetchMenuListAsync: async () => {
      message.loading({
        content: `${$t('common.loadingMenu')}...`,
        duration: 1.5,
      });
      return await getAllMenusApi();
    },
    // 可以指定没有权限跳转403页面
    forbiddenComponent,
    // 如果 route.meta.menuVisibleWithForbidden = true
    layoutMap,
    pageMap,
  });
}

export { generateAccess };
