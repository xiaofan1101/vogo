import { requestClient } from '#/api/request';

export namespace LockScreenApi {
  export type Mode = 'color' | 'gallery' | 'theme';
  export type PlayMode = 'fixed' | 'random' | 'sequential';

  /** 一套锁屏背景设置；imageId 为 "0" 表示未指定固定图片。 */
  export interface Settings {
    mode: Mode;
    color: string;
    playMode: PlayMode;
    imageId: string;
    intervalSeconds: number;
  }

  /** 可用作锁屏背景的图片；url 在 expiresAt（秒级时间戳）后失效。 */
  export interface Image {
    id: string;
    name: string;
    source: 'platform' | 'tenant';
    url: string;
    expiresAt: number;
  }

  /** 锁屏实际使用的背景；source 为 user 表示用的是自己的设置。 */
  export interface Background extends Settings {
    source: 'tenant' | 'user';
    images: Image[];
  }

  /** 个人锁屏设置；user 为 null 表示沿用管理员的设置。 */
  export interface Preferences {
    allowUserOverride: boolean;
    tenant: Settings;
    user: null | Settings;
  }
}

/** 当前用户锁屏时使用的背景 */
export function getLockScreenBackgroundApi() {
  return requestClient.get<LockScreenApi.Background>('/admin/lock-screen/background');
}

/** 可选作锁屏背景的图片（本租户与平台内置的启用图片） */
export async function getLockScreenImagesApi() {
  const data = await requestClient.get<{ items: LockScreenApi.Image[] }>(
    '/admin/lock-screen/images',
  );
  return data.items;
}

/** 个人锁屏设置 */
export function getLockScreenPreferencesApi() {
  return requestClient.get<LockScreenApi.Preferences>('/admin/lock-screen/preferences');
}

/** 保存个人锁屏设置；传 null 恢复沿用管理员的设置 */
export function saveLockScreenPreferencesApi(settings: LockScreenApi.Settings | null) {
  return requestClient.post('/admin/lock-screen/preferences', { settings });
}
