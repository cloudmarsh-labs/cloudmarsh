import type { UserInfo } from '@vben/types';

import { requestClient } from '#/api/request';
import { isLakehouseMockEnabled } from '#/mock-api';

/**
 * 获取用户信息
 */
export async function getUserInfoApi() {
  if (isLakehouseMockEnabled()) {
    return {
      avatar: '',
      desc: '云梦泽大数据管理平台用户',
      homePath: '/lakehouse/overview',
      realName: '平台管理员',
      roles: ['super_admin', 'tenant_admin'],
      token: '',
      userId: 'user-admin',
      username: 'admin',
    } satisfies UserInfo;
  }
  const context = await requestClient.get<{
    user: { id: string; username: string; displayName: string };
    globalRole: 'user' | 'super_admin';
    currentTenantRole: 'admin' | 'member';
    currentTenantId: string;
  }>('/auth/me');

  return {
    avatar: '',
      desc: '云梦泽大数据管理平台用户',
    homePath: '/lakehouse/overview',
    realName: context.user.displayName,
    roles: [
      context.globalRole,
      context.currentTenantRole === 'admin' ? 'tenant_admin' : 'tenant_member',
    ],
    token: '',
    userId: context.user.id,
    username: context.user.username,
  } satisfies UserInfo;
}
