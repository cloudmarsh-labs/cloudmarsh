import {
  initPreferences,
  preferences,
  updatePreferences,
} from '@vben/preferences';
import { unmountGlobalLoading } from '@vben/utils';

import { overridesPreferences, preferencesExtension } from './preferences';

const LEGACY_APP_NAMES = new Set(['云泽大数据管理平台', '湖仓中台', '湖仓平台']);

/**
 * 应用初始化完成之后再进行页面加载渲染
 */
async function initApplication() {
  // name用于指定项目唯一标识
  // 用于区分不同项目的偏好设置以及存储数据的key前缀以及其他一些需要隔离的数据
  const env = import.meta.env.PROD ? 'prod' : 'dev';
  const appVersion = import.meta.env.VITE_APP_VERSION;
  const namespace = `${import.meta.env.VITE_APP_NAMESPACE}-${appVersion}-${env}`;

  // app偏好设置初始化
  await initPreferences({
    extension: preferencesExtension,
    namespace,
    overrides: overridesPreferences,
  });

  // 迁移缓存中的旧名称，仅命中旧名称的字段才更新
  const preferenceUpdates: Parameters<typeof updatePreferences>[0] = {};
  if (LEGACY_APP_NAMES.has(preferences.app.name)) {
    const appName = overridesPreferences.app?.name;
    if (appName) {
      preferenceUpdates.app = { name: appName };
    }
  }
  if (LEGACY_APP_NAMES.has(preferences.copyright.companyName)) {
    const companyName = overridesPreferences.copyright?.companyName;
    if (companyName) {
      preferenceUpdates.copyright = { companyName };
    }
  }
  if (Object.keys(preferenceUpdates).length > 0) {
    updatePreferences(preferenceUpdates);
  }

  // 启动应用并挂载
  // vue应用主要逻辑及视图
  const { bootstrap } = await import('./bootstrap');
  await bootstrap(namespace);

  // 移除并销毁loading
  unmountGlobalLoading();
}

initApplication();
