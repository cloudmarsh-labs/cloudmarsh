import { requestClient } from '#/api/request';

export interface PlatformFeatures {
  dsh: {
    enabled: boolean;
  };
  ai: {
    enabled: boolean;
  };
}

export async function getPlatformFeaturesApi() {
  return requestClient.get<PlatformFeatures>('/features');
}
