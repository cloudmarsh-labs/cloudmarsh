import { requestClient } from '#/api/request';
import { isLakehouseMockEnabled } from '#/mock-api';

export namespace AuthApi {
  /** 登录接口参数 */
  export interface LoginParams {
    password?: string;
    username?: string;
  }

  /** 登录接口返回值 */
  export interface LoginResult {
    accessToken: string;
    token: string;
    expiresAt: string;
    tokenType: string;
    user: {
      id: string;
      username: string;
      displayName: string;
    };
    globalRole: 'user' | 'super_admin';
    currentTenantId: string;
    currentTenantCode: string;
    currentTenantName: string;
    currentTenantRole: 'admin' | 'member';
    tenants: Array<{
      id: string;
      code: string;
      name: string;
      role: 'admin' | 'member';
    }>;
  }

  export interface RefreshTokenResult {
    data: string;
    status: number;
  }
}

/**
 * 登录
 */
export async function loginApi(data: AuthApi.LoginParams) {
  if (isLakehouseMockEnabled()) {
    const username = data.username?.trim() || 'admin';
    return {
      accessToken: 'vben-demo-token',
      token: 'vben-demo-token',
      expiresAt: '2099-01-01T00:00:00Z',
      tokenType: 'Bearer',
      user: { id: 'user-admin', username, displayName: '平台管理员' },
      globalRole: 'super_admin' as const,
      currentTenantId: 'tenant-growth',
      currentTenantCode: 'growth',
      currentTenantName: '增长业务部',
      currentTenantRole: 'admin' as const,
      tenants: [
        { id: 'tenant-growth', code: 'growth', name: '增长业务部', role: 'admin' as const },
        { id: 'tenant-retail', code: 'retail', name: '零售业务部', role: 'admin' as const },
      ],
    } satisfies AuthApi.LoginResult;
  }
  const result = await requestClient.post<AuthApi.LoginResult>('/auth/login', data);
  return {
    ...result,
    accessToken: result.token,
  };
}

/**
 * 刷新accessToken
 */
export async function refreshTokenApi(): Promise<string> {
  throw new Error('云梦泽大数据管理平台暂未启用 refresh token');
}

/**
 * 退出登录
 */
export async function logoutApi() {
  return Promise.resolve();
}

/**
 * 获取用户权限码
 */
export async function getAccessCodesApi() {
  return Promise.resolve<string[]>([]);
}
