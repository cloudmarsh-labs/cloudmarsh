import type { RouteRecordStringComponent } from '@vben/types';

/**
 * 获取用户所有菜单
 */
export async function getAllMenusApi() {
  // 湖仓 Vben 前端使用静态路由权限，后端没有 /menu/all 路由。
  // 保留这个适配函数是为了兼容 Vben 的 backend/mixed access API，但不发起无效请求。
  return [] as RouteRecordStringComponent[];
}
